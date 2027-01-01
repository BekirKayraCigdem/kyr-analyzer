// Package api REST uç noktalarını (stdlib ServeMux) ve JSON sözleşmesini sağlar.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"kyr-analyzer/backend/internal/alerts"
	"kyr-analyzer/backend/internal/audit"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/directory"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/retention"
	"kyr-analyzer/backend/internal/store"
)

// Store API'nin okuma bağımlılığıdır; *store.Reader uygular.
type Store interface {
	Ping(ctx context.Context) error
	Summary(ctx context.Context, f query.Filter, src query.Source) (store.Summary, error)
	Timeseries(ctx context.Context, f query.Filter, src query.Source, step time.Duration, group string) ([]store.SeriesPoint, error)
	Top(ctx context.Context, f query.Filter, src query.Source, dim, metric string, limit int) ([]store.TopRow, error)
	ThreatTop(ctx context.Context, f query.Filter, src query.Source, dim string, limit int) ([]store.TopRow, error)
	SearchLogs(ctx context.Context, q store.LogQuery) (store.LogPage, error)
	CountLogs(ctx context.Context, f query.Filter) (uint64, bool, error)
	GetLog(ctx context.Context, id string) (map[string]any, bool, error)
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	Policies(ctx context.Context, from, now time.Time, devids []string) ([]store.Policy, error)
	Accounts(ctx context.Context, from, now time.Time, devids []string) ([]store.Account, error)
	AccountLogins(ctx context.Context, user string, from, now time.Time, devids []string, limit int) ([]store.Login, error)
	LoginHabits(ctx context.Context, users []string, from, to time.Time, tz string) (map[string]store.LoginHabit, error)
	UploadReport(ctx context.Context, from, now time.Time, devids []string) (store.UploadReport, error)
	UploadDetail(ctx context.Context, src string, from, now time.Time, devids []string) (store.UploadDetail, error)
	FileEvents(ctx context.Context, src string, from, now time.Time, devids []string, limit int) ([]store.FileEvent, error)
	Attackers(ctx context.Context, from, now time.Time, devids []string) ([]store.Attacker, uint64, bool, error)
	AttackerDetail(ctx context.Context, ip string, from, now time.Time, devids []string) (store.AttackerDetail, error)
	Contacted(ctx context.Context, ips []string, from time.Time) (map[string]bool, error)
	LoginSources(ctx context.Context, ips []string, from, to time.Time) (map[string]bool, error)
	Exposed(ctx context.Context, from, now time.Time, devids []string) ([]store.ExposedService, map[string]time.Time, error)
	ConfigHistory(ctx context.Context, q store.ChangeQuery) ([]store.ConfigChange, error)
	ConfigTotals(ctx context.Context, q store.ChangeQuery) (store.ChangeTotals, error)
	VPNEvents(ctx context.Context, from, now time.Time, devids []string) ([]store.VPNEvent, bool, error)
	VPNFails(ctx context.Context, f query.Filter, dim string, limit int) ([]store.VPNFail, error)
	VPNFailTotals(ctx context.Context, f query.Filter, step time.Duration) (store.VPNFailTotals, error)
	AttacksOf(ctx context.Context, ips, devids []string, from, to time.Time, limit int) ([]store.Attack, error)
	DeviceFlow(ctx context.Context, f query.Filter, src query.Source, step time.Duration) ([]store.FlowPoint, error)
	DeviceSpans(ctx context.Context, f query.Filter, src query.Source, min time.Duration) ([]store.DeviceSpan, error)
	DevicePerf(ctx context.Context, f query.Filter, step time.Duration) ([]store.PerfPoint, error)
	Coverage(ctx context.Context, from time.Time) ([]store.CoverageRow, error)
	RuleStats(ctx context.Context, from, now time.Time, devids []string) ([]store.RuleStat, error)
	System(ctx context.Context, now time.Time) (store.SystemInfo, error)
	DiskTotal(ctx context.Context) (uint64, error)
	Storage(ctx context.Context, now time.Time) (store.StorageRaw, error)
	UnknownSenders(ctx context.Context) ([]model.UnknownSender, error)
	IPInfo(ctx context.Context, ip netip.Addr, now time.Time) (store.IPInfo, error)
	Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error)
	ThreatCountries(ctx context.Context, f query.Filter, src query.Source, side string) ([]store.CountryRow, error)
	WebKinds(ctx context.Context, f query.Filter) (map[string]uint64, error)
	WebTotals(ctx context.Context, q store.WebQuery) (store.WebRow, error)
	WebTop(ctx context.Context, q store.WebQuery, dim string, byBytes bool, limit int) ([]store.WebRow, error)
	WebSeries(ctx context.Context, q store.WebQuery, step time.Duration) ([]store.WebPoint, error)
	WebURLs(ctx context.Context, q store.WebQuery, limit int) ([]store.WebURL, error)
	WebBytes(ctx context.Context, q store.WebQuery) (map[string]uint64, error)
	ThreatTotals(ctx context.Context, f query.Filter, src query.Source) (store.ThreatTotals, error)
	ThreatFlows(ctx context.Context, f query.Filter, src query.Source, passedOnly bool, limit int) ([]store.ThreatFlow, error)
	ThreatUsers(ctx context.Context, f query.Filter, src query.Source, limit int) ([]store.ThreatUser, error)
	WebPeople(ctx context.Context, f query.Filter, limit int) ([]store.WebRow, error)
	IntelSeen(ctx context.Context, f query.Filter, src query.Source, nets []netip.Prefix, host func(string) bool) ([]store.IntelSeen, error)
	IntelContacts(ctx context.Context, f query.Filter, nets []netip.Prefix, host func(string) bool, inbound bool) ([]store.IntelContact, error)
	ThreatIPs(ctx context.Context, f query.Filter, src query.Source, limit int) ([]store.ThreatIP, error)
	TypeCounts(ctx context.Context, now time.Time, devids []string) ([]store.TypeCount, error)
}

// DeviceAdmin cihaz yönetimi yazımlarıdır; *store.DeviceAdmin uygular.
type DeviceAdmin interface {
	Get(ctx context.Context, devid string) (store.DeviceMeta, bool, error)
	Put(ctx context.Context, m store.DeviceMeta) error
	Delete(ctx context.Context, devid string) error
	Purge(ctx context.Context, devid string, sourceIP netip.Addr) error
}

var _ DeviceAdmin = (*store.DeviceAdmin)(nil)

var _ Store = (*store.Reader)(nil)

// Options router bağımlılıklarıdır.
type Options struct {
	Store        Store
	Settings     SettingsStore
	Auth         *auth.Auth
	Users        auth.UserStore
	Devices      DeviceAdmin
	Prefs        PrefsStore
	Anomalies    AnomalyEngine      // nil ise anomali yazma uçları 503 verir
	Incidents    *incident.Engine   // nil ise olay uçları 503 verir
	SecurityList SecurityList       // nil ise izleme listesi ve istisna uçları 503 verir
	PolicyMarks  PolicyMarks        // nil ise kural işaretleme ucu 503 verir
	Posture      *posture.Service   // nil ise güvenlik durumu ucu 503 verir
	Bans         *ban.Engine        // nil ise engelleme uçları 503 verir
	TZ           string             // giriş saatlerinin dilimi (DEVICE_DEFAULT_TZ); boşsa UTC
	Directory    *directory.Service // nil ise dizin uçları 503 verir, adlar boş kalır
	Agent        AgentClient
	GeoIP        GeoUpdater
	Archives     retention.Archiver // nil ise /api/archives 503 verir
	Alerts       *alerts.FileStore  // nil ise /api/alerts 503 verir
	AlertSender  AlertSenderFunc    // test mesajı bildiricisi
	AlertFeed    func() alerts.Feed // nil ise akış boş döner
	Intel        *intel.Service     // nil ise tehdit listesi uçları 503 verir
	Reports      *report.Service    // nil ise rapor uçları 503 verir
	Audit        *audit.Log         // nil ise işlem kaydı tutulmaz, listesi 503 verir
	Now          func() time.Time
	Log          *slog.Logger
	QueryTimeout time.Duration
	Ready        func() bool
}

type server struct {
	Options
	usersMu  sync.Mutex // kullanıcı oku-değiştir-yaz işlemlerini sıralar
	devMu    sync.Mutex // cihaz oku-değiştir-yaz işlemlerini sıralar
	secMu    sync.Mutex // güvenlik listesi oku-değiştir-yaz işlemlerini sıralar
	alertsMu sync.Mutex // uyarı ayarı oku-değiştir-yaz işlemlerini sıralar
	counts   countsCache
	throttle throttle
}

const maxBody = 4 << 10

// access bir rotanın gerektirdiği yetki düzeyidir.
type access int

const (
	public    access = iota // oturum gerekmez
	authed                  // geçerli oturum
	adminOnly               // geçerli oturum + yonetici rolü
)

// NewRouter tüm /api rotalarını kurar.
func NewRouter(o Options) http.Handler {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Ready == nil {
		o.Ready = func() bool { return true }
	}
	if o.QueryTimeout <= 0 {
		o.QueryTimeout = 30 * time.Second
	}
	s := &server{Options: o}
	mux := http.NewServeMux()

	// route yöntemli rotayı ve aynı yol için yanlış yöntemi 405 JSON yapan kaydı ekler.
	// Aynı yola birden çok yöntem kaydedilirse Allow hepsini listeler.
	allowed := map[string][]string{}
	var order []string
	route := func(method, path string, h http.Handler, lvl access) {
		action := auditActions[method+" "+path]
		if lvl == adminOnly {
			h = o.Auth.RequireAdmin(h)
		}
		if lvl == authed || lvl == adminOnly && action != "" {
			h = o.Auth.Middleware(actor(h))
		}
		if action != "" {
			h = s.audited(action, h)
		}
		mux.Handle(method+" "+path, h)
		if _, ok := allowed[path]; !ok {
			order = append(order, path)
		}
		allowed[path] = append(allowed[path], method)
	}
	hf := func(f http.HandlerFunc) http.Handler { return f }

	route("GET", "/api/health", hf(s.health), public)
	route("POST", "/api/auth/login", hf(s.login), public)
	route("POST", "/api/auth/logout", hf(s.logout), public) // oturumsuz da 204 + çerez temizliği
	route("POST", "/api/auth/login/totp", hf(s.loginTOTP), public)
	route("GET", "/api/auth/me", hf(s.me), authed)
	route("GET", "/api/stats/summary", hf(s.summary), authed)
	route("GET", "/api/stats/timeseries", hf(s.timeseries), authed)
	route("GET", "/api/stats/top", hf(s.top), authed)
	route("GET", "/api/threats/top", hf(s.threatsTop), authed)
	route("GET", "/api/logs", hf(s.logs), authed)
	route("GET", "/api/logs/counts", hf(s.logCounts), authed)
	route("GET", "/api/logs/count", hf(s.logCount), authed)
	route("GET", "/api/ip/{ip}", hf(s.ipInfo), authed)
	route("GET", "/api/logs/{id}", hf(s.logByID), authed)
	route("GET", "/api/devices", hf(s.devices), authed)
	route("GET", "/api/devices/unknown", hf(s.devicesUnknown), authed)
	route("GET", "/api/vpn/sessions", hf(s.vpnSessions), authed)
	route("GET", "/api/vpn/fails", hf(s.vpnFails), authed)
	route("GET", "/api/changes", hf(s.changes), authed)
	route("GET", "/api/accounts", hf(s.accounts), authed)
	route("GET", "/api/accounts/logins", hf(s.accountLogins), authed)
	route("GET", "/api/uploads", hf(s.uploads), authed)
	route("GET", "/api/uploads/detail", hf(s.uploadDetail), authed)
	route("GET", "/api/uploads/files", hf(s.uploadFiles), authed)
	route("GET", "/api/posture", hf(s.postureGet), authed)
	route("GET", "/api/attackers", hf(s.attackers), authed)
	route("GET", "/api/attackers/detail", hf(s.attackerDetail), authed)
	route("GET", "/api/exposed", hf(s.exposed), authed)
	route("GET", "/api/policies", hf(s.policies), authed)
	route("POST", "/api/policies/mark", hf(s.policyMark), adminOnly)
	route("GET", "/api/device-health", hf(s.devicesHealth), authed)
	route("GET", "/api/device-perf", hf(s.devicesPerf), authed)
	route("GET", "/api/coverage", hf(s.coverage), authed)
	route("POST", "/api/devices", hf(s.devicesCreate), adminOnly)
	route("PATCH", "/api/devices/{devid}", hf(s.devicesPatch), adminOnly)
	route("DELETE", "/api/devices/{devid}", hf(s.devicesDelete), adminOnly)
	route("GET", "/api/system", hf(s.system), authed)
	route("GET", "/api/storage", hf(s.storage), authed)
	route("GET", "/api/settings/schema", hf(s.settingsSchema), authed)
	route("GET", "/api/settings", hf(s.settingsGet), authed)
	route("PUT", "/api/settings", hf(s.settingsPut), adminOnly)
	route("POST", "/api/auth/password", hf(s.changePassword), authed)
	route("POST", "/api/auth/totp/setup", hf(s.totpSetup), authed)
	route("POST", "/api/auth/totp/enable", hf(s.totpEnable), authed)
	route("POST", "/api/auth/totp/disable", hf(s.totpDisable), authed)
	route("POST", "/api/auth/totp/recovery", hf(s.totpRecovery), authed)
	route("GET", "/api/auth/sessions", hf(s.sessionsMine), authed)
	route("POST", "/api/auth/sessions/revoke-others", hf(s.sessionsRevokeOthers), authed)
	route("DELETE", "/api/auth/sessions/{id}", hf(s.sessionRevokeMine), authed)
	route("GET", "/api/sessions", hf(s.sessionsAll), adminOnly)
	route("DELETE", "/api/sessions/{id}", hf(s.sessionRevokeAny), adminOnly)
	route("POST", "/api/users/{name}/reset-totp", hf(s.usersResetTOTP), adminOnly)
	route("GET", "/api/users", hf(s.usersList), adminOnly)
	route("POST", "/api/users", hf(s.usersCreate), adminOnly)
	route("PATCH", "/api/users/{name}", hf(s.usersPatch), adminOnly)
	route("DELETE", "/api/users/{name}", hf(s.usersDelete), adminOnly)
	route("POST", "/api/users/{name}/reset-password", hf(s.usersResetPassword), adminOnly)
	route("GET", "/api/me/prefs/overview", hf(s.overviewGet), authed)
	route("PUT", "/api/me/prefs/overview", hf(s.overviewPut), authed)
	route("DELETE", "/api/me/prefs/overview", hf(s.overviewDelete), authed)
	route("GET", "/api/me/prefs/searches", hf(s.searchesGet), authed)
	route("PUT", "/api/me/prefs/searches", hf(s.searchesPut), authed)
	route("GET", "/api/update/status", hf(s.updateStatus), authed)
	route("POST", "/api/update/check", s.requestJob("check"), adminOnly)
	route("POST", "/api/update/apply", s.requestJob("update"), adminOnly)
	route("GET", "/api/update/jobs/{id}/log", hf(s.updateJobLog), authed)
	route("GET", "/api/backups", hf(s.backupsList), adminOnly)
	route("POST", "/api/backups", s.requestJob("backup"), adminOnly)
	route("GET", "/api/backups/{name}", hf(s.backupDownload), adminOnly)
	route("GET", "/api/archives", hf(s.archivesList), adminOnly)
	route("POST", "/api/archives/{id}/restore", hf(s.archiveRestore), adminOnly)
	route("POST", "/api/archives/{id}/release", hf(s.archiveRelease), adminOnly)
	route("DELETE", "/api/archives/{id}", hf(s.archiveDelete), adminOnly)
	route("GET", "/api/alerts/feed", hf(s.alertsFeed), authed)
	route("GET", "/api/alerts", hf(s.alertsGet), adminOnly)
	route("PUT", "/api/alerts", hf(s.alertsPut), adminOnly)
	route("POST", "/api/alerts/test", hf(s.alertsTest), adminOnly)
	route("POST", "/api/alerts/search-rules", hf(s.searchRuleCreate), adminOnly)
	route("PATCH", "/api/alerts/search-rules/{id}", hf(s.searchRulePatch), adminOnly)
	route("DELETE", "/api/alerts/search-rules/{id}", hf(s.searchRuleDelete), adminOnly)
	route("GET", "/api/anomalies", hf(s.anomaliesList), authed)
	route("GET", "/api/anomalies/quality", hf(s.anomalyQuality), authed)
	route("GET", "/api/anomalies/suggestions", hf(s.anomalySuggestions), adminOnly)
	route("POST", "/api/anomalies/scan", hf(s.anomaliesScan), adminOnly)
	route("PATCH", "/api/anomalies/{id}", hf(s.anomalyPatch), adminOnly)
	route("GET", "/api/incidents", hf(s.incidentsList), authed)
	route("GET", "/api/incidents/{id}", hf(s.incidentGet), authed)
	route("PATCH", "/api/incidents/{id}", hf(s.incidentPatch), adminOnly)
	route("GET", "/api/incidents/{id}/attacks", hf(s.incidentAttacks), authed)
	route("GET", "/api/incidents/{id}/habits", hf(s.incidentHabits), authed)
	route("GET", "/api/incidents/{id}/pdf", hf(s.incidentPDF), authed)
	route("GET", "/api/threats/overview", hf(s.threatsOverview), authed)
	route("GET", "/api/threats/countries", hf(s.threatCountries), authed)
	route("GET", "/api/threats/users", hf(s.threatUsers), authed)
	route("GET", "/api/web/people", hf(s.webPeople), authed)
	route("GET", "/api/web/overview", hf(s.webOverview), authed)
	route("GET", "/api/web/urls", hf(s.webURLs), authed)
	route("GET", "/api/web/bytes", hf(s.webBytes), authed)
	route("GET", "/api/bans", hf(s.bansGet), authed)
	route("GET", "/api/ban-effects", hf(s.banEffects), authed)
	route("POST", "/api/bans", hf(s.bansAdd), adminOnly)
	route("DELETE", "/api/bans/{id}", hf(s.bansRelease), adminOnly)
	route("PUT", "/api/ban-settings", hf(s.banSettings), adminOnly)
	route("POST", "/api/ban-settings/token", hf(s.banToken), adminOnly)
	route("GET", "/api/feed/{name}", hf(s.feed), public) // kendi kimlik doğrulaması var (Basic)
	route("GET", "/api/hosts", hf(s.hosts), authed)
	route("GET", "/api/directory", hf(s.directoryGet), adminOnly)
	route("PUT", "/api/directory", hf(s.directoryPut), adminOnly)
	route("POST", "/api/directory/test", hf(s.directoryTest), adminOnly)
	route("POST", "/api/directory/sync", hf(s.directorySync), adminOnly)
	route("GET", "/api/risk/entities", hf(s.riskEntities), authed)
	route("GET", "/api/risk/hosts", hf(s.riskHosts), authed)
	route("GET", "/api/security/list", hf(s.securityList), authed)
	route("POST", "/api/security/list", hf(s.securityAdd), adminOnly)
	route("DELETE", "/api/security/list/{id}", hf(s.securityDelete), adminOnly)
	route("GET", "/api/intel", hf(s.intelGet), authed)
	route("PUT", "/api/intel", hf(s.intelPut), adminOnly)
	route("GET", "/api/intel/matches", hf(s.intelMatches), authed)
	route("GET", "/api/intel/contacts", hf(s.intelContacts), authed)
	route("POST", "/api/intel/update", hf(s.intelUpdate), adminOnly)
	route("POST", "/api/intel/lists", hf(s.intelAdd), adminOnly)
	route("DELETE", "/api/intel/lists/{id}", hf(s.intelRemove), adminOnly)
	route("GET", "/api/reports/pdf", hf(s.reportPDF), authed)
	route("GET", "/api/reports/schedules", hf(s.schedulesList), adminOnly)
	route("POST", "/api/reports/schedules", hf(s.scheduleCreate), adminOnly)
	route("PUT", "/api/reports/schedules/{id}", hf(s.scheduleUpdate), adminOnly)
	route("DELETE", "/api/reports/schedules/{id}", hf(s.scheduleDelete), adminOnly)
	route("POST", "/api/reports/schedules/{id}/send", hf(s.scheduleSend), adminOnly)
	route("GET", "/api/audit", hf(s.auditList), adminOnly)
	route("GET", "/api/geoip", hf(s.geoipStatus), adminOnly)
	route("POST", "/api/geoip/update", hf(s.geoipUpdate), adminOnly)
	route("POST", "/api/geoip/upload", hf(s.geoipUpload), adminOnly)
	for _, path := range order {
		allow := strings.Join(allowed[path], ", ")
		notAllowed := func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allow)
			writeJSON(w, http.StatusMethodNotAllowed, errBody{"yöntem desteklenmiyor"})
		}
		if !strings.HasSuffix(path, "/unknown") && path != "/api/anomalies/scan" && path != "/api/anomalies/suggestions" && path != "/api/anomalies/quality" && path != "/api/logs/counts" && path != "/api/logs/count" && path != "/api/auth/sessions/revoke-others" {
			mux.HandleFunc(path, notAllowed)
			continue
		}
		// Yöntemsiz desen, aynı seviyedeki yöntemli {devid}/{id} desenleriyle çakışır;
		// bu yol için kalan yöntemler tek tek kaydedilir.
		for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if !slices.Contains(allowed[path], m) {
				mux.HandleFunc(m+" "+path, notAllowed)
			}
		}
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errBody{"bulunamadı"})
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"iç hata"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errBody{msg})
}

// fail hatayı HTTP durumuna eşler; iç ayrıntı istemciye sızmaz.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var qe *query.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "sorgu zaman aşımına uğradı")
	case chCode(err) == chTimeoutExceeded:
		writeError(w, http.StatusGatewayTimeout, "sorgu zaman aşımına uğradı")
	case chCode(err) == chMemoryLimitExceeded:
		writeError(w, http.StatusGatewayTimeout, "sorgu çok büyük, aralığı daraltın")
	case isGeoUnavailable(err):
		writeError(w, http.StatusServiceUnavailable, "IP veritabanı hazır değil")
	case errors.As(err, &qe):
		writeError(w, http.StatusBadRequest, qe.Msg)
	default:
		s.Log.Error("istek başarısız", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "iç hata")
	}
}

// ClickHouse sunucu tarafı sınır istisna kodları (API bağlantısındaki Settings).
const (
	chTimeoutExceeded     = 159 // max_execution_time
	chMemoryLimitExceeded = 241 // max_memory_usage
)

// chBadArguments BAD_ARGUMENTS kodudur; ClickHouse 26.3 eksik sözlüğü bu kodla
// ("Dictionary (`ad`) not found") bildirir, bu yüzden mesaj da denetlenir.
const chBadArguments = 36

// isGeoUnavailable hata, eksik GeoIP sözlüğünden mi kaynaklanıyor.
func isGeoUnavailable(err error) bool {
	var ex *clickhouse.Exception
	if !errors.As(err, &ex) || ex.Code != chBadArguments {
		return false
	}
	return strings.Contains(ex.Message, "Dictionary (`geo_") && strings.Contains(ex.Message, "not found")
}

// chCode hata zincirindeki ClickHouse istisnasının kodunu döndürür; yoksa 0.
func chCode(err error) int32 {
	var ex *clickhouse.Exception
	if errors.As(err, &ex) {
		return ex.Code
	}
	return 0
}

// isJSON Content-Type application/json (parametreli olabilir) mi.
func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}
