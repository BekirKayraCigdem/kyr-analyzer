package settings

func i64(n int64) *int64 { return &n }

// ProfilePresets profil seçilince ön yüzün formda doldurduğu değerlerdir.
// Profil yalnız bir etikettir; uygulama kancası yoktur.
var ProfilePresets = map[string]map[string]any{
	"long":     {"compression.level": "9", "ingest.store_raw": false},
	"balanced": {"compression.level": "3", "ingest.store_raw": true},
	"detailed": {"compression.level": "3", "ingest.store_raw": true, "retention.minute_days": int64(180)},
}

// defs kayıt sırasıyla ayar tanımlarıdır.
// retention.disk_cap_gb üst sınırı (diskin toplamı) çalışma zamanında bilinir;
// bu yüzden Max nildir. 0 "henüz hesaplanmadı" demektir ve Normalize kabul eder;
// kullanıcı PUT'ları için 1 <= değer <= disk toplamı kuralını API uygular.
var defs = []Def{
	{Key: "retention.raw_days", Module: "retention", Label: "Ham log saklama süresi",
		Help: "Bu süreden eski loglar silinir. 0 sınırsız demektir.",
		Kind: KindInt, Default: int64(0), Min: i64(0), Max: i64(3650), Unit: "gün"},
	{Key: "retention.archive", Module: "retention", Label: "Silinmeden önce arşivle",
		Help: "Açıkken süresi dolan ya da disk sınırı yüzünden silinecek günlük loglar önce arşivlenir; arşivden geri yüklenebilir.",
		Kind: KindBool, Default: true},
	{Key: "retention.archive_days", Module: "retention", Label: "Arşiv saklama süresi",
		Help: "Bu süreden eski arşivler silinir. 0 sınırsız demektir.",
		Kind: KindInt, Default: int64(0), Min: i64(0), Max: i64(3650), Unit: "gün"},
	{Key: "retention.disk_cap_gb", Module: "retention", Label: "Disk üst sınırı",
		Help: "Aşılırsa en eski günlük veri silinir. 0: henüz hesaplanmadı (collector ilk açılışta doldurur). Kullanıcı yazması için 1 ile disk toplamı arası sınırı API denetler.",
		Kind: KindInt, Default: int64(0), Min: i64(0), Unit: "GB"},
	{Key: "profile", Module: "profile", Label: "Profil",
		Help: "Yalnız bir etikettir; seçince ilgili alanlar önayarla doldurulur.",
		Kind: KindEnum, Default: "balanced", Enum: []EnumOpt{
			{"long", "Uzun saklama"}, {"balanced", "Dengeli"}, {"detailed", "Ayrıntılı"}}},
	{Key: "compression.level", Module: "compression", Label: "Sıkıştırma seviyesi",
		Help: "Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer.",
		Kind: KindEnum, Default: "3", Advanced: true, Enum: []EnumOpt{
			{"1", "Hızlı"}, {"3", "Dengeli"}, {"9", "Maksimum"}}},
	{Key: "ingest.store_raw", Module: "ingest", Label: "Ham mesajı sakla",
		Help: "Kapatılırsa yeni loglarda ham mesaj saklanmaz.",
		Kind: KindBool, Default: true, Advanced: true},
	{Key: "retention.minute_days", Module: "retention", Label: "Dakika özeti saklama süresi",
		Kind: KindInt, Default: int64(90), Min: i64(1), Max: i64(365), Unit: "gün", Advanced: true},
	{Key: "retention.hour_days", Module: "retention", Label: "Saat özeti saklama süresi",
		Kind: KindInt, Default: int64(730), Min: i64(30), Max: i64(3650), Unit: "gün", Advanced: true},
	{Key: "filters.rules", Module: "filters", Label: "Filtre kuralları",
		Help: "Eşleşen loglar bilinçli olarak saklanmaz ve filtrelenen sayacında sayılır. Alanlardan en az biri dolu olmalı; en fazla 50 kural.",
		Kind: KindRules, Default: []Rule{}, Advanced: true, Validate: validateRules},
	{Key: "devices.accept_mode", Module: "devices", Label: "Cihaz kabul modu",
		Help: "Yalnız kayıtlı cihazlar seçilirse kayıtsız göndericilerin logları saklanmaz; sayılır ve Cihazlar sayfasında listelenir.",
		Kind: KindEnum, Default: "auto", Enum: []EnumOpt{
			{"auto", "Herkesi kabul et"}, {"registered", "Yalnız kayıtlı cihazlar"}}},
	{Key: "geoip.auto_update", Module: "geoip", Label: "IP veritabanını otomatik güncelle",
		Help: "Açıkken DB-IP Lite verisi ayda bir indirilir. Kapalıyken yalnızca elle yükleme yapılır.",
		Kind: KindBool, Default: true},
	{Key: "anomaly.enabled", Module: "anomaly", Label: "Anomali tespiti",
		Help: "Açıkken loglar 5 dakikada bir taranır; olağan dışı durumlar Anomaliler sayfasında listelenir.",
		Kind: KindBool, Default: true},
	{Key: "anomaly.sensitivity", Module: "anomaly", Label: "Anomali duyarlılığı",
		Help: "Yüksek duyarlılık daha küçük sapmaları da bildirir, yanlış alarm artabilir.",
		Kind: KindEnum, Default: "medium", Enum: []EnumOpt{
			{"low", "Düşük"}, {"medium", "Orta"}, {"high", "Yüksek"}}},
}
