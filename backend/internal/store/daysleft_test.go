package store

import "testing"

func TestComputeDaysLeft(t *testing.T) {
	const gb = 1e9
	cases := []struct {
		name                    string
		cap, used, free, growth uint64
		want                    float64
	}{
		{"büyüme yok", 100, 10, 50, 0, -1},
		{"sınır yok yalnız boş disk", 0, 10, 50, 5, 10},
		{"sınır boş diskten sıkı", 30, 10, 50, 5, 4},
		{"boş disk sınırdan sıkı", 100, 10, 20, 5, 4},
		{"sınır aşılmış", 10, 15, 50, 5, 0},
		{"sınır = kullanılan", 10, 10, 50, 5, 0},
	}
	for _, c := range cases {
		if got := ComputeDaysLeft(c.cap, c.used, c.free, c.growth); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	_ = gb
}
