package directory

import (
	"context"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"

	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/store"
)

// fakeLDAP bind ve arama yanıtlayan en küçük LDAP sunucusudur.
func fakeLDAP(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	str := func(v string) *ber.Packet {
		return ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, v, "")
	}
	reply := func(c net.Conn, id any, op *ber.Packet) {
		p := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "")
		p.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagInteger, id, ""))
		p.AppendChild(op)
		_, _ = c.Write(p.Bytes())
	}
	result := func(tag ber.Tag, code int) *ber.Packet {
		p := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tag, nil, "")
		p.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, code, ""))
		p.AppendChild(str(""))
		p.AppendChild(str(""))
		return p
	}
	entry := func(attrs map[string]string) *ber.Packet {
		p := ber.Encode(ber.ClassApplication, ber.TypeConstructed, 4, nil, "")
		p.AppendChild(str("CN=x"))
		seq := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "")
		for k, v := range attrs {
			a := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSequence, nil, "")
			a.AppendChild(str(k))
			set := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSet, nil, "")
			set.AppendChild(str(v))
			a.AppendChild(set)
			seq.AppendChild(a)
		}
		p.AppendChild(seq)
		return p
	}
	serve := func(c net.Conn) {
		defer c.Close()
		for {
			p, err := ber.ReadPacket(c)
			if err != nil {
				return
			}
			id, op := p.Children[0].Value, p.Children[1]
			switch op.Tag {
			case 0:
				code := 49
				if op.Children[1].Value == "kyr@corp.local" && op.Children[2].Data.String() == "gizli" {
					code = 0
				}
				reply(c, id, result(1, code))
			case 3:
				if strings.Contains(string(op.Bytes()), "computer") {
					reply(c, id, entry(map[string]string{"dNSHostName": "localhost", "operatingSystem": "Windows Server 2022", "userAccountControl": "4096"}))
				} else {
					reply(c, id, entry(map[string]string{"sAMAccountName": "Ayse", "displayName": "Ayşe Yılmaz", "department": "BT", "userAccountControl": "512"}))
					reply(c, id, entry(map[string]string{"sAMAccountName": "eski", "userAccountControl": "514"}))
				}
				reply(c, id, result(5, 0))
			default:
				return
			}
		}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return l.Addr().String()
}

type mem struct {
	users []store.DirUser
	hosts []store.DirHost
	at    time.Time
}

func (m *mem) Users(context.Context) ([]store.DirUser, time.Time, error) { return m.users, m.at, nil }
func (m *mem) PutUsers(_ context.Context, l []store.DirUser, at time.Time) error {
	m.users, m.at = l, at
	return nil
}
func (m *mem) Hosts(context.Context) ([]store.DirHost, error) { return m.hosts, nil }
func (m *mem) PutHosts(_ context.Context, l []store.DirHost, _ time.Time) error {
	m.hosts = l
	return nil
}

func config(addr string) Config {
	c := Defaults()
	c.Enabled, c.Domain, c.Servers, c.TLS, c.User, c.Password = true, "corp.local", []string{addr}, "none", "kyr", "gizli"
	return c
}

func TestSync(t *testing.T) {
	addr := fakeLDAP(t)
	m := &mem{hosts: []store.DirHost{{IP: "10.0.0.5", Name: "pc5"}, {IP: "10.0.0.2", Name: "dc1", OS: "Windows Server 2022"}}}
	s := &Service{Cfg: &conffile.File[Config]{Path: filepath.Join(t.TempDir(), "d.json"), Default: Defaults}, Store: m, Now: time.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if _, err := s.Cfg.Update(func(c *Config) error { *c = config(addr); return c.Normalize() }); err != nil {
		t.Fatal(err)
	}
	if err := s.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Servers(), " "); !strings.Contains(got, "127.0.0.1") || !strings.Contains(got, "10.0.0.2") || strings.Contains(got, "10.0.0.5") {
		t.Errorf("korunacak sunucular: %s", got)
	}
	if err := s.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ayse", `CORP\AYSE`, "ayse@corp.local", "CORP/ayse"} {
		if u, ok := s.User(n); !ok || u.Name != "Ayşe Yılmaz" || u.Department != "BT" || u.Disabled {
			t.Errorf("%s: %+v %v", n, u, ok)
		}
	}
	if u, _ := s.User("eski"); !u.Disabled {
		t.Error("kapalı hesap işaretlenmedi")
	}
	if st := s.Status(); st.Users != 2 || st.Err != "" || st.LastSync.IsZero() || st.Running {
		t.Errorf("%+v", st)
	}
	// Yanlış parola eski listeyi silmez.
	if _, err := s.Cfg.Update(func(c *Config) error { c.Password = "yanlis"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "sign-in refused") {
		t.Fatalf("yanlış parola: %v", err)
	}
	if st := s.Status(); st.Users != 2 || st.Err == "" {
		t.Errorf("%+v", st)
	}
	var none *Service
	if _, ok := none.User("x"); ok || none.Host("x") != "" {
		t.Error("nil servis")
	}
}

func TestLogNames(t *testing.T) {
	now := time.Now()
	m := &mem{hosts: []store.DirHost{{IP: "10.0.0.2", Name: "dc1", OS: "Windows Server 2022", Source: "ad"},
		{IP: "10.0.0.7", Name: "59d6ae9e-e761-41f1-a680-a7937c51627a", Source: "log"}}}
	seen := []store.DirHost{{IP: "10.0.0.2", Name: "sahte", Source: "log"}, {IP: "10.0.0.9", Name: "iMac\x00", OS: "Windows Server", Source: "log"},
		{IP: "10.0.0.8", Name: "678FAB2A-9686-4407-8153-1369b3a2da2c", Source: "log"}} // rastgele kimlik ad değildir
	var from []time.Time
	s := &Service{Cfg: &conffile.File[Config]{Path: filepath.Join(t.TempDir(), "d.json"), Default: Defaults}, Store: m, Now: func() time.Time { return now },
		Names: func(_ context.Context, f, _ time.Time) ([]store.DirHost, error) {
			from = append(from, f)
			return seen, nil
		}}
	run := func() {
		t.Helper()
		if err := s.collect(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.load(context.Background()); err != nil {
		t.Fatal(err)
	}
	run()
	if s.Host("10.0.0.2") != "dc1" || s.Host("10.0.0.9") != "iMac" || len(s.HostNames()) != 2 || len(m.hosts) != 1 {
		t.Errorf("%v %+v", s.HostNames(), m.hosts)
	}
	if got := strings.Join(s.Servers(), " "); got != "10.0.0.2" {
		t.Errorf("logdaki işletim sistemi adresi engelden korudu: %s", got)
	}
	run() // süresi dolmadan yeniden okunmaz
	now = now.Add(namesEvery)
	run() // değişmeyen ad yeniden yazılmaz
	if len(from) != 2 || !from[1].Equal(now.Add(-namesEvery-namesOverlap).UTC()) || len(m.hosts) != 0 {
		t.Errorf("%v %+v", from, m.hosts)
	}
	now = now.Add(namesEvery)
	seen[1].Name = "yeni"
	run()
	if s.Host("10.0.0.9") != "yeni" {
		t.Error("ad güncellenmedi")
	}
	s.namesAt = time.Time{}
	ok := s.Names
	s.Names = func(context.Context, time.Time, time.Time) ([]store.DirHost, error) { return nil, io.EOF }
	if s.collect(context.Background()) == nil {
		t.Error("hata yutuldu")
	}
	s.Names = ok
	run()
	if last := from[len(from)-1]; now.Sub(last) > 2*namesEvery {
		t.Errorf("hatadan sonra geniş aralık yinelendi: %s", last)
	}
}

func TestTestSteps(t *testing.T) {
	st := Test(context.Background(), config(fakeLDAP(t)))
	if len(st) != 3 || !st[2].OK || st[2].Detail != "2 / 1" {
		t.Fatalf("%+v", st)
	}
	c := config("127.0.0.1:1")
	if st = Test(context.Background(), c); len(st) != 2 || st[1].OK {
		t.Fatalf("%+v", st)
	}
}

func TestNormalize(t *testing.T) {
	c := config("dc1")
	c.Domain = " CORP.local "
	if err := c.Normalize(); err != nil || c.baseDN() != "DC=corp,DC=local" || c.bindName() != "kyr@corp.local" {
		t.Fatalf("%v %s %s", err, c.baseDN(), c.bindName())
	}
	for name, fn := range map[string]func(*Config){
		"parola": func(c *Config) { c.Password = "" }, "alan": func(c *Config) { c.Domain = "a b" }, "sunucu": func(c *Config) { c.Servers = []string{"x/y"} },
		"dns": func(c *Config) { c.DNSServers = []string{"dns1"} }, "tls": func(c *Config) { c.TLS = "" }, "ca": func(c *Config) { c.CA = "x" }, "dn": func(c *Config) { c.BaseDN = "bozuk" },
		"saat": func(c *Config) { c.Hours = 0 },
	} {
		c := config("dc1")
		fn(&c)
		if c.Normalize() == nil {
			t.Errorf("%s kabul edildi", name)
		}
	}
}
