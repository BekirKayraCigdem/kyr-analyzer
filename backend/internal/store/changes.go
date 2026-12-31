package store

import (
	"context"
	"fmt"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// ConfigChange güvenlik duvarında yapılan bir ayar değişikliğidir (config_changes, migration 0035).
type ConfigChange struct {
	At                                                     time.Time
	Hash                                                   uint64 // aynı andaki satırları ayırır (sayfalama imleci)
	Devid, VD, User, Via, Src, Action, Category, Path, Obj string
	Attr, Old, New                                         string
}

// ChangeQuery değişiklik süzgecidir; boş alanlar uygulanmaz. Before doluysa (Before, Hash) sonrasındaki daha
// eski satırlar okunur. Category boşsa arayüz tercihleri (ChangeUI) dışarıda kalır.
type ChangeQuery struct {
	F                                   query.Filter
	User, Category, Action, Search, Obj string
	Path                                string // tam yol; Obj ile birlikte tek nesnenin geçmişi
	Before                              time.Time
	Hash                                uint64
	Limit                               int
}

// ChangeUI yalnız yöneticinin ekran tercihlerini değiştiren kayıtlardır (ör. gui-dashboard).
const ChangeUI = "ui"

// ChangeCategories değişiklik türleridir.
var ChangeCategories = []string{"policy", "object", "network", "vpn", "admin", "security", "system", "commit", ChangeUI}

// changeCat ayar yolunu türe çevirir. FortiGate "firewall.policy", Palo Alto "vsys vsys1 rulebase security rules X" yazar.
const changeCat = `multiIf(
	path = 'commit', 'commit',
	match(lower(path), 'gui-|dashboard|widget'), 'ui',
	match(lower(path), '^firewall\\.([a-z0-9-]*policy6?|central-snat-map|vip|ippool)|rulebase'), 'policy',
	match(lower(path), '^vpn|global-protect| ike( |$)| ipsec( |$)'), 'vpn',
	match(lower(path), '^system\\.(admin|accprofile|api-user|sso-)|^user\\.|mgt-config|admin-role|authentication-profile|server-profile|local-user-database'), 'admin',
	match(lower(path), '^(ips|antivirus|webfilter|application|dlp|dnsfilter|emailfilter|waf|file-filter|voip|videofilter|casb|icap)\\.|ssl-ssh-profile|profile-protocol|profile-group| profiles( |$)'), 'security',
	match(lower(path), '^firewall\\.|^(vsys [^ ]+|shared|.* vsys [^ ]+) (address|address-group|service|service-group|tag|external-list|application|application-group|schedule|region)( |$)'), 'object',
	match(lower(path), '^router\\.|^system\\.(interface|zone|sdwan|virtual-wan-link|dhcp|dns|vdom-link|switch|link-monitor|vxlan|gre)|^(switch|wireless)-controller|(^| )network | zone( |$)'), 'network',
	'system')`

const changeHash = "cityHash64(devid, vd, user, action, path, obj, attr, new, tid)"

func (q ChangeQuery) where() (string, []any) {
	w, args := "ts >= fromUnixTimestamp64Milli(?, 'UTC') AND ts < fromUnixTimestamp64Milli(?, 'UTC')", []any{q.F.From.UnixMilli(), q.F.To.UnixMilli()}
	add := func(cond string, v ...any) { w, args = w+" AND "+cond, append(args, v...) }
	if len(q.F.Devids) > 0 {
		add("devid IN (?)", q.F.Devids)
	}
	if q.Category != "" {
		add("cat = ?", q.Category)
	} else {
		add("cat != 'ui'")
	}
	if q.User != "" {
		add("user = ?", q.User)
	}
	if q.Action != "" {
		add("lower(action) = ?", q.Action)
	}
	if q.Path != "" {
		add("path = ?", q.Path)
	}
	if q.Obj != "" {
		add("obj = ?", q.Obj)
	}
	if q.Search != "" {
		add("positionCaseInsensitiveUTF8(concat(user, '\\n', src, '\\n', path, ' ', obj, '\\n', attr, '\\n', old, '\\n', new), ?) > 0", q.Search)
	}
	return w, args
}

// ConfigHistory süzgece uyan değişiklikleri yeniden eskiye verir.
func (r *Reader) ConfigHistory(ctx context.Context, q ChangeQuery) ([]ConfigChange, error) {
	w, args := q.where()
	if !q.Before.IsZero() {
		w, args = w+" AND (ts, h) < (fromUnixTimestamp64Milli(?, 'UTC'), ?)", append(args, q.Before.UnixMilli(), q.Hash)
	}
	rows, err := r.conn.Query(ctx, "SELECT ts, "+changeHash+" AS h, devid, vd, user, via, src, action, "+changeCat+" AS cat, path, obj, attr, old, new FROM config_changes WHERE "+w+" ORDER BY ts DESC, h DESC LIMIT ?", append(args, q.Limit)...)
	if err != nil {
		return nil, fmt.Errorf("değişiklik geçmişi: %w", err)
	}
	defer rows.Close()
	var out []ConfigChange
	for rows.Next() {
		var x ConfigChange
		if err := rows.Scan(&x.At, &x.Hash, &x.Devid, &x.VD, &x.User, &x.Via, &x.Src, &x.Action, &x.Category, &x.Path, &x.Obj, &x.Attr, &x.Old, &x.New); err != nil {
			return nil, fmt.Errorf("değişiklik tarama: %w", err)
		}
		x.At = x.At.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// ChangeTotals aralığın özetidir; Names süzgeç seçicisi için değişiklik yapan kişilerdir.
type ChangeTotals struct {
	Count, Users, Policy, Deleted uint64
	Names                         []string
}

// ConfigTotals süzgece uyan değişikliklerin toplamlarıdır.
func (r *Reader) ConfigTotals(ctx context.Context, q ChangeQuery) (ChangeTotals, error) {
	var t ChangeTotals
	w, args := q.where()
	err := r.conn.QueryRow(ctx, "SELECT count(), uniqExactIf(user, user != ''), countIf(cat = 'policy'), countIf(lower(action) = 'delete') FROM (SELECT *, "+changeCat+" AS cat FROM config_changes) WHERE "+w, args...).
		Scan(&t.Count, &t.Users, &t.Policy, &t.Deleted)
	if err != nil {
		return t, fmt.Errorf("değişiklik toplamları: %w", err)
	}
	w, args = ChangeQuery{F: q.F}.where()
	if err := r.conn.QueryRow(ctx, "SELECT arraySort(groupUniqArray(500)(user)) FROM (SELECT *, "+changeCat+" AS cat FROM config_changes) WHERE user != '' AND "+w, args...).Scan(&t.Names); err != nil {
		return t, fmt.Errorf("değişiklik yapanlar: %w", err)
	}
	return t, nil
}
