package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestIPInfoHandler_BadIP(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, ip := range []string{"1.2.3", "abc", "fe80::1%25eth0"} {
		w := e.do("GET", "/api/ip/"+ip, "", "", ck)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "Geçersiz IP adresi") {
			t.Errorf("%s: %d %s", ip, w.Code, w.Body)
		}
	}
	if e.fs.ipCalls != 0 {
		t.Error("store çağrıldı")
	}
	if w := e.do("GET", "/api/ip/8.8.8.8", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz = %d", w.Code)
	}
}

func TestIPInfoHandler_ViewerAllowed(t *testing.T) {
	e := newEnv(t)
	e.fs.ipInfo = store.IPInfo{Scope: "public", CC: "US", ASN: 15169, Org: "Google", Threats: 2,
		Seen:     store.IPSeen{First: &fixedNow, Count: 3},
		TopPorts: []store.PortCount{{Port: 443, Count: 2}}, TopPeers: []store.PeerCount{{IP: "10.0.0.1", Count: 3}}}
	ck := e.loginAs(t, "izle", "dogru")
	w := e.do("GET", "/api/ip/8.8.8.8", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("kod = %d %s", w.Code, w.Body)
	}
	var b struct{ Data map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	d := b.Data
	seen := d["seen"].(map[string]any)
	geo := d["geo"].(map[string]any)
	if d["ip"] != "8.8.8.8" || d["country_code"] != "US" || d["asn"].(float64) != 15169 || d["city"] != "" ||
		seen["first"].(float64) != float64(fixedNow.UnixMilli()) || seen["last"] != nil || seen["count"].(float64) != 3 ||
		geo["loaded"] != false || len(d["top_ports"].([]any)) != 1 || d["threats"].(float64) != 2 {
		t.Errorf("gövde = %s", w.Body)
	}
}

func TestLogCountsHandler_Cached(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	get := func() uint64 {
		w := e.do("GET", "/api/logs/counts", "", "", ck)
		if w.Code != http.StatusOK {
			t.Fatalf("kod = %d %s", w.Code, w.Body)
		}
		var b struct {
			Data []struct {
				Type, Subtype string
				Count         uint64
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || len(b.Data) != 1 || b.Data[0].Type != "traffic" {
			t.Fatalf("gövde = %s", w.Body)
		}
		return b.Data[0].Count
	}
	if get() != 1 || get() != 1 || e.fs.countCalls != 1 {
		t.Errorf("ikinci çağrı önbellekten gelmedi: calls=%d", e.fs.countCalls)
	}
	e.clock = e.clock.Add(59 * time.Second)
	if get() != 1 {
		t.Error("59 sn içinde yenilendi")
	}
	e.clock = e.clock.Add(2 * time.Second)
	if get() != 2 || e.fs.countCalls != 2 {
		t.Errorf("60 sn sonra yenilenmedi: calls=%d", e.fs.countCalls)
	}
	// Cihaz süzgeci ayrı önbelleklenir; sıra fark etmez.
	for _, q := range []string{"?devid=A&devid=B", "?devid=B&devid=A"} {
		if w := e.do("GET", "/api/logs/counts"+q, "", "", ck); w.Code != http.StatusOK || e.fs.countCalls != 3 {
			t.Errorf("%s: %d calls=%d", q, w.Code, e.fs.countCalls)
		}
	}
	if get() != 2 {
		t.Error("cihaz süzgeci genel sayımı bozdu")
	}
	if w := e.do("POST", "/api/logs/counts", "", "", ck); w.Code != 405 {
		t.Errorf("POST = %d", w.Code)
	}
}
