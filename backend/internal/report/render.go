package report

import (
	"cmp"
	_ "embed"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"

	"kyr-analyzer/backend/internal/store"
)

// Inter (SIL OFL 1.1, fonts/LICENSE.txt): Türkçe harfler gömülü yazı tipiyle doğru çıkar.
var (
	//go:embed fonts/Inter-Regular.ttf
	fontRegular []byte
	//go:embed fonts/Inter-SemiBold.ttf
	fontSemi []byte
	//go:embed fonts/Inter-Bold.ttf
	fontBold []byte
)

type rgb [3]int

var (
	navy   = rgb{11, 18, 32}
	ink    = rgb{15, 23, 42}
	muted  = rgb{100, 116, 139}
	line   = rgb{226, 232, 240}
	card   = rgb{248, 250, 252}
	white  = rgb{255, 255, 255}
	blue   = rgb{37, 99, 235}
	sky    = rgb{56, 189, 248}
	red    = rgb{220, 38, 38}
	orange = rgb{234, 88, 12}
	amber  = rgb{217, 119, 6}
	green  = rgb{22, 163, 74}
	violet = rgb{124, 58, 237}
	teal   = rgb{13, 148, 136}
	slate  = rgb{148, 163, 184}
)

var palette = []rgb{blue, teal, amber, violet, sky, orange, green, slate}

var sevColor = map[string]rgb{"critical": red, "high": orange, "medium": amber, "low": blue}

const (
	pageW, pageH = 210.0, 297.0
	margin       = 16.0
	bodyW        = pageW - 2*margin
	bottom       = pageH - 18
)

type pdf struct {
	*fpdf.Fpdf
	d *Data
	l lang
	y float64

	plain bool // kapaksız belge
}

// clean yazı tipinin çizemeyeceği denetim karakterlerini ve BMP dışı rünleri değiştirir.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x20 || r == 0x7f:
			return ' '
		case r > 0xFFFF || r == 0xFFFD:
			return '?'
		}
		return r
	}, s)
}

func (p *pdf) font(style string, size float64, c rgb) {
	p.SetFont("Inter"+style, "", size)
	p.SetTextColor(c[0], c[1], c[2])
}

func (p *pdf) fill(c rgb)   { p.SetFillColor(c[0], c[1], c[2]) }
func (p *pdf) stroke(c rgb) { p.SetDrawColor(c[0], c[1], c[2]) }

// fit metni w genişliğine sığacak biçimde "…" ile kısaltır (geçerli yazı tipiyle).
func (p *pdf) fit(s string, w float64) string {
	s = clean(s)
	if p.GetStringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		m := (lo + hi + 1) / 2
		if p.GetStringWidth(string(r[:m])+"…") <= w {
			lo = m
		} else {
			hi = m - 1
		}
	}
	return string(r[:lo]) + "…"
}

// text (x, y) taban çizgisine yazar; align L, C ya da R.
func (p *pdf) text(x, y float64, s, align string) {
	s = clean(s)
	switch align {
	case "C":
		x -= p.GetStringWidth(s) / 2
	case "R":
		x -= p.GetStringWidth(s)
	}
	p.Text(x, y, s)
}

func (p *pdf) box(x, y, w, h, r float64, c rgb) {
	p.fill(c)
	p.RoundedRect(x, y, w, h, r, "1234", "F")
}

func (p *pdf) card(x, y, w, h float64) {
	p.fill(card)
	p.stroke(line)
	p.SetLineWidth(0.2)
	p.RoundedRect(x, y, w, h, 2.5, "1234", "FD")
}

// newPDF yazı tipleri ve belge bilgileri hazır boş bir belge açar.
func newPDF(d *Data) *pdf {
	f := fpdf.New("P", "mm", "A4", "")
	f.AddUTF8FontFromBytes("Inter", "", fontRegular)
	f.AddUTF8FontFromBytes("InterS", "", fontSemi)
	f.AddUTF8FontFromBytes("InterB", "", fontBold)
	f.SetAutoPageBreak(false, 0)
	f.SetMargins(margin, margin, margin)
	f.AliasNbPages("{np}")
	p := &pdf{Fpdf: f, d: d, l: langOf(d.Spec.Lang)}
	f.SetTitle(clean(p.title()), true)
	f.SetCreator("kyr-analyzer", true)
	f.SetCreationDate(d.Now)
	return p
}

// Render raporu PDF olarak yazar.
func Render(w io.Writer, d *Data) error {
	p := newPDF(d)
	f := p.Fpdf

	p.cover()
	f.SetHeaderFunc(p.header)
	f.SetFooterFunc(p.footer)
	p.newPage()
	for _, s := range []struct {
		sec  string
		draw func()
	}{
		{SecProfile, p.profile}, {SecSummary, p.summary}, {SecPosture, p.posture}, {SecAdvice, p.advice}, {SecTrend, p.trend}, {SecHeatmap, p.heatmap}, {SecBreakdown, p.breakdown}, {SecDevices, p.devices},
		{SecTalkers, p.talkers}, {SecApps, p.apps}, {SecWeb, p.web}, {SecURLs, p.urls}, {SecUsers, p.users}, {SecThreats, func() { p.threats(); p.badUsers(); p.threatDetail() }},
		{SecPorts, p.ports}, {SecHosts, p.hosts}, {SecExposed, p.exposed}, {SecAccounts, p.accounts}, {SecUploads, p.uploads}, {SecAnomalies, p.anomalies}, {SecBans, p.bans}, {SecAdmin, p.admin}, {SecLogs, p.logs},
	} {
		if d.Spec.has(s.sec) {
			s.draw()
		}
	}
	return f.Output(w)
}

func (p *pdf) title() string {
	if p.d.Spec.Title != "" {
		return p.d.Spec.Title
	}
	if u := p.d.Person; u != nil {
		return p.l.t("title.who") + ": " + u.label()
	}
	return p.l.t("title")
}

func (p *pdf) period() string {
	f := p.d.Spec.Filter
	return p.l.date(f.From.In(p.d.Loc)) + " – " + p.l.date(f.To.In(p.d.Loc))
}

func (p *pdf) newPage() {
	p.AddPage()
	p.y = 30
}

// need h yüksekliği sığmıyorsa yeni sayfa açar.
func (p *pdf) need(h float64) {
	if p.y+h > bottom {
		p.newPage()
	}
}

func (p *pdf) shield(x, y, s float64, c rgb) {
	p.fill(c)
	p.Polygon([]fpdf.PointType{{X: x + s/2, Y: y}, {X: x + s, Y: y + s*0.16}, {X: x + s, Y: y + s*0.55}, {X: x + s*0.8, Y: y + s*0.85},
		{X: x + s/2, Y: y + s*1.05}, {X: x + s*0.2, Y: y + s*0.85}, {X: x, Y: y + s*0.55}, {X: x, Y: y + s*0.16}}, "F")
}

// cover koyu zeminli kapak: ağ deseni, başlık, risk göstergesi ve künye.
func (p *pdf) cover() {
	d, l := p.d, p.l
	p.AddPage()
	p.LinearGradient(0, 0, pageW, pageH, 11, 18, 32, 22, 45, 92, 0, 0, 1, 1)
	// Ağ deseni: sabit üreteç, her raporda aynı görünüm.
	type pt struct{ x, y float64 }
	var pts []pt
	seed := uint32(7)
	next := func() float64 { seed = seed*1664525 + 1013904223; return float64(seed>>8) / float64(1<<24) }
	for i := 0; i < 46; i++ {
		pts = append(pts, pt{85 + next()*135, -5 + next()*135})
	}
	p.stroke(sky)
	p.SetLineWidth(0.15)
	for i, a := range pts {
		for _, b := range pts[i+1:] {
			if dist := math.Hypot(a.x-b.x, a.y-b.y); dist < 30 {
				p.SetAlpha(0.38*(1-dist/30), "Normal")
				p.Line(a.x, a.y, b.x, b.y)
			}
		}
	}
	for i, a := range pts {
		r := 0.5 + next()*0.9
		c := sky
		if i%9 == 0 {
			c, r = rgb{251, 146, 60}, r+0.6
		}
		p.fill(c)
		p.SetAlpha(0.14, "Normal")
		p.Circle(a.x, a.y, r*3, "F")
		p.SetAlpha(0.9, "Normal")
		p.Circle(a.x, a.y, r, "F")
	}
	p.SetAlpha(1, "Normal")

	p.shield(margin, 22, 9, sky)
	p.shield(margin+2.2, 24.4, 4.6, navy)
	p.font("S", 13, white)
	p.text(margin+13, 28.6, "kyr-analyzer", "L")

	p.fill(sky)
	p.Rect(margin, 132, 18, 1.2, "F")
	p.font("B", 32, white)
	y := 148.0
	for _, s := range p.wrap(p.title(), bodyW, 3) {
		p.text(margin, y, s, "L")
		y += 13
	}
	p.font("", 13, rgb{186, 206, 235})
	p.text(margin, y, p.period(), "L")

	p.gauge(pageW-margin-26, 214, 21)

	dev := l.t("alldev")
	if len(d.Spec.Filter.Devids) > 0 || len(d.Devices) <= 3 && len(d.Devices) > 0 {
		dev = strings.Join(d.Devices, ", ")
	}
	info := [][2]string{{"devices", dev}, {"filter", p.filterText()}, {"prepared", d.User}, {"created", l.date(d.Now.In(d.Loc))}}
	y = 200
	for _, kv := range info {
		p.font("S", 7.5, sky)
		p.text(margin, y, l.t(kv[0]), "L")
		p.font("", 11, white)
		p.text(margin, y+5.6, p.fit(kv[1], 108), "L")
		y += 15
	}
}

// filterText uygulanan süzgeçleri "alan: değer" olarak özetler.
func (p *pdf) filterText() string {
	f := p.d.Spec.Filter
	var s []string
	add := func(k string, v []string, neg bool) {
		if len(v) == 0 {
			return
		}
		op := ": "
		if neg {
			op = " ≠ "
		}
		s = append(s, k+op+strings.Join(v, ", "))
	}
	if f.Who != "" {
		s = append(s, p.l.t("col.user")+": "+f.Who)
	}
	add("type", f.Types, false)
	add("action", f.Actions, false)
	add("vd", f.VDs, false)
	for _, c := range f.Fields {
		add(c.Field, c.Values, c.Negate)
	}
	if f.Q != "" {
		s = append(s, `"`+f.Q+`"`)
	}
	if len(s) == 0 {
		return p.l.t("none")
	}
	return strings.Join(s, " · ")
}

// wrap metni w genişliğinde en çok n satıra böler (geçerli yazı tipiyle).
func (p *pdf) wrap(s string, w float64, n int) []string {
	var out []string
	cur := ""
	for _, word := range strings.Fields(clean(s)) {
		t := strings.TrimSpace(cur + " " + word)
		if cur != "" && p.GetStringWidth(t) > w {
			out, cur = append(out, cur), word
			continue
		}
		cur = t
	}
	if cur != "" {
		out = append(out, cur)
	}
	if len(out) > n {
		out[n-1] = strings.Join(out[n-1:], " ")
		out = out[:n]
	}
	for i := range out {
		out[i] = p.fit(out[i], w)
	}
	return out
}

func riskLevel(r int) (string, rgb) {
	switch {
	case r >= 60:
		return "risk.high", rgb{248, 113, 113}
	case r >= 25:
		return "risk.mid", rgb{251, 191, 36}
	}
	return "risk.low", rgb{74, 222, 128}
}

// ring iki yarıçap arasındaki yay dilimini çizer; açılar derece, 0 = yukarı, saat yönü.
func (p *pdf) ring(cx, cy, r0, r1, a0, a1 float64, c rgb) {
	if a1 <= a0 {
		return
	}
	n := max(2, int((a1-a0)/3))
	pts := make([]fpdf.PointType, 0, 2*n+2)
	at := func(r, a float64) fpdf.PointType {
		s, co := math.Sincos(a * math.Pi / 180)
		return fpdf.PointType{X: cx + r*s, Y: cy - r*co}
	}
	for i := 0; i <= n; i++ {
		pts = append(pts, at(r1, a0+(a1-a0)*float64(i)/float64(n)))
	}
	for i := n; i >= 0; i-- {
		pts = append(pts, at(r0, a0+(a1-a0)*float64(i)/float64(n)))
	}
	p.fill(c)
	p.Polygon(pts, "F")
}

// gauge kapağın göstergesidir: güvenlik durumu bölümü varsa güvenlik puanı, yoksa anomalilerin risk puanı.
func (p *pdf) gauge(cx, cy, r float64) {
	key, c := riskLevel(p.d.Risk)
	n, name := p.d.Risk, "risk"
	if s := p.d.Posture; s != nil && s.HasData {
		n, name, key = s.Score, "post.score", "post."+s.Level
		c = mix(levelColor[s.Level], white, 0.35)
	}
	p.dial(cx, cy, r, n, p.l.t(key), c, white, rgb{44, 64, 104})
	p.font("", 8.5, rgb{186, 206, 235})
	p.text(cx, cy+r+1, p.l.t(name), "C")
}

// dial 0-100 arası puanı yay göstergesiyle çizer.
func (p *pdf) dial(cx, cy, r float64, n int, label string, c, num, track rgb) {
	p.ring(cx, cy, r-4, r, -130, 130, track)
	p.ring(cx, cy, r-4, r, -130, -130+260*float64(max(n, 1))/100, c)
	p.font("B", 28*r/21, num)
	p.text(cx, cy+3.5, fmt.Sprint(n), "C")
	p.font("S", 9.5*r/21, c)
	p.text(cx, cy+10*r/21, label, "C")
}

func (p *pdf) header() {
	p.shield(margin, 11.4, 4, blue)
	p.font("S", 8.5, ink)
	p.text(margin+6, 14.8, p.fit(p.title(), 80), "L")
	p.font("", 8, muted)
	p.text(pageW-margin, 14.8, p.period(), "R")
	p.stroke(line)
	p.SetLineWidth(0.2)
	p.Line(margin, 19, pageW-margin, 19)
}

func (p *pdf) footer() {
	if p.PageNo() == 1 && !p.plain {
		return // kapak
	}
	p.font("", 7.5, muted)
	p.text(margin, pageH-9, "kyr-analyzer", "L")
	// {np} toplam sayfa sayısıyla değişir; sağa hizada genişliği yaklaşık verilir.
	p.Text(pageW-margin-18, pageH-9, fmt.Sprintf("%s %d / {np}", p.l.t("page"), p.PageNo()))
}

// section bölüm başlığını yazar; ardından gelecek içerikle birlikte h yüksekliği ister.
func (p *pdf) section(title, sub string, h float64) {
	p.need(h + 14)
	p.fill(blue)
	p.RoundedRect(margin, p.y-4.6, 1.4, 9.6, 0.7, "1234", "F")
	p.font("B", 14, ink)
	p.text(margin+4.5, p.y, title, "L")
	p.font("", 8.5, muted)
	p.text(margin+4.5, p.y+4.8, sub, "L")
	p.y += 10
}

func (p *pdf) summary() {
	d, l := p.d, p.l
	p.section(l.t("summary"), l.t("summary.sub"), 90)
	type kpi struct {
		key, val  string
		cur, prev float64
		c         rgb
		badUp     int // 1: artış olumsuz, 0: yansız
	}
	ks := []kpi{
		{"logs", l.short(float64(d.Cur.Logs)), float64(d.Cur.Logs), float64(d.Prev.Logs), blue, 0},
		{"blocked", l.short(float64(d.Cur.Blocked)), float64(d.Cur.Blocked), float64(d.Prev.Blocked), red, 1},
		{"attacks", l.short(float64(d.Cur.Attacks)), float64(d.Cur.Attacks), float64(d.Prev.Attacks), orange, 1},
		{"traffic", l.bytes(float64(d.Cur.SentBytes + d.Cur.RcvdBytes)), float64(d.Cur.SentBytes + d.Cur.RcvdBytes), float64(d.Prev.SentBytes + d.Prev.RcvdBytes), teal, 0},
		{"eps", l.dec(d.Cur.EPS, 2), 0, 0, violet, 0},
		{"anoms", fmt.Sprint(len(d.Anomalies)), 0, 0, amber, 0},
	}
	const gap, h = 4.0, 25.0
	w := (bodyW - 2*gap) / 3
	for i, k := range ks {
		x, y := margin+float64(i%3)*(w+gap), p.y+float64(i/3)*(h+gap)
		p.card(x, y, w, h)
		p.box(x+4, y+4.6, 2.4, 2.4, 1.2, k.c)
		p.font("", 8.5, muted)
		p.text(x+8.4, y+6.8, l.t(k.key), "L")
		p.font("B", 18, ink)
		p.text(x+4, y+15.6, k.val, "L")
		if d.HasPrev && k.prev > 0 {
			c := k.cur/k.prev - 1
			sign, col := "+", muted
			if c < 0 {
				sign = "−"
			}
			if k.badUp == 1 && math.Abs(c) >= 0.01 {
				col = green
				if c > 0 {
					col = red
				}
			}
			p.font("S", 8, col)
			s := sign + l.pct(math.Abs(c))
			p.text(x+4, y+21.4, s, "L")
			sw := p.GetStringWidth(s)
			p.font("", 7.5, muted)
			p.text(x+5.4+sw, y+21.4, l.t("vsprev"), "L")
		}
	}
	p.y += 2*h + gap + 6

	ins := d.insights()
	bh := 11 + 6.4*float64(len(ins))
	p.need(bh)
	p.box(margin, p.y, bodyW, bh, 2.5, rgb{239, 246, 255})
	p.font("S", 10, rgb{30, 64, 175})
	p.text(margin+5, p.y+7, l.t("highlights"), "L")
	for i, s := range ins {
		y := p.y + 13.4 + 6.4*float64(i)
		p.fill(blue)
		p.Circle(margin+6, y-1.1, 0.7, "F")
		p.font("", 9.2, ink)
		p.text(margin+9.5, y, p.fit(s, bodyW-15), "L")
	}
	p.y += bh + 13
}

// niceMax eksen için yuvarlak üst sınır verir.
func niceMax(v float64) float64 {
	if v <= 4 {
		return 4
	}
	m := math.Pow(10, math.Floor(math.Log10(v)))
	for _, k := range []float64{1, 2, 4, 5, 8, 10} {
		if v <= k*m {
			return k * m
		}
	}
	return 10 * m
}

func (p *pdf) trend() {
	d, l := p.d, p.l
	const h = 58.0
	p.section(l.t("trend"), l.t("trend.sub"), h+14)
	x0, y0, w := margin+12, p.y+8, bodyW-12
	p.legend(margin+12, p.y+2.5, []string{l.t("blocked"), l.t("passed")}, []rgb{red, blue})
	var peak float64
	for _, b := range d.Series {
		peak = max(peak, b.Passed+b.Denied)
	}
	top := niceMax(peak)
	p.SetLineWidth(0.15)
	for i := 0; i <= 4; i++ {
		y := y0 + h - h*float64(i)/4
		p.stroke(line)
		p.Line(x0, y, x0+w, y)
		p.font("", 7, muted)
		p.text(x0-2, y+1, l.short(top*float64(i)/4), "R")
	}
	n := len(d.Series)
	if n > 0 {
		X := func(i int) float64 {
			if n == 1 {
				return x0 + w/2
			}
			return x0 + w*float64(i)/float64(n-1)
		}
		Y := func(v float64) float64 { return y0 + h - h*v/top }
		area := func(lo, hi func(bucket) float64, c rgb) {
			pts := make([]fpdf.PointType, 0, 2*n)
			for i, b := range d.Series {
				pts = append(pts, fpdf.PointType{X: X(i), Y: Y(hi(b))})
			}
			for i := n - 1; i >= 0; i-- {
				pts = append(pts, fpdf.PointType{X: X(i), Y: Y(lo(d.Series[i]))})
			}
			p.fill(c)
			p.SetAlpha(0.28, "Normal")
			p.Polygon(pts, "F")
			p.SetAlpha(1, "Normal")
			p.stroke(c)
			p.SetLineWidth(0.45)
			for i := 1; i < n; i++ {
				p.Line(pts[i-1].X, pts[i-1].Y, pts[i].X, pts[i].Y)
			}
		}
		denied := func(b bucket) float64 { return b.Denied }
		area(denied, func(b bucket) float64 { return b.Denied + b.Passed }, blue)
		area(func(bucket) float64 { return 0 }, denied, red)
		ticks := min(6, n)
		p.font("", 7, muted)
		for i := 0; i < ticks; i++ {
			j := 0
			if ticks > 1 {
				j = i * (n - 1) / (ticks - 1)
			}
			t := d.Series[j].T.In(d.Loc)
			s := fmt.Sprintf("%d %s", t.Day(), months[l][t.Month()-1])
			if d.Step < 24*time.Hour {
				s += " " + t.Format("15:04")
			}
			al := "C"
			if i == 0 {
				al = "L"
			} else if i == ticks-1 {
				al = "R"
			}
			p.text(X(j), y0+h+4.5, s, al)
		}
	}
	p.y = y0 + h + 18
}

func (p *pdf) legend(x, y float64, names []string, cs []rgb) {
	p.font("", 8, ink)
	for i, s := range names {
		p.box(x, y-2.2, 2.6, 2.6, 0.6, cs[i])
		p.text(x+4, y, s, "L")
		x += 9 + p.GetStringWidth(s)
	}
}

func mix(a, b rgb, t float64) rgb {
	var o rgb
	for i := range o {
		o[i] = int(float64(a[i]) + (float64(b[i])-float64(a[i]))*t)
	}
	return o
}

func (p *pdf) heatmap() {
	d, l := p.d, p.l
	if !d.HasMap {
		return // iki günden kısa aralıkta haftalık desen anlamlı değildir
	}
	const ch = 6.4
	p.section(l.t("heat"), l.t("heat.sub"), 7*ch+16)
	x0, cw := margin+12, (bodyW-12)/24
	var peak float64
	for _, r := range d.Heat {
		for _, v := range r {
			peak = max(peak, v)
		}
	}
	lo, hi := rgb{241, 245, 249}, rgb{30, 64, 175}
	for r := range d.Heat {
		y := p.y + float64(r)*ch
		p.font("", 7.5, muted)
		p.text(margin, y+4.2, weekdays[l][r], "L")
		for c, v := range d.Heat[r] {
			t := 0.0
			if peak > 0 {
				t = math.Sqrt(v / peak) // düşük değerler de ayırt edilsin
			}
			p.box(x0+float64(c)*cw+0.3, y+0.3, cw-0.6, ch-0.6, 0.8, mix(lo, hi, t))
		}
	}
	y := p.y + 7*ch + 4
	p.font("", 7, muted)
	for c := 0; c < 24; c += 3 {
		p.text(x0+(float64(c)+0.5)*cw, y, fmt.Sprintf("%02d", c), "C")
	}
	x := pageW - margin - 40
	p.text(x-1.5, y+6, l.t("less"), "R")
	for i := 0; i < 6; i++ {
		p.box(x+float64(i)*5, y+3.2, 4.6, 3.2, 0.6, mix(lo, hi, float64(i)/5))
	}
	p.text(x+31.5, y+6, l.t("more"), "L")
	p.y = y + 20
}

type item struct {
	name  string
	v     float64
	label string  // boşsa v yazılır
	full  float64 // çubuğun tamamı; 0 ise listedeki en büyük değer
}

func items(rows []store.TopRow) []item {
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{name: r.Key, v: float64(r.Logs)})
	}
	return out
}

// bars başlıklı yatay çubuk listesi çizer ve yüksekliğini döndürür.
func (p *pdf) bars(x, y, w float64, title string, list []item, col func(i int, it item) rgb) float64 {
	const rh = 8.2
	h := 12 + rh*float64(max(len(list), 1))
	p.card(x, y, w, h)
	p.font("S", 9.5, ink)
	p.text(x+4.5, y+7, title, "L")
	if len(list) == 0 {
		p.font("", 8.5, muted)
		p.text(x+4.5, y+14, p.l.t("nodata"), "L")
		return h
	}
	var peak float64
	for _, it := range list {
		peak = max(peak, it.v)
	}
	for i, it := range list {
		yy := y + 13 + rh*float64(i)
		p.font("S", 8, ink)
		val := first(it.label, p.l.num(it.v))
		p.text(x+w-4.5, yy, val, "R")
		vw := p.GetStringWidth(val)
		p.font("", 8, ink)
		p.text(x+4.5, yy, p.fit(it.name, w-14-vw), "L")
		p.box(x+4.5, yy+1.5, w-9, 1.7, 0.85, line)
		if bw := (w - 9) * it.v / cmp.Or(it.full, peak); bw > 1.7 {
			p.box(x+4.5, yy+1.5, bw, 1.7, 0.85, col(i, it))
		} else if it.v > 0 {
			p.fill(col(i, it))
			p.Circle(x+5.35, yy+2.35, 0.85, "F")
		}
	}
	return h
}

func one(c rgb) func(int, item) rgb { return func(int, item) rgb { return c } }

func actionColor(i int, it item) rgb {
	switch {
	case store.IsBlocked(it.name):
		return red
	case it.name == "accept":
		return green
	}
	return palette[i%len(palette)]
}

func (p *pdf) breakdown() {
	d, l := p.d, p.l
	list := items(d.Actions)
	const w, r = (bodyW - 6) / 2, 24.0
	h := max(66, 12+8.2*float64(len(d.Types)))
	p.section(l.t("breakdown"), l.t("break.sub"), h)
	p.card(margin, p.y, w, h)
	p.font("S", 9.5, ink)
	p.text(margin+4.5, p.y+7, l.t("byaction"), "L")
	var total float64
	for _, it := range list {
		total += it.v
	}
	cx, cy := margin+4.5+r, p.y+12+r
	if total == 0 {
		p.font("", 8.5, muted)
		p.text(margin+4.5, p.y+14, l.t("nodata"), "L")
	} else {
		a := 0.0
		for i, it := range list {
			b := a + 360*it.v/total
			p.ring(cx, cy, r-8.5, r, a, b, actionColor(i, it))
			a = b
		}
		p.font("B", 12, ink)
		p.text(cx, cy+1.2, l.short(total), "C")
		p.font("", 7, muted)
		p.text(cx, cy+5.4, "log", "C")
		lx := cx + r + 4
		for i, it := range list {
			y := p.y + 15 + 6.2*float64(i)
			p.box(lx, y-2.2, 2.4, 2.4, 0.6, actionColor(i, it))
			p.font("S", 7.5, ink)
			pc := l.pct(it.v / total)
			p.text(margin+w-3.5, y, pc, "R")
			pw := p.GetStringWidth(pc)
			p.font("", 7.5, ink)
			p.text(lx+3.6, y, p.fit(it.name, margin+w-3.5-pw-lx-5), "L")
		}
	}
	p.bars(margin+w+6, p.y, w, l.t("bytype"), items(d.Types), func(i int, _ item) rgb { return palette[i%len(palette)] })
	p.y += h + 13
}

// pair iki çubuk listesini yan yana çizer.
func (p *pdf) pair(title, sub, ta string, a []item, ca func(int, item) rgb, tb string, b []item, cb func(int, item) rgb) {
	const w = (bodyW - 6) / 2
	h := 12 + 8.2*float64(max(len(a), len(b), 1))
	p.section(title, sub, h)
	p.bars(margin, p.y, w, ta, a, ca)
	p.bars(margin+w+6, p.y, w, tb, b, cb)
	p.y += h + 13
}

func (p *pdf) talkers() {
	p.pair(p.l.t("talkers"), p.l.t("talk.sub"), p.l.t("src"), p.d.hosts(p.d.Src), one(blue), p.l.t("dst"), p.d.hosts(p.d.Dst), one(teal))
}

func (p *pdf) apps() {
	p.pair(p.l.t("apps"), p.l.t("apps.sub"), p.l.t("app"), items(p.d.Apps), one(violet), p.l.t("land"), items(p.d.Lands), one(amber))
}

func (p *pdf) note(s string) {
	p.box(margin, p.y, bodyW, 13, 2.5, rgb{240, 253, 244})
	p.font("S", 9.5, rgb{22, 101, 52})
	p.text(margin+5, p.y+8, s, "L")
	p.y += 26
}

func (p *pdf) threats() {
	d, l := p.d, p.l
	defer func() {
		if len(d.PolicyMods) > 0 {
			p.pair(l.t("policy"), l.t("policy.sub"), l.t("bymod"), items(d.PolicyMods), one(slate), l.t("byname"), items(d.PolicyNames), one(slate))
		}
	}()
	if len(d.ThreatSev) == 0 && len(d.ThreatNames) == 0 {
		p.section(l.t("threat"), l.t("threat.sub"), 14)
		p.note(l.t("threat.none"))
		return
	}
	p.pair(l.t("threat"), l.t("threat.sub"), l.t("bysev"), items(d.ThreatSev), func(_ int, it item) rgb {
		if c, ok := sevColor[strings.ToLower(it.name)]; ok {
			return c
		}
		return slate
	}, l.t("bysig"), items(d.ThreatNames), one(orange))
}

type column struct {
	title string
	w     float64
}

// table başlığı her sayfada yineleyen bir tablo çizer; cell satır i, sütun c için metin ve renk verir.
func (p *pdf) table(cols []column, n int, rh float64, cell func(i, c int) (string, rgb, bool)) {
	head := func() {
		p.box(margin, p.y, bodyW, 7, 1.2, ink)
		x := margin
		for _, c := range cols {
			p.font("S", 7.5, white)
			p.text(x+2, p.y+4.7, p.fit(c.title, c.w-2.5), "L")
			x += c.w
		}
		p.y += 7
	}
	p.need(7 + 3*rh)
	head()
	for i := 0; i < n; i++ {
		if p.y+rh > bottom {
			p.newPage()
			head()
		}
		if i%2 == 1 {
			p.fill(card)
			p.Rect(margin, p.y, bodyW, rh, "F")
		}
		x := margin
		for c := range cols {
			s, col, pill := cell(i, c)
			style := ""
			if pill {
				style = "S"
			}
			p.font(style, 7.2, col)
			tx, tw := x+2, cols[c].w-3
			if pill {
				p.fill(col)
				p.Circle(x+3, p.y+rh/2, 0.8, "F")
				tx, tw = tx+3, tw-3
			}
			p.text(tx, p.y+rh/2+1, p.fit(s, tw), "L")
			x += cols[c].w
		}
		p.stroke(line)
		p.SetLineWidth(0.1)
		p.Line(margin, p.y+rh, pageW-margin, p.y+rh)
		p.y += rh
	}
}

const maxAnomalyRows = 60

func (p *pdf) anomalies() {
	d, l := p.d, p.l
	p.section(l.t("anom"), l.t("anom.sub"), 30)
	if len(d.Anomalies) == 0 {
		p.note(l.t("anom.none"))
		return
	}
	n := min(len(d.Anomalies), maxAnomalyRows)
	p.table([]column{{l.t("col.sev"), 20}, {l.t("col.what"), 74}, {l.t("col.obs"), 36}, {l.t("col.time"), 28}, {l.t("col.state"), 20}}, n, 7, func(i, c int) (string, rgb, bool) {
		a := d.Anomalies[i]
		switch c {
		case 0:
			return l.t("sev." + a.Severity), sevColor[a.Severity], true
		case 1:
			on := l.entity(a.Kind, a.Entity)
			if on == "" {
				if on = d.names[a.Devid]; on == "" {
					on = a.Devid
				}
			}
			return l.t("k."+a.Kind) + " · " + d.named(on), ink, false
		case 2:
			return l.observed(a.Kind, a.Observed, a.Expected), ink, false
		case 3:
			return a.FirstSeen.In(d.Loc).Format("02.01.2006 15:04"), muted, false
		}
		return l.t("st." + a.Status), muted, false
	})
	if more := len(d.Anomalies) - n; more > 0 {
		p.font("", 8, muted)
		p.text(margin, p.y+5, l.t("anom.more", more), "L")
		p.y += 5
	}
	p.y += 15
}

func str(m map[string]any, k string) string {
	if s, ok := m[k].(string); ok {
		return s
	}
	return ""
}

func first(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func endpoint(m map[string]any, side string) string {
	ip := str(m, side+"ip")
	port, _ := m[side+"port"].(uint16)
	if ip == "" || port == 0 {
		return first(ip, "—")
	}
	if strings.Contains(ip, ":") {
		ip = "[" + ip + "]"
	}
	return fmt.Sprintf("%s:%d", ip, port)
}

func (p *pdf) logs() {
	d, l := p.d, p.l
	p.section(l.t("logtable"), l.t("logtable.sub", l.num(float64(len(d.Rows)))), 30)
	if len(d.Rows) == 0 {
		p.note(l.t("log.none"))
		return
	}
	p.table([]column{{l.t("col.time"), 25}, {l.t("col.type"), 21}, {l.t("col.src"), 33}, {l.t("col.dst"), 33}, {l.t("col.svc"), 21}, {l.t("col.act"), 17}, {l.t("col.msg"), 28}}, len(d.Rows), 5.6, func(i, c int) (string, rgb, bool) {
		m := d.Rows[i]
		switch c {
		case 0:
			ts, _ := m["ts"].(int64)
			return time.UnixMilli(ts).In(d.Loc).Format("02.01.06 15:04:05"), muted, false
		case 1:
			return strings.Trim(str(m, "type")+"/"+str(m, "subtype"), "/"), ink, false
		case 2:
			return endpoint(m, "src"), ink, false
		case 3:
			return endpoint(m, "dst"), ink, false
		case 4:
			return first(str(m, "service"), str(m, "app"), "—"), ink, false
		case 5:
			a := str(m, "action")
			if a == "" {
				return "—", muted, false
			}
			if store.IsBlocked(a) {
				return a, red, true
			}
			if a == "accept" {
				return a, green, true
			}
			return a, ink, false
		}
		return first(str(m, "attack"), str(m, "msg"), str(m, "user"), str(m, "app"), str(m, "devname")), muted, false
	})
	p.y += 15
}
