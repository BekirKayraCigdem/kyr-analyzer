package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) Accounts(ctx context.Context, _, now time.Time, _ []string) ([]store.Account, error) {
	return []store.Account{{User: "sakin", OK: 3, Last: now}, {User: "denenen", OK: 1, Fail: 400, Last: now.Add(-time.Hour)}}, f.wait(ctx)
}
func (f *fakeStore) AccountLogins(ctx context.Context, user string, _, now time.Time, _ []string, _ int) ([]store.Login, error) {
	f.loginUser = user
	return []store.Login{{User: user, Kind: "vpn", Src: "1.2.3.4", CC: "TR", OK: 1, Hour: now.Truncate(time.Hour), First: now}, {User: user, Kind: "vpn", Fail: 2, Hour: now.Truncate(time.Hour)}}, f.wait(ctx)
}
func (f *fakeStore) LoginHabits(ctx context.Context, users []string, _, _ time.Time, _ string) (map[string]store.LoginHabit, error) {
	return map[string]store.LoginHabit{"vpn|" + users[0]: {Hours: [24]uint64{9: 4}}, "admin|" + users[0]: {Hours: [24]uint64{9: 1}}}, f.wait(ctx)
}

func TestAccountsAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	var v struct {
		Data struct {
			Days     int
			Accounts []accountJSON
			Logins   []loginJSON
			Hours    []uint64
		}
	}
	w := e.do("GET", "/api/accounts?days=90", "", "", ck)
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if a := v.Data.Accounts; v.Data.Days != 90 || len(a) != 2 || a[0].User != "denenen" || a[0].Score == 0 || a[1].Score != 0 {
		t.Errorf("hesaplar = %+v", a)
	}
	w = e.do("GET", "/api/accounts/logins?user=%20Ali", "", "", ck)
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	if l := v.Data.Logins; e.fs.loginUser != "ali" || len(l) != 2 || l[0].At != fixedNow.UnixMilli() || l[1].At != fixedNow.Truncate(time.Hour).UnixMilli() || len(v.Data.Hours) != 24 || v.Data.Hours[9] != 5 {
		t.Errorf("girişler = %+v", v.Data)
	}
	for _, x := range []string{"/api/accounts?days=1", "/api/accounts/logins", "/api/accounts/logins?user=a&days=x"} {
		if w := e.do("GET", x, "", "", ck); w.Code != 400 {
			t.Errorf("%s = %d", x, w.Code)
		}
	}
	for _, x := range []string{"/api/accounts", "/api/accounts/logins?user=a"} {
		if w := e.do("GET", x, "", "", nil); w.Code != 401 {
			t.Errorf("oturumsuz %s = %d", x, w.Code)
		}
	}
}
