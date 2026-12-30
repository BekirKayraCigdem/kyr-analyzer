package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// AuditChange bir işlemde değişen alandır; yeni kayıtta Old, silinende New boştur.
type AuditChange struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

// AuditEntry audit_log tablosunun bir satırıdır. User boşsa kişi bilinmiyordur, IP boşsa işlem sunucu konsolundan yapılmıştır.
type AuditEntry struct {
	At                                   time.Time
	ID, User, IP, Action, Target, Result string
	Changes                              []AuditChange
}

// AuditQuery işlem kaydı süzgecidir; boş alanlar uygulanmaz. BeforeID doluysa (Before, BeforeID) sonrasındaki daha eski satırlar okunur.
type AuditQuery struct {
	From, To, Before               time.Time
	BeforeID                       string
	User, Category, Result, Search string
	Limit                          int
}

// AuditStore audit_log tablosuna ekler ve okur; silme ya da değiştirme yolu bilerek yoktur.
type AuditStore struct{ write, read driver.Conn }

// NewAuditStore yazma ve okuma bağlantılarından depo üretir.
func NewAuditStore(write, read driver.Conn) *AuditStore { return &AuditStore{write, read} }

// Put satırları ekler.
func (s *AuditStore) Put(ctx context.Context, list ...AuditEntry) error {
	if len(list) == 0 {
		return nil
	}
	b, err := s.write.PrepareBatch(ctx, "INSERT INTO audit_log (at, id, username, ip, action, target, result, changes)")
	if err != nil {
		return fmt.Errorf("işlem kaydı yazma: %w", err)
	}
	for _, x := range list {
		if x.Changes == nil {
			x.Changes = []AuditChange{}
		}
		c, err := json.Marshal(x.Changes)
		if err == nil {
			err = b.Append(x.At, x.ID, x.User, x.IP, x.Action, x.Target, x.Result, string(c))
		}
		if err != nil {
			_ = b.Abort()
			return fmt.Errorf("işlem kaydı satırı: %w", err)
		}
	}
	return b.Send()
}

const auditRange = "at >= fromUnixTimestamp64Milli(?, 'UTC') AND at < fromUnixTimestamp64Milli(?, 'UTC')"

// List süzgece uyan satırları yeniden eskiye verir.
func (s *AuditStore) List(ctx context.Context, q AuditQuery) ([]AuditEntry, error) {
	where, args := auditRange, []any{q.From.UnixMilli(), q.To.UnixMilli()}
	add := func(cond string, v ...any) { where, args = where+" AND "+cond, append(args, v...) }
	if q.BeforeID != "" {
		add("(at, id) < (fromUnixTimestamp64Milli(?, 'UTC'), ?)", q.Before.UnixMilli(), q.BeforeID)
	}
	if q.User != "" {
		add("username = ?", q.User)
	}
	if q.Category != "" {
		add("startsWith(action, ?)", q.Category+".")
	}
	if q.Result != "" {
		add("result = ?", q.Result)
	}
	if q.Search != "" {
		add("positionCaseInsensitiveUTF8(concat(username, '\\n', ip, '\\n', target, '\\n', changes), ?) > 0", q.Search)
	}
	rows, err := s.read.Query(ctx, "SELECT at, id, username, ip, action, target, result, changes FROM audit_log FINAL WHERE "+where+" ORDER BY at DESC, id DESC LIMIT ?", append(args, q.Limit)...)
	if err != nil {
		return nil, fmt.Errorf("işlem kaydı: %w", err)
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var x AuditEntry
		var c string
		if err := rows.Scan(&x.At, &x.ID, &x.User, &x.IP, &x.Action, &x.Target, &x.Result, &c); err != nil {
			return nil, fmt.Errorf("işlem kaydı tarama: %w", err)
		}
		if err := json.Unmarshal([]byte(c), &x.Changes); err != nil {
			return nil, fmt.Errorf("işlem kaydı ayrıntısı %s: %w", x.ID, err)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Users aralıkta kaydı olan kullanıcı adlarıdır; silinmiş hesaplar da görünür.
func (s *AuditStore) Users(ctx context.Context, from, to time.Time) ([]string, error) {
	out := []string{}
	err := s.read.QueryRow(ctx, "SELECT arraySort(groupUniqArray(1000)(username)) FROM audit_log WHERE username != '' AND "+auditRange, from.UnixMilli(), to.UnixMilli()).Scan(&out)
	if err != nil {
		return nil, fmt.Errorf("işlem kaydı kullanıcıları: %w", err)
	}
	return out, nil
}
