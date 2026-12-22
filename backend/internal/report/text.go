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
	"title":        {"Ağ Güvenliği Raporu", "Network Security Report"},
	"period":       {"DÖNEM", "PERIOD"},
	"devices":      {"CİHAZLAR", "DEVICES"},
	"filter":       {"SÜZGEÇ", "FILTER"},
	"prepared":     {"HAZIRLAYAN", "PREPARED BY"},
	"created":      {"OLUŞTURULMA", "CREATED"},
	"none":         {"Yok", "None"},
	"risk":         {"Risk puanı", "Risk score"},
	"risk.low":     {"Düşük", "Low"},
	"risk.mid":     {"Orta", "Moderate"},
	"risk.high":    {"Yüksek", "High"},
	"risk.note":    {"Dönemdeki çözülmemiş anomalilerden hesaplanır.", "Computed from unresolved anomalies in the period."},
	"summary":      {"Yönetici özeti", "Executive summary"},
	"summary.sub":  {"Dönemin ana göstergeleri ve öne çıkanlar", "Key figures and highlights for the period"},
	"logs":         {"Toplam log", "Total logs"},
	"blocked":      {"Engellenen", "Blocked"},
	"threats":      {"Tehdit", "Threats"},
	"traffic":      {"Trafik", "Traffic"},
	"eps":          {"Ortalama log/sn", "Average logs/s"},
	"anoms":        {"Anomali", "Anomalies"},
	"vsprev":       {"önceki döneme göre", "vs previous period"},
	"highlights":   {"Öne çıkanlar", "Highlights"},
	"trend":        {"Zaman içinde etkinlik", "Activity over time"},
	"trend.sub":    {"Geçen ve engellenen log sayısı", "Passed and blocked log count"},
	"passed":       {"Diğer / izin verilen", "Other / allowed"},
	"heat":         {"Yoğunluk haritası", "Activity heatmap"},
	"heat.sub":     {"Haftanın günü ve saatine göre log sayısı", "Log count by weekday and hour"},
	"less":         {"az", "low"},
	"more":         {"çok", "high"},
	"breakdown":    {"Dağılım", "Breakdown"},
	"break.sub":    {"Eylem ve log türüne göre", "By action and log type"},
	"byaction":     {"Eylem", "Action"},
	"bytype":       {"Log türü", "Log type"},
	"talkers":      {"En aktif adresler", "Most active addresses"},
	"talk.sub":     {"Log sayısına göre ilk 10", "Top 10 by log count"},
	"src":          {"Kaynak IP", "Source IP"},
	"dst":          {"Hedef IP", "Destination IP"},
	"apps":         {"Uygulamalar ve ülkeler", "Applications and countries"},
	"apps.sub":     {"Log sayısına göre", "By log count"},
	"app":          {"Uygulama / servis", "Application / service"},
	"land":         {"Hedef ülke", "Destination country"},
	"threat":       {"Tehditler", "Threats"},
	"threat.sub":   {"Güvenlik modüllerinin (UTM) yakaladığı olaylar", "Events caught by the security modules (UTM)"},
	"threat.none":  {"Bu dönemde tehdit kaydı yok.", "No threat records in this period."},
	"bysev":        {"Önem", "Severity"},
	"bysig":        {"İmza", "Signature"},
	"anom":         {"Anomaliler", "Anomalies"},
	"anom.sub":     {"Olağan davranıştan sapan durumlar (cihaz geneli, log süzgecinden bağımsız)", "Deviations from normal behaviour (whole device, regardless of the log filter)"},
	"anom.none":    {"Bu dönemde anomali yok.", "No anomalies in this period."},
	"anom.more":    {"%d anomali daha var; tamamı panelde.", "%d more anomalies; see the panel for all."},
	"logtable":     {"Log kayıtları", "Log records"},
	"logtable.sub": {"Süzgece uyan en yeni %s kayıt", "Newest %s matching records"},
	"log.none":     {"Süzgece uyan log yok.", "No matching logs."},
	"col.time":     {"Zaman", "Time"},
	"col.type":     {"Tür", "Type"},
	"col.src":      {"Kaynak", "Source"},
	"col.dst":      {"Hedef", "Destination"},
	"col.svc":      {"Servis", "Service"},
	"col.act":      {"Eylem", "Action"},
	"col.msg":      {"Ayrıntı", "Detail"},
	"col.sev":      {"Önem", "Severity"},
	"col.what":     {"Durum", "Event"},
	"col.obs":      {"Gözlenen / beklenen", "Observed / expected"},
	"col.state":    {"Sonuç", "State"},
	"page":         {"Sayfa", "Page"},
	"nodata":       {"Veri yok", "No data"},
	"alldev":       {"Tüm cihazlar", "All devices"},

	"sev.low": {"Düşük", "Low"}, "sev.medium": {"Orta", "Medium"}, "sev.high": {"Yüksek", "High"}, "sev.critical": {"Kritik", "Critical"},
	"st.open": {"Açık", "Open"}, "st.ack": {"İnceleniyor", "In review"}, "st.dismissed": {"Yanlış alarm", "False alarm"}, "st.resolved": {"Kapandı", "Closed"},

	"k.log_spike":        {"Log sayısında ani artış", "Sudden increase in logs"},
	"k.log_drop":         {"Log akışında düşüş", "Drop in log flow"},
	"k.deny_spike":       {"Engellenen bağlantılarda artış", "Increase in blocked connections"},
	"k.threat_spike":     {"Tehditlerde artış", "Increase in threats"},
	"k.upload_spike":     {"Olağan dışı veri gönderimi", "Unusual data upload"},
	"k.port_scan":        {"Port taraması", "Port scan"},
	"k.host_sweep":       {"Ağ taraması", "Network sweep"},
	"k.brute_force":      {"Tekrarlanan başarısız giriş", "Repeated failed sign-ins"},
	"k.new_admin_source": {"Yeni adresten yönetici girişi", "Admin sign-in from a new address"},
	"k.new_country":      {"İlk kez görülen ülke", "Country seen for the first time"},
	"k.new_threat":       {"İlk kez görülen tehdit", "Threat seen for the first time"},
	"k.compromised_host": {"Ele geçirilmiş olabilecek cihaz", "Possibly compromised host"},
	"k.threat_passed":    {"Engellenmeyen tehdit", "Threat not blocked"},
	"k.beacon":           {"Düzenli dış bağlantı", "Regular outbound connection"},
	"k.lateral_movement": {"Ağ içinde yayılma belirtisi", "Sign of lateral movement"},
	"k.dns_tunnel":       {"DNS tüneli şüphesi", "Suspected DNS tunnel"},
	"k.config_change":    {"Hassas ayar değişikliği", "Sensitive configuration change"},
	"k.watchlist_hit":    {"İzleme listesi eşleşmesi", "Watchlist match"},
	"k.resource_high":    {"Yüksek kaynak kullanımı", "High resource usage"},

	"i.empty":  {"Bu dönemde süzgece uyan log yok.", "No logs match the filter in this period."},
	"i.block":  {"Logların %s kadarı engellenen bağlantı (%s kayıt).", "%s of the logs are blocked connections (%s records)."},
	"i.peak":   {"En yoğun zaman %s: %s log.", "Busiest time was %s with %s logs."},
	"i.src":    {"En aktif kaynak %s; logların %s kadarını üretti.", "Most active source is %s, producing %s of the logs."},
	"i.up":     {"Log sayısı önceki döneme göre %s arttı.", "Log volume rose %s from the previous period."},
	"i.down":   {"Log sayısı önceki döneme göre %s azaldı.", "Log volume fell %s from the previous period."},
	"i.threat": {"%s tehdit kaydı var.", "There are %s threat records."},
	"i.nothr":  {"Güvenlik modülleri tehdit kaydı üretmedi.", "The security modules recorded no threats."},
	"i.anom":   {"%d anomali bulundu, %d tanesi hâlâ açık.", "%d anomalies were found, %d still open."},
	"i.noanom": {"Anomali bulunmadı.", "No anomalies were found."},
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
	case "upload_spike":
		return l.bytes(obs) + " / " + l.bytes(exp)
	case "resource_high":
		return l.pct(obs/100) + " / " + l.pct(exp/100)
	case "new_admin_source", "new_country", "new_threat", "compromised_host", "threat_passed", "beacon", "config_change", "watchlist_hit":
		return l.num(obs) + " / 0"
	}
	return l.num(obs) + " / " + l.num(exp)
}

// entity anomalinin konusunu okunur yazar ("dst:Brazil" -> "Brazil").
func entity(kind, e string) string {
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
	if d.Cur.Threats > 0 {
		out = append(out, l.t("i.threat", l.num(float64(d.Cur.Threats))))
	} else {
		out = append(out, l.t("i.nothr"))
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
