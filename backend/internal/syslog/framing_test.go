package syslog

import (
	"bufio"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

func scanAll(t *testing.T, in string, oneByte bool) ([]string, *Framer) {
	t.Helper()
	f := &Framer{}
	var r = strings.NewReader(in)
	var sc *bufio.Scanner
	if oneByte {
		sc = bufio.NewScanner(iotest.OneByteReader(r))
	} else {
		sc = bufio.NewScanner(r)
	}
	sc.Buffer(make([]byte, 0, 4096), MaxFrame+16)
	sc.Split(f.Split)
	var out []string
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out, f
}

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d tokens %q, want %q", len(got), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplit_LF(t *testing.T) {
	got, _ := scanAll(t, "a\nb\n", false)
	eq(t, got, "a", "b")
}

func TestSplit_OctetCounting(t *testing.T) {
	got, _ := scanAll(t, "5 <1>ab3 <2>", false)
	eq(t, got, "<1>ab", "<2>")
}

func TestSplit_PartialReads(t *testing.T) {
	got, _ := scanAll(t, "5 <1>ab3 <2>", true)
	eq(t, got, "<1>ab", "<2>")
	got, _ = scanAll(t, "a\r\nb\n", true)
	eq(t, got, "a", "b")
}

func TestSplit_CRLF(t *testing.T) {
	got, _ := scanAll(t, "a\r\n", false)
	eq(t, got, "a")
}

func TestSplit_MixedPerFrame(t *testing.T) {
	got, _ := scanAll(t, "3 <1>x\n3 <2>", false)
	eq(t, got, "<1>", "x", "<2>")
}

func TestSplit_DigitsNotOctet(t *testing.T) {
	got, _ := scanAll(t, "12 abc\n7\n", false)
	eq(t, got, "12 abc", "7")
}

func TestSplit_TooLong(t *testing.T) {
	long := strings.Repeat("x", 70*1024)
	for _, ob := range []bool{false, true} {
		got, f := scanAll(t, long+"\nok\n", ob)
		if len(got) != 2 || len(got[0]) != MaxFrame || got[1] != "ok" {
			t.Fatalf("oneByte=%v: unexpected tokens (%d)", ob, len(got))
		}
		if f.Truncated() != 1 {
			t.Fatalf("Truncated = %d", f.Truncated())
		}
	}
}

func TestSplit_TooLongOctet(t *testing.T) {
	n := MaxFrame + 1000
	body := "<" + strings.Repeat("y", n-1)
	in := strconv.Itoa(n) + " " + body + "3 <2>"
	for _, ob := range []bool{false, true} {
		got, f := scanAll(t, in, ob)
		if len(got) != 2 || len(got[0]) != MaxFrame || got[1] != "<2>" {
			t.Fatalf("oneByte=%v: unexpected tokens (%d)", ob, len(got))
		}
		if f.Truncated() != 1 {
			t.Fatalf("Truncated = %d", f.Truncated())
		}
	}
}

func TestSplit_TruncatedAtEOF(t *testing.T) {
	got, _ := scanAll(t, "10 <1>ab", false)
	eq(t, got, "<1>ab")
	got, _ = scanAll(t, "abc", false)
	eq(t, got, "abc")
}

func TestSplit_EmptyLinesAndSkipThenToken(t *testing.T) {
	// Boş satırlar ve atlama sonrası aynı okumada gelen token kaybolmamalı.
	got, _ := scanAll(t, "\n\na\n\nb\n", false)
	eq(t, got, "a", "b")
}
