package store

import (
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

func TestDeviceHealth(t *testing.T) {
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	from := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	at := func(m int) time.Time { return from.Add(time.Duration(m) * time.Minute) }
	var logs []model.Log
	add := func(dev string, m int, l model.Log) {
		l.Ts, l.ReceivedAt, l.DevID, l.Raw, l.SessionID = at(m), at(m), dev, "x", uint64(len(logs)+1)
		logs = append(logs, l)
	}
	for _, m := range []int{0, 5, 9, 40, 45, 49} { // 10-40 arası sessiz; 5 dk'lık aralar sayılmaz
		add("A", m, model.Log{Type: "traffic", Action: "accept"})
	}
	add("A", 45, model.Log{Type: "event", Subtype: "system", Level: "critical"})
	add("A", 41, model.Log{Type: "event", Subtype: "system", Action: "perf-stats", Extra: map[string]string{"cpu": "20", "mem": "50", "totalsession": "100", "sysuptime": "600"}})
	add("A", 44, model.Log{Type: "event", Subtype: "system", Action: "perf-stats", Extra: map[string]string{"cpu": "40", "mem": "52", "totalsession": "300", "sysuptime": "780"}})
	add("B", 3, model.Log{Type: "traffic", Action: "accept"})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	f := query.Filter{From: from, To: from.Add(time.Hour)}

	spans, err := r.DeviceSpans(ctx, f, query.Minute, 10*time.Minute)
	if err != nil || len(spans) != 2 {
		t.Fatalf("spans = %+v %v", spans, err)
	}
	if a := spans[0]; a.Devid != "A" || !a.First.Equal(at(0)) || !a.Last.Equal(at(50)) || len(a.Gaps) != 1 || !a.Gaps[0][0].Equal(at(10)) || !a.Gaps[0][1].Equal(at(40)) {
		t.Errorf("A = %+v", a)
	}
	if b := spans[1]; !b.Last.Equal(at(4)) || len(b.Gaps) != 0 {
		t.Errorf("B = %+v", b)
	}
	if h, err := r.DeviceSpans(ctx, f, query.Hour, time.Hour); err != nil || len(h) != 2 || !h[0].Last.Equal(at(60)) {
		t.Errorf("saatlik = %+v %v", h, err)
	}

	f.Devids = []string{"A"}
	flow, err := r.DeviceFlow(ctx, f, query.Minute, 30*time.Minute)
	if err != nil || len(flow) != 2 || flow[0].Logs != 3 || flow[1].Logs != 6 || flow[1].Errors != 1 || !flow[1].T.Equal(at(30)) {
		t.Errorf("flow = %+v %v", flow, err)
	}
	p, err := r.DevicePerf(ctx, f, 15*time.Minute)
	if err != nil || len(p) != 1 || p[0].CPU != 30 || p[0].CPUMax != 40 || p[0].Mem != 51 || p[0].Sessions != 200 || p[0].LastCPU != 40 || p[0].LastSess != 300 || p[0].Uptime != 780 || !p[0].LastAt.Equal(at(44)) {
		t.Errorf("perf = %+v %v", p, err)
	}
}
