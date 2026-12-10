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
