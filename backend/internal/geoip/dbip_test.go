package geoip

import (
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"
)

func TestReadCountryCSV(t *testing.T) {
	f, err := os.Open("testdata/dbip-country-lite-2026-12.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []CountryRow
	n, err := ReadCountryCSV(f, func(r CountryRow) error { rows = append(rows, r); return nil })
	if err != nil {
		t.Fatal(err)
	}
	// AU(/24), CN(/23 + /24), ZZ atlanır, US(/24), DE(/112)
	if n != len(rows) || n != 5 {
		t.Fatalf("n=%d rows=%v", n, rows)
	}
	if rows[0] != (CountryRow{"::ffff:1.0.0.0/120", "AU"}) {
		t.Errorf("ilk = %+v", rows[0])
	}
	if last := rows[len(rows)-1]; last != (CountryRow{"2001:db8:1::/112", "DE"}) {
		t.Errorf("son = %+v", last)
	}
	for _, r := range rows {
		if r.CC == "ZZ" {
			t.Error("ZZ atlanmalı")
		}
	}
}

func TestReadCountryCSV_PlainAndBadLine(t *testing.T) {
	n, err := ReadCountryCSV(strings.NewReader("1.0.0.0,1.0.0.255,AU\n"), func(CountryRow) error { return nil })
	if err != nil || n != 1 {
		t.Fatalf("düz csv n=%d err=%v", n, err)
	}
	in := "1.0.0.0,1.0.0.255,AU\n1.0.1.0,1.0.1.255,CN\nbozuk,satir,XX\n"
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write([]byte(in))
	w.Close()
	_, err = ReadCountryCSV(&gz, func(CountryRow) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "satır 3") {
		t.Errorf("err = %v", err)
	}
}

func TestReadASNCSV(t *testing.T) {
	f, err := os.Open("testdata/dbip-asn-lite-2026-12.csv.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []ASNRow
	n, err := ReadASNCSV(f, func(r ASNRow) error { rows = append(rows, r); return nil })
	if err != nil || n != 3 || len(rows) != 3 {
		t.Fatalf("n=%d err=%v rows=%v", n, err, rows)
	}
	if rows[0] != (ASNRow{"::ffff:1.0.0.0/120", 13335, "Cloudflare, Inc."}) {
		t.Errorf("ilk = %+v", rows[0])
	}
	if rows[2].Org != `Foo "Bar", Inc.` || rows[2].ASN != 64500 {
		t.Errorf("son = %+v", rows[2])
	}
}
