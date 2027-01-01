// Package parser FortiGate syslog satırlarını ayrıştırır.
package parser

import "errors"

// ErrNoFields satırda hiç key=value çifti bulunamadığını belirtir.
var ErrNoFields = errors.New("parser: no key=value fields found")

// ParseKV bir FortiGate syslog satırındaki key=value çiftlerini döndürür.
//
// Baştaki <PRI> atlanır. RFC 3164 / RFC 5424 başlıkları '=' içermeyen
// belirteçlerden oluştuğu için ayrıca çözümlenmeden atlanır. Değer tırnaklıysa
// \" ve \\ kaçışları çözülür; aksi halde sonraki boşluğa kadardır. Aynı anahtar
// tekrar ederse sonuncusu geçerlidir. Tırnağı kapanmayan son değer eksiktir, alınmaz. Hiç çift yoksa ErrNoFields döner.
//
// Hot path: regex yok; satır bir kez string'e çevrilir ve kaçışsız değerler o
// string'in alt dilimleridir.
func ParseKV(line []byte) (map[string]string, error) {
	// Sondaki CR/LF/NUL/boşlukları kırp.
	end := len(line)
	for end > 0 {
		switch line[end-1] {
		case '\r', '\n', 0, ' ', '\t':
			end--
			continue
		}
		break
	}
	line = line[:end]

	i := 0
	// <PRI>
	if i < len(line) && line[i] == '<' {
		j := i + 1
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			j++
		}
		if j < len(line) && line[j] == '>' && j > i+1 {
			i = j + 1
		}
	}

	s := string(line)
	n := len(s)
	fields := make(map[string]string, 40)

	for i < n {
		// Boşlukları atla.
		for i < n && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}
		// Anahtar: '=' veya boşluğa kadar.
		ks := i
		for i < n && s[i] != '=' && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		if i >= n || s[i] != '=' || i == ks {
			// '=' içermeyen belirteç (başlık parçası / çöp) ya da boş anahtar.
			for i < n && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			continue
		}
		key := s[ks:i]
		i++ // '='

		if i < n && s[i] == '"' {
			i++
			vs := i
			escaped := false
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					escaped = true
					i++
				}
				i++
			}
			if i >= n {
				break // tırnak kapanmamış: satır yarıda kesilmiş, değer eksik
			}
			raw := s[vs:i]
			i++ // kapanış tırnağı
			if escaped {
				raw = unescape(raw)
			}
			fields[key] = raw
		} else {
			vs := i
			for i < n && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			fields[key] = s[vs:i]
		}
	}

	if len(fields) == 0 {
		return nil, ErrNoFields
	}
	return fields, nil
}

// unescape \" ve \\ dizilerini çözer; diğer ters eğik çizgiler korunur.
func unescape(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
			i++
		}
		b = append(b, s[i])
	}
	return string(b)
}
