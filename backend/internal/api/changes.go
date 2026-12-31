package api

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	changePage   = 100
	changeMax    = 1000
	changeHidden = "***"
)

type changeJSON struct {
	ID       string              `json:"id"`
	At       int64               `json:"at"`
	Devid    string              `json:"devid"`
	VD       string              `json:"vd"`
	User     string              `json:"user"`
	Via      string              `json:"via"`
	Src      string              `json:"src"`
	Action   string              `json:"action"`
	Category string              `json:"category"`
	Path     string              `json:"path"`
	Obj      string              `json:"obj"`
	Fields   []store.AuditChange `json:"fields"`
}

var (
	reSecretName = regexp.MustCompile(`(?i)pass|secret|psk|phash|token|community|private|(^|-)key($|-)`)
	reSecretXML  = regexp.MustCompile(`(?i)(<[^<>/]*(?:pass|secret|psk|phash|token|community|private|-key|key-)[^<>]*>)[^<]*`)
	reSecretWord = regexp.MustCompile(`(?i)\b([\w-]*(?:password|passwd|secret|psk|phash|private-key|auth-key|token|community)[\w-]*)[ =:]+[^\s;<>]+`)
)

// configFields FortiGate'in "alan[eski->yeni]alan2[değer]" metnini alanlara ayırır. Anlaşılmayan kısım
// adsız bir alan olarak kalır, atılmaz.
func configFields(attr string) []store.AuditChange {
	out := []store.AuditChange{}
	for attr = strings.TrimSpace(attr); attr != ""; attr = strings.TrimSpace(attr) {
		i := strings.IndexByte(attr, '[')
		if i <= 0 {
			break
		}
		depth, end := 0, -1
		for j := i; j < len(attr) && end < 0; j++ {
			switch attr[j] {
			case '[':
				depth++
			case ']':
				if depth--; depth == 0 {
					end = j
				}
			}
		}
		if end < 0 {
			break // cihazın kestiği uzun metin
		}
		c := store.AuditChange{Key: strings.Trim(attr[:i], " ,;")}
		if old, new, ok := strings.Cut(attr[i+1:end], "->"); ok {
			c.Old, c.New = old, new
		} else {
			c.New = attr[i+1 : end]
		}
		if reSecretName.MatchString(c.Key) {
			c.Old, c.New = "", changeHidden
		}
		out = append(out, c)
		attr = attr[end+1:]
	}
	if attr != "" {
		if name, _, _ := strings.Cut(attr, "["); reSecretName.MatchString(name) {
			attr = name + "[" + changeHidden
		}
		out = append(out, store.AuditChange{New: attr})
	}
	return out
}

// maskDetail Palo Alto'nun önceki/sonraki metnindeki parola ve anahtarları gizler.
func maskDetail(s string) string {
	return reSecretWord.ReplaceAllString(reSecretXML.ReplaceAllString(s, "${1}"+changeHidden), "${1} "+changeHidden)
}

func toChange(x store.ConfigChange) changeJSON {
	j := changeJSON{ID: strconv.FormatInt(ms(x.At), 10) + "-" + strconv.FormatUint(x.Hash, 10), At: ms(x.At), Devid: x.Devid, VD: x.VD, User: x.User, Via: x.Via, Src: x.Src,
		Action: strings.ToLower(x.Action), Category: x.Category, Path: x.Path, Obj: x.Obj, Fields: configFields(x.Attr)}
	if x.Old != "" || x.New != "" {
		j.Fields = append(j.Fields, store.AuditChange{Old: maskDetail(x.Old), New: maskDetail(x.New)})
	}
	return j
}

// changes güvenlik duvarında yapılan ayar değişikliklerini yeniden eskiye verir.
func (s *server) changes(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	f, err := query.Parse(v, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	limit := changePage
	if x := v.Get("limit"); x != "" {
		if limit, err = strconv.Atoi(x); err != nil {
			limit = 0
		}
	}
	q := store.ChangeQuery{F: f, User: v.Get("user"), Category: v.Get("category"), Action: v.Get("action"), Path: v.Get("path"), Obj: v.Get("obj"), Search: f.Q, Limit: limit + 1}
	bad := limit < 1 || limit > changeMax || q.Category != "" && !slices.Contains(store.ChangeCategories, q.Category)
	for _, x := range []string{q.User, q.Action, q.Path, q.Obj} {
		bad = bad || utf8.RuneCountInString(x) > 512
	}
	if c := v.Get("before"); c != "" {
		at, h, _ := strings.Cut(c, "-")
		n, err1 := strconv.ParseInt(at, 10, 64)
		hash, err2 := strconv.ParseUint(h, 10, 64)
		bad = bad || err1 != nil || err2 != nil
		q.Before, q.Hash = time.UnixMilli(n), hash
	}
	if bad {
		s.fail(w, r, &query.Error{Msg: "invalid change filter"})
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.ConfigHistory(ctx, q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	next := len(list) > limit
	list = list[:min(len(list), limit)]
	rows := make([]changeJSON, 0, len(list))
	for _, x := range list {
		rows = append(rows, toChange(x))
	}
	data := map[string]any{"rows": rows, "next": ""}
	if next {
		data["next"] = rows[len(rows)-1].ID
	}
	if q.Before.IsZero() {
		t, err := s.Store.ConfigTotals(ctx, q)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data["totals"] = map[string]uint64{"count": t.Count, "users": t.Users, "policy": t.Policy, "deleted": t.Deleted}
		data["users"] = orEmpty(t.Names)
	}
	writeJSON(w, http.StatusOK, envelope{Data: data})
}
