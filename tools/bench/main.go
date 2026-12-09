// bench: kyr-analyzer API'sinin hız hedeflerini (spec 10) uçtan uca HTTP ile ölçer.
//
//	go run . -addr http://127.0.0.1:18080 -n 50      (parola: KYR_BENCH_PASSWORD)
//	go run . -migrate                                (kyr_bench veritabanını kurar)
//
// Pencereler duvar saatine değil çıpaya (tohumun başladığı an) bağlıdır: -anchor
// (unix ms), yoksa .bin/anchor (bench-seed yazar), yoksa kyr_bench.logs max(ts).
// Her senaryo [çıpa-süre, çıpa) açık from/to gönderir; pencere satır sayıları
// yazdırılır ve 24sa penceresi 3 M satırın altındaysa ölçüm FAIL olur.
//
// Her senaryo için ilk istek (soğuk) ayrı yazılır, ardından -n istekten
// p50/p95/max hesaplanır; p95 hedefi aşan veya hata alan senaryo FAIL'dir ve
// herhangi bir FAIL varsa çıkış kodu 1'dir.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/migrations"
)

// Hız hedefleri (spec 10).
const (
	target24h  = 300 * time.Millisecond
	target30d  = 2 * time.Second
	targetLogs = time.Second
)

// scenario tek bir ölçüm senaryosudur; query her zaman çıpa (anchor) ile biten
// açık from/to üretir (duvar saatine bağlı değildir).
type scenario struct {
	name   string
	path   string
	win    string        // pencere etiketi ("24sa", "30g")
	dur    time.Duration // pencere uzunluğu
	query  func(anchor time.Time) url.Values
	target time.Duration
}

// window [anchor-d, anchor) aralığını açık from/to (unix ms) olarak verir.
// Tohum verisi anchor'a göre üretildiğinden pencere her zaman dolu veriye oturur.
func window(anchor time.Time, d time.Duration, kv ...string) url.Values {
	v := url.Values{
		"from": {strconv.FormatInt(anchor.Add(-d).UnixMilli(), 10)},
		"to":   {strconv.FormatInt(anchor.UnixMilli(), 10)},
	}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v
}

// scenarios brief'teki senaryo listesidir.
func scenarios() []scenario {
	var out []scenario
	for _, w := range []struct {
		label  string
		d      time.Duration
		target time.Duration
	}{{"24sa", 24 * time.Hour, target24h}, {"30g", 30 * 24 * time.Hour, target30d}} {
		w := w
		add := func(name, path string, kv ...string) {
			out = append(out, scenario{
				name: w.label + " " + name, path: path, target: w.target, win: w.label, dur: w.d,
				query: func(anchor time.Time) url.Values { return window(anchor, w.d, kv...) },
			})
		}
		add("summary", "/api/stats/summary")
		add("timeseries group=action", "/api/stats/timeseries", "group", "action")
		for _, dim := range []string{"srcip", "dstip", "app", "dstcountry"} {
			add("top dim="+dim, "/api/stats/top", "dim", dim)
		}
		add("threats/top dim=signature", "/api/threats/top", "dim", "signature")
	}
	logs := func(name string, kv ...string) {
		kv = append([]string{"limit", "100"}, kv...)
		out = append(out, scenario{
			name: "logs 24sa " + name, path: "/api/logs", target: targetLogs, win: "24sa", dur: 24 * time.Hour,
			query: func(anchor time.Time) url.Values { return window(anchor, 24*time.Hour, kv...) },
		})
	}
	logs("filtresiz")
	logs("f=srcip:10.0.0.0/24", "f", "srcip:10.0.0.0/24")
	logs("f=action:deny", "f", "action:deny")
	logs("q=site1234.example.com", "q", "site1234.example.com")
	return out
}

// windowCount bir pencerenin API'den okunan satır sayısıdır.
type windowCount struct {
	Label string
	Rows  uint64
}

// minRows24h 24 saatlik pencerenin geçerli sayılması için asgari satırdır.
const minRows24h = 3_000_000

// checkWindows 24sa penceresi min'den azsa hata verir (boş pencere sahte PASS üretmesin).
func checkWindows(cs []windowCount, min uint64) error {
	for _, c := range cs {
		if c.Label == "24sa" && c.Rows < min {
			return fmt.Errorf("24sa penceresinde %d satır var, en az %d gerekli (çıpa/tohum uyumsuz olabilir)", c.Rows, min)
		}
	}
	return nil
}

// resolveAnchor çıpayı (unix ms) belirler: -anchor bayrağı, yoksa dosya, yoksa
// ClickHouse'tan max(ts); hiçbiri yoksa -anchor istenir.
func resolveAnchor(flagVal int64, file string, fromCH func() (int64, error)) (int64, error) {
	if flagVal > 0 {
		return flagVal, nil
	}
	if b, err := os.ReadFile(file); err == nil {
		a, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil || a <= 0 {
			return 0, fmt.Errorf("%s çözülemedi: %q", file, strings.TrimSpace(string(b)))
		}
		return a, nil
	}
	var chErr error
	if fromCH != nil {
		a, err := fromCH()
		if err == nil && a > 0 {
			return a, nil
		}
		chErr = err
		if err == nil {
			chErr = errors.New("kyr_bench.logs boş")
		}
	}
	return 0, fmt.Errorf("çıpa belirlenemedi (%s yok, ClickHouse: %v); -anchor <unix ms> verin", file, chErr)
}

// maxTS kyr_bench.logs içindeki en büyük ts'yi unix ms olarak okur.
func maxTS(addr, db, user string) func() (int64, error) {
	return func() (int64, error) {
		pw := os.Getenv("CLICKHOUSE_PASSWORD")
		if pw == "" {
			return 0, errors.New("CLICKHOUSE_PASSWORD yok")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := open(ctx, addr, db, user, pw)
		if err != nil {
			return 0, err
		}
		defer conn.Close()
		var ms int64
		if err := conn.QueryRow(ctx, "SELECT toUnixTimestamp64Milli(max(ts)) FROM logs").Scan(&ms); err != nil {
			return 0, err
		}
		return ms, nil
	}
}

// percentile sıralı ds içinde en yakın-sıra (nearest-rank) yüzdeliğidir.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p/100*float64(len(sorted)) + 0.999999)
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// result bir senaryonun ölçüm sonucudur.
type result struct {
	sc            scenario
	first         time.Duration
	p50, p95, max time.Duration
	source        string
	err           error
}

func (r result) pass() bool { return r.err == nil && r.p95 < r.sc.target }

// summarize süreleri sıralar ve p50/p95/max'ı doldurur.
func (r *result) summarize(ds []time.Duration) {
	s := append([]time.Duration(nil), ds...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	r.p50, r.p95 = percentile(s, 50), percentile(s, 95)
	if len(s) > 0 {
		r.max = s[len(s)-1]
	}
}

type client struct {
	base string
	http *http.Client
}

func (c *client) login(user, password string) error {
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	resp, err := c.http.Post(c.base+"/api/auth/login", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("giriş başarısız: HTTP %d", resp.StatusCode)
	}
	return nil
}

// get isteği yapar, gövdeyi tamamen okur (JSON çözer) ve süreyi döndürür.
func (c *client) get(path string, q url.Values) (time.Duration, string, error) {
	start := time.Now()
	resp, err := c.http.Get(c.base + path + "?" + q.Encode())
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	var env struct {
		Meta *struct {
			Source string `json:"source"`
		} `json:"meta"`
		Error string `json:"error"`
	}
	err = json.NewDecoder(resp.Body).Decode(&env)
	d := time.Since(start)
	if resp.StatusCode != http.StatusOK {
		return d, "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, env.Error)
	}
	if err != nil {
		return d, "", fmt.Errorf("yanıt çözülemedi: %w", err)
	}
	src := "raw"
	if env.Meta != nil {
		src = env.Meta.Source
	}
	return d, src, nil
}

// rows pencerenin satır sayısını /api/stats/summary'den okur.
func (c *client) rows(anchor time.Time, d time.Duration) (uint64, error) {
	resp, err := c.http.Get(c.base + "/api/stats/summary?" + window(anchor, d).Encode())
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var env struct {
		Data struct {
			Logs uint64 `json:"logs"`
		} `json:"data"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil && resp.StatusCode == http.StatusOK {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d: %s", resp.StatusCode, env.Error)
	}
	return env.Data.Logs, nil
}

func run(c *client, sc scenario, anchor time.Time, n int) result {
	r := result{sc: sc}
	var err error
	if r.first, r.source, err = c.get(sc.path, sc.query(anchor)); err != nil {
		r.err = err
		return r
	}
	ds := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		d, _, err := c.get(sc.path, sc.query(anchor))
		if err != nil {
			r.err = err
			return r
		}
		ds = append(ds, d)
	}
	r.summarize(ds)
	return r
}

func ms(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) }

// printTable sonuç tablosunu yazar ve FAIL sayısını döndürür.
func printTable(w io.Writer, rs []result) int {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "senaryo\tkaynak\tilk ms\tp50 ms\tp95 ms\tmax ms\thedef ms\tsonuç")
	fails := 0
	for _, r := range rs {
		verdict := "PASS"
		if !r.pass() {
			verdict = "FAIL"
			fails++
		}
		if r.err != nil {
			verdict += " (" + r.err.Error() + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.sc.name, r.source, ms(r.first),
			ms(r.p50), ms(r.p95), ms(r.max), ms(r.sc.target), verdict)
	}
	_ = tw.Flush()
	return fails
}

// open ClickHouse'a bağlanır ve ping atar.
func open(ctx context.Context, addr, db, user, pw string) (driver.Conn, error) {
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{addr}, Auth: clickhouse.Auth{Database: db, Username: user, Password: pw},
	})
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// splitStatements store.splitStatements ile aynı kuraldır (";\n" ile bölme,
// yalnızca yorum içeren parçaları atlama). backend/internal/store başka
// modülden içe aktarılamadığı (Go internal kuralı) için burada tekrarlanır.
func splitStatements(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, chunk := range strings.Split(s+"\n", ";\n") {
		only := true
		for _, l := range strings.Split(chunk, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "--") {
				only = false
				break
			}
		}
		if !only {
			out = append(out, strings.TrimSpace(chunk))
		}
	}
	return out
}

// migrate kyr_bench veritabanını oluşturur ve backend migration'larını
// (migrations.FS) store.Migrate ile aynı biçimde uygular: schema_migrations
// kayıtları API'nin bekleyen migration denetimini (PendingMigrations) geçirir.
func migrate(addr, db, user string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pw := os.Getenv("CLICKHOUSE_PASSWORD")
	if pw == "" {
		return errors.New("CLICKHOUSE_PASSWORD gerekli")
	}
	if db == "" || strings.ContainsFunc(db, func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		return fmt.Errorf("geçersiz veritabanı adı: %q", db)
	}
	boot, err := open(ctx, addr, "default", user, pw)
	if err != nil {
		return err
	}
	err = boot.Exec(ctx, "CREATE DATABASE IF NOT EXISTS "+db)
	_ = boot.Close()
	if err != nil {
		return fmt.Errorf("veritabanı oluşturulamadı: %w", err)
	}
	conn, err := open(ctx, addr, db, user, pw)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version String, applied_at DateTime) ENGINE = MergeTree ORDER BY version"); err != nil {
		return err
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM schema_migrations").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%s zaten kurulu (%d sürüm); önce make bench-clean", db, n)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		b, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			return err
		}
		for i, stmt := range splitStatements(string(b)) {
			if err := conn.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("%s ifade %d: %w", f, i+1, err)
			}
		}
		if err := conn.Exec(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES (?, now())", f); err != nil {
			return err
		}
	}
	fmt.Printf("%s: uygulanan migration'lar: %v\n", db, files)
	return nil
}

func main() {
	addr := flag.String("addr", "http://127.0.0.1:18080", "API taban adresi")
	user := flag.String("user", "admin", "API kullanıcı adı")
	password := flag.String("password", os.Getenv("KYR_BENCH_PASSWORD"), "API parolası (varsayılan env KYR_BENCH_PASSWORD)")
	n := flag.Int("n", 50, "senaryo başına ölçülen istek (ilk istek hariç)")
	only := flag.String("only", "", "yalnız adı bu metni içeren senaryolar")
	doMigrate := flag.Bool("migrate", false, "ölçüm yerine kyr_bench şemasını kur")
	chAddr := flag.String("ch-addr", "127.0.0.1:19000", "ClickHouse native adresi (-migrate)")
	chDB := flag.String("ch-db", "kyr_bench", "veritabanı (-migrate)")
	chUser := flag.String("ch-user", "kyr", "ClickHouse kullanıcısı (-migrate)")
	anchorFlag := flag.Int64("anchor", 0, "ölçüm penceresinin bitişi, unix ms (varsayılan: .bin/anchor dosyası, yoksa kyr_bench.logs max(ts))")
	anchorFile := flag.String("anchor-file", ".bin/anchor", "bench-seed'in yazdığı çıpa dosyası")
	minRows := flag.Uint64("min-rows-24h", minRows24h, "24sa penceresi için asgari satır; altında ölçüm FAIL")
	flag.Parse()

	if *doMigrate {
		if err := migrate(*chAddr, *chDB, *chUser); err != nil {
			fmt.Fprintln(os.Stderr, "migrate:", err)
			os.Exit(1)
		}
		return
	}
	if *password == "" || *n < 1 {
		fmt.Fprintln(os.Stderr, "parola (KYR_BENCH_PASSWORD) ve n >= 1 gerekli")
		os.Exit(2)
	}
	jar, _ := cookiejar.New(nil)
	c := &client{base: strings.TrimRight(*addr, "/"), http: &http.Client{Jar: jar, Timeout: 60 * time.Second}}
	if err := c.login(*user, *password); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	av, err := resolveAnchor(*anchorFlag, *anchorFile, maxTS(*chAddr, *chDB, *chUser))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	anchor := time.UnixMilli(av)
	fmt.Printf("çıpa: %s (%d)\n", anchor.UTC().Format(time.RFC3339), av)

	var picked []scenario
	for _, sc := range scenarios() {
		if *only == "" || strings.Contains(sc.name, *only) {
			picked = append(picked, sc)
		}
	}
	// Her pencerenin satır sayısı: boş pencere sahte PASS üretmesin.
	var counts []windowCount
	seen := map[string]bool{}
	for _, sc := range picked {
		if seen[sc.win] {
			continue
		}
		seen[sc.win] = true
		rows, err := c.rows(anchor, sc.dur)
		if err != nil {
			fmt.Fprintln(os.Stderr, "pencere satır sayısı:", err)
			os.Exit(1)
		}
		counts = append(counts, windowCount{sc.win, rows})
		fmt.Printf("pencere %s: %d satır\n", sc.win, rows)
	}
	if err := checkWindows(counts, *minRows); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	var rs []result
	for _, sc := range picked {
		rs = append(rs, run(c, sc, anchor, *n))
	}
	if printTable(os.Stdout, rs) > 0 {
		os.Exit(1)
	}
}
