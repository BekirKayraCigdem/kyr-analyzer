package api

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"kyr-analyzer/backend/internal/geoip"
)

// GeoUpdater IP veritabanı güncelleyicisidir; *geoip.Updater uygular.
type GeoUpdater interface {
	Status() geoip.Status
	Start(ctx context.Context) error
	Upload(ctx context.Context, name string, r io.Reader) error
	City() *geoip.CityDB
}

var _ GeoUpdater = (*geoip.Updater)(nil)

// maxGeoUpload yüklenebilecek en büyük gövdedir (dosya 300 MiB + multipart çerçevesi).
const maxGeoUpload = 300<<20 + 1<<20

func (s *server) geoipNone(w http.ResponseWriter) bool {
	if s.GeoIP == nil {
		writeError(w, http.StatusServiceUnavailable, "IP veritabanı güncelleyicisi kapalı")
		return true
	}
	return false
}

func (s *server) geoipStatus(w http.ResponseWriter, r *http.Request) {
	if s.geoipNone(w) {
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: s.GeoIP.Status()})
}

func (s *server) geoipUpdate(w http.ResponseWriter, r *http.Request) {
	if s.geoipNone(w) {
		return
	}
	if err := s.GeoIP.Start(r.Context()); err != nil {
		if errors.Is(err, geoip.ErrNotReady) {
			writeError(w, http.StatusServiceUnavailable, "IP veritabanı hazır değil")
			return
		}
		if errors.Is(err, geoip.ErrBusy) {
			writeError(w, http.StatusConflict, "Güncelleme zaten sürüyor")
			return
		}
		s.Log.Error("geoip güncellemesi başlatılamadı", "err", err)
		writeError(w, http.StatusInternalServerError, "iç hata")
		return
	}
	writeJSON(w, http.StatusAccepted, envelope{Data: map[string]bool{"started": true}})
}

func (s *server) geoipUpload(w http.ResponseWriter, r *http.Request) {
	if s.geoipNone(w) {
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		writeError(w, http.StatusBadRequest, "multipart/form-data bekleniyor")
		return
	}
	// Büyük yükleme sunucunun 15 sn ReadTimeout / 60 sn WriteTimeout sınırlarına takılmasın.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	r.Body = http.MaxBytesReader(w, r.Body, maxGeoUpload)

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart/form-data bekleniyor")
		return
	}
	for {
		p, err := mr.NextPart()
		if err != nil {
			s.geoipUploadFail(w, r, err, "Dosya alanı (file) gerekli")
			return
		}
		if p.FormName() != "file" || p.FileName() == "" {
			continue
		}
		if err := s.GeoIP.Upload(r.Context(), p.FileName(), p); err != nil {
			s.geoipUploadFail(w, r, err, "")
			return
		}
		writeJSON(w, http.StatusOK, envelope{Data: s.GeoIP.Status()})
		return
	}
}

func (s *server) geoipUploadFail(w http.ResponseWriter, r *http.Request, err error, missing string) {
	var ve *geoip.ValidationError
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &mbe):
		writeError(w, http.StatusRequestEntityTooLarge, "Dosya çok büyük (en fazla 300 MiB)")
	case errors.Is(err, geoip.ErrBadName):
		writeError(w, http.StatusBadRequest, "Dosya adı tanınmadı (dbip-…-lite-YYYY-AA biçiminde olmalı)")
	case errors.Is(err, geoip.ErrNotReady):
		writeError(w, http.StatusServiceUnavailable, "IP veritabanı hazır değil")
	case errors.Is(err, geoip.ErrBusy):
		writeError(w, http.StatusConflict, "Güncelleme zaten sürüyor")
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, "Dosya geçersiz: "+ve.Error())
	case errors.Is(err, io.EOF) && missing != "":
		writeError(w, http.StatusBadRequest, missing)
	default:
		s.Log.Error("geoip yüklemesi başarısız", "err", err)
		writeError(w, http.StatusInternalServerError, "İçe aktarma başarısız: "+err.Error())
	}
}
