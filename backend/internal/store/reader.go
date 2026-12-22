package store

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/query"
)

// Reader API'nin okuma tarafıdır (yalnızca SELECT).
type Reader struct {
	conn driver.Conn
}

// NewReader verilen bağlantıyı kullanan bir Reader döndürür.
func NewReader(conn driver.Conn) *Reader { return &Reader{conn: conn} }

// Ping bağlantıyı doğrular.
func (r *Reader) Ping(ctx context.Context) error { return r.conn.Ping(ctx) }

// blockedActions "engellenen" aksiyon kümesidir (sabit; SQL'e doğrudan gömülür).
// Uygulama denetimi ve DNS süzgeci "blocked" yerine "block" yazar.
const blockedActions = `('deny','block','blocked','drop','dropped','reset','reject')`

// BlockedActions blockedActions kümesinin Go karşılığıdır (ikisi birlikte değişir).
var BlockedActions = []string{"deny", "block", "blocked", "drop", "dropped", "reset", "reject"}

// IsBlocked eylemin engellenen sayılıp sayılmadığını söyler.
func IsBlocked(action string) bool { return slices.Contains(BlockedActions, action) }

// ipString IP'yi API biçimine çevirir: IPv4-mapped → düz IPv4, "::" → "".
func ipString(a netip.Addr) string {
	a = fromV6(a)
	if !a.IsValid() || a.IsUnspecified() {
		return ""
	}
	return a.String()
}

// Alan allowlist'i (query.Parse'tan bağımsız, savunma amaçlı): yalnızca burada
// olan kolon adları SQL'e gömülür.
var (
	strCols = map[string]bool{}
	ipCols  = map[string]bool{"srcip": true, "dstip": true, "transip": true, "source_ip": true}
	// uintCols kolon → bit genişliği
	uintCols = map[string]int{"policyid": 32, "srcport": 16, "dstport": 16, "trans_port": 16, "proto": 8, "sessionid": 64}
)

func init() {
	for _, n := range strings.Fields(`action type logid subtype level policyname service srcintf dstintf
		srcintfrole dstintfrole srccountry dstcountry app appcat user hostname url attack severity virus
		crlevel trandisp`) {
		strCols[n] = true
	}
}

// timeCol kaynak tablonun zaman kolonudur.
func timeCol(src query.Source) string {
	switch src {
	case query.Minute:
		return "minute"
	case query.Hour:
		return "hour"
	case query.Day:
		return "day"
	}
	return "ts"
}

// buildWhere Filter'dan "WHERE" ifadesinin gövdesini (her zaman en az zaman
// sınırlarını içerir) ve bind argümanlarını üretir. stats=true iken ham
// tabloda type='unparsed' satırları hariç tutulur (rollup'larla tutarlılık);
// log aramada false verilir. Alan filtresi ve Q yalnızca ham kaynakta
// geçerlidir; rollup ile verilirse programlama hatası olarak error döner.
func buildWhere(f query.Filter, src query.Source, stats bool) (string, []any, error) {
	if src != query.Raw && f.RawOnly() {
		return "", nil, fmt.Errorf("store: ham-only filtre %s kaynağıyla kullanılamaz", src)
	}
	tc := timeCol(src)
	// time.Time bind'ı milisaniyeyi kaybeder; unix ms olarak bağlanır.
	bound := "fromUnixTimestamp64Milli(?, 'UTC')"
	if src == query.Day {
		// day bir Date'tir; sınırlar UTC tarihine çevrilir (Snap ile hizalı olmalı).
		bound = "toDate(" + bound + ")"
	}
	conds := []string{tc + " >= " + bound + " AND " + tc + " < " + bound}
	args := []any{f.From.UnixMilli(), f.To.UnixMilli()}
	if stats && src == query.Raw {
		conds = append(conds, "type != 'unparsed'")
	}
	for _, l := range []struct {
		col  string
		vals []string
	}{{"devid", f.Devids}, {"vd", f.VDs}, {"type", f.Types}, {"action", f.Actions}} {
		if len(l.vals) > 0 {
			conds = append(conds, l.col+" IN (?)")
			args = append(args, l.vals)
		}
	}
	if f.Who != "" {
		c, a := whoCond(f.Who)
		conds, args = append(conds, c), append(args, a...)
	}
	if f.Threats != "" {
		conds = append(conds, "(type = 'utm' AND "+threatKind(f.Threats)+")")
	}
	for _, fc := range f.Fields {
		c, a, err := fieldCond(fc)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, c)
		args = append(args, a...)
	}
	if f.Q != "" {
		// UTF8 varyantı ş/Ş, ç/Ç, ğ/Ğ, ö/Ö, ü/Ü gibi harfleri katlar. Bilinen sınır:
		// noktalı/noktasız I (İ, ı) ClickHouse 26.3'te katlanmaz; "İSTANBUL" ile
		// "istanbul" (veya "ıstanbul" ile "ISTANBUL") eşleşmez.
		conds = append(conds, "(positionCaseInsensitiveUTF8(raw, ?) > 0 OR positionCaseInsensitiveUTF8(msg, ?) > 0)")
		args = append(args, f.Q, f.Q)
	}
	return strings.Join(conds, " AND "), args, nil
}

// fieldCond tek FieldCond'u üretir; değerler kendi aralarında OR.
func fieldCond(fc query.FieldCond) (string, []any, error) {
	if len(fc.Values) == 0 {
		return "", nil, fmt.Errorf("store: %s için değer yok", fc.Field)
	}
	var cond string
	var args []any
	switch {
	case strCols[fc.Field]:
		cond, args = fc.Field+" IN (?)", []any{fc.Values}
	case uintCols[fc.Field] != 0:
		nums := make([]uint64, len(fc.Values))
		for i, v := range fc.Values {
			n, err := strconv.ParseUint(v, 10, uintCols[fc.Field])
			if err != nil {
				return "", nil, fmt.Errorf("store: %s sayısal değil: %w", fc.Field, err)
			}
			nums[i] = n
		}
		cond, args = fc.Field+" IN (?)", []any{nums}
	case virtualCols[fc.Field].filterable:
		v := virtualCols[fc.Field]
		if v.kind == "u32" {
			nums := make([]uint64, len(fc.Values))
			for i, s := range fc.Values {
				n, err := strconv.ParseUint(s, 10, 32)
				if err != nil {
					return "", nil, fmt.Errorf("store: %s sayısal değil: %w", fc.Field, err)
				}
				nums[i] = n
			}
			cond, args = v.expr+" IN (?)", []any{nums}
		} else {
			cond, args = v.expr+" IN (?)", []any{fc.Values}
		}
	case ipCols[fc.Field]:
		parts := make([]string, len(fc.Values))
		for i, v := range fc.Values {
			c, a, err := ipCond(fc.Field, v)
			if err != nil {
				return "", nil, err
			}
			parts[i] = c
			args = append(args, a...)
		}
		cond = strings.Join(parts, " OR ")
	default:
		return "", nil, fmt.Errorf("store: izinsiz alan %q", fc.Field)
	}
	cond = "(" + cond + ")"
	if fc.Negate {
		cond = "NOT " + cond
	}
	return cond, args, nil
}

// ipCond tek IP veya CIDR için koşul üretir. Adresler IPv6 (IPv4 → ::ffff:)
// uzayında karşılaştırılır; toIPv6(?) ile bind edilen string kolona çevrilir.
func ipCond(col, v string) (string, []any, error) {
	if !strings.Contains(v, "/") {
		a, err := netip.ParseAddr(v)
		if err != nil {
			return "", nil, fmt.Errorf("store: geçersiz IP: %w", err)
		}
		return col + " = toIPv6(?)", []any{toV6(a).String()}, nil
	}
	p, err := netip.ParsePrefix(v)
	if err != nil {
		return "", nil, fmt.Errorf("store: geçersiz CIDR: %w", err)
	}
	first, last := prefixRange(p)
	return col + " BETWEEN toIPv6(?) AND toIPv6(?)", []any{first.String(), last.String()}, nil
}

// prefixRange prefix'in ilk/son adresini 16 baytlık (IPv6) biçimde verir.
func prefixRange(p netip.Prefix) (first, last netip.Addr) {
	bits := p.Bits()
	if p.Addr().Is4() {
		bits += 96
	}
	b := p.Masked().Addr().As16()
	l := b
	for i := bits; i < 128; i++ {
		l[i/8] |= 1 << (7 - uint(i%8))
	}
	return netip.AddrFrom16(b), netip.AddrFrom16(l)
}
