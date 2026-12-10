package store

import (
	"context"
	"net/netip"
	"testing"
)

// Reddedilen girdiler bağlantıya dokunmadan hata vermeli (conn nil: ALTER olsa panik olur).
func TestPurge_RefusesDegenerateInput(t *testing.T) {
	d := NewDeviceAdmin(nil)
	ip := netip.MustParseAddr
	cases := map[string]struct {
		id string
		ip netip.Addr
	}{
		"boş devid":        {"", netip.Addr{}},
		"ip: soneki bozuk": {"ip:bozuk", ip("10.0.0.1")},
		"ip: soneki boş":   {"ip:", ip("10.0.0.1")},
		"ip uyuşmuyor":     {"ip:10.0.0.1", ip("10.0.0.2")},
		"ip geçersiz":      {"ip:10.0.0.1", netip.Addr{}},
		"belirsiz ip":      {"ip:0.0.0.0", ip("0.0.0.0")},
		"belirsiz ip v6":   {"ip:::", ip("::")},
	}
	for name, c := range cases {
		if err := d.Purge(context.Background(), c.id, c.ip); err == nil {
			t.Errorf("%s: hata beklenirdi", name)
		}
	}
}
