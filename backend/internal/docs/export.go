package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Export writes every file of site to dst under the same paths, with the bytes the server answers. dst is created
// when it does not exist; when it exists and holds any entry, Export refuses and writes nothing. Nothing is ever
// deleted.
func Export(dst string, site fs.FS) error {
	if site == nil {
		return errors.New("the documentation is not built into this binary (run astro build in docs/site)")
	}
	if _, err := fs.Stat(site, "index.html"); err != nil {
		return errors.New("the documentation is not built into this binary (run astro build in docs/site)")
	}
	entries, err := os.ReadDir(dst)
	switch {
	case err == nil:
		if len(entries) > 0 {
			return fmt.Errorf("not empty: %s", dst)
		}
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
	default:
		return err
	}
	return fs.WalkDir(site, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(site, p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
