package geoip

import (
	"net/netip"
	"testing"
)

func TestCityLookup(t *testing.T) {
	c, err := OpenCity("testdata/dbip-city-lite-2026-12.mmdb")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cases := []struct {
		ip   string
		want CityInfo
		ok   bool
	}{
		{"8.8.8.8", CityInfo{"Mountain View", "California", "US"}, true},
		{"1.0.0.7", CityInfo{"Sydney", "New South Wales", "AU"}, true},
		{"1.0.1.9", CityInfo{"", "", "CN"}, true},
		{"2001:db8:1::5", CityInfo{"Berlin", "Berlin", "DE"}, true},
		{"::ffff:8.8.8.8", CityInfo{"Mountain View", "California", "US"}, true},
		{"9.9.9.9", CityInfo{}, false},
	}
	for _, tc := range cases {
		got, ok := c.Lookup(netip.MustParseAddr(tc.ip))
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: got %+v,%v want %+v,%v", tc.ip, got, ok, tc.want, tc.ok)
		}
	}
	if _, err := OpenCity("testdata/yok.mmdb"); err == nil {
		t.Error("olmayan dosya hata vermeli")
	}
}
