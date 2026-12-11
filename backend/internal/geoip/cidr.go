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
func RangeToPrefixes(start, end netip.Addr) ([]netip.Prefix, error) {
	start, end = start.Unmap(), end.Unmap()
	if !start.IsValid() || !end.IsValid() {
		return nil, errors.New("geçersiz adres")
	}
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
