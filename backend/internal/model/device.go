package model

import (
	"net/netip"
	"time"
)

// Device syslog gönderen bir güvenlik duvarının kaydıdır.
type Device struct {
	DevID, DevName, Transport, Vendor string
	SourceIP                          netip.Addr
	FirstSeen, LastSeen               time.Time
}

// Stats collector'ın periyodik sayaç anlık görüntüsüdür.
type Stats struct {
	Ts   time.Time
	Host string

	Received, Parsed, ParseErrors, Truncated, Written uint64
	Spooled, SpoolReplayed, Dropped, UDPKernelDrops   uint64
	// ArchiveFailures janitor'ın arşivleyemediği (düşürmeyi engelleyen) deneme sayısı deltasıdır.
	ArchiveFailures uint64
	// Filtered filtre kurallarıyla bilinçli olarak atılan satırlardır.
	Filtered uint64
	// Rejected kabul listesi nedeniyle reddedilen mesajlardır.
	Rejected uint64
}
