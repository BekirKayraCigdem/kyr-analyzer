// Güvenlik kaydı türü: gerçek saldırı (IPS, virüs, anomali, WAF) ya da kurum kuralına takılan kullanım
// (web süzgeci, uygulama denetimi, DNS, SSL, dosya). Sunucudaki query.Threats* ile aynıdır.
export type ThreatKind = "attack" | "policy";
