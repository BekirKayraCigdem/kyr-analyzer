package api

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakePrefs struct {
	mu      sync.Mutex
	m       map[string]string // "kullanıcı\x00anahtar" -> değer
	dropped []string
}

func newFakePrefs() *fakePrefs { return &fakePrefs{m: map[string]string{}} }

func (f *fakePrefs) Get(_ context.Context, u, k string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[u+"\x00"+k]
	return v, ok, nil
}
func (f *fakePrefs) Put(_ context.Context, u, k, v string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[u+"\x00"+k] = v
	return nil
}
func (f *fakePrefs) Delete(_ context.Context, u, k string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, u+"\x00"+k)
	return nil
}
func (f *fakePrefs) DeleteUser(_ context.Context, u string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, u)
	return nil
}

const prefsPath = "/api/me/prefs/overview"

const prefsLayout = `{"v":1,"widgets":[{"id":"k","type":"kpis","w":12},{"id":"t","type":"top","w":6,"title":"Uygulama","opts":{"dim":"app","metric":"logs","limit":10}}]}`

func TestPrefsAPI_RoundTrip(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("GET", prefsPath, "", "", ck); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"data":null}` {
		t.Fatalf("boş GET = %d %s", w.Code, w.Body)
	}
	if w := e.do("PUT", prefsPath, jsonCT, prefsLayout, ck); w.Code != 204 {
		t.Fatalf("PUT = %d %s", w.Code, w.Body)
	}
	w := e.do("GET", prefsPath, "", "", ck)
	if w.Code != 200 || w.Body.String() != `{"data":`+prefsLayout+`}` {
		t.Fatalf("GET = %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", prefsPath, "", "", ck); w.Code != 204 {
		t.Fatalf("DELETE = %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", prefsPath, "", "", ck); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"data":null}` {
		t.Fatalf("silinmiş GET = %d %s", w.Code, w.Body)
	}
}

func TestPrefsAPI_PerUser(t *testing.T) {
	e := newEnv(t)
	admin, viewer := e.login(t), e.loginAs(t, "izle", "dogru")
	other := `{"v":1,"widgets":[{"id":"e","type":"events","w":12}]}`
	if w := e.do("PUT", prefsPath, jsonCT, prefsLayout, admin); w.Code != 204 {
		t.Fatalf("admin PUT = %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", prefsPath, "", "", viewer); strings.TrimSpace(w.Body.String()) != `{"data":null}` {
		t.Fatalf("izleyici admin düzenini görüyor: %s", w.Body)
	}
	if w := e.do("PUT", prefsPath, jsonCT, other, viewer); w.Code != 204 {
		t.Fatalf("izleyici PUT = %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", prefsPath, "", "", admin); w.Body.String() != `{"data":`+prefsLayout+`}` {
		t.Fatalf("admin düzeni değişti: %s", w.Body)
	}
	if w := e.do("GET", prefsPath, "", "", viewer); w.Body.String() != `{"data":`+other+`}` {
		t.Fatalf("izleyici düzeni: %s", w.Body)
	}
}

func TestPrefsAPI_Invalid(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for name, body := range map[string]string{
		"json değil": `{`,
		"v=2":        `{"v":2,"widgets":[]}`,
		"kötü tür":   `{"v":1,"widgets":[{"id":"a","type":"x","w":4}]}`,
	} {
		w := e.do("PUT", prefsPath, jsonCT, body, ck)
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"error":"`) || strings.Contains(w.Body.String(), "invalid") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := e.do("GET", prefsPath, "", "", ck); strings.TrimSpace(w.Body.String()) != `{"data":null}` {
		t.Errorf("geçersiz gövde saklandı: %s", w.Body)
	}
}

func TestPrefsAPI_TooLarge(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	big := `{"v":1,"widgets":[],"pad":"` + strings.Repeat("a", 16384) + `"}`
	w := e.do("PUT", prefsPath, jsonCT, big, ck)
	if w.Code != 413 || w.Body.String() != `{"error":"Düzen çok büyük"}` {
		t.Fatalf("PUT = %d %s", w.Code, w.Body)
	}
}

func TestPrefsAPI_Unauthenticated(t *testing.T) {
	e := newEnv(t)
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if w := e.do(m, prefsPath, jsonCT, prefsLayout, nil); w.Code != 401 {
			t.Errorf("%s oturumsuz = %d", m, w.Code)
		}
	}
}

func TestPrefsAPI_Unavailable(t *testing.T) {
	e := newEnv(t)
	e.h = NewRouter(Options{Auth: e.auth, Users: e.users, Store: e.fs, Now: func() time.Time { return e.clock }})
	ck := e.login(t)
	w := e.do("GET", prefsPath, "", "", ck)
	if w.Code != 503 || w.Body.String() != `{"error":"Tercihler kullanılamıyor"}` {
		t.Fatalf("GET = %d %s", w.Code, w.Body)
	}
}

func TestUsersDelete_DropsPrefs(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("DELETE", "/api/users/izle", jsonCT, "", ck); w.Code != 204 {
		t.Fatalf("DELETE = %d %s", w.Code, w.Body)
	}
	if len(e.prefs.dropped) != 1 || e.prefs.dropped[0] != "izle" {
		t.Fatalf("Prefs.DeleteUser çağrıları = %v", e.prefs.dropped)
	}
}
