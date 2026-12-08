package main

import (
	"testing"

	"kyr-analyzer/backend/internal/model"
)

func TestPendingStatsAccumulatesUntilSuccess(t *testing.T) {
	var p pendingStats
	d := model.Stats{Host: "h", Received: 10, Parsed: 9, ParseErrors: 1, Truncated: 2, Written: 8, Spooled: 3, SpoolReplayed: 4, Dropped: 5, UDPKernelDrops: 6}
	p.add(d) // yazım başarısız
	p.add(d) // yazım başarısız
	got := p.add(d)
	want := model.Stats{Host: "h", Received: 30, Parsed: 27, ParseErrors: 3, Truncated: 6, Written: 24, Spooled: 9, SpoolReplayed: 12, Dropped: 15, UDPKernelDrops: 18}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	p.flushed()
	if got := p.add(d); got != d {
		t.Fatalf("flush sonrası yalnızca yeni delta bekleniyordu: %+v", got)
	}
}
