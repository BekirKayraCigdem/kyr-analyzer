// Package prefs kullanıcı tercihlerinin (Genel Bakış widget düzeni) doğrulamasını yapar.
package prefs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"
)

const (
	// MaxBytes düzen gövdesinin üst sınırıdır.
	MaxBytes = 16384
	// MaxWidgets bir düzendeki en çok widget sayısıdır.
	MaxWidgets = 30

	maxTitleRunes = 60
	layoutVersion = 1
)

// ValidationError düzenin neden reddedildiğini Türkçe anlatır.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func bad(format string, a ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, a...)}
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

var (
	widths   = []int{4, 6, 12}
	limits   = []int{5, 10, 20}
	topDims  = []string{"srcip", "dstip", "app", "appcat", "srccountry", "dstcountry", "action", "type", "subtype", "devid", "vd"}
	metrics  = []string{"logs", "sessions", "bytes"}
	thrDims  = []string{"signature", "srcip", "dstip", "severity", "subtype"}
	thrKinds = []string{"attack", "policy"}
	recLimit = []int{10, 20}
)

// optSpec bir widget türünün izinli opts anahtarlarıdır (anahtar -> izinli değerler).
type optSpec struct {
	strs map[string][]string
	nums map[string][]int
}

var widgetTypes = map[string]optSpec{
	"kpis": {}, "events": {}, "actions": {}, "logtabs": {}, "devices": {}, "system": {}, "map": {}, "attacks": {},
	"top":      {strs: map[string][]string{"dim": topDims, "metric": metrics}, nums: map[string][]int{"limit": limits}},
	"threats":  {strs: map[string][]string{"dim": thrDims, "kind": thrKinds}, nums: map[string][]int{"limit": limits}},
	"web":      {strs: map[string][]string{"dim": {"site", "who", "cat"}}, nums: map[string][]int{"limit": limits}},
	"people":   {strs: map[string][]string{"kind": thrKinds}, nums: map[string][]int{"limit": limits}},
	"timeline": {strs: map[string][]string{"kind": thrKinds}},
	"risk":     {nums: map[string][]int{"limit": limits}},
	"anoms":    {nums: map[string][]int{"limit": limits}},
	"bans":     {nums: map[string][]int{"limit": limits}},
	"recent":   {nums: map[string][]int{"limit": recLimit}},
}

// objectKeys ham nesneyi çözer ve anahtarların tam eşleşmesini (büyük/küçük harf duyarlı) denetler.
func objectKeys(raw json.RawMessage, what string, allowed ...string) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, bad("%s nesne olmalı", what)
	}
	for k := range m {
		if !slices.Contains(allowed, k) {
			return nil, bad("%s içinde bilinmeyen alan: %s", what, k)
		}
	}
	return m, nil
}

// ValidateOverview Genel Bakış düzeni JSON'unu doğrular; hata *ValidationError'dır.
func ValidateOverview(raw []byte) error {
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&top); err != nil || top == nil {
		return bad("Düzen geçerli bir JSON nesnesi değil")
	}
	if dec.More() {
		return bad("Düzen geçerli bir JSON nesnesi değil")
	}
	top, err := objectKeys(raw, "düzen", "v", "widgets")
	if err != nil {
		return err
	}
	var v int
	if json.Unmarshal(top["v"], &v) != nil || v != layoutVersion {
		return bad("Düzen sürümü desteklenmiyor")
	}
	wraw, ok := top["widgets"]
	if !ok {
		return bad("widgets alanı eksik")
	}
	var widgets []json.RawMessage
	if json.Unmarshal(wraw, &widgets) != nil || widgets == nil {
		return bad("widgets bir dizi olmalı")
	}
	if len(widgets) > MaxWidgets {
		return bad("En çok %d widget olabilir", MaxWidgets)
	}
	seen := map[string]bool{}
	for i, w := range widgets {
		if err := validateWidget(w, i+1, seen); err != nil {
			return err
		}
	}
	return nil
}

func validateWidget(raw json.RawMessage, n int, seen map[string]bool) error {
	m, err := objectKeys(raw, fmt.Sprintf("%d. widget", n), "id", "type", "w", "title", "opts")
	if err != nil {
		return err
	}
	var id, typ string
	if json.Unmarshal(m["id"], &id) != nil || !idRe.MatchString(id) {
		return bad("%d. widget: geçersiz kimlik", n)
	}
	if seen[id] {
		return bad("%d. widget: kimlik yinelenmiş: %s", n, id)
	}
	seen[id] = true
	if json.Unmarshal(m["type"], &typ) != nil {
		return bad("%d. widget: geçersiz tür", n)
	}
	spec, ok := widgetTypes[typ]
	if !ok {
		return bad("%d. widget: bilinmeyen tür: %s", n, typ)
	}
	var w int
	if json.Unmarshal(m["w"], &w) != nil || !slices.Contains(widths, w) {
		return bad("%d. widget: genişlik 4, 6 veya 12 olmalı", n)
	}
	if t, ok := m["title"]; ok {
		var title string
		if json.Unmarshal(t, &title) != nil || utf8.RuneCountInString(title) > maxTitleRunes {
			return bad("%d. widget: başlık en çok %d karakter olabilir", n, maxTitleRunes)
		}
	}
	if o, ok := m["opts"]; ok && !bytes.Equal(bytes.TrimSpace(o), []byte("null")) {
		return validateOpts(o, spec, n, typ)
	}
	return nil
}

func validateOpts(raw json.RawMessage, spec optSpec, n int, typ string) error {
	allowed := make([]string, 0, len(spec.strs)+len(spec.nums))
	for k := range spec.strs {
		allowed = append(allowed, k)
	}
	for k := range spec.nums {
		allowed = append(allowed, k)
	}
	m, err := objectKeys(raw, fmt.Sprintf("%d. widget seçenekleri", n), allowed...)
	if err != nil {
		return err
	}
	for k, val := range m {
		if ok, isStr := spec.strs[k]; isStr {
			var s string
			if json.Unmarshal(val, &s) != nil || !slices.Contains(ok, s) {
				return bad("%d. widget (%s): geçersiz %s değeri", n, typ, k)
			}
			continue
		}
		var x int
		if json.Unmarshal(val, &x) != nil || !slices.Contains(spec.nums[k], x) {
			return bad("%d. widget (%s): geçersiz %s değeri", n, typ, k)
		}
	}
	return nil
}
