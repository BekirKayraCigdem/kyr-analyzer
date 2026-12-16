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
	list     []ArchiveInfo // en yeniden eskiye
	deleted  []string
	unpinned []string
	delErr   error
	delErrs  map[string]error // kimliğe özel Delete hatası
	pending  int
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
func (f *fakeArchiver) Unpin(_ context.Context, id string) error {
	f.unpinned = append(f.unpinned, id)
	return nil
}
func (f *fakeArchiver) PendingPrune(context.Context) (int, error) {
	return f.pending + len(f.deleted), nil
}
func (f *fakeArchiver) Pinned(context.Context) (map[string]time.Time, error) { return nil, nil }
func (f *fakeArchiver) List(context.Context) ([]ArchiveInfo, error)          { return f.list, nil }
func (f *fakeArchiver) Delete(_ context.Context, id string) error {
	if f.delErr != nil {
		return f.delErr
	}
	if err := f.delErrs[id]; err != nil {
		return err
	}
	f.deleted = append(f.deleted, id)
	f.list = slices.DeleteFunc(slices.Clone(f.list), func(a ArchiveInfo) bool { return a.ID == id })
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

// Disk sınırı yalnız arşivler yüzünden aşıldı: en eski arşiv silinir, canlı partition'a dokunulmaz.
func TestJanitor_CapCountsArchivesAndDeletesOldestFirst(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261208": 10, "20261209": 10}}
	ar := &fakeArchiver{list: []ArchiveInfo{
		{ID: "20261120", Bytes: 15}, {ID: "20261110", Bytes: 15}, {ID: "20261101", Bytes: 15},
	}}
	j := archJ(db, ar, true, 50) // 20 + 45 = 65 > 50 -> en eski arşiv (15) gider: 50 <= 50
	j.RawDays = nil
	notified := 0
	j.PruneNotify = func(context.Context) error { notified++; return nil }
	got, err := j.RunOnce(context.Background())
	if err != nil || len(got) != 0 || len(db.drops) != 0 {
		t.Fatalf("canlı partition düşmemeli: got=%v err=%v", got, err)
	}
	if !slices.Equal(ar.deleted, []string{"20261101"}) {
		t.Fatalf("deleted=%v", ar.deleted)
	}
	if notified != 1 {
		t.Fatalf("archive-prune bildirimi %d", notified)
	}
}

// Silinecek arşiv kalmayınca (ya da hepsi sabitli) canlı partition ARŞİVLENMEDEN düşer.
func TestJanitor_CapDropsLiveWithoutArchivingWhenNoArchives(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261207": 10, "20261208": 10, "20261209": 10}}
	ar := &fakeArchiver{list: []ArchiveInfo{{ID: "20261101", Bytes: 5}}, delErr: ErrPinned}
	j := archJ(db, ar, true, 25) // 30 + 5 = 35 > 25; arşiv silinemez -> 20261207 düşer (25 <= 25 değil: 25)
	j.RawDays = nil
	got, err := j.RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261207"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if len(ar.archived) != 0 {
		t.Fatalf("sınır baskısında arşivlenmemeli: %v", ar.archived)
	}
}

// Sabitli/etkin arşiv atlanır, sonraki en eski silinir.
func TestJanitor_CapSkipsUndeletableArchive(t *testing.T) {
	db := &fakeDB{parts: map[string]uint64{"20261209": 10}}
	ar := &fakeArchiver{
		list:    []ArchiveInfo{{ID: "20261120", Bytes: 20}, {ID: "20261101", Bytes: 20}},
		delErrs: map[string]error{"20261101": ErrPinned},
	}
	j := archJ(db, ar, true, 35)
	j.RawDays = nil
	if _, err := j.RunOnce(context.Background()); err != nil || !slices.Equal(ar.deleted, []string{"20261120"}) {
		t.Fatalf("err=%v deleted=%v", err, ar.deleted)
	}
}

// Süresi dolmuş sabit arşivsiz düşürmeye yol açmaz: normal arşiv yoluna düşer (arşiv yoksa yeniden alınır)
// ve düştükten sonra sabit kaydı kaldırılır.
func TestJanitor_ExpiredPinReArchivesThenUnpins(t *testing.T) {
	db, ar := threeOld(), &fakeArchiver{}
	j := archJ(db, ar, true, 0)
	j.Pinned = func(context.Context) (map[string]time.Time, error) {
		return map[string]time.Time{
			"20261205": fixedNow.Add(time.Hour),  // geçerli sabit: atla
			"20261206": fixedNow.Add(-time.Hour), // süresi dolmuş: arşiv güvence altına alınıp düş
		}, nil
	}
	got, err := j.RunOnce(context.Background())
	if err != nil || !slices.Equal(got, []string{"20261206"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if !slices.Equal(ar.archived, []string{"20261206"}) {
		t.Fatalf("sabiti dolmuş partition arşiv doğrulamasından geçmeli: %v", ar.archived)
	}
	if !slices.Equal(ar.unpinned, []string{"20261206"}) {
		t.Fatalf("düşen partition'ın sabiti kaldırılmalı: %v", ar.unpinned)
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
	old := fixedNow.AddDate(0, -2, 0)
	ar := &fakeArchiver{list: []ArchiveInfo{
		{ID: "20261208", CreatedAt: old}, {ID: "20261120", CreatedAt: old}, {ID: "20261101", CreatedAt: old}, {ID: "20261001", Restored: true, CreatedAt: old},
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

// archive_days arşivin oluşturulma zamanına da bakar: yeni alınmış arşiv aynı turda silinmez.
func TestJanitor_PruneSparesFreshArchive(t *testing.T) {
	ar := &fakeArchiver{list: []ArchiveInfo{{ID: "20261101", CreatedAt: fixedNow.Add(-time.Minute)}}}
	j := newJ(&fakeDB{parts: map[string]uint64{}}, 0, 0)
	j.Archiver = ar
	j.ArchiveDays = func(context.Context) (int64, error) { return 30, nil }
	if _, err := j.RunOnce(context.Background()); err != nil || len(ar.deleted) != 0 {
		t.Fatalf("err=%v deleted=%v", err, ar.deleted)
	}
}

// Silinmiş işaretli ama dosyası kalkmamış arşiv varken ajan her tur yeniden denenir (meşgul ajan kaybolmaz).
func TestJanitor_PruneNotifyRetriesWhilePending(t *testing.T) {
	ar := &fakeArchiver{pending: 1}
	j := newJ(&fakeDB{parts: map[string]uint64{}}, 0, 0)
	j.Archiver = ar
	notified := 0
	j.PruneNotify = func(context.Context) error { notified++; return errors.New("agent busy") }
	for i := 0; i < 3; i++ {
		if _, err := j.RunOnce(context.Background()); err != nil {
			t.Fatalf("bildirim hatası turu bozmamalı: %v", err)
		}
	}
	if notified != 3 {
		t.Fatalf("notified=%d, her turda 1 bekleniyordu", notified)
	}
	ar.pending = 0
	if _, err := j.RunOnce(context.Background()); err != nil || notified != 3 {
		t.Fatalf("bekleyen yokken bildirim yok: err=%v notified=%d", err, notified)
	}
}

func TestIDLock(t *testing.T) {
	var l idLock
	if !l.tryLock("a") || l.tryLock("a") || !l.tryLock("b") {
		t.Fatal("kilit davranışı")
	}
	l.unlock("a")
	if !l.tryLock("a") {
		t.Fatal("serbest bırakılan kilit alınabilmeli")
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"20261209": true, "2026121": false, "../etc": false, "20261340": false, "202612091": false, "2026120a": false, "": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}
