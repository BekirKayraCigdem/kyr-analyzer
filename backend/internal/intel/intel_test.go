package intel

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/conffile"
)

func TestParse(t *testing.T) {
	e, err := Parse([]byte("# başlık\n; yorum\n6.6.6.6\n6.6.6.6 # yinelenen\n5.5.5.0/24 ; SBL1\n7.7.7.7:443\n{\"cidr\":\"1.10.16.0/20\",\"sblid\":\"x\"}\n{\"type\":\"metadata\",\"records\":1}\n0.0.0.0 Kotu.example\n*.alt.example\n2001:db8::/32\n" +
		"10.0.0.5\n192.168.0.0/16\n0.0.0.0/0\n8.0.0.0/7\n127.0.0.1\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range e.Nets {
		got = append(got, p.String())
	}
	got = append(got, e.Domains...)
	slices.Sort(got)
	want := "1.10.16.0/20 2001:db8::/32 5.5.5.0/24 6.6.6.6/32 7.7.7.7/32 alt.example kotu.example"
	if strings.Join(got, " ") != want {
		t.Errorf("%v", got)
	}
	if e, err := Parse([]byte("# liste şu an boş\n")); err != nil || e.Len() != 0 {
		t.Errorf("yalnız yorum içeren liste geçerlidir: %v %v", e, err)
	}
	for _, bad := range []string{"", "\n", "<html>\n<body>\n<h1>Hata sayfası</h1>\nexample.com\n</html>", "1.2.3.4,x,y\n\"a\",\"b\""} {
		if e, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%q kabul edildi: %+v", bad, e)
		}
	}
}

func TestSet(t *testing.T) {
	s := newSet()
	p := netip.MustParsePrefix
	s.add("A", Attacker, Entries{Nets: []netip.Prefix{p("6.6.6.6/32")}, Domains: []string{"kotu.example"}})
	s.add("B", Botnet, Entries{Nets: []netip.Prefix{p("6.6.0.0/16"), p("2001:db8::/32")}})
	m, ok := s.IP(netip.MustParseAddr("::ffff:6.6.6.6"))
	if !ok || m.Kind != Botnet || len(m.Lists) != 2 {
		t.Errorf("%+v", m)
	}
	if m, ok := s.IP(netip.MustParseAddr("6.6.1.1")); !ok || len(m.Lists) != 1 {
		t.Errorf("%+v", m)
	}
	if _, ok := s.IP(netip.MustParseAddr("2001:db8::1")); !ok {
		t.Error("IPv6 ağı")
	}
	for h, want := range map[string]bool{"kotu.example": true, "A.B.Kotu.example.": true, "iyikotu.example": false, "example": false, "": false} {
		if _, ok := s.Host(h); ok != want {
			t.Errorf("%q: %v", h, ok)
		}
	}
	var none *Set
	if _, ok := none.IP(netip.MustParseAddr("6.6.6.6")); ok || !none.Empty() {
		t.Error("nil küme boştur")
	}
}

type web struct {
	mu   sync.Mutex
	body string
	code int
	hits int
}

func (w *web) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hits++
	rec := httptest.NewRecorder()
	rec.WriteHeader(w.code)
	rec.Body.WriteString(w.body)
	return rec.Result(), nil
}

func TestService(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	now := time.Now().Add(time.Minute)
	net := &web{body: "6.6.6.6\n", code: 200}
	open := func() *Service {
		s := &Service{Cfg: &conffile.File[Config]{Path: filepath.Join(dir, "intel.json"), Default: Defaults}, Dir: dir,
			Client: &http.Client{Transport: net}, Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}
		s.init()
		s.load()
		return s
	}
	s := open()
	listed := func(ip string) bool { _, ok := s.Set().IP(netip.MustParseAddr(ip)); return ok }
	find := func(id string) ListStatus {
		st, err := s.Status()
		if err != nil {
			t.Fatal(err)
		}
		return st.Lists[slices.IndexFunc(st.Lists, func(l ListStatus) bool { return l.ID == id })]
	}
	s.update(ctx, false)
	if !listed("6.6.6.6") || net.hits != 4 || find("feodo").Entries != 1 || find("tor").Entries != 0 {
		t.Fatalf("ilk indirme: %d istek, %+v", net.hits, find("feodo"))
	}
	// Süresi dolmadan, elle istense bile yeniden indirilmez; diskteki kopya yeniden başlatmada kullanılır.
	s.update(ctx, true)
	if s = open(); net.hits != 4 || !listed("6.6.6.6") {
		t.Errorf("%d istek", net.hits)
	}
	// Bozuk yanıt eldeki listeyi silmez.
	now = now.Add(25 * time.Hour)
	net.body, net.code = "bakım", 503
	s.update(ctx, false)
	if f := find("feodo"); !listed("6.6.6.6") || f.Error == "" || f.Entries != 1 {
		t.Errorf("%+v", f)
	}
	hits := net.hits
	if s.update(ctx, false); net.hits != hits {
		t.Error("hata sonrası bir saat beklenmeli")
	}

	// Özel liste: anahtar taşıyan adres durumda görünmez, hata metnine girmez.
	for _, u := range []string{"http://x.example/l", "file:///etc/passwd", "https://", "https://u:p@x.example/"} {
		if err := s.Add("x", u); err == nil {
			t.Errorf("%q kabul edildi", u)
		}
	}
	if err := s.Add("Özel", "https://feed.example/GIZLI/list.txt"); err != nil {
		t.Fatal(err)
	}
	if s.Add("özel", "https://feed.example/2") == nil {
		t.Error("aynı ad iki kez eklenemez")
	}
	net.body, net.code = "kotu.example\n", 200
	s.update(ctx, false)
	st, _ := s.Status()
	c := st.Lists[len(st.Lists)-1]
	if m, ok := s.Set().Host("www.kotu.example"); !ok || m.Kind != Custom || c.Host != "feed.example" || c.Entries != 1 {
		t.Errorf("%+v %+v", m, c)
	}
	if err := s.Configure(true, map[string]bool{c.ID: false}); err != nil || s.Set().HasDomains() {
		t.Errorf("kapatılan liste eşleşmemeli: %v", err)
	}
	if s.Configure(true, map[string]bool{"yok": true}) != ErrNotFound || s.Remove("feodo") != ErrNotFound {
		t.Error("bilinmeyen liste")
	}
	if err := s.Remove(c.ID); err != nil || len(s.Set().domains) != 0 {
		t.Error(err)
	}
	if err := s.Configure(false, nil); err != nil || !s.Set().Empty() {
		t.Error("özellik kapalıyken eşleşme olmamalı")
	}
	hits, now = net.hits, now.Add(48*time.Hour)
	if s.update(ctx, true); net.hits != hits {
		t.Error("özellik kapalıyken indirme yapılmamalı")
	}
}

// Küme kurulurken özellik kapatılırsa eski ayarla kurulan küme geri gelmemeli.
func TestDisableDuringRebuild(t *testing.T) {
	dir := t.TempDir()
	s := &Service{Cfg: &conffile.File[Config]{Path: filepath.Join(dir, "intel.json"), Default: Defaults}, Dir: dir, Now: time.Now, Log: slog.New(slog.DiscardHandler)}
	s.init()
	e, err := Parse([]byte("6.6.6.0/24\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range Builtin {
		s.state[l.ID] = &listState{entries: e}
	}
	if err := s.Configure(true, nil); err != nil || s.Set().Empty() {
		t.Fatalf("açılış: %v", err)
	}
	s.mu.Lock() // kurulum ayarı okur, listeleri beklerken durur
	var wg sync.WaitGroup
	wg.Go(s.rebuild)
	time.Sleep(50 * time.Millisecond)
	wg.Go(func() {
		if err := s.Configure(false, nil); err != nil {
			t.Error(err)
		}
	})
	time.Sleep(50 * time.Millisecond)
	s.mu.Unlock()
	wg.Wait()
	if !s.Set().Empty() {
		t.Error("özellik kapalıyken küme dolu")
	}
}
