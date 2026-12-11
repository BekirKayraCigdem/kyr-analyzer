# Faz 8 — Log sekmeleri ve IP bilgisi Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Loglar sayfasına FortiGate tarzı kategori sekmeleri ve DB-IP Lite tabanlı IP bilgisi (kart + ülke/ASN sütunları ve süzgeçleri) eklemek.

**Architecture:** Sekmeler web tarafında ön tanımlı süzgeçlerdir (mevcut `type=` ve `f=subtype…` koşulları); backend yalnızca 24 saatlik tür/alt tür sayımı verir. IP bilgisi sorgu anında eklenir: DB-IP country/ASN verisi ClickHouse tablolarına yüklenir ve `IP_TRIE` sözlükleriyle `dictGet` ile okunur; şehir yalnızca IP kartında API'nin okuduğu city MMDB dosyasından gelir. İndirme/içe aktarma API sürecindeki yeni `geoip` paketindedir; collector'a dokunulmaz.

**Tech Stack:** Go 1.27, ClickHouse 26.3 (clickhouse-go v2), React + TS + Vite (vitest), Caddy 2, Docker Compose.

**Spec:** `docs/superpowers/specs/2026-12-11-faz8-loglar-ip-design.md`

## Global Constraints

- Collector koduna ve alım yoluna değişiklik yok (`backend/internal/ingest`, `syslog`, `parser`, `cmd/collector` dokunulmaz).
- Tüm arayüz metinleri ve API hata mesajları Türkçe; başarılı cevaplar `{"data":…}`.
- Roller: okuma uçları her oturum açmış kullanıcıya (izleyici dahil); `POST /api/geoip/update`, `POST /api/geoip/upload`, `GET /api/geoip` yalnızca yöneticiye. Yeni yazma uçları `api/users_test.go` içindeki `writeRoutes` listesine eklenir.
- Yeni Go bağımlılığı en fazla bir: MMDB okuyucu `github.com/oschwald/maxminddb-golang/v2`. Web'e yeni bağımlılık yok.
- DB-IP atfı: IP bilgisinin gösterildiği her yerde (IP kartı; Loglar'da DB-IP sütunu açıkken tablo altı) bağlantılı metin `IP verisi: DB-IP.com` → `https://db-ip.com`.
- Sunucu dışarıya yalnızca `https://download.db-ip.com/free/` altından dosya indirir; sorgulanan IP'ler hiçbir dış servise gönderilmez. AbuseIPDB yalnızca `https://www.abuseipdb.com/check/<ip>` bağlantısıdır (`target="_blank" rel="noopener noreferrer"`).
- ClickHouse sözlükleri toplam ≤ 300 MB bellek hedefi (Task 9'da ölçülür, README'ye yazılır).
- Veritabanı yoksa hiçbir sayfa hata vermez: DB-IP alanları boş string / 0, kartta "IP veritabanı henüz yüklenmedi".
- Sahte ISO kodları: özel ağlar `XL` ("Yerel ağ"), ayrılmış bloklar `XR` ("Ayrılmış"). ISO 3166'da X* kodları kullanıcıya ayrılmıştır.
- Testler ağa çıkmaz (sahte `httptest` sunucusu + `testdata/` altında küçük örnek dosyalar).
- Komutlar: `export PATH=$PATH:/usr/local/go/bin`; `make test`, `make test-integration` (ardından `docker compose -f docker-compose.test.yml down -v`), `make web-test`, `make web-build`, `bash tests/install/run.sh`.
- Canlı yığına dokunma: `docker compose` yalnızca `-f docker-compose.test.yml` ile; sudo, /etc, systemd yok (Task 9 yalnızca controller).
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **DB-IP verisi hiç yüklenmemişken** (yeni kurulum, internet yok) Loglar'da DB-IP sütunu/süzgeci seçilirse sorgu hata vermemeli; boş sonuç/boş hücre dönmeli. → Task 1 `TestGeoColumns_EmptyDictionary`, Task 4 `TestIPInfo_NoGeoData`.
2. **İndirme yarıda kesilir veya bozuk/kesik dosya gelir** (ağ kopması, HTML hata sayfası, 0 bayt) — mevcut yüklü veri bozulmamalı, hata Ayarlar'da görünmeli. → Task 3 `TestUpdater_CorruptDownloadKeepsOld`.
3. **IPv4 adresleri loglarda IPv6-eşlemeli (`::ffff:a.b.c.d`) saklanıyor**; sözlük araması IPv4 için de doğru ülkeyi döndürmeli, sınır adresleri (aralığın ilk/son IP'si) dahil. → Task 1 `TestGeoColumns_IPv4MappedLookup`, Task 2 `TestRangeToPrefixes`.
4. **Kullanıcı süzgeç eklemişken sekme değiştirme** — kullanıcı süzgeçleri ve arama korunmalı, yalnızca sekme ön süzgeci ve varsayılan sütunlar değişmeli; geri tuşu önceki sekmeye dönmeli. → Task 5 `tab switch keeps user filters`.
5. **Kötü niyetli/yanlış yükleme** (yanlış dosya adı, çok büyük dosya, CSV yerine rastgele ikili) — reddedilmeli, mevcut veri korunmalı; izleyici yükleyememeli. → Task 3 `TestGeoipUpload_Rejects`.

---

## File Structure

**Backend (yeni)**
- `backend/migrations/0013_geoip.sql` — `geo_country`, `geo_asn` tabloları + özel/ayrılmış blok tohumları.
- `backend/internal/store/geo.go` — sözlükleri oluşturma (`EnsureGeoDicts`), sanal sütun ifadeleri, stage→exchange içe aktarma, durum sayımları.
- `backend/internal/store/ipinfo.go` — IP kartı verisi (`IPInfo`) ve sekme sayımları (`TypeCounts`).
- `backend/internal/geoip/cidr.go` — aralık → CIDR.
- `backend/internal/geoip/dbip.go` — DB-IP CSV ayrıştırıcıları (gzip).
- `backend/internal/geoip/city.go` — city MMDB okuyucu.
- `backend/internal/geoip/updater.go` — indirme, doğrulama, içe aktarma, aylık döngü, durum.
- `backend/internal/geoip/testdata/` — küçük örnek `.csv.gz` ve `.mmdb`.
- `backend/internal/api/geoip.go`, `backend/internal/api/ipinfo.go` — uçlar.

**Backend (değişen)**
- `backend/internal/query/filter.go` — sanal alanlar (`extra.*`, DB-IP alanları) izinli alanlara.
- `backend/internal/store/logs.go`, `reader.go` — sanal sütunları SELECT ve WHERE'de ifadeye çevirme.
- `backend/internal/settings/defs.go` — `geoip.auto_update`.
- `backend/internal/api/router.go`, `json.go` (system alanları), `cmd/api/main.go` (geoip kurulum + döngü), `internal/config` (`KYR_GEOIP_DIR`).
- `docker-compose.yml`, `install.sh`, `tests/install/run.sh`.

**Web (yeni)**: `web/src/features/logs/tabs.ts`, `LogTabs.tsx`; `web/src/features/ip/{IpCard.tsx,IpLink.tsx,useIpCard.ts,country.ts,ip.test.tsx}`; `web/src/features/settings/GeoipSection.tsx`.
**Web (değişen)**: `LogsPage.tsx`, `ColumnPicker.tsx`, `lib/logQuery.ts`, `LogDetail.tsx`, `threats/ThreatTable.tsx`, `overview/TopList.tsx`, `components/TopBar.tsx`, `components/Layout.tsx`, `features/settings/SettingsPage.tsx`, `api/types.ts`.

---

### Task 1: GeoIP tabloları, sözlükler ve sanal log sütunları

**Files:**
- Create: `backend/migrations/0013_geoip.sql`, `backend/internal/store/geo.go`, `backend/internal/store/geo_integration_test.go`
- Modify: `backend/internal/query/filter.go`, `backend/internal/query/filter_test.go`, `backend/internal/store/logs.go`, `backend/internal/store/reader.go`, `backend/internal/store/logs_test.go`, `web/src/lib/logQuery.ts` (yalnızca sabit kopyalar), `backend/cmd/api/main.go`

**Interfaces:**
- Produces:
  - Tablolar: `geo_country(prefix String, cc LowCardinality(String))`, `geo_asn(prefix String, asn UInt32, org String)`; ikisi de `ENGINE = MergeTree ORDER BY prefix`. **Tüm prefix'ler IPv6 biçimindedir**; IPv4 `a.b.c.d/n` → `::ffff:a.b.c.d/(96+n)`.
  - Sözlükler: `geo_country_dict` (attr `cc String DEFAULT ''`), `geo_asn_dict` (attr `asn UInt32 DEFAULT 0`, `org String DEFAULT ''`), `LAYOUT(IP_TRIE)`, `PRIMARY KEY prefix`, `LIFETIME(0)`, `SOURCE(CLICKHOUSE(TABLE '<tablo>' DB '<db>' USER '<user>' PASSWORD '<pw>'))`.
  - `func (r *Reader) EnsureGeoDicts(ctx context.Context, db, user, password string) error` — `CREATE OR REPLACE DICTIONARY` ×2 (şifre repoya/migration'a girmez; API açılışında migration'lardan sonra çağrılır).
  - `func (r *Reader) ReloadGeoDicts(ctx context.Context) error` — `SYSTEM RELOAD DICTIONARY` ×2.
  - Sanal sütunlar (store paketi, `virtualCols map[string]virtualCol{expr string; kind string}`), hem SELECT (`<expr> AS \`<ad>\``) hem WHERE'de kullanılır:
    - `src_cc`, `dst_cc` → `dictGetOrDefault('geo_country_dict','cc', srcip, '')` (dstip için aynı); kind `str`.
    - `src_asn`, `dst_asn` → `dictGetOrDefault('geo_asn_dict','asn', …, toUInt32(0))`; kind `u32`.
    - `src_org`, `dst_org` → `dictGetOrDefault('geo_asn_dict','org', …, '')`; kind `str`; **süzülemez**.
    - `extra.<anahtar>` → `extra['<anahtar>']`; kind `str`; anahtar listesi sabittir: `vpntunnel tunnelid tunneltype remip locip xauthuser xauthgroup assignip status reason` (VPN sekmesi için).
    - `raw_head` → `substring(raw, 1, 300)`; kind `str`; **süzülemez** (Diğer sekmesi için; çözümlenmemiş satırlarda `msg` boştur).
  - `query` paketinde yeni alan türü: `src_cc dst_cc` (2 harf, büyük harfe çevrilmiş `[A-Z]{2}` doğrulaması), `src_asn dst_asn` (uint32), `extra.<yukarıdaki anahtarlar>` (string). `src_org`/`dst_org` süzgeçte `bilinmeyen alan`.
- Consumes: mevcut `buildWhere`, `fieldCond`, `logColumns`, `queryRows`.

- [ ] **Step 1: Failing tests (birim)**

```go
// query/filter_test.go
func TestParse_VirtualFields(t *testing.T) {
	f := mustParse(t, "f=dst_cc:de&f=src_asn!:24940&f=extra.vpntunnel:hq")
	// dst_cc büyük harfe çevrilir
	want := []FieldCond{{Field: "dst_cc", Values: []string{"DE"}}, {Field: "src_asn", Negate: true, Values: []string{"24940"}}, {Field: "extra.vpntunnel", Values: []string{"hq"}}}
	// reflect.DeepEqual(f.Fields, want)
}
func TestParse_VirtualFieldErrors(t *testing.T) {
	for _, raw := range []string{"f=dst_cc:DEU", "f=dst_cc:1x", "f=src_asn:abc", "f=src_org:Hetzner", "f=raw_head:x", "f=extra.bogus:x"} { /* hepsi *Error */ }
}
// store/logs_test.go
func TestLogColumns_Virtual(t *testing.T) // logColumns([]string{"src_cc","dst_org","extra.remip"}) hata vermez; "extra.bogus" verir
func TestBuildWhere_VirtualField(t *testing.T) // dst_cc koşulu SQL'de "dictGetOrDefault('geo_country_dict','cc', dstip, '') IN (?)" içerir, arg []string{"DE"}
```

- [ ] **Step 2: Run** `cd backend && go test ./internal/query/ ./internal/store/ -run 'Virtual' -v` → FAIL.

- [ ] **Step 3: Migration `0013_geoip.sql`** — iki tablo + özel/ayrılmış tohum satırları (`INSERT INTO geo_country`): `XL` için `::ffff:10.0.0.0/104`, `::ffff:172.16.0.0/108`, `::ffff:192.168.0.0/112`, `::ffff:100.64.0.0/106`, `::ffff:127.0.0.0/104`, `::ffff:169.254.0.0/112`, `fc00::/7`, `fe80::/10`, `::1/128`; `XR` için `::ffff:0.0.0.0/104`, `::ffff:224.0.0.0/100`, `::ffff:240.0.0.0/100`, `::ffff:192.0.2.0/120`, `::ffff:198.51.100.0/120`, `::ffff:203.0.113.0/120`, `ff00::/8`, `2001:db8::/32`. Bu liste `geo.go` içinde de `PrivateRanges` olarak tutulur (Task 2 içe aktarmada yeniden ekler); migration ve sabit aynı listedir (bir test ikisini karşılaştırır).

- [ ] **Step 4: Implement** `virtualCols`, `logColumns` / `scanDest` / `queryRows` sanal sütun desteği, `fieldCond` sanal ifade desteği, `EnsureGeoDicts`, `ReloadGeoDicts`; `cmd/api/main.go`'da migration'lardan sonra `EnsureGeoDicts(ctx, cfg.CHDatabase, cfg.CHUser, cfg.CHPassword)` (hata → başlatma hatası). `web/src/lib/logQuery.ts` `FILTER_FIELDS`/`LOG_COLUMNS` sabit kopyalarına yeni adlar (etiketler: `src_cc` "Kaynak ülke (DB-IP)", `dst_cc` "Hedef ülke (DB-IP)", `src_asn` "Kaynak ASN", `dst_asn` "Hedef ASN", `src_org` "Kaynak kurum", `dst_org` "Hedef kurum", `extra.vpntunnel` "VPN tüneli", `extra.tunnelid` "Tünel ID", `extra.tunneltype` "Tünel türü", `extra.remip` "Uzak IP", `extra.locip` "Yerel IP", `extra.xauthuser` "VPN kullanıcısı", `extra.xauthgroup` "VPN grubu", `extra.assignip` "Atanan IP", `extra.status` "Durum", `extra.reason` "Neden", `raw_head` "Ham satır (ilk 300)"; LOG_COLUMNS'a `src_org`/`dst_org`/`raw_head` dahil, FILTER_FIELDS'e değil).

- [ ] **Step 5: Integration tests** (`geo_integration_test.go`, mevcut `testutil_test.go` yardımcılarıyla test CH'de):

```go
func TestGeoColumns_EmptyDictionary(t *testing.T)   // EnsureGeoDicts sonrası geo_country'de yalnızca tohumlar varken 8.8.8.8 satırı: src_cc="" dst_asn=0; f=dst_cc:DE → 0 satır, hata yok
func TestGeoColumns_IPv4MappedLookup(t *testing.T)  // geo_country'ye ::ffff:1.2.3.0/120 → DE, geo_asn'a aynı prefix → 64500 "Test AS"; ReloadGeoDicts; dstip 1.2.3.0, 1.2.3.255 → DE/64500; 1.2.4.0 → ""; 192.168.1.10 → XL
func TestGeoMigrationMatchesPrivateRanges(t *testing.T) // geo_country tohumları == PrivateRanges
```

- [ ] **Step 6: Run** `make test` ve `make test-integration` → PASS; `docker compose -f docker-compose.test.yml down -v`.

- [ ] **Step 7: Commit** `feat(store): GeoIP sözlükleri ve sanal log sütunları (DB-IP ülke/ASN, VPN extra alanları)`

---

### Task 2: DB-IP ayrıştırıcıları, aralık→CIDR, içe aktarma ve şehir okuyucu

**Files:**
- Create: `backend/internal/geoip/{cidr.go,cidr_test.go,dbip.go,dbip_test.go,city.go,city_test.go}`, `backend/internal/geoip/testdata/{dbip-country-lite-2026-12.csv.gz,dbip-asn-lite-2026-12.csv.gz,dbip-city-lite-2026-12.mmdb}`
- Modify: `backend/internal/store/geo.go` (içe aktarma), `backend/internal/store/geo_integration_test.go`, `backend/go.mod`, `backend/go.sum`

**Interfaces:**
- Consumes: Task 1 tabloları, `PrivateRanges`, `ReloadGeoDicts`.
- Produces:
  - `func RangeToPrefixes(start, end netip.Addr) ([]netip.Prefix, error)` — iki uç aynı aileden olmalı, `start <= end`; IPv4 uçlar IPv4 prefix döner.
  - `func ToTrieKey(p netip.Prefix) string` — IPv4 → `::ffff:a.b.c.d/(96+n)`, IPv6 → `p.String()`.
  - `type CountryRow struct{ Prefix string; CC string }`, `type ASNRow struct{ Prefix string; ASN uint32; Org string }`.
  - `func ReadCountryCSV(r io.Reader, emit func(CountryRow) error) (rows int, err error)` ve `func ReadASNCSV(r io.Reader, emit func(ASNRow) error) (int, error)` — girdi gzip; DB-IP biçimi: country `start_ip,end_ip,country_code`, asn `start_ip,end_ip,as_number,as_organisation` (RFC 4180 tırnak). Geçersiz satır → hata (satır numarasıyla), sessizce atlanmaz. `ZZ` kodlu satırlar atlanır.
  - `type CityInfo struct{ City, Region, CC string }`; `type CityDB struct{…}`; `func OpenCity(path string) (*CityDB, error)`; `func (c *CityDB) Lookup(ip netip.Addr) (CityInfo, bool)`; `func (c *CityDB) Close() error`. Okuma `maxminddb.Open` (mmap); alanlar `city.names.en`, `subdivisions[0].names.en`, `country.iso_code`.
  - Store: `func (r *Reader) ImportCountry(ctx context.Context, rows func(emit func(geoip.CountryRow) error) error) (int, error)` ve `ImportASN(...)` — `geo_country_stage` (`CREATE TABLE IF NOT EXISTS … AS geo_country`, `TRUNCATE`), 50 000'lik toplu insert, `PrivateRanges` satırlarını ekler (yalnızca country), satır sayısı `minRows` (country 10 000, asn 10 000; testte paket değişkeni ile düşürülebilir) altındaysa takas yapmadan hata, aksi halde `EXCHANGE TABLES geo_country_stage AND geo_country`, ardından `ReloadGeoDicts`. Bağımlılık yönü: `store` → `geoip` (yalnızca satır tipleri); `geoip` store'u import etmez.

- [ ] **Step 1: Failing tests**

```go
func TestRangeToPrefixes(t *testing.T) {
	// 1.2.3.0–1.2.3.255 → [1.2.3.0/24]
	// 1.2.3.1–1.2.3.6 → [1.2.3.1/32 1.2.3.2/31 1.2.3.4/31 1.2.3.6/32]
	// 0.0.0.0–255.255.255.255 → [0.0.0.0/0]
	// 2001:db8::–2001:db8::ffff → [2001:db8::/112]
	// 1.2.3.5–1.2.3.5 → [1.2.3.5/32]
	// hata: start>end, karışık aile
}
func TestToTrieKey(t *testing.T) // 1.2.3.0/24 → "::ffff:1.2.3.0/120"; 2001:db8::/32 → "2001:db8::/32"
func TestReadCountryCSV(t *testing.T) // testdata dosyası: satır sayısı, ilk satırın prefix/cc'si, ZZ atlanır; bozuk satır "satır 3" içeren hata
func TestReadASNCSV(t *testing.T)     // tırnaklı ve virgüllü kurum adı ("Foo, Inc.") doğru okunur
func TestCityLookup(t *testing.T)     // testdata mmdb: bilinen IP → City/Region/CC; bilinmeyen → ok=false
// integration:
func TestImportCountry_SwapAndReload(t *testing.T)   // içe aktar → dictGet doğru; tohumlar korunur
func TestImportCountry_TooFewRowsKeepsOld(t *testing.T) // minRows altı → hata, eski veri ve sözlük aynen
```

`testdata` dosyaları: testin kendisinde değil, `go generate` ile değil — elle küçük (≤ 50 satır) üretilip commit edilir. MMDB için `github.com/maxmind/mmdbwriter` **yalnızca** bir kerelik üretim için `/tmp` altında ayrı bir modülde kullanılır; repo bağımlılığına eklenmez. Üretim adımları rapora yazılır.

- [ ] **Step 2: Run** `go test ./internal/geoip/` → FAIL.
- [ ] **Step 3: Implement** yukarıdaki imzalar.
- [ ] **Step 4: Run** `make test`, `make test-integration` → PASS; down -v.
- [ ] **Step 5: Commit** `feat(geoip): DB-IP ayrıştırıcıları, aralık→CIDR, atomik içe aktarma ve şehir okuyucu`

---

### Task 3: Güncelleyici, ayar ve GeoIP API uçları

**Files:**
- Create: `backend/internal/geoip/updater.go`, `updater_test.go`, `backend/internal/api/geoip.go`, `backend/internal/api/geoip_test.go`
- Modify: `backend/internal/settings/defs.go`, `registry_test.go`, `backend/internal/config/*.go` (`KYR_GEOIP_DIR`, varsayılan `/data/geoip`), `backend/cmd/api/main.go`, `backend/internal/api/router.go`, `backend/internal/api/json.go` (system), `backend/internal/api/users_test.go` (`writeRoutes`), `docker-compose.yml` (api: `./data/geoip:/data/geoip`, env `KYR_GEOIP_DIR=/data/geoip`), `install.sh` (`data/geoip` oluştur, `chown 1000:1000`), `tests/install/run.sh`

**Interfaces:**
- Consumes: Task 2 `ReadCountryCSV`, `ReadASNCSV`, `OpenCity`, store `ImportCountry`, `ImportASN`.
- Produces:
  - Ayar: `{Key: "geoip.auto_update", Module: "geoip", Label: "IP veritabanını otomatik güncelle", Help: "Açıkken DB-IP Lite verisi ayda bir indirilir. Kapalıyken yalnızca elle yükleme yapılır.", Kind: KindBool, Default: true}` (Defs sırasında sona eklenir; web modül etiketi "IP veritabanı").
  - `type Set string` sabitleri `SetCountry="country"`, `SetASN="asn"`, `SetCity="city"`.
  - `type SetStatus struct{ Version string /*"2026-12" veya ""*/; LoadedAt *time.Time; Rows int; Size int64 }`
  - `type Status struct{ Sets map[Set]SetStatus; LastCheck *time.Time; LastError string; Running bool; AutoUpdate bool }`
  - `type Updater struct{…}`; `func NewUpdater(dir string, imp Importer, auto func(ctx) bool, now func() time.Time, baseURL string, client *http.Client) *Updater` — `Importer` arayüzü store'un `ImportCountry/ImportASN`'ını sarar (testte sahte).
  - `func (u *Updater) Status() Status`, `func (u *Updater) City() *geoip.CityDB` (yüklü değilse nil), `func (u *Updater) UpdateNow(ctx) error` (tek uçuş: çalışırken ikinci çağrı `ErrBusy`), `func (u *Updater) Upload(ctx, name string, r io.Reader) error`, `func (u *Updater) Run(ctx)` (açılışta veri yoksa ve auto açıksa hemen; sonra 6 saatte bir: yüklü sürüm bu aydan eskiyse ve auto açıksa güncelle).
  - Dosya adları: `dbip-country-lite-YYYY-MM.csv.gz`, `dbip-asn-lite-YYYY-MM.csv.gz`, `dbip-city-lite-YYYY-MM.mmdb.gz` (indirme), `baseURL` varsayılan `https://download.db-ip.com/free/`. Bu ay 404 → bir önceki ay. İndirilen dosya `dir/tmp/` altına, boyut sınırı 300 MiB, doğrulama sonrası `dir/<set>.<ext>` olarak atomik `rename`; MMDB `.gz`'den açılıp `city.mmdb` olarak saklanır ve `OpenCity` ile doğrulanır (açılamıyorsa eskisi kalır). Sürüm/durum `dir/state.json`.
  - Elle yükleme: kabul edilen adlar `^dbip-(country|asn|city)-lite-(\d{4}-\d{2})\.(csv|csv\.gz|mmdb|mmdb\.gz)$`; country/asn düz `.csv` da kabul edilir (gzip değilse olduğu gibi okunur — `ReadCountryCSV` gzip başlığını algılar).
  - API:
    - `GET /api/geoip` (yönetici) → `{"data": Status}` (JSON alan adları: `sets.{country,asn,city}.{version,loaded_at,rows,size}`, `last_check`, `last_error`, `running`, `auto_update`; bilinmeyen tarihler null).
    - `POST /api/geoip/update` (yönetici) → 202 `{"data":{"started":true}}`; çalışıyorsa 409 `Güncelleme zaten sürüyor`. İş arka planda, istek bağlamından bağımsız (`context.WithoutCancel` + 30 dk zaman aşımı).
    - `POST /api/geoip/upload` (yönetici) → `multipart/form-data`, alan `file`; `http.NewResponseController(w).SetReadDeadline(time.Time{})` ve `SetWriteDeadline(time.Time{})`; `http.MaxBytesReader` 300 MiB; geçersiz ad 400 `Dosya adı tanınmadı (dbip-…-lite-YYYY-AA biçiminde olmalı)`; doğrulama hatası 400 `Dosya geçersiz: <neden>`; başarı 200 `{"data": Status}`.
  - `/api/system`'e: `geoip_version` (country sürümü veya ""), `geoip_error` (son hata veya "").

- [ ] **Step 1: Failing tests** (`updater_test.go`, `httptest.Server` testdata dosyalarını sunar):

```go
func TestUpdater_DownloadsAllSets(t *testing.T)            // sahte sunucu 2026-12 sunar; UpdateNow → Status.Sets[country].Version=="2026-12", Importer çağrıldı, City()!=nil
func TestUpdater_FallsBackToPreviousMonth(t *testing.T)    // 2026-12 → 404, 2026-11 sunulur → Version "2026-11"
func TestUpdater_CorruptDownloadKeepsOld(t *testing.T)     // önce geçerli yükle; sonra sunucu HTML/0 bayt/kesik gzip döner → UpdateNow hata, LastError dolu, Version değişmez, City() eski
func TestUpdater_SingleFlight(t *testing.T)                // eşzamanlı ikinci UpdateNow → ErrBusy
func TestUpdater_AutoOffSkipsRun(t *testing.T)             // auto=false → Run hiçbir istek atmaz
func TestUpdater_UploadNames(t *testing.T)                 // geçerli/geçersiz adlar tablo testi
// api/geoip_test.go
func TestGeoipUpload_Rejects(t *testing.T)   // yanlış ad 400; rastgele ikili "dbip-country-lite-2026-12.csv" 400 ve Status değişmez; izleyici 403
func TestGeoipUpdate_Conflict(t *testing.T)  // çalışırken 409
func TestSystem_GeoipFields(t *testing.T)
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** `main.go`: `Updater` oluştur, `go u.Run(ctx)`, `Options`'a ver.
- [ ] **Step 4: Run** `make test`, `bash tests/install/run.sh` (yeni `data/geoip` + chown kontrolü), shellcheck → PASS.
- [ ] **Step 5: Commit** `feat(geoip): aylık otomatik güncelleme, elle yükleme ve /api/geoip uçları`

---

### Task 4: IP kartı ve sekme sayımları API'si

**Files:**
- Create: `backend/internal/store/ipinfo.go`, `ipinfo_integration_test.go`, `backend/internal/api/ipinfo.go`, `ipinfo_test.go`
- Modify: `backend/internal/api/router.go`

**Interfaces:**
- Consumes: Task 1 sözlükleri, Task 3 `Updater.City()` ve `Status()`.
- Produces:
  - `type IPInfo struct{ IP string; Scope string /*public|private|reserved*/; CC string; ASN uint32; Org string; FGTCountry string; Seen IPSeen; TopPorts []PortCount; TopPeers []PeerCount; Threats uint64 }`
  - `type IPSeen struct{ First, Last *time.Time; Count, AsSrc, AsDst, SentBytes, RcvdBytes, Allowed, Blocked uint64 }`; `type PortCount struct{ Port uint16; Count uint64 }`; `type PeerCount struct{ IP string; Count uint64 }`.
  - `func (r *Reader) IPInfo(ctx context.Context, ip netip.Addr, now time.Time) (IPInfo, error)`:
    - CC/ASN/Org: tek `SELECT dictGetOrDefault(...)` (Task 1 ifadeleri); `XL` → scope private, `XR` → reserved, diğer → public.
    - Seen: `ips_1d` (side src/dst, cnt, bayt; `action` ∈ {accept, close, timeout, server-rst, client-rst} → Allowed, `deny`/`blocked` → Blocked — FortiOS action değerleri; diğerleri yalnızca Count'a); First = min(day) gün başı; Last = `ips_1h` max(hour) bulunur, sonra `logs` içinde `ts >= o saat AND (srcip = ? OR dstip = ?)` max(ts) ile kesinleştirilir.
    - TopPorts (hedef port, IP kaynak olduğunda), TopPeers (karşı IP, her iki yön), FGTCountry (IP hedefse son `dstcountry`, kaynaksa `srccountry`, "Reserved"/boş hariç): `logs`, son 7 gün, `LIMIT 5`, sorgu ayarı `max_execution_time=10`.
    - Threats: `threats_1h` içinde `srcip = ? OR dstip = ?` sum(cnt), tüm saklanan veri.
  - `type TypeCount struct{ Type, Subtype string; Count uint64 }`; `func (r *Reader) TypeCounts(ctx context.Context, now time.Time) ([]TypeCount, error)` — `logs`, son 24 saat, `GROUP BY type, subtype`.
  - API:
    - `GET /api/ip/{ip}` (herkes) → `{"data":{ip, scope, country_code, asn, org, city, region, fgt_country, seen:{first,last,count,as_src,as_dst,sent_bytes,rcvd_bytes,allowed,blocked}, top_ports:[{port,count}], top_peers:[{ip,count}], threats, geo:{loaded:bool, version:string}}}`; tarihler unix ms veya null; `city`/`region` yalnızca scope public ve City() varsa; geçersiz IP 400 `Geçersiz IP adresi`. Özel/ayrılmış IP için CC sözlükten (`XL`/`XR`), şehir aranmaz.
    - `GET /api/logs/counts` (herkes) → `{"data":[{type,subtype,count}]}`; API içinde 60 sn önbellek.

- [ ] **Step 1: Failing tests**

```go
// integration
func TestIPInfo_PublicWithActivity(t *testing.T) // test logs + ips rollup'ları: Count/AsSrc/AsDst, TopPorts sırası, Last kesin ts, Threats
func TestIPInfo_NoGeoData(t *testing.T)          // sözlük yalnızca tohum: 8.8.8.8 → CC "", Scope public, hata yok
func TestIPInfo_Private(t *testing.T)            // 192.168.1.20 → Scope private, CC "XL"
func TestTypeCounts(t *testing.T)                // 24 saatten eski satır sayılmaz
// api
func TestIPInfoHandler_BadIP(t *testing.T)       // "1.2.3", "abc" → 400
func TestIPInfoHandler_ViewerAllowed(t *testing.T)
func TestLogCountsHandler_Cached(t *testing.T)   // ikinci çağrı store'a gitmez (sahte sayaç)
```

- [ ] **Step 2–4:** FAIL → implement → `make test`, `make test-integration` PASS; down -v.
- [ ] **Step 5: Commit** `feat(api): IP bilgi kartı ve sekme sayımları uçları`

---

### Task 5: Web — Log sekmeleri

**Files:**
- Create: `web/src/features/logs/tabs.ts`, `web/src/features/logs/LogTabs.tsx`
- Modify: `web/src/features/logs/LogsPage.tsx`, `ColumnPicker.tsx`, `web/src/lib/logQuery.ts`, `web/src/features/logs/logs.test.tsx`, `web/src/api/types.ts`

**Interfaces:**
- Consumes: `GET /api/logs/counts` (Task 4), sanal alan adları (Task 1).
- Produces:
  - `type LogTabId = "all" | "traffic" | "vpn" | "security" | "system" | "user" | "other"`; `type TrafficSub = "all" | "forward" | "local"`.
  - `export const LOG_TABS: { id: LogTabId; label: string; types: string[]; fields: FieldFilter[]; columns: string[]; empty?: string }[]` — tek tanım kaynağı:

| id | label | types | fields | columns |
|---|---|---|---|---|
| all | Tümü | [] | [] | `DEFAULT_COLUMNS` |
| traffic | Trafik | [traffic] | (alt seçim forward/local → `subtype eq`) | `ts devname srcip src_cc dstip dst_cc dstport service app action sentbyte rcvdbyte policyname` |
| vpn | VPN | [event] | `subtype eq vpn` | `ts devname action msg extra.vpntunnel extra.xauthuser extra.remip extra.status` |
| security | Güvenlik | [utm, anomaly] | [] | `ts devname subtype attack virus url severity action srcip dstip` |
| system | Sistem | [event] | `subtype eq system` | `ts devname level logid msg` |
| user | Kullanıcı | [event] | `subtype ne vpn`, `subtype ne system` | `ts devname subtype user action msg` |
| other | Diğer | [unparsed] | [] | `ts source_ip raw_head` |
  - VPN boş metni: `Bu aralıkta VPN kaydı yok. FortiGate'te VPN olay loglamasının açık olduğundan emin olun.`
  - `export function tabCount(tab, counts: TypeCount[]): number` — sekmenin types/fields koşullarını aynı mantıkla uygular (Trafik tüm alt türler).
  - URL: `tab=<id>` ve `sub=<forward|local>`; yoksa `all`. Sekme değişimi `navigate` (push) ile; kullanıcı `f=`/`q=` parametreleri korunur, `cols=` silinir (sekme varsayılanı geçerli olur). API isteğine sekme ön süzgeci `type=` ve `f=` olarak eklenir; ön süzgeç FilterBar'da kullanıcı süzgeci olarak **görünmez**.
  - ColumnPicker: `active` için `cols` boşsa sekmenin `columns`'u; "Varsayılana dön" sekme varsayılanına; sütun adları `FILTER_FIELDS`/etiket haritasından Türkçe etiketle gösterilir.
  - Sekme etiketi: `Trafik 3.443` biçiminde (tr-TR sayı biçimi), sayılar 60 sn'de bir yenilenir.

- [ ] **Step 1: Failing tests** (`logs.test.tsx`, mevcut MSW/fetch sahte düzeniyle):
  - `renders tabs with 24h counts` — counts cevabı `[{type:"traffic",subtype:"forward",count:3443},{type:"traffic",subtype:"local",count:10},{type:"event",subtype:"system",count:5},{type:"event",subtype:"user",count:2},{type:"event",subtype:"vpn",count:0}]` → "Trafik 3.453", "Sistem 5", "Kullanıcı 2", "VPN 0".
  - `vpn tab sends event+subtype filter and shows empty hint` — istek URL'si `type=event` ve `f=subtype%3Avpn` içerir; boş sonuçta VPN metni.
  - `user tab excludes vpn and system` — `f=subtype%21%3Avpn` ve `f=subtype%21%3Asystem`.
  - `tab switch keeps user filters` — `?f=srcip:10.0.0.1&q=x` iken Sistem sekmesine geç → istek `f=srcip%3A10.0.0.1` ve `q=x` korur; geri → `tab` parametresi önceki değer.
  - `tab default columns and reset` — Trafik'te tablo başlıkları "Kaynak ülke (DB-IP)" içerir; sütun ekle → "Varsayılana dön" Trafik varsayılanına döner.
  - `tabCount` birim testleri.
- [ ] **Step 2–4:** FAIL → implement → `make web-test` PASS, `make web-build` ok.
- [ ] **Step 5: Commit** `feat(web): Loglar sayfasında kategori sekmeleri`

---

### Task 6: Web — IP kartı ve her yerde tıklanabilir IP

**Files:**
- Create: `web/src/features/ip/{IpCard.tsx,IpLink.tsx,useIpCard.ts,country.ts,ip.test.tsx}`
- Modify: `web/src/features/logs/LogsPage.tsx` (IP hücreleri, DB-IP atfı), `LogDetail.tsx`, `web/src/features/threats/ThreatTable.tsx`, `web/src/features/overview/TopList.tsx`, `web/src/components/TopBar.tsx`, `web/src/components/Layout.tsx`, `web/src/api/types.ts`

**Interfaces:**
- Consumes: `GET /api/ip/{ip}` (Task 4).
- Produces:
  - `country.ts`: `countryName(cc: string): string` — `XL` → "Yerel ağ", `XR` → "Ayrılmış", "" → "Bilinmiyor", diğer → `new Intl.DisplayNames(["tr"], {type:"region"}).of(cc) ?? cc`; `countryFlag(cc): string` — yalnızca A–Z iki harfli ve X* olmayan kodlar için bölgesel gösterge emojisi, aksi halde "".
  - `useIpCard(): { ip: string | null; open(ip: string): void; close(): void }` — URL `ip=` parametresi (push).
  - `<IpLink ip={string} />` — buton görünümlü bağlantı; tıklayınca `open(ip)`; boş/`::` değerlerde düz metin.
  - `<IpCard />` — `Layout` içinde bir kez render edilir; mevcut `DetailDrawer` bileşeniyle sağdan çekmece. İçerik sırası: başlık (IP, bayrak, ülke adı, `· şehir (bölge)` varsa), ikinci satır `AS<asn> <org>` (asn 0 ise gizli) ve rozet `Genel IP` / `Yerel ağ` / `Ayrılmış`, FortiGate ülkesi farklıysa küçük not `FortiGate: <ad>`; "Bizde" bölümü (`ilk <tarih> · son <göreli> · <n> kayıt (kaynak <a> / hedef <b>)`, bayt, izin/engel, tehdit sayısı >0 ise kırmızı); "En çok" (portlar, karşı IP'ler — karşı IP'ler de `IpLink`); eylemler: `Kaynak olarak logları` → `/logs?f=srcip:<ip>`, `Hedef olarak logları` → `/logs?f=dstip:<ip>`, `AbuseIPDB'de aç ↗` (yalnızca scope public); altta `IP verisi: DB-IP.com`. `geo.loaded=false` ise kimlik satırı yerine `IP veritabanı henüz yüklenmedi` (yöneticiye Ayarlar bağlantısı). Kayıt yoksa "Bizde" yerine `Bu IP için kayıt yok`.
  - TopBar: `IP sorgula` giriş kutusu; Enter'da IPv4/IPv6 doğrulanır (geçersizse kutunun altında `Geçerli bir IP adresi girin`), geçerliyse `open(ip)`.
  - Loglar tablosunda `srcip dstip transip source_ip` ve LogDetail'deki aynı alanlar, Tehditler ve Genel bakış TopList'teki IP'ler `IpLink` olur. `src_cc`/`dst_cc` hücreleri `bayrak + countryName`. DB-IP sütunlarından biri görünürken tablonun altında atıf satırı.

- [ ] **Step 1: Failing tests** (`ip.test.tsx`):
  - `countryName/countryFlag` — "DE" → "Almanya" ve 🇩🇪, "XL" → "Yerel ağ" ve "", "" → "Bilinmiyor".
  - `opens card from log row and shows identity` — sahte `/api/ip/185.1.2.3` (DE, Frankfurt, Hessen, 24940 Hetzner, seen count 1240) → "Almanya · Frankfurt (Hessen)", "AS24940 Hetzner Online GmbH", "1.240 kayıt", "IP verisi: DB-IP.com".
  - `private ip shows Yerel ağ and no AbuseIPDB link`.
  - `geo not loaded hint`.
  - `top bar search validates` — "1.2.3" → hata metni; "2001:db8::1" → istek atılır.
  - `log links` — "Kaynak olarak logları" href'i `/logs?f=srcip%3A185.1.2.3` (veya eşdeğer kodlama).
  - Mevcut logs/threats/overview testleri geçmeye devam eder.
- [ ] **Step 2–4:** FAIL → implement → `make web-test`, `make web-build`.
- [ ] **Step 5: Commit** `feat(web): IP bilgi kartı, tıklanabilir IP'ler ve IP sorgula kutusu`

---

### Task 7: Web — Ayarlar'da IP veritabanı bölümü

**Files:**
- Create: `web/src/features/settings/GeoipSection.tsx`
- Modify: `web/src/features/settings/SettingsPage.tsx` (Genel sekmesi, yalnızca yönetici — `AdminOnly`), `web/src/api/client.ts` (multipart yükleme yardımcısı `apiUpload(path, file)`), `web/src/features/settings/settings.test.tsx`, `web/src/api/types.ts`

**Interfaces:**
- Consumes: `GET /api/geoip`, `POST /api/geoip/update`, `POST /api/geoip/upload` (Task 3); `geoip.auto_update` ayarı genel ayar formunda zaten görünür (modül etiketi "IP veritabanı" — `SettingsForm` modül etiket haritasına eklenir).
- Produces: Bölüm başlığı `IP veritabanı (DB-IP Lite)`; her set için satır: `Ülke` / `Kurum (ASN)` / `Şehir` — sürüm (`2026-12` veya `Yüklenmedi`), yüklenme zamanı, satır sayısı/boyut; `Son denetim`, `Son hata` (kırmızı, boşsa gizli); düğme `Şimdi güncelle` (çalışırken devre dışı + `Güncelleniyor…`, 3 sn'de bir durum sorgusu, 409'da `Güncelleme zaten sürüyor`); `Dosya yükle` (çoklu dosya seçimi, `.csv,.gz,.mmdb`; her dosya sırayla yüklenir, sonuç dosya adıyla listelenir); açıklama `İnternete kapalı kurulumlarda dosyaları db-ip.com/db/lite'tan indirip buradan yükleyin.`; atıf `IP verisi: DB-IP.com`.

- [ ] **Step 1: Failing tests:** `geoip section shows versions and error`, `update now polls until not running`, `upload sends multipart and shows result`, `viewer does not see section`.
- [ ] **Step 2–4:** FAIL → implement → `make web-test`, `make web-build`.
- [ ] **Step 5: Commit** `feat(web): Ayarlar'da IP veritabanı bölümü`

---

### Task 8: Belgeler

**Files:**
- Modify: `README.md`, `deploy/host/INSTALL.md`, `.env.example` (gerekiyorsa `KYR_GEOIP_DIR`), `docs/backup.md` (geoip verisi yedeğe girmez; yeniden indirilir — `make backup` kapsamını kontrol et)

- [ ] **Step 1:** README: "Log sekmeleri" (sekme tablosu ve koşulları), "IP bilgisi" (kart, DB-IP sütunları ve süzgeç adları `src_cc dst_cc src_asn dst_asn`, özel/ayrılmış `XL`/`XR`, FortiGate ülke alanının ayrı olduğu), "IP veritabanı" (otomatik/elle, `data/geoip`, internet gereksinimi `download.db-ip.com`, CC BY 4.0 atfı, bellek kullanımı — Task 9 ölçümü için yer tutucu `<ölçülecek>`), API tablosuna `GET /api/ip/{ip}`, `GET /api/logs/counts`, `GET /api/geoip`, `POST /api/geoip/update`, `POST /api/geoip/upload` (rol + durum kodları). Mevcut sunucuda yükseltme notu: `data/geoip` UID 1000'e ait oluşturulmalı (api konteyneri yeniden oluşturulmadan önce).
- [ ] **Step 2:** `grep` ile router.go'daki her rotanın README API tablosunda olduğunu doğrula; çıktıyı rapora yapıştır.
- [ ] **Step 3: Commit** `docs: Faz 8 log sekmeleri ve IP bilgisi`

---

### Task 9: Canlı dağıtım ve doğrulama (yalnızca controller)

- [ ] `mkdir -p data/geoip && chown 1000:1000` (kayra = 1000), ardından dağıtım sırası: build → collector (değişmedi ama migration 0013 collector açılışında da çalışabilir; sıra Faz 7 ile aynı) → conntrack → api → web.
- [ ] Doğrula: migration 0013, sözlükler `system.dictionaries` (status LOADED), ilk otomatik indirme tamamlandı (`GET /api/geoip`), **sözlük belleği** `SELECT name, bytes_allocated FROM system.dictionaries` (≤ 300 MB; README yer tutucusunu güncelle), city.mmdb boyutu.
- [ ] Performans: Trafik sekmesi son 24 saat, `src_cc,dst_cc` sütunlarıyla ilk sayfa süresi (< 1 sn); 30 gün `f=dst_cc:US` süresi.
- [ ] Doğruluk örneklemi: FortiGate `dstcountry` ile DB-IP `dst_cc` uyumu (son 24 saat, farklı olanların oranı).
- [ ] IP kartı: bir genel IP, 192.168.1.x, geçersiz giriş; izleyici kartı görür, Ayarlar bölümünü görmez.
- [ ] Log akışı kesintisiz, collector hata yok.
- [ ] README ölçüm satırlarını ve Doğrulama tablosunu güncelle, commit.
