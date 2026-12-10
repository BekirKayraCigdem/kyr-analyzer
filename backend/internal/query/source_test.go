package query

import (
	"testing"
	"time"
)

func rng(from, to time.Time) Filter { return Filter{From: from, To: to} }

func TestSourceString(t *testing.T) {
	if Raw.String() != "raw" || Minute.String() != "1m" || Hour.String() != "1h" || Day.String() != "1d" {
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

func TestChooseTopIP(t *testing.T) {
	typed := rng(now.Add(-3*24*time.Hour), now)
	typed.Types = []string{"traffic"}
	q := rng(now.Add(-10*24*time.Hour), now)
	q.Q = "x"
	cases := []struct {
		name string
		f    Filter
		want Source
	}{
		{"1h", rng(now.Add(-time.Hour), now), Raw},
		{"2h", rng(now.Add(-2*time.Hour), now), Raw},
		{"3h", rng(now.Add(-3*time.Hour), now), Hour},
		{"3d", rng(now.Add(-3*24*time.Hour), now), Hour},
		{"7d", rng(now.Add(-7*24*time.Hour), now), Hour},
		{"10d", rng(now.Add(-10*24*time.Hour), now), Day},
		{"30d", rng(now.Add(-30*24*time.Hour), now), Day},
		{"3d+type", typed, Raw},
		{"10d+q", q, Raw},
	}
	for _, c := range cases {
		if got := ChooseTopIP(c.f, now); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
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
	if g := Snap(f, Day); !g.From.Equal(d(0, 0, 0)) || !g.To.Equal(d(24, 0, 0)) {
		t.Errorf("day: %v %v", g.From, g.To)
	}
	multi := rng(time.Date(2026, 11, 29, 13, 0, 0, 0, time.UTC), d(0, 0, 0))
	if g := Snap(multi, Day); !g.From.Equal(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)) || !g.To.Equal(d(0, 0, 0)) {
		t.Errorf("day multi: %v %v", g.From, g.To)
	}
	exact := rng(d(10, 0, 0), d(11, 0, 0))
	if g := Snap(exact, Hour); !g.From.Equal(exact.From) || !g.To.Equal(exact.To) {
		t.Errorf("exact: %v %v", g.From, g.To)
	}
}
