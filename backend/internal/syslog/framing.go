// Package syslog syslog çerçeveleme (RFC 6587) ve UDP/TCP dinleyicilerini sağlar.
package syslog

import (
	"bytes"
	"sync/atomic"
)

// MaxFrame tek bir syslog çerçevesinin azami bayt sayısıdır.
const MaxFrame = 64 * 1024

// maxDigits octet-counting uzunluk alanının azami basamak sayısıdır.
const maxDigits = 7

// Framer bir TCP bağlantısı için çerçeve ayırıcıdır. Çerçeveleme türü her
// çerçevede ayrı ayrı belirlenir: "<rakamlar> <" ile başlıyorsa octet-counting,
// aksi halde LF ayraçlıdır. Bağlantı başına bir Framer kullanılmalıdır;
// Split eşzamanlı çağrılamaz, Truncated ise çağrılabilir.
type Framer struct {
	skipOctets int  // octet-counting çerçevesinden atlanacak kalan bayt
	skipToLF   bool // LF çerçevesinin kalanı bir sonraki '\n'e kadar atlanacak
	truncated  atomic.Uint64
	parent     *atomic.Uint64
}

// Truncated bu Framer'ın kestiği çerçeve sayısını döner.
func (f *Framer) Truncated() uint64 { return f.truncated.Load() }

func (f *Framer) markTruncated() {
	f.truncated.Add(1)
	if f.parent != nil {
		f.parent.Add(1)
	}
}

// Split bir bufio.SplitFunc'tır. bufio.Scanner token üretmeyen bir ilerlemeden
// sonra split'i yeniden çağırmadan önce yeni veri okumayı bekler; bu yüzden
// atlanan baytlardan sonra kalan veri aynı çağrıda işlenir.
func (f *Framer) Split(data []byte, atEOF bool) (advance int, token []byte, err error) {
	for {
		adv, tok, err := f.split(data[advance:], atEOF)
		advance += adv
		if tok != nil || err != nil || adv == 0 || advance >= len(data) {
			return advance, tok, err
		}
	}
}

func (f *Framer) split(data []byte, atEOF bool) (advance int, token []byte, err error) {
	// Önceki aşırı büyük çerçevenin kalanını atla.
	if f.skipOctets > 0 {
		n := min(f.skipOctets, len(data))
		f.skipOctets -= n
		return n, nil, nil
	}
	if f.skipToLF {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			f.skipToLF = false
			return i + 1, nil, nil
		}
		return len(data), nil, nil
	}
	if len(data) == 0 {
		return 0, nil, nil
	}

	if data[0] >= '0' && data[0] <= '9' {
		n, hdr, state := parseOctetHeader(data)
		switch state {
		case hdrOctet:
			return f.splitOctet(data, atEOF, n, hdr)
		case hdrNeedMore:
			if !atEOF {
				return 0, nil, nil
			}
		}
	}
	return f.splitLF(data, atEOF)
}

const (
	hdrNotOctet = iota
	hdrNeedMore
	hdrOctet
)

// parseOctetHeader "<rakamlar> <" kalıbını arar. hdr, '<' hariç başlık
// uzunluğudur (rakamlar + boşluk).
func parseOctetHeader(data []byte) (n, hdr, state int) {
	i := 0
	for i < len(data) && data[i] >= '0' && data[i] <= '9' {
		if i >= maxDigits {
			return 0, 0, hdrNotOctet
		}
		n = n*10 + int(data[i]-'0')
		i++
	}
	if i == len(data) || i+1 == len(data) {
		return 0, 0, hdrNeedMore
	}
	if data[i] != ' ' || data[i+1] != '<' {
		return 0, 0, hdrNotOctet
	}
	return n, i + 1, hdrOctet
}

func (f *Framer) splitOctet(data []byte, atEOF bool, n, hdr int) (int, []byte, error) {
	if n > MaxFrame {
		if len(data) < hdr+MaxFrame {
			if atEOF {
				return len(data), data[hdr:], nil
			}
			return 0, nil, nil
		}
		f.markTruncated()
		f.skipOctets = n - MaxFrame
		return hdr + MaxFrame, data[hdr : hdr+MaxFrame], nil
	}
	if len(data) < hdr+n {
		if atEOF {
			return len(data), data[hdr:], nil
		}
		return 0, nil, nil
	}
	return hdr + n, data[hdr : hdr+n], nil
}

func (f *Framer) splitLF(data []byte, atEOF bool) (int, []byte, error) {
	i := bytes.IndexByte(data, '\n')
	if i < 0 {
		if len(data) >= MaxFrame {
			f.markTruncated()
			f.skipToLF = true
			return MaxFrame, data[:MaxFrame], nil
		}
		if atEOF {
			return len(data), trimCR(data), nil
		}
		return 0, nil, nil
	}
	line := data[:i]
	if i > MaxFrame {
		f.markTruncated()
		return i + 1, line[:MaxFrame], nil
	}
	line = trimCR(line)
	if len(line) == 0 {
		return i + 1, nil, nil // boş satır
	}
	return i + 1, line, nil
}

func trimCR(b []byte) []byte {
	if n := len(b); n > 0 && b[n-1] == '\r' {
		return b[:n-1]
	}
	return b
}
