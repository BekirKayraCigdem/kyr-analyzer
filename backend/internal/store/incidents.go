package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// IncidentStep olayın işlem geçmişinin bir satırıdır. By boşsa kaydı uygulama yazmıştır.
type IncidentStep struct {
	At   int64  `json:"at"` // Unix ms
	By   string `json:"by"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Incident incidents tablosunun bir satırıdır.
type Incident struct {
	ID, Subject, Severity, Status, Resolution, Assignee string
	Number                                              uint32
	Kinds, Devids, Actors, Victims, Anomalies           []string
	History                                             []IncidentStep
	FirstSeen, LastSeen, UpdatedAt                      time.Time
}

const incidentCols = "id, number, subject, severity, status, resolution, assignee, kinds, devids, actors, victims, anomalies, history, first_seen, last_seen, updated_at"

// IncidentStore incidents tablosunu okur ve yazar.
type IncidentStore struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewIncidentStore yazma yetkili bağlantıdan depo üretir.
func NewIncidentStore(conn driver.Conn) *IncidentStore { return &IncidentStore{conn: conn} }

func (s *IncidentStore) query(ctx context.Context, tail string, args ...any) ([]Incident, error) {
	rows, err := s.conn.Query(ctx, "SELECT "+incidentCols+" FROM incidents FINAL "+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("olay listesi: %w", err)
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		var x Incident
		var hist string
		if err := rows.Scan(&x.ID, &x.Number, &x.Subject, &x.Severity, &x.Status, &x.Resolution, &x.Assignee, &x.Kinds, &x.Devids, &x.Actors, &x.Victims,
			&x.Anomalies, &hist, &x.FirstSeen, &x.LastSeen, &x.UpdatedAt); err != nil {
			return nil, fmt.Errorf("olay tarama: %w", err)
		}
		if err := json.Unmarshal([]byte(hist), &x.History); err != nil {
			return nil, fmt.Errorf("olay geçmişi %s: %w", x.ID, err)
		}
		x.FirstSeen, x.LastSeen, x.UpdatedAt = x.FirstSeen.UTC(), x.LastSeen.UTC(), x.UpdatedAt.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// Since kapanmamış olayların tümünü ve son görülmesi from'dan yeni olan kapanmışları verir (en yeni önce).
func (s *IncidentStore) Since(ctx context.Context, from time.Time) ([]Incident, error) {
	return s.query(ctx, "WHERE status != 'closed' OR last_seen >= fromUnixTimestamp64Milli(?, 'UTC') ORDER BY last_seen DESC, id LIMIT 5000", from.UnixMilli())
}

// Get tek olayı okur.
func (s *IncidentStore) Get(ctx context.Context, id string) (Incident, bool, error) {
	l, err := s.query(ctx, "WHERE id = ?", id)
	if err != nil || len(l) == 0 {
		return Incident{}, false, err
	}
	return l[0], true, nil
}

// LastNumber verilmiş en büyük olay numarasıdır.
func (s *IncidentStore) LastNumber(ctx context.Context) (uint32, error) {
	var n uint32
	err := s.conn.QueryRow(ctx, "SELECT max(number) FROM incidents").Scan(&n)
	return n, err
}

// Members olayın anomalilerini kimlikleriyle okur.
func (s *IncidentStore) Members(ctx context.Context, ids []string) ([]Anomaly, error) {
	if len(ids) == 0 {
		return []Anomaly{}, nil
	}
	rows, err := s.conn.Query(ctx, "SELECT "+anomalyCols+" FROM anomalies FINAL WHERE id IN (?) ORDER BY first_seen, id", ids)
	if err != nil {
		return nil, fmt.Errorf("olay anomalileri: %w", err)
	}
	return scanAnomalies(rows)
}

// Recent son görülmesi from'dan yeni anomalileri (yanlış alarmlar dahil) eskiden yeniye verir.
func (s *IncidentStore) Recent(ctx context.Context, from time.Time) ([]Anomaly, error) {
	rows, err := s.conn.Query(ctx, "SELECT * FROM (SELECT "+anomalyCols+" FROM anomalies FINAL WHERE last_seen >= fromUnixTimestamp64Milli(?, 'UTC') ORDER BY last_seen DESC, id LIMIT 10000) ORDER BY first_seen, id", from.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("son anomaliler: %w", err)
	}
	return scanAnomalies(rows)
}

// Put olayları yeni sürüm olarak yazar; updated_at kesin artar.
func (s *IncidentStore) Put(ctx context.Context, list ...Incident) error {
	if len(list) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO incidents ("+incidentCols+")")
	if err != nil {
		return fmt.Errorf("olay yazma: %w", err)
	}
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	for _, x := range list {
		if x.History == nil {
			x.History = []IncidentStep{}
		}
		hist, err := json.Marshal(x.History)
		if err == nil {
			err = b.Append(x.ID, x.Number, x.Subject, x.Severity, x.Status, x.Resolution, x.Assignee, x.Kinds, x.Devids, x.Actors, x.Victims, x.Anomalies, string(hist), x.FirstSeen, x.LastSeen, t)
		}
		if err != nil {
			_ = b.Abort()
			return fmt.Errorf("olay satırı: %w", err)
		}
	}
	return b.Send()
}

// Attack olayın adreslerine ait saldırı kayıtlarının özetidir.
type Attack struct {
	Src, Dst, Signature, Severity string
	Events, Passed                uint64
	First, Last                   time.Time
}

// AttacksOf [from, to) içinde verilen adreslerin yaptığı saldırılar ile onlara ulaşıp engellenmeyenlerdir;
// ağır olan önce gelir. Başkalarının engellenmiş denemeleri olayla ilgisizdir.
func (r *Reader) AttacksOf(ctx context.Context, ips, devids []string, from, to time.Time, limit int) ([]Attack, error) {
	out := []Attack{}
	if len(ips) == 0 {
		return out, nil
	}
	const in = " IN (SELECT arrayJoin(arrayMap(x -> toIPv6(x), ?)))"
	sql := "SELECT " + ipText("srcip") + " AS s, " + ipText("dstip") + " AS d, " + threatDims["signature"].rawExpr + " AS g, " + threatSev + " AS sev, count() AS n, countIf(action IN " + passedActions + "), min(ts), max(ts) FROM logs WHERE " +
		attackCond + " AND " + tsRange + " AND (srcip" + in + " OR dstip" + in + " AND action IN " + passedActions + ")"
	args := []any{from.UnixMilli(), to.UnixMilli(), ips, ips}
	if len(devids) > 0 {
		sql += " AND devid IN (?)"
		args = append(args, devids)
	}
	rows, err := r.conn.Query(ctx, sql+" GROUP BY s, d, g, sev ORDER BY transform(sev, ['critical', 'high', 'medium', 'low'], [4, 3, 2, 1], 0) DESC, n DESC, s, d, g LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("olay saldırıları: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a Attack
		if err := rows.Scan(&a.Src, &a.Dst, &a.Signature, &a.Severity, &a.Events, &a.Passed, &a.First, &a.Last); err != nil {
			return nil, fmt.Errorf("olay saldırıları tarama: %w", err)
		}
		a.First, a.Last = a.First.UTC(), a.Last.UTC()
		out = append(out, a)
	}
	return out, rows.Err()
}
