package api

import (
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/store"
)

const (
	maxDevidLen   = 64
	maxDevnameLen = 128
	maxNoteLen    = 512
)

type unknownJSON struct {
	SourceIP  string `json:"source_ip"`
	DevID     string `json:"devid"`
	DevName   string `json:"devname"`
	Count     uint64 `json:"count"`
	FirstSeen int64  `json:"first_seen"`
	LastSeen  int64  `json:"last_seen"`
	Sample    string `json:"sample"`
}

func (s *server) devicesUnknown(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.UnknownSenders(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]unknownJSON, 0, len(list))
	for _, u := range list {
		ip := ""
		if u.SourceIP.IsValid() && !u.SourceIP.IsUnspecified() {
			ip = u.SourceIP.Unmap().String()
		}
		out = append(out, unknownJSON{ip, u.DevID, u.DevName, u.Count, ms(u.FirstSeen), ms(u.LastSeen), u.Sample})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

// checkText ad/not uzunluk sınırlarını denetler; hata iletisi ya da "".
func checkText(devname, note string) string {
	switch {
	case utf8.RuneCountInString(devname) > maxDevnameLen:
		return "cihaz adı en çok 128 karakter olmalı"
	case utf8.RuneCountInString(note) > maxNoteLen:
		return "not en çok 512 karakter olmalı"
	}
	return ""
}

func (s *server) devicesCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DevID    string `json:"devid"`
		SourceIP string `json:"source_ip"`
		DevName  string `json:"devname"`
		Note     string `json:"note"`
		Status   string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	status := body.Status
	switch status {
	case "":
		status = "active"
	case "active", "blocked":
	default:
		writeError(w, http.StatusBadRequest, "durum active veya blocked olmalı")
		return
	}
	devid, ipStr := strings.TrimSpace(body.DevID), strings.TrimSpace(body.SourceIP)
	if devid == "" && ipStr == "" {
		writeError(w, http.StatusBadRequest, "cihaz kimliği veya kaynak IP gerekli")
		return
	}
	// Kimlik alanına adres yazılmışsa kayıt IP iledir; seri numarası sanılırsa logları reddedilirdi.
	if a, err := netip.ParseAddr(devid); err == nil {
		devid = ""
		if ipStr == "" {
			ipStr = a.String()
		}
	}
	var ip netip.Addr
	if ipStr != "" {
		a, err := netip.ParseAddr(ipStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "geçersiz IP adresi")
			return
		}
		ip = a.WithZone("").Unmap()
	}
	if devid == "" {
		devid = "ip:" + ip.String()
	} else if devid == "unknown" || strings.HasPrefix(devid, "ip:") || len(devid) > maxDevidLen {
		writeError(w, http.StatusBadRequest, "geçersiz cihaz kimliği")
		return
	}
	if msg := checkText(body.DevName, body.Note); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	ctx, cancel := s.ctx(r)
	defer cancel()
	if _, exists, err := s.Devices.Get(ctx, devid); err != nil {
		s.fail(w, r, err)
		return
	} else if exists {
		writeError(w, http.StatusConflict, "cihaz zaten kayıtlı")
		return
	}
	note(r).target = devid
	note(r).diff(nil, map[string]string{"devname": body.DevName, "note": body.Note, "status": status})
	m := store.DeviceMeta{DevID: devid, SourceIP: ip, DevName: body.DevName, Note: body.Note, Status: status, Origin: "manual"}
	if err := s.Devices.Put(ctx, m); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, envelope{Data: map[string]string{"devid": devid}})
}

// deviceFields işlem kaydında karşılaştırılan alanlardır.
func deviceFields(m store.DeviceMeta) map[string]string {
	return map[string]string{"devname": m.DevName, "note": m.Note, "status": m.Status}
}

func (s *server) devicesPatch(w http.ResponseWriter, r *http.Request) {
	devid := r.PathValue("devid")
	var body struct {
		DevName *string `json:"devname"`
		Note    *string `json:"note"`
		Status  *string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Status != nil && *body.Status != "active" && *body.Status != "blocked" {
		writeError(w, http.StatusBadRequest, "durum active veya blocked olmalı")
		return
	}
	var dn, nt string
	if body.DevName != nil {
		dn = *body.DevName
	}
	if body.Note != nil {
		nt = *body.Note
	}
	if msg := checkText(dn, nt); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	ctx, cancel := s.ctx(r)
	defer cancel()
	m, found, err := s.Devices.Get(ctx, devid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "cihaz bulunamadı")
		return
	}
	was := deviceFields(m)
	if body.DevName != nil {
		m.DevName = *body.DevName
	}
	if body.Note != nil {
		m.Note = *body.Note
	}
	if body.Status != nil {
		m.Status = *body.Status
	}
	note(r).diff(was, deviceFields(m))
	if err := s.Devices.Put(ctx, m); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) devicesDelete(w http.ResponseWriter, r *http.Request) {
	devid := r.PathValue("devid")
	q := r.URL.Query()
	purge := q.Get("purge") == "1"
	if purge && q.Get("confirm") != devid {
		writeError(w, http.StatusBadRequest, "onay için cihaz kimliğini yazın")
		return
	}
	s.devMu.Lock()
	defer s.devMu.Unlock()
	ctx, cancel := s.ctx(r)
	defer cancel()
	m, found, err := s.Devices.Get(ctx, devid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "cihaz bulunamadı")
		return
	}
	note(r).set("devname", m.DevName)
	if purge {
		note(r).set("purge", "true")
	}
	// Önce temizlik: başarısız olursa kayıt durur ve yeniden denenebilir.
	if purge {
		if err := s.Devices.Purge(ctx, devid, m.SourceIP); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if err := s.Devices.Delete(ctx, devid); err != nil {
		s.fail(w, r, err)
		return
	}
	if !purge {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
