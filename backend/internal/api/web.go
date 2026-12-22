package api

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	webRows    = 50
	webMerge   = 500                 // trafik toplamı eklenecek kullanıcı sayısı
	webURLSpan = 31 * 24 * time.Hour // tam adresler ham loglardan okunur
	webBytesIn = 25 * time.Hour      // site başına trafik ham log eşleştirmesi ister
)

type webRowJSON struct {
	Key     string `json:"key"`
	Count   uint64 `json:"count"`
	Blocked uint64 `json:"blocked"`
	Users   uint64 `json:"users"`
	Sites   uint64 `json:"sites"`
	Bytes   uint64 `json:"bytes"`
	Last    int64  `json:"last"`
	Cat     string `json:"cat"`
}

type webUserJSON struct {
	webRowJSON
	Name       string   `json:"name"`
	Department string   `json:"department"`
	Host       string   `json:"host"`
	IPs        []string `json:"ips"`
}

func toWebRow(x store.WebRow) webRowJSON {
	return webRowJSON{x.Key, x.Count, x.Blocked, x.Users, x.Sites, x.Sent + x.Rcvd, ms(x.Last), x.Cat}
}

func toWebRows(l []store.WebRow) []webRowJSON {
	out := make([]webRowJSON, 0, len(l))
	for _, x := range l {
		out = append(out, toWebRow(x))
	}
	return out
}

func (s *server) webUser(x store.WebRow) webUserJSON {
	u := webUserJSON{webRowJSON: toWebRow(x), IPs: x.IPs}
	if d, ok := s.Directory.User(x.Key); ok {
		u.Name, u.Department = d.Name, d.Department
	}
	for _, ip := range append([]string{x.Key}, x.IPs...) {
		if u.Host = s.Directory.Host(ip); u.Host != "" {
			break
		}
	}
	if u.IPs == nil {
		u.IPs = []string{}
	}
	return u
}

// webQuery ortak parametreleri çözer; aralık saat sınırına hizalanır.
func (s *server) webQuery(r *http.Request) (store.WebQuery, error) {
	v := r.URL.Query()
	f, err := query.Parse(v, s.Now())
	if err != nil {
		return store.WebQuery{}, err
	}
	q := store.WebQuery{F: query.Snap(f, query.Hour), Who: v.Get("who"), Site: v.Get("site"), Cat: v.Get("cat"), Blocked: v.Get("blocked") == "1", Kind: v.Get("kind")}
	if len(q.Who) > 256 || len(q.Site) > 256 || len(q.Cat) > 256 {
		return q, &query.Error{Msg: "value is too long"}
	}
	switch q.Kind {
	case "", store.WebFilter, store.WebDNS, store.WebApp:
	default:
		return q, &query.Error{Msg: "unknown web source"}
	}
	return q, nil
}

// webOverview hangi siteye ve hangi kullanıcıyla ne kadar gidildiğini verir. kind boşsa en ayrıntılı
// dolu kaynak seçilir: web süzgeci, DNS süzgeci, uygulama denetimi.
func (s *server) webOverview(w http.ResponseWriter, r *http.Request) {
	q, err := s.webQuery(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	kinds, err := s.Store.WebKinds(ctx, q.F)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if q.Kind == "" {
		q.Kind = store.WebFilter
		for _, k := range []string{store.WebFilter, store.WebDNS, store.WebApp} {
			if kinds[k] > 0 {
				q.Kind = k
				break
			}
		}
	}
	totals, err := s.Store.WebTotals(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var tops [3][]store.WebRow
	for i, d := range []struct {
		dim   string
		limit int
	}{{"site", webRows}, {"who", webRows}, {"cat", 12}} {
		if tops[i], err = s.Store.WebTop(ctx, q, d.dim, false, d.limit); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	step := query.Step(q.F, query.Hour)
	series, err := s.Store.WebSeries(ctx, q, step)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Site trafiği ham log eşleştirmesi ister ve sayfayı bekletir: sized ise arayüz /api/web/bytes'tan ayrıca alır.
	sized := q.Kind == store.WebFilter && kinds[store.WebTraffic] > 0 && q.F.To.Sub(q.F.From) <= webBytesIn
	tq := store.WebQuery{F: q.F, Kind: store.WebTraffic, Who: q.Who}
	users := make([]webUserJSON, 0, len(tops[1]))
	for _, x := range tops[1] {
		users = append(users, s.webUser(x))
	}
	apps := []webRowJSON{}
	if q.Who != "" {
		l, err := s.Store.WebTop(ctx, tq, "host", true, 15)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		apps = toWebRows(l)
	}
	// Trafik toplamları siteye bağlı değildir; site ya da kategori süzülmüşken gösterilmez.
	if q.Site == "" && q.Cat == "" && !q.Blocked && kinds[store.WebTraffic] > 0 {
		l, err := s.Store.WebTop(ctx, tq, "who", true, webMerge)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		at := map[string]int{}
		for i, u := range users {
			at[u.Key] = i
		}
		for _, x := range l {
			if i, ok := at[x.Key]; ok {
				users[i].Bytes = x.Sent + x.Rcvd
			} else if len(users) < 2*webRows {
				u := s.webUser(x)
				u.Count, u.Blocked, u.Sites, u.Cat = 0, 0, 0, "" // yalnız trafik kaydı var, ziyaret yok
				users = append(users, u)
			}
		}
		slices.SortStableFunc(users, func(a, b webUserJSON) int {
			return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(b.Bytes, a.Bytes))
		})
	}
	pts := make([][3]int64, 0, len(series))
	for _, p := range series {
		pts = append(pts, [3]int64{ms(p.T), int64(p.Count), int64(p.Blocked)})
	}
	out := map[string]any{"kind": q.Kind, "kinds": kinds, "totals": toWebRow(totals), "sites": toWebRows(tops[0]), "users": users, "cats": toWebRows(tops[2]), "apps": apps, "series": pts, "sized": sized}
	if q.Who != "" {
		id := s.webUser(store.WebRow{Key: q.Who})
		d, _ := s.Directory.User(q.Who)
		out["identity"] = map[string]string{"name": id.Name, "department": id.Department, "host": id.Host, "title": d.Title, "mail": d.Mail}
	}
	writeJSON(w, http.StatusOK, analytic(q.F, query.Hour, step, out))
}

// webBytes site başına yaklaşık veri miktarıdır (en çok 24 saatlik aralık).
func (s *server) webBytes(w http.ResponseWriter, r *http.Request) {
	q, err := s.webQuery(r)
	if err == nil && q.F.To.Sub(q.F.From) > webBytesIn {
		err = &query.Error{Msg: "traffic per site is available for at most 24 hours"}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	b, err := s.Store.WebBytes(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(q.F, query.Raw, 0, b))
}

type webURLJSON struct {
	URL     string `json:"url"`
	Count   uint64 `json:"count"`
	Blocked uint64 `json:"blocked"`
	Users   uint64 `json:"users"`
}

func (s *server) webURLs(w http.ResponseWriter, r *http.Request) {
	q, err := s.webQuery(r)
	if err == nil && q.F.To.Sub(q.F.From) > webURLSpan+time.Hour {
		err = &query.Error{Msg: "full addresses are available for at most 31 days"}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	l, err := s.Store.WebURLs(ctx, q, 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]webURLJSON, 0, len(l))
	for _, x := range l {
		out = append(out, webURLJSON(x))
	}
	writeJSON(w, http.StatusOK, analytic(q.F, query.Raw, 0, out))
}

// webPeople rapor ve süzgeç seçicisi için kullanıcı listesidir.
func (s *server) webPeople(w http.ResponseWriter, r *http.Request) {
	q, err := s.webQuery(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	l, err := s.Store.WebPeople(ctx, q.F, 500)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]webUserJSON, 0, len(l))
	for _, x := range l {
		out = append(out, s.webUser(x))
	}
	writeJSON(w, http.StatusOK, analytic(q.F, query.Hour, 0, out))
}

type threatUserJSON struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	Department string   `json:"department"`
	Host       string   `json:"host"`
	IPs        []string `json:"ips"`
	Events     uint64   `json:"events"`
	Blocked    uint64   `json:"blocked"`
	Passed     uint64   `json:"passed"`
	Severe     uint64   `json:"severe"`
	Signature  string   `json:"signature"`
	Signatures uint64   `json:"signatures"`
	Last       int64    `json:"last"`
}

// threatUsers en çok tehdit kaydı olan kullanıcılardır.
func (s *server) threatUsers(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	limit, err := parseLimit(r, 10)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src := query.ChooseThreat(f, now)
	f = query.Snap(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	l, err := s.Store.ThreatUsers(ctx, f, src, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]threatUserJSON, 0, len(l))
	for _, x := range l {
		u := s.webUser(store.WebRow{Key: x.Key, IPs: x.IPs})
		out = append(out, threatUserJSON{x.Key, u.Name, u.Department, u.Host, u.IPs, x.Events, x.Blocked, x.Passed, x.Severe, x.Signature, x.Signatures, ms(x.Last)})
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, out))
}

// hosts yerel adreslerin bilinen cihaz adlarıdır; panel adresin yanında gösterir.
func (s *server) hosts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, envelope{Data: s.Directory.HostNames()})
}

type countryJSON struct {
	CC      string `json:"cc"`
	Events  uint64 `json:"events"`
	Blocked uint64 `json:"blocked"`
}

// threatCountries tehdit ve engellenen bağlantıların dış ülkelerini iki yön için verir.
func (s *server) threatCountries(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src := query.ChooseTop(f, now, true)
	f = query.Snap(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	out := map[string][]countryJSON{}
	for _, side := range []string{"src", "dst"} {
		l, err := s.Store.ThreatCountries(ctx, f, src, side)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out[side] = make([]countryJSON, 0, len(l))
		for _, x := range l {
			out[side] = append(out[side], countryJSON(x))
		}
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, out))
}
