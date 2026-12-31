package anomaly

import (
	"context"
	"strings"
	"time"
)

// Dışarıya veri gönderimi bulguları; konu gönderen cihazın adresidir.
const (
	NewUploadDest = "new_upload_dest"
	SlowUpload    = "slow_upload"
)

const (
	uploadHostDays = 3 // yeni kurum demek için cihazın en az bu kadar gün gönderim geçmişi olmalı
	uploadShared   = 5 // bu kadar başka cihazın veri gönderdiği kurum ağda olağandır
	slowDays       = 7
	slowRatio      = 3
)

// riskyChannel veriyi dışarıda bırakmaya elverişli yollardır; kurum ağda yaygın olsa da bildirilir.
var riskyChannel = map[string]bool{"storage": true, "transfer": true, "p2p": true, "tunnel": true, "remote": true}

func newUploads(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	start := now.Add(-window)
	list, err := src.NewUploads(ctx, start.Add(-firstSeen), start, now, l.UploadMin)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	var out []Finding
	for _, u := range list { // en çok gönderilen önce gelir
		risky := riskyChannel[u.Channel]
		if u.Days < uploadHostDays || u.Others >= uploadShared && !risky {
			continue
		}
		if l.skip != nil && (l.skip(NewUploadDest, u.Devid, u.Dst) || u.Org != "" && l.skip(NewUploadDest, u.Devid, u.Org)) {
			continue
		}
		k := u.Devid + "|" + u.IP
		if i, ok := at[k]; ok {
			out[i].Details["targets"] = out[i].Details["targets"].(int) + 1
			continue
		}
		sev := Medium
		if u.Others == 0 && u.Bytes >= 5*l.UploadMin || risky && u.Bytes >= 10*l.UploadMin {
			sev = High
		}
		d := map[string]any{"peer": u.Dst, "org": u.Org, "channel": u.Channel, "app": u.App, "targets": 1, "others": u.Others}
		if len(u.Users) > 0 {
			d["users"] = strings.Join(u.Users, ", ")
		}
		at[k] = len(out)
		out = append(out, Finding{Kind: NewUploadDest, Devid: u.Devid, Entity: u.IP, Severity: sev, Score: float64(u.Bytes >> 20), Observed: float64(u.Bytes), Details: d})
	}
	return out, nil
}

// slowUploads saatlik sıçrama yapmadan güne yayılan gönderimi bulur; tek saatte toplanan gönderim upload_spike'ın işidir.
func slowUploads(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	list, err := src.SlowUploads(ctx, now.Add(-time.Second), 5*l.UploadMin)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, u := range list {
		ratio := float64(u.Bytes) / float64(max(u.PastPeak, 1<<20))
		if u.Days < slowDays || ratio < slowRatio || 2*u.TopHour > u.Bytes {
			continue
		}
		sev := Medium
		if ratio >= 10 && u.Bytes >= 25*l.UploadMin {
			sev = High
		}
		out = append(out, Finding{Kind: SlowUpload, Devid: u.Devid, Entity: u.IP, Severity: sev, Score: round2(ratio), Observed: float64(u.Bytes), Expected: float64(u.PastPeak),
			Details: map[string]any{"ratio": round2(ratio)}})
	}
	return out, nil
}
