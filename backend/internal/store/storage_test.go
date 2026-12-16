package store

import (
	"testing"
	"time"
)

func TestWindowDays(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	day := func(d int, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.UTC) }
	for name, c := range map[string]struct {
		oldest time.Time
		want   int
	}{
		"no data":            {time.Time{}, 0},
		"today only":         {day(16, 1), 0},
		"yesterday partial":  {day(15, 14), 0},
		"two days ago":       {day(14, 5), 1},
		"five days ago":      {day(11, 0), 4},
		"older than window":  {day(1, 0), 7},
		"exactly 7 days ago": {day(9, 3), 6},
	} {
		if got := windowDays(now, c.oldest); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}
