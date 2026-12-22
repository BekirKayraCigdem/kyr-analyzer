package store

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Ban engellenen bir adres (ya da ağ) kaydıdır. ExpiresAt sıfırsa kalıcı, ReleasedAt sıfırsa kaldırılmamıştır.
type Ban struct {
	ID, IP, Scope, Source, Kind, Severity, Devid, Note, CreatedBy, ReleasedBy string
	Level                                                                     uint8
	CreatedAt, ExpiresAt, ReleasedAt                                          time.Time
}

// Active ban'ın now anında geçerli olup olmadığıdır.
func (b Ban) Active(now time.Time) bool {
	return b.ReleasedAt.IsZero() && (b.ExpiresAt.IsZero() || b.ExpiresAt.After(now))
}

// End ban'ın bittiği andır (sürüyorsa sıfır).
func (b Ban) End(now time.Time) time.Time {
	switch {
	case !b.ReleasedAt.IsZero():
		return b.ReleasedAt
	case !b.ExpiresAt.IsZero() && !b.ExpiresAt.After(now):
		return b.ExpiresAt
	}
	return time.Time{}
}

// BanStore bans tablosunu okur ve yazar.
type BanStore struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewBanStore yazma yetkili bağlantıdan depo üretir.
func NewBanStore(conn driver.Conn) *BanStore { return &BanStore{conn: conn} }

func zeroEpoch(t time.Time) time.Time {
	if t.UnixMilli() == 0 {
		return time.Time{}
	}
	return t.UTC()
}

func epoch(t time.Time) time.Time {
	if t.IsZero() {
		return time.UnixMilli(0).UTC()
	}
	return t
}

// List etkin kayıtların tümünü ve since'ten beri açılan ya da biten geçmişi verir (yeniden eskiye).
func (s *BanStore) List(ctx context.Context, since time.Time) ([]Ban, error) {
	rows, err := s.conn.Query(ctx, `SELECT id, ip, scope, source, kind, severity, devid, note, created_by, released_by, level, created_at, expires_at, released_at FROM bans FINAL
		WHERE created_at >= fromUnixTimestamp64Milli(?, 'UTC') OR (released_at = toDateTime64(0, 3, 'UTC') AND (expires_at = toDateTime64(0, 3, 'UTC') OR expires_at >= fromUnixTimestamp64Milli(?, 'UTC')))
			OR released_at >= fromUnixTimestamp64Milli(?, 'UTC') ORDER BY created_at DESC, id LIMIT 100000`, since.UnixMilli(), since.UnixMilli(), since.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("ban listesi: %w", err)
	}
	defer rows.Close()
	out := []Ban{}
	for rows.Next() {
		var b Ban
		if err := rows.Scan(&b.ID, &b.IP, &b.Scope, &b.Source, &b.Kind, &b.Severity, &b.Devid, &b.Note, &b.CreatedBy, &b.ReleasedBy, &b.Level, &b.CreatedAt, &b.ExpiresAt, &b.ReleasedAt); err != nil {
			return nil, fmt.Errorf("ban tarama: %w", err)
		}
		b.CreatedAt, b.ExpiresAt, b.ReleasedAt = b.CreatedAt.UTC(), zeroEpoch(b.ExpiresAt), zeroEpoch(b.ReleasedAt)
		out = append(out, b)
	}
	return out, rows.Err()
}

// Put kayıtları yazar.
func (s *BanStore) Put(ctx context.Context, list ...Ban) error {
	if len(list) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO bans (id, ip, scope, source, kind, severity, devid, note, level, created_by, created_at, expires_at, released_by, released_at, updated_at)")
	if err != nil {
		return fmt.Errorf("ban yazma: %w", err)
	}
	for _, x := range list {
		if err := b.Append(x.ID, x.IP, x.Scope, x.Source, x.Kind, x.Severity, x.Devid, x.Note, x.Level, x.CreatedBy, x.CreatedAt, epoch(x.ExpiresAt), x.ReleasedBy, epoch(x.ReleasedAt), t); err != nil {
			_ = b.Abort()
			return fmt.Errorf("ban satırı: %w", err)
		}
	}
	return b.Send()
}

func addrTexts(ips []string) []string {
	out := make([]string, 0, len(ips))
	for _, s := range ips {
		if a, err := netip.ParseAddr(s); err == nil {
			out = append(out, toV6(a).String())
		}
	}
	return out
}

// Contacted verilen dış adreslerden, from'dan beri yerel cihazların izinli trafikle eriştiklerini verir.
// Böyle bir adresin "taraması" çoğu zaman geç kalan yanıt paketidir (CDN, DNS).
func (r *Reader) Contacted(ctx context.Context, ips []string, from time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	in := addrTexts(ips)
	if len(in) == 0 {
		return out, nil
	}
	rows, err := r.conn.Query(ctx, "SELECT DISTINCT "+ipText("ip")+" FROM ips_1h WHERE side = 'dst' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND action NOT IN "+blockedActions+
		" AND action != '' AND ip IN (SELECT toIPv6(arrayJoin(?)))", from.UnixMilli(), in)
	if err != nil {
		return nil, fmt.Errorf("erişilen adresler: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// AdminSources from'dan beri başarılı yönetici girişi yapılan yerel adreslerdir.
func (r *Reader) AdminSources(ctx context.Context, from time.Time) ([]string, error) {
	return r.texts(ctx, "yönetici adresleri", "SELECT DISTINCT "+loginSource+" AS s FROM logs WHERE type = 'event' AND subtype = 'system' AND action = 'login' AND extra['status'] = 'success' AND ts >= fromUnixTimestamp64Milli(?, 'UTC') AND "+
		privateIP("srcip")+" LIMIT 1000", from.UnixMilli())
}

// LocalSources from'dan beri kaynak olarak görülen yerel adreslerdir (en etkin önce).
func (r *Reader) LocalSources(ctx context.Context, from time.Time, limit int) ([]string, error) {
	return r.texts(ctx, "yerel adresler", "SELECT "+ipText("ip")+" AS s FROM ips_1h WHERE side = 'src' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND "+privateIP("ip")+
		" GROUP BY ip ORDER BY sum(cnt) DESC LIMIT ?", from.UnixMilli(), limit)
}

func (r *Reader) texts(ctx context.Context, what, sql string, args ...any) ([]string, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
