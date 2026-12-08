package main

import "kyr-analyzer/backend/internal/model"

// pendingStats yazılamayan istatistik deltalarını biriktirir; başarılı yazımda
// tüm kesinti penceresi tek satır olarak gider.
type pendingStats struct{ acc model.Stats }

// add yeni deltayı birikene ekler ve yazılacak toplamı döndürür (Ts/Host son deltadan).
func (p *pendingStats) add(d model.Stats) model.Stats {
	p.acc.Ts, p.acc.Host = d.Ts, d.Host
	p.acc.Received += d.Received
	p.acc.Parsed += d.Parsed
	p.acc.ParseErrors += d.ParseErrors
	p.acc.Truncated += d.Truncated
	p.acc.Written += d.Written
	p.acc.Spooled += d.Spooled
	p.acc.SpoolReplayed += d.SpoolReplayed
	p.acc.Dropped += d.Dropped
	p.acc.UDPKernelDrops += d.UDPKernelDrops
	return p.acc
}

// flushed başarılı yazımdan sonra birikimi sıfırlar.
func (p *pendingStats) flushed() { p.acc = model.Stats{} }
