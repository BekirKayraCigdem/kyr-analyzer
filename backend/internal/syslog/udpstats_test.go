package syslog

import "testing"

func TestUDPDrops(t *testing.T) {
	got, err := UDPDrops("testdata/procnet", 5514)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("drops = %d, want 7", got)
	}
}

func TestUDPDrops_Missing(t *testing.T) {
	got, err := UDPDrops("testdata/nonexistent", 5514)
	if err != nil || got != 0 {
		t.Fatalf("got %d, %v", got, err)
	}
}
