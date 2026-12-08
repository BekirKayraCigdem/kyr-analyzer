package ingest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/model"
)

// ErrSpoolFull spool boyut sınırı aşıldığında döner.
var ErrSpoolFull = errors.New("ingest: spool dolu")

// Spool ham mesajları JSON-lines dosyaları olarak diskte saklar.
type Spool struct {
	dir      string
	maxBytes int64

	mu   sync.Mutex
	size int64
	last int64 // son kullanılan dosya adı (unixnano), benzersizlik için
}

// OpenSpool dizini oluşturur (0700), .tmp artıklarını siler ve mevcut boyutu hesaplar.
func OpenSpool(dir string, maxBytes int64) (*Spool, error) {
	// Spool ham log içerir: dizin 0700, dosyalar 0600.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		slog.Warn("spool dizin izni daraltılamadı", "dir", dir, "err", err)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := &Spool{dir: dir, maxBytes: maxBytes}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		switch {
		case strings.HasSuffix(e.Name(), ".tmp"):
			_ = os.Remove(p)
		case strings.HasSuffix(e.Name(), ".jsonl"):
			if fi, err := e.Info(); err == nil {
				s.size += fi.Size()
			}
			if n, err := strconv.ParseInt(strings.TrimSuffix(e.Name(), ".jsonl"), 10, 64); err == nil && n > s.last {
				s.last = n
			}
		}
	}
	return s, nil
}

// Write mesajları tek bir dosya olarak yazar. Sınır aşılırsa ErrSpoolFull.
func (s *Spool) Write(msgs []model.Message) error {
	if len(msgs) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for i := range msgs {
		if err := enc.Encode(&msgs[i]); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.size+int64(buf.Len()) > s.maxBytes {
		return ErrSpoolFull
	}
	n := time.Now().UnixNano()
	if n <= s.last {
		n = s.last + 1
	}
	s.last = n
	final := filepath.Join(s.dir, fmt.Sprintf("%020d.jsonl", n))
	tmp := final + ".tmp"
	if err := writeSync(tmp, buf.Bytes()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := syncDir(s.dir); err != nil {
		// dosya yerinde; yinelenmeyi önlemek için hata dönmüyoruz
		slog.Error("spool dizini fsync başarısız", "dir", s.dir, "err", err)
	}
	s.size += int64(buf.Len())
	return nil
}

func writeSync(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// corruptError dosya içeriğinin çözülemediğini (yeniden denemenin işe yaramayacağını) belirtir.
type corruptError struct{ err error }

func (e *corruptError) Error() string { return e.err.Error() }
func (e *corruptError) Unwrap() error { return e.err }

// Oldest en eski çözülebilir spool dosyasını döndürür. Çözülemeyen dosyalar
// <ad>.corrupt olarak yeniden adlandırılıp atlanır.
func (s *Spool) Oldest() (path string, msgs []model.Message, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return "", nil, false, err
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		p := filepath.Join(s.dir, name)
		m, derr := readFile(p)
		if derr != nil {
			var ce *corruptError
			if !errors.As(derr, &ce) {
				// geçici G/Ç hatası: dosyayı bozma, sonraki turda yeniden dene
				return "", nil, false, derr
			}
			slog.Error("spool dosyası çözülemedi, .corrupt olarak ayrıldı", "file", p, "err", derr)
			if err := s.rename(p, ".corrupt"); err != nil {
				slog.Error("spool dosyası yeniden adlandırılamadı", "file", p, "err", err)
				return "", nil, false, err
			}
			continue
		}
		return p, m, true, nil
	}
	return "", nil, false, nil
}

// rename dosyayı yan ek ile ayırır; boyut yalnız başarıdan sonra düşer. s.mu tutulmalı.
func (s *Spool) rename(p, suffix string) error {
	fi, serr := os.Stat(p)
	if err := os.Rename(p, p+suffix); err != nil {
		return err
	}
	if serr == nil {
		s.size -= fi.Size()
	}
	return syncDir(s.dir)
}

// Quarantine dosyayı <ad>.failed olarak ayırır (tekrar oynatılmaz, diskte kalır).
func (s *Spool) Quarantine(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rename(path, ".failed")
}

func readFile(p string) ([]model.Message, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []model.Message
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, rerr := r.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var m model.Message
			if err := json.Unmarshal(line, &m); err != nil {
				return nil, &corruptError{err}
			}
			out = append(out, m)
		}
		if rerr != nil {
			if rerr != io.EOF {
				return nil, rerr
			}
			break
		}
	}
	if len(out) == 0 {
		return nil, &corruptError{errors.New("boş spool dosyası")}
	}
	return out, nil
}

// Remove spool dosyasını siler.
func (s *Spool) Remove(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	s.size -= fi.Size()
	return syncDir(s.dir)
}

// Size spool'daki toplam bayt sayısıdır.
func (s *Spool) Size() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}
