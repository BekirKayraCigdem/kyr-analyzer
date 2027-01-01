package store

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// DirUser dizindeki (AD) bir kullanıcıdır; Account küçük harf sAMAccountName'dir.
type DirUser struct {
	Account, Name, Mail, Department, Title string
	Disabled                               bool
}

// DirHost bir yerel adresin bilgisayar adıdır. Source: ad | dns | log.
type DirHost struct{ IP, Name, OS, Source string }

// DirectoryStore dir_users ve dir_hosts tablolarını okur ve yazar.
type DirectoryStore struct{ conn driver.Conn }

// NewDirectoryStore yazma yetkili bağlantıdan depo üretir.
func NewDirectoryStore(conn driver.Conn) *DirectoryStore { return &DirectoryStore{conn} }

// Users son eşitlemenin kullanıcılarını ve zamanını verir.
func (s *DirectoryStore) Users(ctx context.Context) ([]DirUser, time.Time, error) {
	rows, err := s.conn.Query(ctx, "SELECT account, name, mail, department, title, disabled, synced_at FROM dir_users FINAL WHERE synced_at = (SELECT max(synced_at) FROM dir_users) ORDER BY account")
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("dizin kullanıcıları: %w", err)
	}
	defer rows.Close()
	var out []DirUser
	var at time.Time
	for rows.Next() {
		var u DirUser
		var off uint8
		if err := rows.Scan(&u.Account, &u.Name, &u.Mail, &u.Department, &u.Title, &off, &at); err != nil {
			return nil, at, err
		}
		u.Disabled = off == 1
		out = append(out, u)
	}
	return out, at.UTC(), rows.Err()
}

// PutUsers tam kullanıcı listesini yazar ve önceki kopyaları siler. Tek toplu yazım bölünmez:
// okuyan ya eskiyi ya yeniyi görür.
func (s *DirectoryStore) PutUsers(ctx context.Context, list []DirUser, at time.Time) error {
	at = at.UTC().Truncate(time.Millisecond)
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO dir_users (account, name, mail, department, title, disabled, synced_at)")
	if err != nil {
		return fmt.Errorf("dizin yazma: %w", err)
	}
	for _, u := range list {
		off := uint8(0)
		if u.Disabled {
			off = 1
		}
		if err := b.Append(u.Account, u.Name, u.Mail, u.Department, u.Title, off, at); err != nil {
			_ = b.Abort()
			return err
		}
	}
	if err := b.Send(); err != nil {
		return err
	}
	return s.conn.Exec(asyncMutations(ctx), "DELETE FROM dir_users WHERE synced_at < fromUnixTimestamp64Milli(?, 'UTC')", at.UnixMilli())
}

// Hosts bilinen adres adlarını verir.
func (s *DirectoryStore) Hosts(ctx context.Context) ([]DirHost, error) {
	rows, err := s.conn.Query(ctx, "SELECT ip, name, os, source FROM dir_hosts FINAL WHERE updated_at >= now() - INTERVAL 30 DAY ORDER BY ip LIMIT 100000")
	if err != nil {
		return nil, fmt.Errorf("dizin bilgisayarları: %w", err)
	}
	defer rows.Close()
	var out []DirHost
	for rows.Next() {
		var h DirHost
		if err := rows.Scan(&h.IP, &h.Name, &h.OS, &h.Source); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// LogHosts [from, to) arasında güvenlik duvarının yerel adresler için bildirdiği en son cihaz adlarıdır. Kısa sürede
// üçten çok ad taşıyan adres (NAT, paylaşımlı kablosuz) atlanır. FortiGate adı trafik kaydında, Palo Alto DHCP ve
// GlobalProtect kaydında verir; VPN'de ad tünel adresine aittir.
func (r *Reader) LogHosts(ctx context.Context, from, to time.Time) ([]DirHost, error) {
	rows, err := r.conn.Query(ctx, "SELECT "+ipText("srcip")+", argMax(n, ts), argMax(extra['osname'], ts) FROM (SELECT if(type = 'event' AND action = 'tunnel-up', toIPv6OrDefault(extra['tunnelip']), logs.srcip) AS srcip, ts, extra, extra['srcname'] AS n FROM logs WHERE (type IN ('traffic', 'utm') OR type = 'event' AND action IN ('lease-start', 'lease-renew', 'tunnel-up')) AND "+tsRange+
		" AND "+privateIP("srcip")+") WHERE n != '' AND length(n) <= 64 AND toIPv6OrNull(n) IS NULL GROUP BY srcip HAVING uniqExact(n) <= 3 ORDER BY srcip LIMIT 20000 SETTINGS max_threads = 2", from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("log cihaz adları: %w", err)
	}
	defer rows.Close()
	var out []DirHost
	for rows.Next() {
		h := DirHost{Source: "log"}
		if err := rows.Scan(&h.IP, &h.Name, &h.OS); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// PutHosts adres adlarını yazar (aynı adresin yeni adı eskisinin yerine geçer).
func (s *DirectoryStore) PutHosts(ctx context.Context, list []DirHost, at time.Time) error {
	if len(list) == 0 {
		return nil
	}
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO dir_hosts (ip, name, os, source, updated_at)")
	if err != nil {
		return fmt.Errorf("dizin yazma: %w", err)
	}
	for _, h := range list {
		if err := b.Append(h.IP, h.Name, h.OS, h.Source, at.UTC()); err != nil {
			_ = b.Abort()
			return err
		}
	}
	return b.Send()
}
