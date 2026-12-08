package main

import "testing"

func TestHealthTarget(t *testing.T) {
	cases := []struct {
		tcp, rel, want string
		ok             bool
	}{
		{":5514", ":5601", "127.0.0.1:5514", true},
		{"", ":5601", "127.0.0.1:5601", true},
		{"0.0.0.0:6000", "", "127.0.0.1:6000", true},
		{"", "", "", false},
		{"bozuk", "", "", false},
	}
	for _, c := range cases {
		got, ok := healthTarget(c.tcp, c.rel)
		if got != c.want || ok != c.ok {
			t.Errorf("healthTarget(%q,%q)=%q,%v", c.tcp, c.rel, got, ok)
		}
	}
}
