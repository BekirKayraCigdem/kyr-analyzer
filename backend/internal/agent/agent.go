// Package agent host güncelleme/yedek ajanının (deploy/host/kyr-agent.sh) dosya tabanlı istemcisidir.
// Ajan status.json yazar; API requests/<id>.json dosyası bırakarak iş ister.
package agent

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"sync"
	"syscall"
	"time"
)

var (
	ErrNoAgent = errors.New("güncelleme ajanı yok")
	ErrBusy    = errors.New("başka bir işlem sürüyor")
	ErrBadName = errors.New("geçersiz ad")
)

const (
	// StaleAfter bu süreden eski kalp atışı ajanı yok sayar (ajan en fazla 6 saatte bir yazar).
	StaleAfter = 7 * time.Hour
	// RunningStaleAfter bu süreden eski "running" kaydı yok sayılır: ajan yeniden başlatmasız
	// öldürüldüyse (systemctl stop, OOM) kayıt ajan kilidi yeniden alana dek kalır ve panel
	// isteği hiç yazamaz. En uzun iş (güncelleme derlemesi) bunun çok altındadır.
	RunningStaleAfter = 2 * time.Hour
	logTail           = 64 << 10
)

var (
	idRe     = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z0-9]{6}$`)
	backupRe = regexp.MustCompile(`^kyr-[0-9]{8}-[0-9]{6}\.zip$`)
	jobs     = []string{"check", "update", "backup", "archive-prune"}
)

// Client ajan dizinine (KYR_AGENT_DIR) erişir.
type Client struct {
	Dir string
	Now func() time.Time

	mu sync.Mutex // Request içindeki bakma-ve-yazma adımını sıralar
}

// Commit bir git commit özetidir; bilinmeyen tarih nil'dir.
type Commit struct {
	Hash    string     `json:"hash"`
	Date    *time.Time `json:"date"`
	Subject string     `json:"subject"`
}

// LastCheck son denetim sonucudur.
type LastCheck struct {
	At    *time.Time `json:"at"`
	OK    bool       `json:"ok"`
	Error string     `json:"error"`
}

// Running sürmekte olan iştir.
type Running struct {
	Job         string     `json:"job"`
	ID          string     `json:"id"`
	Started     *time.Time `json:"started"`
	RequestedBy string     `json:"requested_by"`
}

// JobRecord biten bir işin kaydıdır.
type JobRecord struct {
	ID          string     `json:"id"`
	Job         string     `json:"job"`
	OK          bool       `json:"ok"`
	Started     *time.Time `json:"started"`
	Finished    *time.Time `json:"finished"`
	RequestedBy string     `json:"requested_by"`
	Prev        string     `json:"prev"`
	New         string     `json:"new"`
	Error       string     `json:"error"`
}

// Status status.json içeriğidir.
type Status struct {
	AgentVersion   string      `json:"agent_version"` // ajan sürümü metin yazar ("1")
	AgentHeartbeat time.Time   `json:"agent_heartbeat"`
	Current        Commit      `json:"current"`
	Remote         Commit      `json:"remote"`
	Behind         int         `json:"behind"`
	Commits        []Commit    `json:"commits"`
	LastCheck      LastCheck   `json:"last_check"`
	Running        *Running    `json:"running"`
	LastJobs       []JobRecord `json:"last_jobs"`
}

// Backup exports/ altındaki bir yedek dosyasıdır.
type Backup struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Status status.json'u okur; dosya yok/okunamaz/bozuk ya da kalp atışı bayatsa ErrNoAgent.
func (c *Client) Status() (Status, error) {
	b, err := os.ReadFile(filepath.Join(c.Dir, "status.json"))
	if err != nil {
		return Status{}, ErrNoAgent
	}
	var st Status
	if err := json.Unmarshal(b, &st); err != nil || st.AgentHeartbeat.IsZero() {
		return Status{}, ErrNoAgent
	}
	if c.now().Sub(st.AgentHeartbeat) > StaleAfter {
		return Status{}, ErrNoAgent
	}
	if r := st.Running; r != nil && r.Started != nil && c.now().Sub(*r.Started) > RunningStaleAfter {
		st.Running = nil
	}
	return st, nil
}

// Request check/update/backup işi ister; ajan requests/ dizinini izler.
func (c *Client) Request(job, user string) (string, error) {
	if !slices.Contains(jobs, job) {
		return "", fmt.Errorf("geçersiz iş: %q", job)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	st, err := c.Status()
	if err != nil {
		return "", err
	}
	if st.Running != nil {
		return "", ErrBusy
	}
	dir := filepath.Join(c.Dir, "requests")
	if m, _ := filepath.Glob(filepath.Join(dir, "*.json")); len(m) > 0 {
		return "", ErrBusy
	}
	now := c.now().UTC()
	var rnd [6]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	const alpha = "abcdefghijklmnopqrstuvwxyz0123456789"
	suffix := make([]byte, 6)
	for i, v := range rnd {
		suffix[i] = alpha[int(v)%len(alpha)]
	}
	id := now.Format("20060102-150405") + "-" + string(suffix)
	body, err := json.Marshal(map[string]string{"job": job, "requested_by": user, "at": now.Format(time.RFC3339)})
	if err != nil {
		return "", err
	}
	final := filepath.Join(dir, id+".json")
	tmp := final + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(body); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return id, nil
}

// JobLog jobs/<id>.log dosyasının son 64 KiB'ını döndürür; yoksa os.ErrNotExist.
func (c *Client) JobLog(id string) ([]byte, error) {
	if !idRe.MatchString(id) {
		return nil, ErrBadName
	}
	f, fi, err := openRegular(filepath.Join(c.Dir, "jobs", id+".log"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi.Size() > logTail {
		if _, err := f.Seek(-logTail, io.SeekEnd); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, logTail))
}

// Backups exports/ altındaki yedekleri en yeniden eskiye döndürür.
func (c *Client) Backups() ([]Backup, error) {
	ents, err := os.ReadDir(filepath.Join(c.Dir, "exports"))
	if errors.Is(err, os.ErrNotExist) {
		return []Backup{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Backup{}
	for _, e := range ents {
		if !backupRe.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		// Addaki zaman host'un yerel saatidir (konteyner UTC); mtime gerçek oluşturma anıdır.
		out = append(out, Backup{Name: e.Name(), Size: fi.Size(), Created: fi.ModTime().UTC()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// OpenBackup yedeği açar; ad kalıba uymazsa ErrBadName. Yalnızca taban ad birleştirilir.
func (c *Client) OpenBackup(name string) (*os.File, os.FileInfo, error) {
	if !backupRe.MatchString(name) || filepath.Base(name) != name {
		return nil, nil, ErrBadName
	}
	return openRegular(filepath.Join(c.Dir, "exports", filepath.Base(name)))
}

// openRegular yalnızca düzenli dosyayı açar: symlink izlenmez, FIFO vb. açılırken bloklamaz.
func openRegular(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			err = os.ErrNotExist
		}
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		f.Close()
		if err == nil {
			err = os.ErrNotExist
		}
		return nil, nil, err
	}
	return f, fi, nil
}
