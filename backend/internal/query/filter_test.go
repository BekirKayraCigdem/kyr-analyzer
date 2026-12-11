package query

import (
	"errors"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func mustParse(t *testing.T, raw string) Filter {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(v, now)
	if err != nil {
		t.Fatalf("Parse(%q): %v", raw, err)
	}
	return f
}

func TestParse_Defaults(t *testing.T) {
	f := mustParse(t, "")
	if !f.To.Equal(now) || !f.From.Equal(now.Add(-time.Hour)) {
		t.Fatalf("got %v - %v", f.From, f.To)
	}
	if f.RawOnly() {
		t.Fatal("RawOnly should be false")
	}
}

func TestParse_UnixMsAndRFC3339(t *testing.T) {
	from := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	f := mustParse(t, "from="+strconv.FormatInt(from.UnixMilli(), 10)+"&to="+url.QueryEscape(to.Format(time.RFC3339)))
	if !f.From.Equal(from) || !f.To.Equal(to) || f.From.Location() != time.UTC || f.To.Location() != time.UTC {
		t.Fatalf("got %v - %v", f.From, f.To)
	}
	f = mustParse(t, "from="+url.QueryEscape("2026-12-09T13:00:00.5+03:00")+"&to="+url.QueryEscape("2026-12-09T11:00:00Z"))
	if !f.From.Equal(time.Date(2026, 12, 9, 10, 0, 0, 500_000_000, time.UTC)) {
		t.Fatalf("got %v", f.From)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := map[string]string{
		"from>=to":      "from=2026-12-09T11:00:00Z&to=2026-12-09T11:00:00Z",
		"from abc":      "from=abc",
		"to abc":        "to=1.5",
		"range 732d":    "from=" + url.QueryEscape(now.Add(-732*24*time.Hour).Format(time.RFC3339)),
		"unknown field": "f=raw:x",
		"bad ip":        "f=srcip:999.1.1.1",
		"bad cidr":      "f=dstip:10.0.0.0/33",
		"port range":    "f=srcport:70000",
		"port nan":      "f=srcport:abc",
		"no colon":      "f=srcport",
		"empty value":   "f=app:",
		"long q":        "q=" + strings.Repeat("a", 257),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			v, _ := url.ParseQuery(raw)
			_, err := Parse(v, now)
			var qe *Error
			if !errors.As(err, &qe) || qe.Msg == "" {
				t.Fatalf("want *query.Error, got %v", err)
			}
		})
	}
}

func TestParse_MaxRangeOK(t *testing.T) {
	to := now
	from := to.Add(-731 * 24 * time.Hour)
	mustParse(t, "from="+strconv.FormatInt(from.UnixMilli(), 10))
}

func TestParse_ToClamped(t *testing.T) {
	f := mustParse(t, "to="+strconv.FormatInt(now.Add(time.Hour).UnixMilli(), 10))
	if !f.To.Equal(now.Add(time.Minute)) {
		t.Fatalf("got %v", f.To)
	}
}

func TestParse_Fields(t *testing.T) {
	f := mustParse(t, "f=srcip:192.168.1.0/24&f=action!:accept")
	want := []FieldCond{
		{Field: "srcip", Values: []string{"192.168.1.0/24"}},
		{Field: "action", Negate: true, Values: []string{"accept"}},
	}
	if !reflect.DeepEqual(f.Fields, want) || !f.RawOnly() {
		t.Fatalf("got %+v", f.Fields)
	}
	f = mustParse(t, "f=app:DNS&f=app:HTTPS")
	want = []FieldCond{{Field: "app", Values: []string{"DNS", "HTTPS"}}}
	if !reflect.DeepEqual(f.Fields, want) {
		t.Fatalf("got %+v", f.Fields)
	}
	f = mustParse(t, "f=app!:DNS")
	if len(f.Fields) != 1 || !f.Fields[0].Negate {
		t.Fatalf("got %+v", f.Fields)
	}
	f = mustParse(t, "f=url:"+url.QueryEscape("http://x/a:b"))
	if f.Fields[0].Values[0] != "http://x/a:b" {
		t.Fatalf("got %+v", f.Fields)
	}
	f = mustParse(t, "f=srcip:10.0.0.1&f=srcip!:10.0.0.2")
	if len(f.Fields) != 2 {
		t.Fatalf("negate/positive same field must stay separate: %+v", f.Fields)
	}
}

func TestParse_Lists(t *testing.T) {
	f := mustParse(t, "devid=A&devid=B&vd=root&type=traffic&action=deny&q="+url.QueryEscape("  hi  "))
	if !reflect.DeepEqual(f.Devids, []string{"A", "B"}) || !reflect.DeepEqual(f.VDs, []string{"root"}) ||
		!reflect.DeepEqual(f.Types, []string{"traffic"}) || !reflect.DeepEqual(f.Actions, []string{"deny"}) {
		t.Fatalf("got %+v", f)
	}
	if f.Q != "hi" || !f.RawOnly() {
		t.Fatalf("q=%q", f.Q)
	}
}

func TestParse_VirtualFields(t *testing.T) {
	f := mustParse(t, "f=dst_cc:de&f=src_asn!:24940&f=extra.vpntunnel:hq")
	want := []FieldCond{{Field: "dst_cc", Values: []string{"DE"}}, {Field: "src_asn", Negate: true, Values: []string{"24940"}}, {Field: "extra.vpntunnel", Values: []string{"hq"}}}
	if !reflect.DeepEqual(f.Fields, want) {
		t.Fatalf("Fields = %+v, want %+v", f.Fields, want)
	}
}

func TestParse_VirtualFieldErrors(t *testing.T) {
	for _, raw := range []string{"f=dst_cc:DEU", "f=dst_cc:1x", "f=src_asn:abc", "f=src_org:Hetzner", "f=raw_head:x", "f=extra.bogus:x"} {
		v, err := url.ParseQuery(raw)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Parse(v, now)
		var qe *Error
		if !errors.As(err, &qe) {
			t.Errorf("%s: err = %v, want *Error", raw, err)
		}
	}
}
