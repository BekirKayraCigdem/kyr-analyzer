package query

import (
	"testing"
	"time"
)

func rng(from, to time.Time) Filter { return Filter{From: from, To: to} }

func TestSourceString(t *testing.T) {
	if Raw.String() != "raw" || Minute.String() != "1m" || Hour.String() != "1h" {
		t.Fatal("String")
	}
}

func TestChooseSeries(t *testing.T) {
	q := rng(now.Add(-24*time.Hour), now)
	q.Q = "x"
	cases := []struct {
		name string
		f    Filter
		want Source
	}{
		{"30m", rng(now.Add(-30*time.Minute), now), Raw},
		{"24h", rng(now.Add(-24*time.Hour), now), Minute},
		{"8d", rng(now.Add(-8*24*time.Hour), now), Hour},
		{"old 2d", rng(now.Add(-100*24*time.Hour), now.Add(-98*24*time.Hour)), Hour},
		{"24h+q", q, Raw},
	}
	for _, c := range cases {
		if got := ChooseSeries(c.f, now); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestChooseTop(t *testing.T) {
	day := rng(now.Add(-24*time.Hour), now)
	typed := day
	typed.Types = []string{"traffic"}
	if got := ChooseTop(rng(now.Add(-time.Hour), now), now, true); got != Raw {
		t.Errorf("1h: %v", got)
	}
	if got := ChooseTop(day, now, true); got != Hour {
		t.Errorf("24h: %v", got)
	}
	if got := ChooseTop(typed, now, false); got != Raw {
		t.Errorf("type, !hasType: %v", got)
	}
	if got := ChooseTop(typed, now, true); got != Hour {
		t.Errorf("type, hasType: %v", got)
	}
}

func TestStep(t *testing.T) {
	cases := []struct {
		f    Filter
		src  Source
		want time.Duration
	}{
		{rng(now.Add(-time.Hour), now), Raw, 10 * time.Second},
		{rng(now.Add(-24*time.Hour), now), Minute, 5 * time.Minute},
		{rng(now.Add(-30*24*time.Hour), now), Hour, 6 * time.Hour},
		{rng(now.Add(-time.Hour), now), Minute, time.Minute},
		{rng(now.Add(-time.Hour), now), Hour, time.Hour},
		{rng(now.Add(-731*24*time.Hour), now), Hour, 24 * time.Hour},
	}
	for i, c := range cases {
		if got := Step(c.f, c.src); got != c.want {
			t.Errorf("case %d: got %v want %v", i, got, c.want)
		}
	}
}

func TestSnap(t *testing.T) {
	d := func(h, m, s int) time.Time { return time.Date(2026, 12, 9, h, m, s, 0, time.UTC) }
	f := rng(d(10, 17, 30), d(11, 2, 10))
	if g := Snap(f, Hour); !g.From.Equal(d(10, 0, 0)) || !g.To.Equal(d(12, 0, 0)) {
		t.Errorf("hour: %v %v", g.From, g.To)
	}
	if g := Snap(f, Minute); !g.From.Equal(d(10, 17, 0)) || !g.To.Equal(d(11, 3, 0)) {
		t.Errorf("minute: %v %v", g.From, g.To)
	}
	if g := Snap(f, Raw); !g.From.Equal(f.From) || !g.To.Equal(f.To) {
		t.Errorf("raw: %v %v", g.From, g.To)
	}
	exact := rng(d(10, 0, 0), d(11, 0, 0))
	if g := Snap(exact, Hour); !g.From.Equal(exact.From) || !g.To.Equal(exact.To) {
		t.Errorf("exact: %v %v", g.From, g.To)
	}
}
