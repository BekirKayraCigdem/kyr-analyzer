# Doğrulama ve ölçüm kayıtları

Geçmiş fazların doğrulama ve ölçüm kayıtlarıdır (bir kısmı Docker kurulumu döneminde alınmıştır). Kurulum ve işletim için [README](../README.md).

## Replay ile doğrulama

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

## Faz 7 doğrulaması

Sonuçlar canlı doğrulamadan sonra doldurulacaktır.

| Test | Beklenen | Sonuç |
|---|---|---|
| Ajan kurulumu (`kyr-agent.path`, `kyr-agent-check.timer`, `agent/requests` sahipliği) ve `status.json` | ajan 2 dk içinde `status.json` yazar | kullanıcı onayı / canlı doğrulama bekliyor |
| Panelden "Denetle" | kurulu/uzak sürüm ve commit listesi görünür | kullanıcı onayı / canlı doğrulama bekliyor |
| GitHub'a küçük commit itip panelden "Güncelle", 1000 EPS TCP yükü altında | güncelleme başarılı, gönderilen = sayılan (kayıpsız) | kullanıcı onayı / canlı doğrulama bekliyor |
| `registered` moduna geçiş | 192.168.1.254 reddedilir, Kayıtsız göndericiler'de görünür, `rejected` artar | kullanıcı onayı / canlı doğrulama bekliyor |
| `auto` moduna dönüş | loglar yeniden saklanır | kullanıcı onayı / canlı doğrulama bekliyor |
| Panelden yedek alma ve indirme | zip `agent/exports/` altında, indirilir | kullanıcı onayı / canlı doğrulama bekliyor |
| `KYR_TLS_MODE=internal` ile giriş | HTTPS üzerinden giriş, `Secure` çerez | kullanıcı onayı / canlı doğrulama bekliyor |

## Faz 9 doğrulaması (2026-12-15)

| Test | Beklenen | Sonuç |
|---|---|---|
| Migration 0014 | `user_prefs` tablosu | uygulandı |
| Kayıtsız kullanıcı | `GET /api/me/prefs/overview` → `{"data":null}`, varsayılan düzen | `null`; sayfa önceki Genel Bakış ile aynı |
| Düzen kaydetme | `PUT` 204, `GET` aynı JSON | 204; aynı JSON döndü (5 widget: özet, sistem, log kategorileri, en çok uygulama kategorisi, son loglar) |
| Geçersiz düzen | `400` | bilinmeyen widget türüyle `400` |
| Varsayılana dön | `DELETE` 204, sonra `null` | 204; `null` |
| Log akışı | kesintisiz, collector hatasız | kesintisiz; collector WARN/ERROR yok |

## Faz 8 doğrulaması (2026-12-15)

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

## Faz 6 ölçümleri (2026-12-10)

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

