# kyr-analyzer

FortiGate syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar. Docker Compose ile `/opt/kyr-analyzer` altında kalıcı çalışır.

## Kurulum

Temiz bir Ubuntu 22.04/24.04 sunucuda tek komutla kurulum (repo özel GitHub reposudur; betiği `scp install.sh sunucu:` ile kopyalayın):

```
sudo bash install.sh git@github.com:<kullanici>/<repo>.git
```

Betik Docker'ı kurar, deploy key üretip (gerekirse GitHub'a eklemenizi isteyerek) repoyu klonlar, `.env` ve yönetici parolasını ayarlar, yığını başlatır ve conntrack zamanlayıcısını kurar. İdempotenttir: yeniden çalıştırmak yalnızca günceller. `--dry-run` komutları çalıştırmadan listeler, `--no-docker-install` Docker kurulumunu atlar. Test: `bash tests/install/run.sh`.

### Elle kurulum

```
cp .env.example .env        # CLICKHOUSE_PASSWORD'u değiştirin: openssl rand -hex 16
mkdir -p data/{clickhouse,spool,caddy,logs}
make up
make ch Q="SELECT version(), currentDatabase()"
```

## Make hedefleri

`up`, `down`, `logs`, `ps`, `test`, `test-integration`, `ch` (Q boşsa etkileşimli clickhouse-client), `admin-password` (API yönetici parolasını sorar, bcrypt hash'ini `.env`'e yazar).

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

Health ve login dışındaki her uç nokta oturum ister (yoksa `401`).

**`meta.source`**: yanıtın hangi tablodan okunduğunu gösterir: `raw` (ham `logs`), `1m` (`events_1m`), `1h` (saatlik özet tabloları). Rollup kaynaklarında aralık kova sınırlarına hizalanır; `meta.from`/`meta.to` fiilen sorgulanan aralıktır.

**Kaynak eşikleri**: seri/özet için aralık ≤ 1 sa ham, ≤ 7 gün ve `from` son 90 gün içindeyse `1m`, aksi halde `1h`; top-N/tehdit için aralık ≤ 2 sa ham, aksi halde `1h`. Rollup'ta olmayan bir filtre (alan filtresi, serbest arama `q`, tabloda olmayan `type`) varsa her zaman ham tablo.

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

Test verisi temizliği (yalnızca `FGTREPLAY%`):

```
ALTER TABLE <logs|events_1m|events_1h|talkers_1h|ips_1h|ips_1d|apps_1h|countries_1h|threats_1h|devices> DELETE WHERE devid LIKE 'FGTREPLAY%' SETTINGS mutations_sync = 2
```

Sunucu yeniden başlatma testi kullanıcı onayı ile ayrıca yapılacaktır.

Not (istatistik): Canlı doğrulama (35 sn ClickHouse kesintisi, gerçek FortiGate trafiği): `collector_stats` toplam `received` = 28, aynı pencerede `logs` satırı = 28 (`received_at` aralığı).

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
