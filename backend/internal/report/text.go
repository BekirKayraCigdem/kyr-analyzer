package report

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Metinler: anahtar -> {tr, en}.
var texts = map[string][2]string{
	"title":         {"Ağ Güvenliği Raporu", "Network Security Report"},
	"title.who":     {"Kullanıcı Raporu", "User Report"},
	"who":           {"Kullanıcı", "User"},
	"who.sub":       {"Hesap bilgileri ve dönem toplamı", "Account details and period totals"},
	"who.account":   {"Hesap", "Account"},
	"who.title":     {"Unvan", "Title"},
	"who.mail":      {"E-posta", "E-mail"},
	"who.host":      {"Bilgisayar", "Computer"},
	"who.last":      {"Son etkinlik", "Last activity"},
	"urls":          {"En çok açılan adresler", "Most visited addresses"},
	"urls.sub":      {"Tam adresler (en çok son 31 gün); “?” sonrası atılır", "Full addresses (last 31 days at most); the part after “?” is removed"},
	"badusers":      {"Güvenlik kurallarına takılan kullanıcılar", "Users stopped by security rules"},
	"badusers.sub":  {"Kullanıcı adı loglarda yoksa cihazın adresi yazılır", "The device address is shown when the log has no user name"},
	"col.topthreat": {"En sık kayıt", "Most frequent record"},
	"period":        {"DÖNEM", "PERIOD"},
	"devices":       {"CİHAZLAR", "DEVICES"},
	"filter":        {"FİLTRE", "FILTER"},
	"prepared":      {"HAZIRLAYAN", "PREPARED BY"},
	"created":       {"OLUŞTURULMA", "CREATED"},
	"none":          {"Yok", "None"},
	"risk":          {"Risk puanı", "Risk score"},
	"risk.low":      {"Düşük", "Low"},
	"risk.mid":      {"Orta", "Moderate"},
	"risk.high":     {"Yüksek", "High"},
	"risk.note":     {"Dönemdeki çözülmemiş anomalilerden hesaplanır.", "Computed from unresolved anomalies in the period."},
	"summary":       {"Yönetici özeti", "Executive summary"},
	"summary.sub":   {"Dönemin ana göstergeleri ve öne çıkanlar", "Key figures and highlights for the period"},
	"logs":          {"Toplam log", "Total logs"},
	"blocked":       {"Engellenen", "Blocked"},
	"attacks":       {"Saldırı", "Attacks"},
	"records":       {"Kayıt", "Records"},
	"traffic":       {"Trafik", "Traffic"},
	"eps":           {"Ortalama log/sn", "Average logs/s"},
	"anoms":         {"Anomali", "Anomalies"},
	"vsprev":        {"önceki döneme göre", "vs previous period"},
	"highlights":    {"Öne çıkanlar", "Highlights"},
	"trend":         {"Zaman içinde etkinlik", "Activity over time"},
	"trend.sub":     {"Geçen ve engellenen log sayısı", "Passed and blocked log count"},
	"passed":        {"Diğer / izin verilen", "Other / allowed"},
	"heat":          {"Yoğunluk haritası", "Activity heatmap"},
	"heat.sub":      {"Haftanın günü ve saatine göre log sayısı", "Log count by weekday and hour"},
	"less":          {"az", "low"},
	"more":          {"çok", "high"},
	"breakdown":     {"Dağılım", "Breakdown"},
	"break.sub":     {"Eylem ve log türüne göre", "By action and log type"},
	"byaction":      {"Eylem", "Action"},
	"bytype":        {"Log türü", "Log type"},
	"talkers":       {"En aktif adresler", "Most active addresses"},
	"talk.sub":      {"Log sayısına göre ilk 10", "Top 10 by log count"},
	"src":           {"Kaynak IP", "Source IP"},
	"dst":           {"Hedef IP", "Destination IP"},
	"apps":          {"Uygulamalar ve ülkeler", "Applications and countries"},
	"apps.sub":      {"Log sayısına göre", "By log count"},
	"app":           {"Uygulama / servis", "Application / service"},
	"land":          {"Hedef ülke", "Destination country"},
	"threat":        {"Saldırılar", "Attacks"},
	"threat.sub":    {"IPS, antivirüs, anomali ve WAF modüllerinin yakaladığı olaylar", "Events caught by the IPS, antivirus, anomaly and WAF modules"},
	"threat.none":   {"Bu dönemde saldırı kaydı yok.", "No attack records in this period."},
	"policy":        {"Politika engelleri", "Policy blocks"},
	"policy.sub":    {"Kurum politikasının engellediği uygulama, site ve dosyalar; saldırı değildir", "Applications, sites and files stopped by company rules; not attacks"},
	"bymod":         {"Modül", "Module"},
	"byname":        {"Uygulama ya da site", "Application or site"},
	"bysev":         {"Önem", "Severity"},
	"bysig":         {"İmza", "Signature"},
	"anom":          {"Anomaliler", "Anomalies"},
	"anom.sub":      {"Olağan davranıştan sapan durumlar (cihaz geneli, log filtresinden bağımsız)", "Deviations from normal behaviour (whole device, regardless of the log filter)"},
	"anom.none":     {"Bu dönemde anomali yok.", "No anomalies in this period."},
	"anom.more":     {"%d anomali daha var; tamamı panelde.", "%d more anomalies; see the panel for all."},
	"logtable":      {"Log kayıtları", "Log records"},
	"logtable.sub":  {"Filtreye uyan en yeni %s kayıt", "Newest %s matching records"},
	"log.none":      {"Filtreye uyan log yok.", "No matching logs."},
	"col.time":      {"Zaman", "Time"},
	"col.type":      {"Tür", "Type"},
	"col.src":       {"Kaynak", "Source"},
	"col.dst":       {"Hedef", "Destination"},
	"col.svc":       {"Servis", "Service"},
	"col.act":       {"Eylem", "Action"},
	"col.msg":       {"Ayrıntı", "Detail"},
	"col.sev":       {"Önem", "Severity"},
	"col.what":      {"Durum", "Event"},
	"col.obs":       {"Gözlenen / beklenen", "Observed / expected"},
	"col.state":     {"Sonuç", "State"},
	"page":          {"Sayfa", "Page"},
	"nodata":        {"Veri yok", "No data"},
	"alldev":        {"Tüm cihazlar", "All devices"},

	"advice":        {"Öneriler", "Recommendations"},
	"advice.sub":    {"Bu dönemin verisine göre yapılabilecekler, önem sırasıyla", "What to do next based on this period, most important first"},
	"advice.none":   {"Bu dönem için ek bir öneri yok.", "No further recommendations for this period."},
	"a.compromised": {"%s ele geçirilmiş olabilir. Cihazı ağdan ayırın, zararlı yazılım taraması yapın ve kullanıcısının parolasını değiştirin.", "%s may be compromised. Take it off the network, scan it for malware and reset its user's password."},
	"a.passed":      {"%d tehdit algılandı ama engellenmedi. İlgili IPS, antivirüs ya da web filtresi profilinde eylemi “block” yapın.", "%d threats were detected but not blocked. Set the action to “block” in the matching IPS, antivirus or web filter profile."},
	"a.brute":       {"%d adresten tekrarlanan başarısız giriş var. Yönetim ve VPN girişlerini bilinen adreslerle sınırlayın, iki adımlı doğrulamayı açın.", "Repeated failed sign-ins came from %d addresses. Limit admin and VPN access to known addresses and turn on two-factor sign-in."},
	"a.severe":      {"Yüksek ya da kritik önemde %d açık anomali var. Anomaliler sayfasından inceleyip kapatın.", "%d open anomalies are high or critical. Review and close them on the Anomalies page."},
	"a.noutm":       {"Hiç güvenlik modülü (UTM) kaydı gelmedi. Politikalarda IPS, antivirüs ve web filtresi profillerini açıp loglarını gönderin; aksi halde saldırılar görünmez.", "No security module (UTM) logs arrived. Enable IPS, antivirus and web filter profiles on the policies and send their logs; otherwise attacks stay invisible."},
	"a.noweb":       {"Web ziyareti kaydı yok. Web filtresi profilinde “log-all-url” seçeneğini açarsanız kullanıcıların gittiği siteler raporda görünür.", "There are no web visit records. Turn on “log-all-url” in the web filter profile to see visited sites per user in this report."},
	"a.noforward":   {"İletilen trafik logu gelmiyor. Politikalarda “Log Allowed Traffic: All Sessions” seçin; kullanıcı ve uygulama trafiği ancak o zaman ölçülür.", "No forward traffic logs arrive. Set “Log Allowed Traffic: All Sessions” on the policies; user and application traffic can only be measured then."},
	"a.spray":       {"Çok sayıda adresten az denemeyle yapılan parola saldırısı var. İki adımlı doğrulamayı açın, girişi bilinen ülke ve adreslerle sınırlayın.", "Passwords are being guessed from many addresses with few attempts each. Turn on two-factor sign-in and limit access to known countries and addresses."},
	"a.nobans":      {"Tarama ya da parola denemesi yapan adresler var ama engel listesi boş. Engelleme sayfasından otomatik engellemeyi açıp güvenlik duvarına bağlayın.", "Some addresses are scanning or guessing passwords, but the ban list is empty. Turn on automatic bans on the Bans page and connect it to the firewall."},
	"devs":          {"Cihazlara göre", "By device"},
	"devs.sub":      {"Her güvenlik duvarının log ve trafik toplamı", "Log and traffic totals of each firewall"},
	"web":           {"Web kullanımı", "Web usage"},
	"web.sub":       {"En çok gidilen siteler ve kategoriler", "Most visited sites and categories"},
	"web.none":      {"Bu dönemde web ziyareti kaydı yok.", "No web visit records in this period."},
	"web.src.web":   {"Web filtresi kayıtları", "Web filter logs"},
	"web.src.dns":   {"DNS sorguları", "DNS queries"},
	"web.src.app":   {"Uygulama kontrolü kayıtları", "Application control logs"},
	"web.total":     {"%s kayıt, %s site, %s kullanıcı", "%s records, %s sites, %s users"},
	"web.sites":     {"En çok gidilen siteler", "Most visited sites"},
	"web.cats":      {"Kategoriler", "Categories"},
	"web.bad":       {"Engellenen siteler", "Blocked sites"},
	"web.bad.sub":   {"Güvenlik duvarının erişimi durdurduğu siteler", "Sites the firewall stopped access to"},
	"users":         {"Kullanıcılara göre web kullanımı", "Web usage by user"},
	"users.sub":     {"Kullanıcı adı loglarda yoksa cihazın adresi yazılır", "The device address is shown when the logs carry no user name"},
	"lands":         {"Saldırıların ülkeleri", "Attack countries"},
	"lands.sub":     {"Saldırı ve engellenen bağlantı kayıtlarındaki dış adreslere göre", "By external addresses in attack and blocked connection records"},
	"lands.from":    {"Kaynak ülke", "Source country"},
	"lands.to":      {"Hedef ülke", "Destination country"},
	"flows":         {"Saldırgan ve hedef eşleşmeleri", "Attacker and target pairs"},
	"flows.sub":     {"En önemli ve en sık 15 eşleşme", "Top 15 pairs by severity and count"},
	"ports":         {"Engellenen portlar", "Blocked ports"},
	"ports.sub":     {"Engellenen bağlantıların en çok denediği hedef portlar (en çok son 31 gün)", "Destination ports most targeted by blocked connections (last 31 days at most)"},
	"ports.none":    {"Bu dönemde engellenen bağlantı yok.", "No blocked connections in this period."},
	"bans":          {"Engellenen adresler", "Banned addresses"},
	"bans.sub":      {"Engel listesine giren adresler", "Addresses put on the ban list"},
	"bans.none":     {"Bu dönemde engel listesine giren adres yok.", "No address was banned in this period."},
	"bans.manual":   {"Elle", "Manual"},
	"bans.forever":  {"Kalıcı", "Permanent"},
	"bans.active":   {"Etkin", "Active"},
	"bans.released": {"Kaldırıldı", "Lifted"},
	"bans.expired":  {"Süresi doldu", "Expired"},
	"bans.more":     {"%d kayıt daha var; tamamı panelde.", "%d more records; see the panel for all."},
	"admin":         {"Yönetici etkinliği", "Administrator activity"},
	"admin.sub":     {"Güvenlik duvarına girişler ve ayar değişiklikleri (en çok son 31 gün)", "Firewall sign-ins and configuration changes (last 31 days at most)"},
	"admin.none":    {"Bu dönemde yönetici etkinliği yok.", "No administrator activity in this period."},

	"admin.login": {"Giriş yaptı", "Signed in"}, "admin.login_failed": {"Başarısız giriş", "Failed sign-in"}, "admin.config": {"Ayar değiştirdi", "Changed settings"},

	"col.device": {"Cihaz", "Device"}, "col.rate": {"Oran", "Share"}, "col.sent": {"Gönderilen", "Sent"}, "col.rcvd": {"Alınan", "Received"},
	"col.site": {"Site", "Site"}, "col.cat": {"Kategori", "Category"}, "col.users": {"Kullanıcı", "Users"}, "col.user": {"Kullanıcı", "User"},
	"col.dept": {"Bölüm", "Department"}, "col.visits": {"Ziyaret", "Visits"}, "col.topsites": {"En çok gittiği siteler", "Most visited sites"},
	"col.count": {"Kayıt", "Records"}, "col.passed": {"Geçen", "Passed"}, "col.port": {"Port", "Port"}, "col.sources": {"Kaynak sayısı", "Sources"},
	"col.topsrc": {"En çok deneyen", "Top source"}, "col.addr": {"Adres", "Address"}, "col.reason": {"Neden", "Reason"}, "col.start": {"Başlangıç", "Start"},
	"col.end": {"Bitiş", "End"}, "col.last": {"Son", "Last"},

	"sev.low": {"Düşük", "Low"}, "sev.medium": {"Orta", "Medium"}, "sev.high": {"Yüksek", "High"}, "sev.critical": {"Kritik", "Critical"},
	"st.open": {"Açık", "Open"}, "st.ack": {"İnceleniyor", "In review"}, "st.dismissed": {"Yanlış alarm", "False alarm"}, "st.resolved": {"Kapandı", "Closed"},

	"inc":             {"Olay", "Incident"},
	"inc.t.infection": {"Ele geçirilmiş cihaz şüphesi", "Suspected compromised host"},
	"inc.t.exfil":     {"Veri sızdırma şüphesi", "Suspected data exfiltration"},
	"inc.t.spread":    {"Yanal hareket şüphesi", "Suspected lateral movement"},
	"inc.t.admin":     {"Şüpheli yönetici işlemi", "Suspicious administrator activity"},
	"inc.t.attack":    {"Saldırı girişimi", "Attack attempt"},
	"inc.t.recon":     {"Keşif aşaması", "Reconnaissance"},
	"inc.new":         {"Yeni", "New"}, "inc.investigating": {"İnceleniyor", "In review"}, "inc.closed": {"Kapandı", "Closed"},
	"inc.closed:handled":        {"Kapandı: gereği yapıldı", "Closed: handled"},
	"inc.closed:false_positive": {"Kapandı: yanlış alarm", "Closed: false alarm"},
	"inc.closed:quiet":          {"Kapandı: etkinlik durdu", "Closed: activity stopped"},
	"inc.subject":               {"Konu", "Subject"},
	"inc.info":                  {"Künye", "Details"}, "inc.info.sub": {"Olayın durumu ve kapsamı", "State and scope of the incident"},
	"inc.state":   {"Durum", "Status"},
	"inc.devices": {"Cihazlar", "Devices"}, "inc.first": {"Başlangıç", "Started"}, "inc.last": {"Son görülme", "Last seen"},
	"inc.assignee": {"Sorumlu", "Assignee"}, "inc.actors": {"İlgili adres ve kullanıcılar", "Related addresses and users"}, "inc.victims": {"Etkilenenler", "Affected"},
	"inc.findings": {"Bulgular", "Findings"}, "inc.findings.sub": {"Olayı oluşturan anomaliler, başlama sırasıyla", "Anomalies that make up the incident, in order of start"},
	"inc.attacks": {"Saldırı kayıtları", "Attack records"}, "inc.attacks.sub": {"Olaydaki adreslerin saldırıları ve onlara ulaşan engellenmemiş saldırılar (en çok 50 satır, 7 gün)", "Attacks by the addresses involved and unblocked attacks that reached them (50 rows at most, 7 days)"},
	"inc.attacks.none": {"Bu adreslere ait saldırı kaydı yok.", "No attack records for these addresses."},
	"inc.history":      {"İşlem geçmişi", "Activity"}, "inc.history.sub": {"Durum değişiklikleri ve notlar", "Status changes and notes"},
	"inc.created": {"Olay açıldı", "Incident opened"}, "inc.reopened": {"Olay ağırlaştığı için yeniden açıldı", "Reopened because it became more severe"},
	"inc.assigned": {"Sorumlu: %s", "Assigned to %s"}, "inc.unassigned": {"Sorumlu kaldırıldı", "Assignee removed"}, "inc.system": {"Sistem", "System"},
	"col.finding": {"Bulgu", "Finding"}, "col.sig": {"Saldırı", "Attack"},
	"k.log_spike":         {"Log hacminde ani artış", "Sudden increase in logs"},
	"k.log_drop":          {"Log akışında düşüş", "Drop in log flow"},
	"k.deny_spike":        {"Engellenen trafikte ani artış", "Increase in blocked connections"},
	"k.threat_spike":      {"Tehdit kayıtlarında ani artış", "Increase in threats"},
	"k.upload_spike":      {"Olağan dışı veri çıkışı", "Unusual data upload"},
	"k.port_scan":         {"Port taraması", "Port scan"},
	"k.host_sweep":        {"Ağ taraması", "Network sweep"},
	"k.incident":          {"Açık olay", "Open incident"},
	"k.attacks":           {"Yinelenen ağır saldırı", "Repeated severe attacks"},
	"k.service_brute":     {"Açık servise parola denemesi", "Password guessing on an open service"},
	"k.outbreak":          {"Zararlı yazılım yayılımı", "Malware outbreak"},
	"k.network":           {"Aynı ağdan birden çok saldırgan", "Several attackers in one network"},
	"k.intel":             {"Tehdit istihbaratındaki saldırgan", "Attacker on a threat list"},
	"k.brute_force":       {"Kaba kuvvet saldırısı", "Repeated failed sign-ins"},
	"k.password_spray":    {"Parola püskürtme", "Distributed password attack"},
	"k.new_admin_source":  {"Yeni adresten yönetici oturumu", "Admin sign-in from a new address"},
	"k.new_country":       {"Yeni ülkeyle trafik", "Country seen for the first time"},
	"k.new_threat":        {"İlk kez görülen tehdit imzası", "Threat seen for the first time"},
	"k.impossible_travel": {"İmkânsız seyahat", "Sign-ins from two distant countries"},
	"k.new_login_country": {"Yeni ülkeden oturum açma", "Account sign-in from a new country"},
	"k.odd_hour_login":    {"Olağan dışı saatte oturum açma", "Sign-in at an unusual hour"},
	"k.new_upload_dest":   {"Yeni hedefe yüklü veri çıkışı", "Large upload to a new destination"},
	"k.slow_upload":       {"Güne yayılan veri çıkışı", "Upload spread over the day"},
	"k.new_exposure":      {"İnternete yeni açılan servis", "Service newly open to the internet"},
	"k.compromised_host":  {"Ele geçirilmiş cihaz şüphesi", "Possibly compromised host"},
	"k.threat_passed":     {"Engellenmeyen tehdit", "Threat not blocked"},
	"k.beacon":            {"C2 bağlantısı şüphesi", "Regular outbound connection"},
	"k.lateral_movement":  {"Yanal hareket", "Sign of lateral movement"},
	"k.dns_tunnel":        {"DNS tünelleme şüphesi", "Suspected DNS tunnel"},
	"k.config_change":     {"Kritik yapılandırma değişikliği", "Sensitive configuration change"},
	"k.watchlist_hit":     {"İzleme listesi eşleşmesi", "Watchlist match"},
	"k.intel_contact":     {"Tehdit istihbaratındaki adrese bağlantı", "Connection to a listed threat address"},
	"k.intel_inbound":     {"Tehdit istihbaratındaki adresten bağlantı", "Connection from a listed threat address"},
	"k.resource_high":     {"Yüksek CPU ya da bellek kullanımı", "High resource usage"},

	"spray.vpn":   {"VPN girişi", "VPN sign-in"},
	"spray.admin": {"Yönetim girişi", "Admin sign-in"},

	"i.empty":  {"Bu dönemde filtreye uyan log yok.", "No logs match the filter in this period."},
	"i.block":  {"Logların %s kadarı engellenen bağlantı (%s kayıt).", "%s of the logs are blocked connections (%s records)."},
	"i.peak":   {"En yoğun zaman %s: %s log.", "Busiest time was %s with %s logs."},
	"i.src":    {"En aktif kaynak %s; logların %s kadarını üretti.", "Most active source is %s, producing %s of the logs."},
	"i.up":     {"Log sayısı önceki döneme göre %s arttı.", "Log volume rose %s from the previous period."},
	"i.down":   {"Log sayısı önceki döneme göre %s azaldı.", "Log volume fell %s from the previous period."},
	"i.threat": {"%s saldırı kaydı var.", "There are %s attack records."},
	"i.nothr":  {"Saldırı kaydı yok. Kurum politikasının engellediği güvenlik kaydı: %s.", "No attack records. Security records from company rules: %s."},
	"i.anom":   {"%d anomali bulundu, %d tanesi hâlâ açık.", "%d anomalies were found, %d still open."},
	"i.noanom": {"Anomali bulunmadı.", "No anomalies were found."},

	"today":         {"Bugün", "Today"},
	"col.risk":      {"Risk", "Risk"},
	"col.first":     {"İlk görülme", "First seen"},
	"post":          {"Güvenlik durumu", "Security posture"},
	"post.sub":      {"Raporun hazırlandığı andaki durum (log filtresinden bağımsız)", "State at the time of the report (regardless of the log filter)"},
	"post.score":    {"Güvenlik puanı", "Security score"},
	"post.best":     {"100 en iyi", "100 is best"},
	"post.good":     {"İyi", "Good"},
	"post.fair":     {"Geliştirilmeli", "Needs improvement"},
	"post.critical": {"Kritik", "Critical"},
	"post.weak":     {"Riskli", "At risk"},
	"post.critopen": {"Açık bir kritik bulgu var.", "A critical finding is open."},
	"post.scanoff":  {"Anomali taraması kapalı: puan yalnız servis, politika ve cihaz durumuna bakıyor.", "Anomaly scanning is off: the score only covers services, policies and devices."},
	"post.history":  {"Puanın geçmişi", "Score history"},
	"post.multi":    {"Geçmiş, tek cihaz ya da bütün cihazlar için tutulur.", "History is kept for one device or for all devices."},
	"post.short":    {"Geçmiş için henüz yeterli kayıt yok.", "Not enough history yet."},
	"post.up":       {"%s gününden beri %d puan yükseldi", "Since %s: up %d points"},
	"post.down":     {"%s gününden beri %d puan düştü", "Since %s: down %d points"},
	"post.same":     {"%s gününden beri değişmedi", "Unchanged since %s"},
	"post.areas":    {"Alanlara göre kaybedilen puan", "Points lost by area"},
	"post.devs":     {"Güvenlik duvarlarının puanı", "Score of each firewall"},
	"post.points":   {"Puan", "Points"},
	"post.reason":   {"Puanı düşüren neden", "What lowers the score"},
	"post.count":    {"Adet", "Count"},
	"post.where":    {"Nerede", "Where"},
	"post.clean":    {"Puanı düşüren bir sorun yok.", "Nothing is lowering the score."},
	"i.score":       {"Güvenlik puanı 100 üzerinden %d: %s.", "The security score is %d out of 100: %s."},
	"a.exposed":     {"İnternetten ulaşılan %d riskli servis var. Gerekmiyorsa dışarıya kapatın; gerekiyorsa VPN arkasına alın ya da bilinen adreslerle sınırlayın.", "%d risky services are reachable from the internet. Close them if they are not needed; otherwise put them behind a VPN or limit them to known addresses."},

	"post.a.attack": {"Saldırı belirtileri", "Signs of attack"}, "post.a.accounts": {"Hesaplar ve yönetim erişimi", "Accounts and admin access"}, "post.a.data": {"Veri sızıntısı", "Data leaks"},
	"post.a.exposure": {"Dışa açık servisler", "Exposed services"}, "post.a.rules": {"Güvenlik duvarı politikaları", "Firewall policies"}, "post.a.devices": {"Cihazlar ve kayıt akışı", "Devices and log flow"},
	"k.exposed_high": {"İnternete açık riskli servis", "Risky service open to the internet"}, "k.exposed_medium": {"Saldırı alan ya da kısmen açık servis", "Service under attack or partly open"},
	"k.rule_broad": {"Çok geniş politika", "Overly broad policy"}, "k.rule_unused": {"Kullanılmayan politika", "Unused policy"}, "k.device_silent": {"Kayıt göndermeyen cihaz", "Device not sending logs"},

	"host":          {"Riskli iç cihazlar", "Internal hosts at risk"},
	"host.sub":      {"Olay, bulgu, dışa açık servis ve saldırı kayıtlarına göre, en riskli üstte (log filtresinden bağımsız)", "Based on incidents, findings, exposed services and attack records, riskiest first (regardless of the log filter)"},
	"host.none":     {"Bu dönemde risk belirtisi olan iç cihaz yok.", "No internal host showed signs of risk in this period."},
	"host.high":     {"Yüksek riskli", "High risk"},
	"host.medium":   {"Orta riskli", "Medium risk"},
	"host.open":     {"Açık olayı olan", "With an open incident"},
	"host.internet": {"İnternete açık", "Exposed to the internet"},
	"host.incident": {"Olay #%d: %s", "Incident #%d: %s"},
	"host.exposed":  {"İnternete açık %s servis", "%s exposed services"},
	"host.out":      {"cihazdan çıkan %s saldırı kaydı", "%s attack records from the host"},
	"host.passed":   {"%s engellenmeyen saldırı", "%s attacks not blocked"},
	"exp":           {"Dışa açık servisler", "Exposed services"},
	"exp.sub":       {"Dönemde internetten ulaşılan servisler, en riskli üstte (log filtresinden bağımsız)", "Services reached from the internet in the period, riskiest first (regardless of the log filter)"},
	"exp.none":      {"Bu dönemde internetten ulaşılan servis yok.", "No service was reached from the internet in this period."},
	"exp.total":     {"Açık servis", "Open services"},
	"exp.high":      {"Yüksek riskli", "High risk"},
	"exp.new":       {"Son 14 günde açılan", "Opened in the last 14 days"},
	"exp.passedall": {"Engellenmeyen saldırı", "Attacks not blocked"},
	"exp.public":    {"Dış adres", "Public address"},
	"exp.server":    {"Sunucu", "Server"},
	"exp.firewall":  {"güvenlik duvarı", "firewall"},
	"exp.srcs":      {"Kaynak", "Sources"},
	"exp.isnew":     {"Yeni", "New"},
	"exp.passed":    {"%s saldırı engellenmedi", "%s attacks not blocked"},
	"exp.blocked":   {"%s saldırı engellendi", "%s attacks blocked"},
	"exp.remote":    {"uzak yönetim", "remote access"},
	"exp.files":     {"dosya paylaşımı", "file sharing"},
	"exp.db":        {"veritabanı ya da dizin", "database or directory"},
	"exp.silent":    {"yanıt yok", "no answer"},

	"acc":        {"Hesap güvenliği", "Account security"},
	"acc.sub":    {"VPN'e ve güvenlik duvarı yönetimine giren hesaplar, en riskli üstte (log filtresinden bağımsız)", "Accounts signing in to VPN and firewall administration, riskiest first (regardless of the log filter)"},
	"acc.none":   {"Bu dönemde giriş yapan hesap yok.", "No account signed in during this period."},
	"acc.total":  {"Giriş yapan hesap", "Accounts signed in"},
	"acc.risky":  {"Riskli hesap", "Accounts at risk"},
	"acc.admins": {"Yönetici hesabı", "Administrator accounts"},
	"acc.fails":  {"Başarısız deneme", "Failed attempts"},
	"acc.clean":  {"Yok", "None"},
	"acc.found":  {"Bulgular", "Findings"},
	"acc.logins": {"Giriş", "Sign-ins"},
	"acc.failed": {"Başarısız", "Failed"},
	"acc.lands":  {"Ülkeler", "Countries"},

	"up":          {"Dışarıya gönderilen veri", "Data sent out"},
	"up.sub":      {"İç ağdan internete gönderim; günler UTC'ye göredir (log filtresinden bağımsız)", "Uploads from the local network to the internet; days are in UTC (regardless of the log filter)"},
	"up.none":     {"Bu dönemde dışarıya veri gönderimi kaydı yok.", "No upload records in this period."},
	"up.total":    {"Gönderilen veri", "Data sent"},
	"up.change":   {"Değişim", "Change"},
	"up.hosts":    {"Gönderen cihaz", "Sending devices"},
	"up.fresh":    {"yeni", "new"},
	"up.new":      {"Yeni hedef", "New destinations"},
	"up.daily":    {"Günlük gönderim", "Daily upload"},
	"up.channels": {"Gönderim yolu", "How it was sent"},
	"up.dests":    {"En çok gönderilen kurumlar", "Top destinations"},
	"up.top":      {"En çok gönderdiği", "Top destination"},
	"up.storage":  {"Bulut depolama", "Cloud storage"}, "up.transfer": {"Dosya aktarımı (FTP, SSH, SMB)", "File transfer (FTP, SSH, SMB)"}, "up.mail": {"E-posta", "Email"}, "up.p2p": {"Eşler arası paylaşım", "Peer-to-peer"},
	"up.tunnel": {"VPN ve vekil sunucu", "VPN and proxy"}, "up.remote": {"Uzak masaüstü", "Remote desktop"}, "up.web": {"Web", "Web"}, "up.other": {"Diğer", "Other"},
}

var months = [2][12]string{
	{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"},
	{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
}

var weekdays = [2][7]string{{"Pzt", "Sal", "Çar", "Per", "Cum", "Cmt", "Paz"}, {"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}}

type lang int

func langOf(s string) lang {
	if s == "en" {
		return 1
	}
	return 0
}

func (l lang) t(key string, args ...any) string {
	s, ok := texts[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return s[l]
	}
	return fmt.Sprintf(s[l], args...)
}

// num tam sayıyı binlik ayraçla yazar.
func (l lang) num(v float64) string {
	s := strconv.FormatInt(int64(math.Round(math.Abs(v))), 10)
	sep := "."
	if l == 1 {
		sep = ","
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + sep + s[i:]
	}
	if v < 0 {
		return "-" + s
	}
	return s
}

func (l lang) dec(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if l == 0 {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// short büyük sayıyı kısaltır (12,3 bin / 12.3K).
func (l lang) short(v float64) string {
	units := [2][4]string{{"", " bin", " Mn", " Mr"}, {"", "K", "M", "B"}}
	i := 0
	for v >= 1000 && i < 3 {
		v /= 1000
		i++
	}
	if i == 0 {
		return l.num(v)
	}
	return strings.TrimSuffix(strings.TrimSuffix(l.dec(v, 1), ",0"), ".0") + units[l][i]
}

func (l lang) bytes(v float64) string {
	u := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for v >= 1024 && i < len(u)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return l.num(v) + " B"
	}
	return l.dec(v, 1) + " " + u[i]
}

func (l lang) pct(ratio float64) string {
	p := ratio * 100
	d := 0
	if p < 10 && p > 0 {
		d = 1
	}
	if l == 0 {
		return "%" + l.dec(p, d)
	}
	return l.dec(p, d) + "%"
}

func (l lang) date(t time.Time) string {
	return fmt.Sprintf("%d %s %d %s", t.Day(), months[l][t.Month()-1], t.Year(), t.Format("15:04"))
}

// observed anomalinin gözlenen/beklenen değerini türüne uygun birimle yazar.
func (l lang) observed(kind string, obs, exp float64) string {
	switch kind {
	case "new_upload_dest":
		return l.bytes(obs) + " / 0"
	case "upload_spike", "slow_upload":
		return l.bytes(obs) + " / " + l.bytes(exp)
	case "resource_high":
		return l.pct(obs/100) + " / " + l.pct(exp/100)
	case "new_admin_source", "new_country", "new_threat", "compromised_host", "threat_passed", "beacon", "config_change", "watchlist_hit", "intel_contact", "intel_inbound", "new_exposure", "impossible_travel", "new_login_country", "odd_hour_login":
		return l.num(obs) + " / 0"
	}
	return l.num(obs) + " / " + l.num(exp)
}

// entity anomalinin konusunu okunur yazar ("dst:Brazil" -> "Brazil").
func (l lang) entity(kind, e string) string {
	if kind == "password_spray" {
		return l.t("spray." + e)
	}
	if kind == "new_country" {
		if _, v, ok := strings.Cut(e, ":"); ok {
			return v
		}
	}
	return e
}

// insights verilerden okunur cümleler çıkarır.
func (d *Data) insights() []string {
	l := langOf(d.Spec.Lang)
	total := float64(d.Cur.Logs)
	if total == 0 {
		return []string{l.t("i.empty")}
	}
	var out []string
	if s := d.Posture; s != nil && s.HasData {
		out = append(out, l.t("i.score", s.Score, l.t("post."+s.Level)))
	}
	if d.HasPrev && d.Prev.Logs > 0 {
		c := total/float64(d.Prev.Logs) - 1
		if c >= 0.05 {
			out = append(out, l.t("i.up", l.pct(c)))
		} else if c <= -0.05 {
			out = append(out, l.t("i.down", l.pct(-c)))
		}
	}
	if d.Cur.Blocked > 0 {
		out = append(out, l.t("i.block", l.pct(float64(d.Cur.Blocked)/total), l.num(float64(d.Cur.Blocked))))
	}
	var peak bucket
	for _, b := range d.Series {
		if b.Passed+b.Denied > peak.Passed+peak.Denied {
			peak = b
		}
	}
	if v := peak.Passed + peak.Denied; v > 0 {
		out = append(out, l.t("i.peak", l.date(peak.T.In(d.Loc)), l.num(v)))
	}
	if len(d.Src) > 0 {
		out = append(out, l.t("i.src", d.Src[0].Key, l.pct(min(1, float64(d.Src[0].Logs)/total))))
	}
	if d.Cur.Attacks > 0 {
		out = append(out, l.t("i.threat", l.num(float64(d.Cur.Attacks))))
	} else {
		out = append(out, l.t("i.nothr", l.num(float64(d.Cur.Threats))))
	}
	if n := len(d.Anomalies); n > 0 {
		open := 0
		for _, a := range d.Anomalies {
			if a.Status == "open" || a.Status == "ack" {
				open++
			}
		}
		out = append(out, l.t("i.anom", n, open))
	} else {
		out = append(out, l.t("i.noanom"))
	}
	return out
}
