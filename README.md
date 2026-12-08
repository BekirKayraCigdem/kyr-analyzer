# kyr-analyzer

FortiGate syslog analizörü: Go collector syslog'u alır, ClickHouse'a yazar. Docker Compose ile `/opt/kyr-analyzer` altında kalıcı çalışır.

## Kurulum

```
cp .env.example .env        # CLICKHOUSE_PASSWORD'u değiştirin: openssl rand -hex 16
mkdir -p data/{clickhouse,spool,caddy,logs}
make up
make ch Q="SELECT version(), currentDatabase()"
```

## Make hedefleri

`up`, `down`, `logs`, `ps`, `test`, `test-integration`, `ch` (Q boşsa etkileşimli clickhouse-client).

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
| Yük TCP octet, 5000 EPS, 120 sn | 599.950 | 599.950 | eşit; collector RSS en çok 168 MiB, ClickHouse en çok 862 MiB |
| Yük UDP, 5000 EPS, 60 sn | 299.950 | 299.950 | eşit; udp_kernel_drops=0 |

Bilinen sınır: planlı yeniden başlatmada en fazla 1 satır (ölçüm; kabul eşiği %0,1). Syslog TCP'de uygulama seviyesinde onay yoktur; replay yazamadığı satırı `sent`'e saymaz, 1 sn aralıkla yeniden bağlanıp sonraki satırla devam eder.

Test verisi temizliği (yalnızca `FGTREPLAY%`):

```
ALTER TABLE <logs|events_1m|events_1h|talkers_1h|apps_1h|countries_1h|threats_1h|devices> DELETE WHERE devid LIKE 'FGTREPLAY%' SETTINGS mutations_sync = 2
```

Sunucu yeniden başlatma testi kullanıcı onayı ile ayrıca yapılacaktır.

Not (istatistik): ClickHouse kesintisinde `collector_stats` yazımı başarısız olurdu ve o penceredeki delta kalıcı olarak kayboluyordu. Düzeltme: yazılamayan deltalar bellekte birikir, ilk başarılı yazımda tüm kesinti penceresi tek satır olarak gider. Canlı doğrulama (35 sn kesinti, gerçek FortiGate trafiği): `collector_stats` toplam `received` = 28, aynı pencerede `logs` satırı = 28 (`received_at` aralığı). Bilinen sınır: collector kesinti sırasında yeniden başlarsa bellekteki birikmiş delta kaybolur (loglar spool'da güvende kalır, yalnızca sayaç satırı eksik olur).
