package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/geoip"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (s *server) ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), s.QueryTimeout)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	if !s.Ready() {
		writeJSON(w, http.StatusServiceUnavailable, envelope{Data: map[string]string{"status": "starting"}})
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Store.Ping(ctx); err != nil {
		s.Log.Error("sağlık kontrolü: ping", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, envelope{Data: map[string]string{"status": "db_down"}})
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]string{"status": "ok"}})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "içerik türü application/json olmalı")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return
	}
	// Bilinmeyen ad kayda yazılmaz: kişi parolasını yanlışlıkla ad alanına yazmış olabilir.
	n := note(r)
	if name := auth.NormalizeName(body.Username); s.Auth.Known(name) {
		n.user = name
	} else {
		n.set("reason", "unknown_user")
	}
	res, err := s.Auth.LoginWith(r.Context(), body.Username, body.Password, auth.ClientIP(r), r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrInvalid):
		writeError(w, http.StatusUnauthorized, auth.ErrInvalid.Error())
	case errors.Is(err, auth.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "çok fazla başarısız deneme, daha sonra tekrar deneyin")
	case err != nil:
		s.fail(w, r, err)
	case res.Challenge != "":
		// Parola doğru ama 2FA açık: çerez yok, yalnız meydan okuma. Giriş, kod adımında kaydedilir.
		n.skip = true
		writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"totp_required": true, "challenge": res.Challenge}})
	default:
		s.Auth.SetCookie(w, res.Token)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName); err == nil {
		note(r).user = s.Auth.SessionUser(c.Value)
		s.Auth.Logout(c.Value)
	}
	note(r).skip = note(r).user == ""
	s.Auth.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.FromContext(r.Context())
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"username": u.Username, "role": string(u.Role), "totp_enabled": u.TOTPEnabled}})
}

// parseLimit boş değer için def, geçersiz için *query.Error döndürür.
func parseLimit(r *http.Request, def int) (int, error) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, &query.Error{Msg: "geçersiz limit"}
	}
	return n, nil
}

// hasTypeDims events_1h'e düşen top boyutlarıdır.
var hasTypeDims = map[string]bool{"action": true, "type": true, "subtype": true, "devid": true, "vd": true}

// ipTopDims IP başına özetlere (ips_1h / uzun aralıkta ips_1d) düşen top boyutlarıdır.
var ipTopDims = map[string]bool{"srcip": true, "dstip": true}

func analytic(f query.Filter, src query.Source, step time.Duration, data any) envelope {
	return envelope{Meta: &meta{From: ms(f.From), To: ms(f.To), Source: src.String(), Step: step.Milliseconds()}, Data: data}
}

func (s *server) summary(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src := query.ChooseSeries(f, now)
	f = query.Snap(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	sum, err := s.Store.Summary(ctx, f, src)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, toSummary(sum)))
}

// severityGroupMax group=severity için en geniş aralıktır (ham logs taraması).
const severityGroupMax = 7 * 24 * time.Hour

func (s *server) timeseries(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	q := r.URL.Query()
	f, err := query.Parse(q, now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src := query.ChooseSeries(f, now)
	if store.NeedsRawSeries(q.Get("group")) {
		// Ham tarama pahalıdır: type zorunlu, aralık sınırlı.
		if q.Get("type") == "" && f.Threats == "" {
			s.fail(w, r, &query.Error{Msg: "severity grouping requires type"})
			return
		}
		if f.To.Sub(f.From) > severityGroupMax {
			s.fail(w, r, &query.Error{Msg: "severity grouping is limited to 7 days"})
			return
		}
		src = query.Raw
	}
	f = query.Snap(f, src)
	step := query.Step(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	pts, err := s.Store.Timeseries(ctx, f, src, step, q.Get("group"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(f, src, step, toPoints(pts)))
}

func (s *server) top(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	q := r.URL.Query()
	f, err := query.Parse(q, now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	limit, err := parseLimit(r, 10)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dim := q.Get("dim")
	metric := q.Get("metric")
	if metric == "" {
		metric = "logs"
	}
	src := query.ChooseTop(f, now, hasTypeDims[dim])
	if ipTopDims[dim] {
		src = query.ChooseTopIP(f, now)
	}
	f = query.Snap(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	rows, err := s.Store.Top(ctx, f, src, dim, metric, limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, toTop(rows)))
}

func (s *server) threatsTop(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	q := r.URL.Query()
	f, err := query.Parse(q, now)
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
	rows, err := s.Store.ThreatTop(ctx, f, src, q.Get("dim"), limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, toThreats(rows)))
}

func (s *server) logs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, err := query.Parse(q, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	limit, err := parseLimit(r, 0)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var cols []string
	if c := q.Get("columns"); c != "" {
		cols = strings.Split(c, ",")
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	page, err := s.Store.SearchLogs(ctx, store.LogQuery{Filter: f, Limit: limit, Cursor: q.Get("cursor"), Columns: cols})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if page.Rows == nil {
		page.Rows = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, envelope{Data: logsJSON{Rows: page.Rows, Next: page.Next}})
}

// logCount süzgece uyan toplam satır sayısını verir; zaman aşımında total null döner.
func (s *server) logCount(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	n, ok, err := s.Store.CountLogs(ctx, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var total *uint64
	if ok {
		total = &n
	}
	writeJSON(w, http.StatusOK, envelope{Data: struct {
		Total *uint64 `json:"total"`
	}{total}})
}

func (s *server) logByID(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	row, ok, err := s.Store.GetLog(ctx, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "log bulunamadı")
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: row})
}

func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	rows, err := s.Store.Devices(ctx, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: toDevices(rows)})
}

func (s *server) system(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	si, err := s.Store.System(ctx, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sys := toSystem(si)
	if s.GeoIP != nil {
		gs := s.GeoIP.Status()
		sys.GeoipVersion, sys.GeoipError = gs.Sets[geoip.SetCountry].Version, gs.LastError
	}
	writeJSON(w, http.StatusOK, envelope{Data: sys})
}
