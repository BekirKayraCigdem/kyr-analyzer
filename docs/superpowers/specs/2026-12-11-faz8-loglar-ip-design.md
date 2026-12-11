# Faz 8 — Log sekmeleri ve IP bilgisi (tasarım)

Durum: kullanıcı onayı bekliyor (inşacı kontrolü yapıldı) · Tarih: 2026-12-11 · Dal: `faz-8`

## 1. Amaç ve neden

kyr-analyzer'ı başkalarının da kullanabileceği bir FortiGate log analizörü yapma hedefinin parçası (Faz 7 yönetim, Faz 8 bu belge, Faz 9 widget'lar, Faz 10 uyarılar). Kullanıcı iki şey istedi:

1. **Loglar sayfası FortiGate'teki gibi kategorilere ayrılsın** (trafik, VPN, güvenlik, sistem…). Bugün tek bir düz liste var; doğru kayda ulaşmak için elle süzgeç yazmak gerekiyor.
2. **Kaynak/hedef IP için sorgulama** — ülke, adres (şehir/bölge) ve kurum bilgisi. Kullanıcı hem tek bir IP'ye tıklayınca açılan bir **bilgi kartı**, hem de loglarda **ülke/kurum sütunları ve süzgeçleri** istedi ("ikisini de").

Başarı: yöneticinin bir şüpheli IP'yi iki tıkta tanıyabilmesi (nereden, kimin, bizde ne yapmış) ve VPN/güvenlik/sistem kayıtlarına tek tıkla gidebilmesi.

## 2. Hedefler, hedef dışı, karşı-hedefler

**Hedefler**
- Loglar sayfasında kategori sekmeleri, her sekmede o kategoriye uygun varsayılan sütunlar ve 24 saatlik sayı.
- DB-IP Lite tabanlı IP bilgisi: ülke, şehir/bölge, ASN + kurum; özel/ayrılmış IP ayrımı.
- IP bilgi kartı (Loglar, Tehditler, Genel bakış'taki her IP'den ve üst menüdeki "IP sorgula" kutusundan).
- Loglarda `ülke` ve `kurum (ASN)` sütunları ve bunlara göre süzme — **eski loglar dahil**.
- Veritabanının aylık otomatik güncellenmesi + internete kapalı kurulumlar için elle yükleme.

**Hedef dışı (bu faz)**
- Palo Alto ayrıştırma (kullanıcı erteledi); çözümlenmemiş satırlar yalnızca "Diğer" sekmesinde listelenir.
- Widget'lı Genel bakış (Faz 9), uyarılar (Faz 10).
- Dış tehdit istihbaratı servislerine otomatik sorgu (AbuseIPDB vb.) — yalnızca dışarıya **bağlantı** verilir, sunucu bu servislere istek atmaz.
- Reverse DNS / whois sorgusu.

**Karşı-hedefler (teknik olarak çalışsa bile başarısızlık sayılır)**
- Log toplama yolunu (collector) yavaşlatmak ya da log kaybı riskini artırmak. **Collector'a dokunulmaz.**
- ClickHouse'un bellek sınırını (sunucu RAM'inin %50'si; bu sunucuda ~3,9 GB) zorlamak.
- IP bilgisi yokken (veritabanı indirilmemiş, internet yok) sayfaların bozulması. Bilgi yoksa alanlar boş/"bilinmiyor" görünür, her şey çalışmaya devam eder.
- Kullanıcının IP'lerini/loglarını üçüncü taraflara göndermek. Sunucu dışarıya yalnızca DB-IP dosya indirmesi yapar; sorgulanan IP'ler hiçbir yere gitmez.

## 3. Bugünkü durum (keşif)

- `logs` tablosu `type`, `subtype`, `logid`, `srccountry`, `dstcountry` (FortiGate'in kendi ülke bilgisi), `srcip`/`dstip`/`transip`/`source_ip` (IPv6 tipinde, IPv4 eşlemeli) ve tanınmayan alanlar için `extra Map(String,String)` saklıyor. ORDER BY `(devid, type, ts)`.
- Canlı dağılım (2026-12-11): traffic/local 72k, traffic/forward 3,4k, event/system 1,6k, event/security-rating 48, event/user 3, unparsed 42k (Palo Alto). **VPN logu yok** (FortiGate'te VPN yok ya da loglaması kapalı).
- Trafik loglarında `dstcountry` dolu ("United States", "Reserved"…), event ve unparsed loglarda yok; şehir/kurum hiçbir yerde yok.
- Log API: `GET /api/logs` — `query.Parse` (`backend/internal/query/filter.go`) `type=` ve `f=alan:değer` (izinli alan listesi `allowedFields`) koşullarını kabul ediyor; `subtype` zaten izinli. Sütun seçimi `columns=` ile.
- `ips_1h` / `ips_1d` (migration 0009) IP başına saatlik/günlük özet (side src/dst, cnt, sessions, bayt) — IP kartının "bizde" bölümü için hazır kaynak.
- Sunucu: 8 GB RAM, 4 çekirdek, 69 GB boş disk. ClickHouse 26.3. Go bağımlılıkları bugün yalnızca `clickhouse-go` ve `x/crypto`.
- Host ajanı (Faz 7) yalnızca sabit işleri (check/update/backup) çalıştırıyor.

## 4. Yaklaşımlar

| | A) Sorgu anında zenginleştirme (**seçildi**) | B) Alım anında zenginleştirme |
|---|---|---|
| Nasıl | DB-IP verisi ClickHouse'a arama tablosu + sözlük olarak yüklenir; sorgular `dictGet` ile ülke/ASN okur | Collector her satırı yazarken IP'yi arar, yeni sütunlara yazar |
| Eski loglar | Hemen bilgi kazanır | Kazanmaz |
| Veri güncelliği | Aylık güncellemeyle tüm sonuçlar güncellenir | Logdaki bilgi eskide kalır |
| Collector | Dokunulmaz | Yeni bağımlılık, bellek, iş yükü, şema değişikliği |
| Eksi | Uzun aralıkta ülke/ASN süzgeci biraz daha yavaş | Hızlı süzme/sayım |

Kullanıcı **A**'yı seçti: eski loglarda çalışıyor ve log kaybetmeme önceliğine dokunmuyor. Sekmeler için tek makul yol var: mevcut `type`/`subtype` sütunlarına göre ön tanımlı süzgeçler.

## 5. Tasarım — Log sekmeleri

### 5.1 Sekmeler (kullanıcı onayladı)

```
[Tümü] [Trafik ▾ Forward/Local] [VPN] [Güvenlik] [Sistem] [Kullanıcı] [Diğer]
```

| Sekme | Süzgeç | Varsayılan sütunlar (öneri) |
|---|---|---|
| Tümü | yok (bugünkü davranış) | bugünkü varsayılanlar |
| Trafik | `type=traffic`; alt seçim Forward (`subtype=forward`) / Local (`subtype=local`) / hepsi | zaman, cihaz, kaynak IP, kaynak ülke, hedef IP, hedef ülke, hedef port, servis/uygulama, işlem, gönderilen/alınan bayt, politika |
| VPN | `type=event` ve `subtype=vpn` | zaman, cihaz, olay (`msg`/`action`), tünel adı, kullanıcı, uzak IP, durum |
| Güvenlik | `type=utm` (tüm alt türler: virus, webfilter, ips, app-ctrl, dns, ssl, anomaly…) ve `type=anomaly` | zaman, cihaz, alt tür, saldırı/virüs/URL, önem, işlem, kaynak IP, hedef IP |
| Sistem | `type=event` ve `subtype=system` | zaman, cihaz, seviye, logid, mesaj |
| Kullanıcı | `type=event` ve `subtype` ∈ {user, security-rating, diğer event alt türleri — vpn ve system hariç} | zaman, cihaz, alt tür, kullanıcı, mesaj |
| Diğer | `type=unparsed` | zaman, kaynak (gönderen IP), ham satır |

- Sekme, mevcut süzgeç çubuğunun üstünde bir **ön süzgeçtir**: kullanıcının eklediği süzgeçler, arama ve zaman aralığı sekme içinde aynen çalışır; sekme değişince kullanıcı süzgeçleri korunur.
- Sekme URL'de tutulur (`/logs?tab=vpn`), paylaşılabilir ve geri tuşuyla çalışır.
- Her sekme etiketinin yanında seçili cihaz/aralıktan bağımsız **son 24 saat sayısı** (ör. "VPN 0"). Kaynak: tek bir gruplu sayım sorgusu (`type, subtype` → sayı), 60 sn önbellek.
- Sütun seçici sekme başına ayrı hatırlanır (bugünkü yerel saklama anahtarına sekme adı eklenir). "Varsayılana dön" o sekmenin varsayılanına döner.
- VPN gibi `extra` haritasında duran alanlar (ör. `tunnelid`, `remip`, `xauthuser`, `vpntunnel`) sütun olarak seçilebilmeli. Mevcut sütun allowlist'i (`logColKinds`) yalnızca gerçek kolonları içeriyor; **sekmelerin ihtiyaç duyduğu sınırlı bir extra anahtar listesi** (ör. `extra.vpntunnel`, `extra.tunnelid`, `extra.remip`, `extra.tunneltype`, `extra.xauthuser`, `extra.status`) okunabilir/süzülebilir sütun olarak eklenir. Kesin anahtar listesi FortiOS log referansından inşacı tarafından belirlenir (§10).
- Boş sekme (bugün VPN) "Bu aralıkta VPN kaydı yok. FortiGate'te VPN olay loglamasının açık olduğundan emin olun." der.

## 6. Tasarım — IP bilgisi

### 6.1 Veri kaynağı: DB-IP Lite (kullanıcı onayladı)

- Üç ücretsiz veri seti: **country-lite**, **asn-lite**, **city-lite**. Lisans **CC BY 4.0** → arayüzde IP bilgisinin gösterildiği yerde "IP verisi: DB-IP.com" atfı (bağlantılı) zorunlu.
- Aylık yayınlanır (`dbip-<set>-lite-YYYY-MM.{csv,mmdb}.gz`, download.db-ip.com). İndirme adresleri ve biçimi inşacı tarafından doğrulanır (§10).

### 6.2 Nerede tutulur (benim önerim, kullanıcı onayladı: "ülke ve kurum bellekte, şehir yalnızca kartta")

- **Ülke ve ASN/kurum → ClickHouse.**
  - Tablolar: `geo_country(prefix String /*CIDR*/, country_code FixedString(2))`, `geo_asn(prefix String, asn UInt32, org String)` — tam şema inşacının; DB-IP aralık (başlangıç–bitiş) verir, `ip_trie` CIDR ister → içe aktarmada aralıklar CIDR'lere bölünür.
  - Sözlükler: `geo_country_dict`, `geo_asn_dict`, `LAYOUT(IP_TRIE)`, kaynağı yukarıdaki tablolar, `LIFETIME(0)` (yalnızca içe aktarmadan sonra `SYSTEM RELOAD DICTIONARY`).
  - IPv4 ve IPv6 ikisi de yüklenir (loglar IPv6 tipinde, IPv4 eşlemeli tutuluyor; sözlük anahtarı buna uygun seçilir).
  - Bellek bütçesi: iki sözlük toplam **≤ 300 MB** hedefi; aşılırsa yalnızca IPv4 + IPv6'nın en büyük blokları gibi bir daraltma inşacı tarafından önerilir ve ölçümle raporlanır.
- **Şehir/bölge → yalnızca kart, dosyadan.** API, city-lite **MMDB** dosyasını diskten okur (bellek eşlemeli; tüm veri belleğe alınmaz). Bu tek yeni Go bağımlılığını getirir: bir MMDB okuyucu (ör. `oschwald/maxminddb-golang`) — inşacı seçer ve gerekçelendirir.
- Ülke adları: ISO kodu saklanır; Türkçe ülke adı ve bayrak emojisi web tarafında koddan üretilir (`Intl.DisplayNames('tr')`).

### 6.3 Özel / ayrılmış IP'ler

RFC1918, CGNAT (100.64/10), loopback, link-local, çok noktaya yayın, belgeleme blokları, IPv6 ULA/link-local → dış veritabanına bakılmaz; kart ve sütunlar **"Yerel ağ"** / **"Ayrılmış"** gösterir. Bu kontrol hem API'de (kart) hem sorgu ifadesinde (sütun) aynı listeyle yapılır.

### 6.4 Loglarda ülke ve kurum sütunları

- Yeni sanal sütunlar: `src_geo_country`, `dst_geo_country`, `src_asn`, `dst_asn`, `src_org`, `dst_org` (adlar inşacının). Sorguda `dictGetOrDefault` ile hesaplanır; tabloya yazılmaz.
- Sütun seçicide seçilebilir; **Trafik** sekmesinde kaynak/hedef ülke varsayılan açık.
- Süzgeç: `f=dst_geo_country:DE`, `f=dst_asn:24940`, olumsuzlama dahil (mevcut `FieldCond` kuralları). `query.Parse` izinli alanlarına "hesaplanan alan" türü eklenir.
- FortiGate'in kendi `srccountry`/`dstcountry` alanları **olduğu gibi kalır** (kaldırılmaz, birleştirilmez); yeni alanlar "Ülke (DB-IP)" diye etiketlenir. Neden: FortiGate'in verisi log anındaki bilgidir ve kullanıcının alışık olduğu alandır.
- Veritabanı henüz yoksa sözlük boştur → sütunlar boş döner, süzgeç sonuç vermez; sayfa bir kez "IP veritabanı henüz yüklenmedi" ipucu gösterir.
- Performans hedefi: Trafik sekmesinde son 24 saat, ülke sütunu açık, ilk sayfa < 1 sn (bugünkü Loglar hedefiyle aynı). 30 günlük aralıkta ülke süzgeci < 5 sn veya mevcut sorgu zaman aşımı içinde anlamlı hata.

### 6.5 IP bilgi kartı (kullanıcı onayladı)

Açılış noktaları: Loglar tablosu ve detay çekmecesi, Tehditler, Genel bakış'taki tüm IP'ler tıklanabilir; üst menüde "IP sorgula" kutusu (IPv4/IPv6 doğrular). Kart sağdan açılan bir çekmece (ya da modal) olarak açılır, URL'de `?ip=` ile paylaşılabilir.

```
185.x.x.x   🇩🇪 Almanya · Frankfurt (Hessen)
AS24940 Hetzner Online GmbH                       [Genel IP]
Bizde: ilk 08.12 · son 2 dk önce · 1.240 kayıt (kaynak 12 / hedef 1.228)
En çok: port 443, 80 · iç IP'ler: 192.168.1.20, .34
[Bu IP'nin logları]   [AbuseIPDB'de aç ↗]   IP verisi: DB-IP.com
```

- **Kimlik**: ülke (bayrak + Türkçe ad), şehir/bölge (MMDB), ASN + kurum, Genel/Yerel/Ayrılmış rozeti, FortiGate'in bu IP için son bildirdiği ülke (varsa ve DB-IP'den farklıysa küçük not).
- **Bizde** (seçili aralık değil, saklanan tüm veri; `ips_1d` + `ips_1h`): ilk/son görülme, toplam kayıt, kaynak/hedef dağılımı, gönderilen/alınan bayt, izin/engel sayısı; en çok kullanılan hedef portlar ve karşı taraftaki en çok IP'ler (ham tablodan, son 7 gün, sınırlı LIMIT); varsa tehdit sayısı (threats özeti).
- **Eylemler**: "Bu IP'nin logları" (Loglar sayfasını `f=srcip:X` VEYA `f=dstip:X` ile açar — VEYA desteği yoksa iki ayrı bağlantı), "AbuseIPDB'de aç" (yalnızca dış bağlantı, yeni sekme; sunucu istek atmaz). Engelleme yok.
- Yetki: her oturum açmış kullanıcı (izleyici dahil).
- API: `GET /api/ip/{ip}` → `{"data":{ip, scope:"public|private|reserved", country, country_code, region, city, asn, org, fgt_country, seen:{first,last,count,as_src,as_dst,sent_bytes,rcvd_bytes,allowed,blocked}, top_ports:[…], top_peers:[…], threats, geo_db:{version, loaded}}}`. Geçersiz IP 400. Alan adları inşacının, yapısı bu.

### 6.6 Veritabanı güncellemesi (kullanıcı onayladı)

- **Otomatik**: API süreci ayda bir (ve ilk açılışta veri yoksa) üç dosyayı indirir. Ayın verisi yayınlanmadıysa bir önceki ayı dener. İndirme → doğrulama (boyut sınırı, gzip/CSV/MMDB biçimi, beklenen satır sayısı alt sınırı) → geçici tabloya yükleme → **atomik takas** (`EXCHANGE TABLES`) → sözlük yeniden yükleme. Yarıda kalan/bozuk indirme mevcut veriyi bozmaz.
- **Elle**: Ayarlar → yeni "IP veritabanı" bölümü (yalnızca yönetici): mevcut sürüm (ay), son güncelleme zamanı, son hata, "Şimdi güncelle" düğmesi ve internete kapalı kurulumlar için **dosya yükleme** (üç dosya; tek tek yüklenebilir). Yükleme boyut sınırı inşacı tarafından belirlenir (city-lite MMDB ~ 100+ MB olabilir; Caddy ve API gövde sınırları buna göre yalnızca bu uç için açılır).
- Ayar: `geoip.auto_update` (açık/kapalı, varsayılan açık). Kapalıyken yalnızca elle yükleme.
- Dosyalar `data/geoip/` altında (kalıcı birim); MMDB API konteynerine bağlanır.
- İndirme API konteynerinden yapılır (internet erişimi gerektirir; host ajanına yeni iş eklenmez). Neden: ajan yalnızca sabit, root yetkili işler için; bu iş root gerektirmiyor.
- Ağ hatası, 404, bozuk dosya → `/api/system`'de ve Ayarlar'da görünür hata; panel çalışmaya devam eder.

## 7. Kısıtlar

- Collector koduna ve alım yoluna değişiklik yok.
- Tüm arayüz metinleri Türkçe; başarılı cevaplar `{"data":…}`; mevcut rol modeli (yönetici / izleyici): okuma herkese, güncelleme/yükleme yalnızca yöneticiye.
- ClickHouse bellek sınırı aşılmamalı; sözlük boyutu ölçülüp README'ye yazılır.
- Migration'lar mevcut canlı veritabanında güvenle çalışmalı (0012'ye kadar uygulanmış).
- Yeni Go bağımlılığı en fazla bir (MMDB okuyucu). Web tarafında yeni bağımlılık gerekmiyor.
- DB-IP atfı görünür olmalı (lisans).
- Testler: mevcut `make test`, `make test-integration`, `make web-test`. İndirme testleri ağa çıkmaz (sahte HTTP sunucusu ve küçük örnek dosyalar).

## 8. Kullanıcının verdiği kararlar

- Kapsam: hem log sekmeleri hem IP bilgisi; IP için hem kart hem sütun/süzgeç.
- Yaklaşım A (sorgu anında zenginleştirme).
- Sekme listesi, kart içeriği, ülke/kurum ClickHouse'ta ve şehir yalnızca kartta, aylık otomatik + elle yükleme, DB-IP atfı — sunulan öneri "Uygun" ile onaylandı.

## 9. Benim kararlarım (kullanıcı düzeltebilir)

- FortiGate'in `srccountry`/`dstcountry` alanları korunur; DB-IP alanları ayrı ve etiketli.
- Sekme sayıları seçili aralıktan bağımsız son 24 saat.
- Kart "Bizde" bölümü tüm saklanan veriyi özetler; port/karşı taraf listeleri son 7 günle sınırlı (ham tablo maliyeti).
- AbuseIPDB yalnızca dış bağlantı; sunucu hiçbir dış servise IP göndermez.
- İndirme işi API konteynerinde, ajan değil.
- ClickHouse yetkileri: API ve collector tek `kyr` kullanıcısını kullanıyor (`CLICKHOUSE_DEFAULT_ACCESS_MANAGEMENT=1`); `CREATE DICTIONARY`, `EXCHANGE TABLES`, `SYSTEM RELOAD DICTIONARY` için ek yetki adımı beklenmiyor. Sözlük kaynağı aynı sunucudaki tablodur; kimlik bilgisi gerekiyorsa sözlük tanımına `kyr` kullanıcısı ve şifresi migration'da değil, API'nin çalışma anında oluşturduğu tanımla verilir (şifre repoya girmez). İnşacı ilk adımda bunu küçük bir denemeyle doğrular.
- "Kullanıcı" sekmesi = `type=event AND subtype NOT IN ('vpn','system')` (yeni event alt türleri buraya düşer). Sekme sayıları sekme süzgeçleriyle aynı koşullardan hesaplanır.
- "Bu IP'nin logları" iki bağlantıdır (kaynak olarak / hedef olarak); `query.Parse`'a VEYA eklenmez.
- `*_org` sütunları gösterilir ama süzülemez; süzme ASN ve ülke ile yapılır.

## 10. İnşacıya kalanlar

- DB-IP dosya adları/adresleri ve CSV sütunlarının doğrulanması; aralık → CIDR dönüşümü.
- ClickHouse sözlük anahtar tipi (IPv6 eşlemeli IPv4 ile `ip_trie` uyumu) ve ölçülen bellek.
- FortiOS VPN/UTM log alanlarının kesin extra anahtar listesi ve sekme varsayılan sütunlarının son hali.
- MMDB okuyucu kütüphanesi seçimi.
- Yükleme boyut sınırları, zaman aşımları, indirme yeniden deneme aralığı.
- Kartın çekmece mi modal mı olacağı (mevcut LogDetail çekmecesiyle tutarlı olan seçilir).
