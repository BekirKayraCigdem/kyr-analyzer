package ingest

import "kyr-analyzer/backend/internal/model"

// Kabul modları (devices.accept_mode ayarı).
const (
	AcceptAuto       = "auto"
	AcceptRegistered = "registered"
)

// accept satırın saklanıp saklanmayacağına karar verir. Kayıt defteri henüz
// yüklenmediyse (nil) her şey kabul edilir. Engelli cihaz her modda reddedilir.
func accept(mode string, reg *model.DeviceRegistry, l *model.Log) bool {
	if reg == nil {
		return true
	}
	if l.DevID != "" {
		if _, blocked := reg.Blocked[l.DevID]; blocked {
			return false
		}
		if mode == AcceptAuto {
			return true
		}
		_, ok := reg.Active[l.DevID]
		return ok
	}
	ip := l.SourceIP.Unmap()
	if _, blocked := reg.BlockedIPs[ip]; blocked {
		return false
	}
	if mode == AcceptAuto {
		return true
	}
	_, ok := reg.ActiveIPs[ip]
	return ok
}
