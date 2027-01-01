package report

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

type fakeSource struct {
	oldest time.Time
	rows   int
	err    error
	calls  []string
	sums   []query.Filter
}

func (f *fakeSource) Summary(_ context.Context, q query.Filter, _ query.Source) (store.Summary, error) {
	f.sums = append(f.sums, q)
	return store.Summary{Logs: 1000, Blocked: 400, Threats: 3, SentBytes: 5000}, f.err
}
func (f *fakeSource) Timeseries(_ context.Context, q query.Filter, _ query.Source, step time.Duration, group string) ([]store.SeriesPoint, error) {
	t := q.From.Truncate(step).Add(step)
	return []store.SeriesPoint{{T: t, Key: "deny", Logs: 40}, {T: t, Key: "accept", Logs: 60}}, nil
}
func (f *fakeSource) Top(_ context.Context, _ query.Filter, _ query.Source, dim, _ string, _ int) ([]store.TopRow, error) {
	f.calls = append(f.calls, dim)
	return []store.TopRow{{Key: "Reserved", Logs: 10}, {Key: "deny", Logs: 5}}, nil
}
func (f *fakeSource) ThreatTop(_ context.Context, _ query.Filter, _ query.Source, dim string, _ int) ([]store.TopRow, error) {
	return []store.TopRow{{Key: "critical", Logs: 3}}, nil
}
func (f *fakeSource) SearchLogs(_ context.Context, q store.LogQuery) (store.LogPage, error) {
	n := min(q.Limit, f.rows)
	f.rows -= n
	p := store.LogPage{}
	for range n {
		p.Rows = append(p.Rows, map[string]any{"ts": int64(1), "type": "traffic", "srcip": "fe80::1", "srcport": uint16(53), "action": "deny", "msg": "şğıİ \U0001F600\x00"})
	}
	if f.rows > 0 {
		p.Next = "x"
	}
	return p, nil
}
func (f *fakeSource) Devices(context.Context, time.Time) ([]store.DeviceRow, error) {
	return []store.DeviceRow{{Devid: "FG1", Devname: "Merkez"}}, nil
}
func (f *fakeSource) System(context.Context, time.Time) (store.SystemInfo, error) {
	return store.SystemInfo{OldestLog: f.oldest}, nil
}
func (f *fakeSource) Anomalies(context.Context, time.Time, time.Time, []string, int) ([]store.Anomaly, error) {
	return []store.Anomaly{{ID: "a", Kind: "port_scan", Entity: "10.0.0.9", Severity: "high", Status: "open", Observed: 50, FirstSeen: now, LastSeen: now}}, nil
}

func (f *fakeSource) ThreatCountries(_ context.Context, _ query.Filter, _ query.Source, side string) ([]store.CountryRow, error) {
	return []store.CountryRow{{CC: "DE", Events: 9, Blocked: 4}, {CC: "ZZ", Events: 1}}, nil
}
func (f *fakeSource) ThreatFlows(context.Context, query.Filter, query.Source, bool, int) ([]store.ThreatFlow, error) {
	return []store.ThreatFlow{{Src: "1.2.3.4", Dst: "10.0.0.9", Signature: "Log4j", Severity: "critical", Events: 4, Passed: 1}, {Severity: "info"}}, nil
}
func (f *fakeSource) DeniedPorts(context.Context, query.Filter, int) ([]store.PortRow, error) {
	return []store.PortRow{{Port: 445, Service: "SMB", Top: "10.0.0.9", Count: 40, Sources: 3}}, nil
}
func (f *fakeSource) AdminActivity(context.Context, query.Filter, int) ([]store.AdminRow, error) {
	return []store.AdminRow{{User: "admin", Source: "10.0.0.9", Kind: "config", Path: "firewall.policy", Count: 2, Last: now}, {Kind: "login_failed", Last: now}, {Kind: "login", Last: now}}, nil
}
func (f *fakeSource) WebKinds(context.Context, query.Filter) (map[string]uint64, error) {
	return map[string]uint64{"web": 10, "dns": 5, "traffic": 3}, nil
}
func (f *fakeSource) WebURLs(context.Context, store.WebQuery, int) ([]store.WebURL, error) {
	return []store.WebURL{{URL: "ornek.com/spor", Count: 5, Users: 1}, {URL: "ornek.com/x", Count: 1, Blocked: 1}}, nil
}
func (f *fakeSource) ThreatUsers(context.Context, query.Filter, query.Source, int) ([]store.ThreatUser, error) {
	f.calls = append(f.calls, "threatusers")
	return []store.ThreatUser{{Key: "ayse", Events: 9, Blocked: 8, Passed: 1, Signature: "TikTok"}, {Key: "10.0.0.9", Events: 2}}, nil
}
func (f *fakeSource) WebTotals(context.Context, store.WebQuery) (store.WebRow, error) {
	return store.WebRow{Count: 10, Sites: 2, Users: 1}, nil
}
func (f *fakeSource) WebTop(_ context.Context, q store.WebQuery, dim string, _ bool, _ int) ([]store.WebRow, error) {
	f.calls = append(f.calls, "web:"+q.Kind+":"+dim)
	key := map[string]string{"site": "ornek.com", "who": "ayse", "cat": "News"}[dim]
	return []store.WebRow{{Key: key, Count: 7, Blocked: 1, Users: 1, Sites: 2, Sent: 1000, Rcvd: 5000, Cat: "News", IPs: []string{"10.0.0.5"}, Last: now}}, nil
}

func (f *fakeSource) Exposed(_ context.Context, from, to time.Time, _ []string) ([]store.ExposedService, map[string]time.Time, error) {
	f.calls = append(f.calls, "exposed")
	return []store.ExposedService{{Devid: "FG1", IP: "10.0.0.7", Port: 443, Services: []string{"HTTPS"}, Public: []string{"203.0.113.5:443"}, Answered: 90, Srcs: 40, First: now.AddDate(0, 0, -60)},
		{Devid: "FG1", IP: "10.0.0.9", Port: 3389, Public: []string{"203.0.113.5:50389"}, Answered: 5, Srcs: 3, Attacks: 4, AttacksPassed: 1, First: now.AddDate(0, 0, -2)},
		{Devid: "FG1", Local: true, IP: "203.0.113.5", Port: 22, First: now.AddDate(0, 0, -60)}}, map[string]time.Time{"FG1": now.AddDate(0, 0, -60)}, nil
}
func (f *fakeSource) ThreatIPs(context.Context, query.Filter, query.Source, int) ([]store.ThreatIP, error) {
	f.calls = append(f.calls, "threatips")
	return []store.ThreatIP{{IP: "10.0.0.11", AsSrc: 40, Critical: 40, Last: now}, {IP: "10.0.0.7", AsDst: 9, Passed: 3, Last: now}}, nil
}
func (f *fakeSource) Accounts(context.Context, time.Time, time.Time, []string) ([]store.Account, error) {
	f.calls = append(f.calls, "accounts")
	return []store.Account{{User: "mehmet", Kinds: []string{"vpn"}, OK: 9, Countries: []string{"TR"}}, {User: "ayse", Kinds: []string{"admin"}, OK: 4, Fail: 900, Countries: []string{"DE", "TR"}}}, nil
}
func (f *fakeSource) UploadReport(_ context.Context, from, to time.Time, _ []string) (store.UploadReport, error) {
	f.calls = append(f.calls, "uploads:"+from.Format("0102")+"-"+to.Format("0102"))
	first := to.Truncate(24 * time.Hour)
	return store.UploadReport{Total: 9 << 30, Prev: 6 << 30, HostCount: 2, Since: now.AddDate(0, 0, -60).Truncate(24 * time.Hour), Days: []store.UploadDay{{Day: first, Bytes: 5 << 30}, {Day: first.AddDate(0, 0, -1), Bytes: 4 << 30}},
		Channels: []store.Named{{Name: "storage", Bytes: 6 << 30}, {Name: "web", Bytes: 3 << 30}},
		Hosts:    []store.UploadHost{{IP: "10.0.0.9", Users: []string{"ayse"}, Bytes: 8 << 30, Prev: 9 << 30, TopDest: "Google LLC"}, {IP: "10.0.0.5", Bytes: 1 << 30}},
		Dests:    []store.UploadDest{{Key: "Google LLC", Org: "Google LLC", Bytes: 8 << 30, First: first}, {Key: "1.2.3.4", Bytes: 1 << 30, First: now.AddDate(0, 0, -50)}, {Bytes: 5}}}, nil
}

// fakePosture tek cihazın sabit durumudur: internete açık RDP ve puan geçmişi.
type fakePosture struct{}

func (fakePosture) Load(context.Context) (posture.Input, error) {
	return posture.Input{Now: now, Devices: []store.DeviceRow{{Devid: "FG1", LastSeen: now}, {Devid: "FG2", LastSeen: now.Add(-time.Hour)}},
		Exposed: []store.ExposedService{{Devid: "FG1", IP: "10.0.0.9", Port: 3389, Answered: 5}}}, nil
}
func (fakePosture) History(_ context.Context, devid string, days int) ([]store.PostureDay, error) {
	return []store.PostureDay{{Day: "2026-12-10", Score: 70}, {Day: "2026-12-16", Score: 60}, {Day: "2026-12-22", Score: 1}}, nil
}
func (fakePosture) Today() string { return "2026-12-22" }

var extra = Extra{
	Posture: fakePosture{},
	Incidents: func(context.Context, time.Time) ([]store.Incident, error) {
		return []store.Incident{{ID: "i1", Number: 12, Severity: "high", Status: "new", Kinds: []string{"beacon"}, Devids: []string{"FG1"}, Actors: []string{"10.0.0.9", "user:ayse"}, FirstSeen: now.Add(-time.Hour), LastSeen: now},
			{ID: "i2", Number: 13, Severity: "critical", Status: "new", Actors: []string{"10.0.0.99"}, FirstSeen: now.Add(time.Hour), LastSeen: now.Add(time.Hour)}}, nil
	},
	Bans: func(context.Context, time.Time) ([]store.Ban, error) {
		return []store.Ban{{IP: "5.5.5.5", Kind: "port_scan", Source: "auto", CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour)},
			{IP: "5.5.5.6", Source: "manual", Note: "elle", CreatedAt: now.Add(-time.Hour)}, {IP: "5.5.5.7", Kind: "beacon", CreatedAt: now.Add(-3 * time.Hour), ExpiresAt: now.Add(-time.Hour)},
			{IP: "sonra", CreatedAt: now.Add(time.Hour)}}, nil
	},
	User: func(a string) (store.DirUser, bool) {
		return store.DirUser{Name: "Ayşe Yılmaz", Department: "BT"}, a == "ayse"
	},
	Host: func(ip string) string { return map[string]string{"10.0.0.9": "pc9"}[ip] },
}

var (
	now   = time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC)
	ist   = time.FixedZone("TRT", 3*3600)
	quiet = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func TestParseSpec(t *testing.T) {
	sp, err := ParseSpec(url.Values{}, now)
	if err != nil || sp.Lang != "tr" || sp.Rows != defaultRows || len(sp.Sections) != len(AllSections) {
		t.Fatalf("varsayılan: %+v %v", sp, err)
	}
	for _, bad := range []string{"sections=yok", "rows=0", "rows=1001", "rows=x", "lang=de", "title=" + strings.Repeat("ş", 81), "f=nope:eq:1", "from=5"} {
		v, _ := url.ParseQuery(bad)
		var qe *query.Error
		if _, err := ParseSpec(v, now); !errors.As(err, &qe) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestCollectAndRender(t *testing.T) {
	for _, lang := range []string{"tr", "en"} {
		src := &fakeSource{oldest: now.AddDate(0, 0, -30), rows: 700}
		sp, _ := ParseSpec(url.Values{"rows": {"600"}, "lang": {lang}, "title": {"Haftalık Özet – İğne"}}, now)
		sp.Filter.From, sp.Filter.To = now.AddDate(0, 0, -7), now
		d, err := Collect(context.Background(), src, extra, sp, now, ist, "admin")
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Rows) != 600 || !d.HasPrev || !d.HasMap || d.Risk == 0 || d.Devices[0] != "Merkez" {
			t.Fatalf("veri: %d satır prev=%v map=%v risk=%d", len(d.Rows), d.HasPrev, d.HasMap, d.Risk)
		}
		if len(d.Lands) != 1 { // özel ağ adresleri ülke değildir
			t.Errorf("Reserved elenmedi: %v", d.Lands)
		}
		if u := d.Users[0]; u.Name != "Ayşe Yılmaz" || u.Bytes != 6000 || u.Site != "ornek.com" || d.WebKind != "web" || len(d.Bans) != 3 || d.named("10.0.0.9") != "10.0.0.9 (pc9)" {
			t.Fatalf("ayrıntı: %+v %d %s", u, len(d.Bans), d.WebKind)
		}
		var b bytes.Buffer
		if err := Render(&b, d); err != nil {
			t.Fatal(err)
		}
		if p := os.Getenv("KYR_REPORT_OUT"); p != "" {
			_ = os.WriteFile(p+lang+".pdf", b.Bytes(), 0o600)
		}
		if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-")) || !bytes.Contains(b.Bytes()[b.Len()-10:], []byte("%%EOF")) {
			t.Fatal("PDF değil")
		}
	}
}

func TestSecuritySections(t *testing.T) {
	get := func(v url.Values) (*Data, *fakeSource) {
		t.Helper()
		src := &fakeSource{}
		sp, err := ParseSpec(v, now)
		if err != nil {
			t.Fatal(err)
		}
		sp.Filter.From, sp.Filter.To = time.Date(2026, 12, 15, 0, 0, 0, 0, ist), time.Date(2026, 12, 22, 0, 0, 0, 0, ist)
		d, err := Collect(context.Background(), src, extra, sp, now, ist, "a")
		if err != nil {
			t.Fatal(err)
		}
		return d, src
	}
	d, src := get(url.Values{"sections": {"summary,posture,advice,exposed,accounts,uploads"}})
	s := d.Posture
	if s == nil || s.Score >= 100 || len(s.Devices) != 2 || s.Devices[0].score > s.Devices[1].score || len(s.History) != 30 {
		t.Fatalf("durum: %+v", s)
	}
	// Dönem içindeki ilk puan 16 Aralık; bugünün saklanan puanı yerine güncel olan çizilir.
	if s.Since != "2026-12-16" || s.Before != 60 || s.History[29] != float64(s.Score) || s.History[23] != 60 || !math.IsNaN(s.History[24]) {
		t.Errorf("geçmiş: %s %d %v", s.Since, s.Before, s.History)
	}
	if x := d.Exposed; len(x) != 3 || x[0].Port != 3389 || !x[0].isNew || x[0].risk != "high" || x[1].risk != "medium" || x[2].isNew {
		t.Errorf("servisler: %+v", x)
	}
	if a := d.Accounts; len(a) != 2 || a[0].User != "ayse" || a[0].Score == 0 || a[0].name != "Ayşe Yılmaz" {
		t.Errorf("hesaplar: %+v", a)
	}
	// Yerel 15-21 Aralık: yedi takvim günü; son günün ertesi alınmaz.
	if d.UpDays != 7 || d.UpStart.Format(time.DateOnly) != "2026-12-15" || d.NewDests != 1 || !strings.Contains(strings.Join(src.calls, ","), "uploads:1214-1221") || !d.Uploads.HasPrev(d.UpStart.Add(-12*time.Hour), 7) {
		t.Errorf("gönderim: %d %s %d %v", d.UpDays, d.UpStart, d.NewDests, src.calls)
	}
	if d.Advice[0].key != "a.exposed" || !strings.Contains(d.insights()[0], "100 üzerinden") {
		t.Errorf("öneri: %v, öne çıkan: %v", d.Advice, d.insights())
	}
	if d, _ = get(url.Values{"sections": {"posture"}, "devid": {"FG2"}}); len(d.Posture.Devices) != 1 || d.Posture.Reasons[0].Kind != posture.DeviceSilent {
		t.Errorf("tek cihaz: %+v", d.Posture)
	}
	if d, _ = get(url.Values{"sections": {"posture"}, "devid": {"FG1", "FG2"}}); !d.Posture.Multi || d.Posture.History != nil {
		t.Errorf("iki cihaz: %+v", d.Posture)
	}
}

func TestUploadDays(t *testing.T) {
	at := func(s string) time.Time { x, _ := time.ParseInLocation("2006-01-02 15:04", s, ist); return x }
	for _, c := range []struct {
		from, to, start string
		n               int
	}{
		{"2026-12-15 00:00", "2026-12-22 00:00", "2026-12-15", 7},
		{"2026-12-15 15:54", "2026-12-22 15:54", "2026-12-16", 7}, // son 7 gün
		{"2026-12-21 15:54", "2026-12-22 15:54", "2026-12-21", 2}, // son 24 saat
		{"2026-12-21 00:00", "2026-12-22 00:00", "2026-12-21", 1},
		{"2026-12-22 09:00", "2026-12-22 10:00", "2026-12-22", 1},
	} {
		start, end, n := uploadDays(query.Filter{From: at(c.from), To: at(c.to)}, ist)
		if start.Format(time.DateOnly) != c.start || n != c.n || int(end.Sub(start)/(24*time.Hour)) != n-1 {
			t.Errorf("%+v: %s %s %d", c, start, end, n)
		}
	}
	if l := langOf("tr"); l.delta(300, 200) != "+%50" || l.delta(3100, 100) != "×31" || l.delta(1, 2) != "−%50" || l.delta(5, 0) != "—" || l.delta(1<<40, 9) != "yeni" {
		t.Error(l.delta(3100, 100))
	}
}

// Puana giren her nedenin ve alanın rapor metni olmalı.
func TestPostureTexts(t *testing.T) {
	keys := []string{"k." + posture.ExposedHigh, "k." + posture.ExposedMedium, "k." + posture.RuleBroad, "k." + posture.RuleUnused, "k." + posture.DeviceSilent,
		"post." + posture.Good, "post." + posture.Fair, "post." + posture.Weak, "post." + posture.CritLvl, "exp." + store.RiskRemote, "exp." + store.RiskFiles, "exp." + store.RiskDB}
	for _, a := range posture.Areas {
		keys = append(keys, "post.a."+a.Name)
	}
	for _, c := range []string{"storage", "transfer", "mail", "p2p", "tunnel", "remote", "web", "other"} {
		keys = append(keys, "up."+c)
	}
	for _, k := range keys {
		if _, ok := texts[k]; !ok {
			t.Errorf("metin yok: %s", k)
		}
	}
}

func TestUserReport(t *testing.T) {
	src := &fakeSource{oldest: now.AddDate(0, 0, -30), rows: 5}
	sp, err := ParseSpec(url.Values{"who": {"AYSE"}, "from": {"1797750000000"}, "to": {"1797900000000"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Collect(context.Background(), src, extra, sp, now, ist, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if d.Person == nil || d.Person.Name != "Ayşe Yılmaz" || d.Person.Bytes != 6000 || d.Person.IPs[0] != "10.0.0.5" {
		t.Fatalf("kişi: %+v", d.Person)
	}
	// 10.0.0.9'un anomalisi ve başkalarının engelleri bu kişinin raporuna girmez.
	if len(d.Anomalies) != 0 || d.Risk != 0 || len(d.Bans) != 0 || len(d.BadUsers) != 0 {
		t.Errorf("başkasının kaydı: %d anomali, %d engel, %d kullanıcı", len(d.Anomalies), len(d.Bans), len(d.BadUsers))
	}
	if c := strings.Join(src.calls, ","); d.Posture != nil || strings.Contains(c, "exposed") || strings.Contains(c, "accounts") || strings.Contains(c, "uploads") {
		t.Errorf("cihaz geneli bölüm kullanıcı raporuna girdi: %s", c)
	}
	for _, q := range src.sums {
		if q.Who != "ayse" {
			t.Errorf("süzülmemiş özet: %+v", q)
		}
	}
	var b bytes.Buffer
	if err := Render(&b, d); err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("KYR_REPORT_OUT"); p != "" {
		_ = os.WriteFile(p+"user.pdf", b.Bytes(), 0o600)
	}
}

func TestRenderEmpty(t *testing.T) {
	sp, _ := ParseSpec(url.Values{}, now)
	var b bytes.Buffer
	if err := Render(&b, &Data{Spec: sp, Now: now, Loc: ist}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectSkipsUnselectedAndShortHistory(t *testing.T) {
	src := &fakeSource{oldest: now.Add(-time.Hour)}
	sp, _ := ParseSpec(url.Values{"sections": {"summary"}}, now)
	d, err := Collect(context.Background(), src, extra, sp, now, ist, "a")
	if err != nil {
		t.Fatal(err)
	}
	if d.HasPrev || len(src.sums) != 1 {
		t.Error("eksik geçmişle karşılaştırma yapıldı")
	}
	if strings.Contains(strings.Join(src.calls, ","), "app") || strings.Contains(strings.Join(src.calls, ","), "web:") || len(d.Rows) != 0 {
		t.Errorf("seçilmeyen bölüm sorgulandı: %v", src.calls)
	}
	src.err = errors.New("db")
	if _, err := Collect(context.Background(), src, extra, sp, now, ist, "a"); err == nil {
		t.Error("sorgu hatası yutuldu")
	}
}

func TestFormat(t *testing.T) {
	tr, en := langOf("tr"), langOf("en")
	for got, want := range map[string]string{
		tr.num(1234567): "1.234.567", en.num(1234567): "1,234,567", tr.num(999): "999", tr.short(57293): "57,3 bin", en.short(4000): "4K",
		tr.pct(0.855): "%86", en.pct(0.015): "1.5%", tr.bytes(1536): "1,5 KB", tr.bytes(10): "10 B",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for k, v := range texts {
		if v[0] == "" || v[1] == "" || strings.Count(v[0], "%") != strings.Count(v[1], "%") {
			t.Errorf("%s: %v", k, v)
		}
	}
	var used []string
	for _, a := range (&Data{Cur: store.Summary{Logs: 1}, Anomalies: []store.Anomaly{{Kind: "compromised_host", Severity: "high", Status: "open"}, {Kind: "threat_passed", Status: "open"}, {Kind: "brute_force", Status: "open"}}, HasBans: true}).advise() {
		if s := tr.t(a.key, a.args...); s == a.key || strings.Contains(s, "%!") || strings.Contains(en.t(a.key, a.args...), "%!") {
			t.Errorf("öneri metni: %s", s)
		}
		used = append(used, a.key)
	}
	if strings.Join(used, " ") != "a.compromised a.passed a.brute a.severe a.noutm a.noweb a.noforward a.nobans" {
		t.Errorf("öneriler: %v", used)
	}
}

func TestDueAndSpan(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.ParseInLocation("2006-01-02 15:04", s, ist); return x }
	for _, c := range []struct {
		s                  Schedule
		now, due, from, to string
	}{
		{Schedule{Every: "daily", Hour: 8}, "2026-12-22 09:00", "2026-12-22 08:00", "2026-12-21 00:00", "2026-12-22 00:00"},
		{Schedule{Every: "daily", Hour: 8}, "2026-12-22 07:59", "2026-12-21 08:00", "2026-12-20 00:00", "2026-12-21 00:00"},
		{Schedule{Every: "weekly", Hour: 8, Weekday: 1}, "2026-12-22 09:00", "2026-12-21 08:00", "2026-12-14 00:00", "2026-12-21 00:00"},
		{Schedule{Every: "weekly", Hour: 10, Weekday: 2}, "2026-12-22 09:00", "2026-12-15 10:00", "2026-12-08 00:00", "2026-12-15 00:00"},
		{Schedule{Every: "weekly", Hour: 8, Weekday: 7}, "2026-12-20 08:00", "2026-12-20 08:00", "2026-12-13 00:00", "2026-12-20 00:00"},
		{Schedule{Every: "monthly", Hour: 8, Day: 1}, "2027-01-01 08:30", "2027-01-01 08:00", "2026-12-01 00:00", "2027-01-01 00:00"},
		{Schedule{Every: "monthly", Hour: 8, Day: 5}, "2027-01-03 08:30", "2026-12-05 08:00", "2026-11-01 00:00", "2026-12-01 00:00"},
	} {
		at := c.s.due(d(c.now), ist)
		from, to := c.s.span(at)
		if !at.Equal(d(c.due)) || !from.Equal(d(c.from)) || !to.Equal(d(c.to)) {
			t.Errorf("%+v @%s: %s [%s, %s]", c.s, c.now, at, from, to)
		}
	}
}

func TestValidateSchedule(t *testing.T) {
	ok := Schedule{Name: " Haftalık ", Every: "weekly", Weekday: 1, Hour: 8, Query: "action=deny&from=1&to=2&rows=50", To: []string{"a@b.co"}}
	if err := ok.Validate(); err != nil || ok.Name != "Haftalık" || ok.Query != "action=deny&rows=50" {
		t.Fatalf("%v %+v", err, ok)
	}
	for _, f := range []func(*Schedule){
		func(s *Schedule) { s.Name = " " }, func(s *Schedule) { s.Every = "hourly" }, func(s *Schedule) { s.Hour = 24 },
		func(s *Schedule) { s.Weekday = 0 }, func(s *Schedule) { s.Every, s.Day = "monthly", 31 }, func(s *Schedule) { s.Query = "rows=9999" },
		func(s *Schedule) { s.To = []string{"a@b.co\r\nBcc: x@y.z"} }, func(s *Schedule) { s.To = []string{"yok"} },
	} {
		s := ok
		f(&s)
		if s.Validate() == nil {
			t.Errorf("kabul edildi: %+v", s)
		}
	}
}

func TestServiceTick(t *testing.T) {
	clock := now // 12:30 TRT
	var mails []string
	var mailErr error
	s := &Service{Src: &fakeSource{}, Path: filepath.Join(t.TempDir(), "reports.json"), Loc: ist, Now: func() time.Time { return clock }, Log: quiet,
		Mail: func(_ context.Context, to []string, subj, _, name string, pdf []byte) error {
			mails = append(mails, subj+"|"+name+"|"+strings.Join(to, ","))
			if len(pdf) < 1000 {
				t.Error("boş PDF")
			}
			return mailErr
		}}
	x, err := s.Create(Schedule{Name: "Günlük", Every: "daily", Hour: 13, Enabled: true, To: []string{"a@b.co"}}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s.tick(ctx) // bugünün saati gelmedi, dünkü plan oluşturulmadan önce
	if len(mails) != 0 {
		t.Fatal("erken gönderildi")
	}
	clock = clock.Add(35 * time.Minute)
	mailErr = errors.New("smtp kapalı")
	s.tick(ctx)
	s.tick(ctx) // 15 dk dolmadan yinelenmez
	if l, _ := s.List(); len(mails) != 1 || !strings.Contains(l[0].LastErr, "smtp kapalı") || l[0].LastRun != 0 {
		t.Fatalf("hata kaydı: %v %+v", mails, l)
	}
	mailErr = nil
	clock = clock.Add(16 * time.Minute)
	s.tick(ctx)
	clock = clock.Add(20 * time.Minute)
	s.tick(ctx) // aynı gün ikinci kez gönderilmez
	l, _ := s.List()
	if len(mails) != 2 || l[0].LastErr != "" || l[0].LastRun == 0 || mails[1] != "Günlük|kyr-rapor-20261221-20261221.pdf|a@b.co" {
		t.Fatalf("gönderim: %v %+v", mails, l)
	}
	x.Enabled = false
	if _, err := s.Update(x); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(24 * time.Hour)
	s.tick(ctx)
	if len(mails) != 2 {
		t.Error("kapalı plan gönderildi")
	}
	if err := s.Delete(x.ID); err != nil || !errors.Is(s.Delete(x.ID), ErrNoSchedule) {
		t.Error("silme")
	}
	for range maxSchedules {
		if _, err := s.Create(Schedule{Name: "x", Every: "daily"}, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(Schedule{Name: "x", Every: "daily"}, "a"); !errors.Is(err, ErrFull) {
		t.Errorf("sınır: %v", err)
	}
}

func TestBuildBusy(t *testing.T) {
	s := &Service{Src: &fakeSource{}, Loc: ist, Now: func() time.Time { return now }}
	sp, _ := ParseSpec(url.Values{}, now)
	if _, err := s.Build(context.Background(), sp, "a", false); err != nil {
		t.Fatal(err)
	}
	s.sem <- struct{}{}
	s.sem <- struct{}{}
	if _, err := s.Build(context.Background(), sp, "a", false); !errors.Is(err, ErrBusy) {
		t.Errorf("%v", err)
	}
}

func TestHostsSection(t *testing.T) {
	src := &fakeSource{oldest: now.AddDate(0, 0, -30)}
	sp, _ := ParseSpec(url.Values{"sections": {"hosts"}}, now)
	d, err := Collect(context.Background(), src, extra, sp, now, ist, "a")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range d.Hosts {
		why := []string{}
		for _, r := range h.Reasons {
			why = append(why, lang(0).hostWhy(r, h))
		}
		got = append(got, h.IP+": "+strings.Join(why, ", "))
	}
	s := strings.Join(got, "\n")
	for _, want := range []string{"10.0.0.9: Olay #12: Ele geçirilmiş cihaz şüphesi", "İnternete açık 1 servis", "10.0.0.11: cihazdan çıkan 40 saldırı kaydı", "3 engellenmeyen saldırı"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q yok:\n%s", want, s)
		}
	}
	if strings.Contains(s, "10.0.0.99") || !strings.HasPrefix(s, "10.0.0.9:") || len(d.Exposed) != 0 {
		t.Errorf("sıra ya da dönem:\n%s", s)
	}
}
