package posture

import (
	"time"

	"kyr-analyzer/backend/internal/store"
)

// Kural bulguları.
const (
	PolicyUnused = "unused" // dönem boyunca hiç kayıt yok
	PolicyBroad  = "broad"  // çok sayıda farklı hedefe ve porta izin veriyor
	PolicyLow    = "low"    // dönemde çok az kullanılmış
)

const (
	day = 24 * time.Hour
	// Geniş: tek bir servise ait kural bu kadar farklı port görmez.
	broadPorts, broadDsts = 50, 20
	lowDays, lowSessions  = 3, 100
	policyNew             = 14 * day // bundan yeni kural için "az kullanılan" denmez
)

// Span cihazda görülen ilk ve son kural kaydıdır.
type Span struct{ First, Last time.Time }

// PolicySpans süreyi cihaza göre ölçer: susan bir cihazın bütün kuralları kullanılmıyor görünmesin.
func PolicySpans(list []store.Policy) map[string]Span {
	out := map[string]Span{}
	for _, p := range list {
		s, ok := out[p.Devid]
		if !ok || p.First.Before(s.First) {
			s.First = p.First
		}
		if p.Last.After(s.Last) {
			s.Last = p.Last
		}
		out[p.Devid] = s
	}
	return out
}

// PolicyFinding kuralın dönemdeki bulgusudur; yoksa boş.
func PolicyFinding(p store.Policy, dev Span, period time.Duration) string {
	switch {
	case dev.Last.Sub(p.Last) >= period:
		return PolicyUnused
	case p.Sessions > p.Blocked && p.Ports >= broadPorts && p.Dsts >= broadDsts:
		return PolicyBroad
	case p.Sessions > 0 && dev.Last.Sub(p.First) >= policyNew && (p.Days <= lowDays || p.Sessions < lowSessions):
		return PolicyLow
	}
	return ""
}

const (
	exposedNew  = 14 * day // bundan kısa süre önce ilk kez görülen servis yenidir
	exposedBase = 7 * day  // cihazın geçmişi, servis açılmadan en az bu kadar önce başlamalı
)

// ExposedNew servis now'a göre yeni mi? since cihazın ilk kaydıdır; bilinmiyorsa sıfır.
func ExposedNew(s store.ExposedService, since, now time.Time) bool {
	return !since.IsZero() && now.Sub(s.First) < exposedNew && s.First.Sub(since) >= exposedBase
}

// ExposedRisk: yanıt veren hassas servis ya da engellenmeyen saldırı yüksek; yalnız biri eksikse orta.
func ExposedRisk(s store.ExposedService, group string) string {
	switch {
	case s.AttacksPassed > 0 || group != "" && s.Answered > 0:
		return "high"
	case s.Attacks > 0 || group != "":
		return "medium"
	}
	return "low"
}
