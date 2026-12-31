package anomaly

import (
	"context"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestUploadFindings(t *testing.T) {
	const MB = uint64(1 << 20)
	l := LimitsFor("medium")
	up := func(ip, org, ch string, mb, days, others uint64) store.NewUpload {
		return store.NewUpload{Devid: "FG1", IP: ip, Dst: "82.1.1.1", Org: org, Channel: ch, Bytes: mb * MB, Days: days, Others: others, Users: []string{"ali"}}
	}
	src := &fakeSrc{newUps: []store.NewUpload{
		up("10.0.0.1", "Tek", "web", 600, 20, 0), // ağda kimsenin kullanmadığı kurum, büyük
		up("10.0.0.1", "Başka", "web", 200, 20, 0),
		up("10.0.0.2", "Yaygın", "web", 600, 20, 9),     // herkesin kullandığı kurum
		up("10.0.0.3", "Yaygın", "storage", 200, 20, 9), // yaygın ama bulut depolama
		up("10.0.0.4", "Tek", "web", 600, 1, 0),         // yeni gelmiş cihaz
		up("10.0.0.5", "Yedek", "web", 600, 20, 0),      // istisna
	}, slowUps: []store.SlowUpload{
		{Devid: "FG1", IP: "10.0.0.1", Bytes: 900 * MB, PastPeak: 100 * MB, Days: 20, TopHour: 90 * MB},
		{Devid: "FG1", IP: "10.0.0.2", Bytes: 900 * MB, PastPeak: 100 * MB, Days: 20, TopHour: 800 * MB}, // tek saatte: upload_spike
		{Devid: "FG1", IP: "10.0.0.3", Bytes: 900 * MB, PastPeak: 600 * MB, Days: 20, TopHour: 90 * MB},
		{Devid: "FG1", IP: "10.0.0.4", Bytes: 900 * MB, Days: 2, TopHour: 90 * MB},
		{Devid: "FG1", IP: "10.0.0.5", Bytes: 9000 * MB, PastPeak: 100 * MB, Days: 20, TopHour: 900 * MB},
	}}
	l.skip = func(_, _, v string) bool { return v == "Yedek" }
	got, err := newUploads(context.Background(), src, time.Now(), l)
	if err != nil || len(got) != 2 {
		t.Fatalf("yeni hedefler = %+v %v", got, err)
	}
	if f := got[0]; f.Entity != "10.0.0.1" || f.Severity != High || f.Details["targets"] != 2 || f.Details["org"] != "Tek" || f.Details["users"] != "ali" {
		t.Errorf("ilk = %+v", f)
	}
	if f := got[1]; f.Entity != "10.0.0.3" || f.Severity != Medium {
		t.Errorf("ikinci = %+v", f)
	}
	slow, err := slowUploads(context.Background(), src, time.Now(), l)
	if err != nil || len(slow) != 2 || slow[0].Entity != "10.0.0.1" || slow[0].Severity != Medium || slow[1].Entity != "10.0.0.5" || slow[1].Severity != High {
		t.Errorf("yavaş = %+v %v", slow, err)
	}
}
