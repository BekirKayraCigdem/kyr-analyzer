package store

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// Login bir hesabın bir saat içinde bir adresten yaptığı girişlerin özetidir (logins_1h, migration 0037).
// CC yerel ve bilinmeyen adreste boştur. First/Last başarılı girişlerindir; yoksa sıfır.
type Login struct {
	Devid, Kind, User, Src, CC string
	OK, Fail                   uint64
	Hour, First, Last          time.Time
}

const loginCount = "greatest(sum(ok), sum(web))"

// loginCountry yerel, ayrılmış (XL, XR) ve bilinmeyen adreste boştur.
func loginCountry() string {
	return "if(" + privateIP("src") + " OR src = toIPv6('::'), '', replaceRegexpOne(dictGetOrDefault('geo_country_dict', 'cc', src, ''), '^X[LR]$', ''))"
}

func (r *Reader) loginRows(ctx context.Context, sql string, args ...any) ([]Login, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("girişler: %w", err)
	}
	defer rows.Close()
	var out []Login
	for rows.Next() {
		var x Login
		if err := rows.Scan(&x.Hour, &x.Devid, &x.Kind, &x.User, &x.Src, &x.CC, &x.OK, &x.Fail, &x.First, &x.Last); err != nil {
			return nil, fmt.Errorf("giriş tarama: %w", err)
		}
		if x.Hour = x.Hour.UTC(); x.OK == 0 {
			x.First, x.Last = time.Time{}, time.Time{}
		}
		x.First, x.Last = x.First.UTC(), x.Last.UTC()
		if x.Src == "::" {
			x.Src = ""
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

const loginCols = "SELECT hour, devid, kind, usr, %s, %s AS cc, " + loginCount + " AS n, sum(fail) AS f, min(first_ok) AS fo, max(last_ok) AS lo FROM logins_1h WHERE "

// LoginTrail [from, to) içinde girişi olan hesapların 24 saat öncesinden beri başarılı girişleridir.
func (r *Reader) LoginTrail(ctx context.Context, from, to time.Time) ([]Login, error) {
	at := "fromUnixTimestamp64Milli(?, 'UTC')"
	return r.loginRows(ctx, fmt.Sprintf(loginCols, ipText("src"), loginCountry())+"hour >= "+at+" AND first_ok < "+at+" AND ok + web > 0 "+
		"AND (kind, usr) IN (SELECT kind, usr FROM logins_1h WHERE hour >= toStartOfHour("+at+") AND hour < "+at+" AND ok + web > 0 AND last_ok >= "+at+" AND first_ok < "+at+") "+
		"GROUP BY hour, devid, kind, usr, src ORDER BY fo LIMIT 20000",
		from.Add(-24*time.Hour).UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli())
}

// LoginHabit hesabın geçmiş giriş alışkanlığıdır. Hours: yerel saat → o saatte giriş yapılan gün sayısı.
type LoginHabit struct {
	Days      uint64
	First     time.Time
	Countries []string
	Hours     [24]uint64
}

// LoginHabits [from, to) içindeki alışkanlıkları "tür|kullanıcı" anahtarıyla verir.
func (r *Reader) LoginHabits(ctx context.Context, users []string, from, to time.Time, tz string) (map[string]LoginHabit, error) {
	out := map[string]LoginHabit{}
	if len(users) == 0 {
		return out, nil
	}
	if tz == "" {
		tz = "UTC"
	}
	rows, err := r.conn.Query(ctx, "SELECT kind, usr, uniqExact(toDate(hour, ?)), min(hour), arraySort(groupUniqArrayIf(60)(cc, cc != '')), "+
		"arrayMap(h -> length(arrayFilter(p -> p.1 = h, groupUniqArray(20000)((toHour(hour, ?), toDate(hour, ?))))), range(24)) FROM ("+
		"SELECT kind, usr, hour, "+loginCountry()+" AS cc FROM logins_1h WHERE usr IN (?) AND ok + web > 0 AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < fromUnixTimestamp64Milli(?, 'UTC')) GROUP BY kind, usr",
		tz, tz, tz, users, from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("giriş alışkanlığı: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, usr string
		var h LoginHabit
		var hours []uint64
		if err := rows.Scan(&kind, &usr, &h.Days, &h.First, &h.Countries, &hours); err != nil {
			return nil, fmt.Errorf("giriş alışkanlığı tarama: %w", err)
		}
		copy(h.Hours[:], hours)
		h.First = h.First.UTC()
		out[kind+"|"+usr] = h
	}
	return out, rows.Err()
}

// Account dönemde en az bir başarılı girişi olan hesaptır.
type Account struct {
	User                     string
	Kinds, Devids, Countries []string
	OK, Days, Srcs           uint64
	Fail, FailSrcs           uint64
	Last                     time.Time
	LastSrc, LastCC          string
}

// Accounts hesapları son girişe göre yeniden eskiye verir.
func (r *Reader) Accounts(ctx context.Context, from, now time.Time, devids []string) ([]Account, error) {
	w, args := "hour >= toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')) AND hour <= fromUnixTimestamp64Milli(?, 'UTC')", []any{from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, devids)
	}
	rows, err := r.conn.Query(ctx, "SELECT usr, groupUniqArrayIf(2)(toString(kind), good), groupUniqArrayIf(50)(toString(devid), good), arraySort(groupUniqArrayIf(60)(cc, good AND cc != '')), "+loginCount+", uniqExactIf(toDate(hour), good), uniqExactIf(src, good), "+
		"sum(fail), uniqExactIf(src, fail > 0), max(last_ok) AS l, argMax("+ipText("src")+", last_ok), argMax(cc, last_ok) FROM (SELECT *, ok + web > 0 AS good, "+loginCountry()+" AS cc FROM logins_1h WHERE "+w+") GROUP BY usr HAVING countIf(good) > 0 ORDER BY l DESC, usr LIMIT 5000", args...)
	if err != nil {
		return nil, fmt.Errorf("hesaplar: %w", err)
	}
	defer rows.Close()
	var out []Account
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.User, &a.Kinds, &a.Devids, &a.Countries, &a.OK, &a.Days, &a.Srcs, &a.Fail, &a.FailSrcs, &a.Last, &a.LastSrc, &a.LastCC); err != nil {
			return nil, fmt.Errorf("hesap tarama: %w", err)
		}
		slices.Sort(a.Kinds)
		slices.Sort(a.Devids)
		if a.Last = a.Last.UTC(); a.LastSrc == "::" {
			a.LastSrc = ""
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountLogins tek hesabın saatlik girişleridir, yeniden eskiye; başarısızlar dahil.
func (r *Reader) AccountLogins(ctx context.Context, user string, from, now time.Time, devids []string, limit int) ([]Login, error) {
	w, args := "usr = ? AND hour >= toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')) AND hour <= fromUnixTimestamp64Milli(?, 'UTC')", []any{user, from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, devids)
	}
	return r.loginRows(ctx, fmt.Sprintf(loginCols, ipText("src"), loginCountry())+w+" GROUP BY hour, devid, kind, usr, src ORDER BY hour DESC, greatest(lo, max(last_fail)) DESC LIMIT ?", append(args, limit)...)
}
