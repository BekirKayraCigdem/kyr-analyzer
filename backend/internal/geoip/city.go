package geoip

import (
	"net/netip"

	"github.com/oschwald/maxminddb-golang/v2"
)

// CityInfo DB-IP City Lite sorgu sonucudur.
type CityInfo struct{ City, Region, CC string }

// CityDB mmap ile açılmış bir MMDB şehir veritabanıdır.
type CityDB struct{ r *maxminddb.Reader }

type cityRecord struct {
	City struct {
		Names struct {
			EN string `maxminddb:"en"`
		} `maxminddb:"names"`
	} `maxminddb:"city"`
	Subdivisions []struct {
		Names struct {
			EN string `maxminddb:"en"`
		} `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	Country struct {
		ISOCode string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
}

// OpenCity MMDB dosyasını açar.
func OpenCity(path string) (*CityDB, error) {
	r, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}
	return &CityDB{r: r}, nil
}

// Lookup ip için şehir bilgisini döner; kayıt yoksa ok=false.
func (c *CityDB) Lookup(ip netip.Addr) (CityInfo, bool) {
	res := c.r.Lookup(ip.Unmap())
	if res.Err() != nil || !res.Found() {
		return CityInfo{}, false
	}
	var rec cityRecord
	if err := res.Decode(&rec); err != nil {
		return CityInfo{}, false
	}
	info := CityInfo{City: rec.City.Names.EN, CC: rec.Country.ISOCode}
	if len(rec.Subdivisions) > 0 {
		info.Region = rec.Subdivisions[0].Names.EN
	}
	return info, true
}

// Close dosyayı kapatır.
func (c *CityDB) Close() error { return c.r.Close() }
