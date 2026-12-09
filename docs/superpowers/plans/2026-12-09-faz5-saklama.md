# Faz 5: Saklama ve sıkıştırma, uygulama planı

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Saklama süresi, disk üst sınırı, sıkıştırma, ham mesaj ve log tipi filtreleri panelden ayarlanır. Değişiklikler yeniden başlatma olmadan uygulanır ve sınır aşılınca en eski günler silinir.

**Architecture:**
- Yeni `internal/settings` paketi tutulur:
  - merkezi ayar kayıt defteri (anahtar, tip, varsayılan, doğrulama, advanced, etiket/açıklama, modül),
  - ClickHouse `settings` tablosu (0005) üzerinde okuma/yazma deposu.
- API şemayı ve değerleri sunar, değişiklikleri doğrulayıp yazar. Yazma işi ayrı, küçük bir yazıcı bağlantısıyla yapılır, çünkü ana API bağlantısı `readonly=2`.
- **Uygulama işini collector yapar:** collector ayarları periyodik okur ve uygulama kancalarını çalıştırır. Kancalar şunlar: TTL ALTER'ları, codec değişimi, ham mesaj ve filtrelerin ingest'e aktarılması, disk üst sınırı janitor'ı. Böylece DDL yetkisi Faz 2'deki gibi yalnız collector'da kalır.
- Ön yüzde Ayarlar sayfası formu şemadan otomatik çizer.

**Tech Stack:** Go (mevcut backend), ClickHouse 26.3, React (mevcut web).

**Spec:** docs/superpowers/specs/2026-12-08-kyr-analyzer-design.md (7.4, 7.6, 7.1 Kayıpsızlık, 11. Faz 5)

## Global Constraints

- Ayarlar ClickHouse `settings` tablosunda (`key`, `value` JSON metni, `updated_at`; ReplacingMergeTree) kalıcıdır. Okumalarda `FINAL` kullanılır. Değişiklik yeniden başlatma gerektirmez: collector ayarları **10 sn**'de bir okur.
- Kayıt defteri tek kaynaktır. API şemayı `/api/settings/schema` ile sunar. Ön yüz ayar alanlarını elle kodlamaz, şemadan çizer.
- DDL'i (ALTER TTL/CODEC, DROP PARTITION) yalnız collector çalıştırır. API ayar yazar, DDL çalıştırmaz.
- Kancalar idempotenttir. Her kanca uygulanan değeri `_applied.<anahtar>` olarak settings tablosuna yazar. İstenen değer uygulanandan farklıysa kanca çalışır. Başarısız kanca loglanır ve bir sonraki turda yeniden denenir. Bu yüzden collector kancalar yüzünden çökmez ve ingest'i durdurmaz.
- Saklama `logs` tablosunda günlük partition'larla (`toYYYYMMDD(ts)`) yapılır:
  - TTL ifadesi: `toDateTime(ts) + INTERVAL N DAY`.
  - Değiştirme: `ALTER TABLE logs MODIFY TTL ... SETTINGS materialize_ttl_after_modify = 0`, böylece tüm veri yeniden yazılmaz.
  - Tablo ayarı: `ttl_only_drop_parts = 1`.
  - `0` gün "sınırsız" demektir (`REMOVE TTL`).
- **Janitor:** 5 dk'da bir çalışır. `kyr` veritabanının diskteki aktif parça boyutu ile spool boyutunun toplamı disk üst sınırını aşarsa `logs`'un en eski partition'ını siler. Bunu sınırın altına inene kadar ya da yalnız bugünün partition'ı kalana kadar tekrarlar; bugünün partition'ı asla silinmez. Her silme loglanır ve sayaçta görünür.
- Disk üst sınırının varsayılanı, collector'ın ilk açılışında hesaplanan boş diskin %70'idir. Bu değer bir kez yazılır.
- Kayıpsızlık: ham mesaj kapatmak ve filtre kuralları **bilinçli** veri atmaktır. Filtrelenen satırlar yeni `filtered` sayacında sayılır ve panelde görünür. Filtre dışındaki hiçbir satır kaybolmaz.
- Ayar değerleri JSON olarak saklanır. Doğrulama hataları API'den Türkçe 400 olarak döner: `{"error":"<anahtar>: <mesaj>"}`.

### Kapsam kararları (bu fazda yok, ertelendi)

- "Şimdi yeniden sıkıştır" işlemi Faz 6'ya kalır (CPU/IO yoğun). Bu fazda codec yalnız yeni parçalara uygulanır; eski parçalar birleşmelerle zamanla yeni codec'e geçer. Arayüzde bu açıkça yazar.
- Filtre modu "yalnız özet tablolara yaz" yok. Özetler `logs` üzerindeki MV'lerle beslendiği için bu ayrı bir ingest yolu gerektirir. v1'de yalnız "saklama" (drop) modu var.
- Ingest ayarları, cihaz saat dilimi ve cihaz grupları sonraki fazlara kalır. Kayıt defteri bunlara yer bırakır.

## Review Focus

1. Ayar yazılırken collector çalışıyorsa ve kanca yarıda hata verirse, sonraki turda yeniden denenir. Ingest durmaz, log akışı sürer.
2. Janitor bugünün partition'ını hiçbir koşulda silmez. Sınır, tek günlük veriden bile küçükse bunu loglar ve döngüye girmez.
3. Geçersiz ayar (negatif gün, bilinmeyen anahtar, enum dışı değer, sınırı diskten büyük) 400 döner ve hiçbir şey yazılmaz. PUT kısmi bir haritadır ve bir anahtar bile geçersizse hiçbiri yazılmaz.
4. Ham mesaj kapatılınca yeni satırlarda `raw` boş olur ve Log detayında "ham mesaj saklanmıyor" yazar; çökmez. Tekrar açılınca yeni satırlarda `raw` geri gelir.
5. Bilinmeyen bir anahtar (eski sürümden kalma ya da `_applied.*`) şema ve formda görünmez, okuma çökmez.

---

### Task 1: Ayar kayıt defteri ve deposu (`internal/settings`)

**Files:**
- Create: `backend/internal/settings/registry.go`, `defs.go`, `store.go` ve testleri (`registry_test.go`, `store_integration_test.go`)

**Interfaces:**
- Produces:
  - Tip ve tanım:
    - `type Kind string` ve değerleri: `KindInt`, `KindBool`, `KindEnum`, `KindRules`.
    - `type Def struct { Key, Module, Label, Help string; Kind Kind; Default any; Advanced bool; Enum []EnumOpt; Min, Max *int64; Unit string; Validate func(any) error }`
  - `func Defs() []Def`: kayıt sırasıyla döner.
  - `func Lookup(key string) (Def, bool)`
  - `func Normalize(key string, raw json.RawMessage) (any, error)`: tip dönüşümü ve doğrulama yapar, Türkçe hata döner.
  - `type Values map[string]any`
  - `func Merge(defaults, stored Values) Values`
  - `type Store struct{...}`
  - `func NewStore(conn driver.Conn) *Store`
  - `func (s *Store) Load(ctx) (Values, error)`: `FINAL` ile okur ve varsayılanlarla birleştirir. Bilinmeyen anahtarlar atlanır, `_applied.*` hariç tutulur.
  - `func (s *Store) Applied(ctx) (map[string]string, error)`
  - `func (s *Store) Put(ctx, changes map[string]any) error`: tek INSERT ile yazar.
  - `func (s *Store) MarkApplied(ctx, key, value string) error`
- Tanımlar (`defs.go`):

  | Anahtar | Tip | Varsayılan | Sınır / değerler | Gelişmiş |
  |---|---|---|---|---|
  | `retention.raw_days` | int | 0 (sınırsız) | 0–3650, birim gün | hayır |
  | `retention.disk_cap_gb` | int | 0 ("henüz hesaplanmadı"; collector ilk açılışta doldurur) | 1–diskin toplamı, GB | hayır |
  | `profile` | enum | `balanced` | `long`, `balanced`, `detailed` | hayır |
  | `compression.level` | enum | `3` | `1`, `3`, `9` (etiket Hızlı/Dengeli/Maksimum) | evet |
  | `ingest.store_raw` | bool | true | — | evet |
  | `retention.minute_days` | int | 90 | 1–365 | evet |
  | `retention.hour_days` | int | 730 | 30–3650 | evet |
  | `filters.rules` | rules | `[]` | `[{type, subtype, action}]` | evet |

  Kurallar:
  - `filters.rules`: alanlar boş olabilir ama en az biri dolu olmalı. Kural sayısı en fazla 50.
  - `profile` yalnız bir etikettir ve kancası yoktur. Ön yüz profil seçince diğer alanları önayar değerleriyle doldurur:
    - `long` = seviye 9, ham kapalı
    - `balanced` = seviye 3, ham açık
    - `detailed` = seviye 3, ham açık, dakika özeti 180 gün
  - Bu önayarlar `defs.go` içinde `ProfilePresets` olarak dışa açılır ve API şemasında gönderilir.

- [ ] **Step 1:** Testleri yaz:
  - Normalize birim testleri:
    - `-1` → hata
    - `"abc"` → hata
    - enum dışı değer → hata
    - kural sayısı 51 → hata
    - boş kural `{}` → hata
  - Merge testi: kayıtlı değer varsayılanı ezer, bilinmeyen anahtar atlanır.
  - Entegrasyon testi (test CH): Put → Load değeri döner; iki Put → son değer kazanır (`FINAL`); MarkApplied → Applied.
  - Testlerin kırmızı çıktığını gör.
- [ ] **Step 2:** Kodu yaz, `make test` ve `make test-integration` yeşil çıksın.
- [ ] **Step 3:** Commit: `feat(settings): ayar kayıt defteri ve ClickHouse deposu`

### Task 2: API: ayar uç noktaları ve disk tahmini

**Files:**
- Modify: `backend/internal/api/router.go`, `handlers.go`, `json.go`, `api_test.go`, `backend/cmd/api/main.go`, `backend/internal/store/system.go` ve testleri
- Create: `backend/internal/api/settings.go` ve testi

**Interfaces:**
- Consumes: Task 1.
- Produces:
  - `GET /api/settings/schema` → `{"data":{"defs":[{key,module,label,help,kind,default,advanced,enum:[{value,label}],min,max,unit}], "presets":{...}}}`. `Validate` gönderilmez.
  - `GET /api/settings` → `{"data":{"values":{...}, "applied":{...}}}`. `applied` yalnız kancalı anahtarları içerir; ön yüz "uygulanıyor…" durumunu buradan gösterir.
  - `PUT /api/settings`:
    - Gövde `{"<anahtar>": <değer>, ...}` biçiminde kısmi bir haritadır.
    - Önce hepsi doğrulanır. Biri bile geçersizse 400 döner ve hiçbiri yazılmaz.
    - `retention.disk_cap_gb` diskin toplamından büyük olamaz (`DiskTotal`).
    - Başarıda 204.
    - Hepsi oturum ister. İçerik tipi `application/json` değilse 415 döner (mevcut login kalıbı).
  - Yazıcı bağlantısı:
    - `cmd/api` ikinci bir ClickHouse bağlantısı açar: `readonly` yok, `max_execution_time` 5 sn, `max_memory_usage` 64 MiB.
    - Bu bağlantı yalnız `settings.Store`'a verilir. Okumalar mevcut readonly bağlantıdan yapılır.
  - `/api/system`:
    - `days_left` hesabı disk üst sınırını dikkate alır: `min(cap − kullanılan, boş disk) / günlük büyüme`. Sınır 0 ise yalnız boş disk kullanılır.
    - Yanıta `disk_cap` (bayt) ve `filtered_1h`/`filtered_24h` alanları eklenir. Bu sayaç Task 3'te üretilir; o zamana kadar 0 döner.

- [ ] **Step 1:** Testleri yaz:
  - Handler testleri (sahte store): şema bilinen anahtarları içerir ve `_applied` görünmez.
  - PUT geçerli → 204 ve store'a yazılır.
  - PUT'ta tek geçersiz anahtar + bir geçerli anahtar → 400 ve hiçbir şey yazılmaz.
  - PUT bilinmeyen anahtar → 400 `bilinmeyen ayar: x`.
  - PUT 415 ve 401 durumları.
  - `days_left` sınırlı hesap birim testi.
  - Testlerin kırmızı çıktığını gör.
- [ ] **Step 2:** Kodu yaz, `make test` ve `make test-integration` yeşil çıksın.
- [ ] **Step 3:** Commit: `feat(api): ayar şeması/okuma/yazma uç noktaları ve sınırlı disk tahmini`

### Task 3: Collector: uygulama döngüsü, kancalar, janitor ve filtreler

**Files:**
- Create:
  - `backend/internal/settings/apply.go`: döngü ve kancalar
  - `backend/internal/retention/janitor.go`
  - testleri (birim + test CH entegrasyonu)
  - `backend/migrations/0008_filtered_counter.sql`: `collector_stats`'a `filtered UInt64 DEFAULT 0` ekler; `logs`'a `ttl_only_drop_parts = 1` ayarını uygular.
- Modify:
  - `backend/internal/ingest/pipeline.go`: çalışma anında değişebilen kurallar, atomik pointer
  - `backend/internal/ingest/counters.go`: `Filtered`
  - `backend/cmd/collector/main.go`: döngüleri başlatır
  - `backend/internal/store`: sayaç yazımı ve okuma (`filtered`)

**Interfaces:**
- Consumes: Task 1 Store/Defs.
- Produces:
  - `type IngestOptions struct{ StoreRaw bool; Rules []Rule }`
  - `(*Pipeline).SetOptions(IngestOptions)`: eşzamanlı güvenli. Parse sonrası kurala uyan satır atılır ve `Filtered` artar. `StoreRaw=false` ise `Log.Raw = ""` olur.
  - Kural eşleşmesi: kuralın dolu alanları satırla eşitse eşleşir, boş alanlar her şeye uyar.
  - `settings.Applier` her 10 sn'de Load ve Applied değerlerini okur, değişen her anahtar için kancayı çalıştırır:
    - `retention.raw_days` → `logs` MODIFY/REMOVE TTL (Global Constraints'teki SETTINGS ile).
    - `retention.minute_days` → `events_1m` MODIFY TTL.
    - `retention.hour_days` → `*_1h` tablolarının hepsinde MODIFY TTL. Tablo listesi `system.tables`'tan değil sabit listeden gelir: `events_1h`, `talkers_1h`, `apps_1h`, `countries_1h`, `threats_1h`.
    - `compression.level` → `logs`'un ZSTD kullanan tüm kolonları için `ALTER TABLE logs MODIFY COLUMN <kol> CODEC(<ön ek>ZSTD(n))`. Mevcut codec ön ekleri korunur; örneğin `DoubleDelta, ZSTD(3)` → `DoubleDelta, ZSTD(9)`. Kolon listesi ve mevcut codec'ler `system.columns.compression_codec`'ten okunur.
    - `ingest.store_raw` ve `filters.rules` → `Pipeline.SetOptions`. DDL yoktur ama `_applied` yine yazılır.
    - `retention.disk_cap_gb == 0` (ilk açılış) → boş diskin %70'i GB olarak yazılır (`Put`).
  - `retention.Janitor` 5 dk'da bir çalışır. Silinen her partition için log yazar ve `janitor_drops` sayacını artırır; bu yalnız loglanır, ayrı kolon yoktur.
- Davranış: kanca hatası loglanır ve `_applied` yazılmaz, sonraki turda yeniden denenir (Review Focus 1). Ingest goroutine'i kancaları beklemez.

- [ ] **Step 1:** Testleri yaz:
  - Birim:
    - Kural eşleşmesi tablosu.
    - `SetOptions` sonrası raw boşaltma ve `Filtered` sayımı.
    - Applier sahte kancalarla: yalnız değişen anahtar çalışır; hata → `_applied` yazılmaz, sonraki turda tekrar denenir.
    - Janitor sahte depoyla: en eski partition'dan başlar, bugünü silmez, tek gün sınırı aşıyorsa durur (Review Focus 2).
  - Entegrasyon (test CH):
    - raw_days=30 sonrası `SHOW CREATE TABLE logs` TTL içerir; 0 sonrası içermez.
    - level=9 sonrası `system.columns` ZSTD(9) gösterir ve ön ek korunur.
    - Janitor gerçek günlük partition'larla en eskisini düşürür.
    - 0008 sonrası `collector_stats.filtered` var.
  - Testlerin kırmızı çıktığını gör.
- [ ] **Step 2:** Kodu yaz, `make test` ve `make test-integration` yeşil çıksın.
- [ ] **Step 3:** Commit: `feat(collector): yeniden başlatmasız ayar uygulama, disk sınırı janitor'ı ve log filtreleri`

### Task 4: Ayarlar sayfası ve canlı deploy

**Files:**
- Create:
  - `web/src/features/settings/{SettingsPage,DiskStatus,SettingsForm,FieldControl,RulesEditor,CollectorHealth}.tsx`
  - testleri
- Modify:
  - `web/src/app/router.tsx` (`/settings`)
  - `web/src/api/types.ts`
  - `web/src/features/logs/LogDetail.tsx`: `raw` boşsa "Ham mesaj saklanmıyor" yazar (Review Focus 4)

**Interfaces:**
- Consumes:
  - `/api/settings/schema`
  - `/api/settings` (GET/PUT)
  - `/api/system`
- Davranış:
  - **Temel bölüm:**
    - DiskStatus: toplam disk, kyr kullanımı, sıkıştırılmış/sıkıştırılmamış boyut ve oran, en eski log, günlük büyüme ve "bu hızla X gün yeter". `days_left` 7'den küçükse `--danger` renginde uyarı gösterilir (spec 7.6).
    - Advanced olmayan alanlar.
    - Profil düğmeleri seçilince formdaki ilgili alanlar `presets`'ten doldurulur, henüz kaydedilmez.
  - **Gelişmiş bölüm** varsayılan olarak katlıdır (`<details>`). Advanced alanlar şemadan çizilir:
    - int → number input ve birim
    - bool → checkbox
    - enum → select
    - rules → RulesEditor: tip/alt tip/aksiyon satırları, ekle ve sil
  - Codec alanının altında "Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer." yazar.
  - Ham mesaj kapatılırken "Kapatırsanız yeni loglarda ham mesaj saklanmaz." uyarısı gösterilir.
  - "Kaydet" yalnız değişen anahtarları PUT eder:
    - 400 mesajı formun üstünde görünür.
    - Başarıda "Kaydedildi, uygulanıyor…" yazar.
    - `applied` değeri istenen değere eşitlenene kadar ilgili alanın yanında "uygulanıyor" rozeti görünür. Bunun için sayfa açıkken `/api/settings` 5 sn'de bir sorgulanır.
  - CollectorHealth: son 1 saatlik ve 24 saatlik sayaçlar (alınan, yazılan, spool'a giden, düşen, ayrıştırılamayan, filtrelenen, UDP çekirdek düşmesi). `dropped > 0` ise `--danger` ile gösterilir.
  - Form şemadan çizilir; ayar anahtarları sayfada sabit kodlanmaz. Yalnız `profile` ve özel uyarı metinleri anahtar adıyla eşleşir.

- [ ] **Step 1:** Testleri yaz:
  - Şemadan 3 tipte alan çizilir.
  - Profil "long" seçilince seviye 9 ve ham kapalı olur, ama PUT atılmaz.
  - Kaydet yalnız değişen anahtarı gönderir.
  - 400 mesajı görünür.
  - `days_left=5` → uyarı görünür.
  - `applied` ≠ istenen değer → "uygulanıyor" rozeti.
  - LogDetail'de boş `raw` → "Ham mesaj saklanmıyor".
  - Testlerin kırmızı çıktığını gör.
- [ ] **Step 2:** Kodu yaz, `make web-test` yeşil çıksın, `docker compose build web` başarılı olsun.
- [ ] **Step 3:** Commit: `feat(web): Ayarlar sayfası (disk durumu, şemadan form, profiller, filtreler)`
- [ ] **Step 4 (controller):**
  1. `docker compose build api collector web`.
  2. Önce collector'ı yeniden oluştur (0008 migration) ve conntrack'i temizle (sudo). Sonra api ve web.
  3. Doğrula:
     - `disk_cap_gb` otomatik doldu.
     - `raw_days=3650` yazılınca 10 sn içinde `logs` TTL'i uygulandı (`SHOW CREATE`). Ardından değer 0'a geri alınır.
     - `compression.level` 3'te kalır, canlıda değiştirilmez.
     - Log akışı sürüyor, `dropped=0`.
  4. Kullanıcıdan tarayıcı kontrolü istenir.
