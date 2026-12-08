# kyr-analyzer — FortiGate Syslog Analyzer: Tasarım

Tarih: 2026-12-08 · Sunucu: `kyr-matrix` (10.1.1.181), Ubuntu 24.04 · Kurulum dizini: `/opt/kyr-analyzer`

## 1. Amaç ve neden

Bir veya birden fazla FortiGate cihazından gelen syslog mesajlarını gerçek zamanlı toplayıp ayrıştıran, hızlı bir analitik veritabanında saklayan ve modern bir web panelinde metrik, grafik ve filtrelenebilir tablolar halinde gösteren, kişisel kullanım için bir log arşivi ve analiz aracı.

Kullanıcı tek kişi (sahibi). Amaç: kendi ağındaki trafiği, tehditleri ve olayları görmek, geriye dönük log tutmak. Yasal saklama (5651) şimdilik kapsam dışı; ileride ayrıca ele alınacak.

## 2. Hedefler

- FortiGate syslog'larını UDP ve TCP (varsayılan 514, yapılandırılabilir) üzerinden kayıpsız ve gerçek zamanlı toplamak.
- Logları alan bazında ayrıştırıp sorgulanabilir şekilde saklamak; tanınmayan alanları kaybetmemek.
- Panelde milisaniyeler mertebesinde dönen analitik görünümler: zaman serisi, top talkers, tehdit özeti, trafik/aksiyon dağılımı.
- Çoklu cihaz: cihazlar otomatik tanınır; her ekranda cihaz bazlı filtre ve "tüm cihazlar" özet görünümü.
- **Sıkıştırma ve saklama kullanıcının elinde:** panelden saklama süresi, disk üst sınırı ve sıkıştırma seviyesi seçilir; disk kullanımı ve gerçek sıkıştırma oranı görünür. Değişiklik yeniden başlatma gerektirmez.
- Docker Compose ile kalıcı servis: tüm servisler `restart: unless-stopped`, veriler `/opt/kyr-analyzer/data` altında; sunucu yeniden başlasa da sistem kendiliğinden ayağa kalkar.
- Modüler yapı: collector, API, veritabanı katmanı ve ön yüz ayrı; uyarı (alerting), raporlama, cihaz yönetimi gibi özellikler mevcut kodu bozmadan eklenebilir.

## 3. Hedef olmayanlar (v1)

- 5651 uyumu (imzalı/zaman damgalı log, hash zinciri).
- Uyarı/alerting, PDF/e-posta raporları, cihaz yönetimi (FortiGate'e API ile bağlanma) — mimari bunlara yer bırakır ama v1'de yok.
- Çok kullanıcı, rol/yetki yönetimi, çok kiracılılık.
- SIEM tarzı korelasyon kuralları, FortiGate dışı cihaz formatları (CEF vb.).
- İnternete açık yayın; sistem yerel ağda (LAN) kullanılacak.

## 4. Anti-hedefler (çalışsa bile başarısızlık sayılır)

- Yük altında veya veritabanı kısa süre erişilemezken logların **sessizce** düşmesi. Kayıp olursa sayılmalı ve panelde görünmeli.
- Kalabalık, okunması zor, göz yoran bir arayüz.
- Konteyner yeniden oluşturulunca veri ya da ayar kaybı.
- Disk dolup sunucunun kilitlenmesi (disk üst sınırı bunu engellemeli).
- Her şeyin tek dosyaya/monolitik koda yığılması.

## 5. Kısıtlar

- Donanım: 4 vCPU, 7.8 GB RAM, ~84 GB boş disk (tek LVM bölümü). ClickHouse bellek ayarları buna göre sınırlandırılmalı (ör. `max_server_memory_usage` ~ %50–60 RAM).
- Docker başlangıçta kurulu değil; Faz 0'da resmi Docker CE + Compose plugin kurulacak.
- UFW kapalı; port 80 ve 514 boş.
- Repo `/opt/kyr-analyzer` içinde git ile tutulur; `data/` ve `.env` git dışında.
- **Desteklenen sürüm:** FortiOS 7.0 ve üzeri.
- **Log hacmi belirsiz:** az da gelebilir, çok da. Sistem her iki uca hazır olmalı (bkz. 7.6).
- **Log kaybı istenmiyor** (bkz. 7.1 "Kayıpsızlık").

### 5.1 Gerçek ortam gözlemi (2026-12-08)

`192.168.1.147` adresindeki **FortiGate-60F** (`devid=FGT60FTK2109B4C6`) şu an bu sunucuya **UDP 514** üzerinden log gönderiyor (henüz dinleyen yok). 40 sn'lik yakalamada ~100 mesaj (~2,5 EPS, boşta). Gözlemler:

- Format: `<PRI>` + FortiGate `key=value`, RFC başlığı yok.
- `eventtime` **nanosaniye** cinsinden (`1796733943546445920`), `tz="+0300"` mevcut.
- Görülen tipler: `traffic/forward`, `traffic/local`; alanlar arasında `poluuid`, `policyname`, `crscore`, `craction`, `crlevel`, `trandisp`, `transip`, `transport`, `sentpkt`, `rcvdpkt`, `srcintfrole`, `dstintfrole` var → şemaya eklenir.
- Parser test verisi bu cihazdan toplanacak; UTM/event örnekleri cihaz ürettikçe eklenecek.

## 6. Yaklaşımlar

| | Yaklaşım | Artı | Eksi |
|---|---|---|---|
| **A (seçildi)** | **ClickHouse + Go (collector + API) + React/TypeScript** | Yüksek sıkıştırma (FortiGate loglarında tipik 10–20x), büyük hacimde milisaniyelik GROUP BY; TTL/codec çalışırken değiştirilebilir → "panelden ayarla" isteğine birebir uyar. Go düşük RAM, yüksek EPS. Ayrıştırma tamamen bizim kontrolümüzde. | Parser'ı kendimiz yazıp test etmeliyiz. |
| B | Vector + ClickHouse + Python/FastAPI + React | Toplama/ayrıştırma hazır araçla, daha az kod. | Mantık iki yere (VRL + Python) bölünür; özel ihtiyaçlar (spool, cihaz kaydı, kayıp sayacı) zorlaşır. |
| C | TimescaleDB + Python + React | Bilindik PostgreSQL. | Sıkıştırma ve analitik hız ClickHouse'un gerisinde; 8 GB RAM'de hacim büyüdükçe fark açılır. |

Elenenler: Elasticsearch/OpenSearch (8 GB RAM için ağır), Grafana (istenen özel, sade UI'yi vermez).

Kullanıcı **A**'yı seçti.

## 7. Mimari

```
FortiGate(lar) ──UDP/TCP 514──▶ [collector (Go)] ──batch insert──▶ [ClickHouse]
                                     │  └─ disk spool (DB erişilemezse)      ▲
                                     └─ cihaz kaydı / sayaçlar               │ SQL
                                                                             │
Tarayıcı ──HTTP 80──▶ [Caddy] ── /api ──▶ [api (Go)] ────────────────────────┘
                         └──── / ──▶ statik React build        └─ retention janitor
```

Servisler (docker-compose):

| Servis | Görev | Dışarı açık port |
|---|---|---|
| `clickhouse` | Veri deposu | Yok (yalnız iç ağ) |
| `collector` | Syslog dinleyici, parser, toplu yazıcı | `514/udp`, `514/tcp`, `601/tcp` (`.env` ile değişir) |
| `api` | REST API, ayarlar, saklama/disk bekçisi, kimlik doğrulama | Yok (Caddy üzerinden) |
| `web` (Caddy) | React build'i sunar, `/api`'yi proxy'ler | `80` (`WEB_PORT` ile değişir) |

Tümü `restart: unless-stopped`, healthcheck'li; `collector` ve `api`, ClickHouse sağlıklı olunca başlar.

### 7.1 Collector (Go)

- **Dinleme:** UDP ve TCP aynı anda. TCP'de hem RFC 6587 octet-counting (FortiGate "reliable" modu) hem satır sonu (LF) çerçeveleme desteklenir. UDP soket alım tamponu büyütülür (`SO_RCVBUF`), host'ta `net.core.rmem_max` artırılır.
- **Ayrıştırma:** FortiGate varsayılan `key=value` formatı (tırnaklı değerler, kaçışlar dahil). Önünde RFC 3164/5424 syslog başlığı olsa da olmasa da çalışır. Bilinen alanlar tipli kolonlara, bilinmeyenler `extra` haritasına gider; hiçbir alan atılmaz.
- **Zaman:** FortiGate `eventtime` varsa o, yoksa `date`+`time`+`tz` kullanılır; `tz` yoksa `.env`'deki `DEVICE_DEFAULT_TZ` (varsayılan `Europe/Istanbul`) varsayılır. Hiçbiri ayrıştırılamazsa alınma zamanı. Veritabanında her şey UTC saklanır; panel tarayıcının saat diliminde gösterir. Her iki zaman (log ve alınma) saklanır. *(Tasarımcının kararı.)*
- **Kayıpsızlık:** Kullanıcı log kaybı istemiyor. Üç katman:
  1. **Önerilen taşıma TCP "reliable" (RFC 6587).** FortiGate'te `config log syslogd setting` → `set mode reliable` (FortiOS bu modda varsayılan portu 601 yapar). Collector bu yüzden `514/udp`, `514/tcp` ve `601/tcp` dinler. TCP'de collector yavaşlarsa FortiGate bekler/tamponlar; paket düşmez. Kurulum dokümanında CLI adımları yer alır.
  2. **UDP desteklenmeye devam eder** ama UDP'de çekirdek seviyesinde düşme engellenemez. Riski azaltmak için büyük soket tamponu + ayrı okuma goroutine'i; düşenler `/proc/net/udp` drop sayacından okunup panelde gösterilir. Panel, UDP ile gelen cihazlar için "TCP reliable moda geçin" uyarısı verir.
  3. **Collector içinde kayıp yok:** ClickHouse yavaş/erişilemezken veriler disk spool'una yazılır. Spool üst sınırı disk üst sınırının parçasıdır; dolarsa (çok uç durum) düşen sayısı kaydedilir.
- **Cihaz tanıma:** `devid` (seri no) birincil anahtar, `devname` görünen ad. Yeni cihaz ilk logla otomatik kaydedilir; kaynak IP de tutulur. VDOM'lar ayrı cihaz değil, ayrı bir filtre (`vd`) olarak sunulur. `devices` tablosunda isteğe bağlı bir "grup" alanı bulunur; HA çiftindeki iki seri no tek grupta birleştirilip seçicide tek cihaz gibi gösterilebilir. *(Tasarımcının kararı.)*
- **Yazma:** Bellek içi sınırlı kuyruk → toplu insert (ör. her 1 sn veya 10.000 satır, hangisi önce gelirse) ClickHouse native protokolü ile.
- **Dayanıklılık:** ClickHouse erişilemezse batch'ler `data/spool/` altına dosya olarak yazılır, bağlantı gelince sırayla aktarılır. Spool da sınırlıdır; dolarsa en yeni loglar düşer ve **düşen log sayacı** artar (panelde görünür). Alınan/yazılan/düşen/ayrıştırılamayan sayaçları periyodik olarak ClickHouse'a yazılır.

### 7.2 API (Go)

- REST + JSON. Uç nokta grupları: `auth`, `devices`, `stats` (özet KPI, zaman serisi, top-N), `logs` (arama/filtre/sayfalama), `threats`, `settings`, `system` (disk, sıkıştırma oranı, collector sayaçları, sağlık).
- Her analitik uç nokta ortak filtre alır: zaman aralığı, cihaz (tek/çok/hepsi), log tipi ve alan filtreleri. Sorgular parametreli; kullanıcı girdisi SQL'e doğrudan gömülmez.
- **Kimlik doğrulama:** tek yönetici kullanıcı; kullanıcı adı/parola `.env`'den (parola hash'li saklanabilir), HTTP-only oturum çerezi. *(Tasarımcının kararı — LAN'da bile panelin parolasız açık olmaması için.)*
- **Retention janitor:** periyodik (ör. 5 dk) çalışır; disk üst sınırı aşılmışsa en eski günlük partition'ları siler. Gün bazlı saklama ClickHouse TTL ile yapılır.

### 7.3 Veritabanı (ClickHouse)

- Ana tablo `logs`: `MergeTree`, `PARTITION BY toYYYYMMDD(ts)` (günlük partition → disk sınırında en eski günü düşürmek ucuz), `ORDER BY (devid, type, ts)` civarı (son hali builder'ın sorgu profiline göre).
- Kolonlar (özet): `ts DateTime64(3)`, `received_at`, `devid`, `devname`, `vd`, `type`, `subtype`, `level`, `action`, `policyid`, `srcip`/`dstip` (IPv6 tipi, IPv4'ler eşlenmiş), `srcport`, `dstport`, `proto`, `service`, `srcintf`, `dstintf`, `srccountry`, `dstcountry`, `app`, `appcat`, `user`, `hostname`, `url`, `sentbyte`, `rcvdbyte`, `duration`, `attack`, `severity`, `virus`, `msg`, `extra Map(String,String)`, `raw String`. Düşük kardinaliteli metinler `LowCardinality`.
- Sıkıştırma: zaman kolonları `Delta/DoubleDelta`, diğerleri `ZSTD(n)`; `n` panelden seçilir.
- Yardımcı tablolar: `devices`, `settings`, `collector_stats`; şema sürümü için `schema_migrations`.
- **Özet tablolar (çekirdek, Faz 1–2):** dakikalık ve saatlik özetler (materialized view): cihaz × tip/aksiyon × zaman; cihaz × kaynak/hedef IP × bayt; uygulama, ülke, tehdit imzası. Kendi saklama süreleri vardır (varsayılan ham: disk sınırına göre, dakikalık: 90 gün, saatlik: 2 yıl). API, istenen aralığa göre otomatik doğru tabloyu seçer: kısa aralık ham, uzun aralık özet. Böylece ham loglar silinmiş olsa bile uzun dönem grafikleri kalır.
- Migration'lar `backend/migrations/` altında sıralı SQL dosyaları; `api` açılışta uygular.

### 7.4 Kullanıcı kontrollü saklama ve sıkıştırma

Ayarlar ekranı iki bölümden oluşur: **Temel** (herkesin göreceği) ve katlanmış **Gelişmiş**.

**Temel:**

- **Disk durumu:** toplam disk, kyr-analyzer'ın kullandığı alan, sıkıştırılmış/sıkıştırılmamış boyut ve gerçek oran, en eski log tarihi, günlük ortalama büyüme ve "bu hızla X gün yeter" tahmini.
- **Saklama süresi (gün):** `ALTER TABLE logs MODIFY TTL` ile anında uygulanır.
- **Disk üst sınırı (GB):** janitor tarafından uygulanır; varsayılan boş diskin ~%70'i.
- **Hazır profil:** "Uzun geçmiş" (yüksek sıkıştırma, ham mesaj kapalı) / "Dengeli" (varsayılan) / "Ayrıntılı" (ham mesaj açık). Profil, aşağıdaki gelişmiş ayarları topluca ayarlar.

**Gelişmiş:**

- **Sıkıştırma seviyesi:** Hızlı (ZSTD 1) / Dengeli (ZSTD 3, varsayılan) / Maksimum (ZSTD 9+). Yeni gelen verilere uygulanır; eski veri için "şimdi yeniden sıkıştır" ayrı ve uyarılı bir işlem (CPU/IO yoğun).
- **Ham mesajı sakla (aç/kapa):** `raw` kolonu diskin büyük kısmını yer; kapatılırsa yalnızca ayrıştırılmış alanlar saklanır. Varsayılan: açık.
- **Özet tablo saklama süreleri** (dakikalık / saatlik).
- **Log tipi filtreleri:** belirli tip/alt tip/aksiyonları saklamama veya yalnızca özet tablolara yazma (ör. `traffic/local` + `deny` gürültüsü). Varsayılan: hepsi saklanır.
- **Ingest ayarları:** batch boyutu, flush aralığı, spool üst sınırı.
- **Varsayılan cihaz saat dilimi** (`tz` alanı olmayan loglar için).
- **Cihaz grupları:** HA çiftlerini tek cihaz olarak birleştirme, cihazlara takma ad verme.

**Genişletilebilirlik — ayar kayıt defteri:** Her modül (retention, ingest, filtreler, ileride alerting/raporlama) kendi ayarlarını merkezi bir kayıt defterine tanımlar: anahtar, tip, varsayılan, doğrulama, `advanced` bayrağı, açıklama ve "uygula" kancası. API bu şemayı `/api/settings/schema` ile sunar; ön yüz formu şemadan otomatik çizer. Yeni bir özellik eklemek = yeni modül + kendi ayar tanımı; ayarlar ekranına elle dokunmak gerekmez. Ayarlar ClickHouse `settings` tablosunda kalıcıdır; collector değişiklikleri periyodik okuyarak yeniden başlatmasız uygular.

### 7.6 Hacme uyum

Hacim bilinmediği için sistem kendini uyarlar:

- Düşük hacimde (örn. bugünkü ~3 EPS) ham loglar disk sınırı içinde yıllarca tutulur.
- Yüksek hacimde disk sınırı en eski ham günleri siler; özet tablolar uzun dönem görünümü korur.
- Ayarlar ekranındaki "bu hızla X gün yeter" tahmini, kullanıcıya profil/sıkıştırma değiştirmesi gerektiğini gösterir; tahmin 7 günün altına düşerse panelde uyarı çıkar.
- Kapasite hedefi: bu sunucuda **5.000 EPS** sürekli yük kayıpsız işlenebilmeli (TCP). Bu beklenen yük değil, üst sınır güvencesi.

### 7.5 Ön yüz (React + TypeScript + Vite)

- Varsayılan koyu tema, açık tema seçeneği. Sade, boşluklu, okunaklı; az ve anlamlı renk.
- Grafikler: ECharts (büyük veri setinde canvas performansı). Veri çekme/önbellek: TanStack Query. Büyük tablolar sanallaştırılmış (virtual scroll).
- Üst çubukta global **zaman aralığı** ve **cihaz seçici** (Tümü / tek / çoklu); tüm sayfalar bunlara uyar, URL'de saklanır (paylaşılabilir/yer imi).
- v1 sayfaları:
  - **Genel Bakış:** KPI kartları (EPS, toplam log, trafik hacmi, engellenen bağlantı, tehdit sayısı), trafik/olay zaman serisi, top kaynak IP, top hedef, top uygulama, top ülke, aksiyon dağılımı.
  - **Log Gezgini:** alan bazlı filtreler + serbest arama, sütun seçimi, satıra tıklayınca tüm alanlar ve ham mesaj.
  - **Tehditler:** IPS, antivirüs, web filtre, uygulama kontrolü olayları; şiddete göre dağılım, en çok tetiklenen imzalar, etkilenen iç IP'ler.
  - **Cihazlar:** cihaz listesi, son görülme, cihaz başına EPS ve log hacmi.
  - **Ayarlar:** 7.4'teki bölüm + collector sağlık/sayaçları.
- Her sayfa ayrı modül (`features/<sayfa>`), ortak bileşenler ayrı; yeni sayfa eklemek mevcutlara dokunmaz.

## 8. Port ve sunucu yapılandırması

- `514/udp`, `514/tcp` ve `601/tcp` doğrudan collector'a publish edilir. Docker daemon root olduğu için 1024 altı port sorunu yoktur; konteyner içi süreç root olmayan kullanıcı ile çalışır (`NET_BIND_SERVICE` yetkisi veya konteyner içinde yüksek port + eşleme).
- Bridge ağ + Docker DNAT ile dış kaynak IP korunur; cihaz kimliği zaten `devid` ile yapılır.
- Web `80` (`WEB_PORT`), ClickHouse dışarı açılmaz.
- Host ayarı: `/etc/sysctl.d/99-kyr-analyzer.conf` ile `net.core.rmem_max`/`rmem_default` artırılır (UDP kaybını azaltmak için).
- UFW şu an kapalı; açılacaksa 22, 80, 514/udp, 514/tcp izinleri gerekir (dokümante edilir, otomatik açılmaz).
- Docker log sürücüsü boyut sınırlı (`json-file`, `max-size`/`max-file`) — konteyner logları diski doldurmasın.

## 9. Klasör yapısı

```
/opt/kyr-analyzer
├── docker-compose.yml
├── .env.example            # portlar, parola, bellek limitleri
├── Makefile                # up, down, logs, test, replay...
├── README.md
├── deploy/
│   ├── caddy/Caddyfile
│   ├── clickhouse/         # config.d/, users.d/ (bellek, log, kullanıcı)
│   └── host/               # sysctl dosyası, Docker kurulum notları
├── backend/                # tek Go modülü, iki binary
│   ├── cmd/collector/
│   ├── cmd/api/
│   ├── internal/
│   │   ├── config/
│   │   ├── syslog/         # UDP/TCP dinleyici, çerçeveleme
│   │   ├── parser/         # FortiGate key=value → Log
│   │   ├── ingest/         # batch, spool, sayaçlar
│   │   ├── store/          # ClickHouse erişimi, sorgular
│   │   ├── api/            # HTTP handler'lar, router
│   │   ├── auth/
│   │   ├── settings/
│   │   └── retention/      # janitor
│   ├── migrations/
│   └── testdata/           # örnek FortiGate logları
├── web/
│   └── src/{app,features,components,api,lib,styles}
├── tools/
│   └── replay/             # örnek logları UDP/TCP ile gönderen test/yük aracı
├── docs/
└── data/                   # git dışında, kalıcı volume'lar
    ├── clickhouse/
    ├── spool/
    ├── caddy/
    └── logs/
```

Gelecek özellikler: `cmd/alerter` + `internal/alerting`, `internal/reports`, `features/alerts` gibi yeni klasörler olarak eklenir.

## 10. Test ve doğrulama

- Parser: gerçek FortiGate log örnekleriyle tablo tabanlı birim testleri (traffic, utm/ips, utm/virus, utm/webfilter, app-ctrl, event/system, event/vpn, tırnak/kaçış/bozuk satır).
- Syslog çerçeveleme: UDP, TCP-LF, TCP octet-counting testleri.
- Entegrasyon: gerçek ClickHouse konteyneri ile insert + sorgu testleri.
- `tools/replay`: örnek logları istenen EPS ile gönderir; uçtan uca ve yük testi (hedef: bu sunucuda en az 5.000 EPS sürekli, kayıpsız).
- Hız hedefleri *(tasarımcının kararı)*: ~100 milyon satırda Genel Bakış uç noktaları 24 saatlik aralıkta p95 < 300 ms, 30 günlük aralıkta p95 < 2 sn; Log Gezgini'nde filtreli ilk sayfa p95 < 1 sn.
- Dayanıklılık: ClickHouse durdur → spool'a yazılıyor mu → başlat → aktarılıyor mu; `docker compose down/up` ve sunucu reboot sonrası veri ve ayarlar duruyor mu.
- Her faz, kendi doğrulama adımları geçmeden kapanmaz.

## 11. Fazlar

| Faz | İçerik | Bitti sayılması için |
|---|---|---|
| 0 — Altyapı | Docker CE + Compose kurulumu, sysctl, repo iskeleti, `.env`, ClickHouse servisi, `data/` dizinleri | `docker compose up` ile ClickHouse sağlıklı; reboot sonrası kendiliğinden açılıyor |
| 1 — Collector | UDP/TCP dinleyici, parser (gerçek 60F loglarıyla), batch yazıcı, spool, sayaçlar, `logs`/`devices` + özet tablo şeması, replay aracı | Replay ile gönderilen loglar ClickHouse'da doğru alanlarla; testler yeşil; DB kesintisinde kayıp yok |
| 2 — API | Router, auth, stats/logs/devices/system uç noktaları, migration çalıştırıcı | Uç noktalar gerçek veriyle doğru sonuç ve hedef sürede dönüyor |
| 3 — Ön yüz temeli | Vite/React iskeleti, tema, layout, global filtreler, giriş ekranı, Genel Bakış | Panel tarayıcıda açılıyor, Genel Bakış canlı veriyi gösteriyor |
| 4 — Analiz sayfaları | Log Gezgini, Tehditler, Cihazlar | Filtreleme/arama milyonlarca satırda akıcı |
| 5 — Saklama & sıkıştırma | Ayar kayıt defteri, Temel/Gelişmiş ayarlar ekranı, profiller, TTL, disk üst sınırı janitor'ı, codec değiştirme, ham mesaj anahtarı, log tipi filtreleri | Ayar değişikliği yeniden başlatmasız uygulanıyor; sınır aşımında eski günler siliniyor |
| 6 — Sertleştirme | Yük testi, healthcheck'ler, yedekleme notları, README | 5.000 EPS hedefi; uzun aralık sorguları hızlı; dokümantasyon tamam |
| Sonra | Alerting, raporlama, cihaz yönetimi, 5651 | Ayrı tasarım turları |

## 12. Builder'a bırakılanlar

- Go kütüphaneleri (router, ClickHouse istemcisi, logger) ve React UI kütüphanesi seçimi (Tailwind vb.).
- `ORDER BY` anahtarının ve batch boyutlarının ince ayarı, ölçüme göre.
- Özet tabloların tam boyut/metrik listesi (yukarıdaki çekirdek liste asgari).
- Sayfaların görsel detayları; Faz 3 öncesinde kullanıcıya mockup gösterilecek.
