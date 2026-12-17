# kyr-analyzer

FortiGate syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar. Docker Compose ile `/opt/kyr-analyzer` altında kalıcı çalışır.

## Kurulum

Temiz bir Ubuntu 22.04/24.04 sunucuda tek komutla kurulum (repo özel GitHub reposudur; betiği `scp install.sh sunucu:` ile kopyalayın):

```
sudo bash install.sh git@github.com:<kullanici>/<repo>.git
```

Betik Docker'ı kurar (cihazların gerçek kaynak IP'sini görmek için `userland-proxy: false` eklemesi gerekirse Docker daemon'ını yeniden başlatır; bu, sunucudaki tüm konteynerleri yeniden başlatır), deploy key üretip (gerekirse GitHub'a eklemenizi isteyerek) repoyu klonlar, `.env` ve yönetici parolasını ayarlar, yığını başlatır ve conntrack zamanlayıcısını kurar. İdempotenttir: yeniden çalıştırmak yalnızca günceller. `--dry-run` komutları çalıştırmadan listeler, `--no-docker-install` Docker kurulumunu atlar, `--tls off|internal|acme` ile `--domain <ad>` ve `--email <eposta>` HTTPS modunu seçer (bkz. [HTTPS](#https)). Betik ayrıca panelden güncelleme ve yedek için host ajanını (`kyr-agent`) kurar ve etkinleştirir (bkz. [Güncelleme](#güncelleme-panelden)). Test: `bash tests/install/run.sh`.

### Elle kurulum

```
cp .env.example .env        # CLICKHOUSE_PASSWORD'u değiştirin: openssl rand -hex 16
mkdir -p data/{clickhouse,spool,caddy,logs}
mkdir -p data/agent/{requests,jobs,exports} data/geoip
sudo chown 1000:1000 data/agent/requests data/geoip     # API konteynerinin UID'i; api başlamadan önce yapın
make up
make ch Q="SELECT version(), currentDatabase()"
```

Panelden güncelleme ve yedek için host ajanının da elle kurulması gerekir: [deploy/host/INSTALL.md](deploy/host/INSTALL.md) bölüm 7. Önemli: `data/agent/requests` dizini api konteyneri başlamadan önce UID 1000'e ait olmalıdır; yoksa Docker onu root'a ait oluşturur ve panel iş kuyruğa yazamaz. Kurulumdan sonra bir kez `sudo systemctl start kyr-agent-check.service` çalıştırıp `data/agent/status.json` dosyasının oluştuğunu doğrulayın.

**Mevcut sunucuda yükseltme (Faz 8):** api konteyneri yeniden oluşturulmadan (`make up` veya panelden güncelleme) önce `data/geoip` dizinini UID 1000'e ait oluşturun: `mkdir -p data/geoip && sudo chown 1000:1000 data/geoip`. Yoksa Docker dizini root'a ait oluşturur ve api IP veritabanı dosyalarını yazamaz. `install.sh` yeni kurulumda bunu kendisi yapar.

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
| `GET /api/logs`, `GET /api/logs/{id}` | Log arama (keyset sayfalama) ve satır detayı. DB-IP sütunları (`src_cc` vb.) veya süzgeçleri kullanılırken IP sözlükleri hazır değilse `503` ("IP veritabanı hazır değil"); aynı süzgeçleri kabul eden tüm uç noktalar (istatistik, tehdit, log) için geçerlidir |
| `GET /api/logs/counts` | Son 24 saatte `type`/`subtype` başına kayıt sayıları (`[{"type","subtype","count"}]`); yanıt 60 sn önbelleğe alınır, sekme rozetlerini besler. Herkes |
| `GET /api/ip/{ip}` | IP bilgi kartı verisi: kapsam (`public`/`private`/`reserved`), ülke, ASN ve kurum, şehir/bölge, FortiGate ülkesi, bizde görülme, en çok portlar ve karşı IP'ler, tehdit sayısı, `geo.loaded`/`geo.version`. Geçersiz IP için `400` ("Geçersiz IP adresi"). Herkes |
| `GET /api/devices`, `GET /api/system` | Cihazlar ve sistem durumu |
| `GET /api/logs/count` | `/api/logs` ile aynı süzgeç parametreleriyle toplam satır sayısı: `{"data":{"total":N}}`; ClickHouse 5 sn sınırını aşarsa `total` = `null`. Herkes |
| `GET /api/storage` | Depolama özeti (her rol): `groups` (logs, rollups, geo, archive, system, other bayt), `logs`, `rate` (son 7 tam gün), `disk`, `estimate` (veri < 1 gün ise `null`), `archive_failures_24h` (son 24 saatte janitor arşiv hatası sayısı) |
| `GET /api/devices/unknown` | Kayıtsız (reddedilen) göndericiler (herkes): `source_ip`, `devid`, `devname`, `count`, `first_seen`, `last_seen`, `sample` |
| `POST /api/devices` | Cihaz ekler (`devid` veya `source_ip`, `devname`, `note`, `status`); `201`, aynı anahtar varsa `409`. Yalnız `yonetici` |
| `PATCH /api/devices/{devid}` | Ad, not ve durum (`active`/`blocked`) değiştirir; `204`, yoksa `404`. Yalnız `yonetici` |
| `DELETE /api/devices/{devid}` | Kaydı siler (`204`); `?purge=1&confirm=<devid>` geçmiş veriyi de siler (`202`, onay yoksa `400`). Yalnız `yonetici` |
| `POST /api/auth/password` | Oturumdaki kullanıcının parolasını değiştirir (`{"old","new"}`, en az 10 karakter); `204`. Herkes |
| `GET /api/users`, `POST /api/users` | Kullanıcı listesi ve ekleme (`{"username","role","password"}`; `password` isteğe bağlıdır, boşsa sunucu üretir ve yanıtta `{"password"}` döner, verilirse 10-72 bayt; `201`, var olana `409`). Yalnız `yonetici` |
| `PATCH /api/users/{name}` | Rol (`yonetici`/`izleyici`) veya `disabled` değiştirir; yoksa `404`, son etkin yöneticide `409`. Yalnız `yonetici` |
| `DELETE /api/users/{name}` | Kullanıcıyı ve Genel Bakış düzenini siler; yoksa `404`, son etkin yöneticide `409`. Yalnız `yonetici` |
| `POST /api/users/{name}/reset-password` | Rastgele yeni parola üretir ve bir kez döndürür; kullanıcının oturumları düşer; kullanıcı yoksa `404`. Yalnız `yonetici` |
| `GET /api/update/status` | Kurulu ve uzak sürüm, aradaki commit'ler, çalışan iş, son işler (ajan `status.json`); ajan yoksa `503`. Herkes |
| `POST /api/update/check` | Sürüm denetimi işi ister; `202`, meşgulse `409`, ajan yoksa `503`. Yalnız `yonetici` |
| `POST /api/update/apply` | Güncelleme işi ister; `202`, meşgulse `409`, ajan yoksa `503`. Yalnız `yonetici` |
| `GET /api/update/jobs/{id}/log` | İş günlüğünün son 64 KB'ı (düz metin). Herkes |
| `GET /api/backups` | `data/agent/exports/` altındaki yedekler. Yalnız `yonetici` |
| `POST /api/backups` | Yedek işi ister; `202`, meşgulse `409`, ajan yoksa `503`. Yalnız `yonetici` |
| `GET /api/backups/{name}` | Yedek zip'ini indirir (ad `kyr-YYYYMMDD-HHMMSS.zip`; geçersizse `400`). Yalnız `yonetici` |
| `GET /api/geoip` | IP veritabanı durumu: `sets` (`country`, `asn`, `city`; her biri `version`, `loaded_at`, `rows`, `size`), `last_check`, `last_error`, `running`, `auto_update`. Güncelleyici kapalıysa `503`. Yalnız `yonetici` |
| `POST /api/geoip/update` | Güncellemeyi arka planda başlatır (`{"data":{"started":true}}`); `202`, zaten sürüyorsa `409` ("Güncelleme zaten sürüyor"), güncelleyici kapalıysa veya IP sözlükleri henüz kurulmadıysa `503`. Yalnız `yonetici` |
| `POST /api/geoip/upload` | Elle dosya yükler (`multipart/form-data`, alan adı `file`; ad `dbip-<country|asn|city>-lite-YYYY-AA.<csv|csv.gz|mmdb|mmdb.gz>` biçiminde olmalı); başarıda `200` ve güncel durum. `400` (multipart değil, dosya alanı yok, ad tanınmadı, dosya geçersiz: mevcut veri korunur), `409` (güncelleme sürüyor), `413` (300 MiB üstü), `500` ("İçe aktarma başarısız: …"), `503` (güncelleyici kapalı ya da ülke/ASN yüklemesinde IP sözlükleri henüz kurulmadı). Yalnız `yonetici` |
| `GET /api/me/prefs/overview` | Oturumdaki kullanıcının Genel Bakış düzenini döndürür (`{"data":{"v":1,"widgets":[...]}}`); kayıtlı düzen yoksa `{"data":null}` (web varsayılanı kullanır). Herkes; tercih deposu yoksa `503` |
| `PUT /api/me/prefs/overview` | Oturumdaki kullanıcının düzenini kaydeder (`{"v":1,"widgets":[...]}`, en çok 30 widget, gövde en çok 16 KiB); `204`. İçerik türü `application/json` değilse `415`, gövde 16 KiB'ı aşarsa `413`, düzen geçersizse `400` (Türkçe neden). Herkes; tercih deposu yoksa `503` |
| `DELETE /api/me/prefs/overview` | Kayıtlı düzeni siler, Genel Bakış varsayılana döner; `204` (kayıt yoksa da). Herkes; tercih deposu yoksa `503` |
| `GET /api/me/prefs/searches` | Oturumdaki kullanıcının kayıtlı Logs aramalarını döndürür (`{"data":[{"id","name","query","created_at"}]}`; `query` Logs sayfası URL arama dizesidir); kayıt yoksa `{"data":[]}`. Herkes; tercih deposu yoksa `503` |
| `PUT /api/me/prefs/searches` | Kayıtlı aramaların tüm listesini değiştirir (en çok 50 kayıt; ad 1-80, `query` en çok 2000 karakter, gövde en çok 256 KiB); `created_at` (RFC3339 metin) yoksa sunucu doldurur. `200` ve kaydedilen liste; içerik türü `application/json` değilse `415`, gövde aşarsa `413`, liste geçersizse (sayı olarak `created_at` dahil) `400` (İngilizce neden). Herkes; tercih deposu yoksa `503` |
| `GET /api/archives` | Günlük log arşivlerini en yeniden eskiye listeler: `{"data":[{"id":"20261208","day":"2026-12-08","bytes":123,"created_at":"...","restored":false,"keep_until":null}]}`. Yalnız `yonetici`; arşiv deposu yoksa `503` |
| `POST /api/archives/{id}/restore` | Arşivi `logs` tablosuna geri yükler ve `keep_days` (1-30, varsayılan 7; gövde `{"keep_days":7}`, gövdesiz de olur) boyunca janitor'a karşı sabitler; `202` ve `{"data":{"id":...,"keep_until":...}}`. `id` `YYYYMMDD` değilse ya da `keep_days` aralık dışıysa `400`, arşiv yoksa `404`, partition zaten etkinse ya da aynı günün restore'u sürüyorsa `409` (satır yinelenmez; restore istemci kopsa da sunucuda tamamlanır). Yalnız `yonetici` |
| `POST /api/archives/{id}/release` | Partition'ı veritabanından hemen düşürür (yalnız arşivi varsa ve gün bugünden eskiyse) ve sabitlemeyi kaldırır; arşiv durur; `204`. Bu gün için restore sürüyorsa `409`, geçersiz `id` için `400`. Yalnız `yonetici` |
| `DELETE /api/archives/{id}` | Arşivi silinmiş işaretler (listeden hemen kalkar) ve ajana `archive-prune` işi verir; `202` ve `{"data":{"pending":false,"job":"<iş>"}}`. Ajan yok ya da meşgulse `202` ve `{"data":{"pending":true}}` (dosya sonraki prune işinde silinir). Geri yüklenip sabitliyse ya da günü hâlâ `logs`'ta etkinse `409`, arşiv yoksa `404`, geçersiz `id` için `400`. Yalnız `yonetici` |
| `GET /api/alerts` | Uyarı kurallarını, kanalları ve arama kurallarını (`search_rules`, her zaman dizi) döndürür (`{"data":{...}}`); bot anahtarı ve SMTP parolası dönmez, yalnız `bot_token_set` / `password_set`. Yalnız `yonetici`; uyarı dizini yoksa `503` |
| `PUT /api/alerts` | Uyarı ayarlarını kaydeder; boş `bot_token`/`password` kayıtlı değeri korur, `bot_token_clear`/`password_clear` siler. `204`; geçersizse `400` (İngilizce neden). Yalnız `yonetici` |
| `POST /api/alerts/test` | `{"channel":"telegram"\|"email"}` kanalına test mesajı gönderir; `204`, kanal ayarsızsa `400`, gönderim başarısızsa `502` (gizli bilgiler çıkarılmış hata). Yalnız `yonetici` |
| `POST /api/alerts/search-rules` | Kayıtlı bir aramadan uyarı kuralı oluşturur (`{"name","query","window_min","threshold"}`; `window_min` 1-1440 dakika, `threshold` 1-1000000 log, en çok 20 kural); `query` zaman/sayfalama anahtarlarından arındırılıp doğrulanır. `201` ve `{"data":{"id",...,"enabled":true}}`; geçersizse `400` (İngilizce neden), 20 kural doluysa `409`, ayar dosyası okunamazsa `500` (dosya değişmez). Yalnız `yonetici`; uyarı dizini yoksa `503` |
| `PATCH /api/alerts/search-rules/{id}` | Arama kuralının `name`, `window_min`, `threshold`, `enabled` alanlarından gönderilenleri günceller; `200` ve güncel kural. Geçersizse `400`, kural yoksa `404`, ayar dosyası okunamazsa `500`. Yalnız `yonetici` |
| `DELETE /api/alerts/search-rules/{id}` | Arama kuralını siler (açık uyarısı için RESOLVED bildirimi gönderilmez); `204`, kural yoksa `404`, ayar dosyası okunamazsa `500`. Yalnız `yonetici` |
| `GET /api/alerts/feed` | Etkin uyarılar ve son 100 uyarı olayı (`{"data":{"active":[...],"events":[...]}}`, en yeni önce). Bellekte tutulur, gizli bilgi içermez. Oturum açmış herkes |
| `GET /api/settings/schema` | Ayar tanımları (`defs`) ve profil ön ayarları (`presets`) (herkes) |
| `GET /api/settings`, `PUT /api/settings` | Geçerli ayar değerleri (`values`) ve uygulanmış olanlar (`applied`) (`GET` herkes); `PUT` yalnız `yonetici`, gövdesi `{"<anahtar>": <değer>}` JSON nesnesidir (64 KiB'a kadar), başarıda `204`, bilinmeyen anahtar veya geçersiz değerde `400` |

`/api/system` alanları: `disk_total`, `disk_free`, `disk_cap` (`retention.disk_cap_gb` ayarından, bayt), `tables`, `ratio`, `oldest_log`, `daily_growth`, `days_left` (günlük büyümeye göre diskin dolmasına kalan tahmini gün), `collector_last`, `collector_alive`, `last_1h` / `last_24h` (collector sayaçları) ve `filtered_1h` / `filtered_24h` (`filters.rules` kurallarına takılıp bilinçli saklanmayan satırlar) ve `rejected_1h` / `rejected_24h` (cihaz kabul kuralı nedeniyle reddedilen satırlar). `retention.disk_cap_gb` 1 GB ile disk toplamı arasında verilebilir.

### Sorgu parametreleri

Aşağıdaki parametreler `backend/internal/query` ve `backend/internal/api` kodundan alınmıştır. İstatistik, tehdit ve log uç noktalarının filtre kısmı ortaktır (`/api/devices`, `/api/system` ve ayar uç noktaları parametre almaz).

| Parametre | Uç nokta | Açıklama |
|---|---|---|
| `from`, `to` | tümü (filtre) | Unix ms (yalnızca rakam) veya RFC 3339. `to` boşsa şimdi (en çok 1 dk ilerisi), `from` boşsa `to`'dan 1 sa önce. `from < to` olmalı, aralık en çok 731 gün; `to` hariçtir |
| `devid` | filtre | Tekrarlanabilir (`devid=A&devid=B`); değerler kendi aralarında OR |
| `vd`, `type`, `action` | filtre | Tekrarlanabilir; aynı kural. Ham tabloya geçiş değere değil tabloya bağlıdır: `type` filtresi, `type` kolonu olmayan bir rollup'ta ham tabloyu zorlar; `action` ham tabloyu zorlamaz |
| `f=<alan>[!]:<değer>` | filtre | Alan filtresi, tekrarlanabilir. Alan adının sonuna `!` eklenirse olumsuz (`f=srcip!:10.0.0.1`). Aynı alan ve aynı yön için değerler OR, farklı koşullar AND. IP alanları (`srcip`, `dstip`, `transip`, `source_ip`) IP veya CIDR, sayısal alanlar (`policyid`, `srcport`, `dstport`, `trans_port`, `proto`, `sessionid`) tam sayı kabul eder. DB-IP alanları: `src_cc`, `dst_cc` (2 harfli ülke kodu, büyük harfe çevrilir; özel ağ `XL`, ayrılmış `XR`) ve `src_asn`, `dst_asn` (sayı). Diğer alanlar: `action type logid subtype level policyname service srcintf dstintf srcintfrole dstintfrole srccountry dstcountry app appcat user hostname url attack severity virus crlevel trandisp` |
| `q` | filtre | Serbest metin arama, en çok 256 karakter. UTF-8 büyük/küçük harf duyarsızdır (Türkçe `İ`/`ı` hariç) |
| `limit` | `logs`: 1-500 (varsayılan 100); `stats/top`, `threats/top`: 1-100 (varsayılan 10) | Satır sayısı |
| `columns` | `logs` | Virgülle ayrılmış sütun listesi; boşsa varsayılan sütunlar. DB-IP sanal sütunları: `src_cc`, `dst_cc`, `src_asn`, `dst_asn`, `src_org`, `dst_org` (`*_org` yalnız sütundur, süzgeç değildir) |
| `cursor` | `logs` | Sayfalama imleci: önceki yanıttaki `next` değeri (son satırın id'si); sonuç `limit`'ten azsa `next` boştur |
| `dim` | `stats/top`: `srcip dstip app appcat srccountry dstcountry action type subtype devid vd`; `threats/top`: `signature srcip dstip severity subtype` | Gruplama boyutu |
| `metric` | `stats/top` | `logs` (varsayılan), `sessions`, `bytes` |
| `group` | `stats/timeseries` | Seriyi böler: `action`, `type` veya `devid` (boşsa tek seri) |

`stats/timeseries` adımı (`meta.step`, ms) istemciden alınmaz; sunucu aralığa göre en çok 360 nokta verecek en küçük adımı seçer (10 sn, 1 dk, 5 dk, 15 dk, 1 sa, 6 sa, 24 sa; kaynağın alt sınırı uygulanır). 360 günü aşan aralıklarda 24 sa adımı geçerli olur ve nokta sayısı 731'e kadar çıkabilir. Zaman aşımında `504` ("sorgu zaman aşımına uğradı") döner; bellek sınırı aşılırsa `504` ("sorgu çok büyük, aralığı daraltın"). Zaman aşımı `KYR_QUERY_TIMEOUT` ile ayarlanır (varsayılan 15 sn, üst sınır 55 sn altında olmalı).

Health ve login dışındaki her uç nokta oturum ister (yoksa `401`). İki rol vardır: `yonetici` her şeyi yapar; `izleyici` yalnız okuma uçlarını kullanır (istatistik, log, cihaz listesi, ayarları ve güncelleme durumunu görme, kendi parolasını değiştirme). Tabloda "Yalnız `yonetici`" yazan uçlar `izleyici` için `403` döner; yedek indirme de buna dahildir (yedek tüm veriyi içerir).

**`meta.source`**: yanıtın hangi tablodan okunduğunu gösterir: `raw` (ham `logs`), `1m` (`events_1m`), `1h` (saatlik özet tabloları), `1d` (günlük IP özeti `ips_1d`, yalnızca top srcip/dstip). Rollup kaynaklarında aralık kova sınırlarına hizalanır; `meta.from`/`meta.to` fiilen sorgulanan aralıktır.

**Kaynak eşikleri**: seri/özet için aralık ≤ 1 sa ham, ≤ 7 gün ve `from` son 90 gün içindeyse `1m`, aksi halde `1h`; top-N/tehdit için aralık ≤ 2 sa ham, aksi halde `1h`. Top srcip/dstip için: ≤ 2 sa ham, ≤ 7 gün `ips_1h` (`1h`), daha uzunu `ips_1d` (`1d`, UTC gün hizalı). Rollup'ta olmayan bir filtre (alan filtresi, serbest arama `q`, tabloda olmayan `type`) varsa her zaman ham tablo.

**Kimlik doğrulama kurulumu**:

```
make admin-password      # parolayı sorar; KYR_ADMIN_PASSWORD_HASH'i .env'e tek tırnaklı yazar
make up
```

`.env`'de hash tek tırnak içinde olmalıdır (`$` compose'ta yorumlanmasın). Kullanıcı adı `KYR_ADMIN_USER` (varsayılan `admin`). `.env` yöneticisi yalnızca ilk açılışta, kullanıcı tablosunda silinmemiş kullanıcı yokken oluşturulur; sonrasında kullanıcılar panelden yönetilir ve `.env`'deki kullanıcı adı ve parola yeni kullanıcı oluşturmaz. Ancak `KYR_ADMIN_PASSWORD_HASH` her açılışta geçerli bir bcrypt hash'i olarak tanımlı kalmalıdır (boşsa ya da bcrypt değilse `api` başlamaz; `reset-password` komutu da buna ihtiyaç duyar), bu yüzden silmeyin (bkz. [Kullanıcılar ve roller](#kullanıcılar-ve-roller)). Oturumlar bellektedir: `api` yeniden başlarsa yeniden giriş gerekir. İsteğe bağlı: `KYR_SESSION_TTL`, `KYR_COOKIE_SECURE`, `KYR_QUERY_TIMEOUT`. `KYR_COOKIE_SECURE` verilmezse `KYR_TLS_MODE` `internal` veya `acme` iken `true`, `off` iken `false` sayılır.

```
curl -c cookies -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<parola>"}' http://127.0.0.1/api/auth/login   # 204
curl -b cookies "http://127.0.0.1/api/stats/summary?from=$(( ($(date +%s) - 86400) * 1000 ))"
```

Migration'ları `collector` uygular; `api` bunlar bitene dek bekler ve `/api/health` `503` döner.

## Panel

`web` servisi 6 sayfalık bir arayüz sunar (oturum açılır, her sayfada zaman aralığı seçilir) ve sayfalar sol menüde gruplanır:

- **Dil / Language:** arayüz Türkçe ve İngilizce kullanılabilir. Üst çubuktaki ve giriş sayfasındaki `TR | EN` düğmesiyle değiştirilir; seçim tarayıcıda saklanır. Sunucunun Türkçe hata mesajları İngilizce arayüzde çevrilerek gösterilir. Yeni sunucu metinleri İngilizce yazılır.
- **Sol menü:** üç açılır-kapanır grup vardır: **İzleme** (Genel bakış, Loglar ve log sekmeleri, Tehditler), **Ağ** (Cihazlar, IP sorgula) ve **Yönetim** (Ayarlar: Genel / Kullanıcılar / Yedekler, Güncelleme). Menü yalnız ikonlara daraltılabilir; 900 px'den dar ekranda ☰ düğmesiyle açılır. İkonlar [Lucide](https://lucide.dev) (ISC lisansı) setindendir.


- **Genel Bakış**: varsayılan olarak özet sayıları, zaman serisi ve en çok kullanılan IP/uygulama/ülke listeleri; her kullanıcı widget'larla kendi düzenini kurabilir (bkz. [Genel Bakış](#genel-bakış)).
- **Log Gezgini**: sekmeler (bkz. [Log sekmeleri](#log-sekmeleri)), filtre, serbest arama ve sütun seçimi ile ham loglar, satır detayı, imleçli sayfalama. Üst çubuktaki "IP sorgula" kutusu ve tablolardaki IP'ler IP bilgi kartını açar (bkz. [IP bilgisi](#ip-bilgisi)).
- **Tehditler**: `type='utm'` kayıtlarından imza, kaynak/hedef IP ve önem derecesine göre top-N.
- **Cihazlar**: FortiGate listesi, son log zamanı, aktarım türü (TCP/UDP) ve durum; cihaz ekleme/düzenleme/engelleme/silme, kabul modu ve kayıtsız göndericiler (bkz. [Cihazlar](#cihazlar)).
- **Güncelleme**: kurulu ve son sürüm, yeni commit listesi, "Denetle" ve "Güncelle" düğmeleri, son işlemler (bkz. [Güncelleme](#güncelleme-panelden)).
- **Ayarlar**: saklama süreleri, disk üst sınırı, profil, sıkıştırma, ham mesaj saklama, filtre kuralları ve cihaz kabul modu; collector sağlık sayaçları (alınan/yazılan/spool/düşen/filtrelenen/reddedilen) ve disk durumu. Değişiklikler `PUT /api/settings` ile uygulanır. `yonetici` için ayrıca "IP veritabanı" bölümü (bkz. [IP veritabanı](#ip-veritabanı)) ve **Kullanıcılar** ile **Yedekler** sekmeleri vardır. Sağ üst menüde herkes için "Parolamı değiştir" bulunur.

`izleyici` rolü yazma düğmelerini görmez; asıl denetim API'dedir.

**UDP uyarısı**: UDP ile log gönderen bir cihaz varsa Cihazlar ve Genel Bakış sayfalarında uyarı gösterilir (UDP'de teslim onayı yoktur, kayıp tespit edilemez); TCP'ye geçilmesi önerilir.

## Arayüz tasarımı

Arayüz, güvenlik ürünlerinden (Elastic Security / Kibana Discover, Wazuh, FortiView, CrowdStrike Falcon) alınan desenlerle koyu tema ağırlıklı tasarlanmıştır. Tüm sayfalarda aynı düzen kullanılır: başlık ve tek satırlık canlı özet, istatistik kartları, araç çubuğu kartı, tablo kartı ve alt bilgi.

- **Önem derecesi ölçeği:** kritik, yüksek, orta, düşük ve bilgi. Her yerde aynı renkle gösterilir, rozette nokta ve yazı da bulunur, yani renk tek işaret değildir.
- **Loglar:** kategori kartları (sayı, değişim, sparkline), fareyle aralık seçilen histogram ve sol alan paneli. Alan panelinde bir değere tıklamak filtreye ekler, Alt+tık hariç tutar. Detay paneli yandan açılır (Tablo / JSON). Sayfalama Önceki/Sonraki ve sayfa numarasıyla yapılır, sayfa başına 25/50/100 satır gösterilir. Toplam yalnızca son 24 saatte ve filtresizken gösterilir. "Dışa Aktar" mevcut filtreyle en çok 10.000 satırı CSV indirir ve iptal edilebilir.
- **Tehditler:** önem derecesi kartları, kaynak ülke haritası (ülkeye tıklamak loglara gider), önem derecesine göre zaman çizelgesi (en çok 7 gün; daha uzun aralıkta aksiyon kırılımı) ve sıralı listeler.
- **Cihazlar:** durum özeti ve her cihaz için 24 saatlik etkinlik şeridi.
- **Kütüphaneler:** Tailwind v4 (preflight yok), Radix, Recharts, TanStack Table/Virtual, d3-geo + topojson + world-atlas (harita), react-day-picker, cmdk, sonner, Lucide. ECharts kaldırılmıştır.

API notu: `GET /api/stats/timeseries?group=severity`, `type` parametresi ister, en çok 7 günlük aralıkla çalışır ve ham loglardan okur. Bu koşullar sağlanmazsa `400` döner.

## Dashboard

Ana sayfa (`/`) koyu tema ağırlıklı bir izleme panosudur:

- **Özet kartlar:** toplam log (önceki eşit döneme göre değişimle), engellenen, tehdit ve aktif cihaz. Hepsi üst çubuktaki zaman aralığını izler.
- **Trafik grafiği:** izin verilen, engellenen (`deny`, `blocked`, `dropped`, `reset`, `reject`) ve tehdit (`type=utm`) serileri. Grafiğin kendi `24s / 7g / 30g` seçimi vardır ve adreste `?chart=` olarak saklanır.
- **Canlı uyarı akışı:** önce etkin uyarılar, sonra son 50 olay (`GET /api/alerts/feed`). Akış 30 saniyede bir yenilenir. Kanal ayarlı olmasa da uyarılar akışta görünür. Olaylar bellekte tutulur, API yeniden başlarsa akış boşalır.
- **Cihaz tablosu:** arama, durum filtresi, sıralama, sayfalama ve satır seçimi vardır. Satır menüsünde detay, loglar ve engelle/engeli kaldır bulunur; engelleme yalnız yöneticiye açıktır. Engelleme onay ister, satır hemen güncellenir, hata olursa geri alınır ve bildirimde 5 saniye "Geri al" çıkar. Tabloda ↑/↓ ile gezinilir, Enter detay çekmecesini açar, Esc kapatır.

Üst çubukta konum (grup › sayfa), **⌘K / Ctrl+K** komut paleti ve etkin uyarı sayısını gösteren zil bulunur. Komut paletinden sayfaya gidilir, IP sorgulanır, cihaza atlanır, tema ya da dil değiştirilir. Faz 9'un kişiselleştirilebilir widget panosu **Özel panel** (`/panel`) adresindedir; kayıtlı düzenler aynen çalışır.

## Genel Bakış

Genel Bakış sayfası widget'lardan oluşur. Düzen kullanıcıya özeldir ve sunucuda saklanır (`user_prefs` tablosu, anahtar `overview`); bu yüzden hangi tarayıcıdan girilirse girilsin aynı düzen gelir. Kayıtlı düzeni olmayan kullanıcıda varsayılan düzen görünür; bu düzen eski sayfayla aynıdır: Özet kartları, Olay grafiği, "Kaynak IP (trafik)", "Hedef IP (trafik)", "Uygulama" ve "Hedef ülke" listeleri ile Aksiyon dağılımı.

Widget kataloğu (9 tür):

| Widget | Ayarlanabilir seçenekler |
|---|---|
| Özet kartları | yok |
| Olay grafiği | yok |
| En çok listesi | boyut (`srcip`, `dstip`, `app`, `appcat`, `srccountry`, `dstcountry`, `action`, `type`, `subtype`, `devid`, `vd`), ölçü (`logs`, `sessions`, `bytes`), adet (5/10/20) |
| Aksiyon dağılımı | yok |
| Tehditler | boyut (`signature`, `srcip`, `dstip`, `severity`, `subtype`), adet (5/10/20) |
| Log kategorileri | yok |
| Cihazlar | yok |
| Sistem durumu | yok |
| Son loglar | adet (10/20) |

**Düzenleme modu:** sayfa başlığındaki "Düzenle" düğmesi modu açar. Her widget'ta sürükleme tutamacı, "Yukarı taşı", "Aşağı taşı", "Genişlik" (4, 6 veya 12 sütun), "Ayarlar" (başlık ve widget seçenekleri) ve "Kaldır" denetimleri çıkar. Üstteki çubukta "Widget ekle" (en çok 30 widget), "Varsayılana dön" (onay ister; kayıtlı düzeni siler), "Vazgeç" ve "Kaydet" düğmeleri bulunur. Değişiklikler "Kaydet"e basılana kadar yalnız tarayıcıdadır; kayıt başarısızsa çubukta "Düzen kaydedilemedi: ..." görünür. Düzen yalnız oturumdaki kullanıcıya aittir: istek başka kullanıcıyı adlandıramaz (`/api/me/prefs/overview`). Kullanıcı silinince düzeni de silinir; bu temizlik başarısız olursa yalnız günlüğe yazılır ("kullanıcı tercihleri silinemedi"), silme isteği başarılı sayılır.

**Yükseltme notu:** bu sürüm migration `0014_user_prefs.sql` ekler. Migration'ı `collector` açılışta kendiliğinden uygular; elle işlem gerekmez.

## Uyarılar

API servisi dakikada bir şu kuralları denetler ve açık kanallara (Telegram, e-posta) mesaj gönderir. Log toplamaya dokunmaz.

| Kural | Tetiklenir | Varsayılan |
|---|---|---|
| Cihaz sustu | Bir cihazdan X dakikadır log gelmiyor (engelli ve hiç görülmemiş cihazlar hariç) | açık, 10 dk |
| Collector durdu | Collector yanıt vermiyor | açık |
| Disk dolacak | Tahmini dolma süresi X günün altında | açık, 7 gün |
| Tehdit artışı | Son 5 dakikadaki `utm` log sayısı X'i aşıyor | kapalı, 100 |
| Yeni kayıtsız gönderici | Daha önce görülmemiş bir IP log gönderiyor (açıldığı andaki liste bildirilmez) | kapalı |

Mesajlar `🔴 FIRING` ve `🟢 RESOLVED` biçimindedir ve İngilizcedir. Aynı uyarı 60 dakika içinde yeniden gönderilmez; düzeldikten sonraki 60 dakikada yeniden tetiklenirse de gönderilmez. Durum bellekte tutulur, API yeniden başlarsa etkin bir uyarı bir kez daha gelebilir.

Ayarlar **Ayarlar > Uyarılar** sekmesindedir (yalnız yönetici). Her kanalda "Test mesajı gönder" düğmesi vardır; önce kaydedin.

- **Telegram:** BotFather'da `/newbot` ile bot oluşturun ve anahtarı alın. Bota bir mesaj yazın, `https://api.telegram.org/bot<anahtar>/getUpdates` yanıtındaki `chat.id` değeri sohbet numarasıdır. Grup için botu gruba ekleyin; grup numarası eksiyle başlar.
- **E-posta (Gmail):** sunucu `smtp.gmail.com`, port 587 + STARTTLS (ya da 465 + TLS). Parola alanına Google hesabında oluşturulan **uygulama şifresi** yazılır, normal parola çalışmaz.

Ayarlar ve gizli bilgiler `data/alerts/config.json` dosyasında durur (`KYR_ALERTS_DIR`, varsayılan `/data/alerts`). Dosyanın izni 0600, dizinin sahibi 1000:1000 ve izni 0700'dür. `install.sh` ve panelden güncelleme dizini kendisi hazırlar. Elle kurulumda şunu çalıştırın: `mkdir -p data/alerts && sudo chown 1000:1000 data/alerts && chmod 0700 data/alerts`. Dizin yazılamazsa API günlüğe `alerts dir not writable` yazar ve kaydetme `503` döner. Dosya `make backup` yedeğine **girmez**; yeni sunucuda uyarıları yeniden ayarlayın.

## Log sekmeleri

Log Gezgini'nin üstündeki sekmeler logları türe göre ayırır; her sekmenin kendi varsayılan sütunları vardır. Rozet sayıları `GET /api/logs/counts`'tan (son 24 saat) gelir. Sekme, URL'de `tab` parametresidir; "Tümü" için parametre yoktur.

| Sekme | Koşul | Varsayılan sütunlar |
|---|---|---|
| Tümü | koşul yok | genel varsayılan sütunlar |
| Trafik | `type=traffic` (alt düğmeler: Forward / Local = `subtype`) | `ts devname srcip src_cc dstip dst_cc dstport service app action sentbyte rcvdbyte policyname` |
| VPN | `type=event` ve `subtype=vpn` | `ts devname action msg extra.vpntunnel extra.xauthuser extra.remip extra.status` |
| Güvenlik | `type` `utm` veya `anomaly` | `ts devname subtype attack virus url severity action srcip dstip` |
| Sistem | `type=event` ve `subtype=system` | `ts devname level logid msg` |
| Kullanıcı | `type=event`, `subtype` `vpn` ve `system` dışında | `ts devname subtype user action msg` |
| Diğer | `type=unparsed` (ayrıştırılamayan satırlar) | `ts source_ip raw_head` |

VPN sekmesi boşsa FortiGate'te VPN olay loglamasının açık olduğunu denetleyin. Sekme değiştirince sütunlar o sekmenin varsayılanına döner (URL'deki `cols` temizlenir; sütun seçimi sekmeler arasında hatırlanmaz). Tarayıcının geri düğmesi önceki sekmeyi ve sütun seçimini geri getirir.

## IP bilgisi

IP'ler (Log Gezgini, Tehditler, Genel Bakış) tıklanabilir; tıklayınca ya da üst çubuktaki "IP sorgula" kutusuna IP yazınca IP bilgi kartı açılır (`GET /api/ip/{ip}`). Kart şunları gösterir: kapsam (genel IP, yerel ağ, ayrılmış), ülke, ASN ve kurum, şehir/bölge (yalnız genel IP'ler), FortiGate'in bildirdiği ülke, bizde ilk/son görülme ve kayıt sayısı, son 7 günün en çok portları ve karşı IP'leri, tehdit sayısı.

DB-IP verisi loglara sanal sütun ve süzgeç olarak da bağlanır. Bunlar sorgu anında hesaplanır, tabloda saklanmaz:

- Sütunlar: `src_cc`, `dst_cc` (ülke kodu), `src_asn`, `dst_asn`, `src_org`, `dst_org` (kurum adı).
- Süzgeçler (`f=`): `src_cc`, `dst_cc`, `src_asn`, `dst_asn`. Örnek: `f=dst_cc:DE`, `f=src_cc!:TR`.
- Özel ağ adresleri (`10/8`, `172.16/12`, `192.168/16`, `100.64/10`, loopback, link-local, `fc00::/7`, `fe80::/10`) `XL`, ayrılmış adresler (çok noktaya yayın, `0.0.0.0/8`, belgeleme aralıkları vb.) `XR` kodunu alır; kurum alanları boş kalır.
- FortiGate'in kendi `srccountry`/`dstcountry` alanları ayrıdır ve loga olduğu gibi yazılır (genelde İngilizce ülke adı, ör. `Germany`). DB-IP sütunları bunlardan bağımsızdır; kart ikisi farklıysa ikisini de gösterir. Canlı örneklemde (2026-12-15, 24 saat) farklar yalnız Fortinet'in kendi sunucularındaydı (FortiGuard; ör. FortiGate "Canada", DB-IP `US`): FortiGate kendi altyapısının fiziksel konumunu, DB-IP ise blok kaydını esas alır.

DB-IP sütunu veya süzgeci içeren bir istek (log araması, istatistik, tehdit), IP sözlükleri hazır değilken `503` ("IP veritabanı hazır değil") döner. API sözlükleri kurmayı başarana dek her 60 sn'de arka planda yeniden dener; o sırada `/api/ip` çalışmaya devam eder (`geo.loaded=false`). DB-IP sütunu ve süzgeci içermeyen aramalar bu hatadan etkilenmez.

## IP veritabanı

Ülke, ASN ve şehir bilgisi [DB-IP Lite](https://db-ip.com) verisinden gelir (lisans: CC BY 4.0; arayüz DB-IP.com'a atıf bağlantısı gösterir, DB-IP sütunlu tablolarda, IP bilgi kartında ve Ayarlar'da).

- **Otomatik güncelleme**: `geoip.auto_update` ayarı (Ayarlar, "IP veritabanını otomatik güncelle", varsayılan açık). Açıkken api 6 saatte bir, bir küme o ayın sürümünden eskiyse `https://download.db-ip.com/free/` adresinden `dbip-country-lite`, `dbip-asn-lite` (csv.gz) ve `dbip-city-lite` (mmdb.gz) dosyalarını indirir; bu ayın dosyası henüz yoksa bir önceki ayı dener. Sunucunun `download.db-ip.com` adresine internet erişimi olmalıdır. Her dosya en çok 300 MiB olabilir.
- **Elle**: Ayarlar > "IP veritabanı" bölümünde "Şimdi güncelle" (`POST /api/geoip/update`) veya "Dosya yükle" (`POST /api/geoip/upload`). İnternete kapalı kurulumlarda dosyaları db-ip.com/db/lite'tan indirip yükleyin; dosya adı `dbip-<country|asn|city>-lite-YYYY-AA.<csv|csv.gz|mmdb|mmdb.gz>` biçiminde kalmalıdır. Geçersiz veya çok az satırlı (10.000 altı) dosya reddedilir, mevcut veri korunur.
- **Dosyalar**: `data/geoip/` (api konteynerinde `/data/geoip`, `KYR_GEOIP_DIR`): `city.mmdb` ve güncelleme durumunu tutan `state.json` (ham CSV dosyaları içe aktarmadan sonra silinir; `tmp/` her açılışta temizlenir). Ülke ve ASN satırları ClickHouse'ta `geo_country` ve `geo_asn` tablolarına alınır, bunlardan IP_TRIE sözlükleri kurulur.
- **Bellek**: sözlükler ClickHouse belleğinde durur; ölçülen kullanım (2026-12 sürümü): ülke 1.393.616 önek / 79,9 MiB, ASN 719.417 önek / 58,6 MiB, toplam ≈ 139 MiB. Sözlük yüklemesi ülke için ≈ 8 sn, ASN için ≈ 4 sn sürer.
- **Yedek**: `data/geoip` yedeğe girmez, gerekirse yeniden indirilir (bkz. [docs/backup.md](docs/backup.md)).

## Cihazlar

Cihazlar sayfasından cihaz eklenir, ad ve not düzenlenir, cihaz engellenir veya silinir. Kayıt anahtarı FortiGate `devid`'idir; `devid`'i olmayan göndericiler (FortiGate dışı ya da ayrıştırılamayan) kaynak IP ile kaydedilir (`devid` = `ip:<IP>`). Elle eklemede `devid` veya kaynak IP'den en az biri verilir; aynı anahtar varsa `409` döner.

Kabul modu (Ayarlar, `devices.accept_mode`) yeniden başlatma gerektirmeden uygulanır; collector cihaz durumlarını en geç 10 sn'de yeniler, yani engellenen cihazın logları bu süre sonra reddedilir.

| Durum | `auto` ("Herkesi kabul et", varsayılan) | `registered` ("Yalnız kayıtlı cihazlar") |
|---|---|---|
| Kayıtlı, `active` | saklanır | saklanır |
| Kayıtlı, `blocked` | reddedilir | reddedilir |
| Kayıtsız | saklanır, cihaz kendiliğinden kaydolur (`origin=auto`) | reddedilir, kayıtsız göndericilere yazılır |

Eşleşme: `devid`'i kayıtlı olan log hangi IP'den gelirse gelsin eşleşir (HA çiftleri, NAT). `registered` modunda `devid`'i boş olan log (ayrıştırılamayan ya da FortiGate dışı) yalnızca kaynak IP'si kayıtlı ve `active` ise kabul edilir; `auto` modunda ise IP'si engelli bir kayda denk gelmedikçe kabul edilir. Sınır: `auto` modunda engellenmiş bir FortiGate `devid`'inden gelen ve `devid`'i okunamayan (bozuk) satır yine kabul edilir, çünkü engelli IP eşleşmesi yalnızca `ip:` kayıtlarına uygulanır.

Reddedilen her satır `collector_stats.rejected` sayacına eklenir (Ayarlar'daki toplayıcı sağlığında "reddedilen" olarak görünür) ve (gün, IP, devid) başına sayılarak "Kayıtsız göndericiler" tablosuna yazılır (30 gün saklanır). Tabloda IP, devid, ad, son görülme, sayı ve örnek mesaj bulunur; "Ekle" cihazı `active` olarak kaydeder, "Engelle" `blocked` olarak kaydeder. `auto` modunda bu liste yalnızca engellenmiş cihazların reddedilen loglarını gösterir. "Yalnız kayıtlı cihazlar" moduna geçerken kayıtlı cihaz yoksa panel uyarır ve onay ister.

Silerken iki seçenek vardır:

- **Yalnız kaydı sil**: geçmiş loglar kalır. `auto` modunda cihaz log göndermeye devam ederse yeniden kaydolur; kalıcı çözüm cihazı engellemektir.
- **Kaydı ve tüm geçmiş verisini sil**: cihaz kimliğini yazarak onaylanır; `logs` ve tüm özet tablolarından o `devid` silinir (arka planda, `202`). IP anahtarlı kayıtta silme yalnızca `logs` için ve `source_ip` ile yapılır (özetlerde kaynak IP yoktur).

## Kullanıcılar ve roller

İki rol vardır: `yonetici` (her şey) ve `izleyici` (yalnız okuma). Ayarlar > Kullanıcılar sekmesinde (yalnız `yonetici`) kullanıcı eklenir, rolü değiştirilir, devre dışı bırakılır, parolası sıfırlanır (yeni parola bir kez gösterilir) ve silinir. Kullanıcı adı `^[a-z0-9._-]{3,32}$`, parola en az 10 karakterdir. Silme, devre dışı bırakma, rol değişikliği ve parola sıfırlama o kullanıcının oturumlarını hemen düşürür. Son etkin `yonetici` silinemez, devre dışı bırakılamaz ve rolü düşürülemez (`409`). Giriş sınırlayıcısı (5 deneme / 15 dk / IP) aynen sürer.

`.env`'deki `KYR_ADMIN_USER` / `KYR_ADMIN_PASSWORD_HASH` yalnızca ilk açılışta, kullanıcı tablosu boşken bir `yonetici` oluşturmak için kullanılır. Değişkenler yine de `.env`'de kalmalı ve `KYR_ADMIN_PASSWORD_HASH` geçerli bir bcrypt hash'i olmalıdır; aksi halde `api` ve `reset-password` komutu başlamaz. Parolasını unutan için (yalnız sunucu erişimi olan yapabilir):

```
docker compose exec api /api reset-password <kullanıcı>
```

Komut yeni rastgele parolayı yazdırır; eski oturumlar en geç 30 sn içinde düşer.

Kimlik doğrulayıcısını ve kurtarma kodlarını kaybeden (ve girişi tek `yonetici` olan) kullanıcının 2FA'sı da sunucudan sıfırlanabilir; sır, etkinlik durumu ve kurtarma kodları temizlenir, açık oturumlar düşer:

```
docker compose exec api /api reset-totp <kullanıcı>
```

## İşletim

### Güncelleme (panelden)

Güncelleme sayfası host üzerinde çalışan `kyr-agent` ile konuşur. API yalnızca `data/agent/requests/` dizinine istek dosyası yazar (API konteynerine Docker soketi veya sudo verilmez); `kyr-agent.path` birimi isteği görünce `kyr-agent.sh` root olarak sabit bir iş listesinden birini çalıştırır: `check` (`git fetch`, kurulu ve uzak sürüm, aradaki en çok 50 commit), `update`, `backup`, `archive-prune` (silinmiş işaretlenen logs arşiv dosyalarını kaldırır). Durum `data/agent/status.json`'a, iş günlükleri `data/agent/jobs/<id>.log`'a yazılır (son 20 tutulur). Aynı anda tek iş çalışır; meşgulken gelen istek `409` döner. `kyr-agent-check.timer` her 6 saatte bir denetim yapar ve ajanın canlı olduğunu işaretler; `status.json` yoksa ya da kalp atışı 7 saatten eskiyse sayfa "Güncelleme ajanı kurulu değil veya çalışmıyor" der ve düğmeler devre dışı kalır.

`update` işi: izlenen dosyalarda değişiklik yoksa ve dal ileri sarılabiliyorsa `git pull --ff-only`, `docker compose build api collector web`, sonra aşağıdaki sırayla yeniden oluşturma (collector `--wait`, conntrack temizliği, api `--wait`, web `--wait`). İzlenmeyen (untracked) dosyalar güncellemeyi engellemez; yalnızca izlenen dosyalardaki değişiklik engeller. Güncelleme yalnızca yapılandırılmış dalın (`main`) ucuna ve yalnızca ileri sarma ile yapılır; sürüm seçme ve geri alma yoktur. Güncelleme sırasında panel yaklaşık 1-3 dk erişilemez; sayfa "yeniden bağlanıyor" gösterip durumu sürdürür.

- **Derleme başarısız olursa**: çalışan konteynerlere dokunulmaz, ağaç önceki commit'e `git reset --hard` ile döner (izlenmeyen dosyalara dokunulmaz), iş "başarısız" biter ve hata günlüğe yazılır.
- **Sağlık beklemesi başarısız olursa**: iş "başarısız" biter, yeni kod ve uygulanmış migration'lar yerinde kalır, otomatik geri alma yapılmaz (migration'lar geriye uyumludur, eski API yeni şemada çalışabilir). Günlük önceki commit'i gösterir; `docker compose logs collector` ile bakıp `docker compose up -d` ile devam edin.

Ajan yapılandırması `/etc/kyr-analyzer/agent.env` dosyasındadır (`KYR_DIR`, `KYR_BRANCH`, `KYR_GIT_USER`, `KYR_API_UID`, `KYR_KEEP_JOBS`, `KYR_KEEP_EXPORTS`). Git komutları `KYR_GIT_USER` (depo sahibi) ile, `docker compose` ve `make backup` root ile çalışır. `install.sh` ajanı kurar; mevcut bir sunucuda elle kurulum:

```
sudo install -d -m 0755 /etc/kyr-analyzer
sudo install -m 0644 deploy/host/agent.env.example /etc/kyr-analyzer/agent.env
sudoedit /etc/kyr-analyzer/agent.env      # KYR_DIR ve KYR_GIT_USER (depo sahibi) düzeltilir
cd /opt/kyr-analyzer
sudo mkdir -p data/agent/requests data/agent/jobs data/agent/exports data/geoip
sudo chown 1000:1000 data/agent/requests data/geoip  # api konteyneri başlamadan önce (data/geoip: IP veritabanı)
# Birimleri <KYR_DIR> yer tutucusunu depo yoluyla değiştirerek /etc/systemd/system'e kopyalayın (sed komutu: deploy/host/INSTALL.md bölüm 7, adım 3)
sudo systemctl daemon-reload
sudo systemctl enable --now kyr-agent.path kyr-agent-check.timer
docker compose up -d --no-deps --force-recreate api   # api'yi data/agent bağlamasıyla yeniden oluşturur
sudo systemctl start kyr-agent-check.service     # bir kez çalıştırıp status.json'u doğrulayın
```

`data/agent/requests` UID 1000'e (compose'taki `api.user`) ait olmalıdır. Mevcut bir sunucuda bunu api konteyneri yeni compose ayarıyla başlamadan önce yapın; aksi halde Docker dizini root'a ait oluşturur ve panel iş kuyruğa yazamaz. Ayrıntılar ve doğrulama: [deploy/host/INSTALL.md](deploy/host/INSTALL.md).

### Güncelleme (elle, çalışan sunucuda)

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

### Depolama (sistem logları, codec, soğuk sıkıştırma)

- ClickHouse sistem log tabloları (`query_log`, `part_log`, `metric_log` ...) `deploy/clickhouse/config.d/system_logs.xml` ile 3 gün saklanır; `processors_profile_log`, `query_views_log`, `opentelemetry_span_log`, `session_log`, `query_thread_log` ve `trace_log` (profiler her sorguyu örnekler, çok yer tutar) kapalıdır. Ölçüm: bu tablolar TTL'siz veri diskinin %99'una (1.15 GiB) ulaşmıştı.
- Migration 0015: `ts`/`received_at`/`sessionid` `Delta + ZSTD(3)`, `raw`/`msg`/`url`/`extra` `ZSTD(6)`. Tablo TTL'i 2 günden eski parçaları arka planda `ZSTD(19)` ile yeniden sıkıştırır (RECOMPRESS, ClickHouse 26.3'te entegrasyon testiyle doğrulandı). Tablo TTL'inde DELETE maddesi yoktur (arşivsiz silerdi); `retention.raw_days`'i janitor uygular ve silmeden önce arşivler (aşağıda). `compression.level` yalnız ZSTD seviyesini değiştirir; metin kolonları en az ZSTD(6) kalır; `compression.level` kancası her süreç başlangıcında yeniden uygulanır (migration 0015 seviyeyi sıfırlasa da kaybolmaz). Yükseltmeden sonra 2 günden eski mevcut parçalar arka plan birleşmeleriyle bir kez ZSTD(19) ile yeniden yazılır; büyük veritabanlarında saatlerce CPU kullanabilir (ingest birleşmelerini geciktirebilir), beklenen davranıştır.
- Arşiv: `retention.archive` (varsayılan açık) iken janitor bir `logs` partition'ını (`retention.raw_days` dolunca ya da disk sınırı yüzünden) düşürmeden önce `BACKUP TABLE ... PARTITIONS '<YYYYMMDD>' TO Disk('backups','archive/logs-<YYYYMMDD>.zip')` ile arşivler. Arşiv başarısızsa `raw_days` düşürmesi yapılmaz (ERROR loglanır, `archive_failures` sayılır, sonraki turda yeniden denenir). Dosyası var ama `archives` kaydı olmayan arşiv (yarım kalmış olabilir) güvenilmez: operatör dosyayı kaldırana dek hata verir. Arşivler veritabanıyla aynı diskte durduğundan disk sınırı (`retention.disk_cap_gb`) veritabanı + spool + silinmemiş arşiv baytlarını sayar; sınır aşılınca önce en eski silinebilir arşiv silinmiş işaretlenir (sabitli ve günü hâlâ `logs`'ta olan arşivler atlanır), silinecek arşiv kalmazsa en eski canlı partition ARŞİVLENMEDEN düşer (ERROR loglanır; sınır baskısında arşivlemek yer açmaz). Süresi dolmuş sabit arşivsiz düşürmeye yol açmaz: janitor önce arşivi doğrular. Arşiv `RESTORE`'u `allow_different_table_def=1` ile çalışır; codec/şema değişse de eski arşivler geri yüklenir. Geri yüklenip sabitlenmiş (`restored_partitions`) partition `keep_until`'e dek düşürülmez. Arşivler `archives` tablosunda kayıtlıdır; `retention.archive_days` > 0 ise eski arşivlerin silinmesi istenir, arşiv `archives` tablosunda `deleted=1` işaretlenir (listeden hemen kalkar) ve host ajanına `archive-prune` işi verilir (`make archive-prune`: yalnız `archive/logs-<YYYYMMDD>.zip`, symlink izlenmez). Ajan yoksa ya da meşgulse satır yine işaretlenir (API `202` + `{"data":{"pending":true}}`); dosyası kalkmamış (`deleted=1`) arşiv oldukça janitor her turda (5 dk) işi yeniden ister, iş dosyayı kaldırınca satırı `deleted=2` (temizlendi) yapar. Collector'ın ajana iş verebilmesi için `docker-compose.yml` collector'a `data/agent` bağlar (`KYR_AGENT_DIR`).
- GeoIP içe aktarma ve API açılışı `geo_*_stage` tablolarını boşaltır.

**Güncelleme notu (mevcut kurulum, bir kez).** Yeni TTL yalnız yeni oluşturulan sistem tablolarına uygulanır. Mevcut tablolar için, `clickhouse-client` ile:

```sql
TRUNCATE TABLE system.processors_profile_log; TRUNCATE TABLE system.query_views_log;
ALTER TABLE system.query_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.part_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.metric_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.asynchronous_metric_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.text_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.asynchronous_insert_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
ALTER TABLE system.error_log MODIFY TTL event_date + INTERVAL 3 DAY DELETE;
```

(Tablo yoksa ilgili satır hata verir; atlanabilir.) ClickHouse yeni config ile yeniden başlatılınca eski sistem tabloları `<ad>_0` adıyla kenara alınır ve yer kaplamaya devam eder; bunları silin:

```sql
SELECT name FROM system.tables WHERE database='system' AND match(name,'_log_[0-9]+$');  -- her biri için:
DROP TABLE system.<ad>_0 SYNC;
```

`kyr.xml` `old_parts_lifetime`'ı 60 sn yapar: bugünün partition'ı birkaç saniyede bir küçük insert alıp sürekli birleştiğinden birleşmiş eski parçalar varsayılan 8 dk tutulunca ~180 MB geçici alan kaplıyordu. Canlı ölçüm (2026-12-16, ~25 bin log/gün): ClickHouse veri dizini 2,0 GB → 133 MB; `logs` 214 bin satır 7,1 MiB (21× sıkıştırma, log başına ~35 B).

### Yedekleme

`make backup`, `make backups`, `make restore NAME=... CONFIRM=yes`; yedekler `data/clickhouse/backups/` altındadır (okumak için sudo gerekir). Ayrıntı ve geri yükleme: [docs/backup.md](docs/backup.md).

Panelden: Ayarlar > Yedekler sekmesi (yalnız `yonetici`) "Şimdi yedek al" ile ajana `backup` işi verir (`make backup KEEP=7`), oluşan zip'i `data/agent/exports/` altına kopyalar (en yeni `KYR_KEEP_EXPORTS`, varsayılan 7, tutulur) ve listeler; "İndir" zip'i tarayıcıya verir. Yedek tüm veriyi içerir, bu yüzden yalnız `yonetici` indirebilir. Geri yükleme panelden yapılmaz, komut satırındadır (`make restore`, bkz. [docs/backup.md](docs/backup.md)).

### HTTPS

`.env`'deki `KYR_TLS_MODE` ile seçilir (`install.sh --tls ...` bunu yazar). Değer küçük harfle yazılmalıdır (`off`, `internal`, `acme`); `Internal` gibi bir değer Caddy yapılandırmasını bulamaz ve `web` başlamaz. Compose değeri hem `web`'e hem `api`'ye aynı kaynaktan verir. `web` imajı tek Caddyfile ile üç modu destekler; mod yapılandırması `web/caddy/modes/` altındadır.

| Mod | Davranış |
|---|---|
| `off` (varsayılan) | `:80` üzerinde HTTP, bugünkü gibi |
| `internal` | Caddy kendi iç CA'sıyla (`tls internal`) 443'te HTTPS sunar; `KYR_TLS_DOMAIN` (IP de olabilir; `install.sh --domain` verilmezse sunucunun ilk IP'si kullanılır) ve 80 → 443 yönlendirmesi gerekir. Tarayıcı ilk girişte uyarır |
| `acme` | `KYR_TLS_DOMAIN` ve `KYR_TLS_EMAIL` ile Let's Encrypt; alan adı bu sunucuya çözülmeli, 80 ve 443 dışarıdan erişilebilir olmalı |

Compose 443'ü `WEB_TLS_PORT` (varsayılan 443) ile yayınlar. Sınır: `internal` ve `acme` modunda 80 → 443 yönlendirmesi özel bir `WEB_TLS_PORT` değerini taşımaz (yönlendirme `https://<alan>/...` adresine gider, 443'e). Özel TLS portu kullanıyorsanız adresi elle `https://<alan>:<port>` yazın. `acme` modunda `WEB_TLS_PORT` varsayılan 443 kalmalıdır; Let's Encrypt doğrulaması dışarıdan 443'e erişir.

TLS açıkken oturum çerezi `Secure` olur (`KYR_COOKIE_SECURE` verilmemişse `internal`/`acme` için `true`). Kendi ters vekil sunucunuzun (TLS sonlandırıcı) arkasında çalışıyorsanız `KYR_TLS_MODE=off` ve `KYR_COOKIE_SECURE=true` kullanın. Compose 443'ü `KYR_TLS_MODE=off` iken de yayınlar: ters vekil sunucunuz zaten 443'ü dinliyorsa güncellemeden sonra `web` başlayamaz. Bu kurulumda `.env`'de `WEB_TLS_PORT`'u boş bir porta verin (örn. `WEB_TLS_PORT=8443`) ya da yalnız yerel arayüze bağlayın (`WEB_TLS_PORT=127.0.0.1:8443`).

`internal` modunda tarayıcı uyarısını gidermek için Caddy'nin iç kök sertifikasını alıp istemcilerde güvenilir kök olarak ekleyin:

```
docker compose exec web cat /data/caddy/pki/authorities/local/root.crt > kyr-root.crt
```

### Sorun giderme

- **Log gelmiyor**: `make ps` ile collector'ın `healthy` olduğunu, `make ch Q="SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 5"` ile `received` sayacını kontrol edin. `received` 0 ise: FortiGate'te syslog hedef IP/port/protokolü (`docs/fortigate-setup.md`), sunucuda `userland-proxy=false` ve bayat conntrack kaydı (`sudo conntrack -D -p udp --dport 514`; zamanlayıcı kurulu mu: `systemctl status kyr-conntrack-fix.timer`) en sık nedenlerdir. UDP kaynağı gateway IP'si görünüyorsa userland-proxy açıktır.
- **Disk doluyor**: Ayarlar sayfasında disk üst sınırını (`retention.disk_cap_gb`) ve saklama sürelerini düşürün; `/api/system` içindeki `days_left` ve `disk_cap` durumu gösterir. Sınır aşılırsa en eski günlük veri silinir.
- **API 504 ("sorgu zaman aşımına uğradı" / "sorgu çok büyük, aralığı daraltın")**: aralığı daraltın veya filtre ekleyin. Ham tabloya düşen sorgular (`f=`, `q`, uzun aralıkta `type`) rollup'tan yavaştır; serbest arama en pahalısıdır. `KYR_QUERY_TIMEOUT` (varsayılan 15 sn, 55 sn altı) zaman aşımı sınırını yükseltir.

## Dizinler

- `data/` kalıcı veri (git dışı): `clickhouse`, `spool`, `caddy`, `logs`, `agent` (ajan istekleri, durum, iş günlükleri, indirilebilir yedekler), `geoip` (DB-IP dosyaları, UID 1000'e ait)
- `deploy/` servis yapılandırmaları (`deploy/host/`: host ajanı ve systemd birimleri)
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

### Faz 7 doğrulaması

Sonuçlar canlı doğrulamadan sonra doldurulacaktır.

| Test | Beklenen | Sonuç |
|---|---|---|
| Ajan kurulumu (`kyr-agent.path`, `kyr-agent-check.timer`, `data/agent/requests` sahipliği) ve `status.json` | ajan 2 dk içinde `status.json` yazar | kullanıcı onayı / canlı doğrulama bekliyor |
| Panelden "Denetle" | kurulu/uzak sürüm ve commit listesi görünür | kullanıcı onayı / canlı doğrulama bekliyor |
| GitHub'a küçük commit itip panelden "Güncelle", 1000 EPS TCP yükü altında | güncelleme başarılı, gönderilen = sayılan (kayıpsız) | kullanıcı onayı / canlı doğrulama bekliyor |
| `registered` moduna geçiş | 192.168.1.254 reddedilir, Kayıtsız göndericiler'de görünür, `rejected` artar | kullanıcı onayı / canlı doğrulama bekliyor |
| `auto` moduna dönüş | loglar yeniden saklanır | kullanıcı onayı / canlı doğrulama bekliyor |
| Panelden yedek alma ve indirme | zip `data/agent/exports/` altında, indirilir | kullanıcı onayı / canlı doğrulama bekliyor |
| `KYR_TLS_MODE=internal` ile giriş | HTTPS üzerinden giriş, `Secure` çerez | kullanıcı onayı / canlı doğrulama bekliyor |

### Faz 9 doğrulaması (2026-12-15)

| Test | Beklenen | Sonuç |
|---|---|---|
| Migration 0014 | `user_prefs` tablosu | uygulandı |
| Kayıtsız kullanıcı | `GET /api/me/prefs/overview` → `{"data":null}`, varsayılan düzen | `null`; sayfa önceki Genel Bakış ile aynı |
| Düzen kaydetme | `PUT` 204, `GET` aynı JSON | 204; aynı JSON döndü (5 widget: özet, sistem, log kategorileri, en çok uygulama kategorisi, son loglar) |
| Geçersiz düzen | `400` | bilinmeyen widget türüyle `400` |
| Varsayılana dön | `DELETE` 204, sonra `null` | 204; `null` |
| Log akışı | kesintisiz, collector hatasız | kesintisiz; collector WARN/ERROR yok |

### Faz 8 doğrulaması (2026-12-15)

| Test | Beklenen | Sonuç |
|---|---|---|
| Migration 0013, sözlükler | `geo_country_dict`, `geo_asn_dict` LOADED | LOADED; api açıldıktan ≈ 1 sn sonra sözlükler kuruldu |
| İlk otomatik indirme | ülke, ASN, şehir yüklü, `last_error` boş | ülke 1.393.599, ASN 719.417 satır, `city.mmdb` 125 MB; hata yok |
| Sözlük belleği | ≤ 300 MB | ≈ 139 MiB (ülke 79,9 + ASN 58,6) |
| Trafik, son 24 saat, `src_cc,dst_cc,dst_asn,dst_org` sütunları, ilk sayfa | < 1 sn | 0,06 sn (sözlükler yüklüyken) |
| 30 gün `f=dst_cc:US` | hızlı | 0,08 sn |
| FortiGate `dstcountry` ile DB-IP `dst_cc` | çoğunlukla uyumlu | 890 genel hedefli kayıtta farklar yalnız Fortinet sunucularında (bkz. IP bilgisi) |
| IP kartı: 8.8.8.8, 192.168.1.10, geçersiz giriş | ülke/ASN/şehir; `XL`; `400` | Google LLC / Mountain View; `XL` Yerel ağ; `400` "Geçersiz IP adresi" |
| İzleyici kartı görür, Ayarlar bölümünü görmez | rol testleri | birim/web testleriyle doğrulandı (canlıda izleyici hesabı yok) |
| Log akışı | kesintisiz, collector hatasız | kesintisiz; collector WARN/ERROR yok |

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

**Sorgu performansı** (`make bench`, test ClickHouse, sentetik veri, 2026-12-16): 100 M satır (30 gün, `make bench-seed` 10 x 10 M, 7247 sn; `logs` 61,4 GiB ham → 9,14 GiB disk, oran 6,7). 18 senaryo, p95 hedefleri: 24 sa 300 ms, 30 gün 2 sn, log sayfası 1 sn.

| Koşu | Sonuç | Top srcip/dstip p95 |
|---|---|---|
| 0018 öncesi | 16/18 | 24 sa dstip 381 ms KALDI; 30 gün dstip 3564 ms KALDI; 30 gün srcip 1025 ms |
| 0018 sonrası (`p_ip` projeksiyonu) | 18/18 | 24 sa srcip 58 ms, dstip 221 ms; 30 gün srcip 90 ms, dstip 466 ms |

Neden: `ips_1h`/`ips_1d` (devid, vd, action) ile de anahtarlandığından dst tarafı 30 günde 43 M satır tutuyordu (ham logun yaklaşık yarısı). Migration 0018 her iki tabloya `(side, kova, ip)` toplam projeksiyonu ekler; filtre devid/vd/action içermediğinde ClickHouse bunu kendisi seçer (30 gün dstip 43 M yerine yaklaşık 1,5 M satır okur). Filtreli sorgular ana tabloyu okur. Diğer senaryolar: özet ≤ 39 ms, zaman serisi ≤ 81 ms, 30 gün top app 773 ms, log ilk sayfa ≤ 423 ms, `q` araması 580 ms.

**Alım kapasitesi** (`make bench-ingest ARGS="tcp-octet 60 2000 5000 10000 20000"`, geçici collector + `tools/replay`, aynı 4 çekirdekli sunucuda ClickHouse ve gönderici ile birlikte, 0018 dahil):

| Hedef EPS | Gönderilen | Yazılan | Kayıp | collector CPU | RSS | Boşalma gecikmesi |
|---|---|---|---|---|---|---|
| 2000 | 119.980 | 119.980 | 0 | %20 | 94 MB | 3 sn |
| 5000 | 299.950 | 299.950 | 0 | %46 | 239 MB | 3 sn |
| 10000 | 597.400 | 597.400 | 0 | %86 | 264 MB | 4 sn |
| 20000 | 894.800 (≈14,9 bin EPS) | 894.800 | 0 | %74 | 385 MB | 13 sn |

Tek sunucuda sürdürülebilir tavan yaklaşık 15 bin EPS'tir (TCP geri basıncı göndericiyi yavaşlatır, satır kaybı olmaz; `dropped`=0, `spooled`=0). Canlı ortalama yaklaşık 0,3 EPS olduğundan alım tarafında ayar değişikliği yapılmadı.

Test verisi temizliği (yalnızca `FGTREPLAY%`):

```
ALTER TABLE <logs|events_1m|events_1h|ips_1h|ips_1d|apps_1h|countries_1h|threats_1h|devices> DELETE WHERE devid LIKE 'FGTREPLAY%' SETTINGS mutations_sync = 2
```

Not (istatistik, geçmiş canlı doğrulama): Canlı doğrulama (35 sn ClickHouse kesintisi, gerçek FortiGate trafiği): `collector_stats` toplam `received` = 28, aynı pencerede `logs` satırı = 28 (`received_at` aralığı).

## Özet tablolar (rollup)

`events_1m` (90 gün), `events_1h`, `ips_1h`, `ips_1d`, `apps_1h`, `countries_1h`, `threats_1h` (730 gün) `logs`'tan materialized view ile beslenir (`type='unparsed'` hariç). Top srcip/dstip IP başına özetlerden okunur: 7 güne kadar `ips_1h`, daha uzun aralıklarda `ips_1d` (aralık UTC gün sınırına genişletilir, `meta.source` = `1d`). Bu tablolar her satırı `side='src'` (srcip) ve `side='dst'` (dstip) olarak iki kez sayar. Eski srcip/dstip çifti özeti kaldırılmıştır (migration 0011). `sent_bytes`/`rcvd_bytes` = kovadaki `sum(sentdelta)`/`sum(rcvddelta)`: FortiGate `sentbyte`/`rcvdbyte` oturumun o ana kadarki toplamıdır; uzun oturumlarda ara loglar (logid `0000000020`) ve kapanış aynı baytları tekrar taşıdığından satıra ait delta toplanır (delta yoksa toplamın tamamı o satıra aittir). `cnt` log satırı, `sessions` ara log olmayan satır sayısıdır. Ham `logs` üzerinde bayt toplamı da `sum(sentdelta)` ile alınmalıdır.

`threats_1h` migration 0007 ile `dstip` kazandı (tablo yeniden kurulup ham `type='utm'` kayıtlarından dolduruldu). Uygulama sırasında MV bırakılıp yeniden kurulana kadar, yani backfill süresi boyunca (büyük `logs` tablosunda dakikalar sürebilir), gelen utm satırları özetten kaçabilir; son saat yeniden toplanarak kapatılmaz. Ham kaynak (`src=raw`) etkilenmez.

## collector_stats sayaçları

Her satır `KYR_STATS_INTERVAL` penceresinin deltasıdır (`host` = konteyner hostname'i, `kyr-collector`).

- `received`: dinleyiciden okunan mesajlar (canlı akış). `parsed` + `parse_errors` = `received`.
- `written`: ClickHouse'a yazılan `logs` satırları; spool'dan geri yazılanları da içerir.
- `spooled`: ClickHouse yazılamadığı için diske alınan satırlar. `spool_replayed`: spool'dan ClickHouse'a geri yazılan satırlar (`written` içinde de sayılır).
- `dropped`: kaybolan satırlar: spool dolu/yazılamaz, `.failed` olarak ayrılan zehirli spool dosyaları (bunlar önce `spooled`'a sayılmıştır) ve kapanışta dinleyicinin pipeline'a iletemediği mesajlar (bunlar `received`'a sayılmaz).
- `truncated`: 64 KiB'ı aşıp kesilen çerçeveler. `udp_kernel_drops`: çekirdeğin UDP soketinde düşürdüğü paketler (`/proc/net/udp`).
- `archive_failures`: janitor'ün arşivleyemediği için düşüremediği partition denemeleri (migration 0019; Ayarlar › Depolama son 24 saati uyarı olarak gösterir).
- Canlı akış her satırda: `received = (written - spool_replayed) + spooled + dropped_canlı`.
- Kararlı durum denklemi (pencerenin başında ve sonunda spool boşken): `written + dropped = received` (+ varsa dinleyici kapanış kayıpları, onlar yalnızca `dropped`'dadır). Kesinti sırasında `written` düşer, `spooled` artar; spool boşalırken `written` > `received` olabilir.
- ClickHouse kesintisinde sayaç satırı yazılamazsa deltalar bellekte birikir ve ilk başarılı yazımda tek satır gider; collector kesinti sırasında kapanırsa birikim `data/spool/stats-pending.json`'a yazılır ve sonraki açılışta katılır.


## Web arayüzü

`web/` altında Vite + React + TypeScript SPA'sı bulunur; `web/Dockerfile` onu derleyip Caddy imajına gömer (`make web-build` veya `docker compose build web`). Host'ta node gerekmez:

- `make web-test`: vitest + `tsc --noEmit` (node:22-alpine konteynerinde)
- `make web-npm ARGS="install paket"`: konteynerde npm komutu çalıştırır
