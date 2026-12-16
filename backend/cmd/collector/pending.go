package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"kyr-analyzer/backend/internal/model"
)

// pendingStatsFile kapanışta yazılamayan istatistik birikiminin spool
// dizinindeki dosya adıdır.
const pendingStatsFile = "stats-pending.json"

// pendingStats yazılamayan istatistik deltalarını biriktirir; başarılı yazımda
// tüm kesinti penceresi tek satır olarak gider. path boş değilse birikim
// kapanışta diske yazılabilir (persist) ve açılışta geri yüklenir (restore).
type pendingStats struct {
	acc    model.Stats
	path   string
	onDisk bool // path'teki dosya acc'ye katıldı; başarılı yazımdan sonra silinmeli
}

// add yeni deltayı birikene ekler ve yazılacak toplamı döndürür (Ts/Host son deltadan).
func (p *pendingStats) add(d model.Stats) model.Stats {
	p.acc.Ts, p.acc.Host = d.Ts, d.Host
	p.acc.Received += d.Received
	p.acc.Parsed += d.Parsed
	p.acc.ParseErrors += d.ParseErrors
	p.acc.Truncated += d.Truncated
	p.acc.Written += d.Written
	p.acc.Spooled += d.Spooled
	p.acc.SpoolReplayed += d.SpoolReplayed
	p.acc.Dropped += d.Dropped
	p.acc.UDPKernelDrops += d.UDPKernelDrops
	p.acc.ArchiveFailures += d.ArchiveFailures
	p.acc.Filtered += d.Filtered
	p.acc.Rejected += d.Rejected
	return p.acc
}

// flushed başarılı yazımdan sonra birikimi sıfırlar ve varsa disk dosyasını siler.
func (p *pendingStats) flushed() error {
	p.acc = model.Stats{}
	if !p.onDisk {
		return nil
	}
	p.onDisk = false
	if err := os.Remove(p.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("bekleyen stats dosyası silinemedi: %w", err)
	}
	return nil
}

// persist birikimi path'e atomik yazar (tmp + fsync + rename, 0600).
func (p *pendingStats) persist() error {
	b, err := json.Marshal(p.acc)
	if err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	p.onDisk = true
	if d, err := os.Open(filepath.Dir(p.path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// restore path'teki birikimi (varsa) acc'ye katar. Dosya yoksa (false, nil).
func (p *pendingStats) restore() (bool, error) {
	b, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var s model.Stats
	if err := json.Unmarshal(b, &s); err != nil {
		return false, fmt.Errorf("bekleyen stats dosyası bozuk: %w", err)
	}
	p.add(s)
	p.onDisk = true
	return true, nil
}
