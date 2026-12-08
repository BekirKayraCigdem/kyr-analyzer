// Package model collector boyunca taşınan log tiplerini tanımlar.
package model

import (
	"net/netip"
	"time"
)

// Message ağdan alınmış ham bir syslog mesajıdır.
type Message struct {
	Data      []byte
	Source    netip.Addr
	Received  time.Time
	Transport string // "udp" | "tcp"
}

// Log ayrıştırılmış bir FortiGate kaydıdır. Alanlar ClickHouse logs
// kolonlarının (snake_case) birebir karşılığıdır.
type Log struct {
	Ts, ReceivedAt time.Time

	DevID, DevName, VD, LogID, Type, Subtype, Level, Action string
	PolicyName, PolUUID, Service, SrcIntf, DstIntf          string
	SrcIntfRole, DstIntfRole, SrcCountry, DstCountry        string
	App, AppCat, User, Hostname, URL, Attack, Severity      string
	Virus, CRLevel, Msg, Transport                          string

	PolicyID, Duration, CRScore uint32

	SrcIP, DstIP, TransIP, SourceIP netip.Addr

	SrcPort, DstPort, TransPort uint16
	Proto                       uint8

	SentByte, RcvdByte, SentPkt, RcvdPkt, SessionID uint64

	// Extra bilinen alanlar dışındaki anahtarları taşır. Boşsa nil'dir.
	Extra map[string]string
	Raw   string
}
