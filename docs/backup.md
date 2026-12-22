# Yedekleme ve geri yükleme

ClickHouse'un yerleşik `BACKUP` / `RESTORE` komutları kullanılır. Yedekler tek bir `.zip` dosyasıdır ve
`/var/lib/clickhouse/backups/` altına yazılır (ClickHouse `backups` diski; tanım:
`deploy/clickhouse/config.d/backups.xml`). Dizin `clickhouse` kullanıcısına aittir; komutlar `sudo` ile
`/opt/kyr-analyzer` içinde çalıştırılır (`make`, ClickHouse parolasını `/etc/kyr-analyzer/kyr.env`'den okur).

## Yedeğe neler girer

- `kyr` veritabanındaki tüm tablolar: olaylar, ayarlar (`settings`), cihazlar (`devices`), kullanıcılar, kullanıcıların Genel Bakış widget düzenleri (`user_prefs`), arşiv kayıtları (`archives`) ve diğerleri.

## Neler girmez

- GeoIP sözlükleri (`geo_country_dict`, `geo_asn_dict`) ve `geo_*_stage` tabloları: sözlük DDL'i ClickHouse bağlantı parolasını içerir (ClickHouse kaynağı kullanıcı/parolasız çalıştırmaz), bu yüzden `BACKUP ... EXCEPT TABLES` ile dışlanır; stage tabloları ise önceki kopyadır. `geo_country` ve `geo_asn` yedeğe girer. Sözlükleri API her açılışta yeniden kurar: `make restore` api'yi durdurup yeniden başlattığı için sözlükler restore sonrası kendiliğinden yeniden kurulur; RESTORE'u elle yaparsanız API'yi yeniden başlatın (`sudo systemctl restart kyr-api`), aksi halde geo sütunları 503 verir.
- `/var/lib/kyr-analyzer/geoip/tmp` ve indirilen `country.csv.gz` / `asn.csv.gz`: başarılı içe aktarmadan sonra silinir; yedeklenmez.
- `/etc/kyr-analyzer/kyr.env`: sırlar (ClickHouse parolası, yönetici parola hash'i) içerir. Ayrıca yedekleyin ve gizli tutun. ClickHouse kullanıcıları `/etc/clickhouse-server/users.d/kyr.xml`'de (parolanın SHA-256 özetiyle) tanımlıdır; `install.sh` bu dosyayı yalnız yoksa `kyr.env`'deki parolayla üretir.
- `/var/lib/kyr-analyzer/spool`: collector'ın henüz ClickHouse'a yazılmamış geçici kuyruğu.
- Caddy TLS sertifikaları (`/var/lib/caddy`): yeni sunucuda yeniden alınır/üretilir (`internal` modunda yeni kök sertifika istemcilere yeniden eklenmelidir).
- `/var/lib/kyr-analyzer/alerts/config.json` (uyarı kuralları, Telegram bot anahtarı ve SMTP parolası): gizli bilgi içerdiği için `make backup` yedeğine girmez. Yeni sunucuda Ayarlar > Uyarılar sekmesinden yeniden girin ya da dosyayı güvenli biçimde kendiniz taşıyın (izin 0600, sahip `kyr`).
- `/var/lib/kyr-analyzer/geoip` (DB-IP dosyaları: `city.mmdb`, `state.json`): `make backup` yalnız `kyr` veritabanını yedekler. Gerekirse Ayarlar > "IP veritabanı" bölümünden "Şimdi güncelle" ile (ya da otomatik güncelleme açıksa en geç 6 saat içinde, güncel değilse) yeniden indirilir. Ülke ve ASN satırları (`geo_country`, `geo_asn`) `kyr` içinde olduğundan yedekle gelir; geri yükleme yalnız `kyr` veritabanına dokunur, aynı sunucuda `geoip` dizini olduğu gibi kalır. Yeni sunucuda `state.json` yoktur, üç küme de (ülke, ASN, şehir) yeniden indirilir. Aynı sunucuda eski bir yedek yüklenirse `state.json` güncel sürümü gösterebilir ve otomatik güncelleme tetiklenmez; tablolar eskiyse "Şimdi güncelle" kullanın.
- `/var/lib/clickhouse/backups/archive/`: janitor'ün logs arşiv dosyaları (`logs-<YYYYMMDD>.zip`). `archives` tablosundaki kayıtlar yedeğe girer, dosyalar girmez; sunucu taşırken bu dizini de kopyalayın.

## Panelden yedek

Host ajanı kuruluysa (`install.sh` kurar; elle: `deploy/host/INSTALL.md`) Ayarlar > Yedekler sekmesinden (yalnız `yonetici`) "Şimdi yedek al" ajana `make backup KEEP=7` çalıştırtır ve oluşan zip'i `/var/lib/kyr-analyzer/agent/exports/` altına sabit bağ (hardlink) olarak koyar; ikisi aynı dosya sistemindeyse ek disk kullanmaz (en yeni `KYR_KEEP_EXPORTS` tanesi, varsayılan 7, tutulur). Sabit bağ kurulamazsa (ör. `/var/lib/clickhouse` ayrı diskte) kopya ancak boş yer zip boyutu + 1 GiB'tan fazlaysa yapılır; değilse iş "yedek kopyası için boş disk yetersiz" hatasıyla biter. "İndir" (`GET /api/backups/{name}`) zip'i tarayıcıya verir; yedek tüm veriyi içerdiğinden yalnız `yonetici` indirebilir. Geri yükleme panelden yapılmaz; aşağıdaki `make restore` komut satırında kalır.

## Hedefler

| Komut | Ne yapar |
|---|---|
| `sudo make backup` | `kyr-YYYYMMDD-HHMMSS.zip` yedeği alır; en yeni `KEEP` (varsayılan 7) tanesini bırakıp eskileri siler. Boş disk, veritabanının diskteki boyutundan azsa `boş disk yedek için yetersiz` hatasıyla durur. |
| `sudo make backup KEEP=14` | Saklanacak yedek sayısını değiştirir. |
| `sudo make backups` | Mevcut yedekleri listeler. |
| `sudo make restore NAME=kyr-....zip CONFIRM=yes` | Yedeği geri yükler (aşağıya bakın). |

Yedekleri ClickHouse sunucusu yazar; `make backup` ile alınan yedekler için `chown` gerekmez (yalnızca dışarıdan kopyalanan dosyalar için gerekir, aşağıya bakın).

Düzenli yedek için örnek cron satırı (`sudo crontab -e`, her gece 03:00):

```
0 3 * * * make -C /opt/kyr-analyzer backup >> /var/log/kyr-backup.log 2>&1
```

## Geri yükleme

```
cd /opt/kyr-analyzer
sudo make backups
sudo make restore NAME=kyr-20261210-030000.zip CONFIRM=yes
```

`restore` sırasıyla: yedek adını doğrular, `CONFIRM=yes` ister, dosyanın varlığını denetler, `kyr-collector` ve
`kyr-api` servislerini durdurur, **mevcut `kyr` veritabanını siler**, yedeği yükler ve servisleri yeniden başlatır.
Geri yükleme süresince log toplama durur; gelen syslog verisi bu aralıkta kaybolabilir (UDP) veya
gönderen cihazda birikir (TCP reliable).

### Yeni sunucuya taşıma

1. Yeni sunucuya tek komutla kurun (docs/teknik.md "Kurulum (tek komut)"). Yedek ClickHouse parolasını içermez; yeni
   sunucunun kendi parolası kalabilir.
2. Yedek zip dosyasını kopyalayın ve sahipliğini ayarlayın:
   `sudo install -o clickhouse -g clickhouse -m 0640 kyr-....zip /var/lib/clickhouse/backups/`
3. `sudo make -C /opt/kyr-analyzer restore NAME=kyr-....zip CONFIRM=yes`

Docker kurulumundan aynı sunucuda geçiş için docs/teknik.md "Docker kurulumundan geçiş" bölümüne bakın.

### Geri yükleme başarısız olursa

`stop`, `DROP` veya `RESTORE` adımlarından biri hata verirse `make restore` durumu yazdırıp hata koduyla çıkar.
`kyr-collector` ve `kyr-api` bilerek **otomatik başlatılmaz**: `kyr` veritabanı silinmiş olabilir ve yarım şemaya veri
yazılmasını istemeyiz. Servis kapalıyken UDP logları kaybolur; TCP gönderenlerin logları cihazda birikir.

1. Hata mesajını okuyun (örn. bozuk zip, disk dolu) ve nedeni giderin.
2. Başka bir yedekle tekrar deneyin: `sudo make restore NAME=<başka yedek> CONFIRM=yes` (mevcut `kyr` yeniden silinir, sorun değil).
3. Hiç yedek işe yaramıyorsa boş şemayla devam edin: `sudo systemctl start kyr-collector kyr-api`
   (şema migration ile yeniden kurulur; eski veri geri gelmez).

## Yedekleri sunucu dışına kopyalama

Yedekler verilerle **aynı diskte** durur: disk bozulursa veya sunucu kaybolursa yedekler de gider. Bu
nedenle düzenli olarak başka bir makineye kopyalayın (dizin `clickhouse` kullanıcısına ait olduğundan `sudo` gerekir):

```
sudo rsync -a /var/lib/clickhouse/backups/ user@host:/yedekler/kyr/
```

`/etc/kyr-analyzer/kyr.env` dosyasını da ayrıca ve güvenli biçimde saklayın.

## Disk kullanımı

Yedekler disk tavanının (`retention.disk_cap_gb`) dışında yer kaplar; her yedek, veritabanının
sıkıştırılmış boyutuna yakındır. `KEEP` kadar yedek tutulduğu için boş disk bu oranda azalır. `make backup`
yeni yedekten önce yeterli boş yer olup olmadığını denetler, ancak `KEEP` değerini disk boyutuna göre
siz seçmelisiniz.
