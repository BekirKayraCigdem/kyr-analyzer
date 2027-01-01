// Package query HTTP sorgu parametrelerini doğrulanmış bir Filter'a çevirir
// ve ham tablo / rollup tablosu seçimini yapar. Saf pakettir: G/Ç yok.
package query

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxRange     = 731 * 24 * time.Hour
	futureSlack  = time.Minute
	defaultRange = time.Hour
	maxQLen      = 256
)

// Error kullanıcıya gösterilebilir doğrulama hatasıdır; handler 400'e çevirir.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func errf(msg string) error { return &Error{Msg: msg} }

// FieldCond tek alan koşuludur: Values kendi aralarında OR, farklı koşullar AND.
type FieldCond struct {
	Field  string
	Negate bool
	Values []string
}

// Filter doğrulanmış istek filtresidir. From/To UTC, To hariçtir.
type Filter struct {
	From, To                    time.Time
	Devids, VDs, Types, Actions []string
	Fields                      []FieldCond
	Q                           string
	Who                         string // kullanıcı (küçük harf); adı yoksa kaynak adres
	Asked                       *Span  // Snap öncesi istenen aralık; Top kenar saatleri bununla kesinleştirir
	Threats                     string // güvenlik kaydı türü: "" (süzme), ThreatsAll, ThreatsAttack, ThreatsPolicy
}

// Güvenlik (utm) kaydı türleri; izin verilen web/DNS/uygulama kayıtları hiçbirine girmez.
const (
	ThreatsAll    = "1"
	ThreatsAttack = "attack" // IPS, virüs, anomali, WAF
	ThreatsPolicy = "policy" // kalanlar: web süzgeci, uygulama denetimi, DNS, SSL, dosya süzgeci...
)

// Span bir zaman aralığıdır: From dahil, To hariç.
type Span struct{ From, To time.Time }

// RawOnly rollup tablolarıyla karşılanamayan (ham tablo gerektiren) filtre mi.
func (f Filter) RawOnly() bool { return len(f.Fields) > 0 || f.Q != "" || f.Who != "" }

type fieldKind int

const (
	kindString fieldKind = iota
	kindIP
	kindUint
	kindCC // 2 harf ülke kodu (büyük harfe çevrilir)
)

// bits yalnızca kindUint için tip genişliğidir.
type fieldSpec struct {
	kind fieldKind
	bits int
}

var allowedFields = map[string]fieldSpec{}

func init() {
	for _, n := range strings.Fields(`action type logid subtype level policyname service srcintf dstintf
		srcintfrole dstintfrole srccountry dstcountry app appcat user hostname url attack severity virus
		crlevel trandisp`) {
		allowedFields[n] = fieldSpec{kind: kindString}
	}
	for _, n := range []string{"srcip", "dstip", "transip", "source_ip"} {
		allowedFields[n] = fieldSpec{kind: kindIP}
	}
	allowedFields["policyid"] = fieldSpec{kindUint, 32}
	allowedFields["srcport"] = fieldSpec{kindUint, 16}
	allowedFields["dstport"] = fieldSpec{kindUint, 16}
	allowedFields["trans_port"] = fieldSpec{kindUint, 16}
	allowedFields["proto"] = fieldSpec{kindUint, 8}
	allowedFields["sessionid"] = fieldSpec{kindUint, 64}
	// Sanal alanlar (store.virtualCols ile aynı adlar). src_org/dst_org/raw_head süzülemez.
	allowedFields["src_cc"] = fieldSpec{kind: kindCC}
	allowedFields["dst_cc"] = fieldSpec{kind: kindCC}
	allowedFields["src_asn"] = fieldSpec{kindUint, 32}
	allowedFields["dst_asn"] = fieldSpec{kindUint, 32}
	for _, k := range ExtraKeys {
		allowedFields["extra."+k] = fieldSpec{kind: kindString}
	}
}

// ExtraKeys extra map'inden sanal alan olarak açılan sabit anahtarlardır
// (VPN sekmesi).
var ExtraKeys = strings.Fields("vpntunnel tunnelid tunneltype remip locip xauthuser xauthgroup assignip status reason")

// Parse sorgu parametrelerini doğrular. Hatalar *Error döner.
func Parse(v url.Values, now time.Time) (Filter, error) {
	now = now.UTC()
	var f Filter

	to := now
	if s := v.Get("to"); s != "" {
		t, err := parseTime(s)
		if err != nil {
			return f, errf("geçersiz to değeri")
		}
		to = t
	}
	if max := now.Add(futureSlack); to.After(max) {
		to = max
	}
	from := to.Add(-defaultRange)
	if s := v.Get("from"); s != "" {
		t, err := parseTime(s)
		if err != nil {
			return f, errf("geçersiz from değeri")
		}
		from = t
	}
	if !from.Before(to) {
		return f, errf("from, to'dan küçük olmalı")
	}
	if to.Sub(from) > maxRange {
		return f, errf("aralık en fazla 731 gün olabilir")
	}
	f.From, f.To = from, to

	f.Devids = v["devid"]
	f.VDs = v["vd"]
	f.Types = v["type"]
	f.Actions = v["action"]
	switch f.Threats = v.Get("threats"); f.Threats {
	case "", ThreatsAll, ThreatsAttack, ThreatsPolicy:
	default:
		return f, errf("threats must be 1, attack or policy")
	}
	if f.Who = strings.ToLower(strings.TrimSpace(v.Get("who"))); len(f.Who) > maxQLen {
		return f, errf("value is too long")
	}

	for _, raw := range v["f"] {
		if err := f.addField(raw); err != nil {
			return Filter{}, err
		}
	}

	q := strings.TrimSpace(v.Get("q"))
	if utf8.RuneCountInString(q) > maxQLen {
		return Filter{}, errf("q en fazla 256 karakter olabilir")
	}
	f.Q = q
	return f, nil
}

func parseTime(s string) (time.Time, error) {
	digits := s != ""
	for _, c := range s {
		if c < '0' || c > '9' {
			digits = false
			break
		}
	}
	if digits {
		ms, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, err
		}
		return time.UnixMilli(ms).UTC(), nil
	}
	t, err := time.Parse(time.RFC3339Nano, s) // RFC3339'ı da kabul eder
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func (f *Filter) addField(raw string) error {
	name, val, ok := strings.Cut(raw, ":")
	if !ok {
		return errf("geçersiz f değeri: alan:değer biçiminde olmalı")
	}
	negate := false
	if strings.HasSuffix(name, "!") {
		negate = true
		name = strings.TrimSuffix(name, "!")
	}
	spec, ok := allowedFields[name]
	if !ok {
		return errf("bilinmeyen alan: " + name)
	}
	if val == "" {
		return errf("boş değer: " + name)
	}
	switch spec.kind {
	case kindIP:
		if _, err := netip.ParsePrefix(val); err != nil {
			if _, err := netip.ParseAddr(val); err != nil {
				return errf("geçersiz IP veya CIDR: " + name)
			}
		}
	case kindUint:
		if _, err := strconv.ParseUint(val, 10, spec.bits); err != nil {
			return errf("geçersiz sayısal değer: " + name)
		}
	case kindCC:
		val = strings.ToUpper(val)
		if len(val) != 2 || val[0] < 'A' || val[0] > 'Z' || val[1] < 'A' || val[1] > 'Z' {
			return errf("geçersiz ülke kodu (2 harf): " + name)
		}
	}
	for i := range f.Fields {
		if c := &f.Fields[i]; c.Field == name && c.Negate == negate {
			c.Values = append(c.Values, val)
			return nil
		}
	}
	f.Fields = append(f.Fields, FieldCond{Field: name, Negate: negate, Values: []string{val}})
	return nil
}
