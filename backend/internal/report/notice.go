package report

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/store"
)

// oneLine loglardan gelen adlardaki satır sonlarını ve denetim karakterlerini atar.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// notice mesajın ad çözücüsüdür; cihaz adları okunamazsa kimlikler yazılır.
func (s *Service) notice(ctx context.Context) *Data {
	d := &Data{Now: s.Now(), Loc: s.Loc, host: s.Extra.Host, names: map[string]string{}}
	devs, err := s.Src.Devices(ctx, s.Now())
	if err != nil {
		s.Log.Warn("bildirim için cihaz adları okunamadı", "err", err)
	}
	for _, v := range devs {
		d.names[v.Devid] = first(v.Devname, v.Devid)
	}
	return d
}

// some en çok n öğeyi virgülle yazar, kalanların sayısını ekler.
func some(list []string, n int, text func(string) string) string {
	out := make([]string, 0, n)
	for i, v := range list {
		if i == n {
			return strings.Join(out, ", ") + fmt.Sprintf(" +%d", len(list)-n)
		}
		out = append(out, oneLine(text(v)))
	}
	return strings.Join(out, ", ")
}

func (s *Service) stamp(l lang, t time.Time) string { return l.date(t.In(s.Loc)) }

// IncidentNotice olay bildiriminin başlığını ve ayrıntısını yazar.
func (s *Service) IncidentNotice(ctx context.Context, x store.Incident, lng string) (title, body string) {
	d, l := s.notice(ctx), langOf(lng)
	title = fmt.Sprintf("#%d · %s · %s", x.Number, l.t("sev."+x.Severity), l.t("inc.t."+incident.Type(x.Kinds)))
	device := func(v string) string { return first(d.names[v], v) }
	var rows []string
	row := func(label, v string) {
		if v != "" {
			rows = append(rows, l.t(label)+": "+v)
		}
	}
	if x.Subject != "" {
		row("inc.subject", oneLine(d.key(x.Subject)))
	}
	row("inc.findings", some(x.Kinds, 5, func(k string) string { return l.t("k." + k) }))
	row("inc.victims", some(x.Victims, 5, d.key))
	row("inc.devices", some(x.Devids, 5, device))
	row("inc.first", s.stamp(l, x.FirstSeen))
	return title, strings.Join(rows, "\n")
}

// AnomalyNotice tek bulgunun bildirimini yazar.
func (s *Service) AnomalyNotice(ctx context.Context, a store.Anomaly, lng string) (title, detail string) {
	d, l := s.notice(ctx), langOf(lng)
	dev := oneLine(first(d.names[a.Devid], a.Devid))
	on := dev
	if a.Entity != "" {
		on = oneLine(d.named(l.entity(a.Kind, a.Entity)))
	}
	return l.t("k."+a.Kind) + ": " + on, fmt.Sprintf("%s: %s\n%s: %s\n%s: %s\n%s: %s", l.t("col.sev"), l.t("sev."+a.Severity), l.t("col.obs"), l.observed(a.Kind, a.Observed, a.Expected),
		l.t("col.device"), first(dev, "–"), l.t("inc.first"), s.stamp(l, a.FirstSeen))
}
