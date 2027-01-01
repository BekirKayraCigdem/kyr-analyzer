package report

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// IncidentDoc olay belgesinin içeriğidir.
type IncidentDoc struct {
	Incident  store.Incident
	Type      string
	Anomalies []store.Anomaly
	Attacks   []store.Attack
}

// Incident tek olayın PDF belgesini üretir; aynı anda çok fazla belge üretiliyorsa ErrBusy döner.
func (s *Service) Incident(ctx context.Context, doc IncidentDoc, lng, user string) ([]byte, error) {
	release, err := s.acquire(ctx, false)
	if err != nil {
		return nil, err
	}
	defer release()
	devs, err := s.Src.Devices(ctx, s.Now())
	if err != nil {
		return nil, err
	}
	x := doc.Incident
	l := langOf(lng)
	d := &Data{User: user, Now: s.Now(), Loc: s.Loc, host: s.Extra.Host, names: map[string]string{}}
	d.Spec.Lang, d.Spec.Title = lng, fmt.Sprintf("%s #%d", l.t("inc"), x.Number)
	d.Spec.Filter = query.Filter{From: x.FirstSeen, To: x.LastSeen}
	for _, v := range devs {
		d.names[v.Devid] = first(v.Devname, v.Devid)
	}
	p := newPDF(d)
	p.plain = true
	p.SetHeaderFunc(p.header)
	p.SetFooterFunc(p.footer)
	p.newPage()
	p.incident(doc)
	var b bytes.Buffer
	if err := p.Output(&b); err != nil {
		return nil, fmt.Errorf("pdf: %w", err)
	}
	return b.Bytes(), nil
}

// key "user:ali" bağını okunur yazar, adrese bilinen bilgisayar adını ekler.
func (d *Data) key(k string) string {
	if u, ok := strings.CutPrefix(k, "user:"); ok {
		return u
	}
	return d.named(k)
}

func (p *pdf) incident(doc IncidentDoc) {
	d, l, x := p.d, p.l, doc.Incident
	at := func(t time.Time) string { return t.In(d.Loc).Format("02.01.2006 15:04") }

	p.font("B", 19, ink)
	p.text(margin, p.y+2, p.fit(l.t("inc.t."+doc.Type), bodyW), "L")
	p.font("", 10, muted)
	p.text(margin, p.y+9, fmt.Sprintf("%s #%d · %s", l.t("inc"), x.Number, p.fit(d.key(x.Subject), 120)), "L")
	p.y += 22

	state := x.Status
	if x.Status == "closed" {
		state += ":" + x.Resolution
	}
	list := func(keys []string) string {
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = d.key(k)
		}
		return strings.Join(out, ", ")
	}
	var devs []string
	for _, id := range x.Devids {
		devs = append(devs, first(d.names[id], id))
	}
	info := [][2]string{{l.t("col.sev"), l.t("sev." + x.Severity)}, {l.t("inc.state"), l.t("inc." + state)}, {l.t("inc.assignee"), first(x.Assignee, "–")},
		{l.t("inc.first"), at(x.FirstSeen)}, {l.t("inc.last"), at(x.LastSeen)}, {l.t("inc.devices"), first(strings.Join(devs, ", "), "–")},
		{l.t("inc.actors"), first(list(x.Actors), "–")}}
	if len(x.Victims) > 0 {
		info = append(info, [2]string{l.t("inc.victims"), list(x.Victims)})
	}
	p.section(l.t("inc.info"), l.t("inc.info.sub"), 60)
	for i, kv := range info {
		p.font("", 9, ink)
		rows := p.wrap(kv[1], bodyW-62, 4)
		h := 3 + 4.6*float64(max(len(rows), 1))
		p.need(h)
		p.font("S", 8.5, muted)
		p.text(margin+2, p.y+4.6, kv[0], "L")
		c := ink
		if i == 0 {
			c = sevColor[x.Severity]
		}
		for j, r := range rows {
			p.font(map[bool]string{true: "S"}[i == 0], 9, c)
			p.text(margin+58, p.y+4.6+4.6*float64(j), r, "L")
		}
		p.stroke(line)
		p.SetLineWidth(0.1)
		p.Line(margin, p.y+h, pageW-margin, p.y+h)
		p.y += h
	}
	p.y += 14

	p.section(l.t("inc.findings"), l.t("inc.findings.sub"), 30)
	p.table([]column{{l.t("col.sev"), 20}, {l.t("col.finding"), 72}, {l.t("col.device"), 28}, {l.t("inc.first"), 29}, {l.t("inc.last"), 29}}, len(doc.Anomalies), 7, func(i, c int) (string, rgb, bool) {
		a := doc.Anomalies[i]
		switch c {
		case 0:
			return l.t("sev." + a.Severity), sevColor[a.Severity], true
		case 1:
			return l.t("k."+a.Kind) + " · " + d.named(l.entity(a.Kind, a.Entity)), ink, false
		case 2:
			return first(d.names[a.Devid], a.Devid), muted, false
		case 3:
			return at(a.FirstSeen), muted, false
		}
		return at(a.LastSeen), muted, false
	})
	p.y += 14

	if len(doc.Attacks) == 0 {
		p.section(l.t("inc.attacks"), l.t("inc.attacks.sub"), 14)
		p.note(l.t("inc.attacks.none"))
	} else {
		p.section(l.t("inc.attacks"), l.t("inc.attacks.sub"), 30)
		p.table([]column{{l.t("col.sev"), 20}, {l.t("col.sig"), 54}, {l.t("col.src"), 27}, {l.t("col.dst"), 27}, {l.t("col.count"), 13}, {l.t("col.passed"), 13}, {l.t("col.last"), 24}}, len(doc.Attacks), 7, func(i, c int) (string, rgb, bool) {
			a := doc.Attacks[i]
			switch c {
			case 0:
				if s, ok := sevColor[a.Severity]; ok {
					return l.t("sev." + a.Severity), s, true
				}
				return a.Severity, muted, false
			case 1:
				return first(a.Signature, "–"), ink, false
			case 2:
				return a.Src, ink, false
			case 3:
				return a.Dst, ink, false
			case 4:
				return l.num(float64(a.Events)), ink, false
			case 5:
				if a.Passed > 0 {
					return l.num(float64(a.Passed)), red, false
				}
				return "0", muted, false
			}
			return a.Last.In(d.Loc).Format("02.01 15:04"), muted, false
		})
		p.y += 14
	}

	p.section(l.t("inc.history"), l.t("inc.history.sub"), 16)
	for _, h := range x.History {
		p.font("", 9, ink)
		rows := p.wrap(l.step(h), bodyW-40, 20)
		height := 8 + 4.6*float64(len(rows))
		p.need(height)
		p.font("", 8, muted)
		p.text(margin+2, p.y+4.6, at(time.UnixMilli(h.At)), "L")
		p.font("S", 8.5, muted)
		p.text(margin+38, p.y+4.6, p.fit(first(h.By, l.t("inc.system")), 100), "L")
		p.font("", 9, ink)
		for j, r := range rows {
			p.text(margin+38, p.y+9.4+4.6*float64(j), r, "L")
		}
		p.stroke(line)
		p.SetLineWidth(0.1)
		p.Line(margin, p.y+height, pageW-margin, p.y+height)
		p.y += height
	}
}

// step işlem geçmişi satırını okunur yazar.
func (l lang) step(h store.IncidentStep) string {
	switch h.Kind {
	case "created", "reopened":
		return l.t("inc." + h.Kind)
	case "status":
		return l.t("inc." + h.Text)
	case "assign":
		if h.Text == "" {
			return l.t("inc.unassigned")
		}
		return l.t("inc.assigned", h.Text)
	}
	return h.Text
}
