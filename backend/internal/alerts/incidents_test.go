package alerts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/store"
)

type fakeTexts struct{ anomalies int }

func (f *fakeTexts) IncidentNotice(_ context.Context, x store.Incident, lang string) (string, string) {
	return "#" + x.ID + " " + x.Severity + " " + lang, "body"
}
func (f *fakeTexts) AnomalyNotice(ctx context.Context, list []store.Anomaly, lang string) (string, string) {
	if ctx.Err() != nil {
		return "iptal edilmiş bağlam", "" // gerçek metin cihaz adlarını okuyamazdı
	}
	f.anomalies++
	ids := ""
	for _, a := range list {
		ids += a.ID
	}
	return "bulgu " + ids + " " + lang, "detay"
}

func incHarness(t *testing.T, list *[]store.Incident, path string) *harness {
	h := newHarness(t)
	h.cfg.Lang = "tr"
	h.ev.Incidents = &Incidents{Text: &fakeTexts{}, List: func(context.Context, time.Time) ([]store.Incident, error) { return *list, nil },
		File: &conffile.File[Notified]{Path: path, Default: func() Notified { return Notified{} }}}
	return h
}

func (h *harness) expect(t *testing.T, what string, want ...string) {
	t.Helper()
	if len(h.n.msgs) != len(want) {
		t.Fatalf("%s: %q", what, h.n.msgs)
	}
	for i, w := range want {
		if !strings.HasPrefix(h.n.msgs[i], w) {
			t.Fatalf("%s: %q, beklenen %q", what, h.n.msgs[i], w)
		}
	}
	h.n.msgs = nil
}

func TestIncidentNotices(t *testing.T) {
	inc := func(id, sev, status string, an ...string) store.Incident {
		return store.Incident{ID: id, Severity: sev, Status: status, Kinds: []string{"beacon"}, Anomalies: an, History: []store.IncidentStep{{At: 1000, Kind: incident.StepCreated}}}
	}
	path := filepath.Join(t.TempDir(), "notified.json")
	list := []store.Incident{inc("old", "high", "new")}
	h := incHarness(t, &list, path)
	h.cfg.PanelURL = "http://10.0.0.1/"
	h.tick()
	h.expect(t, "ilk çalışmada var olan olaylar bildirilmez")
	if f := h.ev.Feed(); len(f.Active) != 1 || f.Active[0].Incident == nil || f.Active[0].At.UnixMilli() != 1000 || len(f.Events) != 0 {
		t.Fatalf("akış %+v", f)
	}

	list = append(list, inc("a", "high", "new", "an1"), inc("low", "medium", "new", "an2"))
	h.src.anomalies = []store.Anomaly{{ID: "an1", Kind: "beacon", Severity: "high"}, {ID: "an2", Kind: "beacon", Severity: "high"}}
	h.tick()
	h.expect(t, "yeni olay; yalnız bildirilmeyen olayın anomalisi ayrıca gider", "🚨 Yeni olay #a high tr\nbody\nhttp://10.0.0.1/incidents/a", "🔴 UYARI · bulgu an2 tr\ndetay")
	h.now = h.now.Add(2 * time.Hour)
	h.tick()
	h.expect(t, "olay yinelenmez, anomali saatlik yinelenir", "🔴 UYARI · bulgu an2")

	list[2].Severity = "high" // eşiği aştı: anomalisi artık olayla anlatılır, "düzeldi" denmez
	list[1].Severity = "critical"
	h.tick()
	h.expect(t, "ağırlaşma", "🚨 Olay ağırlaştı #a critical", "🚨 Olay ağırlaştı #low high")

	// Yeniden başlatma aynı olayları bildirmez.
	h = incHarness(t, &list, path)
	h.src.anomalies = nil
	h.tick()
	h.expect(t, "yeniden başlatma")
	if n := len(h.ev.Feed().Active); n != 3 {
		t.Fatalf("etkin %d", n)
	}

	list[0].Status = "investigating"
	list[1].Status = "closed"
	h.tick()
	h.expect(t, "ilgilenilince mesaj gitmez")
	if f := h.ev.Feed(); len(f.Active) != 1 || len(f.Events) != 2 || f.Events[0].State != "resolved" {
		t.Fatalf("akış %+v", f)
	}
	list[0].Severity, list[0].Status = "critical", "new"
	list[0].History = append(list[0].History, store.IncidentStep{Kind: incident.StepReopened})
	h.cfg.Lang = "en"
	h.tick()
	h.expect(t, "yeniden açılma", "🚨 Incident reopened #old critical en")
}

func TestIncidentNoticesRetryDigestAndOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notified.json")
	list := []store.Incident{}
	h := incHarness(t, &list, path)
	h.tick()
	h.n.fail = true
	for _, id := range []string{"1", "2", "3", "4"} {
		list = append(list, store.Incident{ID: id, Severity: "high", Status: "new"})
	}
	h.tick()
	h.tick()
	h.n.fail = false
	h.tick()
	h.tick()
	if len(h.n.msgs) != 1 || !strings.HasPrefix(h.n.msgs[0], "🚨 4 güvenlik olayı\n• Yeni olay #1") {
		t.Fatalf("toplu mesaj bir kez gitmeli: %q", h.n.msgs)
	}
	if n := len(h.ev.Feed().Events); n != 4 {
		t.Fatalf("akışta %d satır", n)
	}
	h.n.msgs = nil

	// Kapalı kural olayları işaretler ama göndermez; açılınca da eskiler gitmez.
	h.cfg.Rules[RuleIncident] = Rule{Threshold: 3}
	list = append(list, store.Incident{ID: "5", Severity: "critical", Status: "new"})
	h.tick()
	h.enable(RuleIncident, 3)
	h.tick()
	h.expect(t, "kapalıyken açılan")

	// Bozuk dosya: var olanlar bildirilmez, dosya yenilenir.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	h = incHarness(t, &list, path)
	h.tick()
	h.expect(t, "bozuk dosya")
	if n, err := h.ev.Incidents.File.Load(); err != nil || !n.Ready || len(n.Seen) != 5 {
		t.Fatal(n, err)
	}
	h.ev.Incidents.List = func(context.Context, time.Time) ([]store.Incident, error) { return nil, errors.New("x") }
	h.tick()
	h.expect(t, "sorgu hatası")
}

func TestPanelURLAndLang(t *testing.T) {
	for u, ok := range map[string]bool{"": true, "http://10.0.0.5": true, "https://kyr.local:8443": true, "10.0.0.5": false, "javascript:alert(1)": false, "http://": false, "http://a b": false, "http://u:p@x": false, "http://x/?a=1": false} {
		c := Defaults()
		c.PanelURL = u
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%q: %v", u, err)
		}
	}
	c := Defaults()
	c.Lang = "de"
	if c.Validate() == nil {
		t.Error("bilinmeyen dil kabul edildi")
	}
	s := FileStore{Dir: t.TempDir()}
	c.Lang, c.PanelURL = "tr", "http://x"
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	if g, err := s.Load(); err != nil || g.Lang != "tr" || g.PanelURL != "http://x" {
		t.Fatal(g, err)
	}
}

func TestAnomalyNoticesMergeOutsideAddress(t *testing.T) {
	list := []store.Incident{}
	h := incHarness(t, &list, filepath.Join(t.TempDir(), "n.json"))
	h.only(RuleAnomaly)
	h.cfg.Rules[RuleIncident] = Rule{Enabled: true, Threshold: 3}
	an := func(id, ent string) store.Anomaly {
		return store.Anomaly{ID: id, Kind: "port_scan", Entity: ent, Severity: "high"}
	}
	h.src.anomalies = []store.Anomaly{an("a", "79.124.49.90"), an("b", "79.124.49.90"), an("c", "79.124.49.90")}
	h.tick()
	h.expect(t, "üç cihazdaki aynı dış adres", "🔴 UYARI · bulgu abc tr")
	if n := len(h.ev.Feed().Active); n != 1 {
		t.Fatal(n)
	}
	h.src.anomalies = h.src.anomalies[1:] // bir cihazda bitti
	h.tick()
	h.expect(t, "kalan cihazlar sürüyor")
	h.src.anomalies = []store.Anomaly{an("d", "192.168.1.5"), an("e", "192.168.1.5")}
	h.tick()
	if len(h.n.msgs) != 3 { // iki ayrı iç adres + düzeldi
		t.Fatalf("%q", h.n.msgs)
	}
	h.n.msgs = nil
	list = []store.Incident{{ID: "x", Severity: "high", Status: "new", Anomalies: []string{"d", "e"}}}
	h.tick()
	h.expect(t, "olaya girince yalnız olay", "🚨 Yeni olay #x")
}
