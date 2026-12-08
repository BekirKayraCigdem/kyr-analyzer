package ingest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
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

// OpenSpool dizini oluşturur, .tmp artıklarını siler ve mevcut boyutu hesaplar.
func OpenSpool(dir string, maxBytes int64) (*Spool, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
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
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	s.size += int64(buf.Len())
	return nil
}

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
			slog.Error("spool dosyası çözülemedi, .corrupt olarak ayrıldı", "file", p, "err", derr)
			if fi, e := os.Stat(p); e == nil {
				s.size -= fi.Size()
			}
			if rerr := os.Rename(p, p+".corrupt"); rerr != nil {
				slog.Error("spool dosyası yeniden adlandırılamadı", "file", p, "err", rerr)
			}
			continue
		}
		return p, m, true, nil
	}
	return "", nil, false, nil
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
				return nil, err
			}
			out = append(out, m)
		}
		if rerr != nil {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("boş spool dosyası")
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
	return nil
}

// Size spool'daki toplam bayt sayısıdır.
func (s *Spool) Size() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}
