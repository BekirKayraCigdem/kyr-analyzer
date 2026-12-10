# kyr-analyzer

FortiGate syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar. Docker Compose ile `/opt/kyr-analyzer` altında kalıcı çalışır.

## Kurulum

Temiz bir Ubuntu 22.04/24.04 sunucuda tek komutla kurulum (repo özel GitHub reposudur; betiği `scp install.sh sunucu:` ile kopyalayın):

```
sudo bash install.sh git@github.com:<kullanici>/<repo>.git
```

Betik Docker'ı kurar (cihazların gerçek kaynak IP'sini görmek için `userland-proxy: false` eklemesi gerekirse Docker daemon'ını yeniden başlatır; bu, sunucudaki tüm konteynerleri yeniden başlatır), deploy key üretip (gerekirse GitHub'a eklemenizi isteyerek) repoyu klonlar, `.env` ve yönetici parolasını ayarlar, yığını başlatır ve conntrack zamanlayıcısını kurar. İdempotenttir: yeniden çalıştırmak yalnızca günceller. `--dry-run` komutları çalıştırmadan listeler, `--no-docker-install` Docker kurulumunu atlar. Test: `bash tests/install/run.sh`.

### Elle kurulum

```
cp .env.example .env        # CLICKHOUSE_PASSWORD'u değiştirin: openssl rand -hex 16
mkdir -p data/{clickhouse,spool,caddy,logs}
make up
make ch Q="SELECT version(), currentDatabase()"
```

## Make hedefleri

`up`, `down`, `logs`, `ps`, `test`, `test-integration`, `ch` (Q boşsa etkileşimli clickhouse-client), `admin-password` (API yönetici parolasını sorar, bcrypt hash'ini `.env`'e yazar), `backup` / `backups` / `restore` (bkz. [docs/backup.md](docs/backup.md)).

## API

Servisler: `api` (iç `8080`, dışarı açık değil) ve `web` (Caddy, host `${WEB_PORT:-80}` → `80`). Caddy `/api/*` isteklerini `api`'ye iletir, diğer yolları imaja gömülü React SPA'dan (`web/`, `kyr-web:local`) sunar. Zaman damgaları unix milisaniyedir; hata gövdesi `{"error":"..."}`.

| Yol | Açıklama |
|---|---|
| `GET /api/health` | Sağlık (oturumsuz); migration'lar bitene dek `503` |
| `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me` | Oturum (çerez `kyr_session`) |
| `GET /api/stats/summary`, `/api/stats/timeseries`, `/api/stats/top` | Genel bakış istatistikleri |
| `GET /api/threats/top` | Tehdit (`type='utm'`) top-N |
| `GET /api/logs`, `GET /api/logs/{id}` | Log arama (keyset sayfalama) ve satır detayı |
| `GET /api/devices`, `GET /api/system` | Cihazlar ve sistem durumu |
| `GET /api/settings/schema` | Ayar tanımları (`defs`) ve profil ön ayarları (`presets`) |
| `GET /api/settings`, `PUT /api/settings` | Geçerli ayar değerleri (`values`) ve uygulanmış olanlar (`applied`); `PUT` gövdesi `{"<anahtar>": <değer>}` JSON nesnesidir (64 KiB'a kadar), başarıda `204`, bilinmeyen anahtar veya geçersiz değerde `400` |

`/api/system` alanları: `disk_total`, `disk_free`, `disk_cap` (`retention.disk_cap_gb` ayarından, bayt), `tables`, `ratio`, `oldest_log`, `daily_growth`, `days_left` (günlük büyümeye göre diskin dolmasına kalan tahmini gün), `collector_last`, `collector_alive`, `last_1h` / `last_24h` (collector sayaçları) ve `filtered_1h` / `filtered_24h` (`filters.rules` kurallarına takılıp bilinçli saklanmayan satırlar). `retention.disk_cap_gb` 1 GB ile disk toplamı arasında verilebilir.

### Sorgu parametreleri

Aşağıdaki parametreler `backend/internal/query` ve `backend/internal/api` kodundan alınmıştır. İstatistik, tehdit ve log uç noktalarının filtre kısmı ortaktır (`/api/devices`, `/api/system` ve ayar uç noktaları parametre almaz).

| Parametre | Uç nokta | Açıklama |
|---|---|---|
| `from`, `to` | tümü (filtre) | Unix ms (yalnızca rakam) veya RFC 3339. `to` boşsa şimdi (en çok 1 dk ilerisi), `from` boşsa `to`'dan 1 sa önce. `from < to` olmalı, aralık en çok 731 gün; `to` hariçtir |
| `devid` | filtre | Tekrarlanabilir (`devid=A&devid=B`); değerler kendi aralarında OR |
| `vd`, `type`, `action` | filtre | Tekrarlanabilir; aynı kural. Ham tabloya geçiş değere değil tabloya bağlıdır: `type` filtresi, `type` kolonu olmayan bir rollup'ta ham tabloyu zorlar; `action` ham tabloyu zorlamaz |
| `f=<alan>[!]:<değer>` | filtre | Alan filtresi, tekrarlanabilir. Alan adının sonuna `!` eklenirse olumsuz (`f=srcip!:10.0.0.1`). Aynı alan ve aynı yön için değerler OR, farklı koşullar AND. IP alanları (`srcip`, `dstip`, `transip`, `source_ip`) IP veya CIDR, sayısal alanlar (`policyid`, `srcport`, `dstport`, `trans_port`, `proto`, `sessionid`) tam sayı kabul eder. Diğer alanlar: `action type logid subtype level policyname service srcintf dstintf srcintfrole dstintfrole srccountry dstcountry app appcat user hostname url attack severity virus crlevel trandisp` |
| `q` | filtre | Serbest metin arama, en çok 256 karakter. UTF-8 büyük/küçük harf duyarsızdır (Türkçe `İ`/`ı` hariç) |
| `limit` | `logs`: 1-500 (varsayılan 100); `stats/top`, `threats/top`: 1-100 (varsayılan 10) | Satır sayısı |
| `columns` | `logs` | Virgülle ayrılmış sütun listesi; boşsa varsayılan sütunlar |
| `cursor` | `logs` | Sayfalama imleci: önceki yanıttaki `next` değeri (son satırın id'si); sonuç `limit`'ten azsa `next` boştur |
| `dim` | `stats/top`: `srcip dstip app appcat srccountry dstcountry action type subtype devid vd`; `threats/top`: `signature srcip dstip severity subtype` | Gruplama boyutu |
| `metric` | `stats/top` | `logs` (varsayılan), `sessions`, `bytes` |
| `group` | `stats/timeseries` | Seriyi böler: `action`, `type` veya `devid` (boşsa tek seri) |

`stats/timeseries` adımı (`meta.step`, ms) istemciden alınmaz; sunucu aralığa göre en çok 360 nokta verecek en küçük adımı seçer (10 sn, 1 dk, 5 dk, 15 dk, 1 sa, 6 sa, 24 sa; kaynağın alt sınırı uygulanır). 360 günü aşan aralıklarda 24 sa adımı geçerli olur ve nokta sayısı 731'e kadar çıkabilir. Zaman aşımında `504` ("sorgu zaman aşımına uğradı") döner; bellek sınırı aşılırsa `504` ("sorgu çok büyük, aralığı daraltın"). Zaman aşımı `KYR_QUERY_TIMEOUT` ile ayarlanır (varsayılan 15 sn, üst sınır 55 sn altında olmalı).

Health ve login dışındaki her uç nokta oturum ister (yoksa `401`).

**`meta.source`**: yanıtın hangi tablodan okunduğunu gösterir: `raw` (ham `logs`), `1m` (`events_1m`), `1h` (saatlik özet tabloları), `1d` (günlük IP özeti `ips_1d`, yalnızca top srcip/dstip). Rollup kaynaklarında aralık kova sınırlarına hizalanır; `meta.from`/`meta.to` fiilen sorgulanan aralıktır.

**Kaynak eşikleri**: seri/özet için aralık ≤ 1 sa ham, ≤ 7 gün ve `from` son 90 gün içindeyse `1m`, aksi halde `1h`; top-N/tehdit için aralık ≤ 2 sa ham, aksi halde `1h`. Top srcip/dstip için: ≤ 2 sa ham, ≤ 7 gün `ips_1h` (`1h`), daha uzunu `ips_1d` (`1d`, UTC gün hizalı). Rollup'ta olmayan bir filtre (alan filtresi, serbest arama `q`, tabloda olmayan `type`) varsa her zaman ham tablo.

**Kimlik doğrulama kurulumu**:

```
make admin-password      # parolayı sorar; KYR_ADMIN_PASSWORD_HASH'i .env'e tek tırnaklı yazar
make up
```

`.env`'de hash tek tırnak içinde olmalıdır (`$` compose'ta yorumlanmasın). Kullanıcı adı `KYR_ADMIN_USER` (varsayılan `admin`). Oturumlar bellektedir: `api` yeniden başlarsa yeniden giriş gerekir. İsteğe bağlı: `KYR_SESSION_TTL`, `KYR_COOKIE_SECURE=true` (HTTPS arkasında), `KYR_QUERY_TIMEOUT`.

```
curl -c cookies -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<parola>"}' http://127.0.0.1/api/auth/login   # 204
curl -b cookies "http://127.0.0.1/api/stats/summary?from=$(( ($(date +%s) - 86400) * 1000 ))"
```

Migration'ları `collector` uygular; `api` bunlar bitene dek bekler ve `/api/health` `503` döner.

## Panel

`web` servisi 5 sayfalık bir arayüz sunar (oturum açılır, her sayfada zaman aralığı seçilir):

- **Genel Bakış**: özet sayıları, zaman serisi ve en çok kullanılan IP/uygulama/ülke listeleri.
- **Log Gezgini**: filtre, serbest arama ve sütun seçimi ile ham loglar, satır detayı, imleçli sayfalama.
- **Tehditler**: `type='utm'` kayıtlarından imza, kaynak/hedef IP ve önem derecesine göre top-N.
- **Cihazlar**: FortiGate listesi, son log zamanı, aktarım türü (TCP/UDP) ve durum.
- **Ayarlar**: saklama süreleri, disk üst sınırı, profil, sıkıştırma, ham mesaj saklama ve filtre kuralları; collector sağlık sayaçları (alınan/yazılan/spool/düşen/filtrelenen) ve disk durumu. Değişiklikler `PUT /api/settings` ile uygulanır.

**UDP uyarısı**: UDP ile log gönderen bir cihaz varsa Cihazlar ve Genel Bakış sayfalarında uyarı gösterilir (UDP'de teslim onayı yoktur, kayıp tespit edilemez); TCP'ye geçilmesi önerilir.

## İşletim

### Güncelleme (çalışan sunucuda)

Kullanıcıya ait bir ağaçta önce `git pull --ff-only` çalıştırılır. `install.sh` ile kurulmuş (root'a ait) bir ağaçta ise `sudo bash install.sh <repo>` yeniden çalıştırılır (deploy anahtarı root'un `~/.ssh` dizinindedir; düz `git pull` orada başarısız olur) ya da `sudo git -C /opt/kyr-analyzer pull --ff-only` ve ardından aşağıdaki derleme ve yeniden oluşturma adımları uygulanır. Sonra:

```
docker compose build api collector web
docker compose up -d --no-deps --force-recreate --wait collector
sudo systemctl start kyr-conntrack-fix.service      # conntrack temizliği (zamanlayıcı kuruluysa); elle: sudo conntrack -D -p udp --dport 514
docker compose up -d --no-deps --force-recreate api
docker compose up -d --no-deps --force-recreate web
```

Sıra önemlidir: migration'lar collector açılırken çalışır, `api` bunlar bitene dek `503` döner; bu yüzden önce collector, sonra api, en son web yeniden oluşturulur. Bir güncellemeden sonraki ilk açılışta migration'lar çalışırken collector ve api dakikalarca hazır olmayabilir; healthcheck `start_period` 600 sn olduğundan `up --wait` bu süre boyunca bekler, ilerlemeyi `docker compose logs -f collector` ile izleyebilirsiniz. Bu yalnızca çalışan (canlı) ağaç içindir; eski bir `deploy/` dizinini asla `git checkout` ile geri almayın (canlı yapılandırmayı ezer).

### Conntrack

Collector konteyneri yeniden oluşturulduğunda (ve sunucu açılışında) Docker'ın DNAT kuralı kısa süre yokken gelen UDP paketleri NAT'sız bir conntrack kaydı açar; trafik hiç kesilmediği için kayıt düşmez ve loglar konteynere ulaşmaz. `kyr-conntrack-fix` zamanlayıcısı bu kayıtları dakikada bir siler (`install.sh` kurar; elle kurulum: `deploy/host/INSTALL.md`). Ayrıca `userland-proxy=false` gerekir, yoksa cihazlar kaynak IP yerine ağ geçidi IP'sini görür.

### Collector sağlığı

Docker healthcheck'i collector için şu durumlarda `unhealthy` der: spool'da veri var ve 60 sn'dir hiçbir yazma olmadı (hiç yazma olmadıysa süre işlem başlangıcından sayılır, yani ClickHouse kapalı açılışta takılan spool da işaretlenir) veya pipeline kalp atışı 60 sn'den eski (ana döngü ölü) ya da TCP dinleyici yanıt vermiyor (ör. açılışta migration sürerken) ya da sağlık dosyası yok/bozuk. Docker 10 sn aralıkla 3 başarısız kontrolden sonra işaretler; ClickHouse kesintisinde yaklaşık 80-90 sn sonra `unhealthy` olur (ölçüm: +81 sn), ClickHouse dönünce 16 sn içinde `healthy`'ye döner. Kısa kesintilerde (yaklaşık 60 sn altı) collector sağlıklı kalır; veri spool'a yazılır ve geri boşaltılır. Docker `unhealthy` konteyneri yeniden başlatmaz.

### Yedekleme

`make backup`, `make backups`, `make restore NAME=... CONFIRM=yes`; yedekler `data/clickhouse/backups/` altındadır (okumak için sudo gerekir). Ayrıntı ve geri yükleme: [docs/backup.md](docs/backup.md).

### Sorun giderme

- **Log gelmiyor**: `make ps` ile collector'ın `healthy` olduğunu, `make ch Q="SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 5"` ile `received` sayacını kontrol edin. `received` 0 ise: FortiGate'te syslog hedef IP/port/protokolü (`docs/fortigate-setup.md`), sunucuda `userland-proxy=false` ve bayat conntrack kaydı (`sudo conntrack -D -p udp --dport 514`; zamanlayıcı kurulu mu: `systemctl status kyr-conntrack-fix.timer`) en sık nedenlerdir. UDP kaynağı gateway IP'si görünüyorsa userland-proxy açıktır.
- **Disk doluyor**: Ayarlar sayfasında disk üst sınırını (`retention.disk_cap_gb`) ve saklama sürelerini düşürün; `/api/system` içindeki `days_left` ve `disk_cap` durumu gösterir. Sınır aşılırsa en eski günlük veri silinir.
- **API 504 ("sorgu zaman aşımına uğradı" / "sorgu çok büyük, aralığı daraltın")**: aralığı daraltın veya filtre ekleyin. Ham tabloya düşen sorgular (`f=`, `q`, uzun aralıkta `type`) rollup'tan yavaştır; serbest arama en pahalısıdır. `KYR_QUERY_TIMEOUT` (varsayılan 15 sn, 55 sn altı) zaman aşımı sınırını yükseltir.

## Dizinler

- `data/` kalıcı veri (git dışı): `clickhouse`, `spool`, `caddy`, `logs`
- `deploy/` servis yapılandırmaları
- `docs/` tasarım ve planlar

`.env` git'e girmez.

## Doğrulama

Replay aracı (`tools/replay`, ayrı Go modülü) dosyadaki satırları döngüyle gönderir; her satırda `devid` değerini `-devid` ile değiştirir, `eventtime`'ı şimdiye çeker ve bitince `sent=<n>` yazdırır.

```
make replay ARGS="-proto tcp-octet -addr 127.0.0.1:601 -eps 500 -duration 20s -devid FGTREPLAY0000001"
make ch Q="SELECT count() FROM logs WHERE devid='FGTREPLAY0000001'"
```

Ölçülen sonuçlar (2026-12-08, tek sunucu, Docker):

| Test | sent | count() | Sonuç |
|---|---|---|---|
| Uçtan uca TCP octet, 500 EPS, 20 sn | 9.995 | 9.995 | eşit |
| ClickHouse kesintisi (15.-45. sn stop/start), 2000 EPS, 90 sn | 179.980 | 179.980 | eşit; spooled=6.989, dropped=0, spool boşaldı |
| Collector yeniden başlatma (TCP, 1000 EPS, 40 sn) | 37.921 | 37.920 | fark 1 satır (%0,003) |
| Collector yeniden başlatma, kapanış boşaltma sonrası (TCP octet, 2000 EPS, 60 sn) | 115.981 | 115.980 | fark 1 satır (%0,0009); kopya yok, collector_stats: received = written = 115.985, dropped = 0 |
| Yük TCP octet, 5000 EPS, 120 sn | 599.950 | 599.950 | eşit; collector RSS en çok 168 MiB, ClickHouse en çok 862 MiB |
| Yük UDP, 5000 EPS, 60 sn | 299.950 | 299.950 | eşit; udp_kernel_drops=0 |

Bilinen sınır: planlı yeniden başlatmada en fazla 1 satır (ölçüm; kabul eşiği %0,1); collector'ın okuduğu her mesaj yazıldı, fark göndericinin bağlantı koparken yazdığı satırdır. Kapanışta dinleyiciler yeni bağlantı kabul etmez, canlı TCP bağlantılarına 1 sn okuma süresi verilir (çekirdek tamponu boşalır) ve okunmuş mesajlar pipeline'a 5 sn'ye kadar beklenerek iletilir; iletilemeyen mesaj `collector_stats.dropped`'a sayılır. Syslog TCP'de uygulama seviyesinde onay yoktur: göndericinin soket tamponunda kalıp sunucuya ulaşmayan baytlar ölçülemez. Replay yazamadığı satırı `sent`'e saymaz, 1 sn aralıkla yeniden bağlanıp sonraki satırla devam eder.

### Faz 6 ölçümleri (2026-12-10)

**Yük ve dayanıklılık** (tek sunucu, Docker, canlı yığın; `tools/replay` ile):

| Test | sent | count() | Sonuç |
|---|---|---|---|
| TCP, 5000 EPS, 10 dk | 2.999.650 | 2.999.650 | eşit; collector_stats received = written = 3.000.448, dropped=0, spooled=0; sağlık 44/44 `healthy`; collector RSS en çok 204 MiB, ClickHouse 1,24 GiB |
| UDP, 5000 EPS, 2 dk | 599.900 | 599.900 | eşit; udp_kernel_drops=0, dropped=0 |
| ClickHouse kesintisi 60 sn, 2000 EPS | 239.980 | 239.980 | eşit; spooled = spool_replayed = 153.167, dropped=0; collector `healthy` kaldı (60 sn kesinti, eşikten uzun değil) |
| ClickHouse kesintisi 151 sn, 200 EPS | 39.998 | 39.998 | eşit; `unhealthy` +81 sn'de, ClickHouse dönüşünden 16 sn sonra (+167 sn) `healthy` |
| `docker compose down` / `up` | FGTREPLAY 3.879.528 satır önce = sonra | | ayar (`hour_days` 731) korundu, 730'a geri alındı |
| Test verisi temizliği | | | 10 tablonun hepsinde 0 satır kaldı; gerçek akış 37 satır/dk devam etti |
| Sunucu yeniden başlatma | | | kullanıcı onayı bekliyor (yapılmadı) |
| conntrack zamanlayıcısı kurulumu | | | kullanıcı onayı bekliyor (yapılmadı) |

**Sorgu performansı** (`make bench`, test ClickHouse, sentetik veri): hedef 100 M satırdı; tohumlama süresi sınırı (chunk 0 = 448 sn, tam 100 M yaklaşık 75 dk) nedeniyle 40 M satır (12 gün: 2026-11-28 ile 12-10) ile durduruldu, ölçüm bu hacimde yapıldı. 18 senaryo, p95 hedefleri: top-N 24 sa 300 ms, 30 gün 2 sn. İki koşu:

| Koşu | Sonuç | Top srcip/dstip p95 |
|---|---|---|
| 5b öncesi (`talkers_1h`'dan top) | 16/18 geçti | 24 sa dstip 331 ms (hedef 300) KALDI; 30 gün dstip 2876 ms (hedef 2000) KALDI; 30 gün srcip 1883 ms (sınırda) |
| 5b sonrası (`ips_1h` / `ips_1d`, migration 0009) | 16/18 geçti | 24 sa srcip 260 ms; 24 sa dstip 494 ms KALDI; 30 gün srcip 679 ms; 30 gün dstip 2216 ms KALDI |

Diğer 14 senaryo her iki koşuda geçti: özet ≤ 44 ms, zaman serisi ≤ 115 ms, log ilk sayfa ≤ 450 ms, `q` araması 714-795 ms. 5b ile 30 gün srcip 1883 ms'den 679 ms'ye indi.

Bilinen sınır: top dstip 24 sa (yaklaşık 0,5 sn) ve 30 gün (yaklaşık 2,2 sn) hedefi aşar. Nedeni: sentetik veride hedef IP'ler 50 bin adreslik düzgün rastgele dağılımdır, her (saat, IP) anahtarı neredeyse benzersizdir; `ips_1h` dst tarafı günde 2,77 M satır (eski `talkers_1h` 3,0 M), yani özet satır sayısını neredeyse hiç küçültmez. Bu en kötü durumdur; gerçek trafikte hedefler yoğun biçimde yinelenir ve özet çok daha küçük olur, ancak çok yüksek kardinaliteli gerçek trafikte 30 günlük top dstip yaklaşık 2 sn civarında kalabilir.

Test verisi temizliği (yalnızca `FGTREPLAY%`):

```
ALTER TABLE <logs|events_1m|events_1h|talkers_1h|ips_1h|ips_1d|apps_1h|countries_1h|threats_1h|devices> DELETE WHERE devid LIKE 'FGTREPLAY%' SETTINGS mutations_sync = 2
```

Not (istatistik, geçmiş canlı doğrulama): Canlı doğrulama (35 sn ClickHouse kesintisi, gerçek FortiGate trafiği): `collector_stats` toplam `received` = 28, aynı pencerede `logs` satırı = 28 (`received_at` aralığı).

## Özet tablolar (rollup)

`events_1m` (90 gün), `events_1h`, `talkers_1h`, `ips_1h`, `ips_1d`, `apps_1h`, `countries_1h`, `threats_1h` (730 gün) `logs`'tan materialized view ile beslenir (`type='unparsed'` hariç). Top srcip/dstip IP başına özetlerden okunur: 7 güne kadar `ips_1h`, daha uzun aralıklarda `ips_1d` (aralık UTC gün sınırına genişletilir, `meta.source` = `1d`). Bu tablolar her satırı `side='src'` (srcip) ve `side='dst'` (dstip) olarak iki kez sayar. `talkers_1h` (srcip, dstip çifti) beslenmeye devam eder ama top sorgularında okunmaz. `sent_bytes`/`rcvd_bytes` = kovadaki `sum(sentdelta)`/`sum(rcvddelta)`: FortiGate `sentbyte`/`rcvdbyte` oturumun o ana kadarki toplamıdır; uzun oturumlarda ara loglar (logid `0000000020`) ve kapanış aynı baytları tekrar taşıdığından satıra ait delta toplanır (delta yoksa toplamın tamamı o satıra aittir). `cnt` log satırı, `sessions` ara log olmayan satır sayısıdır. Ham `logs` üzerinde bayt toplamı da `sum(sentdelta)` ile alınmalıdır.

`threats_1h` migration 0007 ile `dstip` kazandı (tablo yeniden kurulup ham `type='utm'` kayıtlarından dolduruldu). Uygulama sırasında MV bırakılıp yeniden kurulana kadar, yani backfill süresi boyunca (büyük `logs` tablosunda dakikalar sürebilir), gelen utm satırları özetten kaçabilir; son saat yeniden toplanarak kapatılmaz. Ham kaynak (`src=raw`) etkilenmez.

## collector_stats sayaçları

Her satır `KYR_STATS_INTERVAL` penceresinin deltasıdır (`host` = konteyner hostname'i, `kyr-collector`).

- `received`: dinleyiciden okunan mesajlar (canlı akış). `parsed` + `parse_errors` = `received`.
- `written`: ClickHouse'a yazılan `logs` satırları; spool'dan geri yazılanları da içerir.
- `spooled`: ClickHouse yazılamadığı için diske alınan satırlar. `spool_replayed`: spool'dan ClickHouse'a geri yazılan satırlar (`written` içinde de sayılır).
- `dropped`: kaybolan satırlar: spool dolu/yazılamaz, `.failed` olarak ayrılan zehirli spool dosyaları (bunlar önce `spooled`'a sayılmıştır) ve kapanışta dinleyicinin pipeline'a iletemediği mesajlar (bunlar `received`'a sayılmaz).
- `truncated`: 64 KiB'ı aşıp kesilen çerçeveler. `udp_kernel_drops`: çekirdeğin UDP soketinde düşürdüğü paketler (`/proc/net/udp`).
- Canlı akış her satırda: `received = (written - spool_replayed) + spooled + dropped_canlı`.
- Kararlı durum denklemi (pencerenin başında ve sonunda spool boşken): `written + dropped = received` (+ varsa dinleyici kapanış kayıpları, onlar yalnızca `dropped`'dadır). Kesinti sırasında `written` düşer, `spooled` artar; spool boşalırken `written` > `received` olabilir.
- ClickHouse kesintisinde sayaç satırı yazılamazsa deltalar bellekte birikir ve ilk başarılı yazımda tek satır gider; collector kesinti sırasında kapanırsa birikim `data/spool/stats-pending.json`'a yazılır ve sonraki açılışta katılır.


## Web arayüzü

`web/` altında Vite + React + TypeScript SPA'sı bulunur; `web/Dockerfile` onu derleyip Caddy imajına gömer (`make web-build` veya `docker compose build web`). Host'ta node gerekmez:

- `make web-test`: vitest + `tsc --noEmit` (node:22-alpine konteynerinde)
- `make web-npm ARGS="install paket"`: konteynerde npm komutu çalıştırır
