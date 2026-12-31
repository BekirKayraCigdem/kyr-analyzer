package store

import (
	"net/netip"
	"reflect"
	"testing"
	"time"
)

func TestPostureHistory(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewPostureStore(conn)
	now := time.Now().UTC()
	day := func(n int) string { return now.AddDate(0, 0, -n).Format(time.DateOnly) }
	for i, l := range [][]PostureDay{
		{{day(2), "", 70}, {day(1), "", 80}, {day(1), "FG1", 50}, {day(40), "", 10}},
		{{day(1), "", 85}, {day(0), "", 0}, {day(0), "FG1", 100}}, // aynı günün son hesabı geçerli
		nil,
	} {
		if err := s.Put(ctx, l, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	for dev, want := range map[string][]PostureDay{
		"":    {{day(2), "", 70}, {day(1), "", 85}, {day(0), "", 0}},
		"FG1": {{day(1), "FG1", 50}, {day(0), "FG1", 100}},
		"yok": nil,
	} {
		if got, err := s.History(ctx, dev, day(30)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %+v, %v; beklenen %+v", dev, got, err, want)
		}
	}
	if err := NewDeviceAdmin(conn).Purge(ctx, "FG1", netip.Addr{}); err != nil {
		t.Fatal(err)
	}
}
