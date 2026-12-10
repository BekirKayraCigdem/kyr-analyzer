package main

import (
	"context"
	"testing"

	"kyr-analyzer/backend/internal/ingest"
	"kyr-analyzer/backend/internal/retention"
	"kyr-analyzer/backend/internal/settings"
)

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

func TestIngestHooks(t *testing.T) {
	pipe := ingest.NewPipeline(ingest.PipelineConfig{}, nil, nil, nil)
	hooks := ingestHooks(pipe)
	ctx := context.Background()
	for _, h := range hooks {
		if !h.Local {
			t.Fatalf("%s Local olmalı", h.Key)
		}
		if err := h.Apply(ctx, "yanlış tip"); err == nil {
			t.Fatalf("%s: tip hatası bekleniyordu", h.Key)
		}
	}
	if err := hooks[0].Apply(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := hooks[1].Apply(ctx, []settings.Rule{{Type: "traffic"}}); err != nil {
		t.Fatal(err)
	}
	if err := hooks[2].Apply(ctx, "registered"); err != nil {
		t.Fatal(err)
	}
	if err := hooks[2].Apply(ctx, "başka"); err == nil {
		t.Fatal("geçersiz mod reddedilmeli")
	}
	o := pipe.Options()
	if o.StoreRaw || len(o.Rules) != 1 || o.Rules[0].Type != "traffic" {
		t.Fatalf("seçenekler: %+v", o)
	}
}

type usedDB struct{ retention.DB }

func (usedDB) UsedBytes(context.Context) (uint64, error) { return 100, nil }

func TestDiskUsageIncludesSpool(t *testing.T) {
	f := diskUsage(usedDB{}, func(context.Context) (uint64, error) { return 1000, nil }, func() int64 { return 5 })
	used, free, err := f(context.Background())
	if err != nil || used != 105 || free != 1000 {
		t.Fatalf("used=%d free=%d err=%v", used, free, err)
	}
}
