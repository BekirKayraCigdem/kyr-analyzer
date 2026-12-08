package syslog

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// UDPDrops procNetDir/udp ve udp6 dosyalarında yerel portu port olan
// soketlerin drops sütunlarının toplamını döner. Eksik dosya atlanır.
func UDPDrops(procNetDir string, port int) (uint64, error) {
	var total uint64
	for _, name := range []string{"udp", "udp6"} {
		n, err := dropsInFile(filepath.Join(procNetDir, name), port)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return 0, err
		}
		total += n
	}
	return total, nil
}

func dropsInFile(path string, port int) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total uint64
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		if first { // başlık satırı
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 13 {
			continue
		}
		i := strings.LastIndexByte(fields[1], ':')
		if i < 0 {
			continue
		}
		p, err := strconv.ParseUint(fields[1][i+1:], 16, 16)
		if err != nil || int(p) != port {
			continue
		}
		d, err := strconv.ParseUint(fields[len(fields)-1], 10, 64)
		if err != nil {
			continue
		}
		total += d
	}
	return total, sc.Err()
}
