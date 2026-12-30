package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) IntelSeen(ctx context.Context, fl query.Filter, src query.Source, nets []netip.Prefix, host func(string) bool) ([]store.IntelSeen, error) {
	f.gotF, f.gotSrc = fl, src
	var out []store.IntelSeen
	for _, x := range []store.IntelSeen{{Value: "6.6.6.6", Out: 4, OutPassed: 3, Last: fixedNow}, {Value: "6.6.6.7", In: 9, Last: fixedNow}, {Value: "8.8.8.8", Out: 1}} {
		if slices.ContainsFunc(nets, func(p netip.Prefix) bool { return p.Contains(netip.MustParseAddr(x.Value)) }) {
			out = append(out, x)
		}
	}
	return out, f.wait(ctx)
}

func (f *fakeStore) IntelContacts(ctx context.Context, fl query.Filter, nets []netip.Prefix, host func(string) bool, inbound bool) ([]store.IntelContact, error) {
	f.gotF = fl
	return []store.IntelContact{
		{Devid: "FG1", Host: "10.0.0.7", Value: "6.6.6.6", Out: true, Sessions: 5, Passed: 5, Services: "NTP", Last: fixedNow},
		{Devid: "FG1", Host: "10.0.0.8", User: "ayse", Value: "6.6.6.6", Out: true, Sessions: 2, Real: 2, Services: "443/TCP", Last: fixedNow},
	}, f.wait(ctx)
}

type rt func(*http.Request) string

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(f(r))), Request: r}, nil
}

func TestIntelAPI(t *testing.T) {
	e := newEnv(t)
	admin, viewer := e.login(t), e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/intel", "", "", admin); w.Code != 503 {
		t.Errorf("servis yokken %d", w.Code)
	}
	dir := t.TempDir()
	e.intel = &intel.Service{Cfg: &conffile.File[intel.Config]{Path: filepath.Join(dir, "intel.json"), Default: intel.Defaults}, Dir: filepath.Join(dir, "intel"),
		Client: &http.Client{Transport: rt(func(*http.Request) string { return "6.6.6.0/24\n" })}, Now: time.Now, Log: slog.New(slog.DiscardHandler)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.intel.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for i := 0; e.intel.Set().Empty() && i < 200; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	e.rebuild()

	w := e.do("GET", "/api/intel/matches?range=24h&f=action:deny", "", "", viewer)
	for _, want := range []string{`"value":"6.6.6.6"`, `"kind":"botnet"`, `"contacted":1`, `"contacted_passed":1`, `"inbound":1`, `"inbound_passed":0`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	if strings.Contains(w.Body.String(), "8.8.8.8") || e.fs.gotSrc != query.Hour || len(e.fs.gotF.Fields) != 0 {
		t.Errorf("%v %+v %s", e.fs.gotSrc, e.fs.gotF, w.Body)
	}
	if w = e.do("GET", "/api/intel/matches?from=1700000000000&to=1702600000000", "", "", viewer); w.Code != 200 || e.fs.gotSrc != query.Day {
		t.Errorf("uzun aralık: %d %v", w.Code, e.fs.gotSrc)
	}
	w = e.do("GET", "/api/intel/contacts?range=24h&f=action:deny", "", "", viewer)
	for _, want := range []string{`"seen":{"6.6.6.6":{"sessions":7,"passed":5}}`, `"weak":true,"services":"NTP"`, `"kind":"botnet"`, `"clipped":false`, `"total":2`, `"weak":1`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	if b := w.Body.String(); strings.Index(b, "10.0.0.8") > strings.Index(b, "10.0.0.7") || len(e.fs.gotF.Fields) != 0 {
		t.Errorf("gerçek bağlantı önce gelmeli, süzgeç uygulanmamalı: %s", b)
	}
	if w = e.do("GET", "/api/intel/contacts?from=1700000000000&to=1702600000000", "", "", viewer); !strings.Contains(w.Body.String(), `"clipped":true`) || e.fs.gotF.To.Sub(e.fs.gotF.From) != 7*24*time.Hour {
		t.Errorf("uzun aralık kısalmalı: %s", w.Body)
	}
	if w = e.do("GET", "/api/ip/6.6.6.6", "", "", viewer); !strings.Contains(w.Body.String(), `"intel":["Feodo Tracker"`) {
		t.Errorf("IP kartı: %s", w.Body)
	}

	js := "application/json"
	for _, c := range [][3]string{{"PUT", "/api/intel", `{"enabled":false}`}, {"POST", "/api/intel/lists", `{"name":"x","url":"https://a.example/"}`}, {"POST", "/api/intel/update", ""}, {"DELETE", "/api/intel/lists/x", ""}} {
		if w := e.do(c[0], c[1], js, c[2], viewer); w.Code != 403 {
			t.Errorf("%s %s izleyiciye %d", c[0], c[1], w.Code)
		}
	}
	if w = e.do("POST", "/api/intel/lists", js, `{"name":"Özel","url":"https://a.example/GIZLI.txt"}`, admin); w.Code != 204 {
		t.Fatalf("ekleme %d %s", w.Code, w.Body)
	}
	if w = e.do("GET", "/api/intel", "", "", admin); strings.Contains(w.Body.String(), "GIZLI") || !strings.Contains(w.Body.String(), `"host":"a.example"`) {
		t.Errorf("adres sızdı: %s", w.Body)
	}
	for body, code := range map[string]int{`{"name":"y","url":"http://a.example/"}`: 400, `{"name":"","url":"https://b.example/"}`: 400} {
		if w = e.do("POST", "/api/intel/lists", js, body, admin); w.Code != code {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if w = e.do("PUT", "/api/intel", js, `{"lists":{"tor":true}}`, admin); w.Code != 400 {
		t.Errorf("enabled zorunlu: %d", w.Code)
	}
	if w = e.do("PUT", "/api/intel", js, `{"enabled":true,"lists":{"yok":true}}`, admin); w.Code != 404 {
		t.Errorf("bilinmeyen liste: %d", w.Code)
	}
	if w = e.do("PUT", "/api/intel", js, `{"enabled":false}`, admin); w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Errorf("kapatma: %d %s", w.Code, w.Body)
	}
	if w = e.do("GET", "/api/intel/matches?range=24h", "", "", admin); !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Errorf("kapalıyken eşleşme: %s", w.Body)
	}
}
