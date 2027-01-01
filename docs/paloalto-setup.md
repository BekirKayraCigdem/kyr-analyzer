# Palo Alto (PAN-OS) syslog yapılandırması

Panelde marka seçilmez: collector her satırın biçimine bakar, Palo Alto cihazını seri numarasıyla kendiliğinden kaydeder. FortiGate ve Palo Alto aynı sunucuya, aynı portlara log gönderebilir.

Kabul modu "Yalnız kayıtlı cihazlar" ise cihazı önce **Cihazlar > Cihaz ekle** ile IP adresi ya da seri numarasıyla ekleyin. IP ile eklenen cihaz, ilk log gelince listede seri numarası ve markasıyla görünür.

Aşağıda collector sunucusunun adresi `192.0.2.10` olarak verilmiştir; kendi adresinizle değiştirin.

## 1. Syslog sunucusu

**Device > Server Profiles > Syslog > Add**, ardından **Servers** sekmesinde:

| Alan | Değer |
|---|---|
| Syslog Server | `192.0.2.10` |
| Transport | UDP ya da TCP |
| Port | `514` |
| Format | BSD ya da IETF |

Destek PAN-OS 10.2 (PA-220) ile UDP üzerinden doğrulandı. TCP yük altında kayıp vermez, ama aynı cihazda bağlantı kurulmadı; TCP'ye geçince log kesilirse UDP'ye dönün.

**Custom Log Format** sekmesini boş bırakın. Collector yalnız varsayılan (virgülle ayrılmış) biçimi okur; CEF ve LEEF desteklenmez. SSL taşıması desteklenmez.

## 2. Trafik ve tehdit logları

1. **Objects > Log Forwarding > Add**: `traffic`, `threat`, `url` ve `wildfire` türleri için birer satır ekleyin, her birinde 1. adımdaki syslog profilini seçin.
2. **Policies > Security** altında her kuralın **Actions** sekmesinde **Log at Session End**'i açın ve bu Log Forwarding profilini seçin. **Log at Session Start** gerekmez.
3. Saldırı kayıtları için kurala Antivirus, Anti-Spyware ve Vulnerability Protection profillerini bağlayın.
4. Web kullanımı sayfası için **URL Filtering** profilinde kategorilerin eylemini `alert` yapın; `allow` seçili kategoriler loglanmaz.

En alttaki hazır kurallar (`interzone-default`) varsayılan olarak log yazmaz. Engellenen bağlantıları görmek için **Override** ile aynı ayarları onlarda da açın.

## 3. Sistem, ayar ve GlobalProtect logları

**Device > Log Settings** altında **System**, **Configuration** ve **GlobalProtect** için birer satır ekleyip syslog profilini seçin. Yönetici girişleri, ayar değişiklikleri ve VPN girişleri buradan gelir. GlobalProtect satırı eklenmezse VPN parola denemeleri sayılmaz.

Son olarak **Commit** edin.

## Saat dilimi

PAN-OS 10.0 ve üstü birçok log türünde zamanı saat dilimiyle birlikte gönderir. Bu alanı taşımayan kayıtlar collector'ın varsayılan saat diliminde okunur; cihazın saat dilimi sunucununkinden farklıysa bu kayıtların saati kayar.

## Alanların karşılığı

Palo Alto kayıtları panelde FortiGate terimlerine çevrilir, böylece filtreler, raporlar ve kurallar iki markada aynı çalışır. Özgün değerler log ayrıntısında `pan_` ile başlayan alanlarda, satırın tamamı ham kayıtta durur.

| Palo Alto | Panelde |
|---|---|
| TRAFFIC | `traffic` / `forward`; `allow` → `accept`, `reset-*` → `reset` |
| TRAFFIC `start` | Ara kayıt sayılır: oturum ve bayt yalnız kapanışta toplanır |
| THREAT `vulnerability`, `spyware` | `utm` / `ips` |
| THREAT `virus`, `wildfire` (zararlı) | `utm` / `virus` |
| THREAT `scan`, `flood`, `packet` | `utm` / `anomaly` |
| THREAT `url` | `utm` / `webfilter` |
| THREAT `file`, `data` | Engellenirse `file-filter` / `dlp`; izin verilirse güvenlik olayı sayılmaz |
| THREAT `alert` | `detected`: görüldü ama engellenmedi |
| SYSTEM, CONFIG | `event` / `system` |
| GLOBALPROTECT | `event` / `vpn` |

Cihaz adları DHCP kayıtlarından (adresi Palo Alto dağıtıyorsa) ve GlobalProtect kayıtlarından öğrenilir. Hangi log türünün gelmediğini **Cihaz sağlığı > Tespit kapsamı** gösterir.

## Engel listesi

Panelin engel listesini Palo Alto'ya bağlama adımları **Engelleme > Güvenlik duvarı bağlantısı > Palo Alto** altındadır. Palo Alto parolalı listeyi yalnız HTTPS ve sertifika profiliyle okur.

## Sınırlar

- İşlemci ve bellek kullanımı syslog ile gelmez; "kaynak kullanımı yüksek" uyarısı Palo Alto için çalışmaz.
- Panorama üzerinden iletilen loglarda cihaz kendi seri numarasıyla görünür, kaynak IP Panorama'nın adresidir.
