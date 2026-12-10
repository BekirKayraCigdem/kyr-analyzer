package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

const (
	// healthStale: sağlık dosyası bundan eskiyse süreç takılmış sayılır.
	healthStale = 60 * time.Second
	// writeStall: spool doluyken son başarılı yazım bundan eskiyse yazım takılmıştır.
	writeStall = 60 * time.Second
)

// Health collector'ın healthcheck için diske bıraktığı durumdur.
type Health struct {
	Updated     time.Time // pipeline nabzı (Pipeline.Heartbeat)
	LastWriteOK time.Time // son başarılı logs yazımı (sıfır: henüz yok)
	Started     time.Time // süreç başlangıcı
	SpoolBytes  int64
}

type healthJSON struct {
	Updated     int64 `json:"updated"`
	Started     int64 `json:"started"`
	LastWriteOK int64 `json:"last_write_ok"`
	SpoolBytes  int64 `json:"spool_bytes"`
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func fromMs(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

// WriteHealth dosyayı atomik yazar (tmp + rename).
func WriteHealth(path string, h Health) error {
	b, err := json.Marshal(healthJSON{Updated: ms(h.Updated), Started: ms(h.Started), LastWriteOK: ms(h.LastWriteOK), SpoolBytes: h.SpoolBytes})
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// CheckHealth sağlıklıysa nil, değilse nedenini Türkçe açıklayan hata döner.
func CheckHealth(path string, now time.Time) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("sağlık dosyası okunamadı: %w", err)
	}
	var j healthJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return fmt.Errorf("sağlık dosyası bozuk: %w", err)
	}
	h := Health{Updated: fromMs(j.Updated), Started: fromMs(j.Started), LastWriteOK: fromMs(j.LastWriteOK), SpoolBytes: j.SpoolBytes}
	if h.Updated.IsZero() || now.Sub(h.Updated) > healthStale {
		return errors.New("sağlık dosyası bayat: collector güncellemiyor")
	}
	// Spool boşsa sessizlik normaldir. Doluyken referans son başarılı yazımdır;
	// hiç yazım olmadıysa süreç başlangıcı (Started sıfırsa dayanak yok: geçer).
	ref := h.LastWriteOK
	if ref.IsZero() {
		ref = h.Started
	}
	if h.SpoolBytes > 0 && !ref.IsZero() && now.Sub(ref) > writeStall {
		return fmt.Errorf("spool birikiyor (%d bayt) ve %s'dir başarılı yazım yok",
			h.SpoolBytes, now.Sub(ref).Round(time.Second))
	}
	return nil
}
