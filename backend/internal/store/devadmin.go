package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/model"
)

// DeviceMeta device_meta satırıdır. Status: active|blocked, Origin: auto|manual.
type DeviceMeta struct {
	DevID, DevName, Note string
	SourceIP             netip.Addr
	Status, Origin       string
}

// DeviceAdmin cihaz yönetimi yazımlarını yazıcı bağlantıyla yapar.
type DeviceAdmin struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewDeviceAdmin bağlantıdan DeviceAdmin üretir.
func NewDeviceAdmin(conn driver.Conn) *DeviceAdmin { return &DeviceAdmin{conn: conn} }

// next kesin artan updated_at üretir (ReplacingMergeTree eşit sürümde belirsiz seçer).
func (d *DeviceAdmin) next() time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(d.last) {
		t = d.last.Add(time.Millisecond)
	}
	d.last = t
	return t
}

// Get device_meta kaydını döndürür; yoksa devices'taki kaydı (origin auto, status
// active) döndürür. İkisinde de yoksa found=false.
func (d *DeviceAdmin) Get(ctx context.Context, devid string) (DeviceMeta, bool, error) {
	var m DeviceMeta
	var ip netip.Addr
	err := d.conn.QueryRow(ctx,
		`SELECT devid, source_ip, devname, note, toString(status), toString(origin) FROM device_meta FINAL WHERE devid = ? LIMIT 1`, devid).
		Scan(&m.DevID, &ip, &m.DevName, &m.Note, &m.Status, &m.Origin)
	switch {
	case err == nil:
		m.SourceIP = fromV6(ip)
		return m, true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return DeviceMeta{}, false, fmt.Errorf("device_meta okuma: %w", err)
	}
	err = d.conn.QueryRow(ctx, `SELECT devid, source_ip FROM devices FINAL WHERE devid = ? LIMIT 1`, devid).Scan(&m.DevID, &ip)
	switch {
	case err == nil:
		m.SourceIP, m.Status, m.Origin = fromV6(ip), "active", "auto"
		return m, true, nil
	case errors.Is(err, sql.ErrNoRows):
		return DeviceMeta{}, false, nil
	}
	return DeviceMeta{}, false, fmt.Errorf("devices okuma: %w", err)
}

// Put device_meta'ya yeni bir sürüm yazar (son yazım kazanır).
func (d *DeviceAdmin) Put(ctx context.Context, m DeviceMeta) error {
	err := d.conn.Exec(ctx,
		`INSERT INTO device_meta (devid, source_ip, devname, note, status, origin, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.DevID, toV6(m.SourceIP), m.DevName, m.Note, m.Status, m.Origin, d.next())
	if err != nil {
		return fmt.Errorf("device_meta yazma: %w", err)
	}
	return nil
}

func asyncMutations(ctx context.Context) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{"mutations_sync": 0}))
}

// Delete cihazı kayıt tablolarından (devices, device_meta) siler; asenkron mutasyondur.
func (d *DeviceAdmin) Delete(ctx context.Context, devid string) error {
	ctx = asyncMutations(ctx)
	for _, t := range []string{"devices", "device_meta"} {
		if err := d.conn.Exec(ctx, "ALTER TABLE "+t+" DELETE WHERE devid = ?", devid); err != nil {
			return fmt.Errorf("%s silme: %w", t, err)
		}
	}
	return nil
}

// purgeTables devid'e göre temizlenen veri tablolarıdır (sabit; SQL'e gömülür).
var purgeTables = []string{"logs", "events_1m", "events_1h", "apps_1h", "countries_1h", "threats_1h", "ips_1h", "ips_1d"}

// Purge cihazın log ve özet verisini siler (asenkron mutasyon). "ip:" kayıtları
// yalnız devid'siz logs satırlarını source_ip ile siler.
func (d *DeviceAdmin) Purge(ctx context.Context, devid string, sourceIP netip.Addr) error {
	if devid == "" {
		return errors.New("temizleme: boş cihaz kimliği")
	}
	ctx = asyncMutations(ctx)
	if suffix, ok := strings.CutPrefix(devid, "ip:"); ok {
		ip, err := netip.ParseAddr(suffix)
		if err != nil {
			return fmt.Errorf("temizleme: geçersiz ip kaydı %q", devid)
		}
		ip = ip.WithZone("").Unmap()
		if ip.IsUnspecified() || !sourceIP.IsValid() || ip != sourceIP.WithZone("").Unmap() {
			return fmt.Errorf("temizleme: %q ile kaynak IP %v uyuşmuyor", devid, sourceIP)
		}
		if err := d.conn.Exec(ctx, "ALTER TABLE logs DELETE WHERE source_ip = toIPv6(?) AND devid = ''", toV6(ip).String()); err != nil {
			return fmt.Errorf("logs temizleme: %w", err)
		}
		return nil
	}
	for _, t := range purgeTables {
		if err := d.conn.Exec(ctx, "ALTER TABLE "+t+" DELETE WHERE devid = ?", devid); err != nil {
			return fmt.Errorf("%s temizleme: %w", t, err)
		}
	}
	return nil
}

// UnknownSenders son 30 günün kayıtsız göndericilerini günler üzerinden toplayıp
// son görülmeye göre azalan sırada (en çok 500) döndürür.
func (r *Reader) UnknownSenders(ctx context.Context) ([]model.UnknownSender, error) {
	const q = `SELECT max(day), source_ip, devid, anyLast(devname), sum(cnt), min(first_seen), max(last_seen), anyLast(sample)
FROM unknown_senders WHERE day >= today() - 30
GROUP BY source_ip, devid
ORDER BY max(last_seen) DESC, source_ip, devid LIMIT 500`
	rows, err := r.conn.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("kayıtsız göndericiler: %w", err)
	}
	defer rows.Close()
	var out []model.UnknownSender
	for rows.Next() {
		var u model.UnknownSender
		var ip netip.Addr
		if err := rows.Scan(&u.Day, &ip, &u.DevID, &u.DevName, &u.Count, &u.FirstSeen, &u.LastSeen, &u.Sample); err != nil {
			return nil, fmt.Errorf("kayıtsız gönderici tarama: %w", err)
		}
		u.SourceIP = fromV6(ip)
		out = append(out, u)
	}
	return out, rows.Err()
}
