package main

import (
	"testing"
	"time"
)

func TestServerSettings(t *testing.T) {
	s := serverSettings(15 * time.Second)
	want := map[string]int{
		"max_execution_time":                 17,
		"max_memory_usage":                   1 << 30,
		"max_bytes_before_external_group_by": 512 << 20,
		"readonly":                           2,
	}
	for k, v := range want {
		if got, ok := s[k].(int); !ok || got != v {
			t.Errorf("%s = %v, want %d", k, s[k], v)
		}
	}
	if got := serverSettings(1500 * time.Millisecond)["max_execution_time"]; got != 3 {
		t.Errorf("kesirli sn: %v, want 3", got)
	}
}

func TestWriterSettings(t *testing.T) {
	s := writerSettings()
	if _, ok := s["readonly"]; ok {
		t.Error("yazıcı bağlantısında readonly olmamalı")
	}
	if got, ok := s["max_execution_time"].(int); !ok || got != 5 {
		t.Errorf("max_execution_time = %v", s["max_execution_time"])
	}
	if got, ok := s["max_memory_usage"].(int); !ok || got != 64<<20 {
		t.Errorf("max_memory_usage = %v", s["max_memory_usage"])
	}
}
