package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Policy bir güvenlik duvarı kuralının kullanımıdır (policies_1d). First/Last özetin tamamından, ötekiler
// istenen dönemden gelir. Key kuralın kimliğidir (migration 0034); Palo Alto'da ID sıfırdır.
type Policy struct {
	Devid, VD, Key, Name          string
	ID                            uint32
	First, Last                   time.Time
	Sessions, Blocked, Sent, Rcvd uint64
	Days                          uint64 // trafik görülen gün sayısı
	Srcs, Dsts, Ports             uint64 // farklı kaynak, hedef ve hedef port (yaklaşık)
	Services, SrcIfs, DstIfs      []string
}

// Policies loglarda görülen bütün kuralları verir; from kullanım döneminin başıdır.
func (r *Reader) Policies(ctx context.Context, from, now time.Time, devids []string) ([]Policy, error) {
	where, args := "day <= toDate(fromUnixTimestamp64Milli(?, 'UTC'))", []any{now.UnixMilli()}
	if len(devids) > 0 {
		where, args = where+" AND devid IN (?)", append(args, devids)
	}
	type key struct{ dev, vd, k string }
	at := map[key]int{}
	var out []Policy
	rows, err := r.conn.Query(ctx, "SELECT devid, vd, pkey, anyLast(pid), argMaxMerge(name), min(first), max(last) FROM policies_1d WHERE "+where+" GROUP BY devid, vd, pkey ORDER BY devid, vd, pkey", args...)
	if err != nil {
		return nil, fmt.Errorf("kurallar: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p Policy
		if err := rows.Scan(&p.Devid, &p.VD, &p.Key, &p.ID, &p.Name, &p.First, &p.Last); err != nil {
			return nil, fmt.Errorf("kural tarama: %w", err)
		}
		p.First, p.Last = p.First.UTC(), p.Last.UTC()
		at[key{p.Devid, p.VD, p.Key}] = len(out)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Farklı adres sayaçları büyüktür; yalnız dönemin günleri okunur.
	use, err := r.conn.Query(ctx, "SELECT devid, vd, pkey, sum(sessions) AS n, sum(blocked), sum(sent), sum(rcvd), uniqExactIf(day, sessions > 0), "+
		"uniqCombinedMerge(14)(srcs), uniqCombinedMerge(14)(dsts), uniqCombinedMerge(14)(ports), groupUniqArrayArray(20)(svcs), groupUniqArrayArray(10)(srcifs), groupUniqArrayArray(10)(dstifs) "+
		"FROM policies_1d WHERE "+where+" AND day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) GROUP BY devid, vd, pkey", append(args, from.UnixMilli())...)
	if err != nil {
		return nil, fmt.Errorf("kural kullanımı: %w", err)
	}
	defer use.Close()
	for use.Next() {
		var k key
		var p Policy
		if err := use.Scan(&k.dev, &k.vd, &k.k, &p.Sessions, &p.Blocked, &p.Sent, &p.Rcvd, &p.Days, &p.Srcs, &p.Dsts, &p.Ports, &p.Services, &p.SrcIfs, &p.DstIfs); err != nil {
			return nil, fmt.Errorf("kural kullanımı tarama: %w", err)
		}
		i, ok := at[k]
		if !ok {
			continue // iki sorgu arasında gelen yeni kural
		}
		for _, l := range [][]string{p.Services, p.SrcIfs, p.DstIfs} {
			slices.Sort(l)
		}
		o := out[i]
		p.Devid, p.VD, p.Key, p.Name, p.ID, p.First, p.Last = o.Devid, o.VD, o.Key, o.Name, o.ID, o.First, o.Last
		out[i] = p
	}
	return out, use.Err()
}

// PolicyMark incelenmiş bir kural bulgusudur. At sıfırsa işaret kaldırılmıştır.
type PolicyMark struct {
	Devid, VD, Key, Finding, By string
	At                          time.Time
}

// PolicyMarkStore policy_marks tablosunu okur ve yazar.
type PolicyMarkStore struct{ conn driver.Conn }

// NewPolicyMarkStore yazma yetkili bağlantıdan depo üretir.
func NewPolicyMarkStore(conn driver.Conn) *PolicyMarkStore { return &PolicyMarkStore{conn: conn} }

// List etkin işaretleri verir.
func (s *PolicyMarkStore) List(ctx context.Context) ([]PolicyMark, error) {
	rows, err := s.conn.Query(ctx, "SELECT devid, vd, pkey, finding, done_by, done_at FROM policy_marks FINAL WHERE toUnixTimestamp(done_at) > 0")
	if err != nil {
		return nil, fmt.Errorf("kural işaretleri: %w", err)
	}
	defer rows.Close()
	var out []PolicyMark
	for rows.Next() {
		var m PolicyMark
		if err := rows.Scan(&m.Devid, &m.VD, &m.Key, &m.Finding, &m.By, &m.At); err != nil {
			return nil, err
		}
		m.At = m.At.UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

// Put işareti yazar; son yazım kazanır.
func (s *PolicyMarkStore) Put(ctx context.Context, m PolicyMark) error {
	at := m.At
	if at.IsZero() {
		at = time.UnixMilli(0)
	}
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO policy_marks (devid, vd, pkey, finding, done_by, done_at, updated_at)")
	if err != nil {
		return fmt.Errorf("kural işareti yazma: %w", err)
	}
	if err := b.Append(m.Devid, m.VD, m.Key, m.Finding, m.By, at.UTC(), time.Now().UTC()); err != nil {
		_ = b.Abort()
		return fmt.Errorf("kural işareti satırı: %w", err)
	}
	return b.Send()
}
