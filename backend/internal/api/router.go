// Package api REST uç noktalarını (stdlib ServeMux) ve JSON sözleşmesini sağlar.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/query"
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
	GetLog(ctx context.Context, id string) (map[string]any, bool, error)
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	System(ctx context.Context, now time.Time) (store.SystemInfo, error)
	DiskTotal(ctx context.Context) (uint64, error)
}

var _ Store = (*store.Reader)(nil)

// Options router bağımlılıklarıdır.
type Options struct {
	Store        Store
	Settings     SettingsStore
	Auth         *auth.Auth
	Now          func() time.Time
	Log          *slog.Logger
	QueryTimeout time.Duration
	Ready        func() bool
}

type server struct {
	Options
}

const maxBody = 4 << 10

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
	s := &server{o}
	mux := http.NewServeMux()

	// route yöntemli rotayı ve aynı yol için yanlış yöntemi 405 JSON yapan kaydı ekler.
	// Aynı yola birden çok yöntem kaydedilirse Allow hepsini listeler.
	allowed := map[string][]string{}
	var order []string
	route := func(method, path string, h http.Handler, protected bool) {
		if protected {
			h = o.Auth.Middleware(h)
		}
		mux.Handle(method+" "+path, h)
		if _, ok := allowed[path]; !ok {
			order = append(order, path)
		}
		allowed[path] = append(allowed[path], method)
	}
	hf := func(f http.HandlerFunc) http.Handler { return f }

	route("GET", "/api/health", hf(s.health), false)
	route("POST", "/api/auth/login", hf(s.login), false)
	route("POST", "/api/auth/logout", hf(s.logout), false) // oturumsuz da 204 + çerez temizliği
	route("GET", "/api/auth/me", hf(s.me), true)
	route("GET", "/api/stats/summary", hf(s.summary), true)
	route("GET", "/api/stats/timeseries", hf(s.timeseries), true)
	route("GET", "/api/stats/top", hf(s.top), true)
	route("GET", "/api/threats/top", hf(s.threatsTop), true)
	route("GET", "/api/logs", hf(s.logs), true)
	route("GET", "/api/logs/{id}", hf(s.logByID), true)
	route("GET", "/api/devices", hf(s.devices), true)
	route("GET", "/api/system", hf(s.system), true)
	route("GET", "/api/settings/schema", hf(s.settingsSchema), true)
	route("GET", "/api/settings", hf(s.settingsGet), true)
	route("PUT", "/api/settings", hf(s.settingsPut), true)
	for _, path := range order {
		allow := strings.Join(allowed[path], ", ")
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", allow)
			writeJSON(w, http.StatusMethodNotAllowed, errBody{"yöntem desteklenmiyor"})
		})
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
