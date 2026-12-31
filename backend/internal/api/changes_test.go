package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) ConfigHistory(ctx context.Context, q store.ChangeQuery) ([]store.ConfigChange, error) {
	f.changeQ = q
	return []store.ConfigChange{
		{At: fixedNow, Hash: 18446744073709551615, Devid: "FG1", User: "admin", Via: "GUI", Src: "10.0.0.5", Action: "Edit", Category: "policy", Path: "firewall.policy", Obj: "7", Attr: "action[accept->deny]"},
		{At: fixedNow.Add(-time.Hour), Hash: 2, Devid: "PA1", User: "pan", Action: "Edit", Category: "admin", Path: "mgt-config users ali", Old: "<phash>$1$eski</phash>", New: "<phash>$1$yeni</phash>"},
	}, f.wait(ctx)
}
func (f *fakeStore) ConfigTotals(ctx context.Context, _ store.ChangeQuery) (store.ChangeTotals, error) {
	return store.ChangeTotals{Count: 5, Users: 2, Policy: 3, Deleted: 1, Names: []string{"admin", "pan"}}, f.wait(ctx)
}

func TestConfigFields(t *testing.T) {
	for in, want := range map[string]string{
		"": "[]",
		"ip[10.0.0.1 255.0.0.0->10.0.0.2 255.0.0.0]allowaccess[ping->ping https]": "[{ip 10.0.0.1 255.0.0.0 10.0.0.2 255.0.0.0} {allowaccess ping ping https}]",
		"name[web]srcaddr[a[1]->b]":     "[{name  web} {srcaddr a[1] b}]",
		"comments[->yeni]":              "[{comments  yeni}]",
		"password[ENC abc->ENC def]x[1": "[{password  ***} {  x[1}]",
		"psksecret[ENC kes":             "[{  psksecret[***}]",
		"düz metin":                     "[{  düz metin}]",
	} {
		if got := fmt.Sprint(configFields(in)); got != want {
			t.Errorf("%q = %s, beklenen %s", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"<entry><phash>$1$x</phash><ip>1.1.1.1</ip></entry>": "<entry><phash>***</phash><ip>1.1.1.1</ip></entry>",
		"username ali password gizli; port 5":                "username ali password ***; port 5",
		"10.0.0.0/8":                                         "10.0.0.0/8",
	} {
		if got := maskDetail(in); got != want {
			t.Errorf("%q = %q, beklenen %q", in, got, want)
		}
	}
}

func TestChangesAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	w := e.do("GET", "/api/changes?limit=1&category=policy&user=admin&obj=7&path=firewall.policy&q=x&"+rangeQ(24*time.Hour), "", "", ck)
	var v struct {
		Data struct {
			Rows   []changeJSON
			Next   string
			Users  []string
			Totals map[string]uint64
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	d := v.Data
	if len(d.Rows) != 1 || d.Next != d.Rows[0].ID || d.Totals["policy"] != 3 || len(d.Users) != 2 || d.Rows[0].Action != "edit" || d.Rows[0].Fields[0].New != "deny" {
		t.Errorf("yanıt = %+v", d)
	}
	if q := e.fs.changeQ; q.Limit != 2 || q.Obj != "7" || q.Search != "x" || q.User != "admin" || !q.Before.IsZero() {
		t.Errorf("sorgu = %+v", q)
	}
	w = e.do("GET", "/api/changes?before="+d.Next, "", "", ck)
	if q := e.fs.changeQ; !q.Before.Equal(fixedNow) || q.Hash != 18446744073709551615 || strings.Contains(w.Body.String(), "totals") {
		t.Errorf("ikinci sayfa = %+v %s", q, w.Body)
	}
	if strings.Contains(w.Body.String(), "yeni") || strings.Contains(w.Body.String(), "eski") {
		t.Errorf("parola özeti sızdı: %s", w.Body)
	}
	for _, x := range []string{"category=x", "limit=0", "limit=5000", "before=1", "before=a-1"} {
		if w := e.do("GET", "/api/changes?"+x, "", "", ck); w.Code != 400 {
			t.Errorf("%s = %d", x, w.Code)
		}
	}
	if w := e.do("GET", "/api/changes", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz = %d", w.Code)
	}
}
