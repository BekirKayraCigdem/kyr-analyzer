package ingest

import "testing"

func TestCounters_RejectedSnapshotDelta(t *testing.T) {
	var c Counters
	c.Rejected.Add(5)
	prev := c.Snapshot()
	if prev.Rejected != 5 {
		t.Fatalf("Snapshot.Rejected = %d", prev.Rejected)
	}
	c.Rejected.Add(3)
	if d := c.Delta(prev); d.Rejected != 3 {
		t.Fatalf("Delta.Rejected = %d", d.Rejected)
	}
}
