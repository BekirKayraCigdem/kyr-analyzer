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
		{"::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", []string{"::/0"}},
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
