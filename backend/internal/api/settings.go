package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"

	"kyr-analyzer/backend/internal/settings"
)

// SettingsStore ayar okuma/yazma bağımlılığıdır; *settings.Store uygular.
type SettingsStore interface {
	Load(ctx context.Context) (settings.Values, error)
	Applied(ctx context.Context) (map[string]string, error)
	Put(ctx context.Context, changes map[string]any) error
}

var _ SettingsStore = (*settings.Store)(nil)

const maxSettingsBody = 64 << 10

const (
	diskCapKey = "retention.disk_cap_gb"
	gb         = 1_000_000_000
)

type defJSON struct {
	Key      string             `json:"key"`
	Module   string             `json:"module"`
	Label    string             `json:"label"`
	Help     string             `json:"help"`
	Kind     settings.Kind      `json:"kind"`
	Default  any                `json:"default"`
	Advanced bool               `json:"advanced"`
	Enum     []settings.EnumOpt `json:"enum"`
	Min      *int64             `json:"min"`
	Max      *int64             `json:"max"`
	Unit     string             `json:"unit"`
}

func (s *server) settingsSchema(w http.ResponseWriter, r *http.Request) {
	defs := settings.Defs()
	out := make([]defJSON, 0, len(defs))
	for _, d := range defs {
		if d.Enum == nil {
			d.Enum = []settings.EnumOpt{}
		}
		out = append(out, defJSON{d.Key, d.Module, d.Label, d.Help, d.Kind, d.Default, d.Advanced, d.Enum, d.Min, d.Max, d.Unit})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"defs": out, "presets": settings.ProfilePresets}})
}

func (s *server) settingsGet(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	vals, err := s.Settings.Load(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	applied, err := s.Settings.Applied(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if applied == nil {
		applied = map[string]string{}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"values": vals, "applied": applied}})
}

func (s *server) settingsPut(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "içerik türü application/json olmalı")
		return
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSettingsBody)).Decode(&body); err != nil || body == nil {
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return
	}
	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ctx, cancel := s.ctx(r)
	defer cancel()
	changes := make(map[string]any, len(body))
	for _, k := range keys {
		if _, ok := settings.Lookup(k); !ok {
			writeError(w, http.StatusBadRequest, "bilinmeyen ayar: "+k)
			return
		}
		v, err := settings.Normalize(k, body[k])
		if err != nil {
			writeError(w, http.StatusBadRequest, k+": "+err.Error())
			return
		}
		if k == diskCapKey {
			total, err := s.Store.DiskTotal(ctx)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if n := v.(int64); n < 1 || uint64(n) > total/gb {
				writeError(w, http.StatusBadRequest, k+": 1 ile disk toplamı arasında olmalı (en çok "+strconv.FormatUint(total/gb, 10)+" GB)")
				return
			}
		}
		changes[k] = v
	}
	// Eski değerler yalnız işlem kaydı içindir; okunamazsa ayar yine de yazılır.
	old := map[string]any{}
	if cur, err := s.Settings.Load(ctx); err == nil {
		for k := range changes {
			old[k] = cur[k]
		}
	}
	note(r).diff(old, changes)
	if err := s.Settings.Put(ctx, changes); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
