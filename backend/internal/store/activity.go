package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// PortRow engellenen bağlantıların bir hedef portudur.
type PortRow struct {
	Port         uint16
	Service, Top string // Top: en çok deneyen kaynak adres
	Count        uint64
	Sources      uint64
}

// DeniedPorts engellenen trafiğin en çok hedeflediği portlardır (ham loglardan).
func (r *Reader) DeniedPorts(ctx context.Context, f query.Filter, limit int) ([]PortRow, error) {
	f.Types, f.Actions = []string{"traffic"}, nil
	w, args, err := buildWhere(f, query.Raw, true)
	if err != nil {
		return nil, err
	}
	// Port taramaları on binlerce portu doldurur; kaynaklar hepsi için tutulursa bellek sınırı aşılır. Önce portlar seçilir.
	w = "FROM logs WHERE " + w + " AND action IN " + blockedActions + " AND dstport != 0"
	args = append(slices.Concat(args, args), limit)
	rows, err := r.conn.Query(ctx, "SELECT dstport, toString(topK(1)(service)[1]), "+ipText("topK(1)(srcip)[1]")+", count() AS n, uniqExact(srcip) "+w+
		" AND dstport IN (SELECT dstport "+w+" GROUP BY dstport ORDER BY count() DESC, dstport LIMIT ?) GROUP BY dstport ORDER BY n DESC, dstport", args...)
	if err != nil {
		return nil, fmt.Errorf("engellenen portlar: %w", err)
	}
	defer rows.Close()
	var out []PortRow
	for rows.Next() {
		var x PortRow
		if err := rows.Scan(&x.Port, &x.Service, &x.Top, &x.Count, &x.Sources); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// AdminRow yönetici etkinliğinin özetidir. Kind: login | login_failed | config.
type AdminRow struct {
	User, Source, Kind, Path, Devid string
	Count                           uint64
	Last                            time.Time
}

// AdminActivity güvenlik duvarındaki yönetici girişleri ve ayar değişiklikleridir (yeniden eskiye).
func (r *Reader) AdminActivity(ctx context.Context, f query.Filter, limit int) ([]AdminRow, error) {
	w, args, err := buildWhere(query.Filter{From: f.From, To: f.To, Devids: f.Devids, VDs: f.VDs}, query.Raw, true)
	if err != nil {
		return nil, err
	}
	rows, err := r.conn.Query(ctx, "SELECT devid, toString(user) AS u, "+loginSource+" AS s, multiIf(extra['cfgpath'] != '', 'config', extra['status'] = 'success', 'login', 'login_failed') AS k, extra['cfgpath'] AS p, count(), max(ts) AS l "+
		"FROM logs WHERE "+w+" AND type = 'event' AND subtype = 'system' AND (extra['cfgpath'] != '' OR (action = 'login' AND extra['status'] IN ('success', 'failed'))) "+
		"GROUP BY devid, u, s, k, p ORDER BY l DESC, u, p LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("yönetici etkinliği: %w", err)
	}
	defer rows.Close()
	var out []AdminRow
	for rows.Next() {
		var x AdminRow
		if err := rows.Scan(&x.Devid, &x.User, &x.Source, &x.Kind, &x.Path, &x.Count, &x.Last); err != nil {
			return nil, err
		}
		x.Last = x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}
