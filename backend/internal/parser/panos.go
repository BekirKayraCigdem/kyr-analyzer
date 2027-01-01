package parser

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/model"
)

// Palo Alto (PAN-OS) logları FortiGate sözlüğüne çevrilir: sorgular, özetler ve anomali kuralları
// tek sözlükle çalışır. Özgün değerler Extra'da pan_ önekiyle, satırın tamamı Raw'da durur.
// Alan sırası: PAN-OS "Syslog Field Descriptions" (varsayılan CSV biçimi; CEF/LEEF desteklenmez).

const panTime = "2006/01/02 15:04:05"

// panBody satır PAN-OS CSV'si ise sütunların başladığı metni verir. Biçim:
// [syslog başlığı] 1,2026/12/30 10:00:00,<seri>,<TÜR>,... İlk virgülden önce '=' varsa satır anahtar=değer
// biçimindedir: FortiGate kaydındaki bir adres PAN-OS satırını taklit edemez.
func panBody(s string) (string, bool) {
	c := strings.IndexByte(s, ',')
	if c < 1 || len(s) < c+21 || s[c+20] != ',' || s[c-1] < '0' || s[c-1] > '9' || strings.IndexByte(s[:c], '=') >= 0 {
		return "", false
	}
	for i, ch := range []byte(s[c+1 : c+20]) {
		switch i {
		case 4, 7:
			if ch != '/' {
				return "", false
			}
		case 10:
			if ch != ' ' {
				return "", false
			}
		case 13, 16:
			if ch != ':' {
				return "", false
			}
		default:
			if ch < '0' || ch > '9' {
				return "", false
			}
		}
	}
	return s[c-1:], true
}

// splitCSV satırı sütunlarına ayırır. Tırnaklı değerde "" kaçışı çözülür. {…} içindeki virgüller
// (SD-WAN bağlantı listesi) sütun ayırmaz.
func splitCSV(s string) []string {
	out := make([]string, 0, 128)
	for {
		if strings.HasPrefix(s, `"`) {
			i, esc := 1, false
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						esc = true
						i += 2
						continue
					}
					break
				}
				i++
			}
			v := s[1:min(i, len(s))]
			if esc {
				v = strings.ReplaceAll(v, `""`, `"`)
			}
			out = append(out, v)
			s = s[min(i+1, len(s)):]
			n := strings.IndexByte(s, ',')
			if n < 0 {
				return out
			}
			s = s[n+1:]
			continue
		}
		from := 0
		if strings.HasPrefix(s, "{") {
			from = max(strings.Index(s, "},"), 0)
		}
		n := strings.IndexByte(s[from:], ',')
		if n < 0 {
			return append(out, s)
		}
		out = append(out, s[:from+n])
		s = s[from+n+1:]
	}
}

type panRow []string

func (p panRow) at(i int) string {
	if i < len(p) {
		return p[i]
	}
	return ""
}

func (p panRow) num(i int) uint64 {
	n, _ := strconv.ParseUint(p.at(i), 10, 64)
	return n
}

func (p panRow) port(i int) uint16 {
	n, _ := strconv.ParseUint(p.at(i), 10, 16)
	return uint16(n)
}

func (p panRow) ip(i int) netip.Addr {
	a, err := netip.ParseAddr(p.at(i))
	if err != nil || a.IsUnspecified() {
		return netip.Addr{}
	}
	return a.WithZone("")
}

func put(l *model.Log, k, v string) {
	if v == "" {
		return
	}
	if l.Extra == nil {
		l.Extra = make(map[string]string, 8)
	}
	l.Extra[k] = v
}

// parsePAN satır PAN-OS ise kaydı doldurur ve true döner.
func parsePAN(l *model.Log, recv time.Time, loc *time.Location) bool {
	body, ok := panBody(l.Raw)
	if !ok {
		return false
	}
	f := panRow(splitCSV(body))
	l.Vendor = model.VendorPaloAlto
	kind := f.at(3)
	if len(f) < 9 || kind == "" {
		l.Type = "unparsed"
		return true
	}
	l.DevID, l.Level = f.at(2), "notice"
	put(l, "pan_type", strings.ToLower(kind))
	if s := f.at(4); s != "0" { // CONFIG ve GLOBALPROTECT bu alanı kullanmaz
		put(l, "pan_subtype", s)
	}
	switch kind {
	case "TRAFFIC":
		panTraffic(l, f)
	case "THREAT":
		panThreat(l, f)
	case "SYSTEM":
		panSystem(l, f)
	case "CONFIG":
		panConfig(l, f)
	case "GLOBALPROTECT":
		panGlobalProtect(l, f)
	case "AUTHENTICATION", "AUTH":
		// Giriş denemesi SYSTEM ve GLOBALPROTECT kaydında da vardır; iki kez sayılmasın diye eylem "login" değildir.
		l.Type, l.Subtype, l.Action, l.VD, l.DevName = "event", "user", "auth-event", f.at(7), f.at(29)
		l.SrcIP, l.Msg = f.ip(8), strings.TrimSpace(f.at(20)+" "+f.at(18))
		l.User = panUser(l, f.at(9))
	case "USERID":
		l.Type, l.Subtype, l.Action, l.VD, l.DevName = "event", "user", "userid-"+f.at(4), f.at(7), f.at(25)
		l.SrcIP = f.ip(8)
		l.User = panUser(l, f.at(9))
	default:
		l.Type, l.Subtype = "event", strings.ToLower(kind)
	}
	// Lisanssız sanal cihazda seri numarası yoktur.
	if l.DevID == "" || l.DevID == "unknown" {
		l.DevID = ""
		if l.DevName != "" {
			l.DevID = "pan:" + l.DevName
		}
	}
	ts, orig, ok := panTs(f, loc)
	setTs(l, recv, ts, orig, ok)
	return true
}

// panTs üretim zamanıdır. PAN-OS 10+ satırın sonuna saat dilimli zaman da ekler; varsa o kullanılır,
// yoksa dilim bilgisi olmayan alan varsayılan dilimde okunur.
func panTs(f panRow, loc *time.Location) (time.Time, string, bool) {
	for i := len(f) - 1; i > 14; i-- {
		v := f[i]
		if len(v) < 25 || len(v) > 35 || v[4] != '-' || v[10] != 'T' {
			continue
		}
		// Eski sürümlü yönetilen cihazlar buraya 1969 yazar.
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil && t.After(minValidTs) {
			return t.UTC().Truncate(time.Millisecond), v, true
		}
	}
	if loc == nil {
		loc = time.UTC
	}
	orig := f.at(6)
	if orig == "" {
		orig = f.at(1)
	}
	t, err := time.ParseInLocation(panTime, orig, loc)
	return t.UTC(), orig, err == nil
}

// panUser "ALAN\ali" adını "ali" yapar (FortiGate kayıtlarıyla aynı kişi olarak eşleşsin); alan adı Extra'da kalır.
func panUser(l *model.Log, v string) string {
	if d, u, ok := strings.Cut(v, `\`); ok && u != "" {
		put(l, "userdomain", d)
		return u
	}
	return v
}

var panProto = map[string]uint8{"tcp": 6, "udp": 17, "icmp": 1, "icmp6": 58, "ipv6-icmp": 58, "gre": 47, "esp": 50, "ah": 51, "sctp": 132, "ospf": 89, "ospfigp": 89, "igmp": 2, "pim": 103, "vrrp": 112}

// panServices FortiGate'in hazır servis adlarıdır; PAN-OS trafik kaydı servis adı taşımaz.
var panServices = map[string]string{
	"tcp/443": "HTTPS", "tcp/80": "HTTP", "tcp/53": "DNS", "udp/53": "DNS", "tcp/22": "SSH", "tcp/23": "TELNET", "tcp/21": "FTP",
	"tcp/25": "SMTP", "tcp/445": "SMB", "tcp/3389": "RDP", "udp/123": "NTP", "tcp/389": "LDAP", "udp/389": "LDAP_UDP", "tcp/88": "KERBEROS", "udp/88": "KERBEROS",
	"udp/161": "SNMP", "udp/514": "SYSLOG", "tcp/110": "POP3", "tcp/143": "IMAP", "tcp/993": "IMAPS", "tcp/995": "POP3S",
}

// panNoApp uygulamanın tanınmadığını anlatan değerlerdir, uygulama adı değildir.
var panNoApp = map[string]bool{"not-applicable": true, "incomplete": true, "insufficient-data": true, "non-syn-tcp": true}

// panSession TRAFFIC ve THREAT kayıtlarında ortak olan ilk 31 sütunu okur.
func panSession(l *model.Log, f panRow) {
	l.SrcIP, l.DstIP, l.PolicyName = f.ip(7), f.ip(8), f.at(11)
	l.User = panUser(l, f.at(12))
	put(l, "dstuser", f.at(13))
	if l.App = f.at(14); panNoApp[l.App] {
		put(l, "pan_app", l.App)
		l.App = ""
	}
	l.VD, l.SrcIntf, l.DstIntf = f.at(15), f.at(18), f.at(19)
	put(l, "srczone", f.at(16))
	put(l, "dstzone", f.at(17))
	l.SessionID, l.SrcPort, l.DstPort = f.num(22), f.port(24), f.port(25)
	if n := f.at(23); n != "1" && n != "0" {
		put(l, "count", n)
	}
	p := strings.ToLower(f.at(29))
	if n, ok := panProto[p]; ok {
		l.Proto = n
	} else if n, err := strconv.ParseUint(p, 10, 8); err == nil {
		l.Proto = uint8(n)
	}
	switch {
	case l.Proto == 1 || l.Proto == 58:
		l.Service = strings.ToUpper(p)
		if l.App == "ping" {
			l.Service = "PING"
		}
	case l.DstPort != 0:
		k := p + "/" + f.at(25)
		if l.Service = panServices[k]; l.Service == "" {
			l.Service = k
		}
	default:
		l.Service = p
	}
	src, dst := f.ip(9), f.ip(10)
	snat, dnat := src.IsValid() && src != l.SrcIP, dst.IsValid() && dst != l.DstIP
	switch {
	case snat && dnat:
		l.TranDisp, l.TransIP, l.TransPort = "snat+dnat", src, f.port(26)
	case snat:
		l.TranDisp, l.TransIP, l.TransPort = "snat", src, f.port(26)
	case dnat:
		l.TranDisp, l.TransIP, l.TransPort = "dnat", dst, f.port(27)
	default:
		l.TranDisp = "noop"
	}
	if dnat {
		put(l, "tranip", dst.String())
		if n := f.port(27); n != 0 {
			put(l, "tranport", strconv.Itoa(int(n)))
		}
	}
	put(l, "pan_action", f.at(30))
}

// panCountry PAN-OS iki harfli kod ya da ad, iç adreste aralık yazar. FortiGate ülke adı yazar.
func panCountry(v string, ip netip.Addr) string {
	if ip.IsValid() && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) || strings.HasPrefix(v, "Reserved") {
		return "Reserved"
	}
	if n := countryNames[v]; n != "" {
		return n
	}
	if v == "" || v[0] >= '0' && v[0] <= '9' {
		return "" // "192.0.2.0-192.0.2.255" ya da "0"
	}
	return v
}

func panUUID(v string) string {
	if len(v) == 36 && v[8] == '-' {
		return v
	}
	return ""
}

func panTraffic(l *model.Log, f panRow) {
	if len(f) < 47 {
		l.Type = "unparsed"
		return
	}
	panSession(l, f)
	l.Type, l.Subtype = "traffic", "forward"
	switch a := strings.ToLower(f.at(30)); {
	case a == "allow":
		l.Action = "accept"
	case strings.HasPrefix(a, "drop"):
		l.Action = "drop"
	case strings.HasPrefix(a, "reset"):
		l.Action = "reset"
	default:
		l.Action = a // deny
	}
	l.SentByte, l.RcvdByte, l.Duration = f.num(32), f.num(33), uint32(f.num(36))
	l.SentPkt, l.RcvdPkt = f.num(44), f.num(45)
	put(l, "catdesc", panCategory(f.at(37)))
	l.SrcCountry, l.DstCountry = panCountry(f.at(41), l.SrcIP), panCountry(f.at(42), l.DstIP)
	end := f.at(46)
	if end != "n/a" {
		put(l, "endreason", end)
	}
	// Kural izin verse de güvenlik profili oturumu kesmiş olabilir (FortiGate: utmaction=block).
	if l.Action == "accept" && (end == "threat" || end == "policy-deny" || end == "decrypt-cert-validation") {
		put(l, "utmaction", "block")
	}
	l.DevName, l.PolUUID, l.AppCat = f.at(52), panUUID(f.at(65)), f.at(106)
	panDevice(l, f, 82, 80)
	// Bitmemiş oturum kaydı FortiGate ara logu gibidir: oturum ve bayt bir kez, kapanışta sayılır.
	if s := f.at(4); s == "start" || s == "alive" {
		l.LogID = "0000000020"
		return
	}
	l.SentDelta, l.RcvdDelta = l.SentByte, l.RcvdByte
}

// panDevice cihaz tanıma (Device-ID) bilgisini FortiGate anahtarlarıyla yazar.
func panDevice(l *model.Log, f panRow, host, os int) {
	put(l, "srcname", f.at(host))
	put(l, "osname", f.at(os))
}

func panCategory(v string) string {
	if v == "any" {
		return ""
	}
	return v
}

var panThreatActions = map[string]string{
	"alert": "detected", "allow": "pass", "continue": "passthrough", "override": "passthrough", "forward": "pass", "wildfire-upload-success": "pass", "wildfire-upload-skip": "pass",
	"deny": "deny", "drop": "dropped", "drop-packet": "dropped", "drop-all-packets": "dropped", "random-drop": "dropped", "drop-icmp": "dropped",
	"reset-client": "reset", "reset-server": "reset", "reset-both": "reset",
	"block": "blocked", "block-ip": "blocked", "block-url": "blocked", "block-continue": "blocked", "block-override": "blocked", "override-lockout": "blocked",
	"sinkhole": "blocked", "syncookie-sent": "blocked",
}

var panSeverity = map[string]string{"informational": "info", "low": "low", "medium": "medium", "high": "high", "critical": "critical"}

var panLevel = map[string]string{"informational": "information", "low": "notice", "medium": "warning", "high": "error", "critical": "critical"}

// panC2 komuta-kontrol trafiğini gösteren tehdit kategorileridir.
var panC2 = map[string]bool{"botnet": true, "command-and-control": true, "inline-cloud-c2": true, "dns-c2": true, "dns-malware": true, "backdoor": true}

var reThreatID = regexp.MustCompile(`^(.*)\((\d+)\)$`)

// Örnek: "Suspicious DNS Query (generic:kotu.com)", "Tunneling:kotu.com".
var reThreatDomain = regexp.MustCompile(`(?i):((?:[a-z0-9_-]+\.)+[a-z][a-z0-9-]+)\)?$`)

func panThreat(l *model.Log, f panRow) {
	if len(f) < 40 {
		l.Type = "unparsed"
		return
	}
	panSession(l, f)
	sub, act := f.at(4), strings.ReplaceAll(strings.ToLower(f.at(30)), " ", "-")
	l.Type, l.Level = "utm", panLevel[f.at(34)]
	if l.Action = panThreatActions[act]; l.Action == "" {
		l.Action = act
	}
	passed := l.Action == "detected" || l.Action == "pass" || l.Action == "passthrough"
	l.Severity = panSeverity[f.at(34)]
	name, misc, cat := f.at(32), f.at(31), f.at(69)
	if m := reThreatID.FindStringSubmatch(name); m != nil {
		name = strings.TrimSpace(m[1])
		put(l, "attackid", m[2])
	}
	l.SrcCountry, l.DstCountry, l.DevName = panCountry(f.at(38), l.SrcIP), panCountry(f.at(39), l.DstIP), f.at(59)
	switch f.at(35) {
	case "client-to-server":
		put(l, "direction", "outgoing")
	case "server-to-client":
		put(l, "direction", "incoming")
	}
	put(l, "catdesc", panCategory(f.at(33)))
	put(l, "pan_threatcat", cat)
	put(l, "agent", f.at(46))
	put(l, "referralurl", f.at(49))
	put(l, "httpmethod", f.at(63))

	// URL kaydında 11.x sürümü 75. sütundan önce iki alan ekler; UUID'nin yeri biçiminden bulunur.
	shift := 0
	if l.PolUUID = panUUID(f.at(76)); l.PolUUID == "" {
		if l.PolUUID = panUUID(f.at(78)); l.PolUUID != "" {
			shift = 2
		}
	}
	panDevice(l, f, 86+shift, 84+shift)
	if shift == 0 {
		l.AppCat = f.at(112)
	} else {
		l.AppCat = f.at(114)
	}

	switch sub {
	case "url":
		l.Subtype, l.Severity = "webfilter", "" // FortiGate web kaydında önem yoktur
		if passed {
			l.Action = "passthrough"
		}
		panURL(l, misc)
	case "virus", "ml-virus", "wildfire-virus":
		l.Subtype, l.Virus = "virus", name
		put(l, "filename", misc)
	case "wildfire":
		put(l, "filename", misc)
		if v := f.at(33); v == "benign" {
			l.Subtype, l.Action = "app-ctrl", "pass"
		} else {
			l.Subtype, l.Virus = "virus", strings.TrimSpace("WildFire "+v)
		}
	case "file", "data":
		// İzin verilen dosya aktarımı güvenlik olayı değildir; engellenen politika engelidir.
		put(l, "filename", misc)
		put(l, "filetype", name)
		switch {
		case passed:
			l.Subtype, l.Action = "app-ctrl", "pass"
		case sub == "file":
			l.Subtype = "file-filter"
		default:
			l.Subtype = "dlp"
		}
		l.Msg = name
	case "scan", "flood", "packet":
		l.Subtype, l.Attack = "anomaly", name
	default: // vulnerability, spyware ve ileride eklenecek saldırı türleri
		l.Subtype, l.Attack = "ips", name
		if strings.Contains(misc, "/") {
			panURL(l, misc)
		} else {
			put(l, "filename", misc)
		}
		if sub == "spyware" {
			panSpyware(l, name, misc, cat)
		}
	}
}

// panSpyware DNS imzasındaki alan adını ve komuta-kontrol trafiğini FortiGate'in botnet alanlarına yazar.
func panSpyware(l *model.Log, name, misc, cat string) {
	domain := ""
	if l.DstPort != 53 && !strings.HasPrefix(cat, "dns") {
		// DNS imzası değil
	} else if m := reThreatDomain.FindStringSubmatch(name); m != nil {
		domain = strings.ToLower(m[1])
	} else if strings.Contains(misc, ".") && !strings.ContainsAny(misc, "/ ") {
		domain = strings.ToLower(misc)
	}
	put(l, "qname", domain)
	c2 := panC2[cat] || strings.Contains(strings.ToLower(name), "command and control")
	switch {
	case c2 && domain != "":
		put(l, "botnetdomain", domain)
	case c2 && l.DstIP.IsValid():
		put(l, "botnetip", l.DstIP.String())
	case domain != "" && strings.HasPrefix(cat, "dns-"):
		l.Subtype = "dns" // reklam, park edilmiş ad gibi DNS politika kategorileri
	}
}

// panURL PAN-OS'un şemasız "site.com:443/yol" adresini böler.
func panURL(l *model.Log, v string) {
	if _, rest, ok := strings.Cut(v, "://"); ok {
		v = rest
	}
	host, _, _ := strings.Cut(v, "/")
	host, _, _ = strings.Cut(host, "?")
	if h, p, ok := strings.Cut(host, ":"); ok && !strings.Contains(p, ":") {
		v, host = h+v[len(host):], h
	}
	l.Hostname, l.URL = host, v
}

var (
	reAdminLogin = regexp.MustCompile(`(?i)^User (\S+) logged in via (\S+) from (\S+)`)
	reForUser    = regexp.MustCompile(`(?i)(?:for user|User name:) '?([^',]+)'?`)
	reFrom       = regexp.MustCompile(`(?i)\b(?:From|Login from): ?([0-9a-fA-F:.]+)`)
	reDHCPLease  = regexp.MustCompile(`(?i)^DHCP lease (?:started|renewed) ip (\S+) --> mac ([0-9a-f:]+)(?: - hostname ([^,]*))?`)
	reIKEPeer    = regexp.MustCompile(`(?i)(?:\bpeer IP |\bSA: [0-9a-f.:]+\[\d+\]-)([0-9a-f.:]+)`) // SA: yerel[500]-karşı[500]
	rePanVsys    = regexp.MustCompile(`(?i)vsys '?vsys\d`)
)

func panFrom(v string) netip.Addr {
	a, err := netip.ParseAddr(strings.Trim(v, ".,"))
	if err != nil {
		return netip.Addr{}
	}
	return a
}

func panSystem(l *model.Log, f panRow) {
	if len(f) < 15 {
		l.Type = "unparsed"
		return
	}
	event, msg := f.at(8), f.at(14)
	l.Type, l.Subtype, l.VD, l.Msg, l.DevName = "event", "system", f.at(7), msg, f.at(22)
	l.Action, l.Level = event, panLevel[f.at(13)]
	put(l, "pan_module", f.at(12))
	put(l, "pan_object", f.at(9))
	switch f.at(4) {
	case "vpn", "sslvpn", "global-protect":
		l.Subtype = "vpn"
	case "ha":
		l.Subtype = "ha"
	case "routing":
		l.Subtype = "router"
	case "userid":
		l.Subtype = "user"
	}
	who := func() {
		if m := reForUser.FindStringSubmatch(msg); m != nil {
			l.User = panUser(l, strings.TrimRight(m[1], ". "))
		}
		if m := reFrom.FindStringSubmatch(msg); m != nil {
			l.SrcIP = panFrom(m[1])
		}
	}
	if m := reAdminLogin.FindStringSubmatch(msg); m != nil {
		l.Action, l.User, l.SrcIP = "login", panUser(l, m[1]), panFrom(m[3])
		put(l, "status", "success")
		put(l, "method", strings.ToLower(m[2]))
		return
	}
	// Trafik kaydı cihaz adı taşımaz; iç cihazların adı güvenlik duvarının dağıttığı adreslerden öğrenilir.
	if m := reDHCPLease.FindStringSubmatch(msg); m != nil {
		l.SrcIP = panFrom(m[1])
		put(l, "srcmac", strings.ToLower(m[2]))
		put(l, "srcname", strings.TrimSpace(m[3]))
		return
	}
	if m := reIKEPeer.FindStringSubmatch(msg); m != nil && l.Subtype == "vpn" {
		if a := panFrom(m[1]); a.IsValid() {
			put(l, "remip", a.String())
		}
	}
	switch {
	case event == "auth-fail":
		who()
		// vsys'e bağlı profil son kullanıcı girişidir (GlobalProtect, portal). GLOBALPROTECT kaydı onu zaten
		// taşır; aynı deneme iki kez sayılırsa eşik yarıya iner.
		if rePanVsys.MatchString(msg) {
			l.Subtype = "user"
			return
		}
		l.Action = "login"
		put(l, "status", "failed")
	case event == "auth-success" || event == "auth-succ":
		who()
		l.Subtype, l.Action = "user", "authentication"
		put(l, "status", "success")
	case event == "tunnel-status-up" || event == "tunnel-status-down": // siteler arası IPsec tüneli
		l.Action = "tunnel-" + strings.TrimPrefix(event, "tunnel-status-")
		put(l, "tunneltype", "ipsec")
		put(l, "vpntunnel", f.at(9))
	case strings.HasPrefix(event, "globalprotect"): // 9.1.3 öncesi GlobalProtect kayıtları
		who()
		switch {
		case strings.HasSuffix(event, "auth-fail"):
			l.Action = "ssl-login-fail"
		case strings.HasSuffix(event, "regist-succ"):
			l.Action = "tunnel-up"
		case strings.HasSuffix(event, "logout-succ"):
			l.Action = "tunnel-down"
		}
	}
}

// panPaths güvenliği etkileyen ayar yollarının FortiGate karşılığıdır; ilk eşleşen geçerlidir.
var panPaths = []struct{ part, path string }{
	{"rulebase security", "firewall.policy"}, {"rulebase nat", "firewall.vip"},
	{"mgt-config users", "system.admin"}, {"shared admin-role", "system.accprofile"},
	{"high-availability", "system.ha"}, {"log-settings", "log.setting"},
	{"global-protect", "vpn.ssl.settings"}, {"network ike", "vpn.ipsec.phase1-interface"}, {"tunnel ipsec", "vpn.ipsec.phase1-interface"},
	{"network interface", "system.interface"}, {"local-user-database", "user.local"},
}

var panCommands = map[string]string{"set": "Edit", "edit": "Edit", "move": "Edit", "rename": "Edit", "override": "Edit", "add": "Add", "clone": "Add", "delete": "Delete"}

// panDetailMax önceki/sonraki değerin saklanan en uzun boyudur; tamamı ham mesajdadır.
const panDetailMax = 4000

// clip metni en çok n bayta, karakter bölmeden kısaltır.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func panConfig(l *model.Log, f panRow) {
	if len(f) < 14 {
		l.Type = "unparsed"
		return
	}
	cmd, result, path := f.at(9), f.at(12), strings.Join(strings.Fields(f.at(13)), " ")
	l.Type, l.Subtype, l.VD = "event", "system", f.at(8)
	l.SrcIP, l.User = f.ip(7), panUser(l, f.at(10))
	if l.Action = panCommands[cmd]; l.Action == "" {
		l.Action = cmd
	}
	// Özel biçim araya önceki/sonraki değer sütunlarını ekler.
	if l.DevName = f.at(21); f.at(14) == "" || strings.Trim(f.at(14), "0123456789") != "" {
		l.DevName = f.at(23)
		put(l, "pan_before", clip(f.at(14), panDetailMax))
		put(l, "pan_after", clip(f.at(15), panDetailMax))
	}
	put(l, "ui", f.at(11))
	put(l, "pan_result", result)
	put(l, "pan_path", path)
	l.Msg = strings.TrimSpace(cmd + " " + path)
	if path == "" || result == "Failed" || result == "Unauthorized" {
		if result != "" {
			l.Msg += " (" + result + ")"
		}
		return
	}
	cfg := path
	for _, p := range panPaths {
		if strings.Contains(path, p.part) {
			cfg = p.path
			break
		}
	}
	put(l, "cfgpath", cfg)
	put(l, "cfgobj", path[strings.LastIndexByte(path, ' ')+1:])
}

func panGlobalProtect(l *model.Log, f panRow) {
	if len(f) < 34 {
		l.Type = "unparsed"
		return
	}
	event, status := f.at(8), strings.ToLower(f.at(28))
	l.Type, l.Subtype, l.VD, l.DevName = "event", "vpn", f.at(7), f.at(47)
	l.User = panUser(l, f.at(12))
	for _, i := range []int{15, 16} {
		if a := f.ip(i); a.IsValid() {
			put(l, "remip", a.String())
			break
		}
	}
	for _, i := range []int{17, 18} {
		if a := f.ip(i); a.IsValid() {
			put(l, "tunnelip", a.String())
			break
		}
	}
	put(l, "xauthuser", l.User)
	put(l, "status", status)
	put(l, "tunneltype", f.at(11))
	put(l, "srcname", f.at(14))
	put(l, "osname", f.at(22))
	put(l, "reason", f.at(25))
	put(l, "pan_stage", f.at(9))
	if n := f.num(30); n < 1<<32 {
		l.Duration = uint32(n)
	}
	switch l.Action = event; {
	case status == "failure" && strings.HasSuffix(event, "-auth"):
		l.Action = "ssl-login-fail"
	case status == "success" && event == "gateway-connected":
		l.Action = "tunnel-up"
	case status == "success" && event == "gateway-logout":
		l.Action = "tunnel-down"
	}
	if status == "failure" {
		l.Level = "warning"
	}
	parts := []string{event}
	for _, i := range []int{25, 26, 27} {
		if v := f.at(i); v != "" {
			parts = append(parts, v)
		}
	}
	l.Msg = strings.Join(parts, ": ")
}
