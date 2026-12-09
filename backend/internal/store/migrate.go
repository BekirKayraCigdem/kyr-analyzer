// Package store ClickHouse bağlantısı ve şema migration'larını yönetir.
package store

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Options ClickHouse native bağlantı ayarlarıdır.
type Options struct {
	Addr, Database, User, Password string
	DialTimeout                    time.Duration       // 0 ise 5s
	Settings                       clickhouse.Settings // isteğe bağlı; her sorguya sunucu tarafı ayar olarak gider
}

// Open bağlantıyı kurar ve ping ile doğrular.
func Open(ctx context.Context, o Options) (driver.Conn, error) {
	dt := o.DialTimeout
	if dt == 0 {
		dt = 5 * time.Second
	}
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr:        []string{o.Addr},
		Auth:        clickhouse.Auth{Database: o.Database, Username: o.User, Password: o.Password},
		DialTimeout: dt,
		Settings:    o.Settings,
	})
	if err != nil {
		return nil, fmt.Errorf("clickhouse open: %w", err)
	}
	if err := conn.Ping(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("clickhouse ping: %w", err)
	}
	return conn, nil
}

// Migrate fsys içindeki *.sql dosyalarını ada göre sırayla, daha önce
// uygulanmamış olanlar için çalıştırır ve uygulanan sürümleri döndürür.
// Bir sürüm yalnızca tüm ifadeleri başarılı olduktan sonra kaydedilir; ifadeler
// IF NOT EXISTS olduğundan yarım kalan bir dosya yeniden çalıştırılabilir.
func Migrate(ctx context.Context, conn driver.Conn, fsys fs.FS) ([]string, error) {
	if err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version String,
		applied_at DateTime
	) ENGINE = MergeTree ORDER BY version`); err != nil {
		return nil, fmt.Errorf("schema_migrations: %w", err)
	}
	done, err := appliedVersions(ctx, conn)
	if err != nil {
		return nil, err
	}
	files, err := migrationFiles(fsys)
	if err != nil {
		return nil, err
	}

	applied := []string{}
	for _, f := range files {
		if done[f] {
			continue
		}
		b, err := fs.ReadFile(fsys, f)
		if err != nil {
			return applied, err
		}
		for i, stmt := range splitStatements(string(b)) {
			if err := conn.Exec(ctx, stmt); err != nil {
				return applied, fmt.Errorf("%s ifade %d: %w", f, i+1, err)
			}
		}
		if err := conn.Exec(ctx, "INSERT INTO schema_migrations (version, applied_at) VALUES (?, now())", f); err != nil {
			return applied, fmt.Errorf("%s kaydı: %w", f, err)
		}
		applied = append(applied, f)
	}
	return applied, nil
}

// appliedVersions schema_migrations'taki sürümleri okur (tablo var olmalı).
func appliedVersions(ctx context.Context, conn driver.Conn) (map[string]bool, error) {
	done := map[string]bool{}
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("sürümler okunamadı: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return nil, err
		}
		done[v] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return done, nil
}

// migrationFiles fsys içindeki *.sql adlarını sıralı döndürür.
func migrationFiles(fsys fs.FS) ([]string, error) {
	files, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// PendingMigrations fsys'teki *.sql adlarından schema_migrations'ta olmayanları
// sıralı döndürür. Salt okunurdur: schema_migrations yoksa yaratmaz, hepsini
// döndürür.
func PendingMigrations(ctx context.Context, conn driver.Conn, fsys fs.FS) ([]string, error) {
	files, err := migrationFiles(fsys)
	if err != nil {
		return nil, err
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name = 'schema_migrations'").Scan(&n); err != nil {
		return nil, fmt.Errorf("schema_migrations kontrolü: %w", err)
	}
	done := map[string]bool{}
	if n > 0 {
		if done, err = appliedVersions(ctx, conn); err != nil {
			return nil, err
		}
	}
	pending := []string{}
	for _, f := range files {
		if !done[f] {
			pending = append(pending, f)
		}
	}
	return pending, nil
}

// splitStatements içeriği ";\n" üzerinden böler; boş ve yalnızca "--" yorumu
// içeren parçaları atlar.
func splitStatements(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, chunk := range strings.Split(s+"\n", ";\n") {
		if onlyComments(chunk) {
			continue
		}
		out = append(out, strings.TrimSpace(chunk))
	}
	return out
}

func onlyComments(chunk string) bool {
	for _, l := range strings.Split(chunk, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "--") {
			return false
		}
	}
	return true
}
