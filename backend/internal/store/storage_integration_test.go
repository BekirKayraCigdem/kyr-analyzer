package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestStorage_Integration(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	for i := 0; i < 20; i++ {
		ts := now.Add(-time.Duration(i) * time.Minute)
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: "traffic", Subtype: "forward", Action: "accept",
			SessionID: uint64(i + 1), SrcIP: netip.MustParseAddr("10.0.0.1"), DstIP: netip.MustParseAddr("10.0.0.2"), Raw: "x"})
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO archives (partition, created_at, bytes, deleted) VALUES ('20260101', now64(3), 1000, 0), ('20260102', now64(3), 500, 0), ('20260103', now64(3), 999, 0)",
	} {
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// 20260103 silinmiş işaretlenir (daha yeni sürüm).
	if err := conn.Exec(ctx, "INSERT INTO archives (partition, created_at, bytes, deleted) VALUES ('20260103', now64(3) + 1, 0, 1)"); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	for _, st := range []model.Stats{
		{Ts: now.Add(-time.Hour), Host: "h", ArchiveFailures: 3},
		{Ts: now.Add(-2 * time.Hour), Host: "h", ArchiveFailures: 4},
		{Ts: now.Add(-25 * time.Hour), Host: "h", ArchiveFailures: 100}, // pencere dışı
		{Ts: now.Add(-30 * time.Minute), Host: "h"},                     // eski satır gibi 0
	} {
		if err := w.InsertStats(ctx, st); err != nil {
			t.Fatal(err)
		}
	}
	s, err := NewReader(conn).Storage(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.LogsRows != 20 || s.Logs == 0 || s.LogsCompressed == 0 || s.LogsUncompressed == 0 {
		t.Errorf("logs: %+v", s)
	}
	if s.Archive != 1500 || s.ArchiveCount != 2 {
		t.Errorf("archive = %d/%d, want 1500/2 (silinmiş sayılmaz)", s.Archive, s.ArchiveCount)
	}
	if s.ArchiveFailures24h != 7 {
		t.Errorf("archive_failures_24h = %d, want 7", s.ArchiveFailures24h)
	}
	if s.System == 0 || s.DiskTotal == 0 || s.DiskFree == 0 {
		t.Errorf("system/disk: %+v", s)
	}
	if s.Oldest.IsZero() || s.Newest.IsZero() || s.Newest.Before(s.Oldest) {
		t.Errorf("range: %v %v", s.Oldest, s.Newest)
	}
	// rollups ve geo grupları sıfırdan küçük olamaz (uint64); toplam kyr baytı gruplarla uyumlu.
	var used uint64
	if err := conn.QueryRow(ctx, "SELECT toUInt64(sum(bytes_on_disk)) FROM system.parts WHERE active AND database = currentDatabase()").Scan(&used); err != nil {
		t.Fatal(err)
	}
	if got := s.Logs + s.Rollups + s.Geo + s.Other; got != used {
		t.Errorf("gruplar toplamı %d != kyr toplamı %d", got, used)
	}
}
