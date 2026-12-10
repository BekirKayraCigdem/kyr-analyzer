# kyr-analyzer Faz 7 — Yönetim: Tasarım

Tarih: 2026-12-10 · Ana tasarım: `docs/superpowers/specs/2026-12-08-kyr-analyzer-design.md` · Önceki faz: Faz 6 (main `f98472a`)

## 1. Amaç ve neden

kyr-analyzer şimdiye kadar tek kişinin tek ağı için kuruldu: cihazlar kendiliğinden kaydoluyor, tek yönetici `.env`'den geliyor, güncelleme ve yedek komut satırından yapılıyor. Kullanıcı programın **herkesin kurup kullanabileceği** bir ürün olmasını istiyor ("proje sadece benim bir yerde kullanıma uygun olmayacak"). Bunun ilk adımı, panelden yönetilebilirlik:

- Cihazları panelden ekleyip silmek ve hangi göndericilerin kabul edileceğini seçmek (kullanıcının isteği).
- Panelden güncelleme: repo denetlenir, yeni sürüm görülür, düğmeyle güncellenir (kullanıcının isteği; "Denetle + düğmeyle güncelle" seçildi).
- Çok kullanıcı ve roller, panelden yedek indirme, HTTPS seçeneği, okunmayan `talkers_1h` temizliği (Claude'un önerisi; kullanıcı "senin fikirlerin ve benim fikirlerimi yap" diyerek kabul etti).

Faz 8 (log sekmeleri, IP sorgulama), Faz 9 (widget'lı Genel Bakış) ve Faz 10 (uyarılar) bu fazın üstüne kurulur; Faz 9'un kullanıcı başına düzeni bu fazın kullanıcı tablosuna dayanır.

Bu faz ana tasarımın §3 "hedef olmayanlar" listesinden **çok kullanıcı / rol** maddesini kaldırır. "FortiGate dışı formatlar" hedef dışı kalır (kullanıcı Palo Alto bulgusunu "şimdilik geç" dedi).

## 2. Hedefler

1. **Cihaz yönetimi:** cihaz ekle, düzenle (ad, not), engelle, sil; iki kabul modu; kayıtsız göndericiler listesi ve tek tıkla ekleme; silerken geçmiş veriyi isteğe bağlı silme.
2. **Kullanıcılar ve roller:** `yonetici` ve `izleyici` rolleri; kullanıcı ekle / sil / parola sıfırla / devre dışı bırak; herkes kendi parolasını değiştirebilir; `.env` yöneticisi yalnız ilk açılışta kullanıcı tablosu boşsa oluşturulur.
3. **Güncelleme sekmesi:** kurulu sürüm, uzak repodaki son sürüm, aradaki commit listesi; "Denetle" ve "Güncelle" düğmeleri; güncelleme ilerlemesi ve son güncellemelerin günlüğü.
4. **Panelden yedek:** "Şimdi yedek al", yedek listesi, indirme.
5. **HTTPS seçeneği:** kapalı (bugünkü gibi), iç sertifika (Caddy `tls internal`), alan adıyla Let's Encrypt.
6. **Temizlik:** `talkers_1h` ve MV'si kaldırılır.

## 3. Hedef olmayanlar

- Panelden geri yükleme (restore) — yıkıcı; `make restore` komut satırında kalır.
- Panelden sürüm seçme / geri alma (rollback) ve dal seçme; güncelleme hep yapılandırılmış dalın (`main`) ucuna, yalnız ileri sarma (fast-forward) ile.
- LDAP/SSO, iki aşamalı doğrulama, ince taneli izinler (iki rol yeter).
- FortiGate'e API ile bağlanma, FortiGate dışı log formatları.
- Kullanıcı başına cihaz kısıtlaması (çok kiracılılık).

## 4. Anti-hedefler (çalışsa bile başarısızlık)

- **Log kaybı:** cihaz yönetimi veya güncelleme sırasında kabul edilen cihazdan gelen tek bir log kaybolursa başarısız. Güncellemede collector yeniden başlarken TCP göndericiler yeniden bağlanır, UDP kısa süre kayıp verebilir — bu Faz 6'daki elle güncellemeyle aynı; daha kötüsü olamaz.
- **Panelin kök yetkisi kazanması:** API konteynerine Docker soketi, host kabuğu veya sudo verilirse başarısız. Ayrıcalıklı işler yalnız host üzerindeki ajan tarafından, sabit bir iş listesinden yapılır (§6.3).
- **Kendini kilitleme:** son etkin `yonetici` silinemez, devre dışı bırakılamaz, rolü düşürülemez. "Yalnız kayıtlı cihazlar" moduna geçerken kayıtlı cihaz yoksa panel uyarır ve onay ister.
- **Sessiz düşürme:** kabul edilmeyen loglar sayılmadan atılırsa başarısız; reddedilen her satır sayaçta ve kayıtsız göndericiler listesinde görünür.
- **Yarım güncelleme:** derleme başarısız olursa çalışan konteynerlere dokunulmamış olmalı.

## 5. Kısıtlar

- Mevcut yığın: Go (collector, api), ClickHouse 26.3, React+TS+Vite, Caddy, Docker Compose; yeni dil veya servis eklenmez (host ajanı bash betiği + systemd).
- API'nin ClickHouse okuyucusu `readonly=2`; yazmalar Faz 5'teki ayrı "ayar yazıcı" bağlantısıyla yapılır. Yeni yazmalar (kullanıcılar, cihazlar) aynı yazıcı bağlantısını kullanır.
- Oturumlar bugün API belleğinde; API yeniden başlarsa herkes yeniden giriş yapar. Bu kabul edilir (güncellemeden sonra yeniden giriş normal).
- Tüm arayüz metinleri Türkçe.
- Bu sunucuda depo `kayra` kullanıcısına ait, deploy key `~/.ssh/kyr_deploy`; install.sh kurulumlarında depo root'a ait, anahtar `/root/.ssh`'te. Ajan ikisini de desteklemeli ve deponun dosya sahipliğini korumalı.

## 6. Yaklaşımlar (Claude'un seçimleri; kullanıcı nasıl yapılacağını Claude'a bıraktı)

### 6.1 Panelden güncelleme ve yedek — ayrıcalıklı işi kim yapar?

| Yaklaşım | Artı | Eksi |
|---|---|---|
| **A. Host ajanı (seçilen):** systemd ile çalışan bir bash betiği; API paylaşılan bir dizine iş isteği dosyası yazar, ajan sabit iş listesinden birini çalıştırır, durumu JSON'a yazar | API'ye hiç ayrıcalık verilmez; git, docker, conntrack zaten host'ta; ajan güncelleme sırasında API yeniden başlasa da çalışmaya devam eder | Host'a bir systemd birimi daha kurulur (install.sh kurar) |
| B. API konteynerine Docker soketi bağlamak | Kurulum basit | Docker soketi = host'ta root; web'e açık bir servise verilemez (anti-hedef) |
| C. Ayrı "updater" konteyneri + Docker soketi | API ayrıcalıksız kalır | Yine soketli bir konteyner; kendini yeniden başlatma ve host'taki git/anahtar/conntrack erişimi karmaşık |

### 6.2 Kullanıcıların ve cihaz kayıtlarının saklanması

ClickHouse'ta yeni tablolar (seçilen) — mevcut `settings` deseniyle aynı (ReplacingMergeTree + `FINAL`). Ayrı SQLite dosyası yeni bağımlılık ve ikinci yedek yolu getirirdi; `.env`/dosya tabanlı kullanıcı listesi panelden düzenlenemez.

### 6.3 Kabul modu nasıl uygulanır?

Collector'da, ayrıştırmadan sonra, kuyruğa yazmadan önce (seçilen). Filtre kuralları (Faz 5) aynı noktada çalışıyor ve `filtered` sayacı var; reddedilenler için ayrı `rejected` sayacı eklenir. ClickHouse tarafında silmek (yazıp sonra silmek) disk ve mutasyon maliyeti getirirdi.

## 7. Tasarım

### 7.1 Cihaz yönetimi

**Veri:** `devices` tablosuna sütunlar eklenir (migration 0010): `status Enum8('active'=1,'blocked'=2)` varsayılan `active`, `note String`, `origin Enum8('auto'=1,'manual'=2)`, `deleted UInt8` varsayılan 0, `updated_at DateTime64(3,'UTC')`. Sürüm sütunu bugün `last_seen`; panel düzenlemesinin collector'ın `last_seen` güncellemesine yenilmemesi için builder sürüm/birleştirme stratejisini seçer (ör. panel alanlarını ayrı `device_meta` tablosuna koymak da kabul edilir). Şart: panelde yapılan ad/not/durum değişikliği collector'ın sonraki upsert'iyle geri alınmamalı.

**Eşleşme anahtarı:** FortiGate logunda `devid` vardır; kayıt `devid` ile tutulur. `devid`'i olmayan göndericiler (FortiGate dışı ya da ayrıştırılamayan) için kayıt **kaynak IP** ile yapılabilir (ör. `ip:192.168.1.254` biçiminde anahtar veya ayrı sütun — builder seçer). Bir log, `devid`'i kayıtlıysa ya da `devid`'i boş ve kaynak IP'si kayıtlıysa "kayıtlı" sayılır.

**Kabul modu:** yeni ayar `devices.accept_mode` (`auto` = "Herkesi kabul et" varsayılan, `registered` = "Yalnız kayıtlı cihazlar"), Faz 5 ayar kayıt defterine ve collector `ingestHooks`'una eklenir; değişiklik yeniden başlatmasız uygulanır.

| Durum | `auto` | `registered` |
|---|---|---|
| Kayıtlı, `active` | saklanır | saklanır |
| Kayıtlı, `blocked` | reddedilir | reddedilir |
| Kayıtsız | saklanır, cihaz `origin=auto` ile kaydolur (bugünkü davranış) | reddedilir, kayıtsız göndericilere yazılır |

Reddedilen satır: `collector_stats.rejected` sayacı artar (migration 0010 sütunu ekler); Sistem/Ayarlar sayfasındaki toplayıcı sağlığında "reddedilen" görünür.

**Kayıt defterinin collector'a ulaşması:** collector cihaz durumlarını (durum, silinmiş, IP anahtarları) periyodik okur (≤10 sn; mevcut applier döngüsü veya pipeline'ın 60 sn'lik cihaz yenilemesi kısaltılarak). Panelde engellenen cihazın logları en geç bu süre sonra reddedilir — kabul edilir.

**Kayıtsız göndericiler:** collector reddettiği göndericileri `(source_ip, devid, devname)` başına bellekte sayar ve periyodik (`KYR_STATS_INTERVAL`) yeni `unknown_senders` tablosuna yazar: `first_seen`, `last_seen`, `count`, son örnek ham mesajın ilk 200 karakteri. 30 gün TTL. Panelde Cihazlar sayfasının altında "Kayıtsız göndericiler" tablosu: IP, devid, ad, son görülme, sayı, örnek; "Ekle" (kayıt açar, `active`) ve "Engelle" düğmeleri. `auto` modunda bu liste yalnız engellenmiş cihazların reddedilen loglarını gösterir.

**Silme:** "Sil" iletişim kutusu iki seçenek sunar: (a) yalnız kaydı sil — geçmiş loglar kalır; `auto` modunda cihaz log göndermeye devam ederse yeniden kaydolur (kutu bunu söyler ve "engellemek mi istiyorsunuz?" diye önerir); (b) kaydı ve **tüm geçmiş verisini** sil — kullanıcı cihaz kimliğini yazarak onaylar; `logs` ve tüm özet tablolarından `devid` için hafif `DELETE` çalıştırılır (arka planda; ilerleme göstermek gerekmez, "silme başlatıldı" yeter). IP anahtarlı kayıtta veri silme `source_ip` ile yapılır ve yalnız `logs` için geçerlidir (özetlerde `source_ip` yok) — kutu bunu açıkça yazar.

**Elle ekleme:** form: cihaz kimliği (devid) **veya** kaynak IP (en az biri), ad, not. Aynı anahtar varsa 409.

**Yetki:** listeleme herkes; ekle/düzenle/engelle/sil ve kabul modu yalnız `yonetici`.

### 7.2 Kullanıcılar ve roller

**Veri:** yeni `users` tablosu (migration 0010): `username` (anahtar, küçük harf, `^[a-z0-9._-]{3,32}$`), `password_hash` (bcrypt cost 12, mevcut `auth.HashPassword`), `role Enum8('yonetici'=1,'izleyici'=2)`, `disabled UInt8`, `deleted UInt8`, `created_at`, `updated_at`, `last_login`. ReplacingMergeTree(updated_at).

**İlk açılış:** API açılırken `users` tablosunda silinmemiş kullanıcı yoksa `.env`'deki `KYR_ADMIN_USER` / `KYR_ADMIN_PASSWORD_HASH` ile bir `yonetici` oluşturur. Tablo doluysa `.env` değerleri yok sayılır (README ve `.env.example` bunu söyler). Parolasını unutan için kurtarma: `docker compose exec api /api reset-password <kullanıcı>` komutu yeni rastgele parola üretir ve yazdırır (yalnız sunucu erişimi olan yapabilir).

**Oturum:** bellek içi kalır; oturum kaydı kullanıcı adı ve rolü taşır. Kullanıcı silinince, devre dışı bırakılınca, rolü değişince veya parolası sıfırlanınca o kullanıcının tüm oturumları hemen düşer. Giriş sınırlayıcısı (5 deneme / 15 dk / IP) aynen kalır. Parola en az 10 karakter.

**Rol kuralları:** `izleyici` tüm okuma uçlarını kullanır (istatistik, log, cihaz listesi, ayarları **görme**, güncelleme durumunu görme); yazma uçları (`PUT /api/settings`, cihaz, kullanıcı, güncelleme, yedek) 403 döner. Yedek indirme yalnız `yonetici` (yedek tüm veriyi içerir). Ön yüz `izleyici` için yazma düğmelerini gizler; asıl denetim API'de.

**Panel:** Ayarlar altında "Kullanıcılar" sekmesi (yalnız `yonetici` görür): liste (ad, rol, durum, son giriş), ekle, rol değiştir, devre dışı bırak, parola sıfırla (yeni parola bir kez gösterilir), sil. Sağ üst menüde "Parolamı değiştir" (herkes; eski parola istenir).

### 7.3 Host ajanı (güncelleme ve yedek işleri)

**Parçalar:** `deploy/host/kyr-agent.sh`, `kyr-agent.service` (oneshot), `kyr-agent.path` (istek dizinini izler), `kyr-agent-check.timer` (6 saatte bir denetim). install.sh kurar ve etkinleştirir; bu sunucuda Faz 7 dağıtımında Claude kullanıcı onayıyla kurar.

**Paylaşılan dizin:** `data/agent/` — `requests/` (API yazar), `status.json` (ajan yazar), `jobs/<id>.log` (iş günlükleri, son 20 tutulur), `exports/` (indirilebilir yedekler). API konteynerine `./data/agent:/data/agent` bağlanır; API yalnız `requests/`'e yazar, gerisini okur. Ajan ürettiği dosyaları UID 1000 okuyabilecek izinle yazar.

**İş listesi (sabit; ajan başka hiçbir şey çalıştırmaz):**
- `check`: `git fetch` → yerel `HEAD`, `origin/<dal>` ucu, aradaki commit listesi (kısa hash, tarih, başlık; en çok 50) `status.json`'a.
- `update`: çalışma ağacı temiz ve ileri sarılabilir mi denetle → `git pull --ff-only` → `docker compose build api collector web` (**başarısızsa** dur, konteynerlere dokunma, eski commit'e `git reset --hard <önceki>` ile dön ve hatayı yaz) → README'deki sırayla yeniden oluştur: collector `--wait` → conntrack temizliği (`kyr-conntrack-fix.sh`) → api `--wait` → web `--wait`. Sağlık beklemesi başarısız olursa iş "başarısız" biter, önceki commit günlüğe yazılır, otomatik geri alma yapılmaz (migration'lar ileri yönlü olduğu için); panel elle kurtarma adımlarını gösterir.
- `backup`: `make backup KEEP=7` → oluşan zip'i `data/agent/exports/`'a kopyala (eski kopyalar da 7 ile sınırlı).

**İstek biçimi:** API `requests/<zaman>-<rastgele>.json` yazar: `{"job":"update","requested_by":"admin","at":"…"}`. Ajan dosyayı okur, `job` değerini sabit listeyle karşılaştırır, dosyayı siler. Aynı anda tek iş: çalışan iş varken gelen istek "meşgul" olarak reddedilir (`status.json` `running` alanı). Kilit dosyası ile çift çalışma engellenir.

**Kimlik ve sahiplik:** ajan root olarak çalışır; `/etc/kyr-analyzer/agent.env` deponun yolunu, dalı (`main`), git'i hangi kullanıcıyla ve hangi anahtarla çalıştıracağını tutar. install.sh kurulumunda root + `/root/.ssh/kyr_deploy`; bu sunucuda `kayra` + `/home/kayra/.ssh/kyr_deploy`. Git komutları depo sahibinin kimliğiyle çalışır (`runuser -u <sahip> -- git …` veya install.sh'teki chown deseni); iş sonunda depo sahipliği değişmemiş olmalı.

**`status.json` alanları:** `current` (hash, tarih, başlık), `remote` (aynı), `behind` (sayı), `commits[]`, `last_check` (zaman, sonuç, hata), `running` (iş adı, başlama, istek sahibi) veya null, `last_jobs[]` (id, iş, sonuç `ok|failed`, başlama, bitiş, istek sahibi, önceki ve yeni commit), `agent_version`, `agent_heartbeat` (timer her çalıştığında).

**Ajan yoksa:** API `status.json` yoksa veya `agent_heartbeat` 7 saatten eskiyse Güncelleme sayfası "Güncelleme ajanı kurulu değil veya çalışmıyor" der ve install.sh/INSTALL.md'ye yönlendirir; düğmeler devre dışı.

### 7.4 Güncelleme sekmesi (panel)

Yeni sayfa "Güncelleme" (menüde Ayarlar'ın yanında; `izleyici` görür ama düğmeleri göremez):

```
Kurulu sürüm   f98472a · 10 Ara 2026 · test(ingest): zehir spool …
Son sürüm      a1b2c3d · 12 Ara 2026            [Denetle]   son denetim: 2 sa önce
3 yeni değişiklik:
  a1b2c3d  12 Ara  feat(web): …
  …
[Güncelle]   Güncelleme sırasında panel ~1–3 dk erişilemez; loglar kaybolmaz.

Son işlemler
  10 Ara 14:02  güncelleme  başarılı  admin   329de25 → f98472a   [günlük]
```

Güncelle → onay kutusu → API iş isteği yazar → sayfa `status.json`'u 2 sn'de bir okur ve günlüğün son satırlarını gösterir; API/web yeniden başlarken bağlantı kopar, sayfa "yeniden bağlanıyor…" gösterip tekrar dener; iş bitince sonucu gösterir ve tarayıcıya yeniden yükleme önerir (yeni ön yüz). Oturum düştüyse giriş sayfasına gider.

**API uçları:** `GET /api/update/status` (herkes), `POST /api/update/check` ve `POST /api/update/apply` (yonetici; 202, meşgulse 409, ajan yoksa 503), `GET /api/update/jobs/{id}/log` (herkes; son 64 KB).

### 7.5 Panelden yedek

Ayarlar altında "Yedekler" bölümü (yalnız `yonetici`): "Şimdi yedek al" (ajana `backup` işi), `data/agent/exports/` listesi (ad, boyut, tarih), "İndir". `GET /api/backups`, `POST /api/backups` (202/409/503), `GET /api/backups/{name}` (dosya akışı; ad `^kyr-[0-9]{8}-[0-9]{6}\.zip$` ile doğrulanır, yol birleştirme yok). Geri yükleme metni: "Geri yükleme komut satırından yapılır: docs/backup.md".

### 7.6 HTTPS seçeneği

`.env`'de `KYR_TLS_MODE`: `off` (varsayılan; `:80`, bugünkü gibi), `internal` (Caddy `tls internal`, 443 + 80→443 yönlendirme; tarayıcı ilk girişte uyarır, README Caddy kök sertifikasının nasıl güvenilir yapılacağını anlatır), `acme` (`KYR_TLS_DOMAIN` ve `KYR_TLS_EMAIL` ile Let's Encrypt; alan adının bu sunucuya çözülmesi ve 80/443'ün dışarıdan erişilebilmesi gerekir). Caddyfile ortam değişkeni yer tutucularıyla (veya web konteyneri girişinde mod'a göre seçilen dosyayla — builder seçer) tek imajdan üç modu destekler. TLS açıkken API oturum çerezi `Secure` olur (`KYR_COOKIE_SECURE` mod'dan türetilir). install.sh `--tls internal|acme --domain … --email …` bayraklarını alır; yoksa `off`. Compose 443'ü yayınlar (`WEB_TLS_PORT`, varsayılan 443).

### 7.7 Temizlik

Migration 0011: `talkers_1h` MV'si ve tablosu `DROP … IF EXISTS`; `settings.HourTables`'tan, `stats.go` yorumlarından ve README'den çıkarılır. Faz 6'daki kesinti ölçümleri `talkers_1h`'yi okumadığından davranış değişmez.

### 7.8 Netleştirmeler (inceleme sorularına Claude'un kararları)

1. **Kabul kararı ayrıştırmadan sonra verilir.** `registered` modunda: `devid`'i kayıtlı ve `active` olan log, hangi IP'den gelirse gelsin kabul edilir (HA çiftleri ve NAT için). `devid`'i boş olan log (ayrıştırılamayan ya da FortiGate dışı), yalnızca kaynak IP'si kayıtlı ve `active` ise kabul edilir. Buna kayıtlı bir FortiGate'ten bozuk gelen satır da dahildir: o cihazın IP'si `devices.source_ip`'de kayıtlıdır (FortiGate kaydının IP'si de eşleşmede kullanılır). Geri kalan her şey reddedilir ve `rejected`'e sayılır. Ayrıştırma hataları ayrıca sayılmaz; bugünkü `unparsed` davranışı sürer.
2. **Ajanın kimlikleri:** `docker compose`, `make backup` ve conntrack root olarak çalışır; yalnızca git komutları depo sahibiyle çalışır. `data/agent/` sahipliği: `requests/` dizinini API'nin UID'i (compose'daki `user:`; bugün 1000) yazabilir. Ajan kendi dosyalarını 0644 ve dizinleri 0755 yazar. install.sh `data/agent`'ı bu UID ile oluşturur.
3. **Geçmiş silme:** `talkers_1h` kaldırıldıktan sonra `logs` ve tüm özet tablolarında (`events_1m`, `events_1h`, `apps_1h`, `countries_1h`, `threats_1h`, `ips_1h`, `ips_1d`) `devid` sütunu var (2026-12-10'da canlıda doğrulandı). Silme hepsinde yapılır, kısmi silme yok. `collector_stats` cihaz bazlı değil, olduğu gibi kalır. IP anahtarlı kayıtta silme yalnızca `logs`'ta yapılır (§7.1).
4. **IP anahtarlı kayıtlar:** sentetik anahtar kabul edilir: `devid = "ip:" + kaynak IP` ve `source_ip` dolu. Eşleşme kuralı: (a) log `devid`'i → kayıt `devid`'i; (b) log `devid`'i boşsa → log `source_ip` → `source_ip`'si eşleşen herhangi bir `active` kayıt. Cihaz listesindeki istatistikler bu kayıtlar için 0 görünür (özetler `devid` ile tutuluyor); bu kabul edilir.
5. **Oturumlar:** her istekte, oturumun kullanıcısının durumu ve rolü API belleğindeki kullanıcı önbelleğinden denetlenir; önbellek her yazmada ve 30 sn'de bir yenilenir. Böylece CLI `reset-password` (ayrı süreç) ve başka bir API örneğinin değişikliği en geç 30 sn'de etkili olur. `reset-password` ayrıca `password_changed_at` alanını günceller; bu alandan eski oturumlar düşer. Migration ile ilk kullanıcının oluşturulması arasında giriş yapılamaz: API, ilk kullanıcıyı oluşturma adımı bitmeden hazır (healthy) olmaz.
6. **"Kirli" ağaç:** yalnızca izlenen (tracked) dosyalardaki değişiklikler engeller. İzlenmeyen dosyalar engel değildir (`git status --porcelain --untracked-files=no`). Derleme hatasında yapılan `reset --hard` izlenmeyen dosyalara dokunmaz.
7. **Sağlık beklemesi başarısız olursa** iş "başarısız" biter. Yeni kod ve uygulanmış migration'lar yerinde kalır; otomatik geri alma yok (§7.3). Migration'lar Faz 2'den beri geriye uyumlu yazılıyor: eski API yeni şemada çalışabilir. Panel ve günlük, collector günlüğüne bakma ve `docker compose up -d` adımlarını gösterir.
8. **TLS ve çerez:** `KYR_COOKIE_SECURE` açıkça verilmişse ona uyulur; verilmemişse `KYR_TLS_MODE != off` olduğunda açık kabul edilir. Kendi ters vekil sunucusunun (TLS sonlandırıcı) arkasındaki kurulumlar `KYR_TLS_MODE=off` ve `KYR_COOKIE_SECURE=true` kullanır; README bunu yazar.

## 8. Test ve doğrulama

- Birim/entegrasyon: kabul modu tablosunun 6 hücresi; engelle → en geç yenileme süresi sonra reddedilir; reddedilen sayaç ve `unknown_senders` yazımı; panel düzenlemesinin collector upsert'inden sonra kalıcılığı; kullanıcı CRUD ve son-yönetici koruması; oturum düşürme; her yazma ucunda `izleyici` 403; yedek adı doğrulaması (yol geçişi denemeleri).
- Ajan: `tests/agent/run.sh` — sahte git deposu ve sahte `docker` ile (PATH'e konmuş betik) iş akışları: temiz/kirli ağaç, ileri sarılamayan dal, derleme hatasında geri dönüş, meşgul, bilinmeyen iş adı, bozuk istek JSON'u. shellcheck temiz.
- Canlı (Claude, kullanıcı onayıyla): ajan kurulumu; panelden Denetle; GitHub'a küçük bir commit itilip panelden Güncelle — bu sırada 1000 EPS TCP yük üretilip kayıpsızlık sayılır; `registered` moduna geçip 192.168.1.254'ün reddedildiği ve listede göründüğü, sonra `auto`'ya dönüş; panelden yedek alıp indirme; `internal` TLS modunda giriş.

## 9. Builder'a bırakılanlar

- `devices` için sürüm/birleştirme stratejisi (§7.1 şartını sağlayan herhangi biri).
- IP anahtarlı kayıtların şema biçimi.
- Collector'ın kayıt defterini yenileme mekanizması (≤10 sn şartıyla).
- Caddyfile mod seçimi yöntemi.
- Ajanda git'in sahip kimliğiyle çalıştırılma yöntemi.
- Sayfa düzenlerinin ayrıntısı (mevcut bileşen ve stil dili kullanılarak).
