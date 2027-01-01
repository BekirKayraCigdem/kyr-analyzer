// Package report seçilen loglardan PDF raporu üretir: veri toplama (data.go), çizim (render.go),
// metinler (text.go) ve zamanlanmış gönderim (schedule.go).
package report

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/hostrisk"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Bölümler, rapordaki sırasıyla. Kapak her zaman vardır.
const (
	SecProfile   = "profile" // tek kullanıcı raporunun kimlik kartı; who yoksa çizilmez
	SecURLs      = "urls"
	SecSummary   = "summary"
	SecAdvice    = "advice"
	SecTrend     = "trend"
	SecDevices   = "devices"
	SecWeb       = "web"
	SecUsers     = "users"
	SecPorts     = "ports"
	SecBans      = "bans"
	SecAdmin     = "admin"
	SecHeatmap   = "heatmap"
	SecBreakdown = "breakdown"
	SecTalkers   = "talkers"
	SecApps      = "apps"
	SecThreats   = "threats"
	SecAnomalies = "anomalies"
	SecLogs      = "logs"
	SecPosture   = "posture"
	SecExposed   = "exposed"
	SecAccounts  = "accounts"
	SecUploads   = "uploads"
	SecHosts     = "hosts"
)

// AllSections geçerli bölümlerdir.
var AllSections = []string{SecProfile, SecSummary, SecPosture, SecAdvice, SecTrend, SecHeatmap, SecBreakdown, SecDevices, SecTalkers, SecApps, SecWeb, SecURLs, SecUsers,
	SecThreats, SecPorts, SecHosts, SecExposed, SecAccounts, SecUploads, SecAnomalies, SecBans, SecAdmin, SecLogs}

const (
	// MaxRows log tablosunun en çok satır sayısıdır.
	MaxRows     = 1000
	defaultRows = 100
	maxTitle    = 80
	pageRows    = 500 // store.SearchLogs üst sınırı
	heatMinSpan = 48 * time.Hour
)

// Spec rapor isteğidir.
type Spec struct {
	Filter   query.Filter
	Sections []string
	Rows     int
	Lang     string
	Title    string
}

// ParseSpec istek parametrelerini doğrular; süzgeç anahtarları Loglar ile aynıdır.
func ParseSpec(v url.Values, now time.Time) (Spec, error) {
	f, err := query.Parse(v, now)
	if err != nil {
		return Spec{}, err
	}
	sp := Spec{Filter: f, Sections: AllSections, Rows: defaultRows, Lang: "tr", Title: strings.TrimSpace(v.Get("title"))}
	if s := v.Get("sections"); s != "" {
		sp.Sections = strings.Split(s, ",")
		for _, x := range sp.Sections {
			if !slices.Contains(AllSections, x) {
				return Spec{}, &query.Error{Msg: "unknown report section"}
			}
		}
	}
	if s := v.Get("rows"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxRows {
			return Spec{}, &query.Error{Msg: "rows must be 1-1000"}
		}
		sp.Rows = n
	}
	switch l := v.Get("lang"); l {
	case "":
	case "tr", "en":
		sp.Lang = l
	default:
		return Spec{}, &query.Error{Msg: "lang must be tr or en"}
	}
	if utf8.RuneCountInString(sp.Title) > maxTitle {
		return Spec{}, &query.Error{Msg: "title must be at most 80 characters"}
	}
	return sp, nil
}

func (s Spec) has(sec string) bool { return slices.Contains(s.Sections, sec) }

// Source raporun okuduğu veridir; *store.Reader uygular.
type Source interface {
	Summary(ctx context.Context, f query.Filter, src query.Source) (store.Summary, error)
	Timeseries(ctx context.Context, f query.Filter, src query.Source, step time.Duration, group string) ([]store.SeriesPoint, error)
	Top(ctx context.Context, f query.Filter, src query.Source, dim, metric string, limit int) ([]store.TopRow, error)
	ThreatTop(ctx context.Context, f query.Filter, src query.Source, dim string, limit int) ([]store.TopRow, error)
	SearchLogs(ctx context.Context, q store.LogQuery) (store.LogPage, error)
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	System(ctx context.Context, now time.Time) (store.SystemInfo, error)
	Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error)
	ThreatCountries(ctx context.Context, f query.Filter, src query.Source, side string) ([]store.CountryRow, error)
	ThreatFlows(ctx context.Context, f query.Filter, src query.Source, passedOnly bool, limit int) ([]store.ThreatFlow, error)
	DeniedPorts(ctx context.Context, f query.Filter, limit int) ([]store.PortRow, error)
	AdminActivity(ctx context.Context, f query.Filter, limit int) ([]store.AdminRow, error)
	WebKinds(ctx context.Context, f query.Filter) (map[string]uint64, error)
	WebURLs(ctx context.Context, q store.WebQuery, limit int) ([]store.WebURL, error)
	ThreatIPs(ctx context.Context, f query.Filter, src query.Source, limit int) ([]store.ThreatIP, error)
	ThreatUsers(ctx context.Context, f query.Filter, src query.Source, limit int) ([]store.ThreatUser, error)
	WebTotals(ctx context.Context, q store.WebQuery) (store.WebRow, error)
	WebTop(ctx context.Context, q store.WebQuery, dim string, byBytes bool, limit int) ([]store.WebRow, error)
	Exposed(ctx context.Context, from, now time.Time, devids []string) ([]store.ExposedService, map[string]time.Time, error)
	Accounts(ctx context.Context, from, now time.Time, devids []string) ([]store.Account, error)
	UploadReport(ctx context.Context, from, now time.Time, devids []string) (store.UploadReport, error)
}

var _ Source = (*store.Reader)(nil)

// bucket zaman grafiğinin bir noktasıdır.
type bucket struct {
	T              time.Time
	Passed, Denied float64
}

// Data çizime hazır rapor verisidir.
type Data struct {
	Spec Spec
	User string
	Now  time.Time
	Loc  *time.Location

	Devices   []string // raporun kapsadığı cihaz adları
	Cur, Prev store.Summary
	HasPrev   bool // önceki dönem tümüyle veri kapsamında

	Series []bucket
	Step   time.Duration
	Heat   [7][24]float64 // [pazartesi=0][saat]
	HasMap bool

	Actions, Types          []store.TopRow
	Src, Dst, Apps, Lands   []store.TopRow
	ThreatSev, ThreatNames  []store.TopRow // saldırılar
	PolicyMods, PolicyNames []store.TopRow // politika engelleri

	Advice                []advice
	DevRows               []deviceRow
	WebKind               string // web | dns | app; boşsa web verisi yok
	Web                   store.WebRow
	Sites, Cats, BadSites []store.WebRow
	Users                 []webUser
	URLs                  []store.WebURL
	BadUsers              []store.ThreatUser
	Person                *person
	FromLands, ToLands    []store.CountryRow
	Flows                 []store.ThreatFlow
	Ports                 []store.PortRow
	Admin                 []store.AdminRow
	Bans                  []store.Ban
	HasBans               bool

	Posture  *postureData
	Hosts    []hostrisk.Host // en riskli önce
	Exposed  []exposedRow    // en riskli önce
	Accounts []accountRow    // en riskli önce
	Uploads  store.UploadReport
	UpStart  time.Time
	UpDays   int
	NewDests int
	UpFound  map[string][]string // cihaz adresi -> açık bulgu türleri

	webKinds map[string]uint64
	host     func(string) string
	lookup   func(string) (store.DirUser, bool)

	Anomalies []store.Anomaly
	Risk      int
	Rows      []map[string]any
	names     map[string]string // devid -> görünen ad
}

var logColumns = strings.Fields("ts devname type subtype level action srcip srcport dstip dstport service app attack user msg")

// Collect isteğin gerektirdiği sorguları sırayla çalıştırır; herhangi birinin hatası raporu durdurur
// (eksik veriyle sessizce rapor üretilmez).
func Collect(ctx context.Context, src Source, ex Extra, sp Spec, now time.Time, loc *time.Location, user string) (*Data, error) {
	if sp.Filter.Who != "" {
		sp.Sections = slices.DeleteFunc(slices.Clone(sp.Sections), func(s string) bool { return slices.Contains(panelSections, s) })
	}
	d := &Data{Spec: sp, User: user, Now: now, Loc: loc, names: map[string]string{}}
	f := sp.Filter
	devs, err := src.Devices(ctx, now)
	if err != nil {
		return nil, err
	}
	for _, v := range devs {
		name := v.Devname
		if name == "" {
			name = v.Devid
		}
		d.names[v.Devid] = name
		if len(f.Devids) == 0 || slices.Contains(f.Devids, v.Devid) {
			d.Devices = append(d.Devices, name)
		}
	}

	series := query.ChooseSeries(f, now)
	sf := query.Snap(f, series)
	if d.Cur, err = src.Summary(ctx, sf, series); err != nil {
		return nil, err
	}
	// Önceki dönem yalnız tamamı log geçmişinin içindeyse karşılaştırılır; aksi halde değişim yanıltır.
	sys, err := src.System(ctx, now)
	if err != nil {
		return nil, err
	}
	pf := sf
	pf.From, pf.To = sf.From.Add(-sf.To.Sub(sf.From)), sf.From
	if !sys.OldestLog.IsZero() && !sys.OldestLog.After(pf.From) {
		ps := query.ChooseSeries(pf, now)
		if d.Prev, err = src.Summary(ctx, query.Snap(pf, ps), ps); err != nil {
			return nil, err
		}
		d.HasPrev = true
	}

	d.Step = query.Step(sf, series)
	pts, err := src.Timeseries(ctx, sf, series, d.Step, "action")
	if err != nil {
		return nil, err
	}
	d.Series = buckets(pts, sf.From, sf.To, d.Step)

	if sp.has(SecHeatmap) && f.To.Sub(f.From) >= heatMinSpan {
		hp, err := src.Timeseries(ctx, sf, series, time.Hour, "")
		if err != nil {
			return nil, err
		}
		for _, p := range hp {
			t := p.T.In(loc)
			d.Heat[(int(t.Weekday())+6)%7][t.Hour()] += float64(p.Logs)
		}
		d.HasMap = true
	}

	top := func(out *[]store.TopRow, dim string, limit int, hasType, ip bool) {
		if err != nil {
			return
		}
		s := query.ChooseTop(f, now, hasType)
		if ip {
			s = query.ChooseTopIP(f, now)
		}
		*out, err = src.Top(ctx, query.Snap(f, s), s, dim, "logs", limit)
	}
	top(&d.Actions, "action", 8, true, false)
	top(&d.Types, "type", 6, true, false)
	top(&d.Src, "srcip", 10, false, true)
	if sp.has(SecTalkers) {
		top(&d.Dst, "dstip", 10, false, true)
	}
	if sp.has(SecApps) {
		top(&d.Apps, "app", 10, false, false)
		top(&d.Lands, "dstcountry", 11, false, false)
		d.Lands = slices.DeleteFunc(d.Lands, func(r store.TopRow) bool { return r.Key == "Reserved" })
	}
	if err != nil {
		return nil, err
	}
	if sp.has(SecThreats) {
		s := query.ChooseThreat(f, now)
		tf := query.Snap(f, s)
		for _, x := range []struct {
			out       *[]store.TopRow
			kind, dim string
			limit     int
		}{
			{&d.ThreatSev, query.ThreatsAttack, "severity", 6}, {&d.ThreatNames, query.ThreatsAttack, "signature", 10},
			{&d.PolicyMods, query.ThreatsPolicy, "subtype", 8}, {&d.PolicyNames, query.ThreatsPolicy, "signature", 10},
		} {
			tf.Threats = x.kind
			if *x.out, err = src.ThreatTop(ctx, tf, s, x.dim, x.limit); err != nil {
				return nil, err
			}
		}
	}
	if d.Anomalies, err = src.Anomalies(ctx, f.From, f.To, f.Devids, 200); err != nil {
		return nil, err
	}
	if err := d.collectPerson(ctx, src, ex); err != nil {
		return nil, err
	}
	d.Risk = anomaly.RiskScore(d.Anomalies)
	if err := d.collectExtra(ctx, src, ex); err != nil {
		return nil, err
	}
	if sp.has(SecLogs) {
		cur := ""
		for len(d.Rows) < sp.Rows {
			pg, err := src.SearchLogs(ctx, store.LogQuery{Filter: f, Limit: min(pageRows, sp.Rows-len(d.Rows)), Cursor: cur, Columns: logColumns})
			if err != nil {
				return nil, err
			}
			d.Rows = append(d.Rows, pg.Rows...)
			if cur = pg.Next; cur == "" {
				break
			}
		}
	}
	return d, nil
}

// buckets seriyi boş kovaları sıfırla doldurarak geçen/engellenen olarak toplar.
func buckets(pts []store.SeriesPoint, from, to time.Time, step time.Duration) []bucket {
	idx := map[int64]int{}
	var out []bucket
	for t := from.Truncate(step); t.Before(to) && len(out) < 2000; t = t.Add(step) {
		idx[t.Unix()] = len(out)
		out = append(out, bucket{T: t})
	}
	for _, p := range pts {
		i, ok := idx[p.T.Unix()]
		if !ok {
			continue
		}
		if store.IsBlocked(p.Key) {
			out[i].Denied += float64(p.Logs)
		} else {
			out[i].Passed += float64(p.Logs)
		}
	}
	return out
}
