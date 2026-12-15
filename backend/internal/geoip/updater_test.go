package geoip

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeImp struct {
	mu       sync.Mutex
	country  int
	asn      int
	block    chan struct{} // doluysa içe aktarma bu kanal kapanana dek bekler
	entered  chan struct{}
	failWith error
}

func (f *fakeImp) ImportCountry(ctx context.Context, rows func(emit func(CountryRow) error) error) (int, error) {
	f.wait()
	n := 0
	if err := rows(func(CountryRow) error { n++; return nil }); err != nil {
		return 0, err
	}
	f.mu.Lock()
	f.country++
	f.mu.Unlock()
	return n, f.failWith
}

func (f *fakeImp) ImportASN(ctx context.Context, rows func(emit func(ASNRow) error) error) (int, error) {
	f.wait()
	n := 0
	if err := rows(func(ASNRow) error { n++; return nil }); err != nil {
		return 0, err
	}
	f.mu.Lock()
	f.asn++
	f.mu.Unlock()
	return n, f.failWith
}

func (f *fakeImp) wait() {
	if f.entered != nil {
		select {
		case f.entered <- struct{}{}:
		default:
		}
	}
	if f.block != nil {
		<-f.block
	}
}

func readTD(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// dbipServer testdata dosyalarını yalnız months içindeki aylar için sunar; hits istek sayacıdır.
func dbipServer(t *testing.T, months map[string]bool, hits *atomic.Int64) *httptest.Server {
	t.Helper()
	files := map[string][]byte{
		"country": readTD(t, "dbip-country-lite-2026-12.csv.gz"),
		"asn":     readTD(t, "dbip-asn-lite-2026-12.csv.gz"),
		"city":    gz(t, readTD(t, "dbip-city-lite-2026-12.mmdb")),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		n := strings.TrimPrefix(r.URL.Path, "/")
		m := nameRe.FindStringSubmatch(n)
		if m == nil || !months[m[2]] {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(files[m[1]])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fixedClock(s string) func() time.Time {
	tm, _ := time.Parse("2006-01-02", s)
	return func() time.Time { return tm }
}

func newUpd(t *testing.T, imp Importer, auto bool, url string) *Updater {
	t.Helper()
	u := NewUpdater(t.TempDir(), imp, func(context.Context) bool { return auto }, fixedClock("2026-12-11"), url+"/", http.DefaultClient)
	t.Cleanup(u.Close)
	return u
}

func TestUpdater_DownloadsAllSets(t *testing.T) {
	srv := dbipServer(t, map[string]bool{"2026-12": true}, nil)
	imp := &fakeImp{}
	u := newUpd(t, imp, true, srv.URL)
	if u.City() != nil {
		t.Fatal("başlangıçta City nil olmalı")
	}
	if err := u.UpdateNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := u.Status()
	for _, s := range []Set{SetCountry, SetASN, SetCity} {
		ss := st.Sets[s]
		if ss.Version != "2026-12" || ss.LoadedAt == nil || ss.Size == 0 {
			t.Errorf("%s: %+v", s, ss)
		}
	}
	if st.Sets[SetCountry].Rows == 0 || st.Sets[SetASN].Rows == 0 {
		t.Errorf("rows: %+v", st.Sets)
	}
	if imp.country != 1 || imp.asn != 1 {
		t.Errorf("importer çağrıları: %d %d", imp.country, imp.asn)
	}
	if u.City() == nil || st.LastCheck == nil || st.LastError != "" || st.Running || !st.AutoUpdate {
		t.Errorf("status: %+v", st)
	}
	// Yeniden başlatma: durum state.json'dan gelir, city açılır.
	u2 := NewUpdater(u.dir, imp, nil, fixedClock("2026-12-11"), srv.URL, nil)
	defer u2.Close()
	if u2.Status().Sets[SetCountry].Version != "2026-12" || u2.City() == nil {
		t.Errorf("yeniden yükleme: %+v", u2.Status())
	}
}

func TestUpdater_FallsBackToPreviousMonth(t *testing.T) {
	srv := dbipServer(t, map[string]bool{"2026-11": true}, nil)
	u := newUpd(t, &fakeImp{}, true, srv.URL)
	if err := u.UpdateNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Set{SetCountry, SetASN, SetCity} {
		if v := u.Status().Sets[s].Version; v != "2026-11" {
			t.Errorf("%s sürüm %q", s, v)
		}
	}
}

func TestUpdater_CorruptDownloadKeepsOld(t *testing.T) {
	good := dbipServer(t, map[string]bool{"2026-12": true}, nil)
	var mode atomic.Value
	mode.Store("html")
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case "html":
			_, _ = w.Write([]byte("<html><body>hata</body></html>"))
		case "empty":
		case "trunc":
			b := readTD(t, "dbip-country-lite-2026-12.csv.gz")
			_, _ = w.Write(b[:len(b)/2])
		}
	}))
	defer bad.Close()

	imp := &fakeImp{}
	u := newUpd(t, imp, true, good.URL)
	if err := u.UpdateNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	oldCity := u.City()
	before := u.Status()
	u.baseURL = bad.URL + "/"
	for _, m := range []string{"html", "empty", "trunc"} {
		mode.Store(m)
		if err := u.UpdateNow(context.Background()); err == nil {
			t.Fatalf("%s: hata bekleniyordu", m)
		}
		st := u.Status()
		if st.LastError == "" {
			t.Errorf("%s: LastError boş", m)
		}
		for _, s := range []Set{SetCountry, SetASN, SetCity} {
			if st.Sets[s].Version != before.Sets[s].Version || st.Sets[s].Rows != before.Sets[s].Rows {
				t.Errorf("%s/%s değişti: %+v", m, s, st.Sets[s])
			}
		}
		if u.City() != oldCity {
			t.Errorf("%s: City değişti", m)
		}
	}
	if imp.country != 1 || imp.asn != 1 {
		t.Errorf("bozuk veri içe aktarıldı: %d %d", imp.country, imp.asn)
	}
	if ents, _ := os.ReadDir(filepath.Join(u.dir, "tmp")); len(ents) != 0 {
		t.Errorf("tmp temizlenmedi: %v", ents)
	}
}

func TestUpdater_SingleFlight(t *testing.T) {
	srv := dbipServer(t, map[string]bool{"2026-12": true}, nil)
	imp := &fakeImp{block: make(chan struct{}), entered: make(chan struct{}, 1)}
	u := newUpd(t, imp, true, srv.URL)
	done := make(chan error, 1)
	go func() { done <- u.UpdateNow(context.Background()) }()
	<-imp.entered
	if !u.Status().Running {
		t.Error("Running false")
	}
	if err := u.UpdateNow(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("ikinci çağrı: %v", err)
	}
	close(imp.block)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if u.Status().Running {
		t.Error("Running true kaldı")
	}
}

func TestUpdater_AutoOffSkipsRun(t *testing.T) {
	var hits atomic.Int64
	srv := dbipServer(t, map[string]bool{"2026-12": true}, &hits)
	u := newUpd(t, &fakeImp{}, false, srv.URL)
	u.Interval = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	u.Run(ctx)
	if hits.Load() != 0 {
		t.Errorf("auto kapalıyken %d istek", hits.Load())
	}
}

func TestUpdater_RunUpdatesOnlyWhenStale(t *testing.T) {
	var hits atomic.Int64
	srv := dbipServer(t, map[string]bool{"2026-11": true}, &hits) // bu ay (2026-12) henüz yok
	u := newUpd(t, &fakeImp{}, true, srv.URL)
	u.Interval = 5 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	u.Run(ctx)
	if v := u.Status().Sets[SetCountry].Version; v != "2026-11" {
		t.Fatalf("sürüm %q", v)
	}
	// İlk turda: 3 set x (2026-12 404 + 2026-11 200) = 6 istek; sonraki turlar yalnız 404 yoklar,
	// sürüm zaten güncel olduğundan gövde indirilmez.
	got := hits.Load()
	if got < 6 {
		t.Fatalf("istek sayısı %d", got)
	}
	if u.imp.(*fakeImp).country != 1 {
		t.Errorf("country %d kez içe aktarıldı", u.imp.(*fakeImp).country)
	}
}

func TestUpdater_UploadNames(t *testing.T) {
	cases := []struct {
		name string
		file string // testdata kaynağı
		gzip bool
		ok   bool
		bad  error
	}{
		{"dbip-country-lite-2026-12.csv.gz", "dbip-country-lite-2026-12.csv.gz", false, true, nil},
		{"dbip-asn-lite-2026-12.csv.gz", "dbip-asn-lite-2026-12.csv.gz", false, true, nil},
		{"dbip-city-lite-2026-12.mmdb", "dbip-city-lite-2026-12.mmdb", false, true, nil},
		{"dbip-city-lite-2026-12.mmdb.gz", "dbip-city-lite-2026-12.mmdb", true, true, nil},
		{"dbip-country-lite-2026-12.csv", "dbip-country-lite-2026-12.csv.gz", false, true, nil}, // düz CSV
		{"foo.csv", "dbip-country-lite-2026-12.csv.gz", false, false, ErrBadName},
		{"dbip-country-lite-2026-1.csv.gz", "dbip-country-lite-2026-12.csv.gz", false, false, ErrBadName},
		{"../dbip-country-lite-2026-12.csv.gz", "dbip-country-lite-2026-12.csv.gz", false, false, ErrBadName},
		{"dbip-city-lite-2026-12.csv", "dbip-country-lite-2026-12.csv.gz", false, false, ErrBadName},
		{"dbip-country-lite-2026-12.mmdb", "dbip-city-lite-2026-12.mmdb", false, false, ErrBadName},
		{"dbip-country-lite-2026-12.csv.gz", "dbip-city-lite-2026-12.mmdb", false, false, &ValidationError{}},
		{"dbip-city-lite-2026-12.mmdb", "dbip-country-lite-2026-12.csv.gz", false, false, &ValidationError{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := newUpd(t, &fakeImp{}, false, "http://127.0.0.1:1")
			data := readTD(t, c.file)
			if c.name == "dbip-country-lite-2026-12.csv" {
				data = gunzip(t, data)
			}
			if c.gzip {
				data = gz(t, data)
			}
			err := u.Upload(context.Background(), c.name, strings.NewReader(string(data)))
			switch {
			case c.ok && err != nil:
				t.Fatal(err)
			case !c.ok && err == nil:
				t.Fatal("hata bekleniyordu")
			case c.bad == ErrBadName && !errors.Is(err, ErrBadName):
				t.Fatalf("ErrBadName bekleniyordu: %v", err)
			}
			if _, isVal := c.bad.(*ValidationError); isVal {
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("ValidationError bekleniyordu: %v", err)
				}
			}
			if c.ok {
				set := Set(strings.Split(c.name, "-")[1])
				if v := u.Status().Sets[set].Version; v != "2026-12" {
					t.Errorf("sürüm %q", v)
				}
				if set == SetCity && u.City() == nil {
					t.Error("City nil")
				}
			} else {
				for s, ss := range u.Status().Sets {
					if ss.Version != "" {
						t.Errorf("%s değişti: %+v", s, ss)
					}
				}
			}
		})
	}
}

func TestUpdater_AutoRunWaitsForDictsReady(t *testing.T) {
	var hits atomic.Int64
	srv := dbipServer(t, map[string]bool{"2026-12": true}, &hits)
	imp := &fakeImp{}
	u := newUpd(t, imp, true, srv.URL)
	var ready atomic.Bool
	u.SetReadyFunc(ready.Load)
	u.Interval = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { u.Run(ctx); close(done) }()
	time.Sleep(150 * time.Millisecond)
	if hits.Load() != 0 || imp.country != 0 {
		t.Fatalf("sözlükler hazır değilken içe aktarma: hits=%d country=%d", hits.Load(), imp.country)
	}
	ready.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && u.Status().Sets[SetCountry].Version == "" {
		time.Sleep(20 * time.Millisecond)
	}
	if v := u.Status().Sets[SetCountry].Version; v != "2026-12" {
		t.Fatalf("hazır olduktan sonra içe aktarılmadı: %q", v)
	}
	cancel()
	<-done
}

func TestUpdater_ManualBeforeDictsReady(t *testing.T) {
	var hits atomic.Int64
	srv := dbipServer(t, map[string]bool{"2026-12": true}, &hits)
	u := newUpd(t, &fakeImp{}, true, srv.URL)
	u.SetReadyFunc(func() bool { return false })
	if err := u.Start(context.Background()); !errors.Is(err, ErrNotReady) {
		t.Errorf("Start: %v", err)
	}
	if err := u.Upload(context.Background(), "dbip-country-lite-2026-12.csv.gz", bytes.NewReader(nil)); !errors.Is(err, ErrNotReady) {
		t.Errorf("Upload: %v", err)
	}
	if err := u.UpdateNow(context.Background()); !errors.Is(err, ErrNotReady) {
		t.Errorf("UpdateNow: %v", err)
	}
	if u.Status().Running || hits.Load() != 0 {
		t.Errorf("running=%v hits=%d", u.Status().Running, hits.Load())
	}
}

func TestNewUpdater_SweepsTmpDir(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "country-123"), []byte("yetim"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := NewUpdater(dir, &fakeImp{}, nil, fixedClock("2026-12-11"), "http://x/", nil)
	t.Cleanup(u.Close)
	if _, err := os.Stat(filepath.Join(tmp, "country-123")); !os.IsNotExist(err) {
		t.Fatalf("yetim dosya silinmedi: %v", err)
	}
	if st, err := os.Stat(tmp); err != nil || !st.IsDir() {
		t.Fatalf("tmp dizini yeniden yaratılmadı: %v", err)
	}
}

func TestUpdater_RemovesCSVAfterImport(t *testing.T) {
	srv := dbipServer(t, map[string]bool{"2026-12": true}, nil)
	u := newUpd(t, &fakeImp{}, true, srv.URL)
	if err := u.UpdateNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"country.csv.gz", "asn.csv.gz", "country.csv", "asn.csv"} {
		if _, err := os.Stat(filepath.Join(u.dir, n)); !os.IsNotExist(err) {
			t.Errorf("%s kalmamalıydı: %v", n, err)
		}
	}
	if st := u.Status(); st.Sets[SetCountry].Size == 0 {
		t.Errorf("boyut kaydı kayboldu: %+v", st.Sets[SetCountry])
	}
}
