package syslog

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func startServer(t *testing.T, cfg Config, buf int) (*Server, chan model.Message) {
	t.Helper()
	out := make(chan model.Message, buf)
	s := New(cfg, out)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, out
}

func recv(t *testing.T, out <-chan model.Message) model.Message {
	t.Helper()
	select {
	case m := <-out:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for message")
		return model.Message{}
	}
}

func TestServer_UDP(t *testing.T) {
	s, out := startServer(t, Config{UDPAddr: "127.0.0.1:0"}, 4)
	udp, _, _ := s.Addrs()
	c, err := net.Dial("udp", udp.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("<1>hello\n")); err != nil {
		t.Fatal(err)
	}
	m := recv(t, out)
	if string(m.Data) != "<1>hello" || m.Transport != "udp" || m.Source.String() != "127.0.0.1" || m.Received.IsZero() {
		t.Fatalf("unexpected message %+v", m)
	}
}

func tcpMessages(t *testing.T, addr func(*Server) net.Addr, payload string) {
	s, out := startServer(t, Config{TCPAddr: "127.0.0.1:0", TCPReliableAddr: "127.0.0.1:0"}, 4)
	c, err := net.Dial("tcp", addr(s).String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<1>one", "<2>two"} {
		m := recv(t, out)
		if string(m.Data) != want || m.Transport != "tcp" || m.Source.String() != "127.0.0.1" {
			t.Fatalf("got %+v, want %q", m, want)
		}
	}
}

func TestServer_TCP_LF(t *testing.T) {
	tcpMessages(t, func(s *Server) net.Addr { _, a, _ := s.Addrs(); return a }, "<1>one\n<2>two\n")
}

func TestServer_TCP_Octet(t *testing.T) {
	tcpMessages(t, func(s *Server) net.Addr { _, a, _ := s.Addrs(); return a }, "6 <1>one6 <2>two")
}

func TestServer_TCPReliable(t *testing.T) {
	tcpMessages(t, func(s *Server) net.Addr { _, _, a := s.Addrs(); return a }, "6 <1>one6 <2>two")
}

func TestServer_DataIsCopied(t *testing.T) {
	s, out := startServer(t, Config{TCPAddr: "127.0.0.1:0"}, 4)
	_, a, _ := s.Addrs()
	c, _ := net.Dial("tcp", a.String())
	defer c.Close()
	fmt.Fprint(c, "aaaa\nbbbb\n")
	m1, m2 := recv(t, out), recv(t, out)
	if string(m1.Data) != "aaaa" || string(m2.Data) != "bbbb" {
		t.Fatalf("data aliased: %q %q", m1.Data, m2.Data)
	}
}

func TestServer_TCPBackpressure(t *testing.T) {
	s, out := startServer(t, Config{TCPAddr: "127.0.0.1:0"}, 1)
	_, a, _ := s.Addrs()
	c, err := net.Dial("tcp", a.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(4096)
	}

	const n = 1000
	line := make([]byte, 0, 1024)
	for len(line) < 1000 {
		line = append(line, 'x')
	}
	line = append(line, '\n')
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < n; i++ {
			if _, err := c.Write(line); err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
		t.Fatal("writer finished without any backpressure")
	case <-time.After(500 * time.Millisecond):
	}
	for i := 0; i < n; i++ {
		recv(t, out)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not finish after drain")
	}
}

func TestServer_CloseUnblocksSender(t *testing.T) {
	out := make(chan model.Message) // never read
	s := New(Config{TCPAddr: "127.0.0.1:0"}, out)
	s.sendTimeout = 200 * time.Millisecond
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, a, _ := s.Addrs()
	c, _ := net.Dial("tcp", a.String())
	defer c.Close()
	fmt.Fprint(c, "x\n")
	time.Sleep(100 * time.Millisecond)
	done := make(chan struct{})
	go func() { _ = s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close blocked")
	}
	if s.Dropped() != 1 {
		t.Fatalf("Dropped = %d, okunmuş ama iletilemeyen 1 mesaj bekleniyordu", s.Dropped())
	}
}

// Kapanışta çekirdek tamponunda bekleyen TCP mesajları, tüketici okumaya devam
// ettiği sürece iletilmeli (bağlantı hemen kapatılmamalı).
func TestServer_ShutdownDrainsTCP(t *testing.T) {
	out := make(chan model.Message) // tüketici Close başlayana kadar okumaz
	s := New(Config{TCPAddr: "127.0.0.1:0"}, out)
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, a, _ := s.Addrs()
	c, err := net.Dial("tcp", a.String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	const n = 200
	for i := 0; i < n; i++ {
		fmt.Fprintf(c, "<1>msg %d\n", i)
	}
	time.Sleep(200 * time.Millisecond) // veri sunucu soketine ulaşsın
	done := make(chan struct{})
	go func() { _ = s.Close(); close(done) }()
	got := 0
loop:
	for {
		select {
		case <-out:
			got++
		case <-done:
			break loop
		case <-time.After(10 * time.Second):
			t.Fatal("Close bitmedi")
		}
	}
	if got != n || s.Dropped() != 0 {
		t.Fatalf("got=%d dropped=%d, %d/0 bekleniyordu", got, s.Dropped(), n)
	}
}

func TestServer_Truncated(t *testing.T) {
	s, out := startServer(t, Config{TCPAddr: "127.0.0.1:0"}, 4)
	_, a, _ := s.Addrs()
	c, _ := net.Dial("tcp", a.String())
	defer c.Close()
	big := make([]byte, 70*1024)
	for i := range big {
		big[i] = 'x'
	}
	c.Write(append(big, "\nok\n"...))
	if m := recv(t, out); len(m.Data) != MaxFrame {
		t.Fatalf("len = %d", len(m.Data))
	}
	if m := recv(t, out); string(m.Data) != "ok" {
		t.Fatalf("got %q", m.Data)
	}
	if s.Truncated() != 1 {
		t.Fatalf("Truncated = %d", s.Truncated())
	}
}

func TestServer_BindError(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	s := New(Config{TCPAddr: l.Addr().String()}, make(chan model.Message))
	if err := s.Start(context.Background()); err == nil {
		_ = s.Close()
		t.Fatal("expected bind error")
	}
}
