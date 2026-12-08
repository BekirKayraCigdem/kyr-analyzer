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
sentbyte, rcvdbyte, sentpkt, rcvdpkt, sessionid, duration, transport, extra, raw)`

// InsertLogs kayıtları tek batch ile yazar. Hata durumunda yeniden denemez.
func (w *Writer) InsertLogs(ctx context.Context, logs []model.Log) error {
	if len(logs) == 0 {
		return nil
	}
	batch, err := w.conn.PrepareBatch(ctx, insertLogsSQL)
	if err != nil {
		return fmt.Errorf("logs batch hazırlama: %w", err)
	}
	for i := range logs {
		l := &logs[i]
		extra := l.Extra
		if extra == nil {
			extra = map[string]string{}
		}
		if err := batch.Append(
			l.Ts, l.ReceivedAt, l.DevID, l.DevName, l.VD, l.LogID, l.Type, l.Subtype, l.Level, l.Action,
			l.PolicyID, l.PolicyName, l.PolUUID, l.Service, l.SrcIntf, l.DstIntf, l.SrcIntfRole, l.DstIntfRole, l.SrcCountry, l.DstCountry,
			l.App, l.AppCat, l.User, l.Hostname, l.URL, l.Attack, l.Severity, l.Virus, l.CRScore, l.CRLevel, l.Msg,
			toV6(l.SrcIP), toV6(l.DstIP), toV6(l.TransIP), toV6(l.SourceIP), l.SrcPort, l.DstPort, l.TransPort, l.Proto,
			l.SentByte, l.RcvdByte, l.SentPkt, l.RcvdPkt, l.SessionID, l.Duration, l.Transport, extra, l.Raw,
		); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("logs satır %d: %w", i, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("logs gönderme: %w", err)
	}
	return nil
}

// UpsertDevices cihaz kayıtlarını yazar (ReplacingMergeTree last_seen ile tekilleşir).
func (w *Writer) UpsertDevices(ctx context.Context, devs []model.Device) error {
	if len(devs) == 0 {
		return nil
	}
	batch, err := w.conn.PrepareBatch(ctx, "INSERT INTO devices (devid, devname, source_ip, transport, first_seen, last_seen)")
	if err != nil {
		return fmt.Errorf("devices batch hazırlama: %w", err)
	}
	for _, d := range devs {
		if err := batch.Append(d.DevID, d.DevName, toV6(d.SourceIP), d.Transport, d.FirstSeen, d.LastSeen); err != nil {
			_ = batch.Abort()
			return fmt.Errorf("devices satırı %q: %w", d.DevID, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("devices gönderme: %w", err)
	}
	return nil
}

// InsertStats tek bir sayaç satırı yazar.
func (w *Writer) InsertStats(ctx context.Context, s model.Stats) error {
	err := w.conn.Exec(ctx, `INSERT INTO collector_stats (ts, host, received, parsed, parse_errors, truncated,
written, spooled, spool_replayed, dropped, udp_kernel_drops)`+" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		s.Ts, s.Host, s.Received, s.Parsed, s.ParseErrors, s.Truncated,
		s.Written, s.Spooled, s.SpoolReplayed, s.Dropped, s.UDPKernelDrops)
	if err != nil {
		return fmt.Errorf("stats yazma: %w", err)
	}
	return nil
}

// LoadDevices bilinen cihazları devid anahtarlı olarak okur.
func (w *Writer) LoadDevices(ctx context.Context) (map[string]model.Device, error) {
	rows, err := w.conn.Query(ctx, "SELECT devid, devname, source_ip, transport, first_seen, last_seen FROM devices FINAL")
	if err != nil {
		return nil, fmt.Errorf("devices okuma: %w", err)
	}
	defer rows.Close()
	out := map[string]model.Device{}
	for rows.Next() {
		var d model.Device
		var ip netip.Addr
		var fs, ls time.Time
		if err := rows.Scan(&d.DevID, &d.DevName, &ip, &d.Transport, &fs, &ls); err != nil {
			return nil, fmt.Errorf("devices tarama: %w", err)
		}
		d.SourceIP, d.FirstSeen, d.LastSeen = fromV6(ip), fs, ls
		out[d.DevID] = d
	}
	return out, rows.Err()
}
