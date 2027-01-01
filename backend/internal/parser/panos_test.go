package parser

import (
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

// panLine sütunları konumuna göre dolduran bir PAN-OS satırı üretir (konumlar belgedeki sıradır).
func panLine(kind, sub string, n int, set map[int]string) string {
	f := make([]string, n)
	f[0], f[1], f[2], f[3], f[4], f[5], f[6] = "1", "2026/12/08 15:45:44", "012801000001", kind, sub, "2817", "2026/12/08 15:45:43"
	for i, v := range set {
		if strings.ContainsAny(v, `,"`) {
			v = `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
		}
		f[i] = v
	}
	return "<14>Dec  8 15:45:44 PA-VPN " + strings.Join(f, ",")
}

func session(extra map[int]string) map[int]string {
	m := map[int]string{7: "10.1.2.3", 8: "93.184.216.34", 9: "198.51.100.7", 10: "93.184.216.34", 11: "LAN, internet", 12: `CORP\ayse`, 14: "ssl",
		15: "vsys1", 16: "trust", 17: "untrust", 18: "ethernet1/2", 19: "ethernet1/1", 22: "4711", 23: "1", 24: "51000", 25: "443", 26: "20100", 27: "443", 29: "tcp", 30: "allow"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func traffic(extra map[int]string) map[int]string {
	m := session(map[int]string{31: "3000", 32: "1000", 33: "2000", 34: "20", 36: "65", 37: "business-and-economy", 41: "10.0.0.0-10.255.255.255", 42: "US", 44: "9", 45: "11",
		46: "tcp-fin", 52: "PA-MERKEZ", 65: "aabbccdd-0011-2233-4455-66778899aabb", 102: "2026-12-08T15:45:43.123+03:00", 106: "networking"})
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func check(t *testing.T, name string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, beklenen %v", name, got, want)
	}
}

func TestPANTraffic(t *testing.T) {
	l := Parse(msgOf(panLine("TRAFFIC", "end", 120, traffic(nil))), time.UTC)
	ip := netip.MustParseAddr
	check(t, "Vendor", l.Vendor, model.VendorPaloAlto)
	check(t, "DevID", l.DevID, "012801000001")
	check(t, "DevName", l.DevName, "PA-MERKEZ")
	check(t, "tür", l.Type+"/"+l.Subtype+"/"+l.Action, "traffic/forward/accept")
	check(t, "adres", l.SrcIP == ip("10.1.2.3") && l.DstIP == ip("93.184.216.34") && l.TransIP == ip("198.51.100.7"), true)
	check(t, "port", [3]uint16{l.SrcPort, l.DstPort, l.TransPort}, [3]uint16{51000, 443, 20100})
	check(t, "NAT", l.TranDisp, "snat")
	check(t, "bayt", [4]uint64{l.SentByte, l.RcvdByte, l.SentDelta, l.RcvdDelta}, [4]uint64{1000, 2000, 1000, 2000})
	check(t, "paket", [3]uint64{l.SentPkt, l.RcvdPkt, uint64(l.Duration)}, [3]uint64{9, 11, 65})
	check(t, "politika", l.PolicyName+"|"+l.PolUUID, "LAN, internet|aabbccdd-0011-2233-4455-66778899aabb")
	check(t, "kullanıcı", l.User+"|"+l.Extra["userdomain"], "ayse|CORP")
	check(t, "uygulama", l.App+"|"+l.AppCat+"|"+l.Service, "ssl|networking|HTTPS")
	check(t, "ülke", l.SrcCountry+"|"+l.DstCountry, "Reserved|United States")
	check(t, "arayüz", l.SrcIntf+"|"+l.Extra["srczone"], "ethernet1/2|trust")
	check(t, "LogID", l.LogID, "")
	check(t, "Ts", l.Ts, time.Date(2026, 12, 8, 12, 45, 43, 123e6, time.UTC)) // saat dilimli alan, varsayılan dilimi ezer
}

func TestPANTrafficVariants(t *testing.T) {
	// Eski sürüm: saat dilimli alan yok, varsayılan dilim kullanılır.
	old := traffic(nil)
	delete(old, 102)
	delete(old, 106)
	delete(old, 65)
	l := Parse(msgOf(panLine("TRAFFIC", "end", 53, old)), istanbul(t))
	check(t, "eski Ts", l.Ts, time.Date(2026, 12, 8, 12, 45, 43, 0, time.UTC))
	check(t, "eski ad", l.DevName, "PA-MERKEZ")

	// Yönetilen eski cihazın 1969 damgası yok sayılır.
	l = Parse(msgOf(panLine("TRAFFIC", "end", 120, traffic(map[int]string{102: "1969-12-31T16:00:00.000-08:00"}))), istanbul(t))
	check(t, "1969", l.Ts, time.Date(2026, 12, 8, 12, 45, 43, 0, time.UTC))

	// Bitmemiş oturum ara log gibidir: oturum ve bayt iki kez sayılmaz.
	l = Parse(msgOf(panLine("TRAFFIC", "start", 120, traffic(nil))), time.UTC)
	check(t, "start", l.LogID+"|"+strconv.FormatUint(l.SentDelta+l.RcvdDelta, 10), "0000000020|0")

	for act, want := range map[string]string{"deny": "deny", "drop": "drop", "drop ICMP": "drop", "reset-both": "reset", "reset client": "reset"} {
		check(t, act, Parse(msgOf(panLine("TRAFFIC", "deny", 120, traffic(map[int]string{30: act}))), time.UTC).Action, want)
	}
	// Kural izin verdi, güvenlik profili kesti.
	l = Parse(msgOf(panLine("TRAFFIC", "end", 120, traffic(map[int]string{46: "threat", 14: "incomplete"}))), time.UTC)
	check(t, "utmaction", l.Extra["utmaction"]+"|"+l.App+"|"+l.Extra["pan_app"], "block||incomplete")

	// SD-WAN listesindeki virgüller sütunları kaydırmaz.
	l = Parse(msgOf(strings.Replace(panLine("TRAFFIC", "end", 120, traffic(map[int]string{69: "LINKS"})), "LINKS", "{a,b,c}", 1)), time.UTC)
	check(t, "sd-wan", l.AppCat, "networking")

	// NAT yoksa adres yazılmaz.
	l = Parse(msgOf(panLine("TRAFFIC", "end", 120, traffic(map[int]string{9: "0.0.0.0", 10: "0.0.0.0"}))), time.UTC)
	check(t, "NAT yok", l.TranDisp == "noop" && !l.TransIP.IsValid(), true)

	// Lisanssız sanal cihaz: seri yok, ad kimlik olur.
	check(t, "seri yok", Parse(msgOf(panLine("TRAFFIC", "end", 120, traffic(map[int]string{2: "unknown"}))), time.UTC).DevID, "pan:PA-MERKEZ")
	// Bozuk/kısa satır.
	check(t, "kısa", Parse(msgOf(panLine("TRAFFIC", "end", 20, nil)), time.UTC).Type, "unparsed")
	check(t, "kesik", Parse(msgOf(`<14>x 1,2026/12/08 15:45:44,0128,TRAFFIC,"end`), time.UTC).Type, "unparsed")
}

func threat(sub, act, misc, name, sev, cat string) model.Log {
	n, uuid := 120, 76
	if sub == "url" {
		n, uuid = 125, 78
	}
	return Parse(msgOf(panLine("THREAT", sub, n, session(map[int]string{30: act, 31: misc, 32: name, 33: "malware", 34: sev, 35: "client-to-server", 38: "10.0.0.0-10.255.255.255", 39: "DE",
		59: "PA-MERKEZ", 69: cat, uuid: "aabbccdd-0011-2233-4455-66778899aabb"}))), time.UTC)
}

func TestPANThreat(t *testing.T) {
	l := threat("vulnerability", "reset-both", "site.com/a,b?x=\"1\"", "Apache Log4j RCE(91991)", "critical", "code-execution")
	check(t, "ips", strings.Join([]string{l.Type, l.Subtype, l.Action, l.Attack, l.Extra["attackid"], l.Severity, l.DstCountry, l.DevName}, "|"), "utm|ips|reset|Apache Log4j RCE|91991|critical|Germany|PA-MERKEZ")
	check(t, "ips adres", l.Hostname+" "+l.URL, `site.com site.com/a,b?x="1"`)

	for act, want := range map[string]string{"alert": "passthrough", "continue": "passthrough", "block-url": "blocked", "block-continue": "blocked"} {
		l = threat("url", act, "www.site.com:443/yol?q=1", "(9999)", "informational", "")
		check(t, "url "+act, strings.Join([]string{l.Subtype, l.Action, l.Hostname, l.URL, l.Extra["catdesc"], l.Severity, l.PolUUID[:8]}, "|"), "webfilter|"+want+"|www.site.com|www.site.com/yol?q=1|malware||aabbccdd")
	}
	l = threat("virus", "alert", "kur.exe", "Virus/Win32.X(1234)", "medium", "")
	check(t, "virus", l.Subtype+"|"+l.Action+"|"+l.Virus+"|"+l.Extra["filename"], "virus|detected|Virus/Win32.X|kur.exe")
	l = threat("file", "alert", "rapor.pdf", "Adobe PDF(52021)", "low", "")
	check(t, "izinli dosya tehdit değil", l.Subtype+"|"+l.Action+"|"+l.Attack, "app-ctrl|pass|")
	l = threat("file", "deny", "x.exe", "Windows EXE(52020)", "low", "")
	check(t, "engelli dosya", l.Subtype+"|"+l.Action, "file-filter|deny")
	l = threat("scan", "drop", "", "SCAN: TCP Port Scan(8001)", "medium", "")
	check(t, "scan", l.Subtype+"|"+l.Attack, "anomaly|SCAN: TCP Port Scan")
	l = threat("spyware", "sinkhole", "", "Suspicious DNS Query (generic:kotu.example.com)(4000001)", "high", "dns-c2")
	check(t, "c2 dns", l.Extra["botnetdomain"]+"|"+l.Extra["qname"]+"|"+l.Subtype+"|"+l.Action, "kotu.example.com|kotu.example.com|ips|blocked")
	l = threat("spyware", "sinkhole", "", "Adware:reklam.example.com(109000001)", "low", "dns-adware")
	check(t, "reklam dns", l.Extra["botnetdomain"]+"|"+l.Subtype, "|dns")
	l = threat("spyware", "drop-all-packets", "controller.php", "Bredolab.Gen Command and Control Traffic(13024)", "critical", "")
	check(t, "c2", l.Extra["botnetip"]+"|"+l.Action, "93.184.216.34|dropped")
}

func TestPANEvents(t *testing.T) {
	sys := func(sub, event, sev, msg string) model.Log {
		return Parse(msgOf(panLine("SYSTEM", sub, 26, map[int]string{8: event, 12: "general", 13: sev, 14: msg, 22: "PA-MERKEZ"})), time.UTC)
	}
	sum := func(l model.Log) string {
		src := ""
		if l.SrcIP.IsValid() {
			src = l.SrcIP.String()
		}
		return strings.Join([]string{l.Type, l.Subtype, l.Action, l.Extra["status"], l.User, src}, "|")
	}
	check(t, "giriş", sum(sys("general", "general", "informational", "User admin logged in via Web from 10.0.0.5 using https")), "event|system|login|success|admin|10.0.0.5")
	check(t, "hatalı giriş", sum(sys("auth", "auth-fail", "medium", "failed authentication for user 'admin'.  Reason: Invalid username/password. From: 192.0.2.10.")), "event|system|login|failed|admin|192.0.2.10")
	check(t, "son kullanıcı", sum(sys("auth", "auth-fail", "medium", "failed authentication for user 'ali'.  Reason: Invalid. auth profile 'LDAP', vsys 'vsys1', From: 192.0.2.10.")), "event|user|auth-fail||ali|192.0.2.10")
	check(t, "ipsec tüneli", sys("vpn", "tunnel-status-down", "critical", "Tunnel Sube:1 is down").Action, "tunnel-down")
	check(t, "eski GP", sum(sys("global-protect", "globalprotectportal-auth-fail", "medium", "GlobalProtect portal user authentication failed. Login from: 203.0.113.9, User name: veli, Reason: x.")), "event|vpn|ssl-login-fail||veli|203.0.113.9")

	lease := sys("dhcp", "lease-start", "informational", "DHCP lease started ip 192.168.1.81 --> mac 6A:eb:02:37:b0:9d - hostname KYN24U, interface ae1")
	check(t, "dhcp", strings.Join([]string{lease.SrcIP.String(), lease.Extra["srcmac"], lease.Extra["srcname"], lease.Action}, "|"), "192.168.1.81|6a:eb:02:37:b0:9d|KYN24U|lease-start")
	lease = sys("dhcp", "lease-start", "informational", "DHCP lease started ip 192.168.1.82 --> mac 6a:eb:02:37:b0:9e, interface ae1")
	check(t, "adsız dhcp", lease.SrcIP.String()+"|"+lease.Extra["srcname"], "192.168.1.82|")
	check(t, "ike", sys("vpn", "ike-nego-p1-fail-common", "informational", "IKE phase-1 negotiation is failed. Couldn't find configuration for IKE phase-1 request for peer IP 203.0.113.95[53444], ID email:test.").Extra["remip"], "203.0.113.95")
	check(t, "ike sa", sys("vpn", "ike-nego-p2-succ", "informational", "IKE phase-2 negotiation is succeeded as initiator, quick mode. Established SA: 198.51.100.5[500]-203.0.113.95[500] message id:0x1, SPI:0x1/0x2.").Extra["remip"], "203.0.113.95")
	check(t, "ike adressiz", sys("vpn", "ike-send-p2-delete", "informational", "IKE protocol IPSec SA delete message sent to peer. SPI:0xBC38289F.").Extra["remip"], "")

	cfg := Parse(msgOf(panLine("CONFIG", "0", 28, map[int]string{7: "10.0.0.5", 9: "set", 10: "admin", 11: "Web", 12: "Succeeded", 13: " vsys  vsys1 rulebase security rules Yeni", 14: "123", 21: "PA-MERKEZ"})), time.UTC)
	check(t, "ayar", strings.Join([]string{cfg.Subtype, cfg.Action, cfg.User, cfg.SrcIP.String(), cfg.Extra["cfgpath"], cfg.Extra["cfgobj"], cfg.DevName}, "|"), "system|Edit|admin|10.0.0.5|firewall.policy|Yeni|PA-MERKEZ")
	cfg = Parse(msgOf(panLine("CONFIG", "0", 28, map[int]string{9: "delete", 10: "admin", 12: "Unauthorized", 13: "mgt-config users x", 14: "önce", 16: "123", 23: "PA-MERKEZ"})), time.UTC)
	check(t, "reddedilen ayar değişiklik değil", cfg.Extra["cfgpath"]+"|"+cfg.DevName, "|PA-MERKEZ")

	cfg = Parse(msgOf(panLine("CONFIG", "0", 28, map[int]string{9: "edit", 10: "admin", 12: "Succeeded", 13: "shared address A", 14: "10.0.0.1", 15: strings.Repeat("ş", 3000), 16: "123", 23: "PA-MERKEZ"})), time.UTC)
	check(t, "önceki değer", cfg.Extra["pan_before"], "10.0.0.1")
	check(t, "sonraki değer kısalır", cfg.Extra["pan_after"], strings.Repeat("ş", 2000)+"…")

	gp := func(event, status string) model.Log {
		return Parse(msgOf(panLine("GLOBALPROTECT", "0", 50, map[int]string{7: "vsys1", 8: event, 12: "ayse", 15: "203.0.113.9", 16: "0.0.0.0", 17: "10.9.0.4", 28: status, 47: "PA-MERKEZ"})), time.UTC)
	}
	l := gp("gateway-auth", "failure")
	check(t, "gp hata", strings.Join([]string{l.Subtype, l.Action, l.User, l.Extra["remip"], l.Extra["tunnelip"], l.DevName}, "|"), "vpn|ssl-login-fail|ayse|203.0.113.9|10.9.0.4|PA-MERKEZ")
	check(t, "gp bağlandı", gp("gateway-connected", "success").Action, "tunnel-up")
	check(t, "gp çıktı", gp("gateway-logout", "success").Action, "tunnel-down")
	check(t, "bilinmeyen tür", Parse(msgOf(panLine("HIPMATCH", "0", 40, nil)), time.UTC).Type, "event")
}

// Marka algılama: her iki markanın satırı diğerininkini taklit eden metin taşıyabilir.
func TestVendorDetection(t *testing.T) {
	fg := `<189>date=2026-12-08 time=15:45:43 devid="FGT1" type="utm" subtype="webfilter" url="/1,2026/12/08 15:45:44,0128,TRAFFIC,end,1,x"`
	l := Parse(msgOf(fg), time.UTC)
	check(t, "FortiGate", l.Vendor+"|"+l.DevID+"|"+l.Type, "fortinet|FGT1|utm")
	l = threat("url", "alert", `x.com/?a= devid="FGT9" type="traffic" srcip=1.1.1.1`, "(9999)", "informational", "")
	check(t, "Palo Alto", l.Vendor+"|"+l.DevID+"|"+l.Type+"|"+l.SrcIP.String(), "paloalto|012801000001|utm|10.1.2.3")
	for _, h := range []string{"", "<14>", "<14>1 2026-12-08T15:45:44+03:00 PA-VPN - - - - ", "<14>Dec  8 15:45:44 "} {
		line := panLine("TRAFFIC", "end", 120, traffic(nil))
		l = Parse(msgOf(h+line[strings.Index(line, "1,2026"):]), time.UTC)
		check(t, "başlık "+h, l.Vendor+"|"+l.DevName, "paloalto|PA-MERKEZ")
	}
	l = Parse(msgOf("<14>Dec 8 15:45:44 anahtar: 1,2,3 bilinmeyen satır"), time.UTC)
	check(t, "başka kaynak", l.Vendor+"|"+l.Type, "|unparsed")
}

func FuzzPAN(f *testing.F) {
	f.Add(panLine("TRAFFIC", "end", 120, traffic(nil)))
	f.Add(panLine("THREAT", "spyware", 120, session(nil)))
	f.Add(panLine("SYSTEM", "auth", 26, nil))
	f.Add(`1,2026/12/08 15:45:44,x,CONFIG,"{,},"",`)
	f.Fuzz(func(_ *testing.T, s string) { Parse(msgOf(s), time.UTC) })
}

func BenchmarkPANTraffic(b *testing.B) {
	m := msgOf(panLine("TRAFFIC", "end", 120, traffic(nil)))
	b.ReportAllocs()
	for b.Loop() {
		Parse(m, time.UTC)
	}
}
