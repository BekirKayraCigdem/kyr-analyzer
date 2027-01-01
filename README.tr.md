<p align="center"><img src="docs/images/banner-tr.svg" alt="kyr-analyzer: FortiGate için kendi sunucunuzda log analizi ve tehdit tespiti" width="100%"></p>

<p align="center"><a href="README.md">English</a> · <b>Türkçe</b></p>

<p align="center">
<img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27">
<img src="https://img.shields.io/badge/React-19-149ECA?style=flat-square&logo=react&logoColor=white" alt="React 19">
<img src="https://img.shields.io/badge/ClickHouse-26.3-FFCC01?style=flat-square&logo=clickhouse&logoColor=black" alt="ClickHouse 26.3">
<img src="https://img.shields.io/badge/Ubuntu-22.04%20%7C%2024.04-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="Ubuntu 22.04 ya da 24.04">
</p>

kyr-analyzer, FortiGate ve Palo Alto güvenlik duvarlarınızın syslog kayıtlarını toplar, ClickHouse'ta saklar ve hızlı bir web panelinde gösterir. Her şey sizin yönettiğiniz tek bir Ubuntu sunucuda çalışır. Panel Türkçe ve İngilizcedir; koyu ve açık teması vardır.

![Genel bakış sayfası](docs/images/overview-tr.jpg)

## Hızlı başlangıç

Temiz bir Ubuntu 22.04 ya da 24.04 sunucuda, sudo yetkili bir kullanıcıyla çalıştırın:

```bash
curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash
```

1. Kurulum 5-15 dakika sürer. Bitince panel adresi, kullanıcı adı ve yönetici parolası ekrana yazılır. **Parola yalnızca bir kez gösterilir.**
2. FortiGate'i sunucuya yönlendirin:

   ```
   config log syslogd setting
       set status enable
       set server "192.0.2.10"
       set mode reliable
       set port 601
       set format default
   end
   ```

   Palo Alto için: [docs/paloalto-setup.md](docs/paloalto-setup.md).

3. Paneli açın. İlk log geldiğinde cihazın markası algılanır ve cihaz kendiliğinden listeye eklenir.

Sonraki güncellemeler **Güncelleme** sayfasından kurulur. Yeni sürüm düzgün açılmazsa sunucu önceki sürüme döner.

## Neler yapar?

| | |
|---|---|
| **Bugün ne yapmalıyım?** | Genel bakış, ilgilenilmesi gereken işlerin önem sırasına göre kısa listesiyle açılır; yapılacak işlem tek tıktadır |
| **Loglar** | Her alana göre süzme, metin arama, zaman çizelgesinde yakınlaşma, kayıtlı aramalar, dışa aktarma |
| **Güvenlik olayları** | Saldırılar (IPS, antivirüs, anomali, WAF) politika engellerinden ayrı durur; engellenen uygulamalar gerçek saldırıları gizlemez |
| **Anomali tespiti** | 5 dakikada bir tarama: port taraması, parola denemesi, çok adrese dağıtılmış parola saldırısı, ağ içinde yayılma, olağan dışı veri gönderimi, düzenli dış bağlantı ve daha fazlası; MITRE ATT&CK ile eşlenir |
| **Olaylar** | İlişkili bulgular zaman çizelgesi, sorumlu, notlar ve PDF ile tek olayda toplanır; saldırı tek yerden izlenir |
| **Kural temizliği** | Loglara göre kullanılmayan, fazla geniş ve az kullanılan güvenlik duvarı kuralları; yalnız gösterir, güvenlik duvarını değiştirmez |
| **Saldırganlar** | Ağa internetten saldıran adresler, yöntemleri (bilinen saldırı, parola denemesi, tarama) ve nereye ulaşabildikleri; ağa göre toplanır, aynı sayfadan engellenir |
| **Riskli iç cihazlar** | Bilgisayar ve sunucular; olay, bulgu, internete açık servis ve saldırı kayıtlarından çıkan, nedenini de gösteren risk puanına göre sıralı |
| **Hesap güvenliği** | VPN'e ve güvenlik duvarının yönetimine giren hesaplar, ülkeleri, giriş saatleri ve risk puanları; iki uzak ülkeden, yeni ülkeden ya da alışılmadık saatte girişte uyarı |
| **Güvenlik durumu** | 0-100 arası tek puan, puanı neyin ne kadar düşürdüğü, günlük geçmişi, güvenlik duvarı başına puan ve önce bakılacaklar |
| **Veri sızıntısı** | Hangi cihazın hangi kuruma, hangi yolla ne kadar veri gönderdiği, gönderilen ya da engellenen dosyalar; yeni kuruma büyük gönderimde ve güne yayılmış gönderimde uyarı |
| **Dışa açık servisler** | İnternetten hangi sunucuya, hangi porttan ulaşılabildiği, kimlerin bağlandığı, gelen saldırılar ve yeni servis açılınca uyarı |
| **Değişiklik geçmişi** | Güvenlik duvarında hangi kuralı, adresi, VPN'i ya da yönetici hesabını kimin değiştirdiği; eski ve yeni değerlerle |
| **İşlem kaydı** | Kim giriş yaptı, hangi ayarı değiştirdi, neyi engelledi, yedeği kim indirdi; eski ve yeni değerlerle, 2 yıl saklanır |
| **Tehdit listeleri** | Bilinen zararlı adresler her gün indirilir ve loglarla sunucuda karşılaştırılır; hangi cihazın bağlandığı ve bağlantının engellenip engellenmediği görünür |
| **Web kullanımı** | Kim hangi siteye, kaç kez girmiş ve ne kadar trafik harcamış |
| **PDF raporlar** | Yönetici, güvenlik, web, kullanıcı ve tam rapor; güvenlik puanı, riskli iç cihazlar, dışa açık servisler, riskli hesaplar ve veri gönderimiyle; istendiğinde ya da zamanlanmış e-postayla |
| **Engelleme** | Olay, anomali ve yinelenen saldırılardaki saldırganları engeller, iç cihazı engellemeden önce sorar, her engelin işe yarayıp yaramadığını gösterir. FortiGate'in External Connector olarak okuduğu engel listelerini yayımlar. Güvenlik duvarında yönetici yetkisi istemez |
| **IP sorgulama** | Adresin ülkesi, ağ sahibi, ilk ve son görülmesi, portları ve konuştuğu adresler |
| **Adres yerine ad** | Cihaz adları loglardan, DNS'ten ya da Active Directory'den gelir |
| **Uyarılar** | Sorunlar ve yeni güvenlik olayları için e-posta ya da Telegram bildirimi |
| **Erişim** | Roller, iki adımlı giriş ve oturum yönetimi |

## Ekran görüntüleri

Bütün görüntülerde uydurma örnek veri kullanılmıştır.

### Güvenlik olayları
![Güvenlik olayları: saldırı haritası ve zaman çizelgesi](docs/images/security-tr.jpg)

### Anomaliler
![Anomaliler: risk puanı ve bulgular](docs/images/anomalies-tr.jpg)

<table>
<tr>
<td width="50%"><b>Log Gezgini</b><br><img src="docs/images/logs-tr.jpg" alt="Log Gezgini"></td>
<td width="50%"><b>Web kullanımı</b><br><img src="docs/images/web-tr.jpg" alt="Web kullanımı"></td>
</tr>
<tr>
<td colspan="2"><b>Raporlar</b><br><img src="docs/images/reports-tr.jpg" alt="Raporlar"></td>
</tr>
</table>

## Nasıl çalışır?

```mermaid
flowchart LR
    F[FortiGate ve Palo Alto cihazları] -->|syslog 514 / 601| C[Collector<br>Go]
    C --> D[(ClickHouse)]
    C -.->|veritabanı kapalıysa| S[Disk kuyruğu]
    S -.-> D
    D --> A[API<br>Go]
    A --> W[Caddy + React panel]
    A --> N[Uyarılar ve PDF raporlar]
    W -->|engel listeleri| F
```

- Veritabanı durursa collector logları diske yazar, veritabanı dönünce yükler.
- Özet tablolar uzun zaman aralıklarında da paneli hızlı tutar.
- Veritabanı ve API yalnızca `127.0.0.1` adresini dinler.

## Gereksinimler

| | |
|---|---|
| Sistem | Ubuntu Server 22.04 ya da 24.04, amd64 ya da arm64 |
| Donanım | En az 2 CPU ve 4 GB RAM (8 GB önerilir) |
| Disk | Yaklaşık 5 GB ve loglar. Ölçümümüzde log başına yaklaşık 35 bayt: günde 1 milyon log yılda yaklaşık 13 GB |
| Portlar | Panel için `80/tcp`, TLS ile `443/tcp`; syslog için `514/udp`, `514/tcp` ve `601/tcp` |

Panel varsayılan olarak HTTP kullanır. TLS için `--tls internal` ya da `--tls acme` ekleyin:

```bash
curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash -s -- --tls acme --domain log.example.com --email siz@example.com
```

## Belgeler

| Belge | İçerik |
|---|---|
| [Teknik başvuru](docs/teknik.md) | Kurulum seçenekleri, API, ayarlar, roller, işletim, sorun giderme |
| [FortiGate ayarları](docs/fortigate-setup.md) | Syslog, web kullanımı logları ve engel listeleri |
| [Palo Alto ayarları](docs/paloalto-setup.md) | Syslog, URL ve GlobalProtect logları |
| [Yedekleme](docs/backup.md) | Yedek alma, geri yükleme ve yeni sunucuya taşıma |
| [Elle kurulum](deploy/host/INSTALL.md) | Kurulum betiğinin yaptıkları, adım adım |
| [Ölçümler](docs/dogrulama.md) | Yük testleri ve sonuçları |

## Geliştirme

```bash
make test       # Go testleri
make web-test   # web testleri ve tür denetimi
```

Sunucu kodu `backend/`, panel `web/`, sunucu dosyaları `deploy/` altındadır.

## Kaynaklar

IP konum verisi: [IP Geolocation by DB-IP](https://db-ip.com) (CC BY 4.0). Rapor yazı tipi: [Inter](https://rsms.me/inter/) (SIL Open Font License).

FortiGate, Fortinet, Inc. şirketinin markasıdır. Bu proje bağımsızdır ve Fortinet ile bağlantısı yoktur.
