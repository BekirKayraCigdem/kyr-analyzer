package store

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/migrations"
)

func TestPendingMigrations(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	got, err := PendingMigrations(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 30 || got[0] != "0001_logs.sql" || got[8] != "0009_ip_rollups.sql" || got[13] != "0014_user_prefs.sql" || got[14] != "0015_logs_codecs.sql" || got[15] != "0016_restored_partitions.sql" || got[16] != "0017_archives_deleted.sql" || got[17] != "0018_ip_projections.sql" || got[18] != "0019_archive_failures.sql" || got[19] != "0020_totp.sql" || got[20] != "0021_anomalies.sql" || got[21] != "0022_security_list.sql" {
		t.Fatalf("boş DB: %v", got)
	}
	// salt okunur: tabloyu yaratmamalı
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name = 'schema_migrations'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("schema_migrations oluşturuldu: n=%d err=%v", n, err)
	}

	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	got, err = PendingMigrations(ctx, conn, migrations.FS)
	if err != nil || len(got) != 0 {
		t.Fatalf("migrate sonrası: %v %v", got, err)
	}

	fsys := fstest.MapFS{"0016_x.sql": {Data: []byte("SELECT 1")}}
	for _, f := range []string{"0001_logs.sql", "0002_devices.sql", "0003_rollups.sql", "0004_collector_stats.sql", "0005_settings.sql", "0006_rollups_v2.sql", "0007_threats_dstip.sql", "0008_filtered_counter.sql", "0009_ip_rollups.sql", "0010_management.sql", "0011_drop_talkers.sql", "0012_device_tombstone.sql", "0013_geoip.sql", "0014_user_prefs.sql", "0015_logs_codecs.sql"} {
		fsys[f] = &fstest.MapFile{}
	}
	got, err = PendingMigrations(ctx, conn, fsys)
	if err != nil || len(got) != 1 || got[0] != "0016_x.sql" {
		t.Fatalf("yeni dosya: %v %v", got, err)
	}
}

func TestSystem_Empty(t *testing.T) {
	conn, ctx := migrated(t)
	si, err := NewReader(conn).System(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if si.DaysLeft != -1 || si.DailyGrowth != 0 || !si.OldestLog.IsZero() || si.CollectorAlive || !si.CollectorLast.IsZero() {
		t.Fatalf("%+v", si)
	}
	if si.DiskTotal == 0 || si.Ratio != 0 || si.Last1h != (Counters{}) || si.Last24h != (Counters{}) {
		t.Fatalf("%+v", si)
	}
}

func TestSystem_WithData(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	oldest := now.Add(-3 * 24 * time.Hour).Truncate(time.Second)
	w := NewWriter(conn)
	mk := func(ts time.Time) model.Log {
		return model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: "traffic", Raw: "devid=FGTA x=" + ts.String()}
	}
	logs := []model.Log{mk(oldest), mk(now.Add(-2 * 24 * time.Hour)), mk(now.Add(-time.Minute))}
	if err := w.InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	for _, s := range []model.Stats{
		{Ts: now.Add(-30 * time.Second), Host: "h", Received: 10, Parsed: 9, Written: 9, Dropped: 1, Filtered: 3, Rejected: 2},
		{Ts: now.Add(-2 * time.Hour), Host: "h", Received: 5, Parsed: 5, Written: 5, UDPKernelDrops: 2, Filtered: 4, Rejected: 5},
	} {
		if err := w.InsertStats(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	si, err := NewReader(conn).System(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if !si.CollectorAlive || !si.CollectorLast.Equal(now.Add(-30*time.Second)) {
		t.Fatalf("collector: %+v", si)
	}
	if si.Last1h.Received != 10 || si.Last1h.Dropped != 1 || si.Last1h.UDPKernelDrops != 0 {
		t.Fatalf("Last1h %+v", si.Last1h)
	}
	if si.Last1h.Filtered != 3 || si.Last24h.Filtered != 7 {
		t.Fatalf("filtered: 1h=%d 24h=%d", si.Last1h.Filtered, si.Last24h.Filtered)
	}
	if si.Last1h.Rejected != 2 || si.Last24h.Rejected != 7 {
		t.Fatalf("rejected: 1h=%d 24h=%d", si.Last1h.Rejected, si.Last24h.Rejected)
	}
	if si.Last24h.Received != 15 || si.Last24h.Parsed != 14 || si.Last24h.Written != 14 || si.Last24h.UDPKernelDrops != 2 {
		t.Fatalf("Last24h %+v", si.Last24h)
	}
	var logsT *TableSize
	for i := range si.Tables {
		if si.Tables[i].Name == "logs" {
			logsT = &si.Tables[i]
		}
		if i > 0 && si.Tables[i].OnDisk > si.Tables[i-1].OnDisk {
			t.Fatalf("OnDisk azalan değil: %+v", si.Tables)
		}
	}
	if logsT == nil || logsT.Rows != 3 || logsT.Compressed == 0 {
		t.Fatalf("tables %+v", si.Tables)
	}
	if si.Ratio <= 0 {
		t.Fatalf("ratio %v", si.Ratio)
	}
	if !si.OldestLog.Equal(oldest) {
		t.Fatalf("oldest %v want %v", si.OldestLog, oldest)
	}
	// 2 ve 3 gün önceki partition'lar sayılır, bugünküne bakılmaz.
	if si.DailyGrowth == 0 || si.DaysLeft <= 0 {
		t.Fatalf("growth %d daysleft %v", si.DailyGrowth, si.DaysLeft)
	}
}

func TestSystem_GrowthExcludesToday(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC()
	ts := now.Add(-time.Second)
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{{Ts: ts, ReceivedAt: ts, DevID: "A", Type: "traffic", Raw: "x"}}); err != nil {
		t.Fatal(err)
	}
	// now bugünün sonuna sabitlenir: ts'nin günü "bugün"
	si, err := NewReader(conn).System(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if si.DailyGrowth != 0 || si.DaysLeft != -1 {
		t.Fatalf("bugün sayıldı: %+v", si)
	}
}

func TestSystem_DiskCapAndTotal(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	si, err := r.System(ctx, time.Now())
	if err != nil || si.DiskCap != 0 {
		t.Fatalf("ayar yokken cap: %+v %v", si, err)
	}
	if err := conn.Exec(ctx, "INSERT INTO settings (key, value, updated_at) VALUES ('retention.disk_cap_gb', '7', now64(3))"); err != nil {
		t.Fatal(err)
	}
	if si, err = r.System(ctx, time.Now()); err != nil || si.DiskCap != 7_000_000_000 {
		t.Fatalf("cap: %+v %v", si, err)
	}
	total, err := r.DiskTotal(ctx)
	if err != nil || total != si.DiskTotal || total == 0 {
		t.Fatalf("DiskTotal %d vs %d %v", total, si.DiskTotal, err)
	}
}
