package report

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Extra panelin log dışındaki verisidir; alanlar nil olabilir.
type Extra struct {
	Bans func(ctx context.Context, since time.Time) ([]store.Ban, error)
	User func(account string) (store.DirUser, bool)
	Host func(ip string) string

	Incidents func(ctx context.Context, from time.Time) ([]store.Incident, error)
	Posture   Posture
	Scanning  func(ctx context.Context) bool // anomali taraması açık
}

const (
	rawSpan   = 31 * 24 * time.Hour // ham log isteyen bölümler en çok bu kadar geriye bakar
	siteRows  = 12
	userRows  = 25
	urlRows   = 25
	adminRows = 40
	banRows   = 40
)

// webUser bir kullanıcının (adı yoksa adresin) web kullanımıdır.
type webUser struct {
	store.WebRow
	Name, Department, Site string
	Bytes                  uint64
}

// person tek kullanıcı raporunun konusudur.
type person struct {
	store.DirUser
	Key, Host string
	IPs       []string
	Web       store.WebRow // ziyaret toplamı
	Bytes     uint64
	Last      time.Time
}

type deviceRow struct {
	Name          string
	Logs, Blocked uint64
	Sent, Rcvd    uint64
}

type advice struct {
	key  string
	args []any
}

// collectPerson who seçiliyse kişiyi tanımlar; adresle tutulan kayıtları (anomali, engel) kişinin
// bilgisayarlarıyla sınırlar.
func (d *Data) collectPerson(ctx context.Context, src Source, ex Extra) error {
	d.host, d.lookup = ex.Host, ex.User
	f := d.Spec.Filter
	if f.Who == "" {
		return nil
	}
	p := &person{Key: f.Who}
	if d.lookup != nil {
		p.DirUser, _ = d.lookup(f.Who)
	}
	q := store.WebQuery{F: query.Snap(query.Filter{From: f.From, To: f.To, Devids: f.Devids, VDs: f.VDs}, query.Hour), Who: f.Who}
	for _, k := range []string{store.WebTraffic, store.WebFilter, store.WebDNS, store.WebApp} {
		q.Kind = k
		l, err := src.WebTop(ctx, q, "who", false, 1)
		if err != nil {
			return err
		}
		for _, x := range l {
			for _, ip := range x.IPs {
				if !slices.Contains(p.IPs, ip) {
					p.IPs = append(p.IPs, ip)
				}
			}
			if x.Last.After(p.Last) {
				p.Last = x.Last
			}
			if k == store.WebTraffic {
				p.Bytes = x.Sent + x.Rcvd
			} else if p.Web.Count == 0 {
				p.Web = x
			}
		}
	}
	if len(p.IPs) == 0 && strings.ContainsAny(f.Who, ".:") {
		p.IPs = []string{f.Who}
	}
	for _, ip := range p.IPs {
		if d.host != nil && p.Host == "" {
			p.Host = d.host(ip)
		}
	}
	d.Person = p
	d.Anomalies = slices.DeleteFunc(d.Anomalies, func(a store.Anomaly) bool { return !slices.Contains(p.IPs, a.Entity) })
	return nil
}

// label kişinin raporda görünen adıdır.
func (p *person) label() string { return first(p.Name, p.Key) }

// collectExtra ayrıntı bölümlerinin verisini toplar.
func (d *Data) collectExtra(ctx context.Context, src Source, ex Extra) error {
	sp, f := d.Spec, d.Spec.Filter
	raw := f
	if raw.To.Sub(raw.From) > rawSpan {
		raw.From = raw.To.Add(-rawSpan)
	}
	if sp.has(SecDevices) {
		s := query.ChooseTop(f, d.Now, true)
		sf := query.Snap(f, s)
		all, err := src.Top(ctx, sf, s, "devid", "logs", 50)
		if err != nil {
			return err
		}
		bf := sf
		bf.Actions = nil
		for _, a := range store.BlockedActions {
			if len(f.Actions) == 0 || slices.Contains(f.Actions, a) {
				bf.Actions = append(bf.Actions, a)
			}
		}
		den := map[string]uint64{}
		if len(bf.Actions) > 0 {
			l, err := src.Top(ctx, bf, s, "devid", "logs", 50)
			if err != nil {
				return err
			}
			for _, x := range l {
				den[x.Key] = x.Logs
			}
		}
		for _, x := range all {
			d.DevRows = append(d.DevRows, deviceRow{first(d.names[x.Key], x.Key), x.Logs, den[x.Key], x.SentBytes, x.RcvdBytes})
		}
	}
	// Web verisi raporun cihaz ve zaman seçimine uyar; diğer log süzgeçleri uygulanmaz.
	wf := query.Snap(query.Filter{From: f.From, To: f.To, Devids: f.Devids, VDs: f.VDs}, query.Hour)
	if sp.has(SecWeb) || sp.has(SecURLs) || sp.has(SecUsers) || sp.has(SecAdvice) {
		kinds, err := src.WebKinds(ctx, wf)
		if err != nil {
			return err
		}
		d.webKinds = kinds
		for _, k := range []string{store.WebApp, store.WebDNS, store.WebFilter} {
			if kinds[k] > 0 {
				d.WebKind = k
			}
		}
	}
	wq := store.WebQuery{F: wf, Kind: d.WebKind, Who: f.Who}
	if d.WebKind != "" && sp.has(SecWeb) {
		var err error
		if d.Web, err = src.WebTotals(ctx, wq); err != nil {
			return err
		}
		if d.Sites, err = src.WebTop(ctx, wq, "site", false, siteRows); err != nil {
			return err
		}
		if d.Cats, err = src.WebTop(ctx, wq, "cat", false, siteRows); err != nil {
			return err
		}
		bq := wq
		bq.Blocked = true
		if d.BadSites, err = src.WebTop(ctx, bq, "site", false, siteRows); err != nil {
			return err
		}
	}
	if sp.has(SecURLs) && d.webKinds[store.WebFilter] > 0 {
		uq := wq
		if uq.F.To.Sub(uq.F.From) > rawSpan {
			uq.F.From = uq.F.To.Add(-rawSpan)
		}
		var err error
		if d.URLs, err = src.WebURLs(ctx, uq, urlRows); err != nil {
			return err
		}
	}
	if sp.has(SecUsers) && (d.WebKind != "" || d.webKinds[store.WebTraffic] > 0) {
		if err := d.collectUsers(ctx, src, wq); err != nil {
			return err
		}
	}
	if sp.has(SecThreats) {
		s := query.ChooseTop(f, d.Now, true)
		cf := query.Snap(f, s)
		var err error
		if d.FromLands, err = src.ThreatCountries(ctx, cf, s, "src"); err != nil {
			return err
		}
		if d.ToLands, err = src.ThreatCountries(ctx, cf, s, "dst"); err != nil {
			return err
		}
		s = query.ChooseThreat(f, d.Now)
		if f.Who == "" {
			if d.BadUsers, err = src.ThreatUsers(ctx, query.Snap(f, s), s, 15); err != nil {
				return err
			}
		}
		if d.Flows, err = src.ThreatFlows(ctx, query.Snap(f, s), s, false, 15); err != nil {
			return err
		}
	}
	if sp.has(SecPorts) {
		var err error
		if d.Ports, err = src.DeniedPorts(ctx, raw, 15); err != nil {
			return err
		}
	}
	if sp.has(SecAdmin) {
		var err error
		if d.Admin, err = src.AdminActivity(ctx, raw, adminRows); err != nil {
			return err
		}
	}
	if ex.Bans != nil && (sp.has(SecBans) || sp.has(SecAdvice)) {
		l, err := ex.Bans(ctx, f.From)
		if err != nil {
			return err
		}
		for _, b := range l {
			if b.CreatedAt.Before(f.To) && (d.Person == nil || slices.Contains(d.Person.IPs, b.IP)) {
				d.Bans = append(d.Bans, b)
			}
		}
		d.HasBans = true
	}
	if err := d.collectSecurity(ctx, src, ex); err != nil {
		return err
	}
	if sp.has(SecAdvice) {
		d.Advice = d.advise()
	}
	return nil
}

func (d *Data) collectUsers(ctx context.Context, src Source, wq store.WebQuery) error {
	var list []store.WebRow
	var err error
	if d.WebKind != "" {
		if list, err = src.WebTop(ctx, wq, "who", false, userRows); err != nil {
			return err
		}
	}
	tq := wq
	tq.Kind = store.WebTraffic
	vol, err := src.WebTop(ctx, tq, "who", true, 500)
	if err != nil {
		return err
	}
	size := map[string]uint64{}
	for _, v := range vol {
		size[v.Key] = v.Sent + v.Rcvd
	}
	if len(list) == 0 { // yalnız trafik kaydı var: ziyaret bilinmez, veri miktarı bilinir
		for _, v := range vol[:min(len(vol), userRows)] {
			v.Count, v.Blocked, v.Sites = 0, 0, 0
			list = append(list, v)
		}
	}
	for i, x := range list {
		u := webUser{WebRow: x, Bytes: size[x.Key]}
		if d.lookup != nil {
			if p, ok := d.lookup(x.Key); ok {
				u.Name, u.Department = p.Name, p.Department
			}
		}
		if x.Count > 0 && i < 12 { // kullanıcı başına ek sorgu: yalnız ilk sıradakiler
			q := wq
			q.Who = x.Key
			s, err := src.WebTop(ctx, q, "site", false, 3)
			if err != nil {
				return err
			}
			var names []string
			for _, y := range s {
				names = append(names, y.Key)
			}
			u.Site = strings.Join(names, ", ")
		}
		d.Users = append(d.Users, u)
	}
	return nil
}

// advise verilerden uygulanabilir öneriler çıkarır, en önemlisi önce.
func (d *Data) advise() []advice {
	var out []advice
	add := func(key string, args ...any) { out = append(out, advice{key, args}) }
	open := map[string]int{}
	subject := map[string]string{}
	severe := 0
	for _, a := range d.Anomalies {
		if a.Status != anomaly.Open && a.Status != anomaly.Ack {
			continue
		}
		if a.Severity == anomaly.Critical || a.Severity == anomaly.High {
			severe++
		}
		if open[a.Kind] == 0 {
			subject[a.Kind] = a.Entity
		}
		open[a.Kind]++
	}
	if n := open[anomaly.Compromised]; n > 0 {
		add("a.compromised", d.named(subject[anomaly.Compromised]))
	}
	if n := open[anomaly.ThreatPassed]; n > 0 {
		add("a.passed", n)
	}
	risky := 0
	for _, x := range d.Exposed {
		if x.risk == "high" {
			risky++
		}
	}
	if risky > 0 {
		add("a.exposed", risky)
	}
	if n := open[anomaly.BruteForce]; n > 0 {
		add("a.brute", n)
	}
	if open[anomaly.PasswordSpray] > 0 {
		add("a.spray")
	}
	if severe > 0 {
		add("a.severe", severe)
	}
	// Yalnız süzgeçsiz raporda "kayıt yok" yargısı geçerlidir.
	f := d.Spec.Filter
	if d.Cur.Logs > 0 && !f.RawOnly() && len(f.Types) == 0 && len(f.Actions) == 0 {
		if d.Cur.Threats == 0 {
			add("a.noutm")
		}
		if d.WebKind == "" {
			add("a.noweb")
		}
		if d.webKinds[store.WebTraffic] == 0 {
			add("a.noforward")
		}
	}
	if d.HasBans && len(d.Bans) == 0 && open[anomaly.PortScan]+open[anomaly.HostSweep]+open[anomaly.BruteForce]+open[anomaly.PasswordSpray] > 0 {
		add("a.nobans")
	}
	return out
}

// named adresin yanına bilinen bilgisayar adını ekler.
func (d *Data) named(ip string) string {
	if d.host != nil {
		if n := d.host(ip); n != "" {
			return ip + " (" + n + ")"
		}
	}
	return ip
}

func (d *Data) hosts(rows []store.TopRow) []item {
	out := items(rows)
	for i := range out {
		out[i].name = d.named(out[i].name)
	}
	return out
}

func webItems(rows []store.WebRow) []item {
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{name: r.Key, v: float64(r.Count)})
	}
	return out
}

func (p *pdf) advice() {
	d, l := p.d, p.l
	p.section(l.t("advice"), l.t("advice.sub"), 16)
	if len(d.Advice) == 0 {
		p.note(l.t("advice.none"))
		return
	}
	for i, a := range d.Advice {
		p.font("", 9.2, ink)
		lines := p.wrap(l.t(a.key, a.args...), bodyW-20, 3)
		h := 6.5 + 5*float64(len(lines))
		p.need(h)
		p.card(margin, p.y, bodyW, h)
		p.fill(amber)
		p.Circle(margin+7, p.y+h/2, 3, "F")
		p.font("S", 8, white)
		p.text(margin+7, p.y+h/2+1, fmt.Sprint(i+1), "C")
		p.font("", 9.2, ink)
		for j, s := range lines {
			p.text(margin+14, p.y+7+5*float64(j), s, "L")
		}
		p.y += h + 2.5
	}
	p.y += 11
}

func (p *pdf) devices() {
	d, l := p.d, p.l
	p.section(l.t("devs"), l.t("devs.sub"), 28)
	if len(d.DevRows) == 0 {
		p.note(l.t("nodata"))
		return
	}
	p.table([]column{{l.t("col.device"), 62}, {l.t("logs"), 28}, {l.t("blocked"), 28}, {l.t("col.rate"), 20}, {l.t("col.sent"), 20}, {l.t("col.rcvd"), 20}}, len(d.DevRows), 7, func(i, c int) (string, rgb, bool) {
		x := d.DevRows[i]
		switch c {
		case 0:
			return x.Name, ink, false
		case 1:
			return l.num(float64(x.Logs)), ink, false
		case 2:
			return l.num(float64(x.Blocked)), ink, false
		case 3:
			return l.pct(float64(x.Blocked) / float64(max(x.Logs, 1))), muted, false
		case 4:
			return l.bytes(float64(x.Sent)), muted, false
		}
		return l.bytes(float64(x.Rcvd)), muted, false
	})
	p.y += 15
}

func (p *pdf) web() {
	d, l := p.d, p.l
	if d.WebKind == "" {
		p.section(l.t("web"), l.t("web.sub"), 14)
		p.note(l.t("web.none"))
		return
	}
	p.pair(l.t("web"), l.t("web.src."+d.WebKind)+" · "+l.t("web.total", l.num(float64(d.Web.Count)), l.num(float64(d.Web.Sites)), l.num(float64(d.Web.Users))),
		l.t("web.sites"), webItems(d.Sites), one(blue), l.t("web.cats"), webItems(d.Cats), one(teal))
	if len(d.BadSites) == 0 {
		return
	}
	p.section(l.t("web.bad"), l.t("web.bad.sub"), 28)
	p.table([]column{{l.t("col.site"), 72}, {l.t("col.cat"), 56}, {l.t("blocked"), 26}, {l.t("col.users"), 24}}, len(d.BadSites), 7, func(i, c int) (string, rgb, bool) {
		x := d.BadSites[i]
		switch c {
		case 0:
			return x.Key, ink, false
		case 1:
			return first(x.Cat, "—"), muted, false
		case 2:
			return l.num(float64(x.Count)), red, true
		}
		return l.num(float64(x.Users)), ink, false
	})
	p.y += 15
}

func (p *pdf) profile() {
	d, l := p.d, p.l
	u := d.Person
	if u == nil {
		return
	}
	var rows [][2]string
	add := func(k, v string) {
		if v != "" {
			rows = append(rows, [2]string{l.t(k), v})
		}
	}
	add("who.account", u.Key)
	add("col.dept", u.Department)
	add("who.title", u.DirUser.Title)
	add("who.mail", u.Mail)
	add("who.host", u.Host)
	add("col.addr", strings.Join(u.IPs, ", "))
	if !u.Last.IsZero() {
		add("who.last", l.date(u.Last.In(d.Loc)))
	}
	h := 16 + 6*float64(len(rows))
	p.section(l.t("who"), l.t("who.sub"), h+26)
	p.card(margin, p.y, bodyW, h)
	p.font("B", 13, ink)
	p.text(margin+5, p.y+9, p.fit(u.label(), bodyW-10), "L")
	for i, r := range rows {
		y := p.y + 17 + 6*float64(i)
		p.font("", 8.5, muted)
		p.text(margin+5, y, r[0], "L")
		p.font("", 9, ink)
		p.text(margin+42, y, p.fit(r[1], bodyW-50), "L")
	}
	p.y += h + 5
	p.stats([4][2]string{{l.t("col.visits"), l.num(float64(u.Web.Count))}, {l.t("col.site"), l.num(float64(u.Web.Sites))}, {l.t("blocked"), l.num(float64(u.Web.Blocked))}, {l.t("traffic"), l.bytes(float64(u.Bytes))}})
	p.y += 10
}

func (p *pdf) urls() {
	d, l := p.d, p.l
	if len(d.URLs) == 0 {
		return
	}
	p.section(l.t("urls"), l.t("urls.sub"), 28)
	p.table([]column{{l.t("col.addr"), 112}, {l.t("col.visits"), 22}, {l.t("blocked"), 22}, {l.t("col.users"), 22}}, len(d.URLs), 6.5, func(i, c int) (string, rgb, bool) {
		x := d.URLs[i]
		switch c {
		case 0:
			return x.URL, ink, false
		case 1:
			return l.num(float64(x.Count)), ink, false
		case 2:
			if x.Blocked > 0 {
				return l.num(float64(x.Blocked)), red, true
			}
			return "0", muted, false
		}
		return l.num(float64(x.Users)), muted, false
	})
	p.y += 15
}

// badUsers en çok tehdit kaydı üreten kullanıcılardır.
func (p *pdf) badUsers() {
	d, l := p.d, p.l
	if len(d.BadUsers) == 0 {
		return
	}
	p.section(l.t("badusers"), l.t("badusers.sub"), 28)
	p.table([]column{{l.t("col.user"), 58}, {l.t("records"), 20}, {l.t("blocked"), 22}, {l.t("col.passed"), 20}, {l.t("col.topthreat"), 58}}, len(d.BadUsers), 7, func(i, c int) (string, rgb, bool) {
		x := d.BadUsers[i]
		switch c {
		case 0:
			if d.lookup != nil {
				if u, ok := d.lookup(x.Key); ok && u.Name != "" {
					return u.Name + " (" + x.Key + ")", ink, false
				}
			}
			return d.named(x.Key), ink, false
		case 1:
			return l.num(float64(x.Events)), ink, false
		case 2:
			return l.num(float64(x.Blocked)), ink, false
		case 3:
			if x.Passed > 0 {
				return l.num(float64(x.Passed)), red, true
			}
			return "0", muted, false
		}
		return first(x.Signature, "—"), muted, false
	})
	p.y += 15
}

func (p *pdf) users() {
	d, l := p.d, p.l
	p.section(l.t("users"), l.t("users.sub"), 28)
	if len(d.Users) == 0 {
		p.note(l.t("web.none"))
		return
	}
	p.table([]column{{l.t("col.user"), 48}, {l.t("col.dept"), 26}, {l.t("col.visits"), 18}, {l.t("blocked"), 18}, {l.t("traffic"), 18}, {l.t("col.topsites"), 50}}, len(d.Users), 7, func(i, c int) (string, rgb, bool) {
		x := d.Users[i]
		switch c {
		case 0:
			if x.Name != "" {
				return x.Name + " (" + x.Key + ")", ink, false
			}
			return d.named(x.Key), ink, false
		case 1:
			return first(x.Department, "—"), muted, false
		case 2:
			return l.num(float64(x.Count)), ink, false
		case 3:
			return l.num(float64(x.Blocked)), ink, false
		case 4:
			if x.Bytes == 0 {
				return "—", muted, false
			}
			return l.bytes(float64(x.Bytes)), ink, false
		}
		return first(x.Site, "—"), muted, false
	})
	p.y += 15
}

func (p *pdf) threatDetail() {
	d, l := p.d, p.l
	lands := func(rows []store.CountryRow) []item {
		var out []item
		for _, r := range rows[:min(len(rows), 8)] {
			out = append(out, item{name: country(l, r.CC), v: float64(r.Events)})
		}
		return out
	}
	if len(d.FromLands)+len(d.ToLands) > 0 {
		p.pair(l.t("lands"), l.t("lands.sub"), l.t("lands.from"), lands(d.FromLands), one(red), l.t("lands.to"), lands(d.ToLands), one(amber))
	}
	if len(d.Flows) == 0 {
		return
	}
	p.section(l.t("flows"), l.t("flows.sub"), 28)
	p.table([]column{{l.t("col.sev"), 20}, {l.t("col.src"), 40}, {l.t("col.dst"), 40}, {l.t("bysig"), 44}, {l.t("col.count"), 16}, {l.t("col.passed"), 18}}, len(d.Flows), 7, func(i, c int) (string, rgb, bool) {
		x := d.Flows[i]
		switch c {
		case 0:
			s := strings.ToLower(x.Severity)
			if _, ok := sevColor[s]; !ok {
				return first(x.Severity, "—"), muted, false
			}
			return l.t("sev." + s), sevColor[s], true
		case 1:
			return d.named(x.Src), ink, false
		case 2:
			return d.named(x.Dst), ink, false
		case 3:
			return x.Signature, ink, false
		case 4:
			return l.num(float64(x.Events)), ink, false
		}
		if x.Passed > 0 {
			return l.num(float64(x.Passed)), red, true
		}
		return "0", muted, false
	})
	p.y += 15
}

func (p *pdf) ports() {
	d, l := p.d, p.l
	p.section(l.t("ports"), l.t("ports.sub"), 28)
	if len(d.Ports) == 0 {
		p.note(l.t("ports.none"))
		return
	}
	p.table([]column{{l.t("col.port"), 22}, {l.t("col.svc"), 46}, {l.t("blocked"), 30}, {l.t("col.sources"), 26}, {l.t("col.topsrc"), 54}}, len(d.Ports), 7, func(i, c int) (string, rgb, bool) {
		x := d.Ports[i]
		switch c {
		case 0:
			return fmt.Sprint(x.Port), ink, false
		case 1:
			return first(x.Service, "—"), ink, false
		case 2:
			return l.num(float64(x.Count)), ink, false
		case 3:
			return l.num(float64(x.Sources)), ink, false
		}
		return d.named(x.Top), muted, false
	})
	p.y += 15
}

func (p *pdf) bans() {
	d, l := p.d, p.l
	p.section(l.t("bans"), l.t("bans.sub"), 28)
	if len(d.Bans) == 0 {
		p.note(l.t("bans.none"))
		return
	}
	n := min(len(d.Bans), banRows)
	p.table([]column{{l.t("col.addr"), 50}, {l.t("col.reason"), 56}, {l.t("col.start"), 26}, {l.t("col.end"), 26}, {l.t("col.state"), 20}}, n, 7, func(i, c int) (string, rgb, bool) {
		b := d.Bans[i]
		switch c {
		case 0:
			return d.named(b.IP), ink, false
		case 1:
			if b.Source == "manual" {
				return strings.TrimSuffix(l.t("bans.manual")+" · "+b.Note, " · "), ink, false
			}
			return l.t("k." + b.Kind), ink, false
		case 2:
			return b.CreatedAt.In(d.Loc).Format("02.01.2006 15:04"), muted, false
		case 3:
			if e := b.ReleasedAt; !e.IsZero() {
				return e.In(d.Loc).Format("02.01.2006 15:04"), muted, false
			}
			if b.ExpiresAt.IsZero() {
				return l.t("bans.forever"), ink, false
			}
			return b.ExpiresAt.In(d.Loc).Format("02.01.2006 15:04"), muted, false
		}
		switch {
		case b.Active(d.Now):
			return l.t("bans.active"), red, true
		case !b.ReleasedAt.IsZero():
			return l.t("bans.released"), muted, false
		}
		return l.t("bans.expired"), muted, false
	})
	if more := len(d.Bans) - n; more > 0 {
		p.font("", 8, muted)
		p.text(margin, p.y+5, l.t("bans.more", more), "L")
		p.y += 5
	}
	p.y += 15
}

func (p *pdf) admin() {
	d, l := p.d, p.l
	p.section(l.t("admin"), l.t("admin.sub"), 28)
	if len(d.Admin) == 0 {
		p.note(l.t("admin.none"))
		return
	}
	p.table([]column{{l.t("col.last"), 28}, {l.t("col.user"), 28}, {l.t("col.src"), 38}, {l.t("col.what"), 58}, {l.t("col.count"), 26}}, len(d.Admin), 7, func(i, c int) (string, rgb, bool) {
		x := d.Admin[i]
		switch c {
		case 0:
			return x.Last.In(d.Loc).Format("02.01.2006 15:04"), muted, false
		case 1:
			return first(x.User, "—"), ink, false
		case 2:
			return first(d.named(x.Source), "—"), ink, false
		case 3:
			if x.Kind == "login_failed" {
				return l.t("admin." + x.Kind), red, true
			}
			return strings.TrimSuffix(l.t("admin."+x.Kind)+" · "+x.Path, " · "), ink, false
		}
		return l.num(float64(x.Count)), ink, false
	})
	p.y += 15
}
