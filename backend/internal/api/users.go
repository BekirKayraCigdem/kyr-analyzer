package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/auth"
)

const (
	minPasswordLen = 10
	maxPasswordLen = 72 // bcrypt bu uzunluktan sonrasını yok sayar
)

var usernameRe = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

type userJSON struct {
	Username  string `json:"username"`
	Role      string `json:"role"`
	Disabled  bool   `json:"disabled"`
	CreatedAt int64  `json:"created_at"`
	LastLogin int64  `json:"last_login"`
	TOTP      bool   `json:"totp_enabled"`
}

// decodeJSON Content-Type ve gövde sınırını denetleyip gövdeyi çözer; hata yanıtını yazar.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeLimit(w, r, v, maxBody)
}

func decodeLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "içerik türü application/json olmalı")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return false
	}
	return true
}

func checkPassword(pw string) string {
	switch {
	case utf8.RuneCountInString(pw) < minPasswordLen:
		return "parola en az 10 karakter olmalı"
	case len(pw) > maxPasswordLen:
		return "parola en çok 72 bayt olmalı"
	}
	return ""
}

func (s *server) usersList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Users.ListUsers(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Username < list[j].Username })
	out := make([]userJSON, 0, len(list))
	for _, u := range list {
		out = append(out, userJSON{u.Username, string(u.Role), u.Disabled, ms(u.CreatedAt), ms(u.LastLogin), u.TOTPEnabled})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

func (s *server) usersCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	name := auth.NormalizeName(body.Username)
	role := auth.Role(body.Role)
	switch {
	case !usernameRe.MatchString(name):
		writeError(w, http.StatusBadRequest, "kullanıcı adı 3-32 karakter olmalı (a-z, 0-9, . _ -)")
		return
	case !role.Valid():
		writeError(w, http.StatusBadRequest, "geçersiz rol")
		return
	}
	generated := body.Password == ""
	pw := body.Password
	if generated {
		pw = auth.GeneratePassword()
	} else if msg := checkPassword(pw); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := s.Auth.Hash(pw)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Users.ListUsers(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, u := range list {
		if u.Username == name {
			writeError(w, http.StatusConflict, "kullanıcı zaten var")
			return
		}
	}
	note(r).target = name
	note(r).set("role", string(role))
	now := s.Now()
	if err := s.Users.PutUser(ctx, auth.User{Username: name, PasswordHash: hash, Role: role, CreatedAt: now, PasswordChangedAt: now}); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.refresh(r); err != nil {
		s.fail(w, r, err)
		return
	}
	data := map[string]string{}
	if generated {
		data["password"] = pw
	}
	writeJSON(w, http.StatusCreated, envelope{Data: data})
}

// refresh yazımdan sonra auth önbelleğini yeniler; hata çağıran tarafından 500 yapılır.
func (s *server) refresh(r *http.Request) error {
	ctx, cancel := s.ctx(r)
	defer cancel()
	return s.Auth.RefreshUsers(ctx)
}

// refreshAndDrop önce önbelleği yeniler, sonra kullanıcının oturumlarını düşürür; böylece
// arada açılan oturum da düşer ve yenilemeden sonra eski özetle giriş yapılamaz.
// Yenileme başarısız olsa da oturumlar düşürülür.
func (s *server) refreshAndDrop(r *http.Request, name string) error {
	err := s.refresh(r)
	s.Auth.DropSessions(name)
	return err
}

// findUser hedef kullanıcıyı ve tüm listeyi döndürür; yoksa 404 yazar.
func (s *server) findUser(w http.ResponseWriter, r *http.Request, name string) (auth.User, []auth.User, bool) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Users.ListUsers(ctx)
	if err != nil {
		s.fail(w, r, err)
		return auth.User{}, nil, false
	}
	for _, u := range list {
		if u.Username == name {
			return u, list, true
		}
	}
	writeError(w, http.StatusNotFound, "kullanıcı bulunamadı")
	return auth.User{}, nil, false
}

const lastAdminMsg = "son etkin yönetici kaldırılamaz"

func (s *server) usersPatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role     *string `json:"role"`
		Disabled *bool   `json:"disabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var newRole auth.Role
	if body.Role != nil {
		newRole = auth.Role(*body.Role)
		if !newRole.Valid() {
			writeError(w, http.StatusBadRequest, "geçersiz rol")
			return
		}
	}
	name := auth.NormalizeName(r.PathValue("name"))
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	u, list, ok := s.findUser(w, r, name)
	if !ok {
		return
	}
	disable := body.Disabled != nil && *body.Disabled
	if auth.LastAdminViolation(list, name, newRole, disable, false) {
		writeError(w, http.StatusConflict, lastAdminMsg)
		return
	}
	was := map[string]any{"role": u.Role, "disabled": u.Disabled}
	if newRole != "" {
		u.Role = newRole
	}
	if body.Disabled != nil {
		u.Disabled = *body.Disabled
	}
	note(r).diff(was, map[string]any{"role": u.Role, "disabled": u.Disabled})
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.PutUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.refreshAndDrop(r, name); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) usersDelete(w http.ResponseWriter, r *http.Request) {
	name := auth.NormalizeName(r.PathValue("name"))
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	_, list, ok := s.findUser(w, r, name)
	if !ok {
		return
	}
	if auth.LastAdminViolation(list, name, "", false, true) {
		writeError(w, http.StatusConflict, lastAdminMsg)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.DeleteUser(ctx, name); err != nil {
		s.fail(w, r, err)
		return
	}
	// Kullanıcı artık silindi; tercih temizliği başarısızsa istek başarısız sayılmaz.
	if s.Prefs != nil {
		if err := s.Prefs.DeleteUser(ctx, name); err != nil {
			s.Log.Warn("kullanıcı tercihleri silinemedi", "user", name, "err", err)
		}
	}
	if err := s.refreshAndDrop(r, name); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) usersResetPassword(w http.ResponseWriter, r *http.Request) {
	name := auth.NormalizeName(r.PathValue("name"))
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	u, _, ok := s.findUser(w, r, name)
	if !ok {
		return
	}
	pw := auth.GeneratePassword()
	hash, err := s.Auth.Hash(pw)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u.PasswordHash, u.PasswordChangedAt = hash, s.Now()
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.PutUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.refreshAndDrop(r, name); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]string{"password": pw}})
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	cur, _ := auth.FromContext(r.Context())
	key := "pw:" + cur.Username
	if err := s.Auth.ReserveAttempt(key); err != nil {
		writeError(w, http.StatusTooManyRequests, "çok fazla başarısız deneme, daha sonra tekrar deneyin")
		return
	}
	if !auth.CheckPassword(cur.PasswordHash, body.Old) {
		writeError(w, http.StatusBadRequest, "mevcut parola hatalı")
		return
	}
	s.Auth.ClearAttempts(key)
	if msg := checkPassword(body.New); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := s.Auth.Hash(body.New)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	// Önbellekteki kopya eskimiş olabilir; en güncel kaydı depodan al.
	u, _, ok := s.findUser(w, r, cur.Username)
	if !ok {
		return
	}
	u.PasswordHash, u.PasswordChangedAt = hash, s.Now()
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.PutUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.refreshAndDrop(r, cur.Username); err != nil {
		s.fail(w, r, err)
		return
	}
	token, err := s.Auth.NewSessionFrom(cur.Username, auth.ClientIP(r), r.UserAgent())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.Auth.SetCookie(w, token)
	w.WriteHeader(http.StatusNoContent)
}
