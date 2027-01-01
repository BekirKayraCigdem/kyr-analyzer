package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/directory"
)

const (
	maxConfigBody = 64 << 10
	maxHistory    = 500
)

type banJSON struct {
	ID         string `json:"id"`
	IP         string `json:"ip"`
	Host       string `json:"host"`
	Scope      string `json:"scope"`
	Source     string `json:"source"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"`
	Devid      string `json:"devid"`
	Note       string `json:"note"`
	Level      uint8  `json:"level"`
	Active     bool   `json:"active"`
	CreatedBy  string `json:"created_by"`
	CreatedAt  int64  `json:"created_at"`
	ExpiresAt  int64  `json:"expires_at"` // 0: kalıcı
	ReleasedBy string `json:"released_by"`
	ReleasedAt int64  `json:"released_at"`
	Incident   string `json:"incident"`
	Number     uint32 `json:"incident_number"`
}

type candidateJSON struct {
	IP       string `json:"ip"`
	Host     string `json:"host"`
	Scope    string `json:"scope"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Devid    string `json:"devid"`
	Why      string `json:"why"`
	Last     int64  `json:"last"`
	Incident string `json:"incident"`
	Number   uint32 `json:"incident_number"`
}

type banConfigJSON struct {
	Public       ban.Scope `json:"public"`
	Local        ban.Scope `json:"local"`
	Steps        []int     `json:"steps"`
	Allow        []string  `json:"allow"`
	IncludeWatch bool      `json:"include_watch"`
	Incidents    bool      `json:"incidents"`
	Attacks      bool      `json:"attacks"`
	Networks     bool      `json:"networks"`
	Intel        bool      `json:"intel"`
}

func banConfig(c ban.Config) banConfigJSON {
	return banConfigJSON{c.Public, c.Local, c.Steps, c.Allow, c.IncludeWatch, c.Incidents, c.Attacks, c.Networks, c.Intel}
}

func (s *server) bansReady(w http.ResponseWriter) bool {
	if s.Bans == nil {
		writeError(w, http.StatusServiceUnavailable, "Ban list unavailable")
		return false
	}
	return true
}

func (s *server) bansGet(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	c, err := s.Bans.Cfg.Load()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bans, wait, err := s.Bans.State(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now, num := s.Now(), s.incidentNumbers(ctx)
	active, past := []banJSON{}, []banJSON{}
	for _, b := range bans {
		x := banJSON{b.ID, b.IP, s.Directory.Host(b.IP), b.Scope, b.Source, b.Kind, b.Severity, b.Devid, b.Note, b.Level, b.Active(now), b.CreatedBy, ms(b.CreatedAt), ms(b.ExpiresAt), b.ReleasedBy, ms(b.ReleasedAt), b.Incident, num[b.Incident]}
		if x.Active {
			active = append(active, x)
		} else if len(past) < maxHistory {
			past = append(past, x)
		}
	}
	cands := make([]candidateJSON, 0, len(wait))
	for _, x := range wait {
		cands = append(cands, candidateJSON{x.IP, s.Directory.Host(x.IP), x.Scope, x.Kind, x.Severity, x.Devid, x.Why, ms(x.Last), x.Incident, num[x.Incident]})
	}
	pulls := map[string]any{}
	for k, p := range s.Bans.Pulls() {
		pulls[k] = map[string]any{"at": ms(p.At), "ip": p.IP}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{
		"active": active, "history": past, "candidates": cands, "kinds": ban.Kinds,
		"config": banConfig(c),
		"feed":   map[string]any{"user": ban.FeedUser, "ready": c.FeedHash != "", "pulls": pulls},
	}})
}

// incidentNumbers olay kimliklerinin ekranda görünen numaralarıdır; okunamazsa liste numarasız gösterilir.
func (s *server) incidentNumbers(ctx context.Context) map[string]uint32 {
	out := map[string]uint32{}
	if s.Incidents == nil {
		return out
	}
	list, err := s.Incidents.Store.Since(ctx, s.Now().Add(-90*24*time.Hour))
	if err != nil {
		s.Log.Warn("olay numaraları okunamadı", "err", err)
	}
	for _, x := range list {
		out[x.ID] = x.Number
	}
	return out
}

// banEffects etkin engellerden sonra durdurulan ve yine de geçen kayıtları verir.
func (s *server) banEffects(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	got, err := s.Bans.Effects(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type effect struct {
		Blocked uint64   `json:"blocked"`
		Passed  uint64   `json:"passed"`
		Recent  uint64   `json:"recent"`
		Devids  []string `json:"devids"`
	}
	out := make(map[string]effect, len(got))
	for id, x := range got {
		out[id] = effect{x.Blocked, x.Passed, x.Recent, orEmpty(x.Devids)}
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

func (s *server) bansAdd(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	var body struct {
		IPs   []string `json:"ips"`
		Hours int      `json:"hours"`
		Note  string   `json:"note"`
	}
	if !decodeLimit(w, r, &body, maxConfigBody) {
		return
	}
	if utf8.RuneCountInString(body.Note) > 200 {
		writeError(w, http.StatusBadRequest, "note must be at most 200 characters")
		return
	}
	note(r).target = strings.Join(body.IPs, ", ")
	note(r).set("hours", strconv.Itoa(body.Hours))
	note(r).set("note", strings.TrimSpace(body.Note))
	u, _ := auth.FromContext(r.Context())
	ctx, cancel := s.ctx(r)
	defer cancel()
	n, err := s.Bans.Add(ctx, body.IPs, body.Hours, strings.TrimSpace(body.Note), u.Username)
	var bad ban.Invalid
	switch {
	case errors.Is(err, ban.ErrProtected), errors.Is(err, ban.ErrFull):
		writeError(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, bad.Error())
	case err != nil:
		s.fail(w, r, err)
	default:
		s.Log.Info("adresler elle engellendi", "by", u.Username, "count", n)
		writeJSON(w, http.StatusCreated, envelope{Data: map[string]int{"added": n}})
	}
}

func (s *server) bansRelease(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	u, _ := auth.FromContext(r.Context())
	ctx, cancel := s.ctx(r)
	defer cancel()
	b, err := s.Bans.Release(ctx, r.PathValue("id"), u.Username)
	if errors.Is(err, ban.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	note(r).target = b.IP
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) banSettings(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	d := ban.Defaults()
	body := banConfigJSON{Incidents: d.Incidents, Attacks: d.Attacks, Networks: d.Networks, Intel: d.Intel} // eski istemci bu alanları göndermez
	if !decodeLimit(w, r, &body, maxConfigBody) {
		return
	}
	n := ban.Config{Public: body.Public, Local: body.Local, Steps: body.Steps, Allow: body.Allow, IncludeWatch: body.IncludeWatch, Incidents: body.Incidents, Attacks: body.Attacks, Networks: body.Networks, Intel: body.Intel}
	if err := n.Normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var old ban.Config
	c, err := s.Bans.Cfg.Update(func(c *ban.Config) error { old, n.FeedHash = *c, c.FeedHash; *c = n; return nil })
	if err != nil {
		s.fail(w, r, err)
		return
	}
	note(r).diff(banConfig(old), banConfig(c))
	u, _ := auth.FromContext(r.Context())
	s.Log.Info("engelleme ayarları değişti", "by", u.Username)
	writeJSON(w, http.StatusOK, envelope{Data: banConfig(c)})
}

func (s *server) banToken(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	tok, err := s.Bans.NewToken()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, _ := auth.FromContext(r.Context())
	s.Log.Info("FortiGate liste parolası yenilendi", "by", u.Username)
	writeJSON(w, http.StatusCreated, envelope{Data: map[string]string{"user": ban.FeedUser, "password": tok}})
}

// feed FortiGate "External Feed" bağlayıcısının okuduğu düz metin listedir. Sorun olduğunda boş liste
// değil hata döner; FortiGate o zaman son aldığı listeyi kullanmayı sürdürür.
func (s *server) feed(w http.ResponseWriter, r *http.Request) {
	if !s.bansReady(w) {
		return
	}
	user, pass, _ := r.BasicAuth()
	if !s.Bans.Allowed(user, pass) {
		w.Header().Set("WWW-Authenticate", `Basic realm="kyr-analyzer"`)
		writeError(w, http.StatusUnauthorized, "feed sign-in failed")
		return
	}
	name, ok := strings.CutSuffix(r.PathValue("name"), ".txt")
	if !ok || !slices.Contains(ban.Feeds, name) {
		writeError(w, http.StatusNotFound, "bulunamadı")
		return
	}
	if !s.Ready() {
		writeError(w, http.StatusServiceUnavailable, "Ban list unavailable")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	lines, err := s.Bans.Feed(ctx, name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Bans.Pulled(name, auth.ClientIP(r))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, l := range lines {
		_, _ = w.Write([]byte(l + "\n"))
	}
}

func (s *server) directoryReady(w http.ResponseWriter) bool {
	if s.Directory == nil {
		writeError(w, http.StatusServiceUnavailable, "Directory unavailable")
		return false
	}
	return true
}

type directoryJSON struct {
	directory.Config
	PasswordSet bool `json:"password_set"`
}

func (s *server) directoryGet(w http.ResponseWriter, r *http.Request) {
	if !s.directoryReady(w) {
		return
	}
	c, err := s.Directory.Cfg.Load()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeDirectory(w, c)
}

func (s *server) writeDirectory(w http.ResponseWriter, c directory.Config) {
	set := c.Password != ""
	c.Password = ""
	st := s.Directory.Status()
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"config": directoryJSON{c, set}, "status": map[string]any{
		"running": st.Running, "last_try": ms(st.LastTry), "last_sync": ms(st.LastSync), "error": st.Err, "users": st.Users, "hosts": st.Hosts}}})
}

// directoryBody gövdeyi okur. Parola boşsa kayıtlı olan kullanılır; bağlantının gideceği yer ya da
// güvenliği değiştiyse yeniden istenir ki kayıtlı parola başka bir sunucuya gönderilemesin.
func (s *server) directoryBody(w http.ResponseWriter, r *http.Request) (directory.Config, bool) {
	n := directory.Defaults()
	if !decodeLimit(w, r, &n, maxConfigBody) {
		return n, false
	}
	old, err := s.Directory.Cfg.Load()
	if err != nil {
		s.fail(w, r, err)
		return n, false
	}
	if n.Password == "" && old.Password != "" {
		t := n
		t.Password = old.Password
		_ = t.Normalize()
		if t.Domain != old.Domain || !slices.Equal(t.Servers, old.Servers) || !slices.Equal(t.DNSServers, old.DNSServers) || t.TLS != old.TLS || t.SkipVerify != old.SkipVerify || t.CA != old.CA {
			if n.Enabled {
				writeError(w, http.StatusBadRequest, "connection settings changed; enter the password again")
				return n, false
			}
		} else {
			n.Password = old.Password
		}
	}
	if err := n.Normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return n, false
	}
	return n, true
}

func (s *server) directoryPut(w http.ResponseWriter, r *http.Request) {
	if !s.directoryReady(w) {
		return
	}
	n, ok := s.directoryBody(w, r)
	if !ok {
		return
	}
	var old directory.Config
	c, err := s.Directory.Cfg.Update(func(c *directory.Config) error { old = *c; *c = n; return nil })
	if err != nil {
		s.fail(w, r, err)
		return
	}
	note(r).diff(old, c)
	u, _ := auth.FromContext(r.Context())
	s.Log.Info("dizin ayarları değişti", "by", u.Username)
	s.writeDirectory(w, c)
}

func (s *server) directoryTest(w http.ResponseWriter, r *http.Request) {
	if !s.directoryReady(w) {
		return
	}
	n, ok := s.directoryBody(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: directory.Test(r.Context(), n)})
}

// directorySync eşitlemeyi arka planda başlatır; sonuç durumdan izlenir.
func (s *server) directorySync(w http.ResponseWriter, r *http.Request) {
	if !s.directoryReady(w) {
		return
	}
	if s.Directory.Status().Running {
		writeError(w, http.StatusConflict, directory.ErrBusy.Error())
		return
	}
	go func() {
		if err := s.Directory.Sync(context.WithoutCancel(r.Context())); err != nil && !errors.Is(err, directory.ErrBusy) {
			s.Log.Warn("dizin eşitlenemedi", "err", err)
		}
	}()
	w.WriteHeader(http.StatusAccepted)
}
