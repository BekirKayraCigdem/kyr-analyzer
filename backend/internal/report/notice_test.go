package report

import (
	"context"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestNotices(t *testing.T) {
	s := &Service{Src: &fakeSource{}, Loc: ist, Now: func() time.Time { return now }, Extra: Extra{Host: func(ip string) string { return map[string]string{"10.0.0.5": "PC-ALI"}[ip] }}}
	title, body := s.IncidentNotice(context.Background(), store.Incident{Number: 12, Severity: "critical", Subject: "10.0.0.5", Kinds: []string{"beacon", "dns_tunnel"},
		Devids: []string{"FG1"}, Victims: []string{"1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5", "user:a\r\nb"}, FirstSeen: now}, "tr")
	if title != "#12 · Kritik · Ele geçirilmiş cihaz şüphesi" {
		t.Error(title)
	}
	for _, w := range []string{"Konu: 10.0.0.5 (PC-ALI)\n", "Bulgular: ", "1.1.1.5 +1\n", "Başlangıç: "} {
		if !strings.Contains(body, w) {
			t.Errorf("%q yok: %s", w, body)
		}
	}
	if strings.Contains(body, "k.") && strings.Contains(body, "k.beacon") {
		t.Error(body)
	}
	_, body = s.IncidentNotice(context.Background(), store.Incident{Subject: "user:a\r\nb", FirstSeen: now}, "en")
	if !strings.HasPrefix(body, "Subject: a  b\n") {
		t.Errorf("%q", body)
	}
	title, body = s.AnomalyNotice(context.Background(), []store.Anomaly{{Kind: "port_scan", Devid: "X2", Entity: "10.0.0.5", Severity: "medium", Observed: 900, FirstSeen: now.Add(-time.Hour)},
		{Kind: "port_scan", Devid: "X1", Entity: "10.0.0.5", Severity: "high", Observed: 120, Expected: 4, FirstSeen: now}}, "tr")
	if !strings.HasSuffix(title, ": 10.0.0.5 (PC-ALI)") || !strings.Contains(body, "Önem: Yüksek\nGözlenen / beklenen: 120 / 4\nCihazlar: X1, X2\n") {
		t.Errorf("%s\n%s", title, body)
	}
}
