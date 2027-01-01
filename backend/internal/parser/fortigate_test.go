package parser

import (
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

var testRecv = time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)

func msgOf(s string) model.Message {
	return model.Message{Data: []byte(s), Source: netip.MustParseAddr("192.0.2.1"), Received: testRecv, Transport: "udp"}
}

func istanbul(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Skipf("tzdata yok: %v", err)
	}
	return loc
}

func TestParse_RealTrafficForward(t *testing.T) {
	line := `<189>date=2026-12-08 time=15:45:43 devname="FortiGate-60F" devid="FGT60FTK00000001" eventtime=1796733943546445920 tz="+0300" logid="0000000013" type="traffic" subtype="forward" level="notice" vd="root" srcip=10.110.120.20 srcport=56058 srcintf="internal1" dstip=10.1.1.1 dstport=8443 dstintf="wan1" sessionid=1 proto=6 action="close" policyid=2 service="tcp/8443" sentbyte=10 rcvdbyte=20` + "\r\n"
	l := Parse(msgOf(line), time.UTC)
	if l.DevID != "FGT60FTK00000001" || l.DevName != "FortiGate-60F" || l.Type != "traffic" || l.Subtype != "forward" {
		t.Errorf("strings: %+v", l)
	}
	if l.SrcIP != netip.MustParseAddr("10.110.120.20") || l.DstPort != 8443 || l.Proto != 6 || l.PolicyID != 2 {
		t.Errorf("numbers: %+v", l)
	}
	want := time.Unix(0, 1796733943546445920).UTC().Truncate(time.Millisecond)
	if !l.Ts.Equal(want) {
		t.Errorf("Ts = %v, want %v", l.Ts, want)
	}
	if l.SourceIP != msgOf("").Source || l.Transport != "udp" || !l.ReceivedAt.Equal(testRecv) {
		t.Errorf("meta: %+v", l)
	}
	if strings.ContainsAny(l.Raw, "\r\n") || !strings.HasPrefix(l.Raw, "<189>") {
		t.Errorf("Raw = %q", l.Raw)
	}
}

func TestParse_EventtimeUnits(t *testing.T) {
	want := time.Unix(1796733943, 546000000).UTC()
	for _, et := range []string{"1796733943", "1796733943546", "1796733943546000", "1796733943546000000"} {
		l := Parse(msgOf(`<189>type="traffic" eventtime=`+et), time.UTC)
		got := l.Ts
		if et == "1796733943" {
			got = got.Truncate(time.Second)
			if !got.Equal(want.Truncate(time.Second)) {
				t.Errorf("%s: %v", et, got)
			}
			continue
		}
		if !got.Equal(want) {
			t.Errorf("%s: Ts = %v, want %v", et, got, want)
		}
		if _, ok := l.Extra["eventtime"]; ok {
			t.Errorf("eventtime leaked to Extra")
		}
	}
}

func TestParse_DateTimeTZ(t *testing.T) {
	want := time.Date(2026, 12, 8, 12, 45, 44, 0, time.UTC)
	for _, tz := range []string{`"+0300"`, `"+03:00"`} {
		l := Parse(msgOf(`<189>type="x" date=2026-12-08 time=15:45:44 tz=`+tz), time.UTC)
		if !l.Ts.Equal(want) {
			t.Errorf("tz %s: Ts = %v", tz, l.Ts)
		}
		if len(l.Extra) != 0 {
			t.Errorf("Extra = %v", l.Extra)
		}
	}
	l := Parse(msgOf(`<189>type="x" date=2026-12-08 time=07:45:44 tz="-0500"`), time.UTC)
	if !l.Ts.Equal(want) {
		t.Errorf("-0500: Ts = %v", l.Ts)
	}
}

func TestParse_DefaultTZ(t *testing.T) {
	want := time.Date(2026, 12, 8, 12, 45, 44, 0, time.UTC)
	l := Parse(msgOf(`<189>type="x" date=2026-12-08 time=15:45:44`), istanbul(t))
	if !l.Ts.Equal(want) {
		t.Errorf("Ts = %v, want %v", l.Ts, want)
	}
	l = Parse(msgOf(`<189>type="x" date=2026-12-08 time=15:45:44 tz="bogus"`), istanbul(t))
	if !l.Ts.Equal(want) {
		t.Errorf("bogus tz: Ts = %v", l.Ts)
	}
}

func TestParse_FutureClock(t *testing.T) {
	et := strconv.FormatInt(testRecv.Add(2*time.Hour).UnixNano(), 10)
	l := Parse(msgOf(`<189>type="x" eventtime=`+et), time.UTC)
	if !l.Ts.Equal(testRecv) || l.Extra["ts_invalid"] != et {
		t.Errorf("Ts=%v Extra=%v", l.Ts, l.Extra)
	}
	l = Parse(msgOf(`<189>type="x" date=1999-12-31 time=00:00:00 tz="+0000"`), time.UTC)
	if !l.Ts.Equal(testRecv) || l.Extra["ts_invalid"] != "1999-12-31 00:00:00" {
		t.Errorf("old: Ts=%v Extra=%v", l.Ts, l.Extra)
	}
	// +30 dk tolerans içinde
	et = strconv.FormatInt(testRecv.Add(30*time.Minute).UnixNano(), 10)
	l = Parse(msgOf(`<189>type="x" eventtime=`+et), time.UTC)
	if !l.Ts.Equal(testRecv.Add(30*time.Minute)) || l.Extra != nil {
		t.Errorf("tolerated: Ts=%v Extra=%v", l.Ts, l.Extra)
	}
}

func TestParse_UnknownFieldsToExtra(t *testing.T) {
	l := Parse(msgOf(`<189>type="traffic" foo=bar srcport=1 transport=443`), time.UTC)
	if l.Extra["foo"] != "bar" {
		t.Errorf("Extra = %v", l.Extra)
	}
	if _, ok := l.Extra["type"]; ok {
		t.Error("known field in Extra")
	}
	if l.SrcPort != 1 || l.TransPort != 443 || l.Transport != "udp" {
		t.Errorf("ports/transport: %+v", l)
	}
	if l2 := Parse(msgOf(`<189>type="traffic"`), time.UTC); l2.Extra != nil {
		t.Errorf("Extra should be nil, got %v", l2.Extra)
	}
}

func TestParse_BadNumberOrIP(t *testing.T) {
	l := Parse(msgOf(`<189>type="traffic" srcport=abc srcip=nope dstport=70000`), time.UTC)
	if l.SrcPort != 0 || l.SrcIP.IsValid() || l.DstPort != 0 {
		t.Errorf("%+v", l)
	}
	if l.Extra["srcport"] != "abc" || l.Extra["srcip"] != "nope" || l.Extra["dstport"] != "70000" {
		t.Errorf("Extra = %v", l.Extra)
	}
}

func TestParse_IPv6(t *testing.T) {
	l := Parse(msgOf(`<189>type="traffic" srcip=2001:db8::1`), time.UTC)
	if !l.SrcIP.IsValid() || !l.SrcIP.Is6() || l.SrcIP != netip.MustParseAddr("2001:db8::1") {
		t.Errorf("SrcIP = %v", l.SrcIP)
	}
}

func TestParse_Unparsed(t *testing.T) {
	l := Parse(msgOf("<189>garbage"), time.UTC)
	if l.Type != "unparsed" || l.Raw != "<189>garbage" || !l.Ts.Equal(testRecv) {
		t.Errorf("%+v", l)
	}
}

func TestParse_AllSamples(t *testing.T) {
	for i, line := range sampleLines(t) {
		l := Parse(msgOf(string(line)), time.UTC)
		if l.Type == "unparsed" || l.Type == "" {
			t.Errorf("line %d: Type=%q", i, l.Type)
		}
	}
}

func TestParse_DeltaAndPromotedFields(t *testing.T) {
	// interim (long-live) log: sentdelta/rcvddelta mevcut
	l := Parse(msgOf(`<189>devid="FGT1" type="traffic" logid="0000000020" sentbyte=43506 rcvdbyte=900 sentdelta=5793 rcvddelta=120 trandisp="snat" craction=131072`), time.UTC)
	if l.SentByte != 43506 || l.SentDelta != 5793 || l.RcvdDelta != 120 || l.TranDisp != "snat" || l.CRAction != 131072 {
		t.Errorf("interim: %+v", l)
	}
	for _, k := range []string{"sentdelta", "rcvddelta", "trandisp", "craction"} {
		if _, ok := l.Extra[k]; ok {
			t.Errorf("%s Extra'da kaldı", k)
		}
	}
	// delta yoksa toplam bu satıra aittir
	l = Parse(msgOf(`<189>devid="FGT1" type="traffic" logid="0000000013" sentbyte=100 rcvdbyte=200`), time.UTC)
	if l.SentDelta != 100 || l.RcvdDelta != 200 {
		t.Errorf("no delta: sent=%d rcvd=%d", l.SentDelta, l.RcvdDelta)
	}
	// geçersiz delta Extra'ya gider ve toplam kullanılır
	// tunnel-stats birikimli toplam bildirir: ham alan kalır, trafik toplamına girmez
	l = Parse(msgOf(`<189>devid="FGT1" type="event" subtype="vpn" action="tunnel-stats" sentbyte=900000 rcvdbyte=800000`), time.UTC)
	if l.SentByte != 900000 || l.SentDelta != 0 || l.RcvdDelta != 0 {
		t.Errorf("tunnel-stats: %d %d %d", l.SentByte, l.SentDelta, l.RcvdDelta)
	}
	l = Parse(msgOf(`<189>devid="FGT1" type="traffic" sentbyte=100 sentdelta=abc`), time.UTC)
	if l.SentDelta != 100 || l.Extra["sentdelta"] != "abc" {
		t.Errorf("bad delta: sent=%d extra=%v", l.SentDelta, l.Extra)
	}
}

func TestParse_TooOldTs(t *testing.T) {
	et := strconv.FormatInt(testRecv.Add(-31*24*time.Hour).UnixNano(), 10)
	l := Parse(msgOf(`<189>type="x" eventtime=`+et), time.UTC)
	if !l.Ts.Equal(testRecv) || l.Extra["ts_invalid"] != et {
		t.Errorf("31 gün önce: Ts=%v Extra=%v", l.Ts, l.Extra)
	}
	et = strconv.FormatInt(testRecv.Add(-29*24*time.Hour).UnixNano(), 10)
	l = Parse(msgOf(`<189>type="x" eventtime=`+et), time.UTC)
	if !l.Ts.Equal(testRecv.Add(-29*24*time.Hour)) || l.Extra != nil {
		t.Errorf("29 gün önce: Ts=%v Extra=%v", l.Ts, l.Extra)
	}
}

func TestParse_NonFortiGateKVIsUnparsed(t *testing.T) {
	// Palo Alto benzeri: KV ayrışıyor ama type/devid yok
	l := Parse(msgOf(`<14>Dec  8 13:00:00 pa-fw foo=bar baz=qux`), time.UTC)
	if l.Type != "unparsed" {
		t.Errorf("Type=%q, unparsed bekleniyordu", l.Type)
	}
	// type taşımayan satır yarımdır: cihaz kaydı oluşturmamalı, ham hâli saklanmalı
	l = Parse(msgOf(`<189>devid="FGT1" foo=bar`), time.UTC)
	if l.Type != "unparsed" || l.DevID != "" || l.Raw == "" {
		t.Errorf("yarım satır = %+v", l)
	}
}

// Bağlantı satırın herhangi bir yerinde kopsa da yarım seri numarası cihaz sayılmamalı, yarım değer alana yazılmamalı.
func TestParse_CutLine(t *testing.T) {
	for _, full := range []string{
		`<189>date=2026-05-04 time=12:00:00 devname="IZMIR-40F" devid="FGT40FTK2509A3Z2" eventtime=1777885200000000000 tz="+0300" logid="0000000013" type="traffic" subtype="forward" user="ali veli" action="accept"`,
		`<189>date=2026-05-04 time=12:00:00 devname=IZMIR-40F devid=FGT40FTK2509A3Z2 eventtime=1777885200000000000 tz="+0300" logid="0000000013" type="traffic" subtype="forward" user="ali veli" action="accept"`,
	} {
		for n := 1; n <= len(full); n++ {
			l := Parse(msgOf(full[:n]), time.UTC)
			if l.Type == "unparsed" && l.DevID == "" {
				continue
			}
			if l.DevID != "FGT40FTK2509A3Z2" || l.Type != "traffic" || (l.User != "" && l.User != "ali veli") || (l.Action != "" && l.Action != "accept") {
				t.Fatalf("%q: devid=%q type=%q user=%q action=%q", full[:n], l.DevID, l.Type, l.User, l.Action)
			}
		}
	}
}
