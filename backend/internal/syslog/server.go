package syslog

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"kyr-analyzer/backend/internal/model"
)

const (
	shutdownSendTimeout = 5 * time.Second
	// shutdownReadGrace kapanışta canlı TCP bağlantılarının çekirdek tamponunu
	// boşaltmak için tanınan okuma süresidir.
	shutdownReadGrace = time.Second
)

// DefaultUDPReadBuffer UDPReadBuffer sıfırken kullanılan çekirdek alma tamponudur.
const DefaultUDPReadBuffer = 16 << 20

// Config dinleyici adreslerini belirler. Boş adres o dinleyicinin
// başlatılmayacağı anlamına gelir. İki TCP dinleyicisi aynı davranır
// (çerçeveleme her çerçevede otomatik algılanır).
type Config struct {
	UDPAddr, TCPAddr, TCPReliableAddr string
	UDPReadBuffer                     int
}

// Server UDP ve TCP syslog dinleyicisidir. Mesajlar out kanalına bloklayıcı
// gönderilir: TCP'de bu geri basınç yaratır, UDP'de taşma çekirdekte olur.
type Server struct {
	cfg Config
	out chan<- model.Message

	udp    *net.UDPConn
	tcp    []net.Listener // [0]=TCPAddr, [1]=TCPReliableAddr (nil olabilir)
	cancel context.CancelFunc
	ctx    context.Context

	wg        sync.WaitGroup
	mu        sync.Mutex
	conns     map[net.Conn]struct{}
	truncated atomic.Uint64
	dropped   atomic.Uint64
	closeOnce sync.Once

	// sendTimeout kapanışta okunmuş bir mesajın kanala bloklayıcı gönderimi
	// için üst sınırdır (pipeline o sırada kanalı boşaltıyor).
	sendTimeout time.Duration
}

// New bir Server oluşturur.
func New(cfg Config, out chan<- model.Message) *Server {
	return &Server{cfg: cfg, out: out, tcp: make([]net.Listener, 2), conns: map[net.Conn]struct{}{},
		sendTimeout: shutdownSendTimeout}
}

// Start dinleyicileri bağlar ve döner; okuma goroutine'leri ctx iptal
// edilene ya da Close çağrılana kadar çalışır.
func (s *Server) Start(ctx context.Context) error {
	s.ctx, s.cancel = context.WithCancel(ctx)
	if err := s.bind(); err != nil {
		s.cancel()
		s.closeSockets()
		return err
	}
	if s.udp != nil {
		s.wg.Add(1)
		go s.serveUDP()
	}
	for _, l := range s.tcp {
		if l != nil {
			s.wg.Add(1)
			go s.serveTCP(l)
		}
	}
	go func() {
		<-s.ctx.Done()
		s.closeSockets()
	}()
	return nil
}

func (s *Server) bind() error {
	if s.cfg.UDPAddr != "" {
		a, err := net.ResolveUDPAddr("udp", s.cfg.UDPAddr)
		if err != nil {
			return err
		}
		c, err := net.ListenUDP("udp", a)
		if err != nil {
			return err
		}
		s.udp = c
		size := s.cfg.UDPReadBuffer
		if size <= 0 {
			size = DefaultUDPReadBuffer
		}
		_ = c.SetReadBuffer(size) // çekirdek sınırı düşürebilir; hata ölümcül değil
	}
	for i, addr := range []string{s.cfg.TCPAddr, s.cfg.TCPReliableAddr} {
		if addr == "" {
			continue
		}
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		s.tcp[i] = l
	}
	return nil
}

// Addrs dinleyici adreslerini döner (başlatılmayanlar için nil).
func (s *Server) Addrs() (udp, tcp, tcpReliable net.Addr) {
	if s.udp != nil {
		udp = s.udp.LocalAddr()
	}
	if s.tcp[0] != nil {
		tcp = s.tcp[0].Addr()
	}
	if s.tcp[1] != nil {
		tcpReliable = s.tcp[1].Addr()
	}
	return
}

// Dropped kapanışta okunmuş ama kanala iletilemeyen mesaj sayısını döner.
func (s *Server) Dropped() uint64 { return s.dropped.Load() }

// Truncated tüm bağlantılarda kesilen çerçevelerin toplamını döner.
func (s *Server) Truncated() uint64 { return s.truncated.Load() }

// closeSockets dinleyicileri kapatır (yeni bağlantı/datagram kabul edilmez).
// Canlı TCP bağlantıları hemen kapatılmaz: okuma son tarihi verilir, böylece
// tarayıcı çekirdek tamponundaki veriyi boşaltır; bağlantıyı handler kapatır.
func (s *Server) closeSockets() {
	if s.udp != nil {
		_ = s.udp.Close()
	}
	for _, l := range s.tcp {
		if l != nil {
			_ = l.Close()
		}
	}
	deadline := time.Now().Add(shutdownReadGrace)
	s.mu.Lock()
	for c := range s.conns {
		_ = c.SetReadDeadline(deadline)
	}
	s.mu.Unlock()
}

// Close dinleyicileri kapatır, canlı TCP bağlantılarının tamponlarını en fazla
// shutdownReadGrace boyunca boşaltır ve goroutine'lerin bitmesini bekler.
// Pipeline Close bitene dek out kanalını okumaya devam etmelidir.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		s.closeSockets()
		s.wg.Wait()
	})
	return nil
}

// send out kanalına bloklayıcı gönderir. Sunucu kapanıyorsa, okunmuş mesaj
// pipeline kanalı boşaltırken en fazla sendTimeout kadar beklenerek gönderilir;
// yine gidemezse Dropped sayacına eklenir ve false döner.
func (s *Server) send(m model.Message) bool {
	select {
	case s.out <- m:
		return true
	case <-s.ctx.Done():
	}
	t := time.NewTimer(s.sendTimeout)
	defer t.Stop()
	select {
	case s.out <- m:
		return true
	case <-t.C:
		s.dropped.Add(1)
		return false
	}
}

func (s *Server) serveUDP() {
	defer s.wg.Done()
	buf := make([]byte, 65536)
	for {
		n, ap, err := s.udp.ReadFromUDPAddrPort(buf)
		if err != nil {
			if s.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		data := bytes.TrimRight(buf[:n], "\r\n\x00")
		if len(data) == 0 {
			continue
		}
		if !s.send(model.Message{
			Data:      append([]byte(nil), data...),
			Source:    ap.Addr().Unmap(),
			Received:  time.Now(),
			Transport: "udp",
		}) {
			return
		}
	}
}

func (s *Server) serveTCP(l net.Listener) {
	defer s.wg.Done()
	for {
		c, err := l.Accept()
		if err != nil {
			if s.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		s.mu.Lock()
		if s.ctx.Err() != nil {
			s.mu.Unlock()
			_ = c.Close()
			return
		}
		s.conns[c] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go s.handleConn(c)
	}
}

func (s *Server) handleConn(c net.Conn) {
	defer s.wg.Done()
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
		_ = c.Close()
	}()
	var src netip.Addr
	if ta, ok := c.RemoteAddr().(*net.TCPAddr); ok {
		src = ta.AddrPort().Addr().Unmap()
	}
	f := &Framer{parent: &s.truncated}
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 0, 64*1024), MaxFrame+16)
	sc.Split(f.Split)
	for sc.Scan() {
		tok := sc.Bytes()
		if len(tok) == 0 {
			continue
		}
		if !s.send(model.Message{
			Data:      append([]byte(nil), tok...),
			Source:    src,
			Received:  time.Now(),
			Transport: "tcp",
		}) {
			return
		}
	}
}
