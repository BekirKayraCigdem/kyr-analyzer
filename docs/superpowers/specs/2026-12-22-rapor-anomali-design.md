# Raporlama ve anomali tespiti — tasarım ve plan

Durum: kullanıcı 2026-12-22'de istedi; plandan sonra ek onay istenmemesini söyledi. Aşağıdaki ayrıntılar uygulayıcının kararıdır.

## Amaç
1. **Raporlar sekmesi:** seçilen loglardan modern, görsel, bilgilendirici PDF.
2. **Anomaliler sekmesi:** logları sürekli izleyip olağan dışı durumları açıklayarak bildirmek.
3. **Ek öneriler:** zamanlanmış e-posta raporu, risk puanı, anomalinin bildirim kanallarına bağlanması, "yanlış alarm" ile susturma, Loglar sayfasından tek tıkla rapor.

## Yaklaşımlar
- PDF: (a) sunucuda headless Chromium — ağır, yeni sistem bağımlılığı; (b) tarayıcıda üretim — zamanlanmış rapor olamaz; (c) **Go ile vektör çizim (go-pdf/fpdf, gömülü Inter)** — seçildi: ek paket yok, metin seçilebilir, zamanlanabilir.
- Anomali: (a) dış ML servisi — kurulum yükü, açıklanamaz; (b) sabit eşikler — mevcut uyarılar zaten bunu yapıyor; (c) **medyan/MAD taban çizgisi + kural tabanlı davranış dedektörleri** — seçildi: küçük veride çalışır, her bulgu gözlenen/beklenen ile açıklanır.

## Anomali motoru (`internal/anomaly`, API sürecinde, 5 dk'da bir)
Pencere son 60 dk. Taban: önceki 14 günün aynı saati (±1); 12 örnekten azsa son 7 günün tüm saatleri (en az 24).

| tür | koşul |
|---|---|
| `log_spike` / `log_drop` | cihazın saatlik log sayısı taban dışı |
| `deny_spike`, `threat_spike` | engellenen / UTM sayısı taban dışı |
| `upload_spike` | iç IP'nin gönderdiği bayt kendi geçmişinin çok üstünde |
| `port_scan` / `host_sweep` | bir kaynak tek hedefte çok port / aynı portta çok hedef (engellenen) |
| `brute_force` | aynı kaynaktan çok başarısız giriş; ardından başarılı giriş varsa kritik |
| `new_admin_source`, `new_country`, `new_threat` | 30 günde ilk kez görülen yönetici kaynağı / ülke / yüksek önemli imza |
| `resource_high` | CPU ya da bellek ortalaması yüksek |

- Yaşam döngüsü: `open` → `ack` | `dismissed` (aynı anahtar 7 gün susar) | `resolved` (koşul bitince kendiliğinden; `new_*` 24 saat sonra). Sorgusu hata veren dedektörün kayıtları kapatılmaz.
- Tablo `anomalies` (migration 0021, ReplacingMergeTree, 180 gün). İlk açılışta tablo boşsa son 72 saat saatlik adımlarla geriye dönük taranır.
- Ayarlar: `anomaly.enabled`, `anomaly.sensitivity` (low/medium/high). Uyarı kuralı `anomaly`: açık yüksek/kritik anomaliler zil, Telegram ve e-postaya gider.
- API: `GET /api/anomalies` (herkes), `PATCH /api/anomalies/{id}`, `POST /api/anomalies/scan` (yönetici).

## Rapor (`internal/report`)
- `GET /api/reports/pdf`: Loglar ile aynı süzgeçler + `sections`, `rows` (0–1000), `lang`, `title`, `download`. Aynı anda en çok 2 üretim.
- Bölümler: kapak (her zaman), özet KPI + önceki döneme göre değişim + öne çıkanlar, zaman grafiği, ısı haritası, dağılım, en aktif IP'ler, uygulama/ülke, tehditler, anomaliler, log tablosu.
- Zamanlama: günlük/haftalık/aylık, mevcut SMTP ayarıyla PDF eki. `alerts` dizininde `reports.json` (yeni yazma yolu gerekmez). Uç noktalar `/api/reports/schedules` (yönetici).

## Hedef dışı
Makine öğrenmesi modeli, otomatik engelleme, PDF arşivi, Telegram'a dosya.

## Sıra
1. Migration + depo + motor + testler → 2. API, ayar, uyarı bağı → 3. PDF toplayıcı/çizici → 4. zamanlama → 5. web sayfaları → 6. gerçek ClickHouse ve gerçek tarayıcıda doğrulama, README.
