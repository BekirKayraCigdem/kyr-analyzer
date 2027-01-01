package store

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"time"
)

// Gönderim yolları: storage (bulut depolama), transfer (FTP, SSH, SMB), mail, p2p, tunnel (VPN, vekil), remote
// (uzak masaüstü), web, other. Sıra önemlidir: ilk eşleşen geçerlidir. Sayısal porta yalnız uygulama
// tanınmadıysa değil her zaman bakılır; 22/tcp üzerinden giden veri dosya aktarımıdır.
const uploadChannel = `multiIf(
	match(lower(appcat), 'storage|file-sharing') OR match(lower(app), 'dropbox|google[._-]?drive|onedrive|wetransfer|mediafire|sharepoint|icloud|sendspace|gofile|pcloud|transfer\\.sh|yandex[._-]?dis[ck]|amazon[._-]?s3|aws[._-]?s3|(^|[^a-z])(mega|box)([^a-z]|$)'), 'storage',
	match(lower(appcat), 'p2p|peer') OR match(lower(app), 'torrent'), 'p2p',
	match(lower(appcat), 'proxy|vpn|tunnel') OR match(lower(app), 'openvpn|wireguard|(^|[^a-z])tor([^a-z]|$)|ngrok|nordvpn|protonvpn') OR port IN (500, 1194, 1701, 1723, 4500), 'tunnel',
	match(lower(appcat), 'remote') OR match(lower(app), 'teamviewer|anydesk|rustdesk|(^|[^a-z])(rdp|vnc)([^a-z]|$)') OR port IN (3389, 5900, 5938, 7070), 'remote',
	port IN (20, 21, 22, 69, 139, 445, 873, 989, 990, 2049) OR match(lower(app), '(^|[^a-z])(ftps?|sftp|scp|ssh|smb|rsync)([^a-z]|$)'), 'transfer',
	port IN (25, 465, 587) OR match(lower(appcat), 'e-?mail') OR match(lower(app), 'smtp'), 'mail',
	port IN (80, 443, 8080, 8443), 'web', 'other')`

const (
	uploadOrg = "dictGetOrDefault('geo_asn_dict', 'org', dst, '')"
	uploadCC  = "dictGetOrDefault('geo_country_dict', 'cc', dst, '')"
	// uploadKey hedefin kimliğidir: kurumu biliniyorsa ASN, yoksa adres. CDN ve bulut adresleri sürekli değişir.
	uploadKey  = "if(dictGetOrDefault('geo_asn_dict', 'asn', dst, toUInt32(0)) != 0, concat('AS', toString(dictGetOrDefault('geo_asn_dict', 'asn', dst, toUInt32(0)))), toString(dst))"
	uploadLive = "type = 'traffic' AND subtype = 'forward' AND sentdelta > 0 AND action NOT IN ('deny','block','blocked','drop','dropped','reset','reject')"
	uploadRows = 500
)

// Named bir ad ve bayt miktarıdır.
type Named struct {
	Name  string
	Bytes uint64
}

// UploadHost dışarıya veri gönderen yerel cihazdır. Prev bir önceki eşit dönemdir.
type UploadHost struct {
	IP                    string
	Users, Devids         []string
	Bytes, Prev, Rcvd     uint64
	Days, Dests, Sessions uint64
	Channels              []Named // çoktan aza
	TopDest               string
	Last                  time.Time
}

// UploadDest gönderilen kurum (ya da kurumu bilinmeyen adres). Key boş: hedefi tutulmayan küçük aktarımlar.
type UploadDest struct {
	Key, Org        string
	IPs             []string // en çok 5
	Countries, Apps []string
	Channels        []Named
	Bytes, Prev     uint64
	Hosts           uint64
	First, Last     time.Time
}

// UploadDay günün gönderimidir.
type UploadDay struct {
	Day   time.Time
	Bytes uint64
}

// UploadReport dönemin özetidir. Since özetteki ilk gündür.
type UploadReport struct {
	Total, Prev, HostCount uint64
	Since                  time.Time
	Days                   []UploadDay
	Channels               []Named
	Hosts                  []UploadHost
	Dests                  []UploadDest
}

// newDestAge: hedefin "yeni" sayılması için ağın gönderim kaydı bundan daha önce başlamış olmalıdır.
const newDestAge = 7 * 24 * time.Hour

// NewDest hedefe ilk kez from'da başlayan dönemde mi gönderildi?
func (r UploadReport) NewDest(d UploadDest, from time.Time) bool {
	return d.Key != "" && !d.First.Before(from) && d.First.Sub(r.Since) >= newDestAge
}

// HasPrev: önceki eşit dönem ancak kayıtlar onu tümüyle kapsıyorsa karşılaştırılır.
func (r UploadReport) HasPrev(from time.Time, days int) bool {
	return !r.Since.IsZero() && !r.Since.After(from.Add(-time.Duration(days-1)*24*time.Hour))
}

// uploadPeriod [from günü, now günü] dönemi ve ondan önceki eşit dönem için koşulları verir.
func uploadPeriod(from, now time.Time, devids []string) (cur, both string, args []any) {
	days := int(now.Sub(from)/(24*time.Hour)) - 1
	end := now.UTC().Truncate(24 * time.Hour)
	start := end.AddDate(0, 0, -max(days, 0))
	prev := start.AddDate(0, 0, -max(days, 0)-1)
	d := func(t time.Time) string { return "toDate('" + t.Format(time.DateOnly) + "')" }
	cur = "day >= " + d(start)
	both = "day >= " + d(prev) + " AND day <= " + d(end)
	if len(devids) > 0 {
		both, args = both+" AND devid IN (?)", []any{devids}
	}
	return cur, both, args
}

// utcDay Date sütununu UTC gün başına çevirir: sürücü onu sunucunun saat diliminde gece yarısı olarak verir.
func utcDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func named(v [][]any) []Named {
	var out []Named
	for _, p := range v {
		n, _ := p[0].(string)
		b, _ := p[1].(uint64)
		if b > 0 {
			out = append(out, Named{n, b})
		}
	}
	slices.SortStableFunc(out, func(a, b Named) int {
		if a.Bytes == b.Bytes {
			return 0
		} else if a.Bytes > b.Bytes {
			return -1
		}
		return 1
	})
	return out
}

func plainIP(s string) string {
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().String()
	}
	return s
}

// scanAll sorguyu çalıştırıp her satır için f'yi çağırır.
func (r *Reader) scanAll(ctx context.Context, what, sql string, args []any, f func(scan func(...any) error) error) error {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows.Scan); err != nil {
			return fmt.Errorf("%s tarama: %w", what, err)
		}
	}
	return rows.Err()
}

// UploadReport dönemde dışarıya gönderilen veriyi cihazlara, hedeflere, yollara ve günlere göre verir.
func (r *Reader) UploadReport(ctx context.Context, from, now time.Time, devids []string) (UploadReport, error) {
	cur, both, args := uploadPeriod(from, now, devids)
	var out UploadReport
	dev := ""
	if len(devids) > 0 {
		dev = " WHERE devid IN (?)"
	}
	if err := r.scanAll(ctx, "gönderim geçmişi", "SELECT min(day) FROM uploads_1d"+dev, args, func(scan func(...any) error) error { return scan(&out.Since) }); err != nil {
		return out, err
	}
	if out.Since = utcDay(out.Since); out.Since.Unix() <= 0 { // boş tabloda min(day) 1970'tir
		out.Since = time.Time{}
	}
	if err := r.scanAll(ctx, "gönderim toplamı", "SELECT sumIf(sent, "+cur+"), sumIf(sent, NOT ("+cur+")), uniqExactIf(src, "+cur+") FROM uploads_1d WHERE "+both, args,
		func(scan func(...any) error) error { return scan(&out.Total, &out.Prev, &out.HostCount) }); err != nil {
		return out, err
	}
	if err := r.scanAll(ctx, "günlük gönderim", "SELECT day, sum(sent) FROM uploads_1d WHERE "+both+" AND "+cur+" GROUP BY day ORDER BY day", args, func(scan func(...any) error) error {
		var d UploadDay
		err := scan(&d.Day, &d.Bytes)
		d.Day = utcDay(d.Day)
		out.Days = append(out.Days, d)
		return err
	}); err != nil {
		return out, err
	}
	if err := r.scanAll(ctx, "gönderim yolları", "SELECT ch, sum(sent) AS b FROM (SELECT "+uploadChannel+" AS ch, sent FROM uploads_1d WHERE "+both+" AND "+cur+") GROUP BY ch ORDER BY b DESC", args, func(scan func(...any) error) error {
		var c Named
		err := scan(&c.Name, &c.Bytes)
		out.Channels = append(out.Channels, c)
		return err
	}); err != nil {
		return out, err
	}

	// Kurum adı adres başına bir kez aranır (iç sorgu cihaz + hedef bazında toplar).
	inner := "(SELECT src, dst, " + uploadChannel + " AS ch, " + cur + " AS c, groupUniqArray(20)(toString(devid)) AS dv, groupUniqArrayArray(5)(users) AS us, groupUniqArray(5)(toString(app)) AS ap, groupUniqArray(90)(day) AS dy, " +
		"sum(sent) AS b, sum(rcvd) AS rb, sum(sessions) AS n, max(last) AS l FROM uploads_1d WHERE " + both + " GROUP BY src, dst, ch, c)"
	if err := r.scanAll(ctx, "gönderen cihazlar", "SELECT "+ipText("src")+", groupUniqArrayArrayIf(5)(us, c), groupUniqArrayArrayIf(20)(dv, c), sumIf(b, c) AS cb, sumIf(b, NOT c), sumIf(rb, c), length(groupUniqArrayArrayIf(dy, c)), "+
		"uniqExactIf(key, c AND dst != toIPv6('::')), sumIf(n, c), arrayMap((k, v) -> (k, v), mapKeys(sumMapIf(map(ch, b), c) AS m), mapValues(m)), "+
		"argMaxIf(if(org != '', org, "+ipText("dst")+"), b, c AND dst != toIPv6('::')), maxIf(l, c) FROM (SELECT *, "+uploadOrg+" AS org, "+uploadKey+" AS key FROM "+inner+") GROUP BY src HAVING cb > 0 ORDER BY cb DESC LIMIT ?",
		append(slices.Clone(args), uploadRows), func(scan func(...any) error) error {
			var h UploadHost
			var ch [][]any
			if err := scan(&h.IP, &h.Users, &h.Devids, &h.Bytes, &h.Prev, &h.Rcvd, &h.Days, &h.Dests, &h.Sessions, &ch, &h.TopDest, &h.Last); err != nil {
				return err
			}
			slices.Sort(h.Users)
			slices.Sort(h.Devids)
			h.Channels, h.Last = named(ch), h.Last.UTC()
			out.Hosts = append(out.Hosts, h)
			return nil
		}); err != nil {
		return out, err
	}
	dests, err := r.uploadDests(ctx, "", cur, both, args)
	if err != nil {
		return out, err
	}
	out.Dests = dests

	// İlk görülme özetin tamamından gelir.
	first := map[string]time.Time{}
	if err := r.scanAll(ctx, "hedeflerin ilk görülmesi", "SELECT "+uploadKey+" AS key, min(f) FROM (SELECT dst, min(first) AS f FROM uploads_1d WHERE dst != toIPv6('::')"+map[bool]string{true: " AND devid IN (?)"}[len(devids) > 0]+" GROUP BY dst) GROUP BY key", args, func(scan func(...any) error) error {
		var k string
		var t time.Time
		err := scan(&k, &t)
		first[plainIP(k)] = t.UTC()
		return err
	}); err != nil {
		return out, err
	}
	for i := range out.Dests {
		out.Dests[i].First = first[out.Dests[i].Key]
	}
	return out, nil
}

func (r *Reader) uploadDests(ctx context.Context, where, cur, both string, args []any) ([]UploadDest, error) {
	inner := "(SELECT src, dst, " + uploadChannel + " AS ch, " + cur + " AS c, groupUniqArray(5)(toString(app)) AS ap, sum(sent) AS b, max(last) AS l FROM uploads_1d WHERE " + both + where + " GROUP BY src, dst, ch, c)"
	var out []UploadDest
	err := r.scanAll(ctx, "gönderim hedefleri", "SELECT key, any(org), groupUniqArrayIf(5)("+ipText("dst")+", c), arraySort(groupUniqArrayIf(20)(cc, c AND NOT match(cc, '^(X[LR])?$'))), arraySort(groupUniqArrayArrayIf(5)(ap, c)), "+
		"arrayMap((k, v) -> (k, v), mapKeys(sumMapIf(map(ch, b), c) AS m), mapValues(m)), sumIf(b, c) AS cb, sumIf(b, NOT c), uniqExactIf(src, c), maxIf(l, c) "+
		"FROM (SELECT *, "+uploadOrg+" AS org, "+uploadCC+" AS cc, "+uploadKey+" AS key FROM "+inner+") GROUP BY key HAVING cb > 0 ORDER BY cb DESC LIMIT ?", append(slices.Clone(args), uploadRows), func(scan func(...any) error) error {
		var d UploadDest
		var ch [][]any
		if err := scan(&d.Key, &d.Org, &d.IPs, &d.Countries, &d.Apps, &ch, &d.Bytes, &d.Prev, &d.Hosts, &d.Last); err != nil {
			return err
		}
		if d.Key = plainIP(d.Key); d.Key == "::" {
			d.Key, d.Org, d.IPs, d.Countries = "", "", nil, nil
		}
		d.Apps = slices.DeleteFunc(d.Apps, func(s string) bool { return s == "" })
		d.Channels, d.Last = named(ch), d.Last.UTC()
		out = append(out, d)
		return nil
	})
	return out, err
}

// UploadDetail tek cihazın hedefleri ve günlük gönderimidir.
type UploadDetail struct {
	Days  []UploadDay
	Dests []UploadDest
}

// UploadDetail src: cihazın adresi.
func (r *Reader) UploadDetail(ctx context.Context, src string, from, now time.Time, devids []string) (UploadDetail, error) {
	cur, both, args := uploadPeriod(from, now, devids)
	args = append(args, src)
	var out UploadDetail
	err := r.scanAll(ctx, "cihazın günlük gönderimi", "SELECT day, sum(sent) FROM uploads_1d WHERE "+both+" AND "+cur+" AND src = toIPv6(?) GROUP BY day ORDER BY day", args, func(scan func(...any) error) error {
		var d UploadDay
		err := scan(&d.Day, &d.Bytes)
		d.Day = utcDay(d.Day)
		out.Days = append(out.Days, d)
		return err
	})
	if err != nil {
		return out, err
	}
	if out.Dests, err = r.uploadDests(ctx, " AND src = toIPv6(?)", cur, both, args); len(out.Dests) > 50 {
		out.Dests = out.Dests[:50]
	}
	return out, err
}

// FileEvent dışarıya gönderilen ya da gönderilirken engellenen bir dosyanın kaydıdır.
type FileEvent struct {
	Ts                               time.Time
	Devid, IP, User, Dst, Org, CC    string
	Subtype, Action, App, File, Type string
	Host, Rule                       string
	Size                             uint64
}

// FileEvents dosya süzgeci, DLP ve bulut yükleme kayıtlarını yeniden eskiye verir. src boş olabilir.
func (r *Reader) FileEvents(ctx context.Context, src string, from, now time.Time, devids []string, limit int) ([]FileEvent, error) {
	w, args := tsRange, []any{from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, devids)
	}
	if src != "" {
		w, args = w+" AND srcip = toIPv6(?)", append(args, src)
	}
	// Palo Alto izin verilen dosya aktarımını logid'siz app-ctrl kaydı olarak taşır.
	sql := "SELECT ts, devid, " + ipText("srcip") + ", user, " + ipText("dstip") + ", dictGetOrDefault('geo_asn_dict', 'org', dstip, ''), dictGetOrDefault('geo_country_dict', 'cc', dstip, ''), subtype, action, app, " +
		"extra['filename'], extra['filetype'], hostname, if(extra['filtername'] != '', extra['filtername'], extra['profile']), toUInt64OrZero(extra['filesize']) FROM logs " +
		"PREWHERE type = 'utm' AND subtype IN ('dlp', 'file-filter', 'app-ctrl') AND (subtype != 'app-ctrl' OR app LIKE '%Upload%' OR logid = '') WHERE " + w + " AND " + privateIP("srcip") + " AND " + publicIP("dstip") +
		" AND (subtype != 'app-ctrl' OR app LIKE '%Upload%' OR extra['filename'] != '') AND lower(extra['direction']) != 'incoming' ORDER BY ts DESC LIMIT ?"
	var out []FileEvent
	err := r.scanAll(ctx, "dosya kayıtları", sql, append(args, limit), func(scan func(...any) error) error {
		var f FileEvent
		err := scan(&f.Ts, &f.Devid, &f.IP, &f.User, &f.Dst, &f.Org, &f.CC, &f.Subtype, &f.Action, &f.App, &f.File, &f.Type, &f.Host, &f.Rule, &f.Size)
		f.Ts = f.Ts.UTC()
		out = append(out, f)
		return err
	})
	return out, err
}

// NewUpload cihazın pencerede, geçmişte (hemen hiç) veri göndermediği bir kuruma gönderimidir. Days: cihazın
// gönderim yaptığı geçmiş gün sayısı; Others: aynı kuruma geçmişte veri göndermiş başka cihaz sayısı.
type NewUpload struct {
	Devid, IP, Dst, Org, App, Channel string
	Users                             []string
	Bytes, Days, Others               uint64
}

// NewUploads pencerede en az minBytes gönderilen yeni hedefleri çoktan aza verir. Geçmişteki minBytes/10 altı gönderim
// tanışıklık sayılmaz: sayfasına bakılmış bir siteye ilk büyük yükleme de yenidir.
func (r *Reader) NewUploads(ctx context.Context, baseFrom, from, to time.Time, minBytes uint64) ([]NewUpload, error) {
	var cand []NewUpload
	var keys, srcs []string
	err := r.scanAll(ctx, "yeni gönderim hedefleri", "SELECT devid, "+ipText("srcip")+", key, "+ipText("argMax(dst, b)")+" , any(org), argMax(app, b), argMax(ch, b), groupUniqArrayArray(5)(us), sum(b) AS n FROM ("+
		"SELECT devid, srcip, dst, app, "+uploadChannel+" AS ch, "+uploadKey+" AS key, "+uploadOrg+" AS org, b, us FROM ("+
		"SELECT devid, srcip, dstip AS dst, app, appcat, if(dstport <= 10000, dstport, 0) AS port, sum(sentdelta) AS b, groupUniqArrayIf(5)(user, user != '') AS us FROM logs WHERE "+uploadLive+" AND "+tsRange+" AND "+privateIP("srcip")+" AND "+publicIP("dstip")+
		" GROUP BY devid, srcip, dst, app, appcat, port)) GROUP BY devid, srcip, key HAVING n >= ? ORDER BY n DESC LIMIT 200",
		[]any{from.UnixMilli(), to.UnixMilli(), minBytes}, func(scan func(...any) error) error {
			var u NewUpload
			var key string
			if err := scan(&u.Devid, &u.IP, &key, &u.Dst, &u.Org, &u.App, &u.Channel, &u.Users, &u.Bytes); err != nil {
				return err
			}
			slices.Sort(u.Users)
			cand, keys, srcs = append(cand, u), append(keys, key), append(srcs, u.IP)
			return nil
		})
	if err != nil || len(cand) == 0 {
		return nil, err
	}
	// Bugünün pencereden önceki kısmı geçmişe girmez: gün özetinde pencereden ayrılamaz, 24 saatlik bulgu ömrü tekrarı önler.
	base := "day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day < toDate(fromUnixTimestamp64Milli(?, 'UTC'))"
	bargs := []any{baseFrom.UnixMilli(), from.UnixMilli()}
	days := map[string]uint64{}
	if err := r.scanAll(ctx, "gönderen geçmişi", "SELECT "+ipText("src")+", uniqExact(day) FROM uploads_1d WHERE "+base+" AND src IN (SELECT toIPv6(arrayJoin(?))) GROUP BY src", append(slices.Clone(bargs), srcs), func(scan func(...any) error) error {
		var ip string
		var n uint64
		err := scan(&ip, &n)
		days[ip] = n
		return err
	}); err != nil {
		return nil, err
	}
	known := map[string][]string{} // hedef → geçmişte veri gönderen cihazlar
	if err := r.scanAll(ctx, "hedef geçmişi", "SELECT key, "+ipText("src")+", sum(b) AS n FROM (SELECT "+uploadKey+" AS key, src, b FROM (SELECT src, dst, sum(sent) AS b FROM uploads_1d WHERE "+base+" AND dst != toIPv6('::') GROUP BY src, dst)) WHERE key IN (?) GROUP BY key, src HAVING n >= ?",
		append(slices.Clone(bargs), keys, minBytes/10), func(scan func(...any) error) error {
			var key, ip string
			var n uint64
			err := scan(&key, &ip, &n)
			known[key] = append(known[key], ip)
			return err
		}); err != nil {
		return nil, err
	}
	var out []NewUpload
	for i, u := range cand {
		if slices.Contains(known[keys[i]], u.IP) {
			continue
		}
		u.Days, u.Others = days[u.IP], uint64(len(known[keys[i]]))
		out = append(out, u)
	}
	return out, nil
}

// SlowUpload cihazın bir günlük gönderimidir. PastPeak: önceki 30 günün en yüksek günü; TopHour: günün en yoğun saati.
type SlowUpload struct {
	Devid, IP                      string
	Bytes, PastPeak, Days, TopHour uint64
}

// SlowUploads günde en az minBytes gönderen cihazları verir.
func (r *Reader) SlowUploads(ctx context.Context, day time.Time, minBytes uint64) ([]SlowUpload, error) {
	d := "toDate(fromUnixTimestamp64Milli(?, 'UTC'))"
	ms := day.UnixMilli()
	var out []SlowUpload
	err := r.scanAll(ctx, "günlük gönderim geçmişi", "SELECT devid, "+ipText("src")+", sumIf(b, day = "+d+") AS n, maxIf(b, day < "+d+"), countIf(day < "+d+"), any(h.top) FROM "+
		"(SELECT devid, src, day, sum(sent) AS b FROM uploads_1d WHERE day >= "+d+" - 30 AND day <= "+d+" GROUP BY devid, src, day) AS u "+
		"LEFT JOIN (SELECT devid, ip, max(b) AS top FROM (SELECT devid, ip, hour, sum(sent_bytes) AS b FROM ips_1h WHERE side = 'src' AND toDate(hour) = "+d+" GROUP BY devid, ip, hour) GROUP BY devid, ip) AS h ON u.devid = h.devid AND u.src = h.ip "+
		"GROUP BY devid, src HAVING n >= ? ORDER BY n DESC LIMIT 200", []any{ms, ms, ms, ms, ms, ms, minBytes}, func(scan func(...any) error) error {
		var u SlowUpload
		err := scan(&u.Devid, &u.IP, &u.Bytes, &u.PastPeak, &u.Days, &u.TopHour)
		out = append(out, u)
		return err
	})
	return out, err
}

// uploadTargets gönderimlerin en çok veri giden kurumunu ve o kuruma başka kaç cihazın veri gönderdiğini ekler.
func (r *Reader) uploadTargets(ctx context.Context, list []Upload, from, to time.Time, minBytes uint64) error {
	at := map[string][]int{}
	var srcs, keys []string
	for i, u := range list {
		at[u.Devid+"|"+u.IP] = append(at[u.Devid+"|"+u.IP], i)
		srcs = append(srcs, u.IP)
	}
	key := make([]string, len(list))
	err := r.scanAll(ctx, "gönderim hedefi", "SELECT toString(devid), "+ipText("srcip")+", argMax(key, n), argMax(dst, n), argMax(org, n), argMax(ch, n), max(n) / greatest(sum(n), 1) FROM ("+
		"SELECT devid, srcip, key, "+ipText("argMax(dst, b)")+" AS dst, any(org) AS org, argMax(ch, b) AS ch, sum(b) AS n FROM ("+
		"SELECT devid, srcip, dst, "+uploadChannel+" AS ch, "+uploadKey+" AS key, "+uploadOrg+" AS org, b FROM ("+
		"SELECT devid, srcip, dstip AS dst, app, appcat, if(dstport <= 10000, dstport, 0) AS port, sum(sentdelta) AS b FROM logs WHERE "+uploadLive+" AND "+tsRange+" AND srcip IN (SELECT toIPv6(arrayJoin(?))) AND "+publicIP("dstip")+
		" GROUP BY devid, srcip, dst, app, appcat, port)) GROUP BY devid, srcip, key) GROUP BY devid, srcip",
		[]any{from.UnixMilli(), to.UnixMilli(), srcs}, func(scan func(...any) error) error {
			var dev, ip, k string
			var u Upload
			if err := scan(&dev, &ip, &k, &u.Dst, &u.Org, &u.Channel, &u.Share); err != nil {
				return err
			}
			for _, i := range at[dev+"|"+ip] {
				list[i].Dst, list[i].Org, list[i].Channel, list[i].Share = u.Dst, u.Org, u.Channel, u.Share
				key[i], keys = k, append(keys, k)
			}
			return nil
		})
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.scanAll(ctx, "gönderim hedefinin geçmişi", "SELECT key, groupUniqArray(50)("+ipText("src")+") FROM (SELECT "+uploadKey+" AS key, src, sum(b) AS n FROM (SELECT src, dst, sum(sent) AS b FROM uploads_1d WHERE "+
		"day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day < toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND dst != toIPv6('::') GROUP BY src, dst) WHERE key IN (?) GROUP BY key, src HAVING n >= ?) GROUP BY key",
		[]any{to.Add(-30 * 24 * time.Hour).UnixMilli(), to.UnixMilli(), keys, minBytes / 10}, func(scan func(...any) error) error {
			var k string
			var who []string
			err := scan(&k, &who)
			for i := range list {
				if key[i] != k {
					continue
				}
				list[i].Others = 0
				for _, ip := range who {
					if ip != list[i].IP {
						list[i].Others++
					}
				}
			}
			return err
		})
}
