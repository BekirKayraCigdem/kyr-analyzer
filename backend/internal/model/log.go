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

// Desteklenen güvenlik duvarı markaları (devices.vendor değeri).
const (
	VendorFortinet = "fortinet"
	VendorPaloAlto = "paloalto"
)

// Log ayrıştırılmış bir güvenlik duvarı kaydıdır. Alanlar ClickHouse logs
// kolonlarının (snake_case) birebir karşılığıdır; diğer markalar FortiGate sözlüğüne çevrilir.
type Log struct {
	Vendor string // cihaz kaydına yazılır, logs tablosuna değil

	Ts, ReceivedAt time.Time

	DevID, DevName, VD, LogID, Type, Subtype, Level, Action string
	PolicyName, PolUUID, Service, SrcIntf, DstIntf          string
	SrcIntfRole, DstIntfRole, SrcCountry, DstCountry        string
	App, AppCat, User, Hostname, URL, Attack, Severity      string
	Virus, CRLevel, Msg, Transport, TranDisp                string

	PolicyID, Duration, CRScore, CRAction uint32

	SrcIP, DstIP, TransIP, SourceIP netip.Addr

	SrcPort, DstPort, TransPort uint16
	Proto                       uint8

	SentByte, RcvdByte, SentPkt, RcvdPkt, SessionID uint64

	// SentDelta/RcvdDelta bu log satırına ait baytlardır: FortiGate
	// sentdelta/rcvddelta varsa o, yoksa sentbyte/rcvdbyte (ara log olmadan
	// kapanan oturum toplamın tamamını taşır). Rollup'lar bunları toplar.
	SentDelta, RcvdDelta uint64

	// Extra bilinen alanlar dışındaki anahtarları taşır. Boşsa nil'dir.
	Extra map[string]string
	Raw   string
}
