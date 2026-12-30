package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) VPNEvents(ctx context.Context, from, now time.Time, _ []string) ([]store.VPNEvent, bool, error) {
	e := func(h float64, action, user, id string) store.VPNEvent {
		return store.VPNEvent{Ts: fixedNow.Add(-time.Duration(h * float64(time.Hour))), Devid: "FG1", Action: action, User: user, ID: id, Remote: "1.1.1.1", Sent: 5, Rcvd: 1}
	}
	f.gotF = query.Filter{From: from, To: now}
	return []store.VPNEvent{e(40, "tunnel-up", "eski", "1"), e(39, "tunnel-down", "eski", "1"), e(30, "tunnel-up", "ali", "2"), e(5, "tunnel-down", "ali", "2"),
		e(3, "tunnel-up", "Ali", "3"), e(2, "tunnel-up", "", "4")}, false, f.wait(ctx)
}
func (f *fakeStore) VPNFails(ctx context.Context, _ query.Filter, dim string, _ int) ([]store.VPNFail, error) {
	return []store.VPNFail{{Key: dim, Count: 4, Other: 2, Last: fixedNow}}, f.wait(ctx)
}
func (f *fakeStore) VPNFailTotals(ctx context.Context, _ query.Filter, _ time.Duration) (store.VPNFailTotals, error) {
	return store.VPNFailTotals{Count: 4, Users: 3, IPs: 2, Series: []store.WebPoint{{T: fixedNow, Count: 4}}}, f.wait(ctx)
}

func TestVPNAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	get := func(path string, out any) {
		t.Helper()
		w := e.do("GET", path, "", "", ck)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &struct{ Data any }{out}); err != nil {
			t.Fatal(err)
		}
	}
	var v struct {
		Active, Count, Users int
		Bytes                uint64
		Truncated            bool
		Sessions             []vpnSessionJSON
	}
	get("/api/vpn/sessions?"+rangeQ(24*time.Hour), &v)
	// "eski" aralıktan önce kapandı; "ali" önce açılıp aralıkta kapandı; kullanıcısız olan tüneldir.
	if v.Active != 1 || v.Count != 2 || v.Users != 1 || v.Bytes != 12 || len(v.Sessions) != 3 || v.Truncated {
		t.Fatalf("oturumlar = %+v", v)
	}
	if a := v.Sessions[0]; a.Status != "active" || a.User != "" || a.Duration != 2*3600_000 {
		t.Errorf("ilk satır = %+v", a)
	}
	if c := v.Sessions[2]; c.Status != "closed" || c.Duration != 25*3600_000 {
		t.Errorf("kapanan = %+v", c)
	}
	if !e.fs.gotF.To.Equal(fixedNow) || !e.fs.gotF.From.Equal(fixedNow.Add(-48*time.Hour)) {
		t.Errorf("okunan aralık = %v - %v", e.fs.gotF.From, e.fs.gotF.To)
	}
	var x struct {
		Count, Users, IPs uint64
		Series            [][2]int64
		ByUser            []vpnFailJSON `json:"by_user"`
		ByIP              []vpnFailJSON `json:"by_ip"`
		ByCountry         []vpnFailJSON `json:"by_country"`
	}
	get("/api/vpn/fails?"+rangeQ(24*time.Hour), &x)
	if x.Count != 4 || x.IPs != 2 || len(x.Series) != 1 || x.ByUser[0].Key != "user" || x.ByIP[0].Key != "ip" || x.ByCountry[0].Other != 2 {
		t.Errorf("başarısız = %+v", x)
	}
	if w := e.do("GET", "/api/vpn/sessions?"+rangeQ(time.Hour), "", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("oturumsuz = %d", w.Code)
	}
}
