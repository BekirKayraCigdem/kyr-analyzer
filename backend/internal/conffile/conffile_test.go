package conffile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFile(t *testing.T) {
	type cfg struct{ A, B int }
	f := &File[cfg]{Path: filepath.Join(t.TempDir(), "x.json"), Default: func() cfg { return cfg{1, 2} }}
	if v, err := f.Load(); err != nil || v != (cfg{1, 2}) {
		t.Fatal(v, err)
	}
	if _, err := f.Update(func(c *cfg) error { c.A = 9; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Update(func(c *cfg) error { c.A = 5; return errors.New("x") }); err == nil {
		t.Fatal("hata yutuldu")
	}
	if v, _ := f.Load(); v != (cfg{9, 2}) {
		t.Fatal(v)
	}
	if st, _ := os.Stat(f.Path); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
	_ = os.WriteFile(f.Path, []byte("{"), 0o600)
	if _, err := f.Update(func(*cfg) error { return nil }); err == nil {
		t.Fatal("bozuk dosyanın üstüne yazıldı")
	}
}
