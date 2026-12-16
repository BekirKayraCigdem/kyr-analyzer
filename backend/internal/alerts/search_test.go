package alerts

import (
	"strings"
	"testing"
	"time"
)

func (h *harness) searchOnly(rules ...SearchRule) {
	h.only("none")
	h.cfg.SearchRules = rules
	h.src.countOK = true
}

var sr1 = SearchRule{ID: "aaaaaaaaaaaa", Name: "Denied SSH", Query: "action=deny&f=dstport%3A22", WindowMin: 15, Threshold: 5, Enabled: true}

func TestSearch_FiresAtThresholdAndResolves(t *testing.T) {
	h := newHarness(t)
	h.searchOnly(sr1)
	h.src.count = 4
	h.tick()
	if len(h.n.msgs) != 0 {
		t.Fatalf("below threshold fired: %q", h.n.msgs)
	}
	f := h.src.lastFilter
	if !f.To.Equal(h.now) || !f.From.Equal(h.now.Add(-15*time.Minute)) {
		t.Fatalf("window = %v..%v", f.From, f.To)
	}
	if len(f.Actions) != 1 || len(f.Fields) != 1 {
		t.Fatalf("filter = %+v", f)
	}
	h.src.count = 5
	h.tick()
	want := "🔴 FIRING · Search \"Denied SSH\": 5 logs in 15 min\naction=deny&f=dstport%3A22"
	if len(h.n.msgs) != 1 || h.n.msgs[0] != want {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	fd := h.ev.Feed()
	if len(fd.Active) != 1 || fd.Active[0].Rule != "search" || fd.Active[0].Key != "search:aaaaaaaaaaaa" {
		t.Fatalf("feed = %+v", fd)
	}
	h.src.count = 1
	h.tick()
	if len(h.n.msgs) != 2 || !strings.HasPrefix(h.n.msgs[1], "🟢 RESOLVED · Search") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	if len(h.ev.Feed().Active) != 0 {
		t.Fatal("still active")
	}
}

func TestSearch_TimeoutKeepsState(t *testing.T) {
	h := newHarness(t)
	h.searchOnly(sr1)
	h.src.count = 9
	h.tick()
	h.src.countOK = false // timeout
	h.now = h.now.Add(time.Minute)
	h.tick()
	if len(h.n.msgs) != 1 || len(h.ev.Feed().Active) != 1 {
		t.Fatalf("flapped: msgs=%q active=%d", h.n.msgs, len(h.ev.Feed().Active))
	}
}

func TestSearch_BadQuerySkippedOthersStillRun(t *testing.T) {
	h := newHarness(t)
	bad := SearchRule{ID: "bbbbbbbbbbbb", Name: "Bad", Query: "f=nosuchfield%3A1", WindowMin: 5, Threshold: 1, Enabled: true}
	h.searchOnly(bad, sr1)
	h.src.count = 7
	h.tick()
	if len(h.n.msgs) != 1 || !strings.Contains(h.n.msgs[0], "Denied SSH") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	if h.src.countCalls != 1 {
		t.Fatalf("calls = %d", h.src.countCalls)
	}
}

func TestSearch_CountErrorSkips(t *testing.T) {
	h := newHarness(t)
	h.searchOnly(sr1)
	h.src.count = 9
	h.tick()
	h.src.countErr = errTest
	h.tick()
	if len(h.n.msgs) != 1 || len(h.ev.Feed().Active) != 1 {
		t.Fatalf("state lost on error: %q", h.n.msgs)
	}
}

func TestSearch_RemovedAndDisabledDropSilently(t *testing.T) {
	for _, mode := range []string{"removed", "disabled"} {
		h := newHarness(t)
		h.searchOnly(sr1)
		h.src.count = 9
		h.tick()
		if mode == "removed" {
			h.cfg.SearchRules = nil
		} else {
			r := sr1
			r.Enabled = false
			h.cfg.SearchRules = []SearchRule{r}
		}
		h.tick()
		if len(h.n.msgs) != 1 {
			t.Fatalf("%s: resolved notification sent: %q", mode, h.n.msgs)
		}
		if len(h.ev.Feed().Active) != 0 || len(h.ev.state) != 0 {
			t.Fatalf("%s: state left: %+v", mode, h.ev.Feed())
		}
	}
}

var errTest = errString("boom")

type errString string

func (e errString) Error() string { return string(e) }
