import type { Lang } from "./index";

// Sunucunun (backend/internal) döndürdüğü Türkçe hata iletileri ve İngilizce karşılıkları.
// Tam eşleşme önce denenir; sonra "önek: ..." biçimli iletiler önek eşleşmesiyle çevrilir.
const EXACT: Record<string, string> = {
  // api
  "içerik türü application/json olmalı": "content type must be application/json",
  "geçersiz istek gövdesi": "invalid request body",
  "kullanıcı adı 3-32 karakter olmalı (a-z, 0-9, . _ -)": "username must be 3-32 characters (a-z, 0-9, . _ -)",
  "geçersiz rol": "invalid role",
  "kullanıcı zaten var": "user already exists",
  "kullanıcı bulunamadı": "user not found",
  "son etkin yönetici kaldırılamaz": "the last active administrator cannot be removed",
  "çok fazla başarısız deneme, daha sonra tekrar deneyin": "too many failed attempts, try again later",
  "mevcut parola hatalı": "current password is incorrect",
  "parola en az 10 karakter olmalı": "password must be at least 10 characters",
  "parola en çok 72 bayt olmalı": "password must be at most 72 bytes",
  "kullanıcı adı veya parola hatalı": "incorrect username or password",
  "oturum gerekli": "sign-in required",
  "durum active veya blocked olmalı": "status must be active or blocked",
  "cihaz kimliği veya kaynak IP gerekli": "device ID or source IP required",
  "geçersiz IP adresi": "invalid IP address",
  "Geçersiz IP adresi": "Invalid IP address",
  "geçersiz cihaz kimliği": "invalid device ID",
  "cihaz zaten kayıtlı": "device already registered",
  "cihaz bulunamadı": "device not found",
  "onay için cihaz kimliğini yazın": "type the device ID to confirm",
  "cihaz adı en çok 128 karakter olmalı": "device name must be at most 128 characters",
  "not en çok 512 karakter olmalı": "note must be at most 512 characters",
  "Tercihler kullanılamıyor": "Preferences are unavailable",
  "Düzen çok büyük": "Layout is too large",
  "IP veritabanı güncelleyicisi kapalı": "IP database updater is disabled",
  "IP veritabanı hazır değil": "IP database is not ready",
  "Güncelleme zaten sürüyor": "Update already in progress",
  "güncelleme zaten sürüyor": "update already in progress",
  "iç hata": "internal error",
  "Panel açılıyor": "The panel is starting",
  "Dosya çok büyük (en fazla 300 MiB)": "File too large (300 MiB at most)",
  "Dosya adı tanınmadı (dbip-…-lite-YYYY-AA biçiminde olmalı)": "File name not recognized (must look like dbip-…-lite-YYYY-MM)",
  "Dosya alanı (file) gerekli": "File field (file) required",
  "multipart/form-data bekleniyor": "multipart/form-data expected",
  "sorgu zaman aşımına uğradı": "query timed out",
  "sorgu çok büyük, aralığı daraltın": "query too large, narrow the range",
  "Güncelleme ajanı kurulu değil veya çalışmıyor": "Update agent is not installed or not running",
  "başka bir işlem sürüyor": "another operation is in progress",
  "bulunamadı": "not found",
  "geçersiz iş kimliği": "invalid job ID",
  "geçersiz yedek adı": "invalid backup name",
  "log bulunamadı": "log not found",
  "geçersiz limit": "invalid limit",
  "yöntem desteklenmiyor": "method not allowed",
  // geoip
  "dosya adı tanınmadı": "file name not recognized",
  "geçersiz dosya": "invalid file",
  "dosya 300 MiB sınırını aşıyor": "file exceeds the 300 MiB limit",
  "açılmış dosya 300 MiB sınırını aşıyor": "extracted file exceeds the 300 MiB limit",
  "dosya boş": "file is empty",
  "dosyada geçerli satır yok": "file has no valid rows",
  "geçersiz adres": "invalid address",
  // prefs
  "Düzen geçerli bir JSON nesnesi değil": "Layout is not a valid JSON object",
  "Düzen sürümü desteklenmiyor": "Layout version is not supported",
  "widgets alanı eksik": "widgets field is missing",
  "widgets bir dizi olmalı": "widgets must be an array",
  // query / store
  "aralık en fazla 731 gün olabilir": "range can be at most 731 days",
  "from, to'dan küçük olmalı": "from must be earlier than to",
  "geçersiz f değeri: alan:değer biçiminde olmalı": "invalid f value: must look like field:value",
  "geçersiz from değeri": "invalid from value",
  "geçersiz to değeri": "invalid to value",
  "q en fazla 256 karakter olabilir": "q can be at most 256 characters",
  "geçersiz kimlik": "invalid ID",
  "limit 1 ile 500 arasında olmalı": "limit must be between 1 and 500",
  "limit 1 ile 100 arasında olmalı": "limit must be between 1 and 100",
  "geçersiz imleç": "invalid cursor",
  "geçersiz group değeri": "invalid group value",
  "geçersiz dim değeri": "invalid dim value",
  "geçersiz metric değeri": "invalid metric value",
};

// Dinamik kısmı olan iletiler: sabit önek -> İngilizce önek (kalan metin aynen eklenir).
const PREFIX: [string, string][] = [
  ["Dosya geçersiz: ", "File invalid: "],
  ["İçe aktarma başarısız: ", "Import failed: "],
  ["içe aktarma başarısız: ", "import failed: "],
  ["bilinmeyen ayar: ", "unknown setting: "],
  ["bilinmeyen alan: ", "unknown field: "],
  ["boş değer: ", "empty value: "],
  ["geçersiz IP veya CIDR: ", "invalid IP or CIDR: "],
  ["geçersiz sayısal değer: ", "invalid numeric value: "],
  ["geçersiz ülke kodu (2 harf): ", "invalid country code (2 letters): "],
  ["geçersiz kolon: ", "invalid column: "],
  ["MMDB açılamadı: ", "could not open MMDB: "],
  ["gzip açılamadı: ", "could not open gzip: "],
  ["dosya okunamadı: ", "could not read file: "],
  ["dosya açılamadı: ", "could not open file: "],
  ["indirilemedi: ", "download failed: "],
  ["indirme kesildi: ", "download interrupted: "],
  ["sunucuda dosya bulunamadı: ", "file not found on server: "],
];

// Backend'in yeni (İngilizce) iletileri: Türkçe arayüzde gösterilirken çevrilir.
const TR_FROM_EN: Record<string, string> = {
  "Ban list unavailable": "Engel listesi kullanılamıyor",
  "Directory unavailable": "Dizin hizmeti kullanılamıyor",
  "this dimension needs a shorter range or a field filter": "Bu kırılım daha kısa bir aralık ya da alan filtresi ister",
  "days must be 7, 30 or 90": "Dönem 7, 30 ya da 90 gün olmalı",
  "user is required": "Kullanıcı gerekli",
  "invalid change filter": "Geçersiz değişiklik filtresi",
  "policy not found": "Kural bulunamadı",
  "Policy marks unavailable": "Kural işaretleri kullanılamıyor",
  "unknown policy finding": "Bilinmeyen kural bulgusu",
  "days must be 30, 60, 90, 180 or 365": "Dönem 30, 60, 90, 180 ya da 365 gün olmalı",
  "ban not found": "Engel kaydı bulunamadı",
  "ban list is full": "Engel listesi dolu",
  "send 1-200 addresses": "1-200 adres girin",
  "duration must be 0-8760 hours": "Süre 0-8760 saat olmalı",
  "network is too large or cannot be banned": "Bu ağ çok geniş ya da engellenemez",
  "value must be an address or a name": "Değer bir adres ya da ad olmalı",
  "value must be an IP address or network (CIDR)": "Değer IP adresi ya da ağ (CIDR) olmalı",
  "ban steps must have 1-6 entries": "1-6 süre girilmeli",
  "ban steps must be 1-8760 hours; only the last one can be permanent": "Süreler 1-8760 saat olmalı; yalnız sonuncusu kalıcı olabilir",
  "never-ban list can have at most 200 entries": "Asla engellenmeyecekler listesinde en çok 200 kayıt olabilir",
  "unknown severity": "Bilinmeyen önem düzeyi",
  "full addresses are available for at most 31 days": "Tam adresler en çok 31 günlük aralıkta gösterilir",
  "unknown web source": "Bilinmeyen veri kaynağı",
  "domain is not valid (example: corp.local)": "Alan adı geçersiz (örnek: corp.local)",
  "at most 5 servers are allowed": "En çok 5 sunucu girilebilir",
  "server must be a host name or IP address": "Sunucu bir ad ya da IP adresi olmalı",
  "DNS server must be an IP address": "DNS sunucusu IP adresi olmalı",
  "sync interval must be 1-168 hours": "Eşitleme sıklığı 1-168 saat olmalı",
  "CA certificate is not valid PEM": "CA sertifikası geçerli bir PEM değil",
  "base DN is not valid": "Arama kökü (Base DN) geçersiz",
  "enter a domain, or a server and base DN": "Alan adını ya da sunucu ile arama kökünü girin",
  "directory user and password are required": "Okuma hesabı ve parolası gerekli",
  "connection settings changed; enter the password again": "Bağlantı ayarları değişti; parolayı yeniden girin",
  "directory sync is already running": "Eşitleme zaten sürüyor",
  "directory returned no users; check the base DN and permissions": "Dizinden kullanıcı gelmedi; arama kökünü ve hesabın yetkisini denetleyin",
  "too many reports are being generated, try again shortly": "Şu anda başka raporlar hazırlanıyor, birazdan yeniden deneyin",
  "email channel is not configured": "E-posta kanalı ayarlı değil",
  "schedule not found": "Zamanlanmış rapor bulunamadı",
  "at most 10 schedules are allowed": "En çok 10 zamanlanmış rapor olabilir",
  "at most 20 recipients are allowed": "En çok 20 alıcı girilebilir",
  "name must be 1-80 characters": "Ad 1-80 karakter olmalı",
  "Threat lists unavailable": "Tehdit listeleri kullanılamıyor",
  "threat list not found": "Liste bulunamadı",
  "at most 20 custom lists can be added": "En çok 20 özel liste eklenebilir",
  "threat lists are already being updated": "Listeler zaten güncelleniyor",
  "list name must be 1-60 characters": "Liste adı 1-60 karakter olmalı",
  "list address must be a valid https:// URL": "Adres geçerli bir https:// bağlantısı olmalı",
  "this list is already added": "Bu liste zaten ekli",
  "list has no valid entries": "Dosyada geçerli adres bulunamadı",
  "list is too large": "Liste çok büyük",
  "list has a line that is too long": "Listede çok uzun bir satır var",
  "list could not be saved": "Liste diske yazılamadı",
  "Security list unavailable": "İzleme listesi kullanılamıyor",
  "list entry not found": "Kayıt bulunamadı",
  "value must be an IP address, network (CIDR) or domain name": "Değer bir IP adresi, ağ (CIDR) ya da alan adı olmalı",
  "network is too large": "Ağ çok geniş (en geniş IPv4 /8, IPv6 /16)",
  "list is full: at most 1000 entries, 100 networks and 200 domains": "Liste dolu: en çok 1000 kayıt, 100 ağ ve 200 alan adı olabilir",
  "unknown anomaly kind": "Bilinmeyen anomali türü",
  "an exception needs a kind or a value": "İstisna için tür ya da değer gerekli",
  "value is too long": "Değer çok uzun",
  "note must be at most 200 characters": "Not en çok 200 karakter olmalı",
  "scan already running": "Tarama zaten sürüyor",
  "anomaly not found": "Anomali bulunamadı",
  "Anomaly engine unavailable": "Anomali motoru kullanılamıyor",
  "Security score unavailable": "Güvenlik puanı kullanılamıyor",
  "days must be 30 or 90": "Dönem 30 ya da 90 gün olmalı",
  "Incidents unavailable": "Olaylar kullanılamıyor",
  "panel address must be like http://10.0.0.5": "Panel adresi http://10.0.0.5 biçiminde olmalı",
  "incident not found": "Olay bulunamadı",
  "invalid audit filter": "Geçersiz işlem kaydı filtresi",
  "Audit log unavailable": "İşlem kaydı kullanılamıyor",
  "incident history is full": "Olayın işlem geçmişi dolu; yeni işlem eklenemiyor",
  "assignee is not an active user": "Sorumlu, etkin bir kullanıcı değil",
  "Reports unavailable": "Raporlama kullanılamıyor",
  "invalid or expired code": "Kod geçersiz ya da süresi dolmuş",
  "login expired, sign in again": "Giriş süresi doldu, yeniden giriş yapın",
  "current password is incorrect": "Mevcut parola hatalı",
  "invalid code": "Kod geçersiz",
  "no pending 2FA setup; start setup again": "Bekleyen 2FA kurulumu yok; kurulumu yeniden başlatın",
  "2FA is already enabled": "2FA zaten açık",
  "2FA is not enabled": "2FA açık değil",
  "too many failed attempts, try again later": "Çok fazla başarısız deneme, daha sonra tekrar deneyin",
  "session not found": "Oturum bulunamadı",
  "use disable to turn off your own 2FA": "Kendi 2FA'nızı kapatmak için \"Devre dışı bırak\"ı kullanın",
};

// "k: 1 ile disk toplamı arasında olmalı (en çok N GB)"
const DISK_RE = /^(.*): 1 ile disk toplamı arasında olmalı \(en çok (\d+) GB\)$/;

export function translateServerMessage(msg: string, lang: Lang): string {
  if (lang === "tr") {
    const mail = /^email recipient "(.*)" is not a valid address$/.exec(msg);
    if (mail) return `Geçersiz e-posta adresi: ${mail[1]}`;
    const failed = "report could not be sent: ";
    if (msg.startsWith(failed)) return `Rapor gönderilemedi: ${msg.slice(failed.length)}`;
    const down = "download failed: ";
    if (msg.startsWith(down)) return `İndirilemedi: ${msg.slice(down.length)}`;
    const guarded = "address is on the never-ban list: ";
    if (msg.startsWith(guarded)) return `Bu adres korunuyor, engellenemez: ${msg.slice(guarded.length)}`;
    return TR_FROM_EN[msg] ?? msg;
  }
  const exact = EXACT[msg];
  if (exact !== undefined) return exact;
  const m = DISK_RE.exec(msg);
  if (m) return `${m[1]}: must be between 1 and the disk total (at most ${m[2]} GB)`;
  for (const [tr, en] of PREFIX) {
    if (msg.startsWith(tr)) return en + translateServerMessage(msg.slice(tr.length), lang);
  }
  return msg;
}
