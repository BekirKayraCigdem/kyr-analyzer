package report

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestIncidentPDF(t *testing.T) {
	at := func(h int) time.Time { return now.Add(time.Duration(h) * time.Hour) }
	an := func(kind, ent, sev string, h int) store.Anomaly {
		return store.Anomaly{Kind: kind, Devid: "FG1", Entity: ent, Severity: sev, Status: "open", FirstSeen: at(h), LastSeen: at(h + 1)}
	}
	doc := IncidentDoc{Type: "infection", Incident: store.Incident{Number: 12, Subject: "10.0.0.5", Severity: "critical", Status: "closed", Resolution: "handled", Assignee: "ali", Devids: []string{"FG1"},
		Actors: []string{"45.9.20.8", "10.0.0.5", "user:admin"}, Victims: []string{"10.0.0.5"}, FirstSeen: at(-9), LastSeen: at(-1),
		History: []store.IncidentStep{{At: at(-9).UnixMilli(), Kind: "created"}, {At: at(-8).UnixMilli(), By: "admin", Kind: "assign", Text: "ali"}, {At: at(-8).UnixMilli(), By: "ali", Kind: "status", Text: "investigating"},
			{At: at(-7).UnixMilli(), By: "ali", Kind: "note", Text: strings.Repeat("Sunucu ağdan ayrıldı, imaj alındı. ", 12)}, {At: at(-1).UnixMilli(), By: "ali", Kind: "status", Text: "closed:handled"}}},
		Anomalies: []store.Anomaly{an("port_scan", "45.9.20.8", "medium", -9), an("threat_passed", "Apache.Log4j.Error.Log.Remote.Code.Execution", "critical", -8), an("beacon", "10.0.0.5", "medium", -6)},
		Attacks:   []store.Attack{{Src: "45.9.20.8", Dst: "10.0.0.5", Signature: "Apache.Log4j.Error.Log.Remote.Code.Execution", Severity: "critical", Events: 1204, Passed: 3, First: at(-8), Last: at(-7)}, {Src: "45.9.20.8", Severity: "info"}}}
	s := &Service{Src: &fakeSource{}, Loc: ist, Now: func() time.Time { return now }}
	b, err := s.Incident(context.Background(), doc, "tr", "admin")
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatal(err)
	}
	if p := os.Getenv("KYR_PDF_OUT"); p != "" {
		_ = os.WriteFile(p, b, 0o600)
	}
	// Boş ve taşan içerik de çizilir.
	doc.Attacks, doc.Incident.History, doc.Incident.Victims = nil, nil, nil
	for range 90 {
		doc.Anomalies = append(doc.Anomalies, an("beacon", "10.0.0.5", "low", 0))
		doc.Incident.Actors = append(doc.Incident.Actors, "2001:db8::dead:beef")
	}
	if _, err := s.Incident(context.Background(), doc, "en", ""); err != nil {
		t.Fatal(err)
	}
	for _, h := range []store.IncidentStep{{Kind: "created"}, {Kind: "reopened"}, {Kind: "status", Text: "new"}, {Kind: "status", Text: "closed:false_positive"}, {Kind: "assign"}} {
		if v := lang(0).step(h); v == "" || strings.HasPrefix(v, "inc.") {
			t.Errorf("%+v = %q", h, v)
		}
	}
	for _, k := range []string{"infection", "exfil", "spread", "admin", "attack", "recon"} {
		if v := lang(1).t("inc.t." + k); strings.HasPrefix(v, "inc.") {
			t.Error(v)
		}
	}
}
