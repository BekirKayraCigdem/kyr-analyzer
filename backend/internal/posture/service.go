package posture

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func hostPort(x store.ExposedService) string {
	if x.Port == 0 {
		return x.IP
	}
	return net.JoinHostPort(x.IP, strconv.Itoa(int(x.Port)))
}

// Source hesaplamanın okuduğu veridir; *store.Reader uygular.
type Source interface {
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error)
	Exposed(ctx context.Context, from, now time.Time, devids []string) ([]store.ExposedService, map[string]time.Time, error)
	Policies(ctx context.Context, from, now time.Time, devids []string) ([]store.Policy, error)
}

// Store günlük puan geçmişidir; *store.PostureStore uygular.
type Store interface {
	Put(ctx context.Context, list []store.PostureDay, now time.Time) error
	History(ctx context.Context, devid, fromDay string) ([]store.PostureDay, error)
}

const (
	every         = 30 * time.Minute
	runTimeout    = time.Minute
	slowTTL       = 5 * time.Minute // servis ve kural özetleri ağırdır, yavaş değişir
	exposedPeriod = 7 * day
	anomalyPeriod = 7 * day // etkin kayıtlar bundan önce kapanır
	anomalyLimit  = 5000
)

// Service durumu hesaplar ve günlük puanı saklar.
type Service struct {
	Src   Source
	Hist  Store
	Marks func(context.Context) ([]store.PolicyMark, error) // nil olabilir
	Loc   *time.Location                                    // gün sınırı; nil ise UTC
	Now   func() time.Time
	Log   *slog.Logger

	mu       sync.Mutex
	slowAt   time.Time
	exposed  []store.ExposedService
	policies []store.Policy
}

func (s *Service) slow(ctx context.Context, now time.Time) ([]store.ExposedService, []store.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.slowAt.IsZero() && now.Sub(s.slowAt) < slowTTL {
		return s.exposed, s.policies, nil
	}
	e, _, err := s.Src.Exposed(ctx, now.Add(-exposedPeriod), now, nil)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.Src.Policies(ctx, now.Add(-PolicyPeriod), now, nil)
	if err != nil {
		return nil, nil, err
	}
	s.exposed, s.policies, s.slowAt = e, p, now
	return e, p, nil
}

// Load hesaplamanın bütün verisini okur (bütün cihazlar).
func (s *Service) Load(ctx context.Context) (Input, error) {
	in := Input{Now: s.Now()}
	var err error
	if in.Devices, err = s.Src.Devices(ctx, in.Now); err != nil {
		return in, err
	}
	if in.Anomalies, err = s.Src.Anomalies(ctx, in.Now.Add(-anomalyPeriod), in.Now, nil, anomalyLimit); err != nil {
		return in, err
	}
	if in.Exposed, in.Policies, err = s.slow(ctx, in.Now); err != nil {
		return in, err
	}
	if s.Marks != nil {
		in.Marks, err = s.Marks(ctx)
	}
	return in, err
}

func (s *Service) day(t time.Time) string {
	if s.Loc != nil {
		t = t.In(s.Loc)
	} else {
		t = t.UTC()
	}
	return t.Format(time.DateOnly)
}

// Today bugünün rapor dilimindeki günüdür.
func (s *Service) Today() string { return s.day(s.Now()) }

// History son days günün puanlarıdır (bugün dahil).
func (s *Service) History(ctx context.Context, devid string, days int) ([]store.PostureDay, error) {
	return s.Hist.History(ctx, devid, s.day(s.Now().AddDate(0, 0, 1-days)))
}

// Record bugünün puanını hem toplam hem cihaz cihaz yazar; henüz kayıt gönderen cihaz yoksa false döner.
func (s *Service) Record(ctx context.Context) (bool, error) {
	in, err := s.Load(ctx)
	if err != nil {
		return false, fmt.Errorf("güvenlik puanı: %w", err)
	}
	d := s.day(in.Now)
	var out []store.PostureDay
	if r := Compute(in, nil); r.HasData {
		out = append(out, store.PostureDay{Day: d, Score: r.Score})
	}
	for _, x := range in.Devices {
		if r := Compute(in, []string{x.Devid}); r.HasData {
			out = append(out, store.PostureDay{Day: d, Devid: x.Devid, Score: r.Score})
		}
	}
	return len(out) > 0, s.Hist.Put(ctx, out, in.Now)
}

// Run hazır olunca başlar ve puanı her every'de bir kaydeder.
func (s *Service) Run(ctx context.Context, ready func() bool) {
	wait := 2 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if !ready() {
			continue
		}
		wait = every
		c, cancel := context.WithTimeout(ctx, runTimeout)
		ok, err := s.Record(c)
		if err != nil && ctx.Err() == nil {
			s.Log.Warn("güvenlik puanı kaydedilemedi", "err", err)
		}
		if err != nil || !ok {
			wait = time.Minute
		}
		cancel()
	}
}
