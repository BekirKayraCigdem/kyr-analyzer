# Sunucu Kurulumu (Ubuntu 24.04)

kyr-analyzer'ı yeni bir sunucuya kurmak için host hazırlığı. Komutlar `sudo` yetkili kullanıcıyla çalıştırılır.

Bu adımların tamamı (Docker, sysctl, conntrack zamanlayıcısı, host ajanı, klonlama, `.env`, parola, isteğe bağlı HTTPS (`--tls internal|acme --domain ... --email ...`), başlatma) repo kökündeki `install.sh` ile otomatik yapılır: `sudo bash install.sh git@github.com:<kullanici>/<repo>.git` (bkz. README "Kurulum"); betik `userland-proxy: false` eklemek gerekirse Docker daemon'ını yeniden başlatır ve bu, sunucudaki tüm konteynerleri yeniden başlatır. Aşağıdakiler elle kurulum içindir.

İşletim (güncelleme, sorun giderme) için README "İşletim" bölümüne, yedekleme için `docs/backup.md`'ye bakın.

## 1. Docker CE + Compose plugin

```bash
sudo apt-get update
sudo apt-get install -y ca-certificates curl acl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable" | sudo tee /etc/apt/sources.list.d/docker.list
sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker "$USER"
sudo systemctl enable --now docker
```

Grup üyeliğinin geçerli olması için oturumu kapatıp yeniden açın. Doğrulama:

```bash
docker run --rm hello-world
docker compose version
```

## 2. Go (yalnızca geliştirme/test için)

İmajlar Go'yu kendi içinde derler; host'ta Go yalnızca testleri çalıştırmak için gerekir. `make test` yarış dedektörüyle (`-race`) çalışır ve bunun için cgo/gcc gerekir:

```bash
sudo apt-get install -y gcc
```

```bash
curl -fsSL https://go.dev/dl/go1.27.4.linux-amd64.tar.gz -o /tmp/go.tgz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tgz
echo 'export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin' | sudo tee /etc/profile.d/go.sh
```

```bash
/usr/local/go/bin/go version
```

## 3. UDP tampon ayarları (sysctl)

```bash
sudo ln -sf /opt/kyr-analyzer/deploy/host/99-kyr-analyzer.conf /etc/sysctl.d/99-kyr-analyzer.conf
sudo sysctl --system
```

```bash
sysctl net.core.rmem_max
```

Beklenen: `net.core.rmem_max = 33554432`

## 4. Güvenlik duvarı (UFW açıksa)

Not: Docker'ın yayınladığı portlar (514/udp, 514/tcp, 601/tcp) iptables'ta UFW kurallarından önce işlenir, yani UFW bu portları **engellemez**. Kaynak kısıtlaması gerekiyorsa `DOCKER-USER` zincirine kural ekleyin (ör. `sudo iptables -I DOCKER-USER -p udp --dport 514 ! -s <FortiGate-IP> -j DROP`) veya ağ seviyesinde filtreleyin. Aşağıdaki UFW kuralları host üzerindeki diğer servisler içindir.

```bash
sudo ufw allow 22/tcp
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp   # yalnızca KYR_TLS_MODE=internal/acme ise
sudo ufw allow 514/udp
sudo ufw allow 514/tcp
sudo ufw allow 601/tcp
```

## 5. Docker userland proxy kapatma (gerçek kaynak IP için)

Docker varsayılan olarak UDP yayınlanan portlar için `docker-proxy` kullanır; bu durumda collector tüm paketleri bridge ağ geçidinden (`172.18.0.1`) gelmiş görür ve `devices.source_ip` gerçek FortiGate adresini taşımaz. Kapatmak için:

```bash
echo '{"userland-proxy": false}' | sudo tee /etc/docker/daemon.json
sudo systemctl restart docker
```

(Dosya zaten varsa anahtarı mevcut JSON'a ekleyin.) Ardından `make up` ile yığını yeniden başlatın.

Önemli: FortiGate sürekli aynı kaynak/hedef portla UDP gönderdiği için çekirdekteki eski conntrack kaydı (docker-proxy'ye giden) yaşamaya devam eder ve kaynak IP düzelmez. Ayardan sonra UDP 514 kayıtlarını silin:

```bash
sudo apt-get install -y conntrack
sudo conntrack -D -p udp --dport 514
```

Doğrulama: `make ch Q="SELECT devid, source_ip FROM devices FINAL"` gerçek FortiGate adresini göstermeli.

**Kalıcı koruma (önerilir):** Aynı sorun collector konteyneri her yeniden oluşturulduğunda (`make up` sonrası imaj değişikliği) ve sunucu açılışında da yaşanır: Docker'ın DNAT kuralı birkaç saniye yokken gelen UDP paketleri NAT'sız bir conntrack kaydı açar, trafik kesilmediği için kayıt hiç düşmez ve FortiGate logları konteynere ulaşmaz. `kyr-conntrack-fix` zamanlayıcısı bu bayat kayıtları dakikada bir temizler:

```bash
sudo cp /opt/kyr-analyzer/deploy/host/kyr-conntrack-fix.service /opt/kyr-analyzer/deploy/host/kyr-conntrack-fix.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now kyr-conntrack-fix.timer
```

```bash
systemctl list-timers kyr-conntrack-fix.timer
```

## 6. ClickHouse sistem log tabloları

`deploy/clickhouse/config.d/system_logs.xml` sistem log tablolarına 3 günlük TTL verir ve `processors_profile_log`, `query_views_log`, `opentelemetry_span_log`, `session_log`, `query_thread_log`, `trace_log`'u kapatır; `kyr.xml` sunucu log dosyalarını 3 x 100M ile sınırlar. TTL yalnızca yeni oluşturulan tabloya uygulanır: ayar değiştikten sonra ClickHouse eski tabloyu `<ad>_0` (`_1`, ...) adıyla kenara alır ve yenisini açar (yükseltmeden sonra `query_log_0`, `part_log_0`, `metric_log_0`, `text_log_0` ... gibi tabloların görünmesi beklenen davranıştır; yeni TTL bunlara uygulanmaz, elle silin). Kenara alınan tablolar ve kapatılan tablolar artık yazılmaz; silinebilir:

```bash
make ch Q="SELECT name FROM system.tables WHERE database='system' AND match(name, '_log(_[0-9]+)?$') ORDER BY name"
make ch Q="DROP TABLE IF EXISTS system.query_log_0"   # her artık tablo için
```

## 7. Host ajanı (panelden güncelleme ve yedek)

Panelin "Güncelleme" sayfası ve "Yedekler" bölümü, host'ta çalışan `kyr-agent` ile konuşur: API `data/agent/requests/` dizinine istek dosyası yazar, `kyr-agent.path` birimi bunu görünce `kyr-agent.sh process` çalışır (güncelleme, denetim, yedek). `kyr-agent-check.timer` her 6 saatte bir yeni sürüm denetimi yapar ve ajanın canlı olduğunu `status.json`'a yazar. `install.sh` bunların hepsini kurar; mevcut bir sunucuda elle kurulum:

```bash
# 1) Yapılandırma (KYR_GIT_USER: depo sahibi; deploy anahtarı onun ~/.ssh dizininde olmalı)
sudo install -d -m 0755 /etc/kyr-analyzer
sudo install -m 0644 /opt/kyr-analyzer/deploy/host/agent.env.example /etc/kyr-analyzer/agent.env
sudoedit /etc/kyr-analyzer/agent.env          # KYR_DIR ve KYR_GIT_USER'i düzeltin

# 2) Paylaşılan dizin: requests/ API'nin UID'ine (compose api.user, bugün 1000) ait olmalı.
#    Bunu api konteyneri yeni compose ayarıyla başlamadan ÖNCE yapın; yoksa Docker dizini
#    root'a ait oluşturur ve panel iş kuyruğa yazamaz (düzeltme: sudo chown 1000:1000 data/agent/requests).
cd /opt/kyr-analyzer
sudo mkdir -p data/agent/requests data/agent/jobs data/agent/exports data/geoip
sudo chmod 0755 data/agent data/agent/requests data/agent/jobs data/agent/exports
sudo chown 1000:1000 data/agent/requests data/geoip   # data/geoip: IP veritabanı (DB-IP), yalnız API yazar

# 3) Birimler (<KYR_DIR> yer tutucusu depo yolu ile değiştirilir)
for u in kyr-agent.service kyr-agent.path kyr-agent-check.service kyr-agent-check.timer; do
  sed "s#<KYR_DIR>#/opt/kyr-analyzer#g" deploy/host/$u | sudo tee /etc/systemd/system/$u >/dev/null
done
sudo systemctl daemon-reload
sudo systemctl enable --now kyr-agent.path kyr-agent-check.timer

# 4) API'nin yeni compose ayarıyla (./data/agent:/data/agent) yeniden oluşturulması
docker compose up -d --no-deps --force-recreate api
```

Kurulumdan sonra bir kez `sudo systemctl start kyr-agent-check.service` çalıştırın; `status.json` oluşmalı (aksi halde ajan en geç 2 dakika içinde yazar). Doğrulama:

```bash
systemctl list-timers kyr-agent-check.timer
python3 -m json.tool data/agent/status.json | head -20
journalctl -u kyr-agent.service -u kyr-agent-check.service -n 30
```

Ajan yalnızca sabit işleri (`check`, `update`, `backup`, `archive-prune`) çalıştırır; git komutlarını `KYR_GIT_USER` ile, `docker compose`, `make backup` ve `make archive-prune`'u root ile çalıştırır. `archive-prune` yalnız panelden/janitor'dan silinmiş işaretlenen logs arşivlerinin (`data/clickhouse/backups/archive/logs-<YYYYMMDD>.zip`) dosyalarını kaldırır; başka hiçbir dosyaya dokunmaz. İş günlükleri `data/agent/jobs/<id>.log` altındadır.

Güvenlik notları:

- **`KYR_GIT_USER` bu sunucuda fiilen root yetkisindedir.** Ajan root olarak depodaki `deploy/host/kyr-agent.sh` dosyasını çalıştırır ve `git pull` ile gelen kodu root olarak derler; depoya yazabilen kullanıcı root olarak komut çalıştırabilir. Bu kullanıcıyı yalnız sunucu yöneticisine verin (install.sh kurulumlarında depo ve kullanıcı root'tur).
- Ajan her çalışmada `data/agent`, `data/agent/jobs` ve `data/agent/exports` dizinlerini `root:root` yapar; yalnız `requests/` API'nin UID'ine ait kalır. `status.json` geçici dosyası symlink izlenmeden açılır.
- Panelden alınan yedek, `data/clickhouse/backups/` içindeki zip'e sabit bağ (hardlink) olarak `exports/`'a konur; ek disk kullanmaz. Sabit bağ kurulamazsa kopya yalnızca boş yer zip boyutu + 1 GiB'tan fazlaysa yapılır, aksi halde iş "yedek kopyası için boş disk yetersiz" hatasıyla biter.
- `kyr-agent.path` ve `kyr-agent.service` birimlerinde `StartLimitIntervalSec=0` vardır; `process` modu kilidi en çok 900 sn bekler, `git fetch`/`pull` `KYR_GIT_TIMEOUT` (varsayılan 300 sn) ile sınırlıdır. Bu birimleri daha önce kurduysanız yukarıdaki 3. adımı yeniden çalıştırıp `sudo systemctl daemon-reload` yapın.
