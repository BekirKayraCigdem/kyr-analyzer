package report

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/hostrisk"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Posture güvenlik puanının kaynağıdır; *posture.Service uygular.
type Posture interface {
	Load(ctx context.Context) (posture.Input, error)
	History(ctx context.Context, devid string, days int) ([]store.PostureDay, error)
	Today() string
}

const (
	day          = 24 * time.Hour
	scoreDays    = 30 // puan geçmişi en az bu kadar gün çizilir
	scoreMaxDays = 90
	reasonRows   = 12
	exposedRows  = 25
	hostRows     = 20
	hostReasons  = 3 // satırda yazılan en çok neden
	accountRows  = 20
	uploadRows   = 15
	findingLimit = 5000
)

// panelSections log süzgecinden etkilenmeyen, yalnız cihaz ve döneme bakan bölümlerdir; tek kişiyi anlatmadıkları için
// kullanıcı raporuna girmezler.
var panelSections = []string{SecPosture, SecHosts, SecExposed, SecAccounts, SecUploads}

type namedScore struct {
	name  string
	score int
	level string
}

// postureData raporun hazırlandığı andaki güvenlik durumudur.
type postureData struct {
	posture.Report
	Devices  []namedScore
	Start    string    // History'nin ilk günü
	History  []float64 // gün gün puan; kaydı olmayan gün NaN
	Since    string    // dönemin puanı bilinen ilk günü; bugünse boş
	Before   int
	Multi    bool // birden çok cihaz seçili: geçmişi tutulmaz
	Scanning bool
}

type exposedRow struct {
	store.ExposedService
	group, risk string
	isNew       bool
}

type accountRow struct {
	store.Account
	anomaly.AccountRisk
	name string
}

func (d *Data) collectSecurity(ctx context.Context, src Source, ex Extra) error {
	sp, f := d.Spec, d.Spec.Filter
	to := f.To.Add(-time.Millisecond) // To dönemin dışındadır, sorgular son anı içine alır
	if sp.has(SecPosture) && ex.Posture != nil {
		if err := d.collectPosture(ctx, ex); err != nil {
			return err
		}
	}
	var open []store.ExposedService
	var since map[string]time.Time
	if sp.has(SecExposed) || sp.has(SecHosts) {
		var err error
		if open, since, err = src.Exposed(ctx, f.From, to, f.Devids); err != nil {
			return err
		}
	}
	if sp.has(SecExposed) {
		for _, x := range open {
			if len(f.VDs) > 0 && !slices.Contains(f.VDs, x.VD) {
				continue
			}
			g := store.PortRisk(x.Port)
			d.Exposed = append(d.Exposed, exposedRow{x, g, posture.ExposedRisk(x, g), posture.ExposedNew(x, since[x.Devid], f.To)})
		}
		rank := map[string]int{"high": 2, "medium": 1}
		slices.SortStableFunc(d.Exposed, func(a, b exposedRow) int {
			return cmp.Or(rank[b.risk]-rank[a.risk], cmp.Compare(b.AttacksPassed, a.AttacksPassed), cmp.Compare(b.Attacks, a.Attacks), cmp.Compare(b.Answered, a.Answered))
		})
	}
	if !sp.has(SecAccounts) && !sp.has(SecUploads) && !sp.has(SecHosts) {
		return nil
	}
	found, err := src.Anomalies(ctx, f.From, f.To, f.Devids, findingLimit)
	if err != nil {
		return err
	}
	if sp.has(SecHosts) {
		in := hostrisk.Input{Anomalies: found, Services: open}
		tf := query.Filter{From: f.From, To: f.To, Devids: f.Devids}
		ts := query.ChooseTop(tf, d.Now, false)
		if in.Threats, err = src.ThreatIPs(ctx, query.Snap(tf, ts), ts, findingLimit); err != nil {
			return err
		}
		if ex.Incidents != nil {
			list, err := ex.Incidents(ctx, f.From)
			if err != nil {
				return err
			}
			for _, x := range list {
				if x.FirstSeen.Before(f.To) && (len(f.Devids) == 0 || slices.ContainsFunc(x.Devids, func(v string) bool { return slices.Contains(f.Devids, v) })) {
					in.Incidents = append(in.Incidents, x)
				}
			}
		}
		d.Hosts = hostrisk.Build(in)
	}
	if sp.has(SecAccounts) {
		list, err := src.Accounts(ctx, f.From, to, f.Devids)
		if err != nil {
			return err
		}
		fails := make(map[string]uint64, len(list))
		for _, a := range list {
			fails[a.User] = a.Fail
		}
		risk := anomaly.Accounts(found, fails)
		for _, a := range list {
			r := accountRow{Account: a, AccountRisk: risk[a.User]}
			if d.lookup != nil {
				if u, ok := d.lookup(a.User); ok {
					r.name = u.Name
				}
			}
			d.Accounts = append(d.Accounts, r)
		}
		slices.SortStableFunc(d.Accounts, func(a, b accountRow) int { return b.Score - a.Score })
	}
	if sp.has(SecUploads) {
		start, end, n := uploadDays(f, d.Loc)
		if d.Uploads, err = src.UploadReport(ctx, end.AddDate(0, 0, -n), end, f.Devids); err != nil {
			return err
		}
		d.UpStart, d.UpDays = start, n
		for _, x := range d.Uploads.Dests {
			if d.Uploads.NewDest(x, start) {
				d.NewDests++
			}
		}
		d.UpFound = map[string][]string{}
		for _, a := range found {
			if slices.Contains(anomaly.UploadKinds, a.Kind) && (a.Status == anomaly.Open || a.Status == anomaly.Ack) && !slices.Contains(d.UpFound[a.Entity], a.Kind) {
				d.UpFound[a.Entity] = append(d.UpFound[a.Entity], a.Kind)
			}
		}
	}
	return nil
}

// uploadDays dönemin takvim günleridir: başlangıç günü start, bitiş gününün öğleni end, gün sayısı n. Gönderim özeti
// günlüktür; "son 7 gün" paneldeki gibi bugünle biten 7 gündür. Bir günden kısa dönem değdiği bütün günleri alır.
func uploadDays(f query.Filter, loc *time.Location) (start, end time.Time, n int) {
	date := func(t time.Time) time.Time {
		y, m, d := t.In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	start, last := date(f.From), date(f.To.Add(-time.Millisecond))
	n = int(last.Sub(start)/day) + 1
	if span := f.To.Sub(f.From); span > day+time.Hour { // yaz saati geçişinde gün 25 saattir
		n = min(n, int(math.Round(float64(span)/float64(day))))
	}
	return last.AddDate(0, 0, 1-n), last.Add(12 * time.Hour), n
}

func (d *Data) collectPosture(ctx context.Context, ex Extra) error {
	in, err := ex.Posture.Load(ctx)
	if err != nil {
		return err
	}
	devids := d.Spec.Filter.Devids
	out := &postureData{Report: posture.Compute(in, devids), Multi: len(devids) > 1, Scanning: ex.Scanning == nil || ex.Scanning(ctx)}
	d.Posture = out
	if !out.HasData {
		return nil
	}
	for _, v := range in.Devices {
		if len(devids) > 0 && !slices.Contains(devids, v.Devid) {
			continue
		}
		if r := posture.Compute(in, []string{v.Devid}); r.HasData {
			out.Devices = append(out.Devices, namedScore{first(d.names[v.Devid], v.Devid), r.Score, r.Level})
		}
	}
	slices.SortStableFunc(out.Devices, func(a, b namedScore) int { return a.score - b.score })
	if out.Multi {
		return nil
	}
	today, err := time.Parse(time.DateOnly, ex.Posture.Today())
	if err != nil {
		return err
	}
	from := d.Spec.Filter.From.In(d.Loc).Format(time.DateOnly)
	days := scoreDays
	if t, err := time.Parse(time.DateOnly, from); err == nil {
		days = min(max(scoreDays, int(today.Sub(t)/day)+1), scoreMaxDays)
	}
	dev := ""
	if len(devids) == 1 {
		dev = devids[0]
	}
	list, err := ex.Posture.History(ctx, dev, days)
	if err != nil {
		return err
	}
	start := today.AddDate(0, 0, 1-days)
	out.Start, out.History = start.Format(time.DateOnly), make([]float64, days)
	for i := range out.History {
		out.History[i] = math.NaN()
	}
	for _, x := range list {
		t, err := time.Parse(time.DateOnly, x.Day)
		i := int(t.Sub(start) / day)
		if err != nil || i < 0 || i >= days-1 { // bugünün saklanan puanı eski olabilir
			continue
		}
		out.History[i] = float64(x.Score)
		if out.Since == "" && x.Day >= from {
			out.Since, out.Before = x.Day, x.Score
		}
	}
	out.History[days-1] = float64(out.Score)
	return nil
}

// dayText "2026-12-31" gününü rapor dilinde yazar.
func (l lang) dayText(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return fmt.Sprintf("%d %s %d", t.Day(), months[l][t.Month()-1], t.Year())
}

// delta değişimi işaretiyle yazar; karşılaştırılacak değer yoksa "—".
func (l lang) delta(cur, prev uint64) string {
	if prev == 0 {
		return "—"
	}
	c := float64(cur)/float64(prev) - 1
	if c >= 1000 { // önceki dönem yok denecek kadar azdı; oran bir şey anlatmaz
		return l.t("up.fresh")
	}
	if c < 0 {
		return "−" + l.pct(-c)
	}
	if c >= 10 {
		return "×" + l.num(c+1)
	}
	return "+" + l.pct(c)
}

var levelColor = map[string]rgb{posture.Good: green, posture.Fair: amber, posture.Weak: orange, posture.CritLvl: red}

func scoreLevel(n int) (string, rgb) {
	switch {
	case n >= 60:
		return "sev.high", red
	case n >= 30:
		return "sev.medium", amber
	case n > 0:
		return "sev.low", blue
	}
	return "acc.clean", muted
}

// stats yan yana dört gösterge kartı çizer.
func (p *pdf) stats(list [4][2]string) {
	const w = (bodyW - 12) / 4
	p.need(17)
	for i, k := range list {
		x := margin + (w+4)*float64(i)
		p.card(x, p.y, w, 17)
		p.font("", 8, muted)
		p.text(x+4, p.y+6, p.fit(k[0], w-7), "L")
		p.font("B", 13, ink)
		p.text(x+4, p.y+13, k[1], "L")
	}
	p.y += 22
}

// columns gün gün sütun grafiği çizer; NaN boş bırakılır. y grafiğin üstü, h sütun alanının yüksekliğidir.
func (p *pdf) columns(x, y, w, h, top float64, v []float64, col func(float64) rgb) {
	p.SetLineWidth(0.15)
	p.stroke(line)
	for i := 0; i <= 2; i++ {
		p.Line(x, y+h*float64(i)/2, x+w, y+h*float64(i)/2)
	}
	step := w / float64(max(len(v), 1))
	bw := min(step*0.78, 9)
	for i, n := range v {
		if math.IsNaN(n) || n <= 0 || top <= 0 {
			continue
		}
		bh := max(h*min(n/top, 1), 0.4)
		p.fill(col(n))
		p.Rect(x+step*(float64(i)+0.5)-bw/2, y+h-bh, bw, bh, "F")
	}
}

func (p *pdf) more(n int) {
	if n > 0 {
		p.font("", 8, muted)
		p.text(margin, p.y+5, p.l.t("bans.more", n), "L")
		p.y += 5
	}
	p.y += 15
}

func (p *pdf) posture() {
	d, l := p.d, p.l
	s := d.Posture
	if s == nil || !s.HasData {
		p.section(l.t("post"), l.t("post.sub"), 14)
		p.note(l.t("nodata"))
		return
	}
	const h, gw = 52.0, 50.0
	p.section(l.t("post"), l.t("post.sub"), h)
	c := levelColor[s.Level]
	p.card(margin, p.y, gw, h)
	p.dial(margin+gw/2, p.y+26, 18, s.Score, l.t("post."+s.Level), c, ink, line)
	p.font("", 8, muted)
	p.text(margin+gw/2, p.y+46, l.t("post.best"), "C")

	x, w := margin+gw+5, bodyW-gw-5
	p.card(x, p.y, w, h)
	p.font("S", 9.5, ink)
	p.text(x+4.5, p.y+7, l.t("post.history"), "L")
	known := 0
	for _, v := range s.History {
		if !math.IsNaN(v) {
			known++
		}
	}
	p.font("", 8.5, muted)
	switch {
	case s.Multi:
		p.text(x+4.5, p.y+15, l.t("post.multi"), "L")
	case known < 2:
		p.text(x+4.5, p.y+15, l.t("post.short"), "L")
	default:
		if s.Since != "" {
			diff := s.Score - s.Before
			key := "post.same"
			if diff > 0 {
				key = "post.up"
			} else if diff < 0 {
				key, diff = "post.down", -diff
			}
			if diff == 0 {
				p.text(x+4.5, p.y+12.5, l.t(key, l.dayText(s.Since)), "L")
			} else {
				p.text(x+4.5, p.y+12.5, l.t(key, l.dayText(s.Since), diff), "L")
			}
		}
		cx, cy, cw, ch := x+11, p.y+17, w-15.5, 26.0
		p.font("", 7, muted)
		for i, t := range []string{"100", "50", "0"} {
			p.text(cx-1.5, cy+ch*float64(i)/2+1, t, "R")
		}
		p.text(cx, cy+ch+4.5, l.dayText(s.Start), "L")
		p.text(cx+cw, cy+ch+4.5, l.t("today"), "R")
		p.columns(cx, cy, cw, ch, 100, s.History, one2(blue))
	}
	p.y += h + 5
	for _, t := range []struct {
		on  bool
		key string
	}{{s.Critical, "post.critopen"}, {!s.Scanning, "post.scanoff"}} {
		if t.on {
			p.need(12)
			p.box(margin, p.y, bodyW, 9, 2, rgb{255, 251, 235})
			p.font("S", 8.5, rgb{146, 64, 14})
			p.text(margin+4.5, p.y+5.8, l.t(t.key), "L")
			p.y += 12
		}
	}

	var areas, devs []item
	for _, a := range s.Areas {
		lost := l.dec(a.Points, 1)
		if a.Points == 0 {
			lost = "0"
		}
		areas = append(areas, item{name: l.t("post.a." + a.Name), v: a.Points, full: a.Max, label: lost + " / " + l.num(a.Max)})
	}
	for _, x := range s.Devices[:min(len(s.Devices), 10)] {
		devs = append(devs, item{name: x.name, v: float64(x.score), full: 100, label: fmt.Sprint(x.score)})
	}
	aw := bodyW
	n := len(areas)
	if len(devs) > 1 {
		aw = (bodyW - 6) / 2
		n = max(n, len(devs))
	}
	bh := 12 + 8.2*float64(n)
	p.need(bh)
	p.bars(margin, p.y, aw, l.t("post.areas"), areas, func(int, item) rgb { return orange })
	if len(devs) > 1 {
		p.bars(margin+aw+6, p.y, aw, l.t("post.devs"), devs, func(i int, _ item) rgb { return levelColor[s.Devices[i].level] })
	}
	p.y += bh + 6
	if len(s.Reasons) == 0 {
		p.need(13)
		p.note(l.t("post.clean"))
		return
	}
	n = min(len(s.Reasons), reasonRows)
	p.table([]column{{l.t("post.points"), 18}, {l.t("post.reason"), 60}, {l.t("col.sev"), 20}, {l.t("post.count"), 14}, {l.t("post.where"), 66}}, n, 7, func(i, c int) (string, rgb, bool) {
		x := s.Reasons[i]
		switch c {
		case 0:
			return "−" + l.dec(x.Points, 1), ink, false
		case 1:
			return l.t("k." + x.Kind), ink, false
		case 2:
			return l.t("sev." + x.Severity), sevColor[x.Severity], true
		case 3:
			return l.num(float64(x.Count)), ink, false
		}
		var names []string
		for _, y := range x.Subjects {
			t := d.named(l.entity(x.Kind, y.Name))
			if t == "" {
				t = first(d.names[y.Devid], y.Devid)
			}
			if !slices.Contains(names, t) {
				names = append(names, t)
			}
		}
		return strings.Join(names, ", "), muted, false
	})
	p.more(len(s.Reasons) - n)
}

func one2(c rgb) func(float64) rgb { return func(float64) rgb { return c } }

// exposedWhy servisin neden o risk düzeyinde olduğunu yazar.
func (l lang) exposedWhy(x exposedRow) string {
	var s []string
	if x.AttacksPassed > 0 {
		s = append(s, l.t("exp.passed", l.num(float64(x.AttacksPassed))))
	} else if x.Attacks > 0 {
		s = append(s, l.t("exp.blocked", l.num(float64(x.Attacks))))
	}
	if x.group != "" {
		s = append(s, l.t("exp."+x.group))
	}
	if x.Answered == 0 {
		s = append(s, l.t("exp.silent"))
	}
	if len(s) == 0 {
		return strings.Join(x.Services, ", ")
	}
	return strings.Join(s, ", ")
}

// hostWhy cihazın puanının bir nedenidir.
func (l lang) hostWhy(r hostrisk.Reason, h hostrisk.Host) string {
	n := l.num(float64(r.Count))
	switch r.Type {
	case hostrisk.ByIncident:
		for _, x := range h.Incidents {
			if x.ID == r.Key {
				return l.t("host.incident", x.Number, l.t("inc.t."+incident.Type(x.Kinds)))
			}
		}
	case hostrisk.ByAnomaly:
		if r.Count > 1 {
			return l.t("k."+r.Key) + " (" + n + ")"
		}
		return l.t("k." + r.Key)
	case hostrisk.ByExposed:
		return l.t("host.exposed", n)
	}
	if r.Key == "src" {
		return l.t("host.out", n)
	}
	return l.t("host.passed", n)
}

func (p *pdf) hosts() {
	d, l := p.d, p.l
	p.section(l.t("host"), l.t("host.sub"), 50)
	if len(d.Hosts) == 0 {
		p.note(l.t("host.none"))
		return
	}
	var high, medium, open, exposed int
	for _, h := range d.Hosts {
		switch hostrisk.Level(h.Score) {
		case anomaly.High:
			high++
		case anomaly.Medium:
			medium++
		}
		if len(h.Incidents) > 0 {
			open++
		}
		if len(h.Services) > 0 {
			exposed++
		}
	}
	p.stats([4][2]string{{l.t("host.high"), l.num(float64(high))}, {l.t("host.medium"), l.num(float64(medium))}, {l.t("host.open"), l.num(float64(open))}, {l.t("host.internet"), l.num(float64(exposed))}})
	n := min(len(d.Hosts), hostRows)
	p.table([]column{{l.t("col.risk"), 24}, {l.t("col.device"), 46}, {l.t("col.reason"), 84}, {l.t("inc.last"), 24}}, n, 7, func(i, c int) (string, rgb, bool) {
		h := d.Hosts[i]
		switch c {
		case 0:
			k := hostrisk.Level(h.Score)
			return l.t("sev."+k) + " · " + fmt.Sprint(h.Score), sevColor[k], true
		case 1:
			return d.named(h.IP), ink, false
		case 2:
			var s []string
			for _, r := range h.Reasons[:min(len(h.Reasons), hostReasons)] {
				s = append(s, l.hostWhy(r, h))
			}
			return strings.Join(s, ", "), muted, false
		}
		return h.Last.In(d.Loc).Format("02.01.2006"), muted, false
	})
	p.more(len(d.Hosts) - n)
}

func (p *pdf) exposed() {
	d, l := p.d, p.l
	p.section(l.t("exp"), l.t("exp.sub"), 50)
	if len(d.Exposed) == 0 {
		p.note(l.t("exp.none"))
		return
	}
	var high, fresh, passed uint64
	for _, x := range d.Exposed {
		if x.risk == "high" {
			high++
		}
		if x.isNew {
			fresh++
		}
		passed += x.AttacksPassed
	}
	p.stats([4][2]string{{l.t("exp.total"), l.num(float64(len(d.Exposed)))}, {l.t("exp.high"), l.num(float64(high))}, {l.t("exp.new"), l.num(float64(fresh))}, {l.t("exp.passedall"), l.num(float64(passed))}})
	n := min(len(d.Exposed), exposedRows)
	p.table([]column{{l.t("col.risk"), 18}, {l.t("exp.public"), 31}, {l.t("exp.server"), 44}, {l.t("col.reason"), 47}, {l.t("exp.srcs"), 14}, {l.t("col.first"), 24}}, n, 7, func(i, c int) (string, rgb, bool) {
		x := d.Exposed[i]
		switch c {
		case 0:
			return l.t("sev." + x.risk), sevColor[x.risk], true
		case 1:
			if len(x.Public) > 0 {
				return x.Public[0], ink, false
			}
			return "—", muted, false
		case 2:
			if x.Local {
				return first(d.names[x.Devid], x.Devid) + " (" + l.t("exp.firewall") + ")", ink, false
			}
			if x.Port == 0 {
				return d.named(x.IP), ink, false
			}
			s := net.JoinHostPort(x.IP, strconv.Itoa(int(x.Port)))
			if d.host != nil {
				if h := d.host(x.IP); h != "" {
					s += " (" + h + ")"
				}
			}
			return s, ink, false
		case 3:
			return l.exposedWhy(x), muted, false
		case 4:
			return l.num(float64(x.Srcs)), ink, false
		}
		if x.isNew {
			return l.t("exp.isnew") + " · " + x.First.In(d.Loc).Format("02.01"), blue, true
		}
		return x.First.In(d.Loc).Format("02.01.2006"), muted, false
	})
	p.more(len(d.Exposed) - n)
}

func (p *pdf) accounts() {
	d, l := p.d, p.l
	p.section(l.t("acc"), l.t("acc.sub"), 50)
	if len(d.Accounts) == 0 {
		p.note(l.t("acc.none"))
		return
	}
	var risky, admins, fails uint64
	for _, a := range d.Accounts {
		if a.Score >= 30 {
			risky++
		}
		if slices.Contains(a.Kinds, "admin") {
			admins++
		}
		fails += a.Fail
	}
	p.stats([4][2]string{{l.t("acc.total"), l.num(float64(len(d.Accounts)))}, {l.t("acc.risky"), l.num(float64(risky))}, {l.t("acc.admins"), l.num(float64(admins))}, {l.t("acc.fails"), l.num(float64(fails))}})
	n := min(len(d.Accounts), accountRows)
	p.table([]column{{l.t("col.risk"), 22}, {l.t("who.account"), 42}, {l.t("acc.found"), 46}, {l.t("acc.logins"), 14}, {l.t("acc.failed"), 17}, {l.t("acc.lands"), 37}}, n, 7, func(i, c int) (string, rgb, bool) {
		a := d.Accounts[i]
		switch c {
		case 0:
			k, col := scoreLevel(a.Score)
			if a.Score == 0 {
				return l.t(k), col, false
			}
			return l.t(k) + " · " + fmt.Sprint(a.Score), col, true
		case 1:
			if a.name != "" {
				return a.name + " (" + a.User + ")", ink, false
			}
			return a.User, ink, false
		case 2:
			var s []string
			for _, x := range a.Anomalies {
				if t := l.t("k." + x.Kind); !slices.Contains(s, t) {
					s = append(s, t)
				}
			}
			return first(strings.Join(s, ", "), "—"), muted, false
		case 3:
			return l.num(float64(a.OK)), ink, false
		case 4:
			return l.num(float64(a.Fail)), ink, false
		}
		var s []string
		for _, cc := range a.Countries {
			s = append(s, country(l, cc))
		}
		return first(strings.Join(s, ", "), "—"), muted, false
	})
	p.more(len(d.Accounts) - n)
}

func (p *pdf) uploads() {
	d, l := p.d, p.l
	u := d.Uploads
	p.section(l.t("up"), l.t("up.sub"), 70)
	if u.Total == 0 {
		p.note(l.t("up.none"))
		return
	}
	hasPrev := u.HasPrev(d.UpStart.Add(-12*time.Hour), d.UpDays) // sınır bir önceki günün öğlenidir
	change := "—"
	if hasPrev {
		change = l.delta(u.Total, u.Prev)
	}
	p.stats([4][2]string{{l.t("up.total"), l.bytes(float64(u.Total))}, {l.t("up.change"), change}, {l.t("up.hosts"), l.num(float64(u.HostCount))}, {l.t("up.new"), l.num(float64(d.NewDests))}})
	if d.UpDays > 1 {
		const h = 46.0
		p.need(h)
		v := make([]float64, d.UpDays)
		var peak float64
		for _, x := range u.Days {
			if i := int(x.Day.Sub(d.UpStart) / day); i >= 0 && i < len(v) {
				v[i] = float64(x.Bytes)
				peak = max(peak, v[i])
			}
		}
		p.card(margin, p.y, bodyW, h)
		p.font("S", 9.5, ink)
		p.text(margin+4.5, p.y+7, l.t("up.daily"), "L")
		x, y, w, ch := margin+20, p.y+12, bodyW-25, 26.0
		p.font("", 7, muted)
		for i, t := range []float64{peak, peak / 2, 0} {
			p.text(x-1.5, y+ch*float64(i)/2+1, l.bytes(t), "R")
		}
		p.text(x, y+ch+4.5, l.dayText(d.UpStart.Format(time.DateOnly)), "L")
		p.text(x+w, y+ch+4.5, l.dayText(d.UpStart.AddDate(0, 0, d.UpDays-1).Format(time.DateOnly)), "R")
		p.columns(x, y, w, ch, peak, v, one2(blue))
		p.y += h + 5
	}
	var ch, to []item
	for _, c := range u.Channels {
		ch = append(ch, item{name: l.t("up." + c.Name), v: float64(c.Bytes), label: l.bytes(float64(c.Bytes))})
	}
	for _, x := range u.Dests {
		if x.Key != "" && len(to) < 8 {
			to = append(to, item{name: first(x.Org, x.Key), v: float64(x.Bytes), label: l.bytes(float64(x.Bytes))})
		}
	}
	const w = (bodyW - 6) / 2
	h := 12 + 8.2*float64(max(len(ch), len(to), 1))
	p.need(h)
	p.bars(margin, p.y, w, l.t("up.channels"), ch, one(teal))
	p.bars(margin+w+6, p.y, w, l.t("up.dests"), to, one(violet))
	p.y += h + 6

	n := min(len(u.Hosts), uploadRows)
	p.table([]column{{l.t("col.device"), 42}, {l.t("col.user"), 23}, {l.t("col.sent"), 18}, {l.t("up.change"), 15}, {l.t("up.top"), 32}, {l.t("acc.found"), 48}}, n, 7, func(i, c int) (string, rgb, bool) {
		x := u.Hosts[i]
		switch c {
		case 0:
			return d.named(x.IP), ink, false
		case 1:
			return first(strings.Join(x.Users, ", "), "—"), muted, false
		case 2:
			return l.bytes(float64(x.Bytes)), ink, false
		case 3:
			if !hasPrev {
				return "—", muted, false
			}
			return l.delta(x.Bytes, x.Prev), muted, false
		case 4:
			return first(x.TopDest, "—"), ink, false
		}
		var s []string
		for _, k := range d.UpFound[x.IP] {
			s = append(s, l.t("k."+k))
		}
		if len(s) == 0 {
			return "—", muted, false
		}
		return strings.Join(s, ", "), red, true
	})
	p.more(int(u.HostCount) - n)
}
