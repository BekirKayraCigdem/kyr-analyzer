# kyr-analyzer Faz 0–1: Altyapı ve Collector — Uygulama Planı

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Docker/ClickHouse altyapısını kalıcı servis olarak kurmak ve FortiGate syslog'larını UDP/TCP üzerinden kayıpsız toplayıp ayrıştırarak ClickHouse'a yazan Go collector'ı üretmek.

**Architecture:** Tek Go modülü (`backend/`), bu planda yalnızca `cmd/collector` binary'si. API henüz olmadığından migration'ları şimdilik collector açılışta uygular (spec'te `api` uygular; Faz 2'de `api`'ye de eklenir, `Migrate` idempotent). Collector: dinleyici (`internal/syslog`) → kanal → pipeline (`internal/ingest`: parse + batch + disk spool) → ClickHouse yazıcı (`internal/store`). Şema, sıralı SQL migration'larıyla (`backend/migrations/`) kurulur; özet tablolar ClickHouse materialized view'larıdır. Her şey Docker Compose ile, veriler `/opt/kyr-analyzer/data` altında.

**Tech Stack:** Go 1.27, `github.com/ClickHouse/clickhouse-go/v2` (native protokol), ClickHouse `clickhouse/clickhouse-server:26.3` (LTS), Docker CE + Compose plugin, Ubuntu 24.04.

**Spec:** `docs/superpowers/specs/2026-12-08-kyr-analyzer-design.md`

**Sonraki planlar (ayrı dokümanlar):** Faz 2 API, Faz 3–4 ön yüz, Faz 5 saklama/ayarlar, Faz 6 sertleştirme.

## Global Constraints

- Tüm compose servisleri `restart: unless-stopped`, healthcheck'li; Docker log sürücüsü `json-file` ile `max-size: 10m`, `max-file: 3`.
- Kalıcı veriler yalnızca `/opt/kyr-analyzer/data/{clickhouse,spool,caddy,logs}` altında; `data/` ve `.env` git dışında.
- Host portları: `514/udp`, `514/tcp`, `601/tcp` → collector; ClickHouse dışarı açılmaz (entegrasyon testi örneği hariç, yalnızca `127.0.0.1`).
- Collector konteyner içinde root olmayan kullanıcıyla, yüksek portlarda dinler: `5514/udp`, `5514/tcp`, `5601/tcp`; host eşlemesi compose'ta.
- ClickHouse bellek tavanı: `max_server_memory_usage_to_ram_ratio` = `0.5`.
- Veritabanı adı `kyr`; tüm zamanlar UTC (`DateTime64(3, 'UTC')`).
- `tz` yoksa varsayılan saat dilimi `DEVICE_DEFAULT_TZ` = `Europe/Istanbul`.
- Desteklenen kaynak: FortiOS 7.0+, `<PRI>` + `key=value` (RFC 3164/5424 başlığı olsa da olmasa da).
- Hiçbir log sessizce düşmez: ayrıştırılamayan satır `type='unparsed'` olarak saklanır; düşen/spool'lanan/ayrıştırılamayan her şey sayaçlara yansır.
- Kod tanımlayıcıları İngilizce, kullanıcıya dönük dokümanlar Türkçe.

## Review Focus

1. **Cihaz saati yanlış (gelecek/çok eski `eventtime`)** → log alınma zamanıyla saklanmalı, `extra['ts_invalid']` işaretlenmeli; aksi halde uzak partition'lar oluşur ve disk sınırı yanlış günü siler. (Task 4)
2. **Çok uzun mesaj (>64 KiB) veya ham kontrol/UTF-8 dışı baytlar** → panik yok; uzun çerçeve kesilip `unparsed` saklanır, sayaç artar. (Task 3, Task 5)
3. **Collector yeniden başlatılırken bekleyen veri** → SIGTERM'de bellek içi batch flush edilir; diskte kalan spool dosyaları açılışta aktarılır. (Task 8)
4. **Tırnak içinde `=`/boşluk/kaçışlı tırnak, tekrar eden anahtar, IPv6 adresleri** → doğru ayrıştırılır; tekrar edende son değer kazanır. (Task 3, Task 4)
5. **ClickHouse kesintisi sırasında TCP yük altında** → TCP okuyucu kuyruk dolunca bloklanır (geri basınç), FortiGate bekler; kesinti sonrası satır sayısı birebir tutar. (Task 10)

---

## Dosya Yapısı (bu plan)

```
/opt/kyr-analyzer
├── docker-compose.yml               # clickhouse, collector
├── docker-compose.test.yml          # entegrasyon testi için geçici ClickHouse (127.0.0.1:19000)
├── .env.example
├── .gitignore                       # (var) data/ .env node_modules/ dist/
├── Makefile
├── README.md
├── deploy/
│   ├── clickhouse/config.d/kyr.xml  # bellek, log seviyesi, listen
│   └── host/
│       ├── 99-kyr-analyzer.conf     # sysctl
│       └── INSTALL.md               # Docker/Go kurulum adımları
├── docs/fortigate-setup.md          # FortiGate syslog (TCP reliable) CLI
├── backend/
│   ├── go.mod                       # module kyr-analyzer/backend
│   ├── Dockerfile                   # collector imajı
│   ├── cmd/collector/main.go
│   ├── internal/
│   │   ├── config/config.go         # env → Config
│   │   ├── model/log.go             # Log, Device, Stats tipleri
│   │   ├── parser/kv.go             # PRI/başlık + key=value tokenizer
│   │   ├── parser/fortigate.go      # map → model.Log, zaman mantığı
│   │   ├── syslog/framing.go        # TCP çerçeveleme (LF + octet-counting)
│   │   ├── syslog/server.go         # UDP/TCP dinleyiciler
│   │   ├── syslog/udpstats.go       # /proc/net/udp drop sayacı
│   │   ├── ingest/pipeline.go       # parse + batch + sink/spool yönlendirme
│   │   ├── ingest/spool.go          # disk spool
│   │   ├── ingest/counters.go       # atomik sayaçlar
│   │   ├── store/clickhouse.go      # bağlantı, Writer
│   │   └── store/migrate.go         # migration çalıştırıcı
│   ├── migrations/                  # 0001_logs.sql ... (go:embed)
│   └── testdata/fortigate/          # gerçek + temsili örnek loglar
└── tools/replay/                    # ayrı küçük Go modülü, bağımlılıksız
    ├── go.mod
    └── main.go
```

---

### Task 1: Host hazırlığı (Docker, Go, sysctl)

**Files:**
- Create: `deploy/host/99-kyr-analyzer.conf`, `deploy/host/INSTALL.md`

**Interfaces:**
- Produces: `docker` / `docker compose` komutları `kayra` kullanıcısıyla sudo'suz çalışır; host'ta `go` (1.27.x) PATH'te.

- [ ] **Step 1: Docker CE + Compose plugin kur** — Docker'ın resmi apt deposundan (`download.docker.com/linux/ubuntu`, `noble`): `docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin`. `sudo usermod -aG docker kayra`, `sudo systemctl enable --now docker`.
- [ ] **Step 2: Doğrula** — Run: `sg docker -c "docker run --rm hello-world" && docker compose version` · Expected: "Hello from Docker!" ve `Docker Compose version v2.x`.
- [ ] **Step 3: Go 1.27.x kur** — `go.dev/dl/go1.27.<son>.linux-amd64.tar.gz` → `/usr/local/go`; `/etc/profile.d/go.sh` ile PATH'e `/usr/local/go/bin` ve `$HOME/go/bin`. Run: `/usr/local/go/bin/go version` · Expected: `go version go1.27.`
- [ ] **Step 4: sysctl dosyası** — `deploy/host/99-kyr-analyzer.conf`:
  ```
  net.core.rmem_max = 33554432
  net.core.rmem_default = 8388608
  net.core.netdev_max_backlog = 10000
  ```
  `/etc/sysctl.d/` altına symlink, `sudo sysctl --system`. Run: `sysctl net.core.rmem_max` · Expected: `33554432`.
- [ ] **Step 5: `INSTALL.md`** — yukarıdaki adımları Türkçe, kopyalanabilir komutlarla yaz (yeni sunucuya kurulum için).
- [ ] **Step 6: Commit** — `git add deploy/host && git commit -m "chore: host kurulum adımları ve sysctl"`

### Task 2: Repo iskeleti ve ClickHouse servisi

**Files:**
- Create: `docker-compose.yml`, `docker-compose.test.yml`, `.env.example`, `Makefile`, `README.md`, `deploy/clickhouse/config.d/kyr.xml`

**Interfaces:**
- Produces: compose servisi `clickhouse` (iç ağ `kyr`, host adı `clickhouse`, native port 9000); env değişkenleri `CLICKHOUSE_DB=kyr`, `CLICKHOUSE_USER=kyr`, `CLICKHOUSE_PASSWORD`; test örneği `127.0.0.1:19000` (aynı kullanıcı/parola, volume'suz). Make hedefleri: `up`, `down`, `logs`, `ps`, `test`, `test-integration`, `ch` (clickhouse-client kabuğu).

- [ ] **Step 1: `.env.example`** — `CLICKHOUSE_PASSWORD=change-me`, `DEVICE_DEFAULT_TZ=Europe/Istanbul`, `SYSLOG_UDP_PORT=514`, `SYSLOG_TCP_PORT=514`, `SYSLOG_TCP_RELIABLE_PORT=601`. `.env` bu dosyadan rastgele parola ile oluşturulur (`openssl rand -hex 16`), git'e girmez.
- [ ] **Step 2: `docker-compose.yml` — clickhouse servisi** — imaj `clickhouse/clickhouse-server:26.3`; volume'lar `./data/clickhouse:/var/lib/clickhouse`, `./data/logs/clickhouse:/var/log/clickhouse-server`, `./deploy/clickhouse/config.d:/etc/clickhouse-server/config.d:ro`; `ulimits.nofile: 262144`; healthcheck `clickhouse-client --query "SELECT 1"` (interval 10s, retries 10); Global Constraints'teki restart/log ayarları (YAML anchor ile ortak `x-defaults`).
- [ ] **Step 3: `kyr.xml`** — `max_server_memory_usage_to_ram_ratio` 0.5, logger seviyesi `warning`, `<listen_host>0.0.0.0</listen_host>`.
- [ ] **Step 4: `docker-compose.test.yml`** — ayrı proje adı `kyr-test`, aynı imaj, `127.0.0.1:19000:9000`, volume yok.
- [ ] **Step 5: Ayağa kaldır ve doğrula** — Run: `mkdir -p data/{clickhouse,spool,caddy,logs} && docker compose up -d && sleep 20 && docker compose ps && docker compose exec clickhouse clickhouse-client -u kyr --password "$CLICKHOUSE_PASSWORD" -q "SELECT version(), currentDatabase()"` · Expected: servis `healthy`, çıktı `26.3.x	kyr`; `ls data/clickhouse` dolu.
- [ ] **Step 6: Kalıcılık doğrula** — `docker compose down && docker compose up -d` sonrası Step 5 sorgusu yine çalışır; `sudo systemctl restart docker` sonrası konteyner kendiliğinden `Up`.
- [ ] **Step 7: `README.md`** — kısa Türkçe: amaç, `make up`, dizinler, `.env` oluşturma.
- [ ] **Step 8: Commit** — `git add -A && git commit -m "feat: compose iskeleti ve ClickHouse servisi"`

### Task 3: Go modülü ve key=value tokenizer

**Files:**
- Create: `backend/go.mod`, `backend/internal/parser/kv.go`, `backend/internal/parser/kv_test.go`, `backend/testdata/fortigate/*.log`

**Interfaces:**
- Produces: `parser.ParseKV(line []byte) (fields map[string]string, err error)` — baştaki `<PRI>`'yi, varsa RFC 3164 (`Mmm dd hh:mm:ss host `) veya RFC 5424 (`1 TIMESTAMP HOST APP PROCID MSGID SD `) başlığını atlar; `key=value` çiftlerini döndürür. `err` yalnızca hiç çift bulunamazsa `ErrNoFields`. `parser.ErrNoFields` sentinel.

- [ ] **Step 1: Test verisi** — `testdata/fortigate/traffic_forward.log`, `traffic_local.log`: `192.168.1.147`'den gelen gerçek satırlar (tcpdump ile yakala: `sudo tcpdump -i any -n -A -c 200 'src 192.168.1.147 and udp port 514'`, payload'ları satır satır kaydet). Ayrıca FortiOS 7.x log referansına göre temsili `utm_ips.log`, `utm_virus.log`, `utm_webfilter.log`, `utm_app_ctrl.log`, `event_system.log`, `event_vpn.log` (her birinde 2–3 satır; dosya başında `# temsili` yorumu; gerçek örnek geldikçe değiştirilecek).
- [ ] **Step 2: Failing testler (`kv_test.go`)** — tablo tabanlı:
  ```go
  {"pri+plain", `<189>date=2026-12-08 time=15:45:44 devname="FortiGate-60F" srcport=56058`,
      map[string]string{"date":"2026-12-08","time":"15:45:44","devname":"FortiGate-60F","srcport":"56058"}},
  {"quoted with = and space", `<189>msg="a=b c" x=1`, map[string]string{"msg":"a=b c","x":"1"}},
  {"escaped quote", `<189>msg="say \"hi\"" x=1`, map[string]string{"msg":`say "hi"`,"x":"1"}},
  {"empty value", `<189>user="" x=1`, map[string]string{"user":"","x":"1"}},
  {"duplicate key last wins", `<189>a=1 a=2`, map[string]string{"a":"2"}},
  {"ipv6 value", `<189>srcip=2001:db8::1`, map[string]string{"srcip":"2001:db8::1"}},
  {"rfc3164 header", `<189>Dec  8 15:45:44 fgt date=2026-12-08 x=1`, map[string]string{"date":"2026-12-08","x":"1"}},
  {"rfc5424 header", `<189>1 2026-12-08T15:45:44+03:00 fgt - - - - date=2026-12-08 x=1`, map[string]string{"date":"2026-12-08","x":"1"}},
  {"trailing CRLF/NUL", "<189>x=1\r\n\x00", map[string]string{"x":"1"}},
  ```
  Ek testler: `TestParseKV_NoFields` (`"<189>garbage line"` → `ErrNoFields`); `TestParseKV_BinaryBytes` (değerde `\xff\x01` → panik yok, bayt korunur); `TestParseKV_RealSamples` (testdata'daki her satırda `devid`, `type`, `logid` var, hata yok).
- [ ] **Step 3: Çalıştır, FAIL gör** — Run: `cd backend && go test ./internal/parser/ -run TestParseKV -v` · Expected: FAIL (`undefined: ParseKV`).
- [ ] **Step 4: `ParseKV` uygula** — elle yazılmış tek geçişli tarayıcı (regex yok; hot path). Anahtar = `=`'e kadar boşluksuz bayt; değer tırnaklıysa kaçışları çözerek kapanış tırnağına kadar, değilse sonraki boşluğa kadar.
- [ ] **Step 5: PASS gör + benchmark** — Run: `go test ./internal/parser/ -v && go test ./internal/parser/ -bench ParseKV -benchmem` · Expected: PASS; tek gerçek satır < 5 µs.
- [ ] **Step 6: Commit** — `git commit -m "feat(parser): FortiGate key=value tokenizer"`

### Task 4: Log modeli ve FortiGate eşlemesi

**Files:**
- Create: `backend/internal/model/log.go`, `backend/internal/parser/fortigate.go`, `backend/internal/parser/fortigate_test.go`

**Interfaces:**
- Consumes: `parser.ParseKV`.
- Produces:
  - `model.Log` struct — alanlar Task 6'daki `logs` kolonlarıyla birebir: `Ts, ReceivedAt time.Time`; `DevID, DevName, VD, LogID, Type, Subtype, Level, Action, PolicyName, PolUUID, Service, SrcIntf, DstIntf, SrcIntfRole, DstIntfRole, SrcCountry, DstCountry, App, AppCat, User, Hostname, URL, Attack, Severity, Virus, CRLevel, Msg, Transport string`; `PolicyID, Duration, CRScore uint32`; `SrcIP, DstIP, TransIP, SourceIP netip.Addr`; `SrcPort, DstPort, TransPort uint16`; `Proto uint8`; `SentByte, RcvdByte, SentPkt, RcvdPkt, SessionID uint64`; `Extra map[string]string`; `Raw string`.
  - `model.Message{Data []byte; Source netip.Addr; Received time.Time; Transport string}` (`"udp"|"tcp"`).
  - `parser.Parse(msg model.Message, defaultLoc *time.Location) model.Log` — hata döndürmez; ayrıştırılamazsa `Type="unparsed"`, `Ts=Received`, `Raw` dolu.

- [ ] **Step 1: Failing testler (`fortigate_test.go`)**:
  - `TestParse_RealTrafficForward`: gerçek satır → `DevID=="FGT60FTK2109B4C6"`, `DevName=="FortiGate-60F"`, `Type=="traffic"`, `Subtype=="forward"`, `SrcIP==netip.MustParseAddr("10.110.120.20")`, `DstPort==8443`, `Proto==6`, `PolicyID==2`, `Ts.Equal(time.Unix(0,1796733943546445920).UTC().Truncate(time.Millisecond))`.
  - `TestParse_EventtimeUnits`: `eventtime` saniye (10 hane), ms (13), µs (16), ns (19) → aynı an.
  - `TestParse_DateTimeTZ`: `eventtime` yok, `date=2026-12-08 time=15:45:44 tz="+0300"` → `2026-12-08T12:45:44Z`.
  - `TestParse_DefaultTZ`: `tz` yok → `defaultLoc=Europe/Istanbul` ile `12:45:44Z`.
  - `TestParse_FutureClock`: `eventtime` alınma zamanından 2 saat ileride → `Ts==Received`, `Extra["ts_invalid"]` = orijinal değer. Kural: `Ts > Received+1h` veya `Ts < 2000-01-01` geçersiz.
  - `TestParse_UnknownFieldsToExtra`: `foo=bar` → `Extra["foo"]=="bar"`; bilinen alanlar `Extra`'da yok.
  - `TestParse_BadNumberOrIP`: `srcport=abc srcip=nope` → `SrcPort==0`, `!SrcIP.IsValid()`, `Extra["srcport"]=="abc"`, `Extra["srcip"]=="nope"`.
  - `TestParse_IPv6`: `srcip=2001:db8::1` → geçerli IPv6.
  - `TestParse_Unparsed`: `"<189>garbage"` → `Type=="unparsed"`, `Raw=="<189>garbage"`, `Ts==Received`.
  - `TestParse_AllSamples`: testdata'daki her dosyanın her satırı `Type!="unparsed"`.
- [ ] **Step 2: FAIL gör** — Run: `go test ./internal/parser/ -run TestParse_ -v` · Expected: FAIL.
- [ ] **Step 3: `model` tiplerini ve `Parse`'ı uygula** — bilinen alan adları → struct alanı eşlemesi tek bir tabloda (`map[string]func(*Log, string) bool`, false dönerse değer `Extra`'ya). `Raw` her zaman orijinal satır (`\r\n\x00` kırpılmış).
- [ ] **Step 4: PASS gör** — Run: `go test ./internal/parser/ -v` · Expected: PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(parser): FortiGate log modeli ve zaman mantığı"`

### Task 5: Syslog çerçeveleme ve dinleyiciler

**Files:**
- Create: `backend/internal/syslog/framing.go`, `framing_test.go`, `server.go`, `server_test.go`, `udpstats.go`, `udpstats_test.go`

**Interfaces:**
- Consumes: `model.Message`.
- Produces:
  - `syslog.MaxFrame = 64 * 1024`
  - `syslog.SplitFrame(data []byte, atEOF bool) (advance int, token []byte, err error)` — `bufio.SplitFunc`; ilk bayt rakamsa ve `<digits> <` kalıbına uyuyorsa octet-counting, değilse `\n` ayraçlı. `MaxFrame`'i aşan çerçeve: ilk `MaxFrame` bayt token olarak döner, kalanı bir sonraki ayraca kadar atlanır (sayaç `syslog.Counters.Truncated` artar).
  - `syslog.Config{UDPAddr, TCPAddr, TCPReliableAddr string; UDPReadBuffer int}`
  - `syslog.Server` — `New(cfg Config, out chan<- model.Message) *Server`, `Start(ctx) error`, `Addrs() (udp, tcp, tcpReliable net.Addr)` (testlerde `:0` için), `Close() error`. Gönderim `out <- msg` **bloklayıcı** (TCP'de geri basınç; UDP'de taşma çekirdekte olur ve sayılır). Her `Data` kopyalanmış, kendi slice'ı.
  - `syslog.UDPDrops(procNetDir string, port int) (uint64, error)` — `<dir>/udp` ve `<dir>/udp6`'da (biri yoksa atlanır) yerel portu eşleşen satırların `drops` sütunu toplamı.
  - `syslog.Server.Truncated() uint64` — kesilen çerçeve sayısı (Task 9'da `model.Stats.Truncated`'a aktarılır).

- [ ] **Step 1: Failing framing testleri** — `TestSplit_LF` (`"a\nb\n"` → `a`,`b`); `TestSplit_OctetCounting` (`"5 <1>ab3 <2>"` → `<1>ab`,`<2>`); `TestSplit_PartialReads` (octet-counting akışı 1'er bayt `iotest.OneByteReader` ile → aynı tokenlar); `TestSplit_CRLF` (`"a\r\n"` → `a`); `TestSplit_TooLong` (70 KiB satır + `"\nok\n"` → ilk token uzunluğu `MaxFrame`, ikinci `ok`).
- [ ] **Step 2: FAIL gör, uygula, PASS gör** — Run: `go test ./internal/syslog/ -run TestSplit -v`.
- [ ] **Step 3: Failing server testleri** — `TestServer_UDP` (127.0.0.1:0'a datagram → kanaldan `Data` eşit, `Transport=="udp"`, `Source` 127.0.0.1); `TestServer_TCP_LF` ve `TestServer_TCP_Octet` (iki mesaj tek bağlantıda → sırayla iki `Message`, `Transport=="tcp"`); `TestServer_TCPBackpressure` (kapasitesi 1 olan kanal, okunmadan 1000 mesaj yaz → istemci yazması bloklanır/yavaşlar, sonra kanal boşaltılınca 1000'in hepsi gelir).
- [ ] **Step 4: `Server` uygula, PASS gör** — UDP: `SetReadBuffer(cfg.UDPReadBuffer)` (varsayılan 16 MiB), tek okuma döngüsü. TCP: bağlantı başına goroutine, `bufio.Scanner` + `SplitFrame`, `Buffer(…, MaxFrame+16)`.
- [ ] **Step 5: UDPDrops testi** — `testdata/procnet/udp` sabit dosyası (port `0x158A` = 5514, drops 7, ve drops 3 olan başka port satırı; `udp6` yok) → `UDPDrops("testdata/procnet", 5514)==7`. Uygula, PASS.
- [ ] **Step 6: Commit** — `git commit -m "feat(syslog): UDP/TCP dinleyiciler ve çerçeveleme"`

### Task 6: Şema migration'ları ve çalıştırıcı

**Files:**
- Create: `backend/migrations/0001_logs.sql`, `0002_devices.sql`, `0003_rollups.sql`, `0004_collector_stats.sql`, `0005_settings.sql`, `backend/migrations/embed.go`, `backend/internal/store/migrate.go`, `migrate_test.go`, `backend/internal/store/testutil_test.go`

**Interfaces:**
- Produces:
  - `migrations.FS embed.FS`
  - `store.Open(ctx, Options{Addr, Database, User, Password string}) (driver.Conn, error)`
  - `store.Migrate(ctx, conn driver.Conn, fsys fs.FS) (applied []string, err error)` — `schema_migrations(version String, applied_at DateTime)` tablosunu oluşturur; dosyaları ada göre sıralar, uygulanmamışları sırayla çalıştırır. Bir dosya `;\n` ile ayrılmış birden fazla ifade içerebilir.
  - Entegrasyon testleri `KYR_TEST_CLICKHOUSE` (ör. `127.0.0.1:19000`) yoksa `t.Skip`; her test kendi rastgele veritabanını açıp sonunda siler (`testutil_test.go: newTestDB(t) driver.Conn`).
- Şema (kolon adları `model.Log` ile birebir, snake_case):
  - `0001 logs`: `MergeTree`, `PARTITION BY toYYYYMMDD(ts)`, `ORDER BY (devid, type, ts)`. Zaman kolonları `CODEC(DoubleDelta, ZSTD(3))`, diğer tüm kolonlar `CODEC(ZSTD(3))`; tekrar eden metinler (`devid, devname, vd, logid, type, subtype, level, action, policyname, service, srcintf, dstintf, srcintfrole, dstintfrole, srccountry, dstcountry, app, appcat, severity, crlevel, transport`) `LowCardinality(String)`; IP'ler `IPv6` (IPv4'ler `::ffff:` eşlenmiş); `extra Map(String, String)`; `raw String`; `source_ip IPv6`.
  - `0002 devices`: `ReplacingMergeTree(last_seen)`, `ORDER BY devid`; `devid, devname, source_ip, transport, first_seen, last_seen`. (Takma ad/grup Faz 5'te ayrı `device_meta` tablosunda — collector üzerine yazmasın diye.)
  - `0003 rollups` (`SummingMergeTree`, MV'ler `logs`'tan):
    - `events_1m` (`minute DateTime('UTC')`, `devid, vd, type, subtype, action, level`; `cnt, sentbyte, rcvdbyte UInt64`), `TTL minute + INTERVAL 90 DAY`
    - `events_1h` (aynı boyutlar, `hour`), `TTL hour + INTERVAL 730 DAY`
    - `talkers_1h` (`hour, devid, srcip, dstip`; `cnt, sentbyte, rcvdbyte`), `TTL 730 DAY`
    - `apps_1h` (`hour, devid, app, appcat`; `cnt, sentbyte, rcvdbyte`), `TTL 730 DAY`
    - `countries_1h` (`hour, devid, srccountry, dstcountry`; `cnt, sentbyte, rcvdbyte`), `TTL 730 DAY`
    - `threats_1h` (`hour, devid, subtype, signature, severity, action, srcip`; `cnt`), MV filtresi `WHERE type = 'utm'` (FortiOS 7'de UTM logları `type="utm"`, alt tip `ips/virus/webfilter/app-ctrl/...`); `signature = multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname)`. `TTL 730 DAY`
    - `type='unparsed'` satırları MV'lere girmez.
  - `0004 collector_stats`: `MergeTree`, `ORDER BY ts`, `TTL ts + INTERVAL 30 DAY`; `ts DateTime('UTC'), host LowCardinality(String), received, parsed, parse_errors, truncated, written, spooled, spool_replayed, dropped, udp_kernel_drops UInt64` (kümülatif değil, aralık farkı).
  - `0005 settings`: `ReplacingMergeTree(updated_at)`, `ORDER BY key`; `key String, value String, updated_at DateTime64(3,'UTC')`.

- [ ] **Step 1: Failing test** — `TestMigrate_AppliesAllOnce`: boş DB'de `Migrate` → `applied` 5 eleman; ikinci çağrı → `applied` boş; `system.tables`'da `logs, devices, events_1m, events_1h, talkers_1h, apps_1h, countries_1h, threats_1h, collector_stats, settings, schema_migrations` var.
- [ ] **Step 2: FAIL gör** — Run: `docker compose -f docker-compose.test.yml up -d && KYR_TEST_CLICKHOUSE=127.0.0.1:19000 go test ./internal/store/ -run TestMigrate -v` · Expected: FAIL.
- [ ] **Step 3: SQL dosyalarını, `Open`, `Migrate`'i yaz; PASS gör.**
- [ ] **Step 4: Rollup testi** — `TestRollups_Populate`: `logs`'a 3 satır (aynı dakika/cihaz, 2 `accept` 1 `deny`, `sentbyte` 100/200/300) INSERT → `SELECT sum(cnt), sum(sentbyte) FROM events_1m WHERE action='accept'` = `2, 300`; 1 `unparsed` satır `events_1m`'e yansımaz.
- [ ] **Step 5: Commit** — `git commit -m "feat(store): şema migration'ları ve özet tablolar"`

### Task 7: ClickHouse yazıcı

**Files:**
- Create: `backend/internal/store/clickhouse.go`, `clickhouse_test.go`

**Interfaces:**
- Consumes: `store.Open`, `model.Log`.
- Produces:
  - `model.Device{DevID, DevName, Transport string; SourceIP netip.Addr; FirstSeen, LastSeen time.Time}`
  - `model.Stats{Ts time.Time; Host string; Received, Parsed, ParseErrors, Truncated, Written, Spooled, SpoolReplayed, Dropped, UDPKernelDrops uint64}`
  - `store.Writer` — `NewWriter(conn driver.Conn) *Writer`; `InsertLogs(ctx, []model.Log) error` (tek `PrepareBatch` + `Send`, IPv4 → IPv6 eşleme burada; geçersiz IP `::`); `UpsertDevices(ctx, []model.Device) error`; `InsertStats(ctx, model.Stats) error`; `LoadDevices(ctx) (map[string]model.Device, error)`.
  - `ingest.Sink` arayüzü (Task 8'de tanımlanır) `InsertLogs` imzasıyla karşılanır.

- [ ] **Step 1: Failing testler** — `TestWriter_InsertLogs_RoundTrip` (gerçek trafik satırı `parser.Parse` → `InsertLogs` → `SELECT devid, srcip, dstport, ts, extra FROM logs` alanlar eşit; okunan `srcip` Go tarafında `netip.Addr.Unmap()` ile `10.110.120.20`'ye eşit); `TestWriter_Insert10k` (10.000 satır tek çağrıda < 2 sn); `TestWriter_UpsertDevices` (aynı devid iki kez farklı `LastSeen` → `FINAL` sorgusunda tek satır, son `LastSeen`); `TestWriter_InsertStats`.
- [ ] **Step 2: FAIL gör, uygula, PASS gör** — Run: `KYR_TEST_CLICKHOUSE=127.0.0.1:19000 go test ./internal/store/ -v`.
- [ ] **Step 3: Commit** — `git commit -m "feat(store): ClickHouse log/cihaz/sayaç yazıcı"`

### Task 8: Ingest pipeline ve disk spool

**Files:**
- Create: `backend/internal/ingest/counters.go`, `spool.go`, `spool_test.go`, `pipeline.go`, `pipeline_test.go`

**Interfaces:**
- Consumes: `parser.Parse`, `model.Message`, `model.Log`, `model.Device`.
- Produces:
  - `ingest.Sink interface { InsertLogs(ctx context.Context, logs []model.Log) error; UpsertDevices(ctx context.Context, d []model.Device) error }`
  - `ingest.Counters` — atomik `Received, Parsed, ParseErrors, Written, Spooled, SpoolReplayed, Dropped`; `Snapshot() model.Stats` ve `Delta(prev model.Stats) model.Stats`.
  - `ingest.Spool` — `OpenSpool(dir string, maxBytes int64) (*Spool, error)`; `Write(msgs []model.Message) error` (tek dosya `<unixnano>.jsonl`; önce `.tmp` yazıp `rename`; `maxBytes` aşılırsa `ErrSpoolFull`); `Oldest() (path string, msgs []model.Message, ok bool, err error)`; `Remove(path string) error`; `Size() int64`. Spool **ham mesajları** saklar (parse edilmiş log değil) — aktarımda yeniden parse edilir, şema değişikliklerine dayanıklı.
  - `ingest.Pipeline` — `NewPipeline(cfg PipelineConfig, sink Sink, spool *Spool, c *Counters) *Pipeline`; `PipelineConfig{BatchMaxRows int; BatchMaxWait, ReplayInterval time.Duration; DefaultLoc *time.Location}`; `Run(ctx, in <-chan model.Message) error` — `ctx` iptal edilince elindeki batch'i flush edip döner; arka planda spool aktarıcısı.
- Davranış:
  - Batch `BatchMaxRows` (varsayılan 10000) veya `BatchMaxWait` (varsayılan 1s) dolunca flush. Flush: `Parse` → `InsertLogs`; hata → aynı batch'in ham mesajları `spool.Write`; o da `ErrSpoolFull` → `Dropped += len`.
  - Cihaz kaydı: pipeline bellek içinde `devid → Device` tutar (açılışta `LoadDevices` sonucu verilir, bkz. Task 9); yeni cihaz veya `LastSeen` 60 sn'den eski ise flush sonrası `UpsertDevices`.
  - Aktarıcı: her `ReplayInterval` (varsayılan 5s) en eski spool dosyasını yeniden parse edip `InsertLogs`; başarılıysa `Remove`, `SpoolReplayed += n`; hata → bir sonraki tura.

- [ ] **Step 1: Spool testleri (FAIL → uygula → PASS)** — `TestSpool_WriteOldestRemove` (iki yazım → `Oldest` ilk dosyayı ve mesajları birebir döndürür, `Data` baytları ve `Received` korunur); `TestSpool_Full` (`maxBytes=1KiB`, 2 KiB yazım → `ErrSpoolFull`); `TestSpool_SurvivesReopen` (yaz, `OpenSpool` ile yeniden aç → `Oldest` aynı veri; `.tmp` artıkları silinir).
- [ ] **Step 2: Pipeline testleri (sahte `Sink`)** — `TestPipeline_FlushByRows` (`BatchMaxRows=3`, 7 mesaj → `InsertLogs` çağrıları 3,3 ve ctx iptalinde 1); `TestPipeline_FlushByTime` (`BatchMaxWait=50ms`, 1 mesaj → 100 ms içinde yazılır); `TestPipeline_SinkDownThenUp` (sink ilk 3 çağrıda hata → mesajlar spool'a; sink düzelince toplam yazılan satır = gönderilen; spool boş; `Counters.Spooled>0`, `Dropped==0`); `TestPipeline_ShutdownFlush` (ctx iptali → bekleyen batch yazılmış); `TestPipeline_StartupReplaysExistingSpool` (önceden doldurulmuş spool dizini → Run başladıktan sonra hepsi sink'te); `TestPipeline_DeviceUpsert` (iki farklı devid → `UpsertDevices` iki cihaz içerir); `TestPipeline_UnparsedCounted` (`"<189>garbage"` → yazılan logda `Type=="unparsed"`, `ParseErrors==1`).
- [ ] **Step 3: FAIL gör** — Run: `go test ./internal/ingest/ -v -race` · Expected: FAIL.
- [ ] **Step 4: Uygula, PASS gör (race'siz)** — Run: `go test ./internal/ingest/ -v -race` · Expected: PASS.
- [ ] **Step 5: Commit** — `git commit -m "feat(ingest): batch pipeline ve disk spool"`

### Task 9: Collector binary, imaj ve compose servisi

**Files:**
- Create: `backend/internal/config/config.go`, `config_test.go`, `backend/cmd/collector/main.go`, `backend/Dockerfile`, `backend/.dockerignore`, `docs/fortigate-setup.md`
- Modify: `docker-compose.yml` (collector servisi), `.env.example`

**Interfaces:**
- Consumes: `syslog.Server`, `syslog.UDPDrops`, `ingest.Pipeline/Spool/Counters`, `store.Open/Migrate/Writer`, `migrations.FS`.
- Produces: `config.Load() (Config, error)` — env değişkenleri ve varsayılanları:
  `KYR_UDP_ADDR=:5514`, `KYR_TCP_ADDR=:5514`, `KYR_TCP_RELIABLE_ADDR=:5601`, `KYR_UDP_READ_BUFFER=16777216`, `CLICKHOUSE_ADDR=clickhouse:9000`, `CLICKHOUSE_DB=kyr`, `CLICKHOUSE_USER=kyr`, `CLICKHOUSE_PASSWORD` (zorunlu), `DEVICE_DEFAULT_TZ=Europe/Istanbul`, `KYR_BATCH_MAX_ROWS=10000`, `KYR_BATCH_MAX_WAIT=1s`, `KYR_QUEUE_SIZE=100000`, `KYR_SPOOL_DIR=/data/spool`, `KYR_SPOOL_MAX_BYTES=5368709120`, `KYR_STATS_INTERVAL=10s`. Geçersiz değer/eksik parola → hata.

- [ ] **Step 1: Config testleri (FAIL → uygula → PASS)** — `TestLoad_Defaults` (yalnızca parola set → yukarıdaki varsayılanlar); `TestLoad_MissingPassword` (hata); `TestLoad_BadDuration` (`KYR_BATCH_MAX_WAIT=abc` → hata); `TestLoad_BadTZ` (hata).
- [ ] **Step 2: `main.go`** — sıra: config → ClickHouse'a bağlan (hazır olana kadar 2 sn aralıkla, 60 sn'ye kadar dene; bağlanamazsa yine dinlemeye başla, veriler spool'a gider) → `Migrate` → `LoadDevices` → kanal (`KYR_QUEUE_SIZE`) → `Server.Start` → `Pipeline.Run` → her `KYR_STATS_INTERVAL`'da `Counters.Delta` + `Server.Truncated()` farkı + `UDPDrops("/proc/net", 5514)` farkı → `InsertStats` (başarısızsa yalnızca log). SIGTERM/SIGINT → yeni bağlantı kabulünü durdur; açık TCP bağlantılarına 2 sn okuma süresi tanıyıp tamponlarını boşalt, sonra kapat; kanalı boşalt, pipeline flush, çık. Yapılandırılmış log (`log/slog`, JSON) stdout'a.
- [ ] **Step 3: Dockerfile** — multi-stage `golang:1.27-alpine` (`CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/collector`) → `gcr.io/distroless/static-debian12:nonroot`; `USER nonroot`; `EXPOSE 5514/udp 5514/tcp 5601/tcp`.
- [ ] **Step 4: compose `collector` servisi** — `build: ./backend`; `env_file: .env`; ports `"${SYSLOG_UDP_PORT:-514}:5514/udp"`, `"${SYSLOG_TCP_PORT:-514}:5514/tcp"`, `"${SYSLOG_TCP_RELIABLE_PORT:-601}:5601/tcp"`; volume `./data/spool:/data/spool`; `depends_on: clickhouse: condition: service_healthy`; `stop_grace_period: 30s`; ortak restart/log ayarları. `data/spool` sahipliği `65532:65532` (distroless nonroot) — Makefile `up` hedefinde `sudo chown`.
- [ ] **Step 5: Canlı doğrulama (gerçek FortiGate)** — Run: `make up && sleep 30 && make ch Q="SELECT count(), min(ts), max(ts), any(devname) FROM logs WHERE devid='FGT60FTK2109B4C6'"` · Expected: count > 0, `max(ts)` şu anki zamana (UTC) 1 dk içinde yakın, `FortiGate-60F`. Ayrıca `SELECT * FROM devices FINAL` → 60F satırı, `transport='udp'`, `source_ip` `192.168.1.147`. `SELECT count() FROM logs WHERE type='unparsed'` → 0 (değilse örneği incele, testdata'ya ekle, parser'ı düzelt). `SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 3` → satırlar akıyor.
- [ ] **Step 6: `docs/fortigate-setup.md`** — Türkçe: GUI ve CLI ile syslog hedefi; önerilen TCP reliable:
  ```
  config log syslogd setting
      set status enable
      set server "10.1.1.181"
      set mode reliable
      set port 601
      set format default
  end
  ```
  UDP alternatifi (`set mode udp`, `set port 514`) ve "UDP'de kayıp sayılır ama engellenemez" notu; hangi log tiplerinin açılacağı (`config log syslogd filter`).
- [ ] **Step 7: Commit** — `git commit -m "feat(collector): binary, Docker imajı ve compose servisi"`

### Task 10: Replay aracı ve dayanıklılık/yük doğrulaması

**Files:**
- Create: `tools/replay/go.mod`, `tools/replay/main.go`, `tools/replay/main_test.go`
- Modify: `Makefile` (`replay` hedefi), `README.md` (doğrulama bölümü)

**Interfaces:**
- Produces: `replay -file <path> -addr host:port -proto udp|tcp|tcp-octet -eps N -duration D -devid FGTREPLAY0000001` — dosyadaki satırları döngüyle gönderir; her satırda `devid="..."` değerini `-devid` ile değiştirir ve `eventtime`'ı şimdiye çeker (ayrıştırma ve sayım için); bitince gönderilen toplam satırı yazdırır: `sent=<n>`. Saf fonksiyon `rewrite(line []byte, devid string, now time.Time) []byte` test edilir.

- [ ] **Step 1: `rewrite` testi (FAIL → uygula → PASS)** — `TestRewrite`: gerçek satır → `devid="FGTREPLAY0000001"`, `eventtime=<now ns>`; diğer alanlar aynı.
- [ ] **Step 2: Uçtan uca doğruluk** — Run: `make replay ARGS="-proto tcp-octet -addr 127.0.0.1:601 -eps 500 -duration 20s -devid FGTREPLAY0000001"` ardından 5 sn bekle, `SELECT count() FROM logs WHERE devid='FGTREPLAY0000001'` · Expected: `sent` ile birebir eşit.
- [ ] **Step 3: ClickHouse kesintisi (Review Focus 5)** — replay'i `-eps 2000 -duration 90s -devid FGTREPLAY0000002` ile arka planda başlat; 15. saniyede `docker compose stop clickhouse`, 45. saniyede `docker compose start clickhouse`; replay bitince `data/spool` boşalana kadar bekle. Expected: `count()` == `sent`; `collector_stats`'ta `spooled>0`, `dropped==0`.
- [ ] **Step 4: Collector yeniden başlatma (Review Focus 3)** — replay sürerken `docker compose restart collector` (TCP). Replay bağlantı koparsa 1 sn aralıkla yeniden bağlanıp sonraki satırla devam eder; yazılamayan satırı `sent`'e saymaz. Expected: `count()` == `sent`. Syslog TCP'de uygulama seviyesinde onay olmadığından, kapanış anında soket tamponunda kalan birkaç satır kaybolabilir — fark > 0 ise sayısı README'de "bilinen sınır: planlı yeniden başlatmada en fazla N satır" olarak kaydedilir ve kullanıcıya raporlanır (kabul eşiği: %0,1).
- [ ] **Step 5: Yük testi (spec 7.6)** — `-proto tcp-octet -eps 5000 -duration 120s -devid FGTREPLAY0000003`. Expected: `count()` == `sent` (600.000); `docker stats` ile collector RSS < 300 MB, ClickHouse bellek tavanının altında. UDP ile aynı test (`-proto udp -devid FGTREPLAY0000004`): kayıp varsa `collector_stats.udp_kernel_drops` toplamı = `sent - count()`.
- [ ] **Step 6: Test verisini temizle** — `ALTER TABLE logs DELETE WHERE devid LIKE 'FGTREPLAY%'` ve özet tablolarda aynı; `devices` için `DELETE WHERE devid LIKE 'FGTREPLAY%'`.
- [ ] **Step 7: Sunucu yeniden başlatma** — kullanıcıdan onay alarak `sudo reboot`; açılışta `docker compose ps` ikisi de `healthy/Up`, 60F logları akmaya devam ediyor, öncesindeki satırlar duruyor.
- [ ] **Step 8: README doğrulama bölümü + commit** — `git commit -m "feat(tools): replay aracı; faz 1 doğrulamaları"`

---

## Faz 1 bitti sayılır, eğer:

- `go test ./... -race` (entegrasyon dahil) yeşil.
- Gerçek FortiGate-60F logları `logs` ve özet tablolara akıyor, `unparsed` sayısı 0.
- Task 10'daki kesinti, yeniden başlatma ve 5.000 EPS TCP testlerinde `count == sent`.
- Sunucu reboot sonrası her şey kendiliğinden ayakta, veri kaybı yok.
