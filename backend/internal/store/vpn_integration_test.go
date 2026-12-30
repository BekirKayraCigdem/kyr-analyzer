package store

import (
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

func TestVPNQueries(t *testing.T) {
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	now := time.Now().UTC().Truncate(time.Hour)
	at := func(m int) time.Time { return now.Add(time.Duration(m-60) * time.Minute) }
	var logs []model.Log
	add := func(m int, dev, action, user string, extra map[string]string) {
		logs = append(logs, model.Log{Ts: at(m), ReceivedAt: at(m), DevID: dev, Type: "event", Subtype: "vpn", Action: action, User: user, Extra: extra, Raw: "x", SessionID: uint64(len(logs) + 1), SentByte: uint64(m)})
	}
	tun := map[string]string{"tunneltype": "ssl-tunnel", "tunnelid": "7", "remip": "8.8.8.8", "tunnelip": "10.0.0.9"}
	add(1, "A", "tunnel-up", "ali", tun)
	add(10, "A", "tunnel-stats", "ali", tun)
	add(20, "A", "tunnel-stats", "ali", tun)
	add(5, "B", "tunnel-up", "veli", map[string]string{"remip": "1.1.1.1", "pan_type": "globalprotect", "tunneltype": "IPSec"})
	for i, ip := range []string{"9.9.9.1", "9.9.9.1", "9.9.9.2"} {
		add(30+i, "A", "ssl-login-fail", []string{"admin", "root", "admin"}[i], map[string]string{"remip": ip})
	}
	add(33, "A", "ssl-new-con", "", map[string]string{"remip": "9.9.9.9"})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	ev, trunc, err := r.VPNEvents(ctx, at(0), now, []string{"A"})
	if err != nil || trunc || len(ev) != 2 || ev[0].Action != "tunnel-up" || ev[1].Sent != 20 || ev[1].Inner != "10.0.0.9" || ev[1].Remote != "8.8.8.8" {
		t.Fatalf("olaylar = %+v %v %v", ev, trunc, err)
	}
	if all, _, err := r.VPNEvents(ctx, at(0), now, nil); err != nil || len(all) != 3 || all[1].Type != "globalprotect" {
		t.Errorf("tüm cihazlar = %+v %v", all, err)
	}
	f := query.Filter{From: at(0), To: now}
	if u, err := r.VPNFails(ctx, f, "user", 10); err != nil || len(u) != 2 || u[0].Key != "admin" || u[0].Count != 2 || u[0].Other != 2 {
		t.Errorf("kullanıcı = %+v %v", u, err)
	}
	if u, err := r.VPNFails(ctx, f, "ip", 1); err != nil || len(u) != 1 || u[0].Key != "9.9.9.1" || u[0].Other != 2 || !u[0].Last.Equal(at(31)) {
		t.Errorf("adres = %+v %v", u, err)
	}
	if u, err := r.VPNFails(ctx, f, "country", 10); err != nil || len(u) != 1 || u[0].Count != 3 {
		t.Errorf("ülke = %+v %v", u, err)
	}
	if _, err := r.VPNFails(ctx, f, "x", 1); err == nil {
		t.Error("bilinmeyen kırılım kabul edildi")
	}
	if tt, err := r.VPNFailTotals(ctx, f, time.Hour); err != nil || tt.Count != 3 || tt.Users != 2 || tt.IPs != 2 || len(tt.Series) != 1 {
		t.Errorf("toplam = %+v %v", tt, err)
	}
	f.Devids = []string{"B"}
	if tt, err := r.VPNFailTotals(ctx, f, time.Hour); err != nil || tt.Count != 0 {
		t.Errorf("cihaz süzgeci = %+v %v", tt, err)
	}
}
