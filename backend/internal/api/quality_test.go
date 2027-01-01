package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) RuleStats(_ context.Context, from time.Time, devids []string) ([]store.RuleStat, error) {
	return []store.RuleStat{{Kind: anomaly.PortScan, Total: uint64(4 + len(devids)), FalseAlarm: 3, TopEntity: "10.0.0.9", TopCount: 3, Last: from}}, nil
}

func TestAnomalyQuality(t *testing.T) {
	e := newEnv(t)
	if w := e.do("GET", "/api/anomalies/quality", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz: %d", w.Code)
	}
	w := e.do("GET", "/api/anomalies/quality?devid=FG1", "", "", e.login(t))
	b := w.Body.String()
	if w.Code != 200 || !strings.Contains(b, `"kind":"port_scan","verdict":"noisy","total":5`) || !strings.Contains(b, `"verdict":"quiet","total":0`) || !strings.Contains(b, `"days":30`) {
		t.Errorf("%d %s", w.Code, b)
	}
}
