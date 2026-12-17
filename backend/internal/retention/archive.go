package retention

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Archiver logs günlük partition arşivlerini (ClickHouse yedeği) yönetir.
type Archiver interface {
	// Archive partition'ı arşivler. Arşiv zaten varsa başarılı sayılır (yeniden yazılmaz).
	Archive(ctx context.Context, id string) error
	// Restore arşivi logs tablosuna geri yükler (sabitlemeden).
	Restore(ctx context.Context, id string) error
	// RestorePinned partition'ı önce sabitler, sonra geri yükler; başarısızlıkta sabitlemeyi kaldırır.
	RestorePinned(ctx context.Context, id string, keepUntil time.Time) error
	// Release sabitlemeyi kaldırır ve partition'ı hemen düşürür (arşiv durur). Arşiv kaydı yoksa
	// ya da gün bugün/sonrasıysa veri düşürülmez, yalnız sabitleme kalkar.
	Release(ctx context.Context, id string) error
	// Unpin yalnız sabitlemeyi kaldırır (partition zaten düşürüldükten sonra janitor çağırır).
	Unpin(ctx context.Context, id string) error
	// PendingPrune silinmiş işaretli ama dosyası henüz kaldırılmamış arşiv sayısıdır.
	PendingPrune(ctx context.Context) (int, error)
	// Pinned etkin sabitlemeleri (partition -> keep_until) döner; süresi geçmiş olanlar dahildir.
	Pinned(ctx context.Context) (map[string]time.Time, error)
	// List arşivleri en yeniden eskiye döner.
	List(ctx context.Context) ([]ArchiveInfo, error)
	// Delete arşivi silinmiş olarak işaretler (listeden hemen kalkar); dosyayı host ajanının
	// archive-prune işi kaldırır. Sabitlenmiş arşiv için ErrPinned, partition hâlâ logs'ta
	// etkinse ErrActive (arşivi silmek veriyi arşivsiz bırakırdı).
	Delete(ctx context.Context, id string) error
}

// ArchiveInfo bir arşivin API görünümüdür.
type ArchiveInfo struct {
	ID        string     `json:"id"`
	Day       string     `json:"day"` // YYYY-MM-DD
	Bytes     int64      `json:"bytes"`
	CreatedAt time.Time  `json:"created_at"`
	Restored  bool       `json:"restored"`
	KeepUntil *time.Time `json:"keep_until"`
}

var (
	ErrBadID     = errors.New("invalid archive id")
	ErrNotFound  = errors.New("archive not found")
	ErrActive    = errors.New("partition is active in logs")
	ErrPinned    = errors.New("archive is restored and pinned")
	ErrRestoring = errors.New("a restore of this day is already in progress")
	// ErrExists arşiv dosyası var ama kaydı yok; tamamlanmış olduğu doğrulanamaz.
	ErrExists = errors.New("archive file already exists but is not recorded")
)

// restoreTimeout bir restore'un üst süresidir; istek iptal edilse de (istemci/proxy kopması)
// sunucu tarafındaki RESTORE sürebileceğinden bağlam isteğe bağlı değildir.
const restoreTimeout = 10 * time.Minute

// idLock kimlik başına süreç içi karşılıklı dışlama sağlar.
type idLock struct {
	mu sync.Mutex
	m  map[string]struct{}
}

// tryLock id kilitliyse false döner; aksi halde kilitler.
func (l *idLock) tryLock(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, busy := l.m[id]; busy {
		return false
	}
	if l.m == nil {
		l.m = map[string]struct{}{}
	}
	l.m[id] = struct{}{}
	return true
}

func (l *idLock) unlock(id string) {
	l.mu.Lock()
	delete(l.m, id)
	l.mu.Unlock()
}

var idRe = regexp.MustCompile(`^\d{8}$`)

// ValidID id'nin YYYYMMDD biçiminde gerçek bir tarih olduğunu doğrular.
func ValidID(id string) bool {
	if !idRe.MatchString(id) {
		return false
	}
	_, err := time.Parse("20060102", id)
	return err == nil
}

// IDDay YYYYMMDD'yi YYYY-MM-DD yapar.
func IDDay(id string) string { return id[:4] + "-" + id[4:6] + "-" + id[6:] }

const (
	codeBackupAlreadyExists = 598
	codeBackupNotFound      = 599
)

func isCHCode(err error, code int32) bool {
	var ex *clickhouse.Exception
	return errors.As(err, &ex) && ex.Code == code
}

// CHArchiver Archiver'ın ClickHouse uygulamasıdır.
type CHArchiver struct {
	conn  driver.Conn
	dir   string // Disk('backups') altındaki arşiv dizini; üretimde "archive/" (testler veritabanına özel alt dizin kullanır)
	now   func() time.Time
	locks idLock // eşzamanlı restore/release'e karşı
}

func NewCHArchiver(conn driver.Conn) *CHArchiver {
	return &CHArchiver{conn: conn, dir: "archive/", now: time.Now}
}

var _ Archiver = (*CHArchiver)(nil)

func (a *CHArchiver) archivePath(id string) string { return a.dir + "logs-" + id + ".zip" }

func (a *CHArchiver) db(ctx context.Context) (string, error) {
	var d string
	err := a.conn.QueryRow(ctx, "SELECT currentDatabase()").Scan(&d)
	return d, err
}

func (a *CHArchiver) has(ctx context.Context, id string) (bool, error) {
	var n uint64
	err := a.conn.QueryRow(ctx, "SELECT count() FROM archives FINAL WHERE deleted = 0 AND partition = ?", id).Scan(&n)
	return n > 0, err
}

func (a *CHArchiver) record(ctx context.Context, id string, bytes uint64) error {
	return a.conn.Exec(ctx, "INSERT INTO archives (partition, created_at, bytes, deleted) VALUES (?, ?, ?, 0)", id, a.now().UTC(), bytes)
}

func (a *CHArchiver) Archive(ctx context.Context, id string) error {
	if !ValidID(id) {
		return ErrBadID
	}
	if id >= a.now().UTC().Format("20060102") {
		return fmt.Errorf("partition %s is not older than today; refusing to archive", id)
	}
	if ok, err := a.has(ctx, id); err != nil {
		return err
	} else if ok {
		return nil // zaten arşivli; üzerine yazılmaz
	}
	db, err := a.db(ctx)
	if err != nil {
		return err
	}
	// id doğrulandı (8 rakam); db ClickHouse'tan gelir.
	q := fmt.Sprintf("BACKUP TABLE `%s`.logs PARTITIONS '%s' TO Disk('backups','%s')", db, id, a.archivePath(id))
	var bid, status string
	err = a.conn.QueryRow(ctx, q).Scan(&bid, &status)
	switch {
	case err == nil:
		if status != "BACKUP_CREATED" {
			return fmt.Errorf("archive %s: unexpected backup status %q", id, status)
		}
		var size uint64
		_ = a.conn.QueryRow(ctx, "SELECT compressed_size FROM system.backups WHERE id = ?", bid).Scan(&size)
		return a.record(ctx, id, size)
	case isCHCode(err, codeBackupAlreadyExists):
		// Dosya var ama kayıt yok: yarım kalmış (ör. OOM/yeniden başlatma) bir zip olabilir, sağlam
		// olduğu doğrulanamaz. Kayıt yazılmaz ve partition düşürülmez; operatör dosyayı kaldırmalı
		// (silinmiş işaretli arşivlerin dosyası archive-prune ile kalkar).
		if ok, herr := a.has(ctx, id); herr == nil && ok {
			return nil
		}
		return fmt.Errorf("archive %s: %w: %s", id, ErrExists, a.archivePath(id))
	default:
		return fmt.Errorf("archive %s: %w", id, err)
	}
}

func (a *CHArchiver) active(ctx context.Context, id string) (bool, error) {
	var n uint64
	err := a.conn.QueryRow(ctx, "SELECT count() FROM system.parts WHERE active AND database = currentDatabase() AND table = 'logs' AND partition_id = ?", id).Scan(&n)
	return n > 0, err
}

func (a *CHArchiver) Restore(ctx context.Context, id string) error {
	if !ValidID(id) {
		return ErrBadID
	}
	if ok, err := a.has(ctx, id); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	// allow_non_empty_tables=1 mevcut partition'ı yinelenen satırlarla şişirir; önce reddet.
	if act, err := a.active(ctx, id); err != nil {
		return err
	} else if act {
		return ErrActive
	}
	db, err := a.db(ctx)
	if err != nil {
		return err
	}
	q := fmt.Sprintf("RESTORE TABLE `%s`.logs PARTITIONS '%s' FROM Disk('backups','%s') SETTINGS allow_non_empty_tables=1, allow_different_table_def=1", db, id, a.archivePath(id))
	var bid, status string
	if err := a.conn.QueryRow(ctx, q).Scan(&bid, &status); err != nil {
		if isCHCode(err, codeBackupNotFound) {
			return ErrNotFound
		}
		return fmt.Errorf("restore %s: %w", id, err)
	}
	if status != "RESTORED" {
		return fmt.Errorf("restore %s: unexpected status %q", id, status)
	}
	return nil
}

func (a *CHArchiver) RestorePinned(ctx context.Context, id string, keepUntil time.Time) error {
	if !ValidID(id) {
		return ErrBadID
	}
	if !a.locks.tryLock(id) {
		return ErrRestoring
	}
	defer a.locks.unlock(id)
	// İstemci kopsa da sunucudaki RESTORE sürer: bağlamı isteğe bağlamayız. Kilit RESTORE bitene
	// dek tutulur, tekrar deneme ErrRestoring alır.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
	defer cancel()
	if ok, err := a.has(ctx, id); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	if act, err := a.active(ctx, id); err != nil {
		return err
	} else if act {
		return ErrActive // mevcut sabitlemeye dokunma
	}
	// Önce sabitle: restore ile sabitleme arasında janitor partition'ı düşüremesin.
	if err := a.pin(ctx, id, keepUntil, 0); err != nil {
		return err
	}
	if err := a.Restore(ctx, id); err != nil {
		_ = a.pin(ctx, id, keepUntil, 1)
		return err
	}
	return nil
}

func (a *CHArchiver) pin(ctx context.Context, id string, keepUntil time.Time, deleted uint8) error {
	return a.conn.Exec(ctx, "INSERT INTO restored_partitions (partition, restored_at, keep_until, deleted) VALUES (?, ?, ?, ?)",
		id, a.now().UTC(), keepUntil.UTC(), deleted)
}

func (a *CHArchiver) Unpin(ctx context.Context, id string) error {
	if !ValidID(id) {
		return ErrBadID
	}
	return a.pin(ctx, id, a.now().UTC(), 1)
}

// Release partition'ı hemen düşürür (raw_days=0 ya da sınır altında janitor ona hiç ulaşmazdı), sonra
// sabitlemeyi kaldırır. Düşürme yalnız arşiv kaydı varsa ve gün bugünden eskiyse yapılır.
func (a *CHArchiver) Release(ctx context.Context, id string) error {
	if !ValidID(id) {
		return ErrBadID
	}
	if !a.locks.tryLock(id) {
		return ErrRestoring
	}
	defer a.locks.unlock(id)
	if id < a.now().UTC().Format("20060102") {
		if ok, err := a.has(ctx, id); err != nil {
			return err
		} else if ok {
			act, err := a.active(ctx, id)
			if err != nil {
				return err
			}
			if act {
				db, err := a.db(ctx)
				if err != nil {
					return err
				}
				// id doğrulandı (8 rakam); db ClickHouse'tan gelir.
				if err := a.conn.Exec(ctx, fmt.Sprintf("ALTER TABLE `%s`.logs DROP PARTITION ID '%s'", db, id)); err != nil {
					return fmt.Errorf("release %s: partition could not be dropped: %w", id, err)
				}
			}
		}
	}
	return a.pin(ctx, id, a.now().UTC(), 1)
}

// PendingPrune silinmiş işaretli (deleted=1) arşiv sayısıdır; dosya kaldırılınca archive-prune
// satırı deleted=2 (temizlendi) yapar.
func (a *CHArchiver) PendingPrune(ctx context.Context) (int, error) {
	var n uint64
	err := a.conn.QueryRow(ctx, "SELECT count() FROM archives FINAL WHERE deleted = 1").Scan(&n)
	return int(n), err
}

func (a *CHArchiver) Pinned(ctx context.Context) (map[string]time.Time, error) {
	rows, err := a.conn.Query(ctx, "SELECT partition, keep_until FROM restored_partitions FINAL WHERE deleted = 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var p string
		var t time.Time
		if err := rows.Scan(&p, &t); err != nil {
			return nil, err
		}
		out[p] = t
	}
	return out, rows.Err()
}

func (a *CHArchiver) List(ctx context.Context) ([]ArchiveInfo, error) {
	pins, err := a.Pinned(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := a.conn.Query(ctx, "SELECT partition, created_at, bytes FROM archives FINAL WHERE deleted = 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := a.now()
	out := []ArchiveInfo{}
	for rows.Next() {
		var id string
		var created time.Time
		var b uint64
		if err := rows.Scan(&id, &created, &b); err != nil {
			return nil, err
		}
		if !ValidID(id) {
			continue
		}
		info := ArchiveInfo{ID: id, Day: IDDay(id), Bytes: int64(b), CreatedAt: created.UTC()}
		if until, ok := pins[id]; ok && now.Before(until) {
			u := until.UTC()
			info.Restored, info.KeepUntil = true, &u
		}
		out = append(out, info)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// Delete arşivi silinmiş olarak işaretler. ClickHouse yedek dosyasını SQL ile silemez ve
// api/collector konteynerlerinin yedek dizinine erişimi yoktur; dosyayı host ajanı kaldırır.
func (a *CHArchiver) Delete(ctx context.Context, id string) error {
	if !ValidID(id) {
		return ErrBadID
	}
	if ok, err := a.has(ctx, id); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	pins, err := a.Pinned(ctx)
	if err != nil {
		return err
	}
	if until, ok := pins[id]; ok && a.now().Before(until) {
		return ErrPinned
	}
	// Partition hâlâ logs'taysa (ör. sabiti dolmuş geri yükleme) arşivi silmek veriyi arşivsiz bırakır.
	if act, err := a.active(ctx, id); err != nil {
		return err
	} else if act {
		return ErrActive
	}
	// Daha yeni created_at önceki satırın yerine geçer (ReplacingMergeTree sürümü).
	return a.conn.Exec(ctx, "INSERT INTO archives (partition, created_at, bytes, deleted) VALUES (?, ?, 0, 1)", id, a.now().UTC())
}
