package store

import "testing"

func TestDropCutSerials(t *testing.T) {
	row := func(id, ip, origin, status string) DeviceRow {
		return DeviceRow{Devid: id, SourceIP: ip, Vendor: "fortinet", Origin: origin, Status: status}
	}
	full := row("FGT40FTK2509A3Z2", "10.0.0.1", "manual", "active")
	for name, c := range map[string]struct {
		d    DeviceRow
		drop bool
	}{
		"yarım":         {row("FGT40F", "10.0.0.1", "auto", "active"), true},
		"başka adres":   {row("FGT40F", "10.0.0.2", "auto", "active"), false},
		"başka numara":  {row("FGT60F", "10.0.0.1", "auto", "active"), false},
		"elle eklenmiş": {row("FGT40F", "10.0.0.1", "manual", "active"), false},
		"engelli":       {row("FGT40F", "10.0.0.1", "auto", "blocked"), false},
	} {
		if got := dropCutSerials([]DeviceRow{full, c.d}); (len(got) == 1) != c.drop || got[0] != full {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
