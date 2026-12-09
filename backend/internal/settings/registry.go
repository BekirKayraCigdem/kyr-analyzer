// Package settings, ayar kayıt defterini (tek kaynak) ve ClickHouse'taki
// settings tablosuna dayanan depoyu içerir.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type Kind string

const (
	KindInt   Kind = "int"
	KindBool  Kind = "bool"
	KindEnum  Kind = "enum"
	KindRules Kind = "rules"
)

type EnumOpt struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Rule bir filtre kuralıdır: alanların en az biri dolu olmalıdır.
type Rule struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Action  string `json:"action"`
}

// MaxRules filters.rules için kural sayısı üst sınırıdır.
const MaxRules = 50

type Def struct {
	Key, Module, Label, Help string
	Kind                     Kind
	Default                  any
	Advanced                 bool
	Enum                     []EnumOpt
	Min, Max                 *int64
	Unit                     string
	Validate                 func(any) error
}

type Values map[string]any

// Defs kayıt sırasıyla tanımları döner (kopya).
func Defs() []Def {
	out := make([]Def, len(defs))
	for i, d := range defs {
		d.Enum = append([]EnumOpt(nil), d.Enum...)
		if d.Min != nil {
			m := *d.Min
			d.Min = &m
		}
		if d.Max != nil {
			m := *d.Max
			d.Max = &m
		}
		out[i] = d
	}
	return out
}

func Lookup(key string) (Def, bool) {
	for _, d := range defs {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// Defaults tüm tanımların varsayılan değerlerini döner.
func Defaults() Values {
	v := make(Values, len(defs))
	for _, d := range defs {
		if r, ok := d.Default.([]Rule); ok {
			v[d.Key] = append([]Rule{}, r...)
			continue
		}
		v[d.Key] = d.Default
	}
	return v
}

// Merge varsayılanların üzerine kayıtlı değerleri yazar; defaults'ta olmayan
// (bilinmeyen) anahtarlar atlanır. Girdileri değiştirmez.
func Merge(defaults, stored Values) Values {
	out := make(Values, len(defaults))
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range stored {
		if _, ok := defaults[k]; ok {
			out[k] = v
		}
	}
	return out
}

// Normalize ham JSON'u anahtarın tipine çevirir ve doğrular. Dönen tipler:
// KindInt int64, KindBool bool, KindEnum string, KindRules []Rule.
// Hata iletileri Türkçedir ve anahtar adını içermez (API "<anahtar>: " ekler).
func Normalize(key string, raw json.RawMessage) (any, error) {
	d, ok := Lookup(key)
	if !ok {
		return nil, errors.New("bilinmeyen ayar")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, errors.New("geçersiz JSON değeri")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("geçersiz JSON değeri")
	}
	var out any
	switch d.Kind {
	case KindInt:
		n, ok := v.(json.Number)
		if !ok {
			return nil, errors.New("tam sayı olmalı")
		}
		i, err := n.Int64()
		if err != nil {
			return nil, errors.New("tam sayı olmalı")
		}
		if d.Min != nil && i < *d.Min || d.Max != nil && i > *d.Max {
			return nil, rangeErr(d)
		}
		out = i
	case KindBool:
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("true ya da false olmalı")
		}
		out = b
	case KindEnum:
		s, ok := v.(string)
		if !ok {
			return nil, enumErr(d)
		}
		found := false
		for _, o := range d.Enum {
			if o.Value == s {
				found = true
			}
		}
		if !found {
			return nil, enumErr(d)
		}
		out = s
	case KindRules:
		rules, err := decodeRules(raw)
		if err != nil {
			return nil, err
		}
		out = rules
	default:
		return nil, errors.New("desteklenmeyen tip")
	}
	if d.Validate != nil {
		if err := d.Validate(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeRules(raw json.RawMessage) ([]Rule, error) {
	if string(bytes.TrimSpace(raw)) == "null" {
		return []Rule{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var rules []Rule
	if err := dec.Decode(&rules); err != nil {
		return nil, errors.New("kural listesi olmalı: [{type, subtype, action}]")
	}
	if rules == nil {
		rules = []Rule{}
	}
	return rules, nil
}

func validateRules(v any) error {
	rules, _ := v.([]Rule)
	if len(rules) > MaxRules {
		return fmt.Errorf("en fazla %d kural olabilir", MaxRules)
	}
	for i, r := range rules {
		if r.Type == "" && r.Subtype == "" && r.Action == "" {
			return fmt.Errorf("%d. kural boş: tip, alt tip ya da aksiyondan en az biri dolu olmalı", i+1)
		}
	}
	return nil
}

func rangeErr(d Def) error {
	u := ""
	if d.Unit != "" {
		u = " " + d.Unit
	}
	switch {
	case d.Min != nil && d.Max != nil:
		return fmt.Errorf("%d ile %d%s arasında olmalı", *d.Min, *d.Max, u)
	case d.Min != nil:
		return fmt.Errorf("en az %d%s olmalı", *d.Min, u)
	default:
		return fmt.Errorf("en fazla %d%s olmalı", *d.Max, u)
	}
}

func enumErr(d Def) error {
	s := ""
	for i, o := range d.Enum {
		if i > 0 {
			s += ", "
		}
		s += o.Value
	}
	return fmt.Errorf("geçerli değerlerden biri olmalı: %s", s)
}
