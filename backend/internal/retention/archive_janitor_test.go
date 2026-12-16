package retention

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeArchiver struct {
	archived []string
	failFor  map[string]bool
	list     []ArchiveInfo
	deleted  []string
	delErr   error
}

func (f *fakeArchiver) Archive(_ context.Context, id string) error {
	if f.failFor[id] {
		return errors.New("backup failed")
	}
	f.archived = append(f.archived, id)
	return nil
}
func (f *fakeArchiver) Restore(context.Context, string) error                  { return nil }
func (f *fakeArchiver) RestorePinned(context.Context, string, time.Time) error { return nil }
func (f *fakeArchiver) Release(context.Context, string) error                  { return nil }
func (f *fakeArchiver) Pinned(context.Context) (map[string]time.Time, error)   { return nil, nil }
func (f *fakeArchiver) List(context.Context) ([]ArchiveInfo, error)            { return f.list, nil }
func (f *fakeArchiver) Delete(_ context.Context, id string) error {
	if f.delErr != nil {
		return f.delErr
	}
	f.deleted = append(f.deleted, id)
	return nil
}

// archJ 9 Aralık'ta raw_days=2 (6 ve eskisi düşer) ile arşivli bir janitor kurar.
func archJ(db DB, ar Archiver, on bool, capB uint64) *Janitor {
	j := newJ(db, capB, 0)
	j.RawDays = func(context.Context) (int64, error) { return 2, nil }
	j.Archiver = ar
	j.ArchiveOn = func(context.Context) (bool, error) { return on, nil }
	return j
}

func threeOld() *fakeDB {
	return &fakeDB{parts: map[string]uint64{"20261205": 1, "20261206": 1, "20261207": 1, "20261208": 1, "20261209": 1}}
}

func TestJanitor_ArchivesBeforeRawDrop(t *testing.T) {
	db, ar := threeOld(), &fakeArchiver{}
	got, err := archJ(db, ar, true, 0).RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"20261205", "20261206"}
	if !slices.Equal(got, want) || !slices.Equal(ar.archived, want) {
		t.Fatalf("dropped=%v archived=%v", got, ar.archived)
	}
}

func TestJanitor_ArchiveOffDropsWithoutArchive(t *testing.T) {
	db, ar := threeOld(), &fakeArchiver{}
	got, err := archJ(db, ar, false, 0).RunOnce(context.Background())
	if err != nil || len(got) != 2 || len(ar.archived) != 0 {
		t.Fatalf("got=%v err=%v archived=%v", got, err, ar.archived)
	}
}

func TestJanitor_ArchiveFailBlocksRawDrop(t *testing.T) {
	db := threeOld()
	ar := &fakeArchiver{failFor: map[string]bool{"20261206": true}}
	got, err := archJ(db, ar, true, 0).RunOnce(context.Background())
	if err == nil || !strings.Contains(err.Error(), "20261206") {
		t.Fatalf("hata bekleniyordu: %v", err)
	}
	if !slices.Equal(got, []string{"20261205"}) || slices.Contains(db.drops, "20261206") {
		t.Fatalf("başarısız arşivli partition düşmemeli: %v", db.drops)
	}
}

func TestJanitor_ArchiveFailCapDropsAnyway(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261207": 10, "20261208": 10, "20261209": 10}}
	ar := &fakeArchiver{failFor: map[string]bool{"20261207": true}}
	j := archJ(db, ar, true, 25)
	j.RawDays = nil
	got, err := j.RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261207"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if j.ArchiveFailures() != 1 {
		t.Fatalf("archive_failures = %d", j.ArchiveFailures())
	}
}

func TestJanitor_PinnedSkippedAndExpiredDropsWithoutArchive(t *testing.T) {
	db, ar := threeOld(), &fakeArchiver{}
	j := archJ(db, ar, true, 0)
	j.Pinned = func(context.Context) (map[string]time.Time, error) {
		return map[string]time.Time{
			"20261205": fixedNow.Add(time.Hour),  // geçerli sabit: atla
			"20261206": fixedNow.Add(-time.Hour), // süresi dolmuş: arşivsiz düş
		}, nil
	}
	got, err := j.RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261206"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if len(ar.archived) != 0 {
		t.Fatalf("sabiti dolmuş partition yeniden arşivlenmemeli: %v", ar.archived)
	}
}

func TestJanitor_CapSkipsPinnedPicksNextOldest(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261206": 10, "20261207": 10, "20261208": 10, "20261209": 10}}
	ar := &fakeArchiver{}
	j := archJ(db, ar, true, 25)
	j.RawDays = nil
	j.Pinned = func(context.Context) (map[string]time.Time, error) {
		return map[string]time.Time{"20261206": fixedNow.Add(time.Hour)}, nil
	}
	got, err := j.RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261207", "20261208"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestJanitor_CapAllPinnedStops(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261208": 10, "20261209": 10}}
	j := archJ(db, &fakeArchiver{}, true, 5)
	j.RawDays = nil
	j.Pinned = func(context.Context) (map[string]time.Time, error) {
		return map[string]time.Time{"20261208": fixedNow.Add(time.Hour)}, nil
	}
	got, err := j.RunOnce(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestJanitor_PrunesOldArchives(t *testing.T) {
	ar := &fakeArchiver{list: []ArchiveInfo{
		{ID: "20261208"}, {ID: "20261120"}, {ID: "20261101"}, {ID: "20261001", Restored: true},
	}}
	j := newJ(&fakeDB{parts: map[string]uint64{}}, 0, 0)
	j.Archiver = ar
	j.ArchiveDays = func(context.Context) (int64, error) { return 30, nil } // eşik 20261109
	notified := 0
	j.PruneNotify = func(context.Context) error { notified++; return nil }
	if _, err := j.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ar.deleted, []string{"20261101"}) {
		t.Fatalf("deleted=%v", ar.deleted)
	}
	if notified != 1 {
		t.Fatalf("PruneNotify %d kez çağrıldı, 1 bekleniyordu", notified)
	}
}

func TestJanitor_PruneNotifyOnlyWhenMarked(t *testing.T) {
	ar := &fakeArchiver{list: []ArchiveInfo{{ID: "20261208"}, {ID: "20261101"}}}
	j := newJ(&fakeDB{parts: map[string]uint64{}}, 0, 0)
	j.Archiver = ar
	j.ArchiveDays = func(context.Context) (int64, error) { return 30, nil }
	notified := 0
	j.PruneNotify = func(context.Context) error { notified++; return errors.New("agent down") }
	// Hepsi sabitli/yok: işaretlenen yok, bildirim yok.
	ar.delErr = ErrPinned
	if _, err := j.RunOnce(context.Background()); err != nil || notified != 0 {
		t.Fatalf("err=%v notified=%d", err, notified)
	}
	// Bildirim hatası turu bozmaz.
	ar.delErr = nil
	if _, err := j.RunOnce(context.Background()); err != nil || notified != 1 {
		t.Fatalf("err=%v notified=%d", err, notified)
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"20261209": true, "2026121": false, "../etc": false, "20261340": false, "202612091": false, "2026120a": false, "": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}
