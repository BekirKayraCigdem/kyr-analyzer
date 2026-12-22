// Package conffile sır içerebilen küçük ayar dosyalarını JSON olarak, 0600 izniyle ve atomik yazar.
package conffile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// File tek bir ayar dosyasıdır. Default, dosya yokken ve eksik alanlar için kullanılır.
type File[T any] struct {
	Path    string
	Default func() T
	mu      sync.Mutex
}

// Load dosyayı okur; dosya yoksa Default döner. Bozuk dosya hatadır: ayarlar sessizce sıfırlanmaz.
func (f *File[T]) Load() (T, error) {
	v := f.Default()
	b, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return f.Default(), fmt.Errorf("%s corrupt: %w", filepath.Base(f.Path), err)
	}
	return v, nil
}

// Update geçerli değeri fn ile değiştirip yazar; fn hata verirse dosyaya dokunulmaz.
func (f *File[T]) Update(fn func(*T) error) (T, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.Load()
	if err != nil {
		return v, err
	}
	if err := fn(&v); err != nil {
		return v, err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return v, err
	}
	t, err := os.CreateTemp(filepath.Dir(f.Path), filepath.Base(f.Path)+"-*.tmp") // CreateTemp 0600 açar
	if err != nil {
		return v, err
	}
	defer os.Remove(t.Name())
	_, err = t.Write(b)
	if err == nil {
		err = t.Sync()
	}
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return v, err
	}
	return v, os.Rename(t.Name(), f.Path)
}
