// Package geoip DB-IP Lite dosyalarını (ülke/ASN CSV, şehir MMDB) okur.
package geoip

import (
	"errors"
	"fmt"
	"math/bits"
	"net/netip"
)

// RangeToPrefixes [start,end] aralığını en az sayıda CIDR'a böler.
// Uçlar aynı aileden olmalı ve start <= end olmalıdır.
//
// Uçların ikisi de IPv4-mapped (::ffff:a.b.c.d) ise IPv4 sayılır. Aksi halde IPv6
// aralığı ::ffff:0:0/96 bloğuyla kesişiyorsa o blok çıkarılır (IPv4 satırları
// zaten kapsar; çakışan IPv6 anahtarı IPv4 anahtarlarıyla karışırdı).
func RangeToPrefixes(start, end netip.Addr) ([]netip.Prefix, error) {
	if !start.IsValid() || !end.IsValid() {
		return nil, errors.New("geçersiz adres")
	}
	v4like := func(a netip.Addr) bool { return a.Is4() || a.Is4In6() }
	if v4like(start) && v4like(end) {
		start, end = start.Unmap(), end.Unmap()
	} else if start.Is6() && end.Is6() {
		return clipMapped(start, end)
	}
	return rangeToPrefixes(start, end)
}

var (
	mappedLo = netip.MustParseAddr("::ffff:0.0.0.0")
	mappedHi = netip.MustParseAddr("::ffff:255.255.255.255")
)

// clipMapped IPv6 aralığından ::ffff:0:0/96 bloğunu çıkarıp kalan parçaları böler.
func clipMapped(start, end netip.Addr) ([]netip.Prefix, error) {
	if start.Compare(end) > 0 {
		return nil, fmt.Errorf("başlangıç bitişten büyük: %s - %s", start, end)
	}
	if end.Compare(mappedLo) < 0 || start.Compare(mappedHi) > 0 {
		return rangeToPrefixes(start, end)
	}
	var out []netip.Prefix
	if start.Compare(mappedLo) < 0 {
		ps, err := rangeToPrefixes(start, mappedLo.Prev())
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	if end.Compare(mappedHi) > 0 {
		ps, err := rangeToPrefixes(mappedHi.Next(), end)
		if err != nil {
			return nil, err
		}
		out = append(out, ps...)
	}
	return out, nil
}

func rangeToPrefixes(start, end netip.Addr) ([]netip.Prefix, error) {
	if start.Is4() != end.Is4() {
		return nil, fmt.Errorf("karışık adres ailesi: %s - %s", start, end)
	}
	if start.Compare(end) > 0 {
		return nil, fmt.Errorf("başlangıç bitişten büyük: %s - %s", start, end)
	}
	total := 128
	if start.Is4() {
		total = 32
	}
	var out []netip.Prefix
	cur := start
	for {
		// cur'dan başlayıp end'i aşmayan en büyük blok.
		size := trailingZeros(cur, total) // blok en fazla 2^size
		for size > 0 && lastAddr(cur, size).Compare(end) > 0 {
			size--
		}
		out = append(out, netip.PrefixFrom(cur, total-size))
		last := lastAddr(cur, size)
		if last.Compare(end) >= 0 {
			return out, nil
		}
		cur = last.Next()
	}
}

// trailingZeros adresin sondan sıfır bit sayısını verir (tümü sıfırsa total).
func trailingZeros(a netip.Addr, total int) int {
	b := a.As16()
	n := 0
	for i := 15; i >= 0; i-- {
		if b[i] == 0 {
			n += 8
			continue
		}
		n += bits.TrailingZeros8(b[i])
		break
	}
	if n > total {
		n = total
	}
	return n
}

// lastAddr cur ile başlayan 2^size'lık bloğun son adresini verir.
func lastAddr(a netip.Addr, size int) netip.Addr {
	b := a.As16()
	if a.Is4() {
		// Son size bit 1 yapılır (v4 son 4 bayt).
		for i := 0; i < size; i++ {
			b[15-i/8] |= 1 << (i % 8)
		}
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	for i := 0; i < size; i++ {
		b[15-i/8] |= 1 << (i % 8)
	}
	return netip.AddrFrom16(b)
}

// ToTrieKey prefix'i IP_TRIE sözlük anahtarına çevirir: IPv4 → ::ffff:a.b.c.d/(96+n).
func ToTrieKey(p netip.Prefix) string {
	if p.Addr().Is4() {
		return fmt.Sprintf("::ffff:%s/%d", p.Addr(), 96+p.Bits())
	}
	return p.String()
}
