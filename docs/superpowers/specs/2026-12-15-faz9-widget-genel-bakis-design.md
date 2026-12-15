# Faz 9: Widget tabanlı Genel Bakış (kullanıcı başına düzen) — Tasarım

Durum: kullanıcı soruları atlayıp "varsayımlarla başla" dedi (2026-12-15). Bu belgedeki tüm seçimler controller kararıdır ve kullanıcı okuyup düzeltebilir.

## 1. Amaç

Genel Bakış bugün sabit bir sayfadır: KPI kartları, olay grafiği, dört "en çok" listesi ve aksiyon dağılımı. Faz 9 bunu widget'lardan oluşan bir panoya çevirir. Her kullanıcı (yönetici ve izleyici) kendi düzenini kurar: hangi widget'lar görünecek, hangi sırada ve hangi genişlikte, "en çok" listelerinde hangi boyut ve metrik. Düzen sunucuda kullanıcıya bağlı saklanır, böylece farklı tarayıcı ve bilgisayarlarda aynı görünür.

## 2. Hedefler / hedef olmayanlar

Hedefler:
- Widget kataloğu (§4). Mevcut uç noktalardan beslenir, yeni istatistik sorgusu gerekmez.
- Düzenleme modu:
  - widget ekleme, kaldırma ve sıralama (yukarı/aşağı düğmeleri ve sürükle-bırak);
  - genişlik seçimi (Dar 1/3, Orta 1/2, Geniş tam);
  - widget ayarları: başlık, "en çok" için boyut, metrik ve satır sayısı;
  - "Varsayılana dön";
  - Kaydet / Vazgeç.
- Varsayılan düzen bugünkü sayfanın aynısıdır. Hiç kaydetmemiş kullanıcı fark görmez.
- Düzen kullanıcıya özeldir: `GET/PUT /api/me/prefs/overview`. Herkes yalnız kendi düzenini okur ve yazar.

Hedef olmayanlar (YAGNI):
- Serbest konumlu ve serbest boyutlu ızgara (react-grid-layout benzeri).
- Widget başına ayrı zaman aralığı. Tüm widget'lar sayfanın ortak zaman ve cihaz süzgecini kullanır.
- Birden çok pano, pano paylaşımı, yöneticinin başkasının düzenini değiştirmesi.
- Yeni istatistik veya rollup sorguları.

Anti-hedefler:
- Kaydetmemiş kullanıcının sayfasının değişmesi.
- Bozuk veya eski bir düzenin sayfayı kırması. Bilinmeyen widget yok sayılır; düzen okunamazsa varsayılan kullanılır.
- Yeni npm bağımlılığı.

## 3. Yaklaşımlar

- **A (seçilen): kendi ızgaramız.** 12 sütunlu CSS grid kullanılır; her widget `w ∈ {4, 6, 12}` genişliğindedir ve dizideki sırasıyla akar. Sıralama yukarı/aşağı düğmeleri ve yerel HTML5 sürükle-bırak ile yapılır. Bağımlılık yoktur, erişilebilir (düğmeler klavyeyle çalışır), test edilebilir ve mobilde tek sütuna düşer.
- **B: react-grid-layout.** Serbest konum ve boyut sunar. Ancak bağımlılık ve React 19 uyumu riski getirir, yerleşim modeli karmaşıktır (x, y, w, h çakışmaları) ve küçük bir LAN aracında kazancı azdır.
- **C: düzeni tarayıcıda (localStorage) saklamak.** En basit yol budur, ama "kullanıcı başına" değil "tarayıcı başına" olur ve hedefi karşılamaz.

## 4. Widget kataloğu

Her widget'ın `type`, varsayılan `w` ve isteğe bağlı `title` ve `opts` değerleri vardır.

| type | Ad | Kaynak | opts | Varsayılan w |
|---|---|---|---|---|
| `kpis` | Özet kartları | `/api/stats/summary` | — | 12 |
| `events` | Olay grafiği | `/api/stats/timeseries` (bugünkü EventsChart) | — | 12 |
| `top` | En çok listesi | `/api/stats/top` | `dim`: srcip, dstip, app, appcat, srccountry, dstcountry, action, type, subtype, devid, vd; `metric`: logs, sessions, bytes; `limit`: 5, 10, 20 | 6 |
| `actions` | Aksiyon dağılımı | bugünkü ActionBreakdown | — | 6 |
| `threats` | Tehditler | `/api/threats/top` | `dim`: signature, srcip, dstip, severity, subtype; `limit` | 6 |
| `logtabs` | Log kategorileri | `/api/logs/counts` | — | 6 |
| `devices` | Cihazlar | `/api/devices` | — | 6 |
| `system` | Sistem durumu | `/api/system` | — | 6 |
| `recent` | Son loglar | `/api/logs` (`limit` satır, sabit sütunlar) | `limit`: 10, 20 | 12 |

Widget'ların ayrıntıları:
- **`top`:** bugünkü TopList bileşeninin genelleştirilmiş hâlidir. IP satırları IpLink ile gösterilir, satıra tıklanınca Loglar'a süzgeçli gidilir.
- **`threats`:** Tehditler sayfasındaki tablonun kısa hâlidir.
- **`logtabs`:** Faz 8 sekmelerinin 24 saatlik sayılarını gösterir; her satır ilgili Loglar sekmesine bağlantıdır.
- **`devices`:** toplam, etkin, sessiz ve engelli cihaz sayısını ve son görülen cihazları gösterir.
- **`system`:**
  - disk kullanımı ve dolmaya kalan gün;
  - collector canlılığı;
  - son 1 saatte alınan, süzülen ve reddedilen log sayısı;
  - IP veritabanı sürümü.
- **`recent`:** sabit sütunlar `ts, devid, type, srcip, dstip, action, msg`. Satıra tıklanınca Loglar sayfasında o kayıt açılır. Zaman aralığı sayfa aralığıdır.

UDP uyarısı widget değildir; bugünkü gibi sayfanın üstünde sabit kalır.

## 5. Varsayılan düzen

Bugünkü sayfanın aynısıdır:

```
kpis(12), events(12),
top srcip/bytes(6) "Kaynak IP (trafik)", top dstip/bytes(6) "Hedef IP (trafik)",
top app/logs(6) "Uygulama", top dstcountry/logs(6) "Hedef ülke",
actions(6)
```

Bugünkü `.grid` yerleşimine birebir uyum gerekmez; aynı widget'lar aynı sırada olmalıdır.

## 6. Veri modeli ve API

Migration `0014_user_prefs.sql`:

```sql
CREATE TABLE IF NOT EXISTS user_prefs (
    username String,
    key LowCardinality(String),
    value String,          -- JSON
    deleted UInt8,
    updated_at DateTime64(3, 'UTC')
) ENGINE = ReplacingMergeTree(updated_at) ORDER BY (username, key);
```

Okumalar `FINAL` ile yapılır ve `deleted = 0` koşulunu taşır. Bu, users tablosunun desenidir.

Düzen JSON'u (`key = "overview"`):

```json
{"v":1,"widgets":[{"id":"a1","type":"top","w":6,"title":"Kaynak IP (trafik)","opts":{"dim":"srcip","metric":"bytes","limit":10}}]}
```

API, ikisi de oturum açmış herkes içindir:
- `GET /api/me/prefs/overview`:
  - Kayıt varsa `200 {"data": <json>}`, yoksa `200 {"data": null}`. İstemci `null` görünce varsayılanı kullanır.
- `PUT /api/me/prefs/overview`:
  - Gövde en çok 16 KiB, en çok 30 widget.
  - Sunucu yapıyı doğrular:
    - `v == 1`;
    - `id` 1–32 karakter `[A-Za-z0-9_-]` ve düzen içinde benzersiz;
    - `type` kataloktan;
    - `w ∈ {4, 6, 12}`;
    - `title` ≤ 60 karakter;
    - `opts` yalnız o tipin izinli anahtar ve değerleri.
  - Başarıda `204`, geçersizde `400` ve Türkçe mesaj döner.
- `DELETE /api/me/prefs/overview`: varsayılana dönüş, `204`.

Kurallar:
- Kullanıcı adı oturumdan alınır. Yol veya gövde ile başka bir kullanıcı adı verilemez.
- Kullanıcı silinince (`DELETE /api/users/{name}`) o kullanıcının `user_prefs` satırları da `deleted = 1` ile yazılır. Aynı adla yeniden açılan kullanıcı eski düzeni görmez.
- Yazma, API'nin yazıcı bağlantısından yapılır (users ile aynı).

## 7. Web

- `OverviewPage` düzeni `GET` ile alır. Yüklenirken varsayılan düzen hemen çizilir, böylece boş ekran görünmez. Sunucu düzeni gelince ona geçilir.
- Bilinmeyen `type` atlanır. `opts` eksik veya geçersizse o tipin varsayılanları kullanılır.
- Sayfa başlığının yanında "Düzenle" düğmesi bulunur. Düzenleme modunda:
  - Her widget'ın üstünde şunlar görünür:
    - sürükleme tutamağı;
    - ↑ ve ↓ düğmeleri;
    - genişlik seçici (Dar / Orta / Geniş);
    - ⚙ (ayarlar: başlık ve opts);
    - ✕ (kaldır).
  - Üstte "Widget ekle" düğmesi katalog listesini açar.
  - Üstte ayrıca "Varsayılana dön", "Vazgeç" ve "Kaydet" düğmeleri bulunur.
  - Kaydet `PUT` gönderir. Varsayılana dön, onay istedikten sonra `DELETE` gönderir. Vazgeç sunucuya hiçbir şey göndermez.
- Kaydetme hatası düzenleme modunu kapatmaz ve hatayı gösterir.
- Widget'lar bugünkü `useOverviewQuery` / 60 sn yenileme / sayfa zaman ve cihaz süzgecini kullanır.
- Ekran 900 px'ten darsa tüm widget'lar tam genişlikte, tek sütunda görünür.
- Her widget kendi hata kutusunu gösterir. Bir widget'ın hatası diğerlerini etkilemez.
- Metinlerin hepsi Türkçedir.

## 8. Kısıtlar

- Yeni npm veya Go bağımlılığı yoktur.
- Mevcut testler korunur. `overview.test.tsx` varsayılan düzende bugünkü bileşenleri bulmaya devam etmelidir.
- Komutlar ve canlı dağıtım sırası Faz 8 ile aynıdır: build → collector → conntrack → api → web. Migration 0014 collector açılışında uygulanır.
- İzleyici kendi düzenini kaydedebilir (salt okunur rol yalnız sistem verisi içindir).

## 9. Kurucuya kalanlar

- Widget iç görünümlerinin ayrıntısı, mevcut kart ve tablo stillerine uyarak.
- Sürükle-bırak bırakma göstergesinin görünümü.
- `devices` ve `system` widget'larında gösterilecek alanların seçimi (§4'teki liste rehberdir).
