package model

import (
	"net/netip"
	"time"
)

// DeviceRegistry collector'ın kabul kararında kullandığı kayıtlı/engelli cihaz
// görünümüdür. IP'ler IPv4-mapped biçimden çıkarılmış (Unmap) haldedir.
type DeviceRegistry struct {
	Active, Blocked       map[string]struct{}
	ActiveIPs, BlockedIPs map[netip.Addr]struct{}
	// Deleted panelden silinen devid'lerin mezar taşı zamanıdır. first_seen'i bu zamandan
	// eski devices satırı (silmeden sonra collector'ın eski bellek kaydıyla yeniden yazdığı)
	// kayıtlı sayılmaz; collector bu kayıtları bellekteki listesinden de düşürür.
	Deleted map[string]time.Time
}

// ActiveByIP adresin kendisi ("ip:" kaydıyla) eklenmişse true döner. ActiveIPs'ten farkı:
// yalnız o adresten log gönderen başka bir kayıtlı cihazın bulunması yetmez.
func (r *DeviceRegistry) ActiveByIP(ip netip.Addr) bool {
	_, ok := r.Active["ip:"+ip.String()]
	return ok
}

// Tombstoned devid, firstSeen'i silmeden önceye ait bir kayıtsa true döner.
func (r *DeviceRegistry) Tombstoned(devid string, firstSeen time.Time) bool {
	if r == nil {
		return false
	}
	t, ok := r.Deleted[devid]
	return ok && !firstSeen.After(t)
}

// UnknownSender kabul listesinde olmayan göndericinin günlük özetidir.
type UnknownSender struct {
	Day                 time.Time
	SourceIP            netip.Addr
	DevID, DevName      string
	Count               uint64
	FirstSeen, LastSeen time.Time
	Sample              string // Raw'ın ilk 200 baytı
}
