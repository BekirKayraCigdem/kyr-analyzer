package parser

import (
	"bytes"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/model"
)

var minValidTs = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// maxTsAge Received'dan bu kadar eski zaman damgaları geçersiz sayılır (saat hatası).
const maxTsAge = 30 * 24 * time.Hour

func str(f func(*model.Log) *string) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool { *f(l) = v; return true }
}

func u32(f func(*model.Log) *uint32) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return false
		}
		*f(l) = uint32(n)
		return true
	}
}

func u16(f func(*model.Log) *uint16) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool {
		n, err := strconv.ParseUint(v, 10, 16)
		if err != nil {
			return false
		}
		*f(l) = uint16(n)
		return true
	}
}

func u8(f func(*model.Log) *uint8) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool {
		n, err := strconv.ParseUint(v, 10, 8)
		if err != nil {
			return false
		}
		*f(l) = uint8(n)
		return true
	}
}

func u64(f func(*model.Log) *uint64) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return false
		}
		*f(l) = n
		return true
	}
}

func addr(f func(*model.Log) *netip.Addr) func(*model.Log, string) bool {
	return func(l *model.Log, v string) bool {
		a, err := netip.ParseAddr(v)
		if err != nil {
			return false
		}
		*f(l) = a
		return true
	}
}

// fieldSetters FortiGate anahtarını model.Log alanına eşler. false dönerse
// değer Extra'ya yazılır. Not: FortiGate "transport" anahtarı NAT portudur
// (TransPort), syslog taşıması değil.
var fieldSetters = map[string]func(*model.Log, string) bool{
	"devid":       str(func(l *model.Log) *string { return &l.DevID }),
	"devname":     str(func(l *model.Log) *string { return &l.DevName }),
	"vd":          str(func(l *model.Log) *string { return &l.VD }),
	"logid":       str(func(l *model.Log) *string { return &l.LogID }),
	"type":        str(func(l *model.Log) *string { return &l.Type }),
	"subtype":     str(func(l *model.Log) *string { return &l.Subtype }),
	"level":       str(func(l *model.Log) *string { return &l.Level }),
	"action":      str(func(l *model.Log) *string { return &l.Action }),
	"policyname":  str(func(l *model.Log) *string { return &l.PolicyName }),
	"poluuid":     str(func(l *model.Log) *string { return &l.PolUUID }),
	"service":     str(func(l *model.Log) *string { return &l.Service }),
	"srcintf":     str(func(l *model.Log) *string { return &l.SrcIntf }),
	"dstintf":     str(func(l *model.Log) *string { return &l.DstIntf }),
	"srcintfrole": str(func(l *model.Log) *string { return &l.SrcIntfRole }),
	"dstintfrole": str(func(l *model.Log) *string { return &l.DstIntfRole }),
	"srccountry":  str(func(l *model.Log) *string { return &l.SrcCountry }),
	"dstcountry":  str(func(l *model.Log) *string { return &l.DstCountry }),
	"app":         str(func(l *model.Log) *string { return &l.App }),
	"appcat":      str(func(l *model.Log) *string { return &l.AppCat }),
	"user":        str(func(l *model.Log) *string { return &l.User }),
	"hostname":    str(func(l *model.Log) *string { return &l.Hostname }),
	"url":         str(func(l *model.Log) *string { return &l.URL }),
	"attack":      str(func(l *model.Log) *string { return &l.Attack }),
	"severity":    str(func(l *model.Log) *string { return &l.Severity }),
	"virus":       str(func(l *model.Log) *string { return &l.Virus }),
	"crlevel":     str(func(l *model.Log) *string { return &l.CRLevel }),
	"msg":         str(func(l *model.Log) *string { return &l.Msg }),
	"trandisp":    str(func(l *model.Log) *string { return &l.TranDisp }),

	"policyid": u32(func(l *model.Log) *uint32 { return &l.PolicyID }),
	"duration": u32(func(l *model.Log) *uint32 { return &l.Duration }),
	"crscore":  u32(func(l *model.Log) *uint32 { return &l.CRScore }),
	"craction": u32(func(l *model.Log) *uint32 { return &l.CRAction }),

	"srcip":   addr(func(l *model.Log) *netip.Addr { return &l.SrcIP }),
	"dstip":   addr(func(l *model.Log) *netip.Addr { return &l.DstIP }),
	"transip": addr(func(l *model.Log) *netip.Addr { return &l.TransIP }),

	"srcport":   u16(func(l *model.Log) *uint16 { return &l.SrcPort }),
	"dstport":   u16(func(l *model.Log) *uint16 { return &l.DstPort }),
	"transport": u16(func(l *model.Log) *uint16 { return &l.TransPort }),

	"proto": u8(func(l *model.Log) *uint8 { return &l.Proto }),

	"sentbyte":  u64(func(l *model.Log) *uint64 { return &l.SentByte }),
	"rcvdbyte":  u64(func(l *model.Log) *uint64 { return &l.RcvdByte }),
	"sentpkt":   u64(func(l *model.Log) *uint64 { return &l.SentPkt }),
	"rcvdpkt":   u64(func(l *model.Log) *uint64 { return &l.RcvdPkt }),
	"sessionid": u64(func(l *model.Log) *uint64 { return &l.SessionID }),
	"sentdelta": u64(func(l *model.Log) *uint64 { return &l.SentDelta }),
	"rcvddelta": u64(func(l *model.Log) *uint64 { return &l.RcvdDelta }),
}

// timeKeys zaman hesabında tüketilen, Extra'ya gitmeyen anahtarlardır.
var timeKeys = map[string]bool{"date": true, "time": true, "tz": true, "eventtime": true}

// Parse bir syslog mesajını model.Log'a çevirir; hata döndürmez. Marka satırın biçiminden anlaşılır:
// Palo Alto satırı parsePAN'a gider, kalan her şey FortiGate sayılır. Ayrıştırılamazsa
// ya da satırda type yoksa (FortiGate dışı kaynak ya da yarım satır) Type="unparsed" olur.
// Zaman yoksa veya geçersizse (gelecekte >1 sa, 2000 öncesi, Received'dan >30 gün
// eski) Ts=Received olur. Extra boşsa nil'dir.
func Parse(msg model.Message, defaultLoc *time.Location) model.Log {
	recv := msg.Received.UTC().Truncate(time.Millisecond)
	l := model.Log{
		Ts:         recv,
		ReceivedAt: recv,
		SourceIP:   msg.Source,
		Transport:  msg.Transport,
		Raw:        string(bytes.TrimRight(msg.Data, "\r\n\x00")),
	}
	if parsePAN(&l, recv, defaultLoc) {
		return l
	}
	kv, err := ParseKV(msg.Data)
	if err != nil {
		l.Type = "unparsed"
		return l
	}
	haveSentDelta, haveRcvdDelta := false, false
	for k, v := range kv {
		if timeKeys[k] {
			continue
		}
		if set, ok := fieldSetters[k]; ok && set(&l, v) {
			switch k {
			case "sentdelta":
				haveSentDelta = true
			case "rcvddelta":
				haveRcvdDelta = true
			}
			continue
		}
		if l.Extra == nil {
			l.Extra = make(map[string]string)
		}
		l.Extra[k] = v
	}
	if !haveSentDelta {
		l.SentDelta = l.SentByte
	}
	if !haveRcvdDelta {
		l.RcvdDelta = l.RcvdByte
	} // Yalnız trafik kaydı satıra ait bayt taşır (tunnel-stats birikimlidir, UTM aynı baytı yineler).
	if l.Type != "traffic" {
		l.SentDelta, l.RcvdDelta = 0, 0
	}

	// FortiGate satırı her zaman type taşır. type yoksa kayıt ya FortiGate değildir ya da bağlantı satırın
	// ortasında kopmuştur; yarım kalan seri numarası ayrı bir cihaz sanılmasın diye devid de alınmaz.
	if l.Type == "" {
		l.Type, l.DevID = "unparsed", ""
	} else {
		l.Vendor = model.VendorFortinet
	}

	ts, orig, ok := computeTs(kv, defaultLoc)
	setTs(&l, recv, ts, orig, ok)
	return l
}

// setTs zamanı geçerliyse kayda yazar; geçersizse özgün değeri Extra'da saklar ve alınma anı kalır.
func setTs(l *model.Log, recv, ts time.Time, orig string, ok bool) {
	switch {
	case !ok && orig == "":
		// zaman bilgisi hiç yok: Ts = Received
	case !ok || ts.After(recv.Add(time.Hour)) || ts.Before(minValidTs) || ts.Before(recv.Add(-maxTsAge)):
		if l.Extra == nil {
			l.Extra = make(map[string]string)
		}
		l.Extra["ts_invalid"] = orig
	default:
		l.Ts = ts
	}
}

// computeTs zamanı hesaplar. orig, geçersizlik durumunda raporlanacak özgün
// değerdir (eventtime, yoksa "date time"); hiç zaman alanı yoksa boştur.
func computeTs(kv map[string]string, loc *time.Location) (ts time.Time, orig string, ok bool) {
	if et := kv["eventtime"]; et != "" {
		orig = et
		if n, err := strconv.ParseInt(et, 10, 64); err == nil && n > 0 {
			switch {
			case len(et) <= 11:
				ts = time.Unix(n, 0)
			case len(et) <= 14:
				ts = time.UnixMilli(n)
			case len(et) <= 17:
				ts = time.UnixMicro(n)
			default:
				ts = time.Unix(0, n)
			}
			return ts.UTC().Truncate(time.Millisecond), orig, true
		}
	}
	d, t := kv["date"], kv["time"]
	if d == "" || t == "" {
		return time.Time{}, orig, false
	}
	if orig == "" {
		orig = d + " " + t
	}
	use := loc
	if use == nil {
		use = time.UTC
	}
	if z, zok := parseTZ(kv["tz"]); zok {
		use = z
	}
	p, err := time.ParseInLocation("2006-01-02 15:04:05", d+" "+t, use)
	if err != nil {
		return time.Time{}, orig, false
	}
	return p.UTC().Truncate(time.Millisecond), orig, true
}

// parseTZ "+0300", "-0500" veya "+03:00" biçimlerini çözer.
func parseTZ(s string) (*time.Location, bool) {
	if len(s) == 6 && s[3] == ':' {
		s = s[:3] + s[4:]
	}
	if len(s) != 5 || (s[0] != '+' && s[0] != '-') {
		return nil, false
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	if err1 != nil || err2 != nil || h > 14 || m > 59 || strings.ContainsAny(s[1:], "+-") {
		return nil, false
	}
	off := h*3600 + m*60
	if s[0] == '-' {
		off = -off
	}
	return time.FixedZone(s, off), true
}
