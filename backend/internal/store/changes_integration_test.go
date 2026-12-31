package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/migrations"
)

func TestConfigHistory(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	now := time.Now().UTC().Truncate(time.Hour)
	var logs []model.Log
	add := func(min int, l model.Log) {
		l.Ts = now.Add(-time.Duration(min) * time.Minute)
		l.ReceivedAt, l.Raw, l.Type, l.Subtype, l.SessionID = l.Ts, "x", "event", "system", uint64(len(logs)+1)
		if l.DevID == "" {
			l.DevID = "FG1"
		}
		logs = append(logs, l)
	}
	fg := func(min int, action, path, obj, attr string) {
		add(min, model.Log{Action: action, User: "admin", Extra: map[string]string{"cfgpath": path, "cfgobj": obj, "cfgattr": attr, "ui": "GUI(10.0.0.5)", "cfgtid": "1"}})
	}
	want := map[string]string{ // yol → tür
		"firewall.policy": "policy", "firewall.DoS-policy": "policy", "firewall.vip": "policy", "firewall.address": "object", "firewall.service.custom": "object", "firewall.ssl-ssh-profile": "security",
		"system.interface": "network", "router.static": "network", "system.admin": "admin", "user.group": "admin", "vpn.ipsec.phase1-interface": "vpn", "webfilter.profile": "security",
		"log.syslogd.setting": "system", "system.global": "system", "system.admin:gui-dashboard": "ui",
	}
	i := 10
	for p := range want {
		fg(i, "Edit", p, "x", "a[1->2]")
		i++
	}
	fg(5, "Delete", "firewall.policy", "7", "")
	fg(5, "Add", "firewall.policy", "8", "") // aynı an: imleç ikisini de vermeli
	pan := map[string]string{"vsys vsys1 rulebase security rules Kural": "policy", "vsys vsys1 address Sunucu": "object", "shared address-group G": "object", "network virtual-router default": "network", "mgt-config users ali": "admin", "shared profiles virus V": "security", "deviceconfig system": "system"}
	for p, c := range pan {
		want[p] = c
		add(60, model.Log{DevID: "PA1", Action: "Edit", User: "pan", SrcIP: netip.MustParseAddr("10.0.0.6"), Extra: map[string]string{"cfgpath": "firewall.policy", "pan_path": p, "pan_result": "Succeeded", "ui": "Web", "pan_before": "eski", "pan_after": "yeni"}})
	}
	add(61, model.Log{DevID: "PA1", Action: "commit", User: "pan", Extra: map[string]string{"pan_result": "Submitted"}})
	want["commit"] = "commit"
	add(62, model.Log{Action: "login", User: "admin", Extra: map[string]string{"status": "success"}}) // değişiklik değil
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	f := query.Filter{From: now.Add(-24 * time.Hour), To: now}
	check := func(when string) {
		t.Helper()
		seen := 0
		for _, cat := range ChangeCategories {
			l, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Category: cat, Limit: 100})
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range l {
				seen++
				if want[x.Path] != cat || x.Category != cat {
					t.Errorf("%s: %s = %s, beklenen %s", when, x.Path, cat, want[x.Path])
				}
			}
		}
		if seen != len(logs)-1 {
			t.Errorf("%s: %d satır, beklenen %d", when, seen, len(logs)-1)
		}
	}
	check("canlı")

	first, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Limit: 1})
	if err != nil || len(first) != 1 || first[0].User != "admin" || first[0].Via != "GUI" || first[0].Src != "10.0.0.5" {
		t.Fatalf("ilk = %+v %v", first, err)
	}
	next, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Limit: 1, Before: first[0].At, Hash: first[0].Hash})
	if err != nil || len(next) != 1 || !next[0].At.Equal(first[0].At) || next[0].Obj == first[0].Obj {
		t.Errorf("ikinci sayfa = %+v %v", next, err)
	}
	if l, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Path: "firewall.policy", Obj: "7", Limit: 9}); err != nil || len(l) != 1 || l[0].Action != "Delete" {
		t.Errorf("tek kural = %+v %v", l, err)
	}
	if l, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Search: "SUNUCU", Limit: 9}); err != nil || len(l) != 1 || l[0].Old != "eski" || l[0].Src != "10.0.0.6" {
		t.Errorf("arama = %+v %v", l, err)
	}
	if tt, err := r.ConfigTotals(ctx, ChangeQuery{F: f, User: "admin"}); err != nil || tt.Count != 16 || tt.Users != 1 || tt.Policy != 5 || tt.Deleted != 1 || len(tt.Names) != 2 {
		t.Errorf("toplam = %+v %v", tt, err)
	}
	f.Devids = []string{"PA1"}
	if l, err := r.ConfigHistory(ctx, ChangeQuery{F: f, Action: "edit", Limit: 99}); err != nil || len(l) != len(pan) {
		t.Errorf("cihaz ve eylem = %d %v", len(l), err)
	}
	f.Devids = nil
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version = '0035_config_changes.sql' SETTINGS mutations_sync = 1"); err != nil {
		t.Fatal(err)
	}
	if a, err := Migrate(ctx, conn, migrations.FS); err != nil || len(a) != 1 {
		t.Fatalf("yeniden migration = %v %v", a, err)
	}
	check("geriye dönük")
}
