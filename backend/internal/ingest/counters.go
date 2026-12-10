// Package ingest syslog mesajlarını toplu halde ClickHouse'a yazar; yazım
// başarısız olursa ham mesajları disk spool'una alır ve sonra yeniden oynatır.
package ingest

import (
	"sync/atomic"

	"kyr-analyzer/backend/internal/model"
)

// Counters pipeline sayaçlarıdır; eşzamanlı kullanıma güvenlidir.
type Counters struct {
	Received, Parsed, ParseErrors, Written atomic.Uint64
	Spooled, SpoolReplayed, Dropped        atomic.Uint64
	Filtered                               atomic.Uint64 // filtre kuralıyla bilinçli atılan
	Rejected                               atomic.Uint64 // kabul listesi nedeniyle reddedilen
}

// Snapshot kümülatif değerleri döndürür (Ts, Host, Truncated, UDPKernelDrops boş).
func (c *Counters) Snapshot() model.Stats {
	return model.Stats{
		Received:      c.Received.Load(),
		Parsed:        c.Parsed.Load(),
		ParseErrors:   c.ParseErrors.Load(),
		Written:       c.Written.Load(),
		Spooled:       c.Spooled.Load(),
		SpoolReplayed: c.SpoolReplayed.Load(),
		Dropped:       c.Dropped.Load(),
		Filtered:      c.Filtered.Load(),
		Rejected:      c.Rejected.Load(),
	}
}

// Delta güncel değerlerden prev'i çıkarır.
func (c *Counters) Delta(prev model.Stats) model.Stats {
	s := c.Snapshot()
	return model.Stats{
		Received:      s.Received - prev.Received,
		Parsed:        s.Parsed - prev.Parsed,
		ParseErrors:   s.ParseErrors - prev.ParseErrors,
		Written:       s.Written - prev.Written,
		Spooled:       s.Spooled - prev.Spooled,
		SpoolReplayed: s.SpoolReplayed - prev.SpoolReplayed,
		Dropped:       s.Dropped - prev.Dropped,
		Filtered:      s.Filtered - prev.Filtered,
		Rejected:      s.Rejected - prev.Rejected,
	}
}
