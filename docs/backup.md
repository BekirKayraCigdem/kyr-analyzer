# Yedekleme ve geri yükleme

ClickHouse'un yerleşik `BACKUP` / `RESTORE` komutları kullanılır. Yedekler tek bir `.zip` dosyasıdır ve
konteyner içinde `/var/lib/clickhouse/backups/` altına yazılır. Bu dizin mevcut veri hacminin içindedir;
ana makinede `data/clickhouse/backups/` olarak görünür. Ek bir volume gerekmez
(disk tanımı: `deploy/clickhouse/config.d/backups.xml`).

## Yedeğe neler girer

- `kyr` veritabanındaki tüm tablolar: olaylar, ayarlar (`settings`), cihazlar (`devices`) ve diğerleri.

## Neler girmez

- `.env`: sırlar (parolalar, yönetici parola hash'i) içerir. Ayrıca yedekleyin ve gizli tutun.
- `data/spool`: collector'ın henüz ClickHouse'a yazılmamış geçici kuyruğu.
- `data/caddy` (TLS sertifikaları) ve `data/logs`.

## Hedefler

| Komut | Ne yapar |
|---|---|
| `make backup` | `kyr-YYYYMMDD-HHMMSS.zip` yedeği alır; en yeni `KEEP` (varsayılan 7) tanesini bırakıp eskileri siler. Boş disk, veritabanının diskteki boyutundan azsa `boş disk yedek için yetersiz` hatasıyla durur. |
| `make backup KEEP=14` | Saklanacak yedek sayısını değiştirir. |
| `make backups` | Mevcut yedekleri listeler. |
| `make restore NAME=kyr-....zip CONFIRM=yes` | Yedeği geri yükler (aşağıya bakın). |

`data/clickhouse/` dizini ClickHouse konteynerinin kullanıcısına (uid 101) aittir ve ana makine kullanıcısı
okuyamaz; bu yüzden listeleme ve silme işlemleri konteyner içinden yapılır. Dizin ClickHouse tarafından
oluşturulur, elle `chown` gerekmez.

Düzenli yedek için örnek cron satırı (her gece 03:00):

```
0 3 * * * cd /opt/kyr-analyzer && make backup >> /var/log/kyr-backup.log 2>&1
```

## Geri yükleme

```
make backups
make restore NAME=kyr-20261210-030000.zip CONFIRM=yes
```

`restore` sırasıyla: yedek adını ve dosyanın varlığını doğrular, `CONFIRM=yes` ister, `collector` ve `api`
servislerini durdurur, **mevcut `kyr` veritabanını siler**, yedeği yükler ve servisleri yeniden başlatır.
Geri yükleme süresince log toplama durur; gelen syslog verisi bu aralıkta kaybolabilir (UDP) veya
gönderen cihazda birikir (TCP reliable).

### Yeni sunucuya taşıma

1. Depoyu yeni sunucuya alın ve eski sunucudaki `.env` dosyasını kopyalayın.
2. Yedek zip dosyasını yeni sunucuda `data/clickhouse/backups/` altına koyun ve sahipliğini ayarlayın:
   `sudo chown 101:101 data/clickhouse/backups/kyr-....zip`
3. `make up` ile yığını başlatın (ClickHouse'un açılıp `kyr` şemasını oluşturmasını bekleyin).
4. `make restore NAME=kyr-....zip CONFIRM=yes`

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
