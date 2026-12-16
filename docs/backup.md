# Yedekleme ve geri yükleme

ClickHouse'un yerleşik `BACKUP` / `RESTORE` komutları kullanılır. Yedekler tek bir `.zip` dosyasıdır ve
konteyner içinde `/var/lib/clickhouse/backups/` altına yazılır. Bu dizin mevcut veri hacminin içindedir;
ana makinede `data/clickhouse/backups/` olarak görünür. Ek bir volume gerekmez
(disk tanımı: `deploy/clickhouse/config.d/backups.xml`).

## Yedeğe neler girer

- `kyr` veritabanındaki tüm tablolar: olaylar, ayarlar (`settings`), cihazlar (`devices`), kullanıcıların Genel Bakış widget düzenleri (`user_prefs`) ve diğerleri.

## Neler girmez

- GeoIP sözlükleri (`geo_country_dict`, `geo_asn_dict`) ve `geo_*_stage` tabloları: sözlük DDL'i ClickHouse bağlantı parolasını içerir (ClickHouse kaynağı kullanıcı/parolasız çalıştırmaz), bu yüzden `BACKUP ... EXCEPT TABLES` ile dışlanır; stage tabloları ise önceki kopyadır. `geo_country` ve `geo_asn` yedeğe girer. Sözlükleri API her açılışta yeniden kurar: `make restore` api'yi durdurup yeniden başlattığı için sözlükler restore sonrası kendiliğinden yeniden kurulur; RESTORE'u elle yaparsanız API'yi yeniden başlatın, aksi halde geo sütunları 503 verir.
- `data/geoip/tmp` ve indirilen `country.csv.gz` / `asn.csv.gz`: başarılı içe aktarmadan sonra silinir; yedeklenmez.

- `.env`: sırlar (parolalar, yönetici parola hash'i) içerir. Ayrıca yedekleyin ve gizli tutun.
- `data/spool`: collector'ın henüz ClickHouse'a yazılmamış geçici kuyruğu.
- `data/caddy` (TLS sertifikaları) ve `data/logs`.
- `data/alerts/config.json` (uyarı kuralları, Telegram bot anahtarı ve SMTP parolası): gizli bilgi içerdiği için `make backup` yedeğine girmez. Yeni sunucuda Ayarlar > Uyarılar sekmesinden yeniden girin ya da dosyayı güvenli biçimde kendiniz taşıyın (izin 0600, sahip 1000:1000).
- `data/geoip` (DB-IP dosyaları: `city.mmdb`, `state.json`): `make backup` yalnız `kyr` veritabanını yedekler. Gerekirse Ayarlar > "IP veritabanı" bölümünden "Şimdi güncelle" ile (ya da otomatik güncelleme açıksa en geç 6 saat içinde, güncel değilse) yeniden indirilir. Ülke ve ASN satırları (`geo_country`, `geo_asn`) `kyr` içinde olduğundan yedekle gelir; geri yükleme yalnız `kyr` veritabanına dokunur, aynı sunucuda `data/geoip` olduğu gibi kalır. Yeni sunucuda `state.json` yoktur, üç küme de (ülke, ASN, şehir) yeniden indirilir. Aynı sunucuda eski bir yedek yüklenirse `state.json` güncel sürümü gösterebilir ve otomatik güncelleme tetiklenmez; tablolar eskiyse "Şimdi güncelle" kullanın.

## Panelden yedek

Host ajanı kuruluysa (`deploy/host/INSTALL.md` bölüm 7) Ayarlar > Yedekler sekmesinden (yalnız `yonetici`) "Şimdi yedek al" ajana `make backup KEEP=7` çalıştırtır ve oluşan zip'i `data/agent/exports/` altına sabit bağ (hardlink) olarak koyar; ek disk kullanmaz (en yeni `KYR_KEEP_EXPORTS` tanesi, varsayılan 7, tutulur). Sabit bağ kurulamazsa kopya ancak boş yer zip boyutu + 1 GiB'tan fazlaysa yapılır; değilse iş "yedek kopyası için boş disk yetersiz" hatasıyla biter. "İndir" (`GET /api/backups/{name}`) zip'i tarayıcıya verir; yedek tüm veriyi içerdiğinden yalnız `yonetici` indirebilir. Geri yükleme panelden yapılmaz; aşağıdaki `make restore` komut satırında kalır.

## Hedefler

| Komut | Ne yapar |
|---|---|
| `make backup` | `kyr-YYYYMMDD-HHMMSS.zip` yedeği alır; en yeni `KEEP` (varsayılan 7) tanesini bırakıp eskileri siler. Boş disk, veritabanının diskteki boyutundan azsa `boş disk yedek için yetersiz` hatasıyla durur. |
| `make backup KEEP=14` | Saklanacak yedek sayısını değiştirir. |
| `make backups` | Mevcut yedekleri listeler. |
| `make restore NAME=kyr-....zip CONFIRM=yes` | Yedeği geri yükler (aşağıya bakın). |

`data/clickhouse/` dizini ClickHouse konteynerinin kullanıcısına (uid 101) aittir ve ana makine kullanıcısı
okuyamaz; bu yüzden listeleme ve silme işlemleri konteyner içinden yapılır. Dizin ClickHouse tarafından
oluşturulur; `make backup` ile alınan yedekler için elle `chown` gerekmez (yalnızca dışarıdan kopyalanan dosyalar için gerekir, aşağıya bakın).

Düzenli yedek için örnek cron satırı (her gece 03:00):

```
0 3 * * * cd /opt/kyr-analyzer && make backup >> /var/log/kyr-backup.log 2>&1
```

## Geri yükleme

```
make backups
make restore NAME=kyr-20261210-030000.zip CONFIRM=yes
```

`restore` sırasıyla: yedek adını doğrular, `CONFIRM=yes` ister, dosyanın varlığını denetler, `collector` ve `api`
servislerini durdurur, **mevcut `kyr` veritabanını siler**, yedeği yükler ve servisleri yeniden başlatır.
Geri yükleme süresince log toplama durur; gelen syslog verisi bu aralıkta kaybolabilir (UDP) veya
gönderen cihazda birikir (TCP reliable).

### Yeni sunucuya taşıma

1. Depoyu yeni sunucuya alın ve eski sunucudaki `.env` dosyasını kopyalayın.
2. `make up` ile yığını başlatın (ClickHouse'un açılıp `kyr` şemasını oluşturmasını bekleyin).
   `data/clickhouse/backups/` dizini ClickHouse ilk açıldığında oluşur.
3. Yedek zip dosyasını kopyalayın ve sahipliğini ayarlayın (dizin uid 101'e ait olduğundan `sudo` gerekir):
   `sudo cp kyr-....zip data/clickhouse/backups/ && sudo chown 101:101 data/clickhouse/backups/kyr-....zip`
4. `make restore NAME=kyr-....zip CONFIRM=yes`

### Geri yükleme başarısız olursa

`stop`, `DROP` veya `RESTORE` adımlarından biri hata verirse `make restore` durumu yazdırıp hata koduyla çıkar.
`collector` ve `api` bilerek **otomatik başlatılmaz**: `kyr` veritabanı silinmiş olabilir ve yarım şemaya veri
yazılmasını istemeyiz. Servis kapalıyken UDP logları kaybolur; TCP gönderenlerin logları cihazda birikir.

1. Hata mesajını okuyun (örn. bozuk zip, disk dolu) ve nedeni giderin.
2. Başka bir yedekle tekrar deneyin: `make restore NAME=<başka yedek> CONFIRM=yes` (mevcut `kyr` yeniden silinir, sorun değil).
3. Hiç yedek işe yaramıyorsa boş şemayla devam edin: `docker compose up -d collector api`
   (şema migration ile yeniden kurulur; eski veri geri gelmez).

## Yedekleri sunucu dışına kopyalama

Yedekler verilerle **aynı diskte** durur: disk bozulursa veya sunucu kaybolursa yedekler de gider. Bu
nedenle düzenli olarak başka bir makineye kopyalayın. `data/clickhouse/` uid 101'e ait olduğundan okumak için
`sudo` gerekir:

```
sudo rsync -a data/clickhouse/backups/ user@host:/yedekler/kyr/
```

`.env` dosyasını da ayrıca ve güvenli biçimde saklayın.

## Disk kullanımı

Yedekler `data/` altındaki disk tavanının (disk cap) dışında yer kaplar; her yedek, veritabanının
sıkıştırılmış boyutuna yakındır. `KEEP` kadar yedek tutulduğu için boş disk bu oranda azalır. `make backup`
yeni yedekten önce yeterli boş yer olup olmadığını denetler, ancak `KEEP` değerini disk boyutuna göre
siz seçmelisiniz.
