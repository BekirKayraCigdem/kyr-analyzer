package parser

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseKV(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want map[string]string
	}{
		{"pri+plain", `<189>date=2026-12-08 time=15:45:44 devname="FortiGate-60F" srcport=56058`,
			map[string]string{"date": "2026-12-08", "time": "15:45:44", "devname": "FortiGate-60F", "srcport": "56058"}},
		{"quoted with = and space", `<189>msg="a=b c" x=1`, map[string]string{"msg": "a=b c", "x": "1"}},
		{"escaped quote", `<189>msg="say \"hi\"" x=1`, map[string]string{"msg": `say "hi"`, "x": "1"}},
		{"empty value", `<189>user="" x=1`, map[string]string{"user": "", "x": "1"}},
		{"duplicate key last wins", `<189>a=1 a=2`, map[string]string{"a": "2"}},
		{"ipv6 value", `<189>srcip=2001:db8::1`, map[string]string{"srcip": "2001:db8::1"}},
		{"rfc3164 header", `<189>Dec  8 15:45:44 fgt date=2026-12-08 x=1`, map[string]string{"date": "2026-12-08", "x": "1"}},
		{"rfc5424 header", `<189>1 2026-12-08T15:45:44+03:00 fgt - - - - date=2026-12-08 x=1`, map[string]string{"date": "2026-12-08", "x": "1"}},
		{"trailing CRLF/NUL", "<189>x=1\r\n\x00", map[string]string{"x": "1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseKV([]byte(tc.in))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestParseKV_NoFields(t *testing.T) {
	_, err := ParseKV([]byte("<189>garbage line"))
	if !errors.Is(err, ErrNoFields) {
		t.Fatalf("err = %v, want ErrNoFields", err)
	}
}

func TestParseKV_BinaryBytes(t *testing.T) {
	got, err := ParseKV([]byte("<189>a=\xff\x01 b=2"))
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != "\xff\x01" || got["b"] != "2" {
		t.Errorf("got %q", got)
	}
}

func sampleLines(tb testing.TB) [][]byte {
	tb.Helper()
	files, err := filepath.Glob("../../testdata/fortigate/*.log")
	if err != nil || len(files) == 0 {
		tb.Fatalf("no sample files: %v", err)
	}
	var lines [][]byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			l := sc.Text()
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			lines = append(lines, []byte(l))
		}
	}
	return lines
}

func TestParseKV_RealSamples(t *testing.T) {
	for i, l := range sampleLines(t) {
		got, err := ParseKV(l)
		if err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		for _, k := range []string{"devid", "type", "logid"} {
			if got[k] == "" {
				t.Errorf("line %d: missing %s", i, k)
			}
		}
	}
}

func BenchmarkParseKV(b *testing.B) {
	lines := sampleLines(b)
	var line []byte
	for _, l := range lines {
		if bytes.Contains(l, []byte(`subtype="forward"`)) {
			line = l
			break
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseKV(line); err != nil {
			b.Fatal(err)
		}
	}
}

func TestParseKV_DoesNotAliasInput(t *testing.T) {
	in := []byte(`<189>a=plain b="quoted val" c="esc \"x\""`)
	got, err := ParseKV(in)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "plain", "b": "quoted val", "c": `esc "x"`}
	for i := range in {
		in[i] = 'Z'
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("map changed after input mutation: %#v, want %#v", got, want)
	}
}
