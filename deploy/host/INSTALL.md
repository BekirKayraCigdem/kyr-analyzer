# Sunucu Kurulumu (Ubuntu 22.04 / 24.04, Docker'sız)

Bu adımların tamamı repo kökündeki `install.sh` ile otomatik ve idempotent yapılır (bkz. README "Kurulum (tek komut)"):

```bash
read -rsp "GitHub token: " T && echo && { printf 'KYR_GITHUB_TOKEN=%s\n' "$T"; curl -fsSL -H @<(printf 'Authorization: Bearer %s\n' "$T") https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh; } | sudo bash; unset T
```

(Token komut satırına ve sudo günlüğüne girmez; `sudo KYR_GITHUB_TOKEN=... bash` biçimini kullanmayın, sudo onu `auth.log`'a yazar.)

`sudo bash install.sh --dry-run` yapılacakları değiştirmeden yazdırır. Aşağıdakiler betiğin ne yaptığını ve elle kurulumu/onarımı anlatır. İşletim (güncelleme, sorun giderme) için README "İşletim" bölümüne, yedekleme için `docs/backup.md`'ye bakın.

## 1. Paketler: ClickHouse 26.3 ve Caddy

Resmi apt depoları; anahtar parmak izleri doğrulanır (`install.sh` içinde `CH_KEY_FPR`, `CADDY_KEY_FPR`).

```bash
sudo apt-get install -y git make ca-certificates curl gnupg openssl python3 tar xz-utils iproute2
curl -fsSL https://packages.clickhouse.com/rpm/lts/repodata/repomd.xml.key | sudo gpg --dearmor -o /usr/share/keyrings/clickhouse-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/clickhouse-keyring.gpg arch=$(dpkg --print-architecture)] https://packages.clickhouse.com/deb stable main" | sudo tee /etc/apt/sources.list.d/clickhouse.list
curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/gpg.key | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/caddy-stable-archive-keyring.gpg] https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main" | sudo tee /etc/apt/sources.list.d/caddy-stable.list
printf 'Package: clickhouse-server clickhouse-client clickhouse-common-static\nPin: version 26.3.*\nPin-Priority: 1001\n' | sudo tee /etc/apt/preferences.d/kyr-clickhouse
sudo apt-get update
sudo DEBIAN_FRONTEND=noninteractive apt-get install -y clickhouse-server clickhouse-client clickhouse-common-static caddy
sudo apt-mark hold clickhouse-server clickhouse-client clickhouse-common-static
```

ClickHouse sürümü `26.3.*`'e sabittir; migration'lar bu sürümde doğrulanmıştır. Başka ana sürüme geçiş ayrı bir iştir (pin ve hold elle kaldırılır).

## 2. Go ve Node.js (derleme için)

Sunucu güncellemelerde kodu kendisi derler. `install.sh` Go'yu (`GO_VERSION`, SHA-256 sabitiyle doğrulanır) `/usr/local/go`'ya, Node.js 22'yi (`SHASUMS256.txt` ile doğrulanır) `/usr/local/lib/nodejs`'e açar. Elle: go.dev/dl ve nodejs.org/dist'ten aynı sürümleri indirip doğrulayın. `--dev` ayrıca `gcc` kurar (`go test -race`) ve `/etc/profile.d/kyr-dev.sh` ile ikisini PATH'e ekler.

## 3. Kullanıcılar ve dizinler

```bash
sudo useradd --system --user-group --home-dir /var/lib/kyr-analyzer --no-create-home --shell /usr/sbin/nologin kyr
sudo useradd --system --user-group --home-dir /var/cache/kyr-analyzer --no-create-home --shell /usr/sbin/nologin kyr-build
sudo install -d -m 0755 -o root -g root /var/lib/kyr-analyzer /var/lib/kyr-analyzer/agent /var/lib/kyr-analyzer/agent/jobs /var/lib/kyr-analyzer/agent/exports
sudo install -d -m 0755 -o kyr -g kyr /var/lib/kyr-analyzer/agent/requests
sudo install -d -m 0750 -o kyr -g kyr /var/lib/kyr-analyzer/spool /var/lib/kyr-analyzer/geoip
sudo install -d -m 0700 -o kyr -g kyr /var/lib/kyr-analyzer/alerts
sudo install -d -m 0755 /etc/kyr-analyzer /usr/local/lib/kyr-analyzer /usr/local/lib/kyr-analyzer/releases
sudo install -d -m 0755 -o kyr-build -g kyr-build /var/cache/kyr-analyzer
```

- `kyr`: servis kullanıcısı (`kyr-collector`, `kyr-api`). Yalnız `spool`, `geoip`, `alerts` ve `agent/requests`'e yazabilir.
- `kyr-build`: derleme kullanıcısı. Depo `git archive` ile `/var/cache/kyr-analyzer/build`'e çıkarılır ve orada derlenir; derleme root olarak çalışmaz.

## 4. Kod ve ayar dosyaları

```bash
sudo git clone --branch main https://github.com/BekirKayraCigdem/kyr-analyzer.git /opt/kyr-analyzer
sudo install -m 0640 -o root -g kyr /opt/kyr-analyzer/deploy/kyr.env.example /etc/kyr-analyzer/kyr.env
sudoedit /etc/kyr-analyzer/kyr.env      # CLICKHOUSE_PASSWORD: rastgele (openssl rand -hex 24); TLS ayarları
sudo install -m 0644 /opt/kyr-analyzer/deploy/host/agent.env.example /etc/kyr-analyzer/agent.env
sudo install -m 0644 /opt/kyr-analyzer/deploy/host/99-kyr-analyzer.conf /etc/sysctl.d/99-kyr-analyzer.conf
sudo sysctl --load /etc/sysctl.d/99-kyr-analyzer.conf     # beklenen: net.core.rmem_max = 33554432
```

Özel repo için token `install.sh` tarafından `/etc/kyr-analyzer/git-credentials` (root 0600) dosyasına yazılır ve depo `credential.helper store --file ...` ile ona bağlanır; token URL'de veya `.git/config`'te durmaz.

## 5. ClickHouse kullanıcıları

`deploy/clickhouse/config.d/*.xml` → `/etc/clickhouse-server/config.d/` (dinleme yalnız `127.0.0.1`/`::1`, sistem log TTL'leri, `backups` diski). `install.sh` `users.d/kyr.xml`'i `deploy/clickhouse/users.d.kyr.xml.tmpl`'den üretir: `kyr` kullanıcısı (`kyr.env`'deki parolanın SHA-256'sı, yalnız localhost) ve `default` kullanıcısı (rastgele parola, yalnız localhost; paket varsayılanının yerine geçer). Dosya varsa yeniden üretilmez; parolayı değiştirmek için `kyr.env`'i güncelleyip dosyayı silin ve `install.sh`'i yeniden çalıştırın. `--dev`, `kyr_test_*` veritabanlarıyla sınırlı `kyr_test` kullanıcısını (`users.d/kyr-test.xml`, parola `/etc/kyr-analyzer/test.env`) ekler.

Elle (betiğin yaptığının aynısı):

```bash
cd /opt/kyr-analyzer
sudo env KYR_DIR=/opt/kyr-analyzer bash deploy/host/kyr-release.sh sync-clickhouse   # config.d
pw=$(sudo sed -n 's/^CLICKHOUSE_PASSWORD=//p' /etc/kyr-analyzer/kyr.env)
sudo sed -e "s#@KYR_SHA256@#$(printf '%s' "$pw" | sha256sum | cut -d' ' -f1)#" \
         -e "s#@DEFAULT_SHA256@#$(openssl rand -hex 24 | tr -d '\n' | sha256sum | cut -d' ' -f1)#" \
         deploy/clickhouse/users.d.kyr.xml.tmpl | sudo install -m 0640 -o root -g clickhouse /dev/stdin /etc/clickhouse-server/users.d/kyr.xml
unset pw
sudo systemctl enable clickhouse-server && sudo systemctl restart clickhouse-server
sudo make ch Q="CREATE DATABASE IF NOT EXISTS kyr"   # parola kyr.env'den okunur
sudo install -d -m 0750 -o clickhouse -g clickhouse /var/lib/clickhouse/backups
```

## 6. Derleme, yönetici parolası ve dağıtım

Sıra önemlidir: `kyr-api` boş `KYR_ADMIN_PASSWORD_HASH` ile başlamaz; hash önce derlenen sürümün `api` ikilisiyle üretilir, sonra dağıtılır.

```bash
cd /opt/kyr-analyzer
sha=$(sudo env KYR_DIR=/opt/kyr-analyzer bash deploy/host/kyr-release.sh build)   # stdout'ta yalnız sürüm kimliği
read -rsp "Yönetici parolası (en az 10 karakter): " P && echo
hash=$(printf '%s\n' "$P" | /usr/local/lib/kyr-analyzer/releases/$sha/api hash-password); unset P
sudo sed -i "s|^KYR_ADMIN_PASSWORD_HASH=.*|KYR_ADMIN_PASSWORD_HASH='$hash'|" /etc/kyr-analyzer/kyr.env
sudo env KYR_DIR=/opt/kyr-analyzer bash deploy/host/kyr-release.sh deploy
sudo systemctl enable --now kyr-analyzer.target caddy
sudo systemctl enable --now kyr-agent.path kyr-agent-check.timer
```

`kyr-release.sh` (alt komutlar: `build`, `activate <sha>`, `restart`, `deploy`, `rollback`, `sync-clickhouse`, `render-caddy`, `status`):

1. `build`: `HEAD` commit'ini `kyr-build` ile derler (Go `CGO_ENABLED=0 -trimpath`, web `npm ci && npm run build`) ve `/usr/local/lib/kyr-analyzer/releases/<commit>/` altına koyar (`collector`, `api`, `web/`, `deploy/`, `VERSION`). Aynı commit ikinci kez derlenmez.
2. `current` bağlantısı yeni sürüme, `prev` eskisine çevrilir; `deploy/systemd/*` ve ajan birimleri `/etc/systemd/system/`'e, `kyr-admin` `/usr/local/bin/`'e, ClickHouse `config.d` dosyaları yerine kopyalanır (değişen varsa `daemon-reload`); `/etc/caddy/Caddyfile` `kyr.env`'den üretilip `caddy validate` ile denetlenir.
3. `kyr-collector` yeniden başlatılır ve `collector healthcheck` geçene dek beklenir (migration'lar burada çalışır; `KYR_HEALTH_TIMEOUT`, varsayılan 600 sn), sonra `kyr-api` (`api healthcheck`), en son `caddy reload`.
4. Sağlık denetimi geçmezse `current` önceki sürüme döner ve servisler onunla yeniden başlatılır (çıkış 3). Derleme hatası (çıkış 2) çalışan sürüme dokunmaz. Geri dönüş de başarısızsa çıkış 4.
5. Son 3 sürüm (+ `current`, `prev`) tutulur, gerisi silinir.

Sonradan yönetici parolası hash'ini değiştirmek için (etkin sürüm varken): `sudo make -C /opt/kyr-analyzer admin-password && sudo make -C /opt/kyr-analyzer restart`.

## 7. Servisler

| Birim | Ne yapar |
|---|---|
| `kyr-collector.service` | syslog alıcısı (514/udp, 514/tcp, 601/tcp); `User=kyr`, yalnız `CAP_NET_BIND_SERVICE`; ClickHouse'a `127.0.0.1:9000` ile yazar |
| `kyr-api.service` | HTTP API `127.0.0.1:8080` (dışarıya Caddy açar); `User=kyr`, yetkisiz |
| `kyr-analyzer.target` | ikisini birlikte başlatır/durdurur (`make up` / `make down`) |
| `caddy.service` | paneli (`current/web`) sunar ve `/api`'yi `127.0.0.1:8080`'e aktarır |
| `clickhouse-server.service` | veritabanı, yalnız localhost |
| `kyr-agent.path` / `kyr-agent.service` | panelden gelen işler (root) |
| `kyr-agent-check.timer` | 6 saatte bir sürüm denetimi ve kalp atışı |

Servislerde `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `PrivateDevices`, `NoNewPrivileges` vardır; yazılabilir yollar `ReadWritePaths` ile sınırlıdır.

## 8. Güvenlik duvarı (UFW açıksa)

Docker yokken UFW kuralları syslog portlarını da süzer; kaynak kısıtlaması doğrudan UFW ile yapılabilir (ör. `sudo ufw allow from <FortiGate-IP> to any port 514 proto udp`).

```bash
sudo ufw allow 22/tcp
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp   # yalnızca KYR_TLS_MODE=internal/acme ise
sudo ufw allow 514/udp
sudo ufw allow 514/tcp
sudo ufw allow 601/tcp
```

ClickHouse (9000/8123) ve API (8080) yalnız localhost'u dinler; açmayın.

## 9. ClickHouse sistem log tabloları

`deploy/clickhouse/config.d/system_logs.xml` sistem log tablolarına 3 günlük TTL verir ve `processors_profile_log`, `query_views_log`, `opentelemetry_span_log`, `session_log`, `query_thread_log`, `trace_log`'u kapatır; `kyr.xml` sunucu log dosyalarını 3 x 100M ile sınırlar. TTL yalnızca yeni oluşturulan tabloya uygulanır: ayar değiştikten sonra ClickHouse eski tabloyu `<ad>_0` (`_1`, ...) adıyla kenara alır ve yenisini açar. Kenara alınan tablolar artık yazılmaz; silinebilir:

```bash
sudo make -C /opt/kyr-analyzer ch Q="SELECT name FROM system.tables WHERE database='system' AND match(name, '_log(_[0-9]+)?$') ORDER BY name"
sudo make -C /opt/kyr-analyzer ch Q="DROP TABLE IF EXISTS system.query_log_0"   # her artık tablo için
```

`config.d` değişiklikleri güncellemede kopyalanır ama ClickHouse otomatik yeniden başlatılmaz (günlükte uyarı çıkar); gerektiğinde `sudo systemctl restart clickhouse-server` (collector ve api de yeniden başlar).

## 10. Host ajanı (panelden güncelleme ve yedek)

Panelin "Güncelleme" sayfası ve "Yedekler" bölümü, host'ta çalışan `kyr-agent` ile konuşur: API `/var/lib/kyr-analyzer/agent/requests/` dizinine istek dosyası yazar, `kyr-agent.path` birimi bunu görünce `kyr-agent.sh process` çalışır (güncelleme, denetim, yedek). `kyr-agent-check.timer` her 6 saatte bir yeni sürüm denetimi yapar ve ajanın canlı olduğunu `status.json`'a yazar. Ajan yapılandırması `/etc/kyr-analyzer/agent.env`'dedir (`KYR_DIR`, `KYR_BRANCH`, `KYR_GIT_USER`, `KYR_DATA_DIR`, `KYR_SERVICE_USER`, `KYR_CH_BACKUPS`, `KYR_KEEP_JOBS`, `KYR_KEEP_EXPORTS`).

Doğrulama:

```bash
sudo systemctl start kyr-agent-check.service
systemctl list-timers kyr-agent-check.timer
sudo python3 -m json.tool /var/lib/kyr-analyzer/agent/status.json | head -20
journalctl -u kyr-agent.service -u kyr-agent-check.service -n 30
```

Ajan yalnızca sabit işleri (`check`, `update`, `backup`, `archive-prune`) çalıştırır; git komutlarını `KYR_GIT_USER` ile, `kyr-release.sh deploy`, `make backup` ve `make archive-prune`'u root ile çalıştırır (derleme içeride `kyr-build`'e düşer). `update` başarısız olursa ağaç önceki commit'e döner; derleme hatasında çalışan sürüm hiç değişmez, sağlık hatasında önceki sürüme dönülür. `archive-prune` yalnız silinmiş işaretlenen logs arşivlerinin (`/var/lib/clickhouse/backups/archive/logs-<YYYYMMDD>.zip`) dosyalarını kaldırır. İş günlükleri `/var/lib/kyr-analyzer/agent/jobs/<id>.log` altındadır.

Güvenlik notları:

- **`KYR_GIT_USER` bu sunucuda fiilen root yetkisindedir.** Ajan root olarak depodaki `deploy/host/kyr-agent.sh` ve `kyr-release.sh` dosyalarını çalıştırır; depoya yazabilen kullanıcı root olarak komut çalıştırabilir. `install.sh` kurulumlarında depo ve kullanıcı root'tur.
- Ajan her çalışmada `agent`, `agent/jobs` ve `agent/exports` dizinlerini `root:root` yapar; yalnız `requests/` (ve `alerts/`) servis kullanıcısına aittir. `status.json` geçici dosyası symlink izlenmeden açılır.
- `kyr-agent.path` ve `kyr-agent.service` birimlerinde `StartLimitIntervalSec=0` vardır; `process` modu kilidi en çok 900 sn bekler, `git fetch`/`pull` `KYR_GIT_TIMEOUT` (varsayılan 300 sn) ile sınırlıdır.

## 11. Yönetim komutları

```bash
sudo kyr-admin reset-password <kullanıcı>   # yeni rastgele parola yazdırır
sudo kyr-admin reset-totp <kullanıcı>       # 2FA'yı sıfırlar
sudo kyr-admin hash-password                # bcrypt hash üretir (stdin'den parola)
```

`kyr-admin`, `kyr.env`'i okuyup etkin sürümün `api` ikilisini çağırır; yalnız root çalıştırabilir.
