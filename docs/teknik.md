# kyr-analyzer teknik başvuru

Tanıtım ve hızlı başlangıç: [README](../README.tr.md) · [English](../README.md)

FortiGate ve Palo Alto syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar; React paneli Caddy sunar. Ubuntu sunucuda Docker'sız, systemd servisleri olarak çalışır (kod `/opt/kyr-analyzer`, veri `/var/lib/clickhouse` ve `/var/lib/kyr-analyzer`, ayarlar `/etc/kyr-analyzer`).

## Kurulum (tek komut)

Temiz bir Ubuntu 22.04 veya 24.04 sunucuda, sudo yetkili bir kullanıcıyla (bash kabuğunda) tek komut:

```bash
curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash
```

Token gerekmez; depo herkese açıktır. Komut `sudo` parolanızı ister. Kurulum 5-15 dakika sürer (ClickHouse, Caddy, Go ve Node.js indirilir, uygulama sunucuda derlenir). Bitince ekranda panel adresi, kullanıcı adı ve **yalnızca bir kez gösterilen yönetici parolası** yazar; parolayı hemen kaydedin. (Betik `sudo bash install.sh` ile terminalden çalıştırılırsa yönetici parolası sorulur.) Sonraki güncellemeler panelden (Güncelleme sayfası) yine tokensız yapılır.

**Seçenekler** `bash -s --` ile verilir (komutun sonundaki `sudo bash` yerine):

```bash
... | sudo bash -s -- --tls internal
```

Betik ve dal: komut betiği her zaman `main` dalından indirir; `--branch` yalnız sunucuya klonlanacak dalı seçer.

| Seçenek | Anlamı |
|---|---|
| `--tls off\|internal\|acme` | HTTPS modu (varsayılan `off`: yalnız HTTP :80). Bkz. [HTTPS](#https) |
| `--domain <ad>` | `internal`/`acme` için alan adı (`internal`'da verilmezse sunucunun ilk IP'si) |
| `--email <eposta>` | `acme` (Let's Encrypt) için e-posta |
| `--branch <dal>` | İzlenecek dal (varsayılan `main`) |
| `--dev` | Geliştirici kurulumu: `make test-integration` için `kyr_test` ClickHouse kullanıcısı, `gcc` (`go test -race`), Go/Node PATH'e eklenir |
| `--new-token` | Kayıtlı GitHub tokenını yenisiyle değiştirir (terminalden sorulur). Mevcut SSH klonunu https + token erişimine çevirir |
| `--dry-run` | Yapılacakları yazdırır, hiçbir şeyi değiştirmez |

**Deploy key ile (token yerine SSH anahtarı):** betiği sunucuya kopyalayıp SSH adresiyle çalıştırın; betik bir anahtar üretir, GitHub'a (repo → Settings → Deploy keys, yazma izni gerekmez) eklemenizi ister ve Enter'a basınca devam eder:

```bash
sudo bash install.sh git@github.com:BekirKayraCigdem/kyr-analyzer.git
```

<details>
<summary>Depo özel yapılırsa (token ile kurulum)</summary>

Her cihaz için ayrı token gerekmez: aynı salt okunur token bütün cihazlarda kullanılabilir ve her cihaza bir kez girilir.

```bash
read -rsp "GitHub token: " T && echo && { printf 'KYR_GITHUB_TOKEN=%s\n' "$T"; curl -fsSL -H @<(printf 'Authorization: Bearer %s\n' "$T") https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh; } | sudo bash; unset T
```

Komut önce GitHub tokenını gizli olarak sorar (yazarken görünmez), sonra `sudo` parolanızı ister. Token komut satırına, kabuk geçmişine, `ps` çıktısına ve sudo günlüğüne girmez: curl'e başlık dosyası (`-H @<(...)`) olarak, kurulum betiğine de standart giriş üzerinden verilir.

**Token oluşturma (bir kez):** GitHub → Settings → Developer settings → Personal access tokens → **Fine-grained tokens** → Generate new token:

- Repository access: **Only select repositories** → `BekirKayraCigdem/kyr-analyzer`
- Permissions → Repository permissions → **Contents: Read-only** (başka izin gerekmez)
- Süre (expiration) dolunca panelden güncelleme "git fetch başarısız" der; yeni token için `sudo bash /opt/kyr-analyzer/install.sh --new-token` çalıştırın (token sorulur; veriye dokunmaz).

Token yalnız root'un okuyabildiği `/etc/kyr-analyzer/git-credentials` (0600) dosyasına yazılır ve güncellemelerde `git` kimlik yardımcısıyla kullanılır; kurulum çıktısına yazılmaz. `sudo KYR_GITHUB_TOKEN=<token> bash` biçimini **kullanmayın**: sudo komut satırındaki ortam değişkenlerini `/var/log/auth.log` ve journal'a yazar. Otomasyonda token betiğe yukarıdaki gibi standart girişten verilebilir; hiç verilmezse ve repo özelse betik tokenı terminalden (`/dev/tty`) sorar.

`raw.githubusercontent.com` özel repoda token kabul etmezse aynı dosya GitHub API'sinden alınabilir: komuttaki adresi `https://api.github.com/repos/BekirKayraCigdem/kyr-analyzer/contents/install.sh` yapıp curl'e `-H "Accept: application/vnd.github.raw"` ekleyin.

</details>

Betik idempotenttir: kurulu sunucuda yeniden çalıştırmak günceller/onarır; veriyi silmez, `/etc/kyr-analyzer/kyr.env`, `agent.env` ve ClickHouse kullanıcı parolalarını yeniden üretmez (yalnız eksik ayar anahtarlarını ekler). Mevcut kurulumda repo adresi verilmezse klonun kendi adresi kullanılır. Test: `bash tests/install/run.sh` (dry-run ve idempotentlik), `bash tests/release/run.sh` (derleme/dağıtım/geri dönüş), `bash tests/agent/run.sh`.

### Gereksinimler

- Ubuntu Server 22.04 veya 24.04 (amd64 veya arm64), systemd, internet erişimi: apt depoları (`archive.ubuntu.com`, `packages.clickhouse.com`, `dl.cloudsmith.io`), `go.dev` / `dl.google.com`, `nodejs.org`, derleme bağımlılıkları (`proxy.golang.org`, `sum.golang.org`, `registry.npmjs.org`), GitHub (`github.com`, `raw.githubusercontent.com`) ve DB-IP (`download.db-ip.com`). Vekil sunucu arkasında `https_proxy` tanımlayın
- En az 2 CPU, 4 GB RAM (ClickHouse belleğin en çok yarısını kullanır; 8 GB önerilir)
- Disk: işletim sistemi + derleme önbelleği için ~5 GB, üstüne log verisi. Ölçüm: log başına diskte ~35 B (günde 1 milyon log ≈ 35 MB/gün, 1 yıl ≈ 13 GB) + yedekler (`KEEP` adedi kadar veritabanı boyutu). Veri `/var/lib/clickhouse` altındadır; ayrı bir disk bağlayacaksanız kurulumdan önce oraya bağlayın.
- Açılacak portlar: `80/tcp` (panel), `443/tcp` (yalnız `--tls internal|acme`), `514/udp` + `514/tcp` + `601/tcp` (FortiGate syslog). ClickHouse (9000/8123) ve API (8080) yalnız `127.0.0.1`'i dinler.

### Betiğin kurdukları

| Bileşen | Nasıl | Nerede |
|---|---|---|
| ClickHouse 26.3 | resmi apt deposu (anahtar parmak izi doğrulanır), `26.3.*`'e sabit (`/etc/apt/preferences.d/kyr-clickhouse`, `apt-mark hold`) | `clickhouse-server.service`, veri `/var/lib/clickhouse`, ayarlar `/etc/clickhouse-server/{config.d,users.d}` |
| Caddy 2 | resmi apt deposu (anahtar parmak izi doğrulanır) | `caddy.service`, `/etc/caddy/Caddyfile` (`deploy/caddy` şablonundan üretilir) |
| Go, Node.js 22 | SHA-256 doğrulamalı resmi arşivler (yalnız derleme için) | `/usr/local/go`, `/usr/local/lib/nodejs` |
| Uygulama | depo `git clone`, derleme ayrıcalıksız `kyr-build` kullanıcısıyla | kod `/opt/kyr-analyzer`, sürümler `/usr/local/lib/kyr-analyzer/releases/<commit>`, etkin sürüm `current`, önceki `prev` |
| Servisler | `kyr-collector`, `kyr-api` (`kyr` kullanıcısı, sertleştirilmiş systemd), `kyr-analyzer.target` | `/etc/systemd/system/` (`deploy/systemd`) |
| Ayarlar | `kyr.env` (root:kyr 0640; rastgele ClickHouse parolası), `agent.env` | `/etc/kyr-analyzer/` |
| Veri | spool, ajan, IP veritabanı, uyarı ayarları | `/var/lib/kyr-analyzer/{spool,agent,geoip,alerts}` |
| Host ajanı | panelden güncelleme/yedek (`kyr-agent.path`, `kyr-agent-check.timer`) | `deploy/host/kyr-agent.sh` |
| Yönetim | `kyr-admin` (parola/2FA sıfırlama) | `/usr/local/bin/kyr-admin` |
| sysctl | büyük UDP soket tamponları | `/etc/sysctl.d/99-kyr-analyzer.conf` |

### Kurulumdan sonra

```bash
systemctl status kyr-collector kyr-api caddy clickhouse-server   # ya da: make -C /opt/kyr-analyzer ps
journalctl -u kyr-collector -f                                   # collector logları (make logs: collector + api)
sudo kyr-admin reset-password <kullanıcı>                        # parola sıfırlama (yeni parola bir kez yazılır)
sudo kyr-admin reset-totp <kullanıcı>                            # iki adımlı doğrulamayı kapatma
cd /opt/kyr-analyzer
sudo make ch Q="SELECT count() FROM logs"                        # ClickHouse sorgusu (Q boşsa etkileşimli)
sudo make backup                                                 # yedek al (bkz. docs/backup.md)
sudo make update                                                 # elle güncelleme (panelden de yapılır)
sudo make rollback                                               # önceki sürüme dön
```

Güvenlik duvarının syslog'u bu sunucuya göndermesi için: [docs/fortigate-setup.md](fortigate-setup.md) ya da [docs/paloalto-setup.md](paloalto-setup.md). UFW kullanıyorsanız yukarıdaki portları açın (`sudo ufw allow 80/tcp`, `514/udp`, `514/tcp`, `601/tcp`; TLS'te `443/tcp`); artık Docker olmadığından UFW kuralları syslog portlarını da gerçekten süzer.

Marka her satırın biçiminden algılanır (`internal/parser/panos.go`). Palo Alto satırları okunurken FortiGate terimlerine çevrilir; sorgular, özet tablolar, raporlar ve anomali kuralları iki markada ortaktır. Marka `devices.vendor` sütununda durur.

### Docker kurulumundan geçiş

Eski Docker Compose kurulumundan (veri `/opt/kyr-analyzer/data/`) geçiş; veri korunur, geçiş boyunca log toplama durur (UDP logları kaybolur, TCP reliable gönderenler cihazda biriktirir):

1. Yedek alın (`make backup`) ve `.env`'i güvenli bir yere kopyalayın.
2. Eski yığını durdurun: `cd /opt/kyr-analyzer && docker compose down` (`-v` kullanmayın). Artık gerekmeyen conntrack zamanlayıcısını kaldırın: `sudo systemctl disable --now kyr-conntrack-fix.timer && sudo rm /etc/systemd/system/kyr-conntrack-fix.{service,timer}`.
3. Depoyu yeni sürüme getirin (`git pull --ff-only`; depo `/opt/kyr-analyzer` olarak kalabilir) ve betiği **depodaki kopyasıyla** çalıştırın: `sudo bash /opt/kyr-analyzer/install.sh --new-token`. Eski Docker kurulumunun klonu SSH ile bağlıysa (`git@github-kyr:...`) `--new-token` klonu https + token erişimine çevirir ve tokenı sorar; deploy key gerekmez. (Token istemeden SSH ile sürdürmek için `--new-token` vermeyin; o zaman root'un `/root/.ssh` altında bir deploy key'i olmalıdır, betik üretip eklemenizi ister.) Betik `/opt/kyr-analyzer/.env` dosyasını görürse `CLICKHOUSE_PASSWORD`, yönetici hash'i ve TLS ayarlarını `/etc/kyr-analyzer/kyr.env`'e taşır (aynı ClickHouse parolası). Kurulum boş bir `kyr` veritabanıyla açılır.
4. Veriyi taşıyın (servisler dururken):

   ```bash
   sudo systemctl stop kyr-collector kyr-api clickhouse-server
   sudo rsync -a --delete /opt/kyr-analyzer/data/clickhouse/ /var/lib/clickhouse/
   sudo chown -R clickhouse:clickhouse /var/lib/clickhouse
   sudo rsync -a /opt/kyr-analyzer/data/spool/  /var/lib/kyr-analyzer/spool/
   sudo rsync -a /opt/kyr-analyzer/data/geoip/  /var/lib/kyr-analyzer/geoip/
   sudo rsync -a /opt/kyr-analyzer/data/alerts/ /var/lib/kyr-analyzer/alerts/
   sudo rsync -a /opt/kyr-analyzer/data/agent/exports/ /var/lib/kyr-analyzer/agent/exports/
   sudo chown -R kyr:kyr /var/lib/kyr-analyzer/spool /var/lib/kyr-analyzer/geoip /var/lib/kyr-analyzer/alerts
   sudo systemctl start clickhouse-server kyr-analyzer.target
   ```

   ClickHouse kullanıcıları XML'de (`users.d/kyr.xml`) tanımlı olduğundan veri dizini kopyası parolaları değiştirmez; `kyr.env`'deki parola eski `.env` ile aynıdır.
5. Doğrulayın (`make ps`, panelde son loglar) ve gerekirse Docker'ı kaldırın: `sudo apt-get purge docker-ce docker-ce-cli containerd.io docker-compose-plugin` (eski `data/` dizinini, emin olduktan sonra elle silin).

## Make hedefleri

Üretim (root: `sudo make ...`, `/opt/kyr-analyzer` içinde): `build` (HEAD'i derler), `install-release` (derle + etkinleştir + sağlık; başarısızsa önceki sürüme döner; `kyr.env`'de TLS/port değişince de çalıştırın), `update` (`git pull --ff-only` + `install-release`), `rollback`, `release-status`, `up` / `down` / `restart` / `logs` / `ps` (systemd), `ch` (Q boşsa etkileşimli clickhouse-client), `admin-password` (ilk açılış yönetici hash'ini `kyr.env`'e yazar), `backup` / `backups` / `restore` / `archive-prune` (bkz. [docs/backup.md](backup.md)).

Geliştirme: `test` (`go test -race`), `test-integration` (yerel ClickHouse'ta `kyr_test` kullanıcısıyla; `install.sh --dev` gerekir. `TEST_BACKEND=docker` geçici bir Docker ClickHouse'u kullanır), `web-test` / `web-npm` / `web-build` (yerel Node.js), `replay`, `bench-*` (Docker'lı test ClickHouse'u, yalnız geliştirme).

## API

Servisler: `kyr-api` (`127.0.0.1:8080`, dışarı açık değil) ve Caddy (`WEB_PORT`, varsayılan `80`; TLS modlarında 80/443). Caddy `/api/*` isteklerini `kyr-api`'ye iletir, diğer yolları etkin sürümün derlenmiş React SPA'sından (`/usr/local/lib/kyr-analyzer/current/web`) sunar. Zaman damgaları unix milisaniyedir; hata gövdesi `{"error":"..."}`.

| Yol | Açıklama |
|---|---|
| `GET /api/health` | Sağlık (oturumsuz); migration'lar bitene dek `503` |
| `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/me` | Oturum (çerez `kyr_session`) |
| `GET /api/stats/summary`, `/api/stats/timeseries`, `/api/stats/top` | Genel bakış istatistikleri |
| `GET /api/threats/top` | Tehdit top-N. Tehdit = `type='utm'`, izin verilen web, DNS ve uygulama kayıtları (sıradan gezinti) hariç |
| `GET /api/threats/countries` | Saldırı ve engellenen bağlantıların GeoIP ülkeleri: `{"data":{"src":[{"cc","events","blocked"}],"dst":[…]}}`; iç adresler sayılmaz |
| `GET /api/threats/users` | En çok tehdit kaydı olan kullanıcılar (adı yoksa iç adres): `events`, `blocked`, `passed`, `severe`, en sık `signature` |
| `GET /api/web/people` | Aralıkta kaydı olan kullanıcı ve cihazlar (en çok 500); rapordaki kullanıcı seçicisi kullanır |
| `GET /api/web/overview` | Web kullanımı: siteler, kullanıcılar, kategoriler, zaman serisi. Parametreler: `kind=web\|dns\|app` (boşsa dolu olan seçilir), `who`, `site`, `cat`, `blocked=1` |
| `GET /api/web/bytes` | Site başına yaklaşık trafik (en çok 24 saat); ham loglardan hesaplandığı için ayrı istenir, aynı filtreler |
| `GET /api/web/urls` | En çok açılan tam adresler (en çok 31 gün, `?` sonrası atılır); aynı filtreler |
| `GET /api/bans` | Etkin ve biten engeller, karar bekleyen adresler, kurallar, listelerin son okunuşu |
| `GET /api/ban-effects` | Etkin engellerin etkisi: engel kimliğine göre `blocked`, `passed`, son 24 saatte geçen `recent` ve o sürede geçiren cihazlar (`devids`) |
| `POST /api/bans` | `{"ips":[…],"hours":24,"note":"…"}` elle engeller (`0` kalıcı); korunan adreste `409`. Yalnız `yonetici` |
| `DELETE /api/bans/{id}` | Engeli kaldırır. Yalnız `yonetici` |
| `PUT /api/ban-settings`, `POST /api/ban-settings/token` | Engelleme kuralları; FortiGate liste parolasını üretir (bir kez gösterilir). Yalnız `yonetici` |
| `GET /api/feed/{public,local,domains}.txt` | FortiGate harici besleme listesi (düz metin, HTTP Basic, kullanıcı `fortigate`). Hata olursa boş liste değil 5xx döner |
| `GET/PUT /api/directory`, `POST /api/directory/test`, `POST /api/directory/sync` | AD ve DNS ayarı, bağlantı denemesi, eşitleme. Parola hiçbir yanıtta dönmez. Yalnız `yonetici` |
| `GET /api/logs`, `GET /api/logs/{id}` | Log arama (keyset sayfalama) ve satır detayı. DB-IP sütunları (`src_cc` vb.) veya filtreleri kullanılırken IP sözlükleri hazır değilse `503` ("IP veritabanı hazır değil"); aynı filtreleri kabul eden tüm uç noktalar (istatistik, tehdit, log) için geçerlidir |
| `GET /api/logs/counts` | Son 24 saatte `type`/`subtype` başına kayıt sayıları (`[{"type","subtype","count"}]`); yanıt 60 sn önbelleğe alınır, sekme rozetlerini besler. Herkes |
| `GET /api/ip/{ip}` | IP bilgi kartı verisi: kapsam (`public`/`private`/`reserved`), ülke, ASN ve kurum, şehir/bölge, FortiGate ülkesi, bizde görülme, en çok portlar ve karşı IP'ler, tehdit sayısı, `geo.loaded`/`geo.version`. Geçersiz IP için `400` ("Geçersiz IP adresi"). Herkes |
| `GET /api/devices`, `GET /api/system` | Cihazlar ve sistem durumu |
| `GET /api/logs/count` | `/api/logs` ile aynı filtre parametreleriyle toplam satır sayısı: `{"data":{"total":N}}`; ClickHouse 5 sn sınırını aşarsa `total` = `null`. Herkes |
| `GET /api/storage` | Depolama özeti (her rol): `groups` (logs, rollups, geo, archive, system, other bayt), `logs`, `rate` (son 7 tam gün), `disk`, `estimate` (veri < 1 gün ise `null`), `archive_failures_24h` (son 24 saatte janitor arşiv hatası sayısı) |
| `GET /api/vpn/sessions` | VPN oturumları (en çok 1000, açık olanlar önce): kullanıcı, uzak adres ve ülke, iç IP, süre, veri; kullanıcısı boş olan satır siteler arası tüneldir. `tunnel-up/down/stats` olaylarından kurulur; kapanış kaydı hiç gelmeyen oturum `unknown` olur |
| `GET /api/vpn/fails` | Başarısız VPN girişleri: toplam, zaman serisi, kullanıcı adına, adrese ve ülkeye göre (en çok 50'şer) |
| `GET /api/accounts` | VPN'e ya da güvenlik duvarının yönetimine giren hesaplar, giriş ve hatalı giriş sayıları, ülkeler, risk puanı ve açık bulgular (`days`: 7, 30 ya da 90; `devid`) |
| `GET /api/accounts/logins` | Tek hesabın (`user`) saatlik girişleri (en çok 200, yeniden eskiye) ve yerel saate göre giriş yapılan gün sayıları (`hours`) |
| `GET /api/posture` | Güvenlik puanı: düzey, alanların ve nedenlerin düşürdüğü puan, güvenlik duvarı başına puan, günlük geçmiş (`days`: 30 ya da 90; `devid`) |
| `GET /api/uploads` | Yerel ağdan internete gönderilen veri: toplam, günlük, gönderim yolu, cihazlar ve hedef kurumlar (en çok 500'er), önceki eşit dönemle (`days`: 7, 30 ya da 90; `devid`) |
| `GET /api/uploads/detail` | Tek cihazın (`ip`) günlük gönderimi ve hedefleri (en çok 50) |
| `GET /api/uploads/files` | Dışarıya gönderilen ya da engellenen dosyaların DLP, dosya filtresi ve uygulama kontrolü kayıtları (en çok 500, yeniden eskiye; isteğe bağlı `ip`) |
| `GET /api/attackers` | İnternetten saldıran adresler (en çok 3000, en tehlikeli önce): yöntem (`exploit`, `password`, `scan`, `probe`), ulaştığı yer (`login`, `passed`, `service` ya da boş), denenen port, hesap ve imzalar, engel ve tehdit listesi durumu (`days`: 7, 30 ya da 90; `devid`). `total` ve `counts` listelenmeyenler dahil sayılar, `more` bundan da çok olduğu, `skipped` bilerek listelenmeyenlerdir |
| `GET /api/risk/hosts` | İç cihazlar, risk puanına göre (en çok 1000): puanın nedenleri (`reasons`: `incident`, `anomaly`, `exposed`, `threats`), açık olayları, bulguları, internete açık servisleri ve dışarı gönderdiği veri (`days`: 7, 30 ya da 90; `devid`). `total` ve `counts` listelenmeyenler dahildir |
| `GET /api/attackers/detail` | Tek adresin (`ip`) günlük denemeleri, hedefleri (en çok 50), imzaları ve denediği hesaplar |
| `GET /api/exposed` | İnternetten ulaşılabilen servisler (`days`: 7, 30 ya da 90; `devid`) |
| `GET /api/changes` | Güvenlik duvarında yapılan ayar değişiklikleri, yeniden eskiye. Filtre: `user`, `category`, `action`, `path`, `obj`, `q`; sayfalama `before` ve `limit` (en çok 1000) ile. İlk sayfada `totals` ve `users` de gelir |
| `GET /api/policies` | Loglarda görülen güvenlik duvarı kuralları, bulgusu (`unused`, `broad`, `low` ya da boş) ve son `days` (30, 60, 90, 180, 365) günlük kullanımıyla; `devices` cihaz başına kaç günlük kayıt olduğunu verir |
| `POST /api/policies/mark` | Bir bulguyu incelendi diye işaretler ya da işareti kaldırır (`devid`, `vd`, `key`, `finding`, `done`). `yonetici` |
| `GET /api/device-health` | Cihaz sağlığı: seçilen aralıkta cihaz başına log akışı, sessiz dönemler (en az 10 dk; 7 günden uzun aralıkta 1 saat) ve hata düzeyindeki sistem olayı sayısı |
| `GET /api/device-perf` | Cihaz başına işlemci, bellek, oturum ve son açılış zamanı. FortiGate `perf-stats` kayıtlarından okunur; Palo Alto bu bilgiyi syslog ile göndermez |
| `GET /api/coverage` | Son 7 günde cihaz başına gelen log türleri (`traffic`, `denied`, `threat`, `web`, `dns`, `vpn`, `system`): kayıt sayısı ve son saat. Cihaz sağlığı sayfasındaki "Tespit kapsamı" ve Güvenlik durumu uyarısı bundan beslenir |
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
| `GET /api/backups` | `/var/lib/kyr-analyzer/agent/exports/` altındaki yedekler. Yalnız `yonetici` |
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
| `GET /api/anomalies` | Seçili aralıkla kesişen anomaliler, 0-100 risk puanı ve motorun durumu (`{"data":{"items","risk","enabled","last_scan","failed"}}`, en çok 500 kayıt). Herkes |
| `GET /api/anomalies/quality` | Her tespit kuralının son 30 gündeki karnesi: kayıt, etkin, yanlış alarm, kullanıcının kapattığı ve kendiliğinden kapanan sayısı, en çok kayıt açan konu, istisna sayısı ve son 7 günün günlük yeni kayıt sayısı (`daily`, ilki son 24 saat) ve `verdict` (`noisy`, `busy`, `calmed`, `review`, `useful`, `off`, `quiet`). Yalnız `devid` süzgeci uygulanır. Herkes |
| `GET /api/anomalies/suggestions` | Normal işini yaptığı anlaşılan sunucular ve 30 günde en az iki kez yanlış alarm sayılan aynı uyarılar (`role=repeat`) için istisna önerileri. Yalnız `yonetici` |
| `POST /api/anomalies/scan` | Taramayı şimdi çalıştırır; `204`, tarama sürüyorsa `409`. Yalnız `yonetici` |
| `PATCH /api/anomalies/{id}` | `{"status":"open"\|"ack"\|"dismissed"\|"resolved","note":"..."}`; `200`, yoksa `404`. `dismissed` aynı durumu 7 gün susturur. Yalnız `yonetici` |
| `GET /api/incidents` | Kapanmamış olayların tümü ve seçili aralıkla kesişen kapanmış olaylar; `devid` filtresi geçerlidir. Herkes |
| `GET /api/incidents/{id}` | Olay, bulguları (`anomalies`), işlem geçmişi (`history`) ve aynı adresin öbür olayları (`previous`). Herkes |
| `GET /api/incidents/{id}/attacks` | Olaydaki adreslerin saldırıları ile onlara ulaşıp engellenmeyen saldırıların özeti (en çok 50 satır, 7 gün). Herkes |
| `GET /api/incidents/{id}/habits` | Olaydaki iç cihazların (en çok 5) son 7 gündeki davranışı: `role` (`scanner`, `dc`, `dns` ya da boş), yoklanan cihaz sayıları, son gün artış (`surged`), rolün açıkladığı (`covered`) ve açıklamadığı (`open`) bulgu türleri. Herkes |
| `GET /api/incidents/{id}/pdf` | Olayın PDF belgesi, `lang` (`tr`/`en`). Herkes |
| `PATCH /api/incidents/{id}` | `{"status":"new"\|"investigating"\|"closed","resolution":"handled"\|"false_positive","assignee":"...","note":"..."}`; bütün alanlar isteğe bağlı, kapatırken `resolution` zorunlu. Yalnız `yonetici` |
| `GET /api/threats/overview` | Seçili aralığın ve önceki eşit dönemin saldırı toplamları (`current`, `previous`), kaynak → hedef eşleşmeleri (`flows`) ve engellenmeyenler (`passed`). Yalnız IPS, virüs, anomali ve WAF kayıtları. Herkes |
| `GET /api/risk/entities` | Risk puanına göre en çok 50 adres, anomalileri ve saldırı sayılarıyla. Herkes |
| `GET`, `POST /api/security/list`; `DELETE /api/security/list/{id}` | İzleme listesi (`type=watch`) ve istisnalar (`type=exception`); `type=no_suggest` yalnız öneriyi kapatır: `{"type","kind","devid","values":[...],"note"}`. Okuma herkes, yazma yalnız `yonetici` |
| `GET /api/intel` | Tehdit listeleri: açık mı, kayıt sayısı, son güncelleme, hata. Özel listelerin adresi verilmez. Herkes |
| `PUT /api/intel` | `{"enabled":true,"lists":{"tor":true}}`; verilmeyen listeler değişmez. Yalnız `yonetici` |
| `GET /api/intel/matches` | Seçili aralık ve cihazlarda görülen listeli adresler (en çok 200) ve toplamlar; diğer filtreler uygulanmaz. Herkes |
| `GET /api/intel/contacts` | Listeli adreslere bağlanan iç cihazlar (en çok 200), servis ve oturum sayısı; en çok son 7 gün (`clipped`). Herkes |
| `POST /api/intel/update` | Listeleri şimdi yeniler, son bir saatte denenenleri atlar; `202`, sürüyorsa `409`. Yalnız `yonetici` |
| `POST /api/intel/lists`; `DELETE /api/intel/lists/{id}` | Özel liste ekler (`{"name","url"}`) ya da kaldırır; `204`. Yalnız `yonetici` |
| `GET /api/reports/pdf` | Filtreye uyan loglardan PDF raporu. Log filtrelerine ek olarak `sections` (`summary,posture,advice,trend,heatmap,breakdown,devices,talkers,apps,web,urls,users,threats,ports,hosts,exposed,accounts,uploads,anomalies,bans,admin,logs`; `who` varsa ayrıca `profile`), `rows` (1-1000), `lang` (`tr`/`en`), `title` (en çok 80 karakter), `download=1`. Aynı anda en çok 2 rapor, fazlasına `429`. Herkes |
| `GET`, `POST /api/reports/schedules`; `PUT`, `DELETE /api/reports/schedules/{id}` | Zamanlanmış raporlar (en çok 10): `{"name","every":"daily"\|"weekly"\|"monthly","hour","weekday","day","query","to","enabled"}`. Yalnız `yonetici` |
| `POST /api/reports/schedules/{id}/send` | Raporu şimdi e-postayla gönderir; `204`, e-posta ayarsızsa `400`, posta sunucusu reddederse `502`. Yalnız `yonetici` |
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
| `limit` | `logs`: 1-500 (varsayılan 100); `stats/top`, `threats/top`: 1-100, `dim=devid` için 1-1000 (varsayılan 10) | Satır sayısı |
| `columns` | `logs` | Virgülle ayrılmış sütun listesi; boşsa varsayılan sütunlar. DB-IP sanal sütunları: `src_cc`, `dst_cc`, `src_asn`, `dst_asn`, `src_org`, `dst_org` (`*_org` yalnız sütundur, filtre değildir) |
| `cursor` | `logs` | Sayfalama imleci: önceki yanıttaki `next` değeri (son satırın id'si); sonuç `limit`'ten azsa `next` boştur |
| `dim` | `stats/top`: `srcip dstip app appcat srccountry dstcountry action type subtype devid vd` ve yalnız ham loglardan `service`; `threats/top`: `signature srcip dstip severity subtype` | Gruplama boyutu |
| `metric` | `stats/top` | `logs` (varsayılan), `sessions`, `bytes` |
| `group` | `stats/timeseries` | Seriyi böler: `action`, `type` veya `devid` (boşsa tek seri) |

`stats/timeseries` adımı (`meta.step`, ms) istemciden alınmaz; sunucu aralığa göre en çok 360 nokta verecek en küçük adımı seçer (10 sn, 1 dk, 5 dk, 15 dk, 1 sa, 6 sa, 24 sa; kaynağın alt sınırı uygulanır). 360 günü aşan aralıklarda 24 sa adımı geçerli olur ve nokta sayısı 731'e kadar çıkabilir. Zaman aşımında `504` ("sorgu zaman aşımına uğradı") döner; bellek sınırı aşılırsa `504` ("sorgu çok büyük, aralığı daraltın"). Zaman aşımı `KYR_QUERY_TIMEOUT` ile ayarlanır (varsayılan 15 sn, üst sınır 55 sn altında olmalı).

Health ve login dışındaki her uç nokta oturum ister (yoksa `401`). İki rol vardır: `yonetici` her şeyi yapar; `izleyici` yalnız okuma uçlarını kullanır (istatistik, log, cihaz listesi, ayarları ve güncelleme durumunu görme, kendi parolasını değiştirme). Tabloda "Yalnız `yonetici`" yazan uçlar `izleyici` için `403` döner; yedek indirme de buna dahildir (yedek tüm veriyi içerir).

**`meta.source`**: yanıtın hangi tablodan okunduğunu gösterir: `raw` (ham `logs`), `1m` (`events_1m`), `1h` (saatlik özet tabloları), `1d` (günlük IP özeti `ips_1d`, yalnızca top srcip/dstip). Rollup kaynaklarında aralık kova sınırlarına hizalanır; `meta.from`/`meta.to` fiilen sorgulanan aralıktır. Top-N bunun dışındadır: yarım kalan kenar kovaları alt kaynaktan (saat için ham `logs`, gün için `ips_1h`) okunur, böylece sayılar istenen aralığa aittir ve toplam trafiği aşmaz.

**Kaynak eşikleri**: seri/özet için aralık ≤ 1 sa ham, ≤ 7 gün ve `from` son 90 gün içindeyse `1m`, aksi halde `1h`; top-N/tehdit için aralık ≤ 2 sa ham, aksi halde `1h`. Top srcip/dstip için: ≤ 2 sa ham, ≤ 7 gün `ips_1h` (`1h`), daha uzunu `ips_1d` (`1d`, UTC gün hizalı). Rollup'ta olmayan bir filtre (alan filtresi, serbest arama `q`, tabloda olmayan `type`) varsa her zaman ham tablo.

**Kimlik doğrulama kurulumu**:

```
sudo make admin-password   # parolayı sorar; KYR_ADMIN_PASSWORD_HASH'i /etc/kyr-analyzer/kyr.env'e tek tırnaklı yazar
sudo make restart
```

`install.sh` bunu kurulumda kendisi yapar (parolayı sorar ya da rastgele üretip bir kez gösterir). `kyr.env`'de hash tek tırnak içinde olmalıdır (`$` yorumlanmasın; systemd `EnvironmentFile` tek tırnağı kaldırır). Kullanıcı adı `KYR_ADMIN_USER` (varsayılan `admin`). `kyr.env` yöneticisi yalnızca ilk açılışta, kullanıcı tablosunda silinmemiş kullanıcı yokken oluşturulur; sonrasında kullanıcılar panelden yönetilir ve `kyr.env`'deki kullanıcı adı ve parola yeni kullanıcı oluşturmaz. Ancak `KYR_ADMIN_PASSWORD_HASH` her açılışta geçerli bir bcrypt hash'i olarak tanımlı kalmalıdır (boşsa ya da bcrypt değilse `api` başlamaz; `reset-password` komutu da buna ihtiyaç duyar), bu yüzden silmeyin (bkz. [Kullanıcılar ve roller](#kullanıcılar-ve-roller)). Oturumlar bellektedir: `api` yeniden başlarsa yeniden giriş gerekir. İsteğe bağlı: `KYR_SESSION_TTL`, `KYR_COOKIE_SECURE`, `KYR_QUERY_TIMEOUT`. `KYR_COOKIE_SECURE` verilmezse `KYR_TLS_MODE` `internal` veya `acme` iken `true`, `off` iken `false` sayılır.

```
curl -c cookies -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<parola>"}' http://127.0.0.1/api/auth/login   # 204
curl -b cookies "http://127.0.0.1/api/stats/summary?from=$(( ($(date +%s) - 86400) * 1000 ))"
```

Migration'ları `collector` uygular; `api` bunlar bitene dek bekler ve `/api/health` `503` döner.

## Panel

`web` servisi arayüzü sunar (oturum açılır, her sayfada zaman aralığı seçilir) ve sayfalar sol menüde konularına göre gruplanır:

- **Dil / Language:** arayüz Türkçe ve İngilizce kullanılabilir. Üst çubuktaki ve giriş sayfasındaki `TR | EN` düğmesiyle değiştirilir; seçim tarayıcıda saklanır. Sunucunun Türkçe hata mesajları İngilizce arayüzde çevrilerek gösterilir. Yeni sunucu metinleri İngilizce yazılır.
- **Sol menü:** altı açılır-kapanır grup vardır: **Genel** (Genel bakış, Özel panel, Raporlar), **Tehditler** (Olaylar, Anomaliler, Güvenlik olayları, Saldırganlar, Engelleme), **Risk** (Güvenlik durumu, Riskli iç cihazlar, Dışa açık servisler, Veri sızıntısı, Hesap güvenliği), **Trafik** (Loglar, Web kullanımı, VPN, IP sorgula), **Güvenlik duvarı** (Cihazlar, Cihaz sağlığı, Politika temizliği, Değişiklik geçmişi) ve **Yönetim** (Ayarlar, Güncelleme). İlk ikisi ile bulunulan sayfanın grubu açık gelir, seçim tarayıcıda saklanır. Menü yalnız ikonlara daraltılabilir; 900 px'den dar ekranda ☰ düğmesiyle açılır. İkonlar [Lucide](https://lucide.dev) (ISC lisansı) setindendir.


- **Genel Bakış**: varsayılan olarak özet sayıları, zaman serisi ve en çok kullanılan IP/uygulama/ülke listeleri; her kullanıcı widget'larla kendi düzenini kurabilir (bkz. [Genel Bakış](#genel-bakış)).
- **Loglar**: sekmeler (bkz. [Log sekmeleri](#log-sekmeleri)), filtre, serbest arama ve sütun seçimi ile ham loglar, satır detayı, imleçli sayfalama. Üst çubuktaki "IP sorgula" kutusu ve tablolardaki IP'ler IP bilgi kartını açar (bkz. [IP bilgisi](#ip-bilgisi)).
- **Tehditler**: `type='utm'` kayıtlarından (izin verilen web, DNS ve uygulama kayıtları hariç) imza, kaynak/hedef IP ve önem derecesine göre top-N.
- **Web kullanımı**: en çok gidilen siteler ve adresler, kullanıcı bazında ziyaret ve trafik (bkz. [Web kullanımı](#web-kullanımı)).
- **Engelleme**: FortiGate'in okuduğu engel listeleri, süreli ve kademeli engel (bkz. [Engelleme](#engelleme)).
- **Cihazlar**: FortiGate listesi, son log zamanı, aktarım türü (TCP/UDP) ve durum; cihaz ekleme/düzenleme/engelleme/silme, kabul modu ve kayıtsız göndericiler (bkz. [Cihazlar](#cihazlar)).
- **Güncelleme**: kurulu ve son sürüm, yeni commit listesi, "Denetle" ve "Güncelle" düğmeleri, son işlemler (bkz. [Güncelleme](#güncelleme-panelden)).
- **Ayarlar**: saklama süreleri, disk üst sınırı, profil, sıkıştırma, ham mesaj saklama, filtre kuralları ve cihaz kabul modu; collector sağlık sayaçları (alınan/yazılan/spool/düşen/filtrelenen/reddedilen) ve disk durumu. Değişiklikler `PUT /api/settings` ile uygulanır. `yonetici` için ayrıca "IP veritabanı" bölümü (bkz. [IP veritabanı](#ip-veritabanı)) ve **Kullanıcılar** ile **Yedekler** sekmeleri vardır. Sağ üst menüde herkes için "Parolamı değiştir" bulunur.

`izleyici` rolü yazma düğmelerini görmez; asıl denetim API'dedir.

**UDP uyarısı**: UDP ile log gönderen bir cihaz varsa Cihazlar ve Genel Bakış sayfalarında uyarı gösterilir (UDP'de teslim onayı yoktur, kayıp tespit edilemez); TCP'ye geçilmesi önerilir.

## Arayüz tasarımı

Arayüz, güvenlik ürünlerinden (Elastic Security / Kibana Discover, Wazuh, FortiView, CrowdStrike Falcon) alınan desenlerle koyu tema ağırlıklı tasarlanmıştır. Tüm sayfalarda aynı düzen kullanılır: başlık ve tek satırlık canlı özet, istatistik kartları, araç çubuğu kartı, tablo kartı ve alt bilgi.

- **Kısa yazı:** sayfa ve kart açıklamalarının yalnız ilk cümlesi görünür, kalanı ⓘ düğmesiyle açılır (`components/ui/info-text.tsx`). Uyarının ne yapılacağını anlatan uzun metni de açılır satırdadır.
- **Gösterge kartları:** renkli simge durumu (iyi, dikkat, kötü) söyler; karta tıklamak listeyi o duruma süzer. Liste sayfalarında dağılımı gösteren renkli şerit bulunur (`components/ui/viz/Distribution.tsx`).
- **Önem derecesi ölçeği:** kritik, yüksek, orta, düşük ve bilgi. Her yerde aynı renkle gösterilir, rozette nokta ve yazı da bulunur, yani renk tek işaret değildir.
- **Loglar:** kategori kartları (sayı, değişim, sparkline), fareyle aralık seçilen histogram ve sol alan paneli. Alan panelinde bir değere tıklamak filtreye ekler, Alt+tık hariç tutar. Detay paneli yandan açılır (Tablo / JSON). Sayfalama Önceki/Sonraki ve sayfa numarasıyla yapılır, sayfa başına 25/50/100 satır gösterilir. Toplam yalnızca son 24 saatte ve filtresizken gösterilir. "Dışa Aktar" mevcut filtreyle en çok 10.000 satırı CSV indirir ve iptal edilebilir.
- **Tehditler:** saldırı özeti (önceki döneme göre değişim), engellenmeyen saldırılar, kaynak → hedef eşleşmeleri, önem derecesi kartları, kaynak ve hedef ülke haritası (GeoIP; dış kaynak yoksa hedef ülkeler gösterilir, ülkeye tıklamak loglara gider), önem derecesine göre zaman çizelgesi (en çok 7 gün; daha uzun aralıkta aksiyon kırılımı) en çok tehdit kaydı olan kullanıcılar (kullanıcı adı loglarda yoksa cihaz adı ya da adresi) ve sıralı listeler.
- **Cihazlar:** durum özeti ve her cihaz için 24 saatlik etkinlik şeridi.
- **Kütüphaneler:** Tailwind v4 (preflight yok), Radix, Recharts, TanStack Table/Virtual, d3-geo + topojson + world-atlas (harita), react-day-picker, cmdk, sonner, Lucide. ECharts kaldırılmıştır.

API notu: `GET /api/stats/timeseries?group=severity`, `type` parametresi ister, en çok 7 günlük aralıkla çalışır ve ham loglardan okur. Bu koşullar sağlanmazsa `400` döner.

## Dashboard

Ana sayfa (`/`) koyu tema ağırlıklı bir izleme panosudur:

- **Bugün ne yapmalıyım?** Sayfanın başındaki iş listesi. Sırasıyla: açık yüksek ve kritik olaylar, engellenmesi onay bekleyen iç cihazlar, güvenlik duvarına bağlı olmayan engel listesi ya da trafiği hâlâ geçen engeller, log göndermeyen cihazlar, olayı olmayan yüksek riskli cihazlar ve yüksek riskli açık servisler. İlk 5 iş görünür. Yönetici iç cihazı aynı satırdan engelleyebilir. Liste tarayıcıda, öbür sayfaların API yanıtlarından derlenir (`web/src/features/today`).
- **Özet kartlar:** toplam log (önceki eşit döneme göre değişimle), engellenen, tehdit ve aktif cihaz. Hepsi üst çubuktaki zaman aralığını izler.
- **Trafik grafiği:** izin verilen, engellenen (`deny`, `block`, `blocked`, `drop`, `dropped`, `reset`, `reject`) ve tehdit (`threats=1`) serileri. Grafiğin kendi `24s / 7g / 30g` seçimi vardır ve adreste `?chart=` olarak saklanır.
- **Canlı uyarı akışı:** önce etkin uyarılar, sonra son 50 olay (`GET /api/alerts/feed`). Akış 30 saniyede bir yenilenir. Kanal ayarlı olmasa da uyarılar akışta görünür. Olaylar bellekte tutulur, API yeniden başlarsa akış boşalır.
- **Cihaz tablosu:** arama, durum filtresi, sıralama, sayfalama ve satır seçimi vardır. Satır menüsünde detay, loglar ve engelle/engeli kaldır bulunur; engelleme yalnız yöneticiye açıktır. Engelleme onay ister, satır hemen güncellenir, hata olursa geri alınır ve bildirimde 5 saniye "Geri al" çıkar. Tabloda ↑/↓ ile gezinilir, Enter detay çekmecesini açar, Esc kapatır.

Üst çubukta konum (grup › sayfa), **⌘K / Ctrl+K** komut paleti ve etkin uyarı sayısını gösteren zil bulunur. Komut paletinden sayfaya gidilir, IP sorgulanır, cihaza atlanır, tema ya da dil değiştirilir. Faz 9'un kişiselleştirilebilir widget panosu **Özel panel** (`/panel`) adresindedir; kayıtlı düzenler aynen çalışır.

## Genel Bakış

Genel Bakış sayfası widget'lardan oluşur. Düzen kullanıcıya özeldir ve sunucuda saklanır (`user_prefs` tablosu, anahtar `overview`); bu yüzden hangi tarayıcıdan girilirse girilsin aynı düzen gelir. Kayıtlı düzeni olmayan kullanıcıda varsayılan düzen görünür; bu düzen eski sayfayla aynıdır: Özet kartları, Olay grafiği, "Kaynak IP (trafik)", "Hedef IP (trafik)", "Uygulama" ve "Hedef ülke" listeleri ile Aksiyon dağılımı.

Widget kataloğu (17 tür; ekleme penceresinde konuya göre gruplanır):

| Widget | Ayarlanabilir seçenekler |
|---|---|
| Özet kartları | yok |
| Olay grafiği | görünüm ve seriler grafiğin üstünden seçilir |
| En çok listesi | boyut (`srcip`, `dstip`, `app`, `appcat`, `srccountry`, `dstcountry`, `action`, `type`, `subtype`, `devid`, `vd`), ölçü (`logs`, `sessions`, `bytes`), adet (5/10/20) |
| Aksiyon dağılımı | yok |
| Tehditler | boyut (`signature`, `srcip`, `dstip`, `severity`, `subtype`), adet (5/10/20) |
| Web kullanımı | siteler, kullanıcılar ya da kategoriler; adet (5/10/20) |
| Tehdit üreten kullanıcılar, Açık anomaliler, Riskli adresler, Etkin engeller | adet (5/10/20) |
| Saldırı özeti, Tehdit haritası, Tehdit zaman çizelgesi | yok |
| Log kategorileri | yok |
| Cihazlar | yok |
| Sistem durumu | yok |
| Son loglar | adet (10/20) |

**Olay grafiği:** varsayılan görünüm sonuçtur (izin verilen, engellenen, sistem olayları). Üstteki seçiciyle eylem, log türü ya da cihaza göre bakılabilir; bu görünümlerde en çok görülen 5 öğe açıktır, kalanı "Diğer" olarak toplanır. Öğeler düğmelerinden açılıp kapatılır; seçim tarayıcıda saklanır.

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
| Anomali | Yüksek ya da kritik önemde bir anomali açık | açık |
| Güvenlik olayı | Seçilen önemde (ya da üstünde) bir olay açıldı, ağırlaştı ya da yeniden açıldı | açık, yüksek ve üstü |

Mesajlar `🔴 FIRING` ve `🟢 RESOLVED` biçimindedir (Türkçede `🔴 UYARI` ve `🟢 DÜZELDİ`). Dil **Mesajlar** kutusundan seçilir (`lang`: `tr` ya da `en`, varsayılan `en`). Aynı uyarı 60 dakika içinde yeniden gönderilmez; düzeldikten sonraki 60 dakikada yeniden tetiklenirse de gönderilmez. Durum bellekte tutulur, API yeniden başlarsa etkin bir uyarı bir kez daha gelebilir.

**Olay bildirimleri** (`internal/alerts/incidents.go`) diğer kurallardan ayrı çalışır:

- Her olay bir kez bildirilir; saatlik yineleme ve "düzeldi" mesajı yoktur. Önemi son bildirilenden yükselirse "ağırlaştı", kapandıktan sonra ağırlaşırsa "yeniden açıldı" mesajı gider. Gönderilemeyen mesaj sonraki dakikada yeniden denenir.
- Bildirilenler `alerts/notified.json` dosyasında durur, yeniden başlatma mesajı yinelemez. Dosya ilk kez oluşurken ve kural kapalıyken var olan olaylar yalnız işaretlenir; eski olaylar topluca gönderilmez.
- Tek denetimde 3'ten çok olay varsa tek mesajda listelenir (en çok 10 satır).
- Bildirim eşiğini geçen açık bir olaya giren anomali, Anomali kuralından ayrıca gönderilmez.
- Aynı dış adresin birkaç cihazdaki aynı anomalisi tek uyarıdır; mesajda cihazlar sıralanır. İç adresler her cihazda ayrı kalır.
- Mesajda olayın türü, konusu, bulguları, etkilenenler, cihazlar ve başlangıç yazar. **Panel adresi** (`panel_url`) doluysa olayın bağlantısı da eklenir.
- Uyarı akışında ve zilde "yeni" durumdaki olaylar etkin sayılır; biri incelemeye alınca ya da olay kapanınca satır düşer.

Ayarlar **Ayarlar > Uyarılar** sekmesindedir (yalnız yönetici). Her kanalda "Test mesajı gönder" düğmesi vardır; önce kaydedin.

- **Telegram:** BotFather'da `/newbot` ile bot oluşturun ve anahtarı alın. Bota bir mesaj yazın, `https://api.telegram.org/bot<anahtar>/getUpdates` yanıtındaki `chat.id` değeri sohbet numarasıdır. Grup için botu gruba ekleyin; grup numarası eksiyle başlar.
- **E-posta (Gmail):** sunucu `smtp.gmail.com`, port 587 + STARTTLS (ya da 465 + TLS). Parola alanına Google hesabında oluşturulan **uygulama şifresi** yazılır, normal parola çalışmaz.

Ayarlar ve gizli bilgiler `/var/lib/kyr-analyzer/alerts/config.json` dosyasında durur (`KYR_ALERTS_DIR`). Dosyanın izni 0600, dizinin sahibi `kyr` ve izni 0700'dür. `install.sh` ve host ajanı dizini kendisi hazırlar; elle: `sudo install -d -o kyr -g kyr -m 0700 /var/lib/kyr-analyzer/alerts`. Dizin yazılamazsa API günlüğe `alerts dir not writable` yazar ve kaydetme `503` döner. Dosya `make backup` yedeğine **girmez**; yeni sunucuda uyarıları yeniden ayarlayın.

## Anomaliler

API süreci logları 5 dakikada bir tarar (`backend/internal/anomaly`) ve bulguları `anomalies` tablosunda 180 gün saklar. Saatlik log, engelleme ve tehdit sayıları cihazın kendi geçmişiyle (medyan ve MAD) karşılaştırılır. Ayrıca internete olağan dışı veri gönderimi (iç ağdaki yedekleme ve kopyalama sayılmaz), port ve ağ taraması, kaba kuvvet (brute force), yeni adresten yönetici girişi, ilk kez görülen ülke ya da tehdit ve yüksek CPU/bellek kullanımı aranır. Geçmişe dayanan denetimler yeterli geçmiş birikene kadar bulgu üretmez. İlk açılışta son 72 saat taranır.

**Önem düzeyi** tek ölçüye değil, kanıtların birleşmesine bakar:

- **Saatlik artışlar** hem aynı saatlerin ortancasını hem de en yoğun %10'luk dilimi belirgin aşmalıdır; her iş günü aynı saatte gelen yoğunluk bulgu üretmez. Log artışı en çok orta, engelleme ve tehdit artışı en çok yüksek olur.
- **İnternetten tarama** hiçbir porttan yanıt alamadıysa düşük, açık port bulduysa orta önemdedir. Engelli adresin durdurulan taraması bildirilmez.
- **İlk kez görülen imza** engellendiyse orta, geçtiyse imzanın kendi önemindedir (yüksek ya da kritik).
- **Veri çıkışı** ağdaki birçok cihazın da kullandığı bir kuruma gidiyorsa düşüktür.
- **Kaba kuvvet** sonrası başarılı giriş kritiktir; adres daha önce de başarıyla giriş yaptıysa ortadır.
- **Her gün aynı işi yapan** envanter sunucusu ya da etki alanı sunucusunun yanal hareket ve tarama bulguları düşük önemle listelenir. Bağlantı sayısı birden artarsa ya da cihazda başka bir ele geçirilme belirtisi varsa düşürülmez.
- **Yinelenen durum:** orta ve daha düşük bir bulgu kapandıktan sonra 24 saat içinde yeniden başlarsa yeni kayıt açılmaz, aynı kayıt sürer ve kaç kez başladığı yazılır.

Güvenlik denetimleri:

| Tür | Neye bakar? |
|---|---|
| `compromised_host` | İç cihazın botnet/C2 kaydı ya da engellenmeyen virüs |
| `threat_passed` | Yüksek/kritik önemde olup engellenmeyen IPS, virüs, anomali, WAF kaydı |
| `beacon` | Son 3 saatte yeni bir dış adrese düzenli aralıklı bağlantı: ortanca aralık 30 saniye ile 15 dakika arasında, aralıkların %10-%80 dilimi ortancanın %40'ından dar. Arada kaçan bağlantılar ve küçük oynamalar düzeni bozmaz. En çok iki iç cihazın konuştuğu, son 72 saatte ilk kez görülen hedefler sayılır; cihazın en az 4 günlük geçmişi olmalı |
| `lateral_movement` | İç cihazın 22, 23, 135, 139, 445, 3389, 5985, 5986 portlarından çok sayıda iç adrese bağlanması |
| `dns_tunnel` | Tek alan adının altında çok sayıda uzun ve farklı sorgu (FortiGate DNS filtresi logları gerekir) |
| `config_change` | Yönetici, kural, VPN, arayüz ya da log ayarı değişikliği |
| `watchlist_hit` | İzleme listesindeki IP, ağ ya da alan adıyla trafik |
| `intel_contact` | İç cihazın tehdit listesindeki bir adrese ya da alan adına bağlantısı (engellense de). Yalnız saat eşitleme (NTP) ya da ping bulgu sayılmaz; Tehdit istihbaratı sayfasında "düşük risk" olarak görünür |
| `password_spray` | Bir saatte en az 8 adresten (orta duyarlılık; düşük 20, yüksek 5) ve en az 24 denemeyle parola saldırısı. İki biçimi vardır: son 90 günde hiç giriş yapmamış adların denenmesi ya da tek hesabın bu kadar adresten denenmesi. Cihaz başına VPN ve yönetim girişi için birer kayıt açılır (`vpn`, `admin`), 6 saat sessizlikten sonra kapanır. 40 adres ya da 3 gerçek hesap yüksek; en az 3 başka ad denemiş bir adresin sonradan giriş yapması kritiktir |
| `service_brute` | İnternetteki bir adresin, yayındaki bir oturum açma servisine (RDP, SSH, FTP, Telnet, VNC, WinRM, veritabanı) bir saatte açtığı çok sayıda kısa bağlantı. Adres son 30 günün en az 3 gününde de görüldüyse düşük önemdedir |
| `outbreak` | Aynı virüsün ya da yüksek/kritik IPS imzasının 6 saatte en az 3 iç cihazdan çıkması |
| `impossible_travel` | Aynı hesabın, aradaki sürede uçakla da gidilemeyecek (saatte 900 km'den hızlı) ve en az 1000 km uzak iki ülkeden giriş yapması |
| `new_login_country` | Hesabın son 90 günde hiç kullanmadığı ülkeden giriş; hesabın en az 7 günlük geçmişi ve 3 farklı günde girişi olmalı |
| `odd_hour_login` | Hesabın son 90 günde (bir saat öncesi ve sonrası dahil) hiç giriş yapmadığı saatte giriş; en az 10 farklı günde girişi olmalı |
| `new_upload_dest` | Cihazın son 30 günde veri göndermediği bir kuruma bir saatte 100 MB (orta duyarlılık) ve üzeri gönderim. Cihazın en az 3 gün gönderim geçmişi olmalı. En az 5 başka cihazın veri gönderdiği kurum bildirilmez; bulut depolama, dosya aktarımı, eşler arası, VPN ve uzak masaüstü yolları bunun dışındadır |
| `slow_upload` | Güne yayılmış gönderim: günlük toplam 500 MB'ı (orta duyarlılık) ve son 30 günün en yüksek gününün 3 katını geçer, ama yarısından çoğu tek saatte değildir. En az 7 günlük geçmiş gerekir |
| `new_exposure` | Sunucunun ya da güvenlik duvarının son 30 günde görülmeyen bir porttan internete yanıt vermesi; uzak yönetim, dosya paylaşımı ve veritabanı portlarında yüksek, ötekilerde orta önem. Cihazın en az 3 günlük geçmişi olmalı |
| `intel_inbound` | Tehdit listesindeki bir adresten gelip engellenmeyen ve yanıt alan bağlantı (TCP'de 200 bayttan çok); hedef sunucu başına tek kayıt. Yanıtsız kalan tarama paketleri ve ping sayılmaz |

Kayıt en kötü anın ölçüsünü tutar; ayrıntıdaki `peak_at` o anın saati, `now` ve `now_severity` son taramadaki ölçüdür. Kural karnesi (`anomaly/quality.go`) kullanıcının kararlarından çıkar: en az 2 yanlış alarm ve yanlış alarm sayısı çözülenden az değilse gürültülü; son 7 günde en az 20 yeni kayıt varsa, kayıtların %90'ı kendiliğinden kapanıyor ve en çok %10'u yüksek önemliyse çok kayıt açıyor; aynı durumda son iki günün ortalaması haftanınkinin yarısından azsa azaldı sayılır.

Bu denetimler FortiGate'in gönderdiği loglara dayanır: ilgili güvenlik profili ya da log türü kapalıysa bulgu çıkmaz. Bulgular MITRE ATT&CK tekniklerine eşlenir (`web/src/features/anomalies/mitre.ts`).

**Riskli adresler** sekmesi, bir adresin etkin anomalilerini ve saldırı kayıtlarını 0-100 puanda toplar. **İzleme ve istisnalar** sekmesindeki kayıtlar `security_list` tablosunda durur (en çok 1000 kayıt, 100 ağ, 200 alan adı). İstisnaya giren açık kayıt sonraki taramada kapanır. Ayrıntıdaki FortiGate engelleme komutu yalnız metindir; uygulama güvenlik duvarına bağlanmaz.

**Port taraması**: yanıt veren (200 bayttan çok) UDP portları sayılmaz. Telefon uygulamaları aynı video ya da görüşme sunucusuna onlarca UDP portundan bağlanır; bu tarama değildir. TCP portlarının hepsi sayılır. İç cihazın internete giden UDP trafiği tarama sayılmaz; görüşme uygulamaları yanıt vermeyen portları da dener.

**İstisna önerileri** (`backend/internal/anomaly/suggest.go`): son 7 günde yanal hareket, ağ taraması ya da port taraması kaydı olan iç adreslerin davranışı loglardan ölçülür. Yönetici onaylamadan hiçbir uyarı susturulmaz.

| Rol | Koşul | Önerilen türler |
|---|---|---|
| Etki alanı sunucusu | Son 24 saatte en az 5 iç cihaz hem Kerberos hem LDAP yanıtı aldı; 7 günün en az 3'ünde 5+ cihaza yönetim portundan bağlandı | Yanal hareket, ağ taraması |
| Envanter ya da izleme sunucusu | 7 günün en az 5'inde 10+ cihazı yönetim portlarından yokladı | Yanal hareket, ağ taraması, port taraması |
| DNS sunucusu | En az 5 iç cihaz DNS yanıtı aldı | 53 portundaki ağ taraması |

Cihaz adı kanıt sayılmaz, çünkü taklit edilebilir. Son günkü bağlantı sayısı önceki günlerin en yükseğinin iki katını aşarsa ya da adresin ele geçirilmiş cihaz, düzenli bağlantı, tehdit listesi, DNS tüneli, parola denemesi, izleme listesi veya engellenmemiş saldırı kaydı varsa öneri yapılmaz. Ölçüm adres başına bir saat saklanır.

Adresi FortiGate'te engellemek için [Engelleme](#engelleme) sayfası kullanılır.

### Tehdit listeleri

API, bilinen zararlı adreslerin açık listelerini günde bir indirir (`backend/internal/intel`) ve loglarla bellekte karşılaştırır. Kurumun adresleri dışarı gönderilmez; sunucunun yalnız aşağıdaki adreslere HTTPS erişimi olmalıdır. Sonuçlar **Güvenlik olayları > Tehdit listeleri** sekmesinde, uyarılar Anomaliler'de görünür; IP kartı da adresin listede olduğunu söyler.

| Liste | Tür | Varsayılan | Sunucu |
|---|---|---|---|
| [Feodo Tracker](https://feodotracker.abuse.ch/) | Zararlı yazılım komuta sunucuları (CC0) | Açık | `feodotracker.abuse.ch` |
| [Spamhaus DROP](https://www.spamhaus.org/blocklists/do-not-route-or-peer/) | Suç amaçlı ağlar (© The Spamhaus Project) | Açık | `www.spamhaus.org` |
| [IPsum](https://github.com/stamparm/ipsum) | En az 3 kara listede bulunan saldırgan ve tarayıcılar (Unlicense) | Açık | `raw.githubusercontent.com` |
| [Tor](https://check.torproject.org/) | Tor çıkış noktaları | Kapalı | `check.torproject.org` |

- **Önem:** komuta sunucusuna ya da suç ağına engellenmeyen bağlantı kritik; komuta sunucusuna engellenen bağlantı ve özel listeye engellenmeyen bağlantı yüksektir. Saldırgan ve Tor listeleri en çok orta önem üretir.
- **Sayım:** bağlanan cihazlar ham loglardan oturum bazında sayılır; oturumun herhangi bir kaydı engel diyorsa (ör. web filtresi) oturum engellenmiş sayılır. Yalnız NTP ya da ping görülen bağlantılar düşük önemdedir: ortak zaman sunucusu havuzlarındaki adresler listeli ağlarda bulunabilir.
- **Özel liste:** yönetici en çok 20 `https://` adresi ekleyebilir. Dosya satır başına bir IP, ağ, `IP:port` ya da alan adı içeren düz metin veya hosts biçiminde olmalıdır. Adres erişim anahtarı içerebileceğinden panelde bir daha gösterilmez. abuse.ch'nin ThreatFox ve URLhaus listeleri ücretsiz anahtar ister ve ticari kullanımda ücretli olabilir; koşullarını okuyup özel liste olarak ekleyin.
- **Yanlış eşleşme:** adresi Anomaliler > İzleme ve istisnalar'a istisna olarak ekleyin; o adres artık bulgu üretmez.
- **Dosyalar:** ayar `alerts/intel.json` (0600), listelerin son kopyası `geoip/intel/`. İndirme başarısız olursa son kopya kullanılır ve bir saat sonra yeniden denenir.

### Olaylar

Her anomali taramasından sonra ilişkili bulgular tek olayda toplanır (`backend/internal/incident`, `incidents` tablosu, 180 gün).

- **Bağ:** aynı adresin bulguları arasında en çok 72 saat, aynı kullanıcı adının bulguları arasında en çok 24 saat varsa birleşir. Engellenmeyen bir saldırının iç hedefi sonradan kendisi olağan dışı davranırsa o da aynı olaya girer. Aynı cihaza sonradan saldıran ilgisiz adresler eklenmez. Yalnız hedef alınan adres bağ sayılmaz; yoksa aynı sunucuya saldıran herkes tek olayda toplanırdı.
- **Açılma:** tek başına kritik bir bulgu ya da en az biri orta önemde iki farklı tür bulgu olay açar. Adresi ya da kullanıcısı olmayan bulgular (log artışı, kaynak kullanımı) olaya girmez.
- **Önem:** en ağır bulgunun önemi; saldırı üç ya da daha çok aşamaya yayıldıysa bir derece yükselir.
- **Kapanış:** "Gereği yapıldı" sonucunda süren bulgular `ack` olur ve yeni olay açmaz; durum ağırlaşırsa olay yeniden açılır. "Yanlış alarm" sonucunda açık bulgular `dismissed` olur. İstenirse olaydaki her uyarı türü aynı adres ya da kullanıcı için kalıcı istisnaya eklenir (parola saldırısı hariç). Bütün bulguları tek tek yanlış alarm sayılan olay kendiliğinden kapanır.
- **Otomatik kapanış:** en çok orta önemdeki bir olay 72 saat sessiz kalırsa, bulgularının hepsi bittiyse ve kimse işlem yapmadıysa "etkinlik durdu" (`quiet`) sonucuyla kapanır. Yüksek ve kritik olaylar açık kalır. Bu olayların bulguları iç cihaz risk puanında sayılmaya devam eder.
- **Önceki olaylar:** olay sayfası aynı adres ya da kullanıcının son 180 gündeki öbür olaylarını (en çok 10) listeler; yavaş yinelenen bir sorun böyle görünür.
- **Tek bulguda yanlış alarm:** 7 gün susturmak ile bir daha hiç bildirmemek (istisna) arasında seçim sorulur.

Ayarlar: `anomaly.enabled`, `anomaly.sensitivity`. Yüksek ve kritik bulgular `anomaly` uyarı kuralıyla bildirim kanallarına gider.

## Raporlar

Raporlar sayfası grafikli PDF üretir. Önce rapor seçilir (yönetici özeti, güvenlik, web kullanımı, kullanıcı raporu, tam rapor), sonra dönem. Log filtresi, bölümler, başlık ve dil "Gelişmiş" altındadır. **Kullanıcı raporu** tek kişi ya da cihaz içindir: hesap bilgileri, gezdiği siteler ve tam adresler, uygulamalar, yoğun olduğu saatler ve tehdit kayıtları (`who` parametresi; kullanıcı adı ya da IP). Web kullanımı sayfasında kişi seçiliyken "Bu kullanıcının raporu" bağlantısı da aynı rapora gider. Loglar sayfasındaki "Rapor oluştur" geçerli filtresi taşır. PDF, Go içinde çizilir (`backend/internal/report`, gömülü Inter yazı tipi, SIL OFL 1.1); tarayıcı ya da dış servis gerekmez. Anomaliler bölümü cihaz geneline aittir, log filtresinden etkilenmez.

Seçilebilen bölümler: kullanıcı bilgileri (yalnız kullanıcı raporunda), en çok açılan adresler, özet, güvenlik durumu, öneriler, zaman çizelgesi, yoğunluk haritası, dağılım, cihazlar, en aktif adresler, uygulamalar, web kullanımı, kullanıcılar, tehditler (ülkeler ve saldırgan-hedef eşleşmeleriyle), engellenen portlar, dışa açık servisler, hesap güvenliği, dışarıya gönderilen veri, anomaliler, engellenen adresler, yönetici etkinliği ve log kayıtları. Bölümleri önceden seçilmiş zamanlanmış raporlar yeni bölümleri kendiliğinden almaz; raporu düzenleyip ekleyin.

Güvenlik durumu, dışa açık servisler, hesap güvenliği ve dışarıya gönderilen veri bölümleri paneldeki sayfalarla aynı kuralları kullanır. Yalnız cihaz ve dönem seçimine uyarlar; log filtresinden etkilenmez, kullanıcı raporuna girmezler. Güvenlik puanı raporun hazırlandığı andaki durumdur; geçmişi en az 30, en çok 90 gün çizilir. Bu bölüm seçiliyse kapaktaki gösterge risk puanı yerine güvenlik puanını gösterir. Gönderim özeti günlük tutulduğundan dönem takvim günlerine yuvarlanır.

Zamanlanmış raporlar e-posta kanalının SMTP ayarlarıyla gönderilir ve uyarı dizinindeki `reports.json` dosyasında tutulur. Saatler `DEVICE_DEFAULT_TZ` dilimindedir. Başarısız gönderim 24 saat boyunca 15 dakikada bir yeniden denenir.

## Web kullanımı

Sayfa üç kaynaktan beslenir: web filtresi, DNS filtresi ve uygulama kontrolü logları. Kaynak seçilmezse dolu olan kullanılır. Saatlik toplamlar `web_1h` tablosunda tutulur (migration 0023); tam adresler ham loglardan okunur, `?` sonrası atılır ve en çok 31 gün sorgulanır.

Kullanıcı adı logda varsa ad, yoksa cihazın adresi yazılır. Adların gelmesi için FortiGate'te kimlik doğrulama ya da FSSO gerekir. HTTPS'te tam adres yalnız derin SSL incelemesiyle görünür; sertifika incelemesinde yalnız site adı gelir. Gerekli FortiGate ayarı: [docs/fortigate-setup.md](fortigate-setup.md#web-kullanımı-için).

## Engelleme

Uygulama FortiGate'e bağlanmaz ve yönetici yetkisi istemez. Üç düz metin liste yayımlar, FortiGate bunları **External Connector** (harici besleme) olarak okur: `public.txt`, `local.txt`, `domains.txt`. Engelin işe yaraması için bağlayıcı kurulmalı ve engel kuralları kural listesinin en üstüne taşınmalıdır (bkz. [docs/fortigate-setup.md](fortigate-setup.md#engel-listeleri-external-connector)).

- **Dış adresler:** otomatik engel açık gelir (en az orta önem).
- **İç adresler:** otomatik engel kapalı gelir; adresler "karar bekleyen" olarak listelenir.
- **Olaylar:** açık, yüksek ya da kritik bir olayın son 2 saatte görülen dış saldırganı engellenir. Saldırgan olduğu kesin olmayan dış adres (örneğin veri gönderilen kurum) ve olaydaki iç cihaz engellenmez, onayınıza sunulur. Kurallar sayfasından kapatılabilir (`incidents`).
- **Yinelenen ağır saldırı:** 2 saatte en az 3 yüksek ya da kritik IPS, WAF veya virüs kaydı üreten dış adres engellenir (`attacks`). Bu kuralların hepsi "Dış adresler" otomatik engeli açıkken çalışır ve açık gelir.
- **Engelin etkisi:** her etkin engel için engelden sonra durdurulan ve yine de geçen kayıtlar sayılır. İlk 5 dakika sayılmaz; bir günden eski engelde ilk saatin kalanı da sayılmaz. Uyarı yalnız son 24 saatte trafiği geçen engelde çıkar ve kaydı geçiren güvenlik duvarını gösterir. /24 ağ engelinde ağın bütün adresleri sayılır; başka büyüklükteki ağlar ölçülmez.
- **Engelle düğmesi** IP kartında, anomali ayrıntısında, olayda, Saldırganlar ve Riskli iç cihazlar sayfalarında da vardır.
- **Süre:** 1 saat, tekrarında 24 saat, 7 gün, sonra kalıcı (son 90 gündeki engeller sayılır). Basamaklar değiştirilebilir.
- **Korunanlar:** izin listesi, FortiGate adresleri, bu sunucu, AD/DNS sunucuları, sunucu işletim sistemli cihazlar ve yönetici girişi yapılan adresler hiç engellenmez.
- **Tehdit istihbaratı:** listelerdeki bir adres tek bir yüksek ya da kritik saldırı kaydında ya da 2 saatte en az 3 başarısız girişte engellenir (`intel`). Yalnız listede olmak engel nedeni değildir.
- **C2 şüphesi (beaconing):** düzenli bağlantının hedefi tehdit listesindeyse ya da bulgu yüksek önemde bir olayın parçasıysa engellenir; yoksa onayınıza sunulur, çünkü meşru bir bulut servisi olabilir.
- **Saldırgan ağ:** aynı /24 ağından 7 günde en az 3 saldırgan çıkarsa tekil engellerin yerini ağın engeli alır (`networks`). Ağda korunan bir adres, iç cihazların bağlandığı bir adres, başarılı giriş yapılmış bir adres ya da elle kaldırılmış bir engel varsa ağ engellenmez.
- **Parola püskürtme (password spraying):** açık gelir. Saldırıya katılıp en az 3 gerçek olmayan ad denemiş adresler engellenir. Her adresin kendi son denemesine bakılır; denemeyi bırakan adres, saldırı sürse de yeniden engellenmez. Son 30 günde (son 24 saat hariç) başarılı giriş yapılmış adres engellenmez, "karar bekleyen" olarak listelenir.
- Elle kaldırılan adres 24 saat boyunca otomatik engellenmez. Denetim dakikada bir çalışır, bir seferde en çok 200 yeni engel ekler.

Kurallar uyarı dizinindeki `bans.json`, engeller `bans` tablosunda durur. Liste parolası yalnız üretildiğinde gösterilir, dosyada özeti saklanır.

## Politika temizliği

Politika temizliği sayfası güvenlik duvarı kurallarını loglardaki kullanımına göre ayırır. Güvenlik duvarına bağlanmaz, hiçbir şey değiştirmez.

- **Kullanılmayan:** önceden görülmüş, seçilen dönem boyunca hiç kaydı gelmeyen kural. Süre cihazın son kaydına göre ölçülür; susan bir cihazın kuralları bu yüzden listeye girmez.
- **Fazla geniş:** dönemde en az 20 farklı hedefe ve 50 farklı porta izin veren kural.
- **Az kullanılan:** dönemde en çok 3 gün ya da 100'den az oturumla kullanılan kural. İlk kez 14 günden kısa süre önce görülenler sayılmaz.
- **İncelendi işareti** yalnız verildiği bulgu için geçerlidir; işaretten sonra yeniden kullanılıp yine duran kural listeye döner.

Yalnız logda en az bir kez görülen kurallar bilinir: hiç eşleşmemiş, loglaması kapalı ya da filtre kuralıyla elenen kurallar görünmez. Varsayılan engelleme kuralı (FortiGate 0, Palo Alto `interzone-default`/`intrazone-default`) ve güvenlik duvarının kendisine gelen trafik sayılmaz. Farklı adres ve port sayıları yaklaşıktır.

Günlük özet `policies_1d` tablosundadır (migration 0034); mevcut ham loglardan doldurulur, saklama süresi `retention.hour_days` ayarına uyar. Kuralın kimliği FortiGate'te numarası, Palo Alto'da UUID'sidir (yoksa adı); adı değişen kural aynı kural sayılır. İşaretler `policy_marks` tablosundadır.

## Hesap güvenliği

VPN'e ve güvenlik duvarının yönetimine giren hesapları, giriş alışkanlıklarını ve risk puanlarını gösterir. Saatlik özet `logins_1h` tablosundadır (migration 0037, mevcut loglardan doldurulur, süresi `retention.hour_days` ayarına uyar).

- **Hangi kayıtlar:** SSL ve IPsec kullanıcı VPN'i, GlobalProtect ve yönetici girişleri. Siteler arası tüneller alınmaz. Büyük küçük harf farkı aynı hesap sayılır; tek SSL-VPN girişinin iki kaydı bir giriş sayılır.
- **Liste:** dönemde en az bir başarılı girişi olan hesaplar. Yalnız denenmiş adlar VPN sayfasındadır.
- **Risk puanı:** hesabın açık bulguları (iki uzak ülke, yeni ülke, alışılmadık saat, yeni adresten yönetici girişi, ayar değişikliği, denemelerin ardından başarılı giriş) ile hatalı giriş sayısından çıkar. Hatalı girişin payı sınırlıdır.
- **Uzaklık:** GeoIP verisi yalnız ülkeyi verir. Uzaklık, ülkelerin başlıca şehirleri arasındaki en kısa mesafedir (`backend/internal/anomaly/countries.go`), yaklaşıktır. Aynı ülke içindeki uzak girişler görülmez; başka bir VPN'in ya da mobil hattın çıkış adresi yanlış alarm verebilir.
- **Saat:** `DEVICE_DEFAULT_TZ` dilimine göredir.
- İstisnaya hesap adı ya da adres yazılabilir; adres yazılırsa o adresten girişler bu üç uyarıda sayılmaz.

## Güvenlik durumu

Ağın durumunu 0-100 arası tek puanda toplar ve puanı neyin düşürdüğünü gösterir (`backend/internal/posture`). Yeni bir tespit yapmaz, öteki sayfaların bulgularını birleştirir.

- **Hesap:** puan 100'den başlar. Her alanın düşürebileceği puan sınırlıdır: saldırı belirtileri 30, hesaplar 20, dışa açık servisler 15, veri sızıntısı 15, kurallar 10, cihazlar 10.
- **Ağırlık:** kritik 40, yüksek 20, orta 8, düşük 3. Aynı türden bulgular birleşir ve sayıyla logaritmik ağırlaşır. Alanın kaybı `pay × (1 − e^(−toplam/40))` olur.
- **Az etkileyenler:** kayıt, engelleme ve saldırı sayısı artışı ile ilk kez görülen tehdit ve ülke, önemi ne olursa olsun en çok orta ağırlıkta sayılır.
- **Veri:** açık ve üstlenilmiş anomaliler, son 7 günün dışa açık servisleri, son 30 günün geniş ve kullanılmayan kuralları (incelendi işareti olanlar hariç), 30 dakikadan uzun süredir susan cihazlar. Engellenmiş ya da hiç kayıt göndermemiş cihazlar sayılmaz.
- **Sakin günler:** `log_drop`, hacim aynı saatin sakin günlerindeki (hafta sonu, tatil) düzeyin yarısından azsa üretilir; tatilde olağan azalma düşüş sayılmaz.
- **İki kez sayılmayanlar:** `new_exposure` bulgusu (servisin kendisi sayılır) ve susan cihazın `log_drop` bulgusu.
- **Düzey:** 85 ve üstü iyi, 65-84 geliştirilmeli, 40-64 riskli, altı kritik. Açık kritik bulgu varken düzey en iyi "riskli" olur.
- **Geçmiş:** `posture_1d` tablosunda (migration 0039) toplam ve cihaz başına günde bir puan, 400 gün saklanır. Yarım saatte bir yazılır, günün sonuncusu kalır; gün `DEVICE_DEFAULT_TZ` dilimine göredir. Kurulumdan önceki günler hesaplanmaz.
- Servis ve kural özetleri 5 dakika önbellekte tutulur. Anomali taraması kapalıysa puan yalnız servis, kural ve cihazlara bakar; sayfa bunu yazar.

## Veri sızıntısı

Yerel ağdan internete hangi cihazın, nereye, hangi yolla, ne kadar veri gönderdiğini gösterir. Günlük özet `uploads_1d` tablosundadır (migration 0038, mevcut loglardan doldurulur, süresi `retention.hour_days` ayarına uyar).

- **Hangi trafik:** kaynağı yerel, hedefi genel adres olan ve engellenmemiş bağlantılarda gönderilen baytlar. Dışarıdan bağlananların yerel sunuculardan indirdiği veri burada değil, dışa açık servislerdedir.
- **Hedef:** GeoIP'teki kurumdur (ASN); kurumu bilinmeyen adres kendi adıyla yazılır. 64 KB'tan az gönderen oturumların hedefi tutulmaz, toplamda "küçük aktarımlar" olarak görünür. Bulut sağlayıcısının arkasındaki asıl hizmet logdaki uygulama adından anlaşılır.
- **Yol:** uygulama adı, türü ve porttan belirlenir (`uploadChannel`, `backend/internal/store/uploads.go`).
- **Yeni hedef:** ilk gönderimi dönem içinde olan kurum; kayıtlar ondan en az 7 gün önce başlamış olmalıdır.
- **Değişim:** önceki eşit dönemin tamamı kayıtlı değilse gösterilmez. Günler UTC'dir.
- **Dosyalar:** ham loglardan okunur, o yüzden ham log süresi kadar geriye gider. Güvenlik duvarında DLP, dosya filtresi ya da uygulama kontrolü kaydı yoksa boştur. İçerik incelenmez, yalnız güvenlik duvarının yazdığı ad ve boyut gösterilir.
- İki güvenlik duvarından da geçen trafik iki kez sayılır; üst çubuktan tek cihaz seçilebilir.
- İstisnaya cihazın adresi, hedef adres ya da kurumun adı yazılabilir (son ikisi yalnız `new_upload_dest` için).

## Dışa açık servisler

Güvenlik duvarının internetten içeri geçirdiği TCP/UDP bağlantılarından, hangi sunucuya hangi porttan ulaşılabildiğini çıkarır. Dışarıdan tarama yapmaz. Günlük özet `exposed_1d` tablosundadır (migration 0036, mevcut loglardan doldurulur, süresi `retention.hour_days` ayarına uyar).

- **Hangi trafik:** kaynağı genel adres olan, engellenmemiş bağlantılar. Hedef iç adres (hedef NAT varsa çevrilen adres) olmalıdır. Genel adresli sunucular yalnız FortiGate'te gelen arayüzün rolü `wan`, gidenin rolü başka bir şeyse sayılır; rol yazılmamışsa ve Palo Alto'da bu sunucular görünmez.
- **Güvenlik duvarının kendisi:** FortiGate'in `local` trafiği (yönetim sayfası, VPN).
- **Yanıt yok:** bağlantı geçirilmiş ama karşılık gelmemiş (TCP'de 200 bayt ve altı). Bir sunucunun 10'dan çok yanıtsız portu varsa tek satırda toplanır; bu satırdaki kaynak sayısı en az değerdir.
- **Risk:** yanıt veren uzak yönetim, dosya paylaşımı ya da veritabanı portu veya engellenmeyen saldırı yüksektir. Engellenen saldırı ya da yanıt vermeyen hassas port ortadır. Portlar `riskPorts` listesindedir (`backend/internal/store/exposed.go`); yönlendirmede arkadaki port esas alınır.
- **Yeni:** son 14 günde ilk kez görülen servis. Cihazın kaydı servisten en az 7 gün önce başlamış olmalıdır.
- İstisna olarak yalnız sunucunun adresi yazılırsa bütün portları için uyarı susar.

## Saldırganlar

İnternetten saldıran adresleri, yöntemlerini ve nereye ulaşabildiklerini tek listede toplar. Günlük özet `outside_1d` tablosundadır (migration 0040, mevcut loglardan doldurulur, süresi `retention.hour_days` ayarına uyar); parola denemeleri `logins_1h` tablosundan gelir.

- **Bilinen saldırı:** IPS, WAF, virüs ya da DoS kaydının kaynağı olan adres.
- **Parola denemesi:** VPN ya da yönetici girişinde en az 5 hata ve en az bir uydurma ad (hiç giriş yapmamış hesap) ya da gerçek bir ada en az 20 hata. Adresten başarılı giriş de varsa bir günde en az 3 uydurma ad aranır; şubeler ve parolasını yanlış yazan çalışanlar böyle ayrılır.
- **Tarama:** dönemde en az 10 farklı port ya da adrese engellenen deneme. **Israrlı deneme:** daha az porta en az 50 engellenen deneme. Bunların altındaki adresler listelenmez.
- **Sonuç:** giriş yaptı (uydurma adların ardından aynı gün başarılı giriş ya da `brute_force` bulgusundaki başarılı giriş), saldırısı engellenmedi, açık servise ulaştı (bir bağlantısı yanıt aldı; tek başına sızma değildir) ya da hepsi engellendi.
- **Tehlike:** ilk iki sonuç yüksek; bilinen saldırı, parola denemesi ve yanıt almış tarayıcı orta; gerisi düşüktür.
- **Listelenmeyenler:** asla engellenmeyecekler listesi ve güvenlik duvarlarının adresleri. Yalnız engellenen paketi olan adreslerden, iç cihazların bağlandıkları ve başarılı giriş yapılanlar da çıkarılır. Web ve DNS gibi sunucu portlarından yüksek porta gelen engellenmiş paketler geç kalmış yanıttır, hiç sayılmaz.
- **Ağ görünümü:** listelenen adresler /24 (IPv6'da /48) ağlarına toplanır; yönetici ağı tek seferde engelleyebilir.
- Ayrıntıdaki hedefler ham loglardan, adresin son görüldüğü 3 günden okunur. Port ve hedef sayısı adres başına en çok 100 sayılır.

## Riskli iç cihazlar

Ağdaki bilgisayar ve sunucuları, önce hangisine bakılacağını söyleyecek biçimde sıralar. Yeni tablo tutmaz; hesap `internal/hostrisk` paketindedir ve her istekte olay, bulgu, dışa açık servis, tehdit ve gönderim özetlerinden yapılır. Yalnız özel adresler ve internete servis açan sunucular listelenir.

| Neden | Puan |
|---|---|
| Açık olay (cihaz olayı yapan ya da etkilenen taraf) | düşük 12, orta 28, yüksek 60, kritik 80 |
| Açık bir olaya girmemiş bulgu (türü başına en ağırı) | düşük 8, orta 20, yüksek 40, kritik 65; kendiliğinden bittiyse bunun %40'ı |
| İnternete açık servis (en ağırı) | düşük 5, orta 15, yüksek 30 |
| Cihazdan çıkan saldırı ya da zararlı kaydı | sayıya ve öneme göre en çok 25 |
| Cihaza ulaşan, engellenmeyen saldırı | 20 |

- Puanlar `100 × (1 − ∏(1 − p/100))` ile birleşir. 60 ve üstü yüksek, 25 ve üstü ortadır.
- Açık olaydaki bulgular gösterilir ama yeniden puanlanmaz. Kapanan olaydaki ve yanlış alarm işaretli bulgular hiç sayılmaz.
- Yalnız saldırı hedefi olmak neden değildir: internete açık her sunucu sürekli yoklanır.
- Cihaz adresiyle tanınır. Şubelerde aynı iç adres kullanılıyorsa üst çubuktan tek güvenlik duvarı seçin.

## Değişiklik geçmişi

Güvenlik duvarında kimin, ne zaman, nereden, neyi değiştirdiğini gösterir. Veri cihazların yapılandırma loglarından gelir ve ham loglar silindikten sonra da kalması için ayrı tutulur: `config_changes` (migration 0035, mevcut loglardan doldurulur, süresi `retention.hour_days` ayarına uyar).

- **FortiGate:** `cfgpath`, `cfgobj` ve `cfgattr` alanları; eski ve yeni değer `alan[eski->yeni]` metninden ayrıştırılır.
- **Palo Alto:** yol ve işlem her zaman gelir. Önceki ve sonraki değer yalnız cihaz bunları ayrı sütunlarda gönderen özel log biçimiyle ayarlandıysa görünür. Reddedilen işlemler listelenmez; commit ayrı satırdır.
- Parola, anahtar ve benzeri alanların değeri yanıtta gizlenir. Ham loglardaki metin değişmez.
- Ekran tercihleri (`gui-dashboard` gibi) yalnız türü seçilince listelenir.

## AD ve DNS

**Ayarlar → AD ve DNS** (yalnız `yonetici`), kurum içi ağlarda adresleri ve kullanıcı adlarını anlamlı hale getirir:

- **Active Directory (LDAP):** salt okunur bir hesapla ad, bölüm ve cihaz bilgisi okunur. Sunucu yazılmazsa alan adının SRV kayıtlarından bulunur. LDAPS ya da StartTLS önerilir; kurum içi CA sertifikası (PEM) eklenebilir.
- **Ters DNS:** yerel IP'lerin cihaz adları kurum DNS'inden bulunur.

Adlar web kullanımı, riskli adresler, engelleme, IP kartı ve raporlarda görünür. AD, hangi IP'yi kimin kullandığını vermez; bu bilgi FortiGate loglarından (FSSO) gelir. Panele AD hesabıyla giriş yoktur. Ayar uyarı dizinindeki `directory.json` dosyasında (0600) durur; parola yanıtlarda dönmez, sunucu ya da TLS ayarı değişirse yeniden istenir.

## İşlem kaydı

**Ayarlar → İşlem kaydı** (yalnız `yonetici`) panelde kimin, ne zaman, hangi adresten, ne yaptığını gösterir (`GET /api/audit`, `audit_log` tablosu, migration 0033).

- **Kaydedilenler:** giriş, çıkış ve başarısız denemeler; kullanıcı, cihaz, ayar, uyarı, engelleme, istisna, anomali ve olay işlemleri; rapor ve yedek indirme; arşiv ve güncelleme işleri. Sunucudaki `api reset-password` ve `api reset-totp` komutları "Sunucu konsolu" olarak yazılır. Yetkisi olmayan kullanıcının denemesi "Reddedildi" görünür.
- **Kaydedilmeyenler:** sayfa görüntüleme, log araması, tarayıcıda üretilen CSV dosyaları, kişisel görünüm tercihleri ve uygulamanın kendiliğinden yaptığı işler (ör. otomatik engel).
- **Gizli bilgiler:** parola, anahtar ve liste adreslerinin değeri yazılmaz, yalnız değiştiği yazılır. Var olmayan bir kullanıcı adıyla yapılan denemede yazılan ad da saklanmaz; kişi parolasını yanlışlıkla ad alanına yazmış olabilir.
- **Saklama:** 2 yıl. Panelde silme ya da değiştirme yolu yoktur; sunucuya ve veritabanına erişen biri yine de değiştirebilir.
- **Yazım:** istekler yazmayı beklemez. Veritabanı yanıt vermezse en çok 5000 kayıt bellekte bekler ve yeniden denenir.

Yeni bir yazma ucu eklenince `backend/internal/api/audit.go` içindeki listeye de eklenmelidir; `TestAuditCoversWrites` bunu denetler.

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
| Diğer | `type=unparsed` (ayrıştırılamayan ya da bağlantı koptuğu için yarım kalan satırlar; cihaz kaydı oluşturmaz) | `ts source_ip raw_head` |

VPN sekmesi boşsa FortiGate'te VPN olay loglamasının açık olduğunu denetleyin. Sekme değiştirince sütunlar o sekmenin varsayılanına döner (URL'deki `cols` temizlenir; sütun seçimi sekmeler arasında hatırlanmaz). Tarayıcının geri düğmesi önceki sekmeyi ve sütun seçimini geri getirir.

## IP bilgisi

IP'ler (Log Gezgini, Tehditler, Genel Bakış) tıklanabilir; tıklayınca ya da üst çubuktaki "IP sorgula" kutusuna IP yazınca IP bilgi kartı açılır (`GET /api/ip/{ip}`). Kart şunları gösterir: kapsam (genel IP, yerel ağ, ayrılmış), ülke, ASN ve kurum, şehir/bölge (yalnız genel IP'ler), FortiGate'in bildirdiği ülke, bizde ilk/son görülme ve kayıt sayısı, son görüldüğü 24 saatin en çok portları ve karşı IP'leri, tehdit sayısı.

DB-IP verisi loglara sanal sütun ve filtre olarak da bağlanır. Bunlar sorgu anında hesaplanır, tabloda saklanmaz:

- Sütunlar: `src_cc`, `dst_cc` (ülke kodu), `src_asn`, `dst_asn`, `src_org`, `dst_org` (kurum adı).
- Filtreler (`f=`): `src_cc`, `dst_cc`, `src_asn`, `dst_asn`. Örnek: `f=dst_cc:DE`, `f=src_cc!:TR`.
- Özel ağ adresleri (`10/8`, `172.16/12`, `192.168/16`, `100.64/10`, loopback, link-local, `fc00::/7`, `fe80::/10`) `XL`, ayrılmış adresler (çok noktaya yayın, `0.0.0.0/8`, belgeleme aralıkları vb.) `XR` kodunu alır; kurum alanları boş kalır.
- FortiGate'in kendi `srccountry`/`dstcountry` alanları ayrıdır ve loga olduğu gibi yazılır (genelde İngilizce ülke adı, ör. `Germany`). DB-IP sütunları bunlardan bağımsızdır; kart ikisi farklıysa ikisini de gösterir. Canlı örneklemde (2026-12-15, 24 saat) farklar yalnız Fortinet'in kendi sunucularındaydı (FortiGuard; ör. FortiGate "Canada", DB-IP `US`): FortiGate kendi altyapısının fiziksel konumunu, DB-IP ise blok kaydını esas alır.

DB-IP sütunu veya filtresi içeren bir istek (log araması, istatistik, tehdit), IP sözlükleri hazır değilken `503` ("IP veritabanı hazır değil") döner. API sözlükleri kurmayı başarana dek her 60 sn'de arka planda yeniden dener; o sırada `/api/ip` çalışmaya devam eder (`geo.loaded=false`). DB-IP sütunu ve filtresi içermeyen aramalar bu hatadan etkilenmez.

## IP veritabanı

Ülke, ASN ve şehir bilgisi [DB-IP Lite](https://db-ip.com) verisinden gelir (lisans: CC BY 4.0; arayüz DB-IP.com'a atıf bağlantısı gösterir, DB-IP sütunlu tablolarda, IP bilgi kartında ve Ayarlar'da).

- **Otomatik güncelleme**: `geoip.auto_update` ayarı (Ayarlar, "IP veritabanını otomatik güncelle", varsayılan açık). Açıkken api 6 saatte bir, bir küme o ayın sürümünden eskiyse `https://download.db-ip.com/free/` adresinden `dbip-country-lite`, `dbip-asn-lite` (csv.gz) ve `dbip-city-lite` (mmdb.gz) dosyalarını indirir; bu ayın dosyası henüz yoksa bir önceki ayı dener. Sunucunun `download.db-ip.com` adresine internet erişimi olmalıdır. Her dosya en çok 300 MiB olabilir.
- **Elle**: Ayarlar > "IP veritabanı" bölümünde "Şimdi güncelle" (`POST /api/geoip/update`) veya "Dosya yükle" (`POST /api/geoip/upload`). İnternete kapalı kurulumlarda dosyaları db-ip.com/db/lite'tan indirip yükleyin; dosya adı `dbip-<country|asn|city>-lite-YYYY-AA.<csv|csv.gz|mmdb|mmdb.gz>` biçiminde kalmalıdır. Geçersiz veya çok az satırlı (10.000 altı) dosya reddedilir, mevcut veri korunur.
- **Dosyalar**: `/var/lib/kyr-analyzer/geoip/` (`KYR_GEOIP_DIR`): `city.mmdb` ve güncelleme durumunu tutan `state.json` (ham CSV dosyaları içe aktarmadan sonra silinir; `tmp/` her açılışta temizlenir). Ülke ve ASN satırları ClickHouse'ta `geo_country` ve `geo_asn` tablolarına alınır, bunlardan IP_TRIE sözlükleri kurulur.
- **Bellek**: sözlükler ClickHouse belleğinde durur; ölçülen kullanım (2026-12 sürümü): ülke 1.393.616 önek / 79,9 MiB, ASN 719.417 önek / 58,6 MiB, toplam ≈ 139 MiB. Sözlük yüklemesi ülke için ≈ 8 sn, ASN için ≈ 4 sn sürer.
- **Yedek**: `geoip` dizini yedeğe girmez, gerekirse yeniden indirilir (bkz. [docs/backup.md](backup.md)).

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

Oturumlar `sessions` tablosunda tutulur; panel güncellenince ya da API yeniden başlayınca kullanıcılar yeniden giriş yapmaz. Tabloya çerezdeki değer değil SHA-256 özeti yazılır. Kapatılan oturum geri açılmaz. `make restore` tabloyu boşaltır: yedekten dönünce herkes yeniden giriş yapar.

`/etc/kyr-analyzer/kyr.env`'deki `KYR_ADMIN_USER` / `KYR_ADMIN_PASSWORD_HASH` yalnızca ilk açılışta, kullanıcı tablosu boşken bir `yonetici` oluşturmak için kullanılır. Değişkenler yine de `kyr.env`'de kalmalı ve `KYR_ADMIN_PASSWORD_HASH` geçerli bir bcrypt hash'i olmalıdır; aksi halde `api` ve `reset-password` komutu başlamaz. Parolasını unutan için (yalnız sunucu erişimi olan yapabilir):

```
sudo kyr-admin reset-password <kullanıcı>
```

Komut yeni rastgele parolayı yazdırır; eski oturumlar en geç 30 sn içinde düşer.

Kimlik doğrulayıcısını ve kurtarma kodlarını kaybeden (ve girişi tek `yonetici` olan) kullanıcının 2FA'sı da sunucudan sıfırlanabilir; sır, etkinlik durumu ve kurtarma kodları temizlenir, açık oturumlar düşer:

```
sudo kyr-admin reset-totp <kullanıcı>
```

## İşletim

### Güncelleme (panelden)

Güncelleme sayfası host üzerinde çalışan `kyr-agent` ile konuşur. API yalnızca `/var/lib/kyr-analyzer/agent/requests/` dizinine istek dosyası yazar (API'ye sudo veya servis yönetimi yetkisi verilmez; systemd birimi yalnız bu dizine yazabilir); `kyr-agent.path` birimi isteği görünce `kyr-agent.sh` root olarak sabit bir iş listesinden birini çalıştırır: `check` (`git fetch`, kurulu ve uzak sürüm, aradaki en çok 50 commit), `update`, `backup`, `archive-prune` (silinmiş işaretlenen logs arşiv dosyalarını kaldırır). Durum `agent/status.json`'a, iş günlükleri `agent/jobs/<id>.log`'a yazılır (son 20 tutulur). Aynı anda tek iş çalışır; meşgulken gelen istek `409` döner. `kyr-agent-check.timer` her 6 saatte bir denetim yapar ve ajanın canlı olduğunu işaretler; `status.json` yoksa ya da kalp atışı 7 saatten eskiyse sayfa "Güncelleme ajanı kurulu değil veya çalışmıyor" der ve düğmeler devre dışı kalır.

`update` işi: izlenen dosyalarda değişiklik yoksa ve dal ileri sarılabiliyorsa `git pull --ff-only`, ardından `deploy/host/kyr-release.sh deploy`: yeni commit `/usr/local/lib/kyr-analyzer/releases/<commit>` altına derlenir (çalışan sürüme dokunulmaz), `current` bağlantısı yeni sürüme çevrilir (eskisi `prev` olur), systemd birimleri/Caddyfile/ClickHouse `config.d` o sürümün `deploy/` dizininden eşitlenir, önce `kyr-collector` yeniden başlatılıp sağlığı beklenir (açılışta migration'lar çalışır; en çok 10 dk), sonra `kyr-api`, en son `caddy reload`. İzlenmeyen (untracked) dosyalar güncellemeyi engellemez. Güncelleme yalnızca yapılandırılmış dalın (`main`) ucuna ve yalnızca ileri sarma ile yapılır. Panel yeniden başlatma süresince (genelde saniyeler, migration varsa dakikalar) erişilemez; sayfa "yeniden bağlanıyor" gösterip durumu sürdürür. ClickHouse paket yükseltmesi bu işle yapılmaz (sürüm `26.3.*`'e sabittir).

- **Derleme başarısız olursa**: çalışan servislere dokunulmaz, ağaç önceki commit'e `git reset --hard` ile döner (izlenmeyen dosyalara dokunulmaz), iş "başarısız" biter ve hata günlüğe yazılır.
- **Sağlık denetimi başarısız olursa**: `current` önceki sürüme (`prev`) geri çevrilir, servisler önceki ikililerle yeniden başlatılır ve ağaç önceki commit'e döner; iş "sağlık denetimi başarısız; önceki sürüme dönüldü" ile biter. Yeni sürümün uyguladığı migration'lar geri alınmaz (migration'lar geriye uyumludur). Neden için: `journalctl -u kyr-collector -u kyr-api`.

Ajan yapılandırması `/etc/kyr-analyzer/agent.env` dosyasındadır (`KYR_DIR`, `KYR_BRANCH`, `KYR_GIT_USER`, `KYR_DATA_DIR`, `KYR_SERVICE_USER`, `KYR_CH_BACKUPS`, `KYR_KEEP_JOBS`, `KYR_KEEP_EXPORTS`). Git komutları `KYR_GIT_USER` (depo sahibi; `install.sh` kurulumunda root, çünkü token/deploy key yalnız root'a açıktır) ile, derleme ayrıcalıksız `kyr-build` kullanıcısıyla, servis yönetimi ve `make backup` root ile çalışır. `install.sh` ajanı kurar ve etkinleştirir; ayrıntılar: [deploy/host/INSTALL.md](../deploy/host/INSTALL.md).

### Güncelleme (elle)

```
cd /opt/kyr-analyzer
sudo make update            # git pull --ff-only + derle + etkinleştir + sağlık (başarısızsa önceki sürüme döner)
sudo make release-status    # etkin (current) ve önceki (prev) sürüm
sudo make rollback          # önceki sürüme dön
```

Depo özelse ve token süresi dolduysa ya da repo erişimi değiştiyse kurulum komutunu yeni token ile yeniden çalıştırın (idempotent). Sıra önemlidir ve betik bunu uygular: migration'lar collector açılırken çalışır, `api` bunlar bitene dek `503` döner; ilerlemeyi `journalctl -u kyr-collector -f` ile izleyebilirsiniz. `kyr.env` değiştikten sonra `sudo make restart`, TLS/port ayarı değiştikten sonra `sudo make install-release` çalıştırın.

### Collector sağlığı

`collector healthcheck` (güncellemede `kyr-release.sh` kullanır) şu durumlarda başarısız döner: spool'da veri var ve 60 sn'dir hiçbir yazma olmadı (hiç yazma olmadıysa süre işlem başlangıcından sayılır, yani ClickHouse kapalı açılışta takılan spool da işaretlenir) veya pipeline kalp atışı 60 sn'den eski (ana döngü ölü) ya da TCP dinleyici yanıt vermiyor (ör. açılışta migration sürerken) ya da sağlık dosyası yok/bozuk. Kısa ClickHouse kesintilerinde (yaklaşık 60 sn altı) collector sağlıklı kalır; veri spool'a yazılır ve geri boşaltılır. systemd collector'ı yalnız süreç çökerse (`Restart=on-failure`) yeniden başlatır; sağlıksız ama çalışan süreç yeniden başlatılmaz. `kyr-collector` ve `kyr-api` `clickhouse-server`'dan sonra başlar ama ona sıkı bağlı değildir (`Wants=` + `After=`): ClickHouse bakım için durdurulursa collector çalışmaya devam eder ve gelen logları spool'a (`/var/lib/kyr-analyzer/spool`) yazar, ClickHouse dönünce geri boşaltır; api o sürede sorgularda hata döner.

### Depolama (sistem logları, codec, soğuk sıkıştırma)

- ClickHouse sistem log tabloları (`query_log`, `part_log`, `metric_log` ...) `deploy/clickhouse/config.d/system_logs.xml` ile 3 gün saklanır; `processors_profile_log`, `query_views_log`, `opentelemetry_span_log`, `session_log`, `query_thread_log` ve `trace_log` (profiler her sorguyu örnekler, çok yer tutar) kapalıdır. Ölçüm: bu tablolar TTL'siz veri diskinin %99'una (1.15 GiB) ulaşmıştı.
- Migration 0015: `ts`/`received_at`/`sessionid` `Delta + ZSTD(3)`, `raw`/`msg`/`url`/`extra` `ZSTD(6)`. Tablo TTL'i 2 günden eski parçaları arka planda `ZSTD(19)` ile yeniden sıkıştırır (RECOMPRESS, ClickHouse 26.3'te entegrasyon testiyle doğrulandı). Tablo TTL'inde DELETE maddesi yoktur (arşivsiz silerdi); `retention.raw_days`'i janitor uygular ve silmeden önce arşivler (aşağıda). `compression.level` yalnız ZSTD seviyesini değiştirir; metin kolonları en az ZSTD(6) kalır; `compression.level` kancası her süreç başlangıcında yeniden uygulanır (migration 0015 seviyeyi sıfırlasa da kaybolmaz). Yükseltmeden sonra 2 günden eski mevcut parçalar arka plan birleşmeleriyle bir kez ZSTD(19) ile yeniden yazılır; büyük veritabanlarında saatlerce CPU kullanabilir (ingest birleşmelerini geciktirebilir), beklenen davranıştır.
- Arşiv: `retention.archive` (varsayılan açık) iken janitor bir `logs` partition'ını (`retention.raw_days` dolunca ya da disk sınırı yüzünden) düşürmeden önce `BACKUP TABLE ... PARTITIONS '<YYYYMMDD>' TO Disk('backups','archive/logs-<YYYYMMDD>.zip')` ile arşivler. Arşiv başarısızsa `raw_days` düşürmesi yapılmaz (ERROR loglanır, `archive_failures` sayılır, sonraki turda yeniden denenir). Dosyası var ama `archives` kaydı olmayan arşiv (yarım kalmış olabilir) güvenilmez: operatör dosyayı kaldırana dek hata verir. Arşivler veritabanıyla aynı diskte durduğundan disk sınırı (`retention.disk_cap_gb`) veritabanı + spool + silinmemiş arşiv baytlarını sayar; sınır aşılınca önce en eski silinebilir arşiv silinmiş işaretlenir (sabitli ve günü hâlâ `logs`'ta olan arşivler atlanır), silinecek arşiv kalmazsa en eski canlı partition ARŞİVLENMEDEN düşer (ERROR loglanır; sınır baskısında arşivlemek yer açmaz). Süresi dolmuş sabit arşivsiz düşürmeye yol açmaz: janitor önce arşivi doğrular. Arşiv `RESTORE`'u `allow_different_table_def=1` ile çalışır; codec/şema değişse de eski arşivler geri yüklenir. Geri yüklenip sabitlenmiş (`restored_partitions`) partition `keep_until`'e dek düşürülmez. Arşivler `archives` tablosunda kayıtlıdır; `retention.archive_days` > 0 ise eski arşivlerin silinmesi istenir, arşiv `archives` tablosunda `deleted=1` işaretlenir (listeden hemen kalkar) ve host ajanına `archive-prune` işi verilir (`make archive-prune`: yalnız `archive/logs-<YYYYMMDD>.zip`, symlink izlenmez). Ajan yoksa ya da meşgulse satır yine işaretlenir (API `202` + `{"data":{"pending":true}}`); dosyası kalkmamış (`deleted=1`) arşiv oldukça janitor her turda (5 dk) işi yeniden ister, iş dosyayı kaldırınca satırı `deleted=2` (temizlendi) yapar. Collector ajana `kyr.env`'deki `KYR_AGENT_DIR` (`/var/lib/kyr-analyzer/agent`) üzerinden iş verir; collector birimi yalnız `agent/requests`'e yazabilir.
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

`sudo make backup`, `sudo make backups`, `sudo make restore NAME=... CONFIRM=yes`; yedekler `/var/lib/clickhouse/backups/` altındadır (clickhouse kullanıcısına ait; okumak için sudo gerekir). Ayrıntı ve geri yükleme: [docs/backup.md](backup.md).

Panelden: Ayarlar > Yedekler sekmesi (yalnız `yonetici`) "Şimdi yedek al" ile ajana `backup` işi verir (`make backup KEEP=7`), oluşan zip'i `/var/lib/kyr-analyzer/agent/exports/` altına sabit bağla koyar (en yeni `KYR_KEEP_EXPORTS`, varsayılan 7, tutulur) ve listeler; "İndir" zip'i tarayıcıya verir. Yedek tüm veriyi içerir, bu yüzden yalnız `yonetici` indirebilir. Geri yükleme panelden yapılmaz, komut satırındadır (`make restore`, bkz. [docs/backup.md](backup.md)).

### HTTPS

`/etc/kyr-analyzer/kyr.env`'deki `KYR_TLS_MODE` ile seçilir (`install.sh --tls ...` yeni kurulumda bunu yazar; mevcut değeri ezmez). Değer küçük harfle yazılmalıdır (`off`, `internal`, `acme`). `/etc/caddy/Caddyfile`, `deploy/caddy/Caddyfile` şablonu ve `deploy/caddy/modes/<mod>.caddy` dosyasından üretilir; elle düzenlemeyin. Modu değiştirmek için `kyr.env`'i düzenleyip `sudo make -C /opt/kyr-analyzer install-release` çalıştırın (Caddyfile yeniden üretilir, `caddy validate` ile denetlenip yeniden yüklenir; `api` çerez ayarı için `sudo make restart`).

| Mod | Davranış |
|---|---|
| `off` (varsayılan) | `:80` (`WEB_PORT`) üzerinde HTTP |
| `internal` | Caddy kendi iç CA'sıyla (`tls internal`) 443'te HTTPS sunar; `KYR_TLS_DOMAIN` (IP de olabilir; `install.sh --domain` verilmezse sunucunun ilk IP'si kullanılır) ve 80 → 443 yönlendirmesi gerekir. Tarayıcı ilk girişte uyarır |
| `acme` | `KYR_TLS_DOMAIN` ve `KYR_TLS_EMAIL` ile Let's Encrypt; alan adı bu sunucuya çözülmeli, 80 ve 443 dışarıdan erişilebilir olmalı |

`internal` ve `acme` modları 80 ve 443 portlarını kullanır. TLS açıkken oturum çerezi `Secure` olur (`KYR_COOKIE_SECURE` verilmemişse `internal`/`acme` için `true`). Kendi ters vekil sunucunuzun (TLS sonlandırıcı) arkasında çalışıyorsanız `KYR_TLS_MODE=off`, `KYR_COOKIE_SECURE=true` ve gerekirse boş bir `WEB_PORT` (örn. `8081`) kullanın.

`internal` modunda tarayıcı uyarısını gidermek için Caddy'nin iç kök sertifikasını istemcilerde güvenilir kök olarak ekleyin:

```
sudo cat /var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt > kyr-root.crt
```

### Sorun giderme

- **Log gelmiyor**: `make ps` ile servislerin `active (running)` olduğunu, `sudo make ch Q="SELECT * FROM collector_stats ORDER BY ts DESC LIMIT 5"` ile `received` sayacını kontrol edin. `received` 0 ise: güvenlik duvarında syslog hedef IP/port/protokolü (`docs/fortigate-setup.md`, `docs/paloalto-setup.md`), sunucu güvenlik duvarı (UFW: `sudo ufw status`) ve dinleyiciler (`sudo ss -lntup | grep -E ':(514|601) '`) en sık nedenlerdir. Collector açılmıyorsa: `journalctl -u kyr-collector -n 50`.
- **Panel açılmıyor**: `systemctl status caddy kyr-api`, `journalctl -u caddy -n 50`; Caddyfile'ı yeniden üretmek için `sudo make -C /opt/kyr-analyzer install-release`.
- **Disk doluyor**: Ayarlar sayfasında disk üst sınırını (`retention.disk_cap_gb`) ve saklama sürelerini düşürün; `/api/system` içindeki `days_left` ve `disk_cap` durumu gösterir. Sınır aşılırsa en eski günlük veri silinir.
- **API 504 ("sorgu zaman aşımına uğradı" / "sorgu çok büyük, aralığı daraltın")**: aralığı daraltın veya filtre ekleyin. Ham tabloya düşen sorgular (`f=`, `q`, uzun aralıkta `type`) rollup'tan yavaştır; serbest arama en pahalısıdır. `KYR_QUERY_TIMEOUT` (varsayılan 15 sn, 55 sn altı) zaman aşımı sınırını yükseltir.

## Dizinler

- `/opt/kyr-analyzer`: kod (git klonu). `deploy/` servis yapılandırmaları: `systemd/` (collector, api, target), `caddy/` (Caddyfile şablonu ve TLS modları), `clickhouse/` (`config.d` ve `users.d` şablonları), `host/` (ajan, `kyr-release.sh`, `kyr-admin`), `kyr.env.example`. `docs/` belgeler.
- `/usr/local/lib/kyr-analyzer/releases/<commit>`: derlenmiş sürümler (`collector`, `api`, `web/`, `deploy/`, `VERSION`); `current` ve `prev` bağlantıları. Son 3 sürüm (+ current/prev) tutulur.
- `/etc/kyr-analyzer/`: `kyr.env` (sırlar; root:kyr 0640), `agent.env`, `git-credentials` (token; root 0600), `--dev` ile `test.env`.
- `/var/lib/kyr-analyzer/`: `spool` (yazılmamış satırlar), `agent` (ajan istekleri, durum, iş günlükleri, indirilebilir yedekler), `geoip` (DB-IP dosyaları), `alerts` (uyarı ayarları, 0700); `kyr` kullanıcısına aittir (`agent` dizininin kendisi root'tur, yalnız `agent/requests` `kyr`'a aittir).
- `/var/lib/clickhouse/`: ClickHouse verisi; `backups/` yedekler ve `backups/archive/` logs arşivleri.
- `/var/cache/kyr-analyzer/`: Go/npm derleme önbelleği (`kyr-build` kullanıcısı); silinebilir.

## Doğrulama

Replay aracı, yük testi (`make bench`, `make bench-ingest`) ve geçmiş fazların ölçüm kayıtları: [docs/dogrulama.md](dogrulama.md).

## Özet tablolar (rollup)

`events_1m` (90 gün), `events_1h`, `ips_1h`, `ips_1d`, `apps_1h`, `countries_1h`, `threats_1h` (730 gün) `logs`'tan materialized view ile beslenir (`type='unparsed'` hariç). Top srcip/dstip IP başına özetlerden okunur: 7 güne kadar `ips_1h`, daha uzun aralıklarda `ips_1d` (aralık UTC gün sınırına genişletilir, `meta.source` = `1d`). Bu tablolar her satırı `side='src'` (srcip) ve `side='dst'` (dstip) olarak iki kez sayar. Eski srcip/dstip çifti özeti kaldırılmıştır (migration 0011). `sent_bytes`/`rcvd_bytes` = kovadaki `sum(sentdelta)`/`sum(rcvddelta)`: FortiGate `sentbyte`/`rcvdbyte` oturumun o ana kadarki toplamıdır; uzun oturumlarda ara loglar (logid `0000000020`) ve kapanış aynı baytları tekrar taşıdığından satıra ait delta toplanır (delta yoksa toplamın tamamı o satıra aittir). `cnt` log satırı, `sessions` ara log olmayan satır sayısıdır. Ham `logs` üzerinde bayt toplamı da `sum(sentdelta)` ile alınmalıdır.

`threats_1h` migration 0007 ile `dstip` kazandı (tablo yeniden kurulup ham `type='utm'` kayıtlarından dolduruldu). Uygulama sırasında MV bırakılıp yeniden kurulana kadar, yani backfill süresi boyunca (büyük `logs` tablosunda dakikalar sürebilir), gelen utm satırları özetten kaçabilir; son saat yeniden toplanarak kapatılmaz. Ham kaynak (`src=raw`) etkilenmez.

## collector_stats sayaçları

Her satır `KYR_STATS_INTERVAL` penceresinin deltasıdır (`host` = sunucunun hostname'i; Docker kurulumunda `kyr-collector` idi).

- `received`: dinleyiciden okunan mesajlar (canlı akış). `parsed` + `parse_errors` = `received`.
- `written`: ClickHouse'a yazılan `logs` satırları; spool'dan geri yazılanları da içerir.
- `spooled`: ClickHouse yazılamadığı için diske alınan satırlar. `spool_replayed`: spool'dan ClickHouse'a geri yazılan satırlar (`written` içinde de sayılır).
- `dropped`: kaybolan satırlar: spool dolu/yazılamaz, `.failed` olarak ayrılan zehirli spool dosyaları (bunlar önce `spooled`'a sayılmıştır) ve kapanışta dinleyicinin pipeline'a iletemediği mesajlar (bunlar `received`'a sayılmaz).
- `truncated`: 64 KiB'ı aşıp kesilen çerçeveler. `udp_kernel_drops`: çekirdeğin UDP soketinde düşürdüğü paketler (`/proc/net/udp`).
- `archive_failures`: janitor'ün arşivleyemediği için düşüremediği partition denemeleri (migration 0019; Ayarlar › Depolama son 24 saati uyarı olarak gösterir).
- Canlı akış her satırda: `received = (written - spool_replayed) + spooled + dropped_canlı`.
- Kararlı durum denklemi (pencerenin başında ve sonunda spool boşken): `written + dropped = received` (+ varsa dinleyici kapanış kayıpları, onlar yalnızca `dropped`'dadır). Kesinti sırasında `written` düşer, `spooled` artar; spool boşalırken `written` > `received` olabilir.
- ClickHouse kesintisinde sayaç satırı yazılamazsa deltalar bellekte birikir ve ilk başarılı yazımda tek satır gider; collector kesinti sırasında kapanırsa birikim `/var/lib/kyr-analyzer/spool/stats-pending.json`'a yazılır ve sonraki açılışta katılır.


## Web arayüzü

`web/` altında Vite + React + TypeScript SPA'sı bulunur; üretimde `kyr-release.sh build` onu derleyip sürüm dizinine (`releases/<commit>/web`) koyar, Caddy oradan sunar. Geliştirmede yerel Node.js 22 kullanılır (`install.sh` `/usr/local/lib/nodejs`'e kurar; `--dev` PATH'e ekler):

- `make web-test`: `npm ci` + vitest + `tsc --noEmit`
- `make web-npm ARGS="install paket"`: npm komutu çalıştırır
- `make web-build`: `web/dist` üretir (üretim derlemesi için `sudo make build`)
