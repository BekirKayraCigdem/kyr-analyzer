// replay: dosyadaki syslog satırlarını döngüyle, hedef EPS'te collector'a gönderir.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"time"
)

var (
	devidRe     = regexp.MustCompile(`devid="[^"]*"`)
	eventtimeRe = regexp.MustCompile(`eventtime=\d+`)
)

// rewrite devid değerini değiştirir ve eventtime'ı now (ns) yapar.
func rewrite(line []byte, devid string, now time.Time) []byte {
	line = devidRe.ReplaceAll(line, []byte(`devid="`+devid+`"`))
	return eventtimeRe.ReplaceAll(line, []byte("eventtime="+strconv.FormatInt(now.UnixNano(), 10)))
}

func readLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 || b[0] == '#' {
			continue
		}
		out = append(out, append([]byte(nil), b...))
	}
	return out, sc.Err()
}

func frame(proto string, msg []byte) []byte {
	switch proto {
	case "tcp-octet":
		return append([]byte(strconv.Itoa(len(msg))+" "), msg...)
	case "tcp":
		return append(append([]byte(nil), msg...), '\n')
	}
	return msg
}

func main() {
	file := flag.String("file", "backend/testdata/fortigate/traffic_forward.log", "satır dosyası")
	addr := flag.String("addr", "127.0.0.1:514", "host:port")
	proto := flag.String("proto", "udp", "udp|tcp|tcp-octet")
	eps := flag.Int("eps", 100, "saniyedeki satır")
	dur := flag.Duration("duration", 10*time.Second, "süre")
	devid := flag.String("devid", "FGTREPLAY0000001", "devid")
	flag.Parse()
	if *proto != "udp" && *proto != "tcp" && *proto != "tcp-octet" {
		fmt.Fprintln(os.Stderr, "geçersiz -proto")
		os.Exit(2)
	}
	lines, err := readLines(*file)
	if err != nil || len(lines) == 0 {
		fmt.Fprintln(os.Stderr, "satır okunamadı:", err)
		os.Exit(1)
	}
	network := "udp"
	if *proto != "udp" {
		network = "tcp"
	}
	var conn net.Conn
	dial := func() error {
		var e error
		conn, e = net.Dial(network, *addr)
		return e
	}
	if err := dial(); err != nil {
		fmt.Fprintln(os.Stderr, "bağlanılamadı:", err)
		os.Exit(1)
	}

	var sent int64
	start := time.Now()
	deadline := start.Add(*dur)
	tick := 10 * time.Millisecond
	t := time.NewTicker(tick)
	defer t.Stop()
	idx := 0
	var due float64
	for now := range t.C {
		if now.After(deadline) {
			break
		}
		due += float64(*eps) * tick.Seconds()
		for ; due >= 1; due-- {
			if conn == nil {
				if dial() != nil {
					conn = nil
					time.Sleep(time.Second)
					due = 0 // birikmiş borcu at; EPS'i aşma
					break
				}
			}
			msg := frame(*proto, rewrite(lines[idx%len(lines)], *devid, time.Now()))
			idx++
			if _, err := conn.Write(msg); err != nil {
				conn.Close()
				conn = nil
				fmt.Fprintln(os.Stderr, "yazma hatası, yeniden bağlanılıyor:", err)
				time.Sleep(time.Second)
				due = 0
				break
			}
			sent++
		}
	}
	if conn != nil {
		conn.Close()
	}
	fmt.Printf("sent=%d\n", sent)
}
