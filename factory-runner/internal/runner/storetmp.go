package runner

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// staleStoreTmp is how old a store temp directory is before nothing can still
// be copying into it.
const staleStoreTmp = 10 * time.Minute

// StaleStoreTmpPreflight removes the Nix store's `*.tmp` directories an
// interrupted copy left behind: Nix retries into one, is refused by the
// half-copied read-only file in it, and every job needing that path fails. It
// never holds claims.
func StaleStoreTmpPreflight(
	dir string, now func() time.Time,
) func(context.Context) error {
	return func(context.Context) error {
		tmps, _ := filepath.Glob(filepath.Join(dir, "store", "*.tmp"))
		for _, p := range tmps {
			info, err := os.Stat(p)
			if err != nil || now().Sub(info.ModTime()) < staleStoreTmp {
				continue
			}
			_ = filepath.WalkDir(p, func(q string, d os.DirEntry, _ error) error {
				if d != nil && d.IsDir() {
					_ = os.Chmod(q, 0o700) //nolint:gosec // owner may enter; a store temp dir
				}
				return nil
			})
			_ = os.RemoveAll(p)
		}
		return nil
	}
}
