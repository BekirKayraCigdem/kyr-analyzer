package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/query"
)

const accountLoginRows = 200

type accountJSON struct {
	User      string        `json:"user"`
	Name      string        `json:"name"` // AD'deki adı
	Kinds     []string      `json:"kinds"`
	Devids    []string      `json:"devids"`
	Countries []string      `json:"countries"`
	OK        uint64        `json:"ok"`
	Days      uint64        `json:"days"`
	Srcs      uint64        `json:"srcs"`
	Fail      uint64        `json:"fail"`
	FailSrcs  uint64        `json:"fail_srcs"`
	Last      int64         `json:"last"`
	LastSrc   string        `json:"last_src"`
	LastCC    string        `json:"last_cc"`
	Score     int           `json:"score"`
	Anomalies []anomalyJSON `json:"anomalies"`
}

// accountPeriod days ve devid süzgecini okur.
func (s *server) accountPeriod(r *http.Request) (days int, from, now time.Time, err error) {
	days, now = 30, s.Now()
	if x := r.URL.Query().Get("days"); x != "" {
		if days, err = strconv.Atoi(x); err != nil || !slices.Contains(exposedPeriods, days) {
			return 0, from, now, &query.Error{Msg: "days must be 7, 30 or 90"}
		}
	}
	return days, now.Add(-time.Duration(days) * day), now, nil
}

// accounts dönemde girişi olan hesapları risk puanlarıyla verir; en riskli önce, sonra son giriş.
func (s *server) accounts(w http.ResponseWriter, r *http.Request) {
	days, from, now, err := s.accountPeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	devids := r.URL.Query()["devid"]
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.Accounts(ctx, from, now, devids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found, err := s.Store.Anomalies(ctx, from, now, devids, anomalyLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	fails := make(map[string]uint64, len(list))
	for _, a := range list {
		fails[a.User] = a.Fail
	}
	risk := anomaly.Accounts(found, fails)
	out := make([]accountJSON, 0, len(list))
	for _, a := range list {
		k := risk[a.User]
		j := accountJSON{User: a.User, Kinds: orEmpty(a.Kinds), Devids: orEmpty(a.Devids), Countries: orEmpty(a.Countries), OK: a.OK, Days: a.Days, Srcs: a.Srcs, Fail: a.Fail, FailSrcs: a.FailSrcs,
			Last: ms(a.Last), LastSrc: a.LastSrc, LastCC: a.LastCC, Score: k.Score, Anomalies: []anomalyJSON{}}
		for _, x := range k.Anomalies {
			j.Anomalies = append(j.Anomalies, toAnomaly(x))
		}
		if d, ok := s.Directory.User(a.User); ok {
			j.Name = d.Name
		}
		out = append(out, j)
	}
	slices.SortStableFunc(out, func(a, b accountJSON) int { return b.Score - a.Score })
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "accounts": out}})
}

type loginJSON struct {
	Devid string `json:"devid"`
	Kind  string `json:"kind"`
	Src   string `json:"src"`
	CC    string `json:"cc"`
	OK    uint64 `json:"ok"`
	Fail  uint64 `json:"fail"`
	At    int64  `json:"at"` // ilk başarılı giriş; yoksa saatin başı
}

// accountLogins tek hesabın son girişlerini ve yerel saate göre dağılımını verir.
func (s *server) accountLogins(w http.ResponseWriter, r *http.Request) {
	_, from, now, err := s.accountPeriod(r)
	user := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("user")))
	if err == nil && (user == "" || utf8.RuneCountInString(user) > 256) {
		err = &query.Error{Msg: "user is required"}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.AccountLogins(ctx, user, from, now, r.URL.Query()["devid"], accountLoginRows)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	habits, err := s.Store.LoginHabits(ctx, []string{user}, from, now, s.TZ)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rows := make([]loginJSON, 0, len(list))
	for _, x := range list {
		at := x.Hour
		if !x.First.IsZero() {
			at = x.First
		}
		rows = append(rows, loginJSON{x.Devid, x.Kind, x.Src, x.CC, x.OK, x.Fail, ms(at)})
	}
	var hours [24]uint64
	for _, k := range []string{"vpn", "admin"} {
		for i, n := range habits[k+"|"+user].Hours {
			hours[i] += n
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"logins": rows, "hours": hours, "limit": accountLoginRows}})
}
