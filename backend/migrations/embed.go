// Package migrations ClickHouse şema dosyalarını binary içine gömer.
package migrations

import "embed"

// FS sıralı *.sql migration dosyalarını içerir.
//
//go:embed *.sql
var FS embed.FS
