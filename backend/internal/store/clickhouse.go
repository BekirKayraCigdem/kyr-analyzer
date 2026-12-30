package store

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/model"
)

// Writer collector çıktısını ClickHouse'a yazar.
type Writer struct {
	conn driver.Conn
}

// NewWriter verilen bağlantıyı kullanan bir Writer döndürür.
func NewWriter(conn driver.Conn) *Writer { return &Writer{conn: conn} }

// toV6 adresi IPv6 kolonuna uygun hale getirir: IPv4 → IPv4-mapped IPv6,
// geçersiz adres → "::", IPv6 zone'u atılır.
func toV6(a netip.Addr) netip.Addr {
	if !a.IsValid() {
		return netip.IPv6Unspecified()
	}
	return netip.AddrFrom16(a.As16())
}

func fromV6(a netip.Addr) netip.Addr {
	return a.Unmap()
}

const insertLogsSQL = `INSERT INTO logs (ts, received_at, devid, devname, vd, logid, type, subtype, level, action,
policyid, policyname, poluuid, service, srcintf, dstintf, srcintfrole, dstintfrole, srccountry, dstcountry,
app, appcat, user, hostname, url, attack, severity, virus, crscore, crlevel, msg,
srcip, dstip, transip, source_ip, srcport, dstport, trans_port, proto,
sentbyte, rcvdbyte, sentpkt, rcvdpkt, sessionid, duration, sentdelta, rcvddelta, trandisp, craction,
transport, extra, raw)`

// InsertLogs kayıtları tek batch ile yazar. Hata durumunda yeniden denemez.
func (w *Writer) InsertLogs(ctx context.Context, logs []model.Log) error {
	if len(logs) == 0 {
		return nil
	}
	n := len(logs)
	ts, rcv := make([]time.Time, n), make([]time.Time, n)
	strs := make([][]string, len(logStrCols))
	for i := range strs {
		strs[i] = make([]string, n)
	}
	u32 := [4][]uint32{make([]uint32, n), make([]uint32, n), make([]uint32, n), make([]uint32, n)} // policyid, crscore, duration, craction
	ips := [4][]netip.Addr{make([]netip.Addr, n), make([]netip.Addr, n), make([]netip.Addr, n), make([]netip.Addr, n)}
	ports := [3][]uint16{make([]uint16, n), make([]uint16, n), make([]uint16, n)}
	proto := make([]uint8, n)
	var u64 [7][]uint64 // sentbyte, rcvdbyte, sentpkt, rcvdpkt, sessionid, sentdelta, rcvddelta
	for i := range u64 {
		u64[i] = make([]uint64, n)
	}
	extra := make([]map[string]string, n)
	empty := map[string]string{} // paylaşılan; yalnızca okunur
	for i := range logs {
		l := &logs[i]
		ts[i], rcv[i] = l.Ts, l.ReceivedAt
		for j, f := range logStrCols {
			strs[j][i] = f(l)
		}
		u32[0][i], u32[1][i], u32[2][i], u32[3][i] = l.PolicyID, l.CRScore, l.Duration, l.CRAction
		ips[0][i], ips[1][i], ips[2][i], ips[3][i] = toV6(l.SrcIP), toV6(l.DstIP), toV6(l.TransIP), toV6(l.SourceIP)
		ports[0][i], ports[1][i], ports[2][i] = l.SrcPort, l.DstPort, l.TransPort
		proto[i] = l.Proto
		u64[0][i], u64[1][i], u64[2][i], u64[3][i], u64[4][i] = l.SentByte, l.RcvdByte, l.SentPkt, l.RcvdPkt, l.SessionID
		u64[5][i], u64[6][i] = l.SentDelta, l.RcvdDelta
		if l.Extra != nil {
			extra[i] = l.Extra
		} else {
			extra[i] = empty
		}
	}
	// Sıra insertLogsSQL ile birebir aynı olmalı.
	cols := []any{
		ts, rcv,
		strs[0], strs[1], strs[2], strs[3], strs[4], strs[5], strs[6], strs[7], // devid..action
		u32[0],                                                                                 // policyid
		strs[8], strs[9], strs[10], strs[11], strs[12], strs[13], strs[14], strs[15], strs[16], // policyname..dstcountry
		strs[17], strs[18], strs[19], strs[20], strs[21], strs[22], strs[23], strs[24], // app..virus
		u32[1],             // crscore
		strs[25], strs[26], // crlevel, msg
		ips[0], ips[1], ips[2], ips[3],
		ports[0], ports[1], ports[2], proto,
		u64[0], u64[1], u64[2], u64[3], u64[4],
		u32[2],         // duration
		u64[5], u64[6], // sentdelta, rcvddelta
		strs[27], u32[3], // trandisp, craction
		strs[28], extra, strs[29], // transport, extra, raw
	}
	batch, err := w.conn.PrepareBatch(ctx, insertLogsSQL)
	if err != nil {
		return fmt.Errorf("logs batch hazırlama: %w", err)
	}
	for i, c := range cols {
		if err := batch.Column(i).Append(c); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("logs kolon %d: %w", i, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("logs gönderme: %w", err)
	}
	return nil
}

// logStrCols string kolonlarının insertLogsSQL sırasındaki erişicileri.
var logStrCols = []func(*model.Log) string{
	func(l *model.Log) string { return l.DevID },
	func(l *model.Log) string { return l.DevName },
	func(l *model.Log) string { return l.VD },
	func(l *model.Log) string { return l.LogID },
	func(l *model.Log) string { return l.Type },
	func(l *model.Log) string { return l.Subtype },
	func(l *model.Log) string { return l.Level },
	func(l *model.Log) string { return l.Action },
	func(l *model.Log) string { return l.PolicyName },
	func(l *model.Log) string { return l.PolUUID },
	func(l *model.Log) string { return l.Service },
	func(l *model.Log) string { return l.SrcIntf },
	func(l *model.Log) string { return l.DstIntf },
	func(l *model.Log) string { return l.SrcIntfRole },
	func(l *model.Log) string { return l.DstIntfRole },
	func(l *model.Log) string { return l.SrcCountry },
	func(l *model.Log) string { return l.DstCountry },
	func(l *model.Log) string { return l.App },
	func(l *model.Log) string { return l.AppCat },
	func(l *model.Log) string { return l.User },
	func(l *model.Log) string { return l.Hostname },
	func(l *model.Log) string { return l.URL },
	func(l *model.Log) string { return l.Attack },
	func(l *model.Log) string { return l.Severity },
	func(l *model.Log) string { return l.Virus },
	func(l *model.Log) string { return l.CRLevel },
	func(l *model.Log) string { return l.Msg },
	func(l *model.Log) string { return l.TranDisp },
	func(l *model.Log) string { return l.Transport },
	func(l *model.Log) string { return l.Raw },
}

// UpsertDevices cihaz kayıtlarını yazar (ReplacingMergeTree last_seen ile tekilleşir).
func (w *Writer) UpsertDevices(ctx context.Context, devs []model.Device) error {
	if len(devs) == 0 {
		return nil
	}
	batch, err := w.conn.PrepareBatch(ctx, "INSERT INTO devices (devid, devname, source_ip, transport, vendor, first_seen, last_seen)")
	if err != nil {
		return fmt.Errorf("devices batch hazırlama: %w", err)
	}
	for _, d := range devs {
		if err := batch.Append(d.DevID, d.DevName, toV6(d.SourceIP), d.Transport, vendorOr(d.Vendor), d.FirstSeen, d.LastSeen); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("devices satırı %q: %w", d.DevID, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("devices gönderme: %w", err)
	}
	return nil
}

func vendorOr(v string) string {
	if v == "" {
		return model.VendorFortinet
	}
	return v
}

// InsertStats tek bir sayaç satırı yazar.
func (w *Writer) InsertStats(ctx context.Context, s model.Stats) error {
	err := w.conn.Exec(ctx, `INSERT INTO collector_stats (ts, host, received, parsed, parse_errors, truncated,
written, spooled, spool_replayed, dropped, udp_kernel_drops, filtered, rejected, archive_failures)`+" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		s.Ts, s.Host, s.Received, s.Parsed, s.ParseErrors, s.Truncated,
		s.Written, s.Spooled, s.SpoolReplayed, s.Dropped, s.UDPKernelDrops, s.Filtered, s.Rejected, s.ArchiveFailures)
	if err != nil {
		return fmt.Errorf("stats yazma: %w", err)
	}
	return nil
}

// LoadDevices bilinen cihazları devid anahtarlı olarak okur.
func (w *Writer) LoadDevices(ctx context.Context) (map[string]model.Device, error) {
	rows, err := w.conn.Query(ctx, "SELECT devid, devname, source_ip, transport, vendor, first_seen, last_seen FROM devices FINAL")
	if err != nil {
		return nil, fmt.Errorf("devices okuma: %w", err)
	}
	defer rows.Close()
	out := map[string]model.Device{}
	for rows.Next() {
		var d model.Device
		var ip netip.Addr
		var fs, ls time.Time
		if err := rows.Scan(&d.DevID, &d.DevName, &ip, &d.Transport, &d.Vendor, &fs, &ls); err != nil {
			return nil, fmt.Errorf("devices tarama: %w", err)
		}
		d.SourceIP, d.FirstSeen, d.LastSeen = fromV6(ip), fs, ls
		out[d.DevID] = d
	}
	return out, rows.Err()
}

// LoadRegistry kabul kararı için kayıtlı ve engelli cihazları okur.
// Active: devices'taki her devid + device_meta'da status=active olanlar;
// Blocked: device_meta status=blocked (engelli, Active'ten düşülür).
// Deleted: device_meta mezar taşları (deleted=1); first_seen'i mezar taşından eski
// devices satırı kayıtlı sayılmaz (silmeden sonra collector'ın yeniden yazdığı satır).
// ActiveIPs: iki tablodaki aktif kayıtların kaynak IP'leri; BlockedIPs: yalnız
// engelli "ip:" kayıtlarının IP'leri (devid'siz gönderici engeli).
func (w *Writer) LoadRegistry(ctx context.Context) (*model.DeviceRegistry, error) {
	return loadRegistry(ctx, w.conn)
}

func loadRegistry(ctx context.Context, conn driver.Conn) (*model.DeviceRegistry, error) {
	reg := &model.DeviceRegistry{
		Active: map[string]struct{}{}, Blocked: map[string]struct{}{},
		ActiveIPs: map[netip.Addr]struct{}{}, BlockedIPs: map[netip.Addr]struct{}{},
		Deleted: map[string]time.Time{},
	}
	mrows, err := conn.Query(ctx, "SELECT devid, source_ip, toString(status), deleted, updated_at FROM device_meta FINAL")
	if err != nil {
		return nil, fmt.Errorf("kayıt defteri device_meta okuma: %w", err)
	}
	for mrows.Next() {
		var id, status string
		var ip netip.Addr
		var deleted uint8
		var at time.Time
		if err := mrows.Scan(&id, &ip, &status, &deleted, &at); err != nil {
			mrows.Close()
			return nil, fmt.Errorf("kayıt defteri device_meta tarama: %w", err)
		}
		if deleted != 0 {
			reg.Deleted[id] = at
			continue
		}
		valid := ip.IsValid() && !ip.IsUnspecified()
		rec, isIP := model.IPRecord(id)
		switch status {
		case "active":
			reg.Active[id] = struct{}{}
			if isIP {
				reg.Active["ip:"+rec.String()] = struct{}{}
				reg.ActiveIPs[rec] = struct{}{}
			}
			if valid {
				reg.ActiveIPs[fromV6(ip)] = struct{}{}
			}
		case "blocked":
			reg.Blocked[id] = struct{}{}
			if isIP {
				reg.BlockedIPs[rec] = struct{}{}
			}
		}
	}
	if err := mrows.Err(); err != nil {
		mrows.Close()
		return nil, err
	}
	mrows.Close()

	devIPs := map[string]netip.Addr{}
	rows, err := conn.Query(ctx, "SELECT devid, source_ip, first_seen FROM devices FINAL")
	if err != nil {
		return nil, fmt.Errorf("kayıt defteri devices okuma: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ip netip.Addr
		var fs time.Time
		if err := rows.Scan(&id, &ip, &fs); err != nil {
			return nil, fmt.Errorf("kayıt defteri devices tarama: %w", err)
		}
		if reg.Tombstoned(id, fs) {
			continue
		}
		reg.Active[id] = struct{}{}
		if ip.IsValid() && !ip.IsUnspecified() {
			devIPs[id] = fromV6(ip)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Engelli kayıt Active'ten düşer (engel kazanır); IP'ler de aynı kurala uyar.
	for id := range reg.Blocked {
		delete(reg.Active, id)
	}
	for id, ip := range devIPs {
		if _, blocked := reg.Blocked[id]; !blocked {
			reg.ActiveIPs[ip] = struct{}{}
		}
	}
	return reg, nil
}

// InsertUnknownSenders kayıtsız gönderici özetlerini yazar; AggregatingMergeTree
// aynı (day, source_ip, devid) anahtarını toplar.
func (w *Writer) InsertUnknownSenders(ctx context.Context, us []model.UnknownSender) error {
	if len(us) == 0 {
		return nil
	}
	batch, err := w.conn.PrepareBatch(ctx, "INSERT INTO unknown_senders (day, source_ip, devid, devname, cnt, first_seen, last_seen, sample)")
	if err != nil {
		return fmt.Errorf("unknown_senders batch hazırlama: %w", err)
	}
	for _, u := range us {
		if err := batch.Append(u.Day, toV6(u.SourceIP), u.DevID, u.DevName, u.Count, u.FirstSeen, u.LastSeen, u.Sample); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("unknown_senders satırı: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("unknown_senders gönderme: %w", err)
	}
	return nil
}
