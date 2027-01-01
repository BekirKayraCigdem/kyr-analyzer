package api

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"net/netip"
	"slices"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/store"
)

const (
	attackerLimit = 3000
	attackerAsk   = 4000 // tek sorguda sorulan en çok adres; sorgu metni ClickHouse sınırını aşmasın
)

// attackerCounts listelenmeyenler dahil bütün saldırganların sayılarıdır.
type attackerCounts struct {
	In       int `json:"in"`
	Exploit  int `json:"exploit"`
	Password int `json:"password"`
	Scan     int `json:"scan"`
	Banned   int `json:"banned"`
	Nets     int `json:"nets"` // birden çok saldırganı olan ağ
}

func countAttackers(list []attackerJSON) (c attackerCounts) {
	nets := map[string]int{}
	for _, a := range list {
		if nets[a.Net]++; nets[a.Net] == 2 {
			c.Nets++
		}
		if a.Reach != "" {
			c.In++
		}
		if a.Banned {
			c.Banned++
		}
		for _, m := range a.Methods {
			switch m {
			case store.ByExploit:
				c.Exploit++
			case store.ByPassword:
				c.Password++
			default:
				c.Scan++
			}
		}
	}
	return c
}

type attackerJSON struct {
	IP         string        `json:"ip"`
	Net        string        `json:"net"` // /24 ya da /48
	CC         string        `json:"cc"`
	ASN        uint32        `json:"asn"`
	Org        string        `json:"org"`
	Devids     []string      `json:"devids"`
	Level      string        `json:"level"` // high | medium | low
	Methods    []string      `json:"methods"`
	Reach      string        `json:"reach"` // login | passed | service | boş
	Banned     bool          `json:"banned"`
	Lists      []string      `json:"lists"` // bulunduğu tehdit listeleri
	Denied     uint64        `json:"denied"`
	Attacks    uint64        `json:"attacks"`
	Passed     uint64        `json:"passed"`
	Fails      uint64        `json:"fails"`
	Answered   uint64        `json:"answered"`
	Taken      uint64        `json:"taken"`
	Ports      []uint16      `json:"ports"`
	OpenPorts  []uint16      `json:"open_ports"`
	Targets    uint64        `json:"targets"`
	Users      []string      `json:"users"`
	Signatures []string      `json:"signatures"`
	Days       uint64        `json:"days"`
	First      int64         `json:"first"`
	Last       int64         `json:"last"`
	Anomalies  []anomalyJSON `json:"anomalies"`
}

func covers(list []netip.Prefix, a netip.Addr) bool {
	return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(a) })
}

// attackerNet adresin aynı elden yönetildiği varsayılan ağıdır.
func attackerNet(a netip.Addr) string {
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, _ := a.Prefix(bits)
	return p.String()
}

// attackerLevel içeri giren ya da engellenmeyen saldırı yüksek; imza, parola denemesi ve yanıt almış tarayıcı ortadır.
func attackerLevel(methods []string, reach string) string {
	has := func(m string) bool { return slices.Contains(methods, m) }
	switch {
	case reach == store.ReachLogin || reach == store.ReachPassed:
		return anomaly.High
	case has(store.ByExploit) || has(store.ByPassword) || has(store.ByScan) && reach == store.ReachService:
		return anomaly.Medium
	}
	return anomaly.Low
}

var levelRank = map[string]int{anomaly.High: 2, anomaly.Medium: 1}

// attackers dönemde internetten saldıran adresleri verir; en ağır önce.
func (s *server) attackers(w http.ResponseWriter, r *http.Request) {
	days, from, now, err := s.accountPeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	devids := r.URL.Query()["devid"]
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, total, more, err := s.Store.Attackers(ctx, from, now, devids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found, err := s.Store.Anomalies(ctx, from, now, devids, anomalyLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	by, entered := map[string][]anomalyJSON{}, map[string]bool{}
	for _, a := range found {
		if a.Status == anomaly.Dismissed {
			continue
		}
		var d struct {
			Success bool `json:"success"`
		}
		_ = json.Unmarshal([]byte(a.Details), &d)
		for _, ip := range ban.Suspects(a) {
			by[ip.String()] = append(by[ip.String()], toAnomaly(a))
			if a.Kind == anomaly.BruteForce && d.Success {
				entered[ip.String()] = true
			}
		}
	}
	var safe, banned []netip.Prefix
	if s.Bans != nil {
		if safe, banned, err = s.Bans.Guard(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	// Yalnız engellenen paketi olan adres, kendi cihazlarımızın konuştuğu ya da çalışanın girdiği bir yer olabilir:
	// paketler geç kalmış yanıttır. Böyleleri saldırgan sayılmaz.
	var weak []string
	for _, a := range list {
		if a.Attacks == 0 && a.Fails == 0 && !entered[a.IP] {
			weak = append(weak, a.IP)
		}
	}
	friend := map[string]bool{}
	for ips := range slices.Chunk(weak, attackerAsk) {
		talks, err := s.Store.Contacted(ctx, ips, from)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		logins, err := s.Store.LoginSources(ctx, ips, from, now)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		maps.Copy(friend, talks)
		for ip, ok := range logins {
			friend[ip] = friend[ip] || ok
		}
	}
	out := make([]attackerJSON, 0, len(list))
	var skipped uint64
	for _, a := range list {
		ip, err := netip.ParseAddr(a.IP)
		if err != nil || covers(safe, ip) || friend[a.IP] {
			skipped++
			continue
		}
		a.Login = a.Login || entered[a.IP]
		methods, reach := a.Methods(), a.Reach()
		j := attackerJSON{IP: a.IP, Net: attackerNet(ip), CC: a.CC, ASN: a.ASN, Org: a.Org, Devids: orEmpty(a.Devids), Level: attackerLevel(methods, reach), Methods: orEmpty(methods), Reach: reach,
			Banned: covers(banned, ip), Lists: orEmpty(s.intelLists(ip)), Denied: a.Denied, Attacks: a.Attacks, Passed: a.Passed, Fails: a.Fails, Answered: a.Answered, Taken: a.Taken,
			Ports: orEmpty(a.Ports), OpenPorts: orEmpty(a.OpenPorts), Targets: a.Targets, Users: orEmpty(a.Users), Signatures: orEmpty(a.Signatures), Days: a.Days, First: ms(a.First), Last: ms(a.Last), Anomalies: orEmpty(by[a.IP])}
		out = append(out, j)
	}
	tries := func(a attackerJSON) uint64 { return a.Denied + a.Attacks + a.Fails }
	slices.SortStableFunc(out, func(a, b attackerJSON) int {
		return cmp.Or(levelRank[b.Level]-levelRank[a.Level], cmp.Compare(tries(b), tries(a)))
	})
	counts := countAttackers(out)
	if len(out) > attackerLimit {
		out = out[:attackerLimit]
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "attackers": out, "counts": counts, "total": max(total, skipped) - skipped, "more": more, "skipped": skipped}})
}

type attackerDayJSON struct {
	Day      int64  `json:"day"`
	Denied   uint64 `json:"denied"`
	Attacks  uint64 `json:"attacks"`
	Passed   uint64 `json:"passed"`
	Answered uint64 `json:"answered"`
}

type attackerTargetJSON struct {
	IP       string `json:"ip"`
	Port     uint16 `json:"port"`
	Proto    string `json:"proto"`
	Service  string `json:"service"`
	Denied   uint64 `json:"denied"`
	Answered uint64 `json:"answered"`
	Last     int64  `json:"last"`
}

type attackerSigJSON struct {
	Name     string `json:"name"`
	Severity string `json:"severity"`
	Count    uint64 `json:"count"`
	Passed   uint64 `json:"passed"`
}

type attackerLoginJSON struct {
	Kind string `json:"kind"`
	User string `json:"user"`
	Fail uint64 `json:"fail"`
	OK   uint64 `json:"ok"`
	Real bool   `json:"real"`
	Last int64  `json:"last"`
}

// attackerDetail tek adresin günlerini, hedeflerini, imzalarını ve denediği hesapları verir.
func (s *server) attackerDetail(w http.ResponseWriter, r *http.Request) {
	_, from, now, err := s.accountPeriod(r)
	ip := ""
	if err == nil {
		ip, err = uploadIP(r, true)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	d, err := s.Store.AttackerDetail(ctx, ip, from, now, r.URL.Query()["devid"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	daily, targets, sigs, logins := []attackerDayJSON{}, []attackerTargetJSON{}, []attackerSigJSON{}, []attackerLoginJSON{}
	for _, x := range d.Days {
		daily = append(daily, attackerDayJSON{ms(x.Day), x.Denied, x.Attacks, x.Passed, x.Answered})
	}
	for _, x := range d.Targets {
		targets = append(targets, attackerTargetJSON{x.IP, x.Port, x.Proto, x.Service, x.Denied, x.Answered, ms(x.Last)})
	}
	for _, x := range d.Sigs {
		sigs = append(sigs, attackerSigJSON(x))
	}
	for _, x := range d.Logins {
		logins = append(logins, attackerLoginJSON{x.Kind, x.User, x.Fail, x.OK, x.Real, ms(x.Last)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"daily": daily, "targets": targets, "signatures": sigs, "logins": logins}})
}
