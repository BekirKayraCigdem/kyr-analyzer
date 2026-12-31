package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/audit"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/store"
)

// auditActions işlem kaydına yazılan rotalardır. Veri değiştiren her rota burada ya da auditSkip'te olmalıdır
// (TestAuditCoversWrites).
var auditActions = map[string]string{
	"POST /api/auth/login":                  "auth.login",
	"POST /api/auth/login/totp":             "auth.login",
	"POST /api/auth/logout":                 "auth.logout",
	"POST /api/auth/password":               "auth.password",
	"POST /api/auth/totp/enable":            "auth.totp_enable",
	"POST /api/auth/totp/disable":           "auth.totp_disable",
	"POST /api/auth/totp/recovery":          "auth.totp_recovery",
	"POST /api/auth/sessions/revoke-others": "auth.sessions_revoke",
	"DELETE /api/auth/sessions/{id}":        "auth.session_revoke",
	"DELETE /api/sessions/{id}":             "user.session_revoke",
	"POST /api/users":                       "user.create",
	"PATCH /api/users/{name}":               "user.update",
	"DELETE /api/users/{name}":              "user.delete",
	"POST /api/users/{name}/reset-password": "user.reset_password",
	"POST /api/users/{name}/reset-totp":     "user.reset_totp",
	"POST /api/devices":                     "device.create",
	"PATCH /api/devices/{devid}":            "device.update",
	"DELETE /api/devices/{devid}":           "device.delete",
	"PUT /api/settings":                     "settings.update",
	"PUT /api/alerts":                       "settings.alerts",
	"POST /api/alerts/test":                 "settings.alert_test",
	"POST /api/alerts/search-rules":         "settings.rule_create",
	"PATCH /api/alerts/search-rules/{id}":   "settings.rule_update",
	"DELETE /api/alerts/search-rules/{id}":  "settings.rule_delete",
	"PUT /api/directory":                    "settings.directory",
	"POST /api/directory/sync":              "settings.directory_sync",
	"PUT /api/ban-settings":                 "settings.ban",
	"POST /api/ban-settings/token":          "settings.ban_token",
	"PUT /api/intel":                        "settings.intel",
	"POST /api/intel/lists":                 "settings.intel_add",
	"DELETE /api/intel/lists/{id}":          "settings.intel_remove",
	"POST /api/intel/update":                "settings.intel_update",
	"POST /api/geoip/update":                "settings.geoip_update",
	"POST /api/geoip/upload":                "settings.geoip_upload",
	"POST /api/bans":                        "security.ban_add",
	"DELETE /api/bans/{id}":                 "security.ban_release",
	"POST /api/security/list":               "security.list_add",
	"DELETE /api/security/list/{id}":        "security.list_delete",
	"POST /api/anomalies/scan":              "security.anomaly_scan",
	"PATCH /api/anomalies/{id}":             "security.anomaly_update",
	"PATCH /api/incidents/{id}":             "security.incident_update",
	"POST /api/policies/mark":               "security.policy_mark",
	"GET /api/reports/pdf":                  "report.pdf",
	"GET /api/incidents/{id}/pdf":           "report.incident_pdf",
	"POST /api/reports/schedules":           "report.schedule_create",
	"PUT /api/reports/schedules/{id}":       "report.schedule_update",
	"DELETE /api/reports/schedules/{id}":    "report.schedule_delete",
	"POST /api/reports/schedules/{id}/send": "report.schedule_send",
	"POST /api/update/check":                "system.update_check",
	"POST /api/update/apply":                "system.update_apply",
	"POST /api/backups":                     "system.backup_create",
	"GET /api/backups/{name}":               "system.backup_download",
	"POST /api/archives/{id}/restore":       "system.archive_restore",
	"POST /api/archives/{id}/release":       "system.archive_release",
	"DELETE /api/archives/{id}":             "system.archive_delete",
}

// auditSkip kaydedilmeyen yazma rotaları: kişisel görünüm tercihleri ve bir şey değiştirmeyen denemeler.
var auditSkip = []string{
	"POST /api/auth/totp/setup",
	"PUT /api/me/prefs/overview",
	"DELETE /api/me/prefs/overview",
	"PUT /api/me/prefs/searches",
	"POST /api/directory/test",
}

// auditBadRequest 400 yanıtı yanlış parola ya da kod demek olan işlemlerdir; ötekilerde 400 yalnız hatalı formdur.
var auditBadRequest = []string{"auth.password", "auth.totp_enable", "auth.totp_disable", "auth.totp_recovery"}

// auditNote bir isteğin kaydıdır; işleyiciler ayrıntı ekler.
type auditNote struct {
	user, target string
	changes      []store.AuditChange
	skip         bool
}

type auditKey struct{}

// note isteğin kaydını verir; kaydedilmeyen rotada boş bir kayıt döner ki çağıranlar denetlemesin.
func note(r *http.Request) *auditNote {
	if n, ok := r.Context().Value(auditKey{}).(*auditNote); ok {
		return n
	}
	return &auditNote{}
}

// diff değişen alanları ekler.
func (n *auditNote) diff(old, new any, skip ...string) {
	n.changes = append(n.changes, audit.Diff(old, new, skip...)...)
}

// set yalnız yeni değeri olan bir ayrıntı ekler; boş değer eklenmez.
func (n *auditNote) set(key, value string) {
	if value != "" {
		n.changes = append(n.changes, store.AuditChange{Key: key, New: value})
	}
}

// statusWriter yanıt kodunu saklar.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap http.ResponseController'ın asıl yazıcıya ulaşmasını sağlar.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// audited rotayı çalıştırır ve sonucunu işlem kaydına yazar. Yetki denetiminin dışında durur ki reddedilen denemeler de görünsün.
func (s *server) audited(action string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Audit == nil || r.Method == http.MethodHead {
			h.ServeHTTP(w, r)
			return
		}
		n := &auditNote{}
		for _, k := range []string{"name", "devid", "id"} {
			if v := r.PathValue(k); v != "" {
				n.target = v
			}
		}
		sw := &statusWriter{ResponseWriter: w}
		h.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), auditKey{}, n)))
		ip := auth.ClientIP(r)
		result := ""
		switch {
		case sw.code < 400:
			result = audit.OK
		case sw.code == http.StatusForbidden, sw.code == http.StatusUnauthorized && action == "auth.login",
			sw.code == http.StatusBadRequest && slices.Contains(auditBadRequest, action):
			result = audit.Denied
		case sw.code == http.StatusTooManyRequests && strings.HasPrefix(action, "auth."):
			if s.throttle.first(ip, s.Now()) {
				result = audit.Denied
				n.set("reason", "too_many_attempts")
			}
		case sw.code >= 500:
			result = audit.Failed
		}
		if n.skip || result == "" {
			return
		}
		s.Audit.Add(store.AuditEntry{At: s.Now(), User: n.user, IP: ip, Action: action, Target: n.target, Result: result, Changes: n.changes})
	})
}

// actor oturum sahibini kayda yazar; oturum denetiminden sonra, yetki denetiminden önce çalışır.
func actor(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.FromContext(r.Context())
		note(r).user = u.Username
		h.ServeHTTP(w, r)
	})
}

// throttle sınıra takılan bir adresi 15 dakikada bir kez kaydettirir; yoksa parola deneyen biri kaydı doldurabilirdi.
type throttle struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (t *throttle) first(ip string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.at[ip]; ok && now.Sub(last) < 15*time.Minute {
		return false
	}
	if t.at == nil || len(t.at) >= 1000 {
		t.at = map[string]time.Time{}
	}
	t.at[ip] = now
	return true
}

const (
	auditPage     = 100
	maxAuditLimit = 1000
	maxAuditRange = 731 * 24 * time.Hour
)

var auditCategories = []string{"auth", "user", "device", "settings", "security", "report", "system"}

type auditJSON struct {
	ID      string              `json:"id"`
	At      int64               `json:"at"`
	User    string              `json:"user"`
	IP      string              `json:"ip"`
	Action  string              `json:"action"`
	Target  string              `json:"target"`
	Result  string              `json:"result"`
	Changes []store.AuditChange `json:"changes"`
}

func (s *server) auditList(w http.ResponseWriter, r *http.Request) {
	if s.Audit == nil {
		writeError(w, http.StatusServiceUnavailable, "Audit log unavailable")
		return
	}
	v := r.URL.Query()
	bad := func() { writeError(w, http.StatusBadRequest, "invalid audit filter") }
	from, err1 := strconv.ParseInt(v.Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(v.Get("to"), 10, 64)
	limit, err3 := parseLimit(r, auditPage)
	q := store.AuditQuery{From: time.UnixMilli(from), To: time.UnixMilli(to), User: v.Get("user"), Category: v.Get("category"), Result: v.Get("result"), Search: strings.TrimSpace(v.Get("q")), Limit: limit + 1}
	if err1 != nil || err2 != nil || err3 != nil || from >= to || q.To.Sub(q.From) > maxAuditRange || limit < 1 || limit > maxAuditLimit || utf8.RuneCountInString(q.Search) > 200 ||
		q.Category != "" && !slices.Contains(auditCategories, q.Category) || q.Result != "" && !slices.Contains([]string{audit.OK, audit.Denied, audit.Failed}, q.Result) {
		bad()
		return
	}
	if c := v.Get("before"); c != "" {
		at, id, ok := strings.Cut(c, "-")
		n, err := strconv.ParseInt(at, 10, 64)
		if !ok || err != nil || id == "" {
			bad()
			return
		}
		q.Before, q.BeforeID = time.UnixMilli(n), id
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Audit.Store.List(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	next := ""
	if len(list) > limit {
		list = list[:limit]
		x := list[limit-1]
		next = strconv.FormatInt(ms(x.At), 10) + "-" + x.ID
	}
	users := []string{}
	if q.BeforeID == "" {
		if users, err = s.Audit.Store.Users(ctx, q.From, q.To); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	rows := make([]auditJSON, 0, len(list))
	for _, x := range list {
		rows = append(rows, auditJSON{x.ID, ms(x.At), x.User, x.IP, x.Action, x.Target, x.Result, x.Changes})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"rows": rows, "next": next, "users": users}})
}
