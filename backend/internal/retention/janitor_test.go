package retention

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/settings"
)

// fakeDB her partition'ın boyutunu tutar; Used toplamdır.
type fakeDB struct {
	parts   map[string]uint64
	other   uint64 // logs dışı tablolar
	drops   []string
	dropErr error
	listN   int
}

func (f *fakeDB) UsedBytes(context.Context) (uint64, error) {
	s := f.other
	for _, b := range f.parts {
		s += b
	}
	return s, nil
}

func (f *fakeDB) Partitions(context.Context) ([]string, error) {
	f.listN++
	var out []string
	for p := range f.parts {
		out = append(out, p)
	}
	slices.Sort(out)
	return out, nil
}

func (f *fakeDB) DropPartition(_ context.Context, id string) error {
	if f.dropErr != nil {
		return f.dropErr
	}
	f.drops = append(f.drops, id)
	delete(f.parts, id)
	return nil
}

var fixedNow = time.Date(2026, 12, 9, 0, 30, 0, 0, time.UTC) // UTC'de 9 Aralık

func newJ(db DB, capB uint64, spool int64) *Janitor {
	j := NewJanitor(db, func(context.Context) (uint64, error) { return capB, nil }, func() int64 { return spool }, nil)
	j.now = func() time.Time { return fixedNow }
	return j
}

func TestJanitor_DropsOldestUntilUnderCap(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261205": 10, "20261206": 10, "20261207": 10, "20261208": 10, "20261209": 10}, other: 5}
	// toplam 55 + spool 5 = 60; sınır 40 -> en eski iki gün gider (40 kalır).
	got, err := newJ(db, 40, 5).RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"20261205", "20261206"}) || !slices.Equal(db.drops, got) {
		t.Fatalf("drops=%v", got)
	}
}

func TestJanitor_UnderCapNoop(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261208": 10, "20261209": 10}}
	j := newJ(db, 100, 0)
	if got, err := j.RunOnce(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if j.Drops() != 0 {
		t.Fatal("sayaç arttı")
	}
}

func TestJanitor_NeverDropsToday(t *testing.T) {
	// Sınır tek günlük veriden bile küçük: bugün kalır, döngüye girmez.
	db := &fakeDB{parts: map[string]uint64{"20261207": 50, "20261208": 50, "20261209": 50}}
	j := newJ(db, 10, 0)
	got, err := j.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"20261207", "20261208"}) {
		t.Fatalf("drops=%v", got)
	}
	if _, ok := db.parts["20261209"]; !ok {
		t.Fatal("bugünün partition'ı silindi")
	}
	if j.Drops() != 2 {
		t.Fatalf("janitor_drops=%d", j.Drops())
	}
	listed := db.listN
	// İkinci çalıştırma: yalnız bugün var, hiçbir şey silinmez ve hemen durur.
	got, err = j.RunOnce(context.Background())
	if err != nil || len(got) != 0 || db.listN-listed > 1 {
		t.Fatalf("got=%v err=%v listN=%d", got, err, db.listN-listed)
	}
}

func TestJanitor_FuturePartitionsNotDropped(t *testing.T) {
	// Cihaz saati ileride: gelecekteki partition'lar da bugün gibi korunur.
	db := &fakeDB{parts: map[string]uint64{"20261209": 50, "20261210": 50, "20270101": 50}}
	got, err := newJ(db, 10, 0).RunOnce(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestJanitor_ZeroCapSkips(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261201": 50, "20261209": 50}}
	if got, err := newJ(db, 0, 0).RunOnce(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("0 sınır (hesaplanmadı) hiçbir şey silmemeli: %v %v", got, err)
	}
}

func TestJanitor_DropErrorStops(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261201": 50, "20261202": 50, "20261209": 50}, dropErr: errors.New("x")}
	got, err := newJ(db, 10, 0).RunOnce(context.Background())
	if err == nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestJanitor_SpoolCounts(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261208": 10, "20261209": 10}}
	// tablolar 20 < 25 ama spool 10 ile 30 > 25.
	got, err := newJ(db, 25, 10).RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261208"}) {
		t.Fatalf("%v %v", got, err)
	}
}

type staleDB struct{ fakeDB }

func (s *staleDB) DropPartition(_ context.Context, id string) error {
	s.drops = append(s.drops, id) // silmiş gibi yapar ama listede kalır
	return nil
}

func TestJanitor_StalePartitionNoLoop(t *testing.T) {
	db := &staleDB{fakeDB{parts: map[string]uint64{"20261201": 50, "20261209": 50}}}
	got, err := newJ(db, 10, 0).RunOnce(context.Background())
	if err == nil || len(db.drops) != 1 || len(got) != 1 {
		t.Fatalf("got=%v drops=%v err=%v", got, db.drops, err)
	}
}

type fakeLoader struct{ v settings.Values }

func (f fakeLoader) Load(context.Context) (settings.Values, error) { return f.v, nil }

// disk_cap_gb == 0 (hesaplanmadı) iken janitor ayar yolundan da hiçbir şey silmez.
func TestJanitor_SettingsCapZeroSkips(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261201": 50, "20261209": 50}}
	j := NewJanitor(db, SettingsCap(fakeLoader{settings.Merge(settings.Defaults(), nil)}), nil, nil)
	j.now = func() time.Time { return fixedNow }
	if got, err := j.RunOnce(context.Background()); err != nil || len(got) != 0 || db.listN != 0 {
		t.Fatalf("got=%v err=%v listN=%d", got, err, db.listN)
	}
	j = NewJanitor(db, SettingsCap(fakeLoader{settings.Values{"retention.disk_cap_gb": int64(1)}}), nil, nil)
	j.now = func() time.Time { return fixedNow }
	if got, _ := j.RunOnce(context.Background()); len(got) != 0 {
		t.Fatalf("100 bayt < 1 GB, silinmemeli: %v", got)
	}
}

func newRJ(db DB, capB uint64, days int64) *Janitor {
	j := newJ(db, capB, 0)
	j.RawDays = func(context.Context) (int64, error) { return days, nil }
	return j
}

// Saklama geçişi: today−N'den eski partition'lar düşer, bugün asla düşmez.
func TestJanitor_RetentionPass(t *testing.T) {
	// fixedNow 2026-12-09; N=30 -> eşik 20261109 (hariç tutulmaz: < eşik düşer).
	db := &fakeDB{parts: map[string]uint64{"20261020": 1, "20261108": 1, "20261109": 1, "20261129": 1, "20261209": 1}}
	j := newRJ(db, 0, 30) // cap 0: sınır geçişi atlanır, saklama yine çalışır
	got, err := j.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"20261020", "20261108"}) {
		t.Fatalf("drops=%v", got)
	}
	if j.Drops() != 2 {
		t.Fatalf("janitor_drops=%d", j.Drops())
	}
}

func TestJanitor_RetentionZeroNoDrop(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20200101": 1, "20261209": 1}}
	if got, err := newRJ(db, 0, 0).RunOnce(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

// N=1: eşik dün (20261208); daha eskisi düşer, dün, bugün ve gelecek kalır.
func TestJanitor_RetentionNeverToday(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261207": 1, "20261208": 1, "20261209": 1, "20261210": 1}}
	got, err := newRJ(db, 0, 1).RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261207"}) {
		t.Fatalf("%v %v", got, err)
	}
}

// Saklama ve sınır geçişleri birlikte: önce yaş, sonra sınır.
func TestJanitor_RetentionThenCap(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261001": 10, "20261207": 10, "20261208": 10, "20261209": 10}}
	got, err := newRJ(db, 25, 30).RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261001", "20261207"}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestSettingsRawDays(t *testing.T) {
	f := SettingsRawDays(fakeLoader{settings.Values{"retention.raw_days": int64(14)}})
	if n, err := f(context.Background()); err != nil || n != 14 {
		t.Fatalf("%d %v", n, err)
	}
}
