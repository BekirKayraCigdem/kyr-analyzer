package geoip

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

func TestRangeToPrefixes(t *testing.T) {
	cases := []struct {
		s, e string
		want []string
	}{
		{"1.2.3.0", "1.2.3.255", []string{"1.2.3.0/24"}},
		{"1.2.3.1", "1.2.3.6", []string{"1.2.3.1/32", "1.2.3.2/31", "1.2.3.4/31", "1.2.3.6/32"}},
		{"0.0.0.0", "255.255.255.255", []string{"0.0.0.0/0"}},
		{"2001:db8::", "2001:db8::ffff", []string{"2001:db8::/112"}},
		{"1.2.3.5", "1.2.3.5", []string{"1.2.3.5/32"}},
	}
	for _, c := range cases {
		got, err := RangeToPrefixes(netip.MustParseAddr(c.s), netip.MustParseAddr(c.e))
		if err != nil {
			t.Fatalf("%s-%s: %v", c.s, c.e, err)
		}
		var gs []string
		for _, p := range got {
			gs = append(gs, p.String())
		}
		if !reflect.DeepEqual(gs, c.want) {
			t.Errorf("%s-%s: got %v want %v", c.s, c.e, gs, c.want)
		}
	}
	if _, err := RangeToPrefixes(netip.MustParseAddr("1.2.3.9"), netip.MustParseAddr("1.2.3.1")); err == nil {
		t.Error("start>end hata vermeli")
	}
	if _, err := RangeToPrefixes(netip.MustParseAddr("1.2.3.1"), netip.MustParseAddr("2001:db8::1")); err == nil {
		t.Error("karışık aile hata vermeli")
	}
}

func TestToTrieKey(t *testing.T) {
	if got := ToTrieKey(netip.MustParsePrefix("1.2.3.0/24")); got != "::ffff:1.2.3.0/120" {
		t.Errorf("v4 = %q", got)
	}
	if got := ToTrieKey(netip.MustParsePrefix("2001:db8::/32")); got != "2001:db8::/32" {
		t.Errorf("v6 = %q", got)
	}
	if got := ToTrieKey(netip.MustParsePrefix("0.0.0.0/0")); !strings.HasSuffix(got, "/96") {
		t.Errorf("v4 /0 = %q", got)
	}
}

func TestRangeToPrefixes_ClipsMappedBlock(t *testing.T) {
	ps, err := RangeToPrefixes(netip.MustParseAddr("::"), netip.MustParseAddr("::ffff:ffff:ffff"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) == 0 {
		t.Fatal("boş sonuç")
	}
	m := netip.MustParsePrefix("::ffff:0:0/96")
	for _, p := range ps {
		if m.Overlaps(p) {
			t.Errorf("%s ::ffff:0:0/96 ile kesişiyor", p)
		}
	}
	// iki yana taşan aralık: ::ffff:0:0/96 çıkar, üst parça kalır
	ps, err = RangeToPrefixes(netip.MustParseAddr("::ffff:0:0"), netip.MustParseAddr("::1:0:0:0"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if m.Overlaps(p) {
			t.Errorf("%s kesişiyor", p)
		}
	}
	// ikisi de 4in6 ise IPv4 sayılır
	ps, err = RangeToPrefixes(netip.MustParseAddr("::ffff:1.2.3.0"), netip.MustParseAddr("::ffff:1.2.3.255"))
	if err != nil || len(ps) != 1 || ps[0].String() != "1.2.3.0/24" {
		t.Errorf("4in6 = %v %v", ps, err)
	}
}
