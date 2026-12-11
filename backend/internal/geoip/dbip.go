package geoip

import (
	"bufio"
	"compress/gzip"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
)

// CountryRow geo_country tablosunun bir satırıdır.
type CountryRow struct {
	Prefix string
	CC     string
}

// ASNRow geo_asn tablosunun bir satırıdır.
type ASNRow struct {
	Prefix string
	ASN    uint32
	Org    string
}

// openMaybeGzip gzip sihirli baytlarına (1f 8b) bakar; yoksa düz CSV kabul eder.
func openMaybeGzip(r io.Reader) (io.Reader, func(), error) {
	br := bufio.NewReaderSize(r, 64<<10)
	magic, err := br.Peek(2)
	if err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, nil, fmt.Errorf("gzip açılamadı: %w", err)
		}
		return zr, func() { zr.Close() }, nil
	}
	return br, func() {}, nil
}

// readRanges CSV'yi satır satır okur; her satır için fn(satırNo, alanlar) çağrılır.
func readRanges(r io.Reader, minFields int, fn func(line int, rec []string) error) (int, error) {
	src, closeFn, err := openMaybeGzip(r)
	if err != nil {
		return 0, err
	}
	defer closeFn()
	cr := csv.NewReader(src)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	n := 0
	for line := 1; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, fmt.Errorf("satır %d: %w", line, err)
		}
		if len(rec) < minFields {
			return n, fmt.Errorf("satır %d: en az %d alan bekleniyordu, %d var", line, minFields, len(rec))
		}
		if err := fn(line, rec); err != nil {
			return n, err
		}
		n++
	}
}

// emitPrefixes start-end aralığını trie anahtarlarına çevirip fn'e verir.
func emitPrefixes(line int, startS, endS string, fn func(key string) error) error {
	s, err := netip.ParseAddr(startS)
	if err != nil {
		return fmt.Errorf("satır %d: geçersiz başlangıç adresi %q", line, startS)
	}
	e, err := netip.ParseAddr(endS)
	if err != nil {
		return fmt.Errorf("satır %d: geçersiz bitiş adresi %q", line, endS)
	}
	ps, err := RangeToPrefixes(s, e)
	if err != nil {
		return fmt.Errorf("satır %d: %w", line, err)
	}
	for _, p := range ps {
		if err := fn(ToTrieKey(p)); err != nil {
			return err
		}
	}
	return nil
}

// ReadCountryCSV DB-IP ülke CSV'sini (başlıksız: start,end,cc; gzip veya düz) okur.
// ZZ satırları atlanır; geçersiz satır hata verir. Dönen sayı emit edilen satır sayısıdır.
func ReadCountryCSV(r io.Reader, emit func(CountryRow) error) (int, error) {
	rows := 0
	_, err := readRanges(r, 3, func(line int, rec []string) error {
		cc := rec[2]
		if len(cc) != 2 {
			return fmt.Errorf("satır %d: geçersiz ülke kodu %q", line, cc)
		}
		if cc == "ZZ" {
			return nil
		}
		return emitPrefixes(line, rec[0], rec[1], func(key string) error {
			rows++
			return emit(CountryRow{Prefix: key, CC: cc})
		})
	})
	return rows, err
}

// ReadASNCSV DB-IP ASN CSV'sini (başlıksız: start,end,asn,org; gzip veya düz) okur.
func ReadASNCSV(r io.Reader, emit func(ASNRow) error) (int, error) {
	rows := 0
	_, err := readRanges(r, 4, func(line int, rec []string) error {
		asn, err := strconv.ParseUint(rec[2], 10, 32)
		if err != nil {
			return fmt.Errorf("satır %d: geçersiz AS numarası %q", line, rec[2])
		}
		org := rec[3]
		return emitPrefixes(line, rec[0], rec[1], func(key string) error {
			rows++
			return emit(ASNRow{Prefix: key, ASN: uint32(asn), Org: org})
		})
	})
	return rows, err
}
