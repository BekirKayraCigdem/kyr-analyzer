package main

import (
	"os"
	"path/filepath"
	"testing"

	"kyr-analyzer/backend/internal/model"
)

func TestPendingStatsAccumulatesUntilSuccess(t *testing.T) {
	var p pendingStats
	d := model.Stats{Host: "h", Received: 10, Parsed: 9, ParseErrors: 1, Truncated: 2, Written: 8, Spooled: 3, SpoolReplayed: 4, Dropped: 5, UDPKernelDrops: 6, Filtered: 7}
	p.add(d) // yazım başarısız
	p.add(d) // yazım başarısız
	got := p.add(d)
	want := model.Stats{Host: "h", Received: 30, Parsed: 27, ParseErrors: 3, Truncated: 6, Written: 24, Spooled: 9, SpoolReplayed: 12, Dropped: 15, UDPKernelDrops: 18, Filtered: 21}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	_ = p.flushed()
	if got := p.add(d); got != d {
		t.Fatalf("flush sonrası yalnızca yeni delta bekleniyordu: %+v", got)
	}
}

func TestPendingStatsPersistRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), pendingStatsFile)
	d := model.Stats{Host: "h", Received: 10, Parsed: 9, ParseErrors: 1, Truncated: 2, Written: 8, Spooled: 3, SpoolReplayed: 4, Dropped: 5, UDPKernelDrops: 6}

	p := pendingStats{path: path}
	p.add(d)
	if err := p.persist(); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v", fi.Mode().Perm())
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("tmp dosyası kaldı: %v", err)
	}

	// yeni süreç: diskteki birikim yüklenir ve ilk deltaya eklenir
	p2 := pendingStats{path: path}
	ok, err := p2.restore()
	if err != nil || !ok {
		t.Fatalf("restore ok=%v err=%v", ok, err)
	}
	got := p2.add(model.Stats{Host: "h2", Received: 1})
	if got.Received != 11 || got.Dropped != 5 || got.UDPKernelDrops != 6 || got.Host != "h2" {
		t.Fatalf("got %+v", got)
	}
	// başarılı yazımdan sonra dosya silinir
	if err := p2.flushed(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("dosya silinmedi: %v", err)
	}
	// dosya yoksa restore no-op
	p3 := pendingStats{path: path}
	if ok, err := p3.restore(); ok || err != nil {
		t.Fatalf("boş restore ok=%v err=%v", ok, err)
	}
}
