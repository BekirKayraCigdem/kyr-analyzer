package api

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/agent"
	"kyr-analyzer/backend/internal/auth"
)

// AgentClient host ajanı erişimidir; *agent.Client uygular.
type AgentClient interface {
	Status() (agent.Status, error)
	Request(job, user string) (string, error)
	JobLog(id string) ([]byte, error)
	Backups() ([]agent.Backup, error)
	OpenBackup(name string) (*os.File, os.FileInfo, error)
}

var _ AgentClient = (*agent.Client)(nil)

// agentFail ajan hatalarını HTTP durumuna eşler ve yanıtı yazar.
func (s *server) agentFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, agent.ErrNoAgent):
		writeError(w, http.StatusServiceUnavailable, "Güncelleme ajanı kurulu değil veya çalışmıyor")
	case errors.Is(err, agent.ErrBusy):
		writeError(w, http.StatusConflict, "başka bir işlem sürüyor")
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "bulunamadı")
	default:
		s.Log.Error("ajan isteği başarısız", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "iç hata")
	}
}

func (s *server) updateStatus(w http.ResponseWriter, r *http.Request) {
	if s.Agent == nil {
		s.agentFail(w, r, agent.ErrNoAgent)
		return
	}
	st, err := s.Agent.Status()
	if err != nil {
		s.agentFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: st})
}

func (s *server) requestJob(job string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Agent == nil {
			s.agentFail(w, r, agent.ErrNoAgent)
			return
		}
		u, _ := auth.FromContext(r.Context())
		id, err := s.Agent.Request(job, u.Username)
		if err != nil {
			s.agentFail(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, envelope{Data: map[string]string{"job": id}})
	}
}

func (s *server) updateJobLog(w http.ResponseWriter, r *http.Request) {
	if s.Agent == nil {
		s.agentFail(w, r, agent.ErrNoAgent)
		return
	}
	b, err := s.Agent.JobLog(r.PathValue("id"))
	if errors.Is(err, agent.ErrBadName) {
		writeError(w, http.StatusBadRequest, "geçersiz iş kimliği")
		return
	}
	if err != nil {
		s.agentFail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (s *server) backupsList(w http.ResponseWriter, r *http.Request) {
	if s.Agent == nil {
		s.agentFail(w, r, agent.ErrNoAgent)
		return
	}
	l, err := s.Agent.Backups()
	if err != nil {
		s.agentFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: l})
}

func (s *server) backupDownload(w http.ResponseWriter, r *http.Request) {
	if s.Agent == nil {
		s.agentFail(w, r, agent.ErrNoAgent)
		return
	}
	name := r.PathValue("name")
	f, fi, err := s.Agent.OpenBackup(name)
	if errors.Is(err, agent.ErrBadName) {
		writeError(w, http.StatusBadRequest, "geçersiz yedek adı")
		return
	}
	if err != nil {
		s.agentFail(w, r, err)
		return
	}
	defer f.Close()
	// Büyük yedek yavaş bağlantıda sunucunun 60 sn WriteTimeout'una takılmasın.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, fi.ModTime(), f)
}
