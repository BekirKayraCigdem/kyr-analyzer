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
// active) döndürür. İkisinde de yoksa found=false. Mezar taşlı (silinmiş) kayıtta
// yalnız silmeden sonra ilk kez görülen devices kaydı (auto yeniden kaydolma) sayılır.
func (d *DeviceAdmin) Get(ctx context.Context, devid string) (DeviceMeta, bool, error) {
	var m DeviceMeta
	var ip netip.Addr
	var deleted uint8
	var tomb time.Time
	err := d.conn.QueryRow(ctx,
		`SELECT devid, source_ip, devname, note, toString(status), toString(origin), deleted, updated_at FROM device_meta FINAL WHERE devid = ? LIMIT 1`, devid).
		Scan(&m.DevID, &ip, &m.DevName, &m.Note, &m.Status, &m.Origin, &deleted, &tomb)
	switch {
	case err == nil && deleted == 0:
		m.SourceIP = fromV6(ip)
		return m, true, nil
	case err == nil:
		m = DeviceMeta{}
	case !errors.Is(err, sql.ErrNoRows):
		return DeviceMeta{}, false, fmt.Errorf("device_meta okuma: %w", err)
	default:
		tomb = time.Unix(0, 0).UTC()
	}
	err = d.conn.QueryRow(ctx, `SELECT devid, source_ip FROM devices FINAL WHERE devid = ? AND first_seen > ? LIMIT 1`, devid, tomb).Scan(&m.DevID, &ip)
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
		`INSERT INTO device_meta (devid, source_ip, devname, note, status, origin, deleted, updated_at) VALUES (?, ?, ?, ?, ?, ?, 0, ?)`,
		m.DevID, toV6(m.SourceIP), m.DevName, m.Note, m.Status, m.Origin, d.next())
	if err != nil {
		return fmt.Errorf("device_meta yazma: %w", err)
	}
	return nil
}

// asyncMutations hafif DELETE'i beklemeden döndürür (arka planda uygulanır).
func asyncMutations(ctx context.Context) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{"lightweight_deletes_sync": 0, "mutations_sync": 0}))
}

// Delete cihaz kaydını siler: önce device_meta'ya mezar taşı (deleted=1) yazar, sonra
// devices satırını hafif DELETE ile siler (asenkron). Mezar taşı, silme ile collector'ın
// kayıt defteri yenilemesi arasındaki pencerede yeniden yazılan devices satırının
// (eski first_seen) cihazı geri getirmesini engeller.
func (d *DeviceAdmin) Delete(ctx context.Context, devid string) error {
	if err := d.conn.Exec(ctx,
		`INSERT INTO device_meta (devid, source_ip, devname, note, status, origin, deleted, updated_at) VALUES (?, ?, '', '', 'active', 'auto', 1, ?)`,
		devid, netip.IPv6Unspecified(), d.next()); err != nil {
		return fmt.Errorf("device_meta mezar taşı: %w", err)
	}
	if err := d.conn.Exec(asyncMutations(ctx), "DELETE FROM devices WHERE devid = ?", devid); err != nil {
		return fmt.Errorf("devices silme: %w", err)
	}
	return nil
}

// purgeTables devid'e göre temizlenen veri tablolarıdır (sabit; SQL'e gömülür).
var purgeTables = []string{"logs", "events_1m", "events_1h", "apps_1h", "countries_1h", "threats_1h", "ips_1h", "ips_1d", "web_1h", "threat_users_1h", "policies_1d", "policy_marks", "config_changes", "exposed_1d", "logins_1h", "uploads_1d", "posture_1d", "outside_1d"}

// Purge cihazın log ve özet verisini hafif DELETE ile siler (§7.1; asenkron). Hafif
// DELETE yalnız _row_exists maskesini yazar; klasik ALTER ... DELETE her parçanın tüm
// sütunlarını yeniden yazar ve tablo boyu kadar boş disk ister. ips_1h/ips_1d'deki
// p_ip projeksiyonu lightweight_mutation_projection_mode='rebuild' ile hafif DELETE'e
// izin verir (0018); diğer hedeflerde projeksiyon yoktur. "ip:" kayıtları yalnız devid'siz
// logs satırlarını source_ip ile siler.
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
		if err := d.conn.Exec(ctx, "DELETE FROM logs WHERE source_ip = toIPv6(?) AND devid = ''", toV6(ip).String()); err != nil {
			return fmt.Errorf("logs temizleme: %w", err)
		}
		return nil
	}
	for _, t := range purgeTables {
		if err := d.conn.Exec(ctx, "DELETE FROM "+t+" WHERE devid = ?", devid); err != nil {
			return fmt.Errorf("%s temizleme: %w", t, err)
		}
	}
	return nil
}

// maxUnknownSenders listede döndürülen en çok kayıtsız gönderici sayısıdır.
const maxUnknownSenders = 500

// UnknownSenders son 30 günün kayıtsız göndericilerini günler üzerinden toplayıp
// son görülmeye göre azalan sırada (en çok 500) döndürür. unknown_senders reddedilme
// geçmişidir; sonradan kaydedilen gönderici (ve silinen cihazın silmeden önceki geçmişi)
// listelenmez. Sınır, süzmeden sonra uygulanır.
func (r *Reader) UnknownSenders(ctx context.Context) ([]model.UnknownSender, error) {
	reg, err := loadRegistry(ctx, r.conn)
	if err != nil {
		return nil, err
	}
	const q = `SELECT max(day), source_ip, devid, anyLast(devname), sum(cnt), min(first_seen), max(last_seen), anyLast(sample)
FROM unknown_senders WHERE day >= today() - 30
GROUP BY source_ip, devid
ORDER BY max(last_seen) DESC, source_ip, devid`
	rows, err := r.conn.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("kayıtsız göndericiler: %w", err)
	}
	defer rows.Close()
	var out []model.UnknownSender
	for len(out) < maxUnknownSenders && rows.Next() {
		var u model.UnknownSender
		var ip netip.Addr
		if err := rows.Scan(&u.Day, &ip, &u.DevID, &u.DevName, &u.Count, &u.FirstSeen, &u.LastSeen, &u.Sample); err != nil {
			return nil, fmt.Errorf("kayıtsız gönderici tarama: %w", err)
		}
		u.SourceIP = fromV6(ip)
		if resolvedSender(reg, u) {
			continue
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// resolvedSender göndericinin artık kayıtlı (etkin) olduğunu ya da kaydının silmeden
// önceki geçmiş olduğunu söyler. Engelli gönderici listede kalır.
func resolvedSender(reg *model.DeviceRegistry, u model.UnknownSender) bool {
	id := u.DevID
	if id != "" {
		if _, ok := reg.Active[id]; ok {
			return true
		}
		if _, blocked := reg.Blocked[id]; !blocked && reg.ActiveByIP(u.SourceIP) {
			return true
		}
	} else {
		id = "ip:" + u.SourceIP.String()
		if _, blocked := reg.BlockedIPs[u.SourceIP]; blocked {
			return false
		}
		if _, ok := reg.ActiveIPs[u.SourceIP]; ok {
			return true
		}
	}
	return reg.Tombstoned(id, u.LastSeen)
}
