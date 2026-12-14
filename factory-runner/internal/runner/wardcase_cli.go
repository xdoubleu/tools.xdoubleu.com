package runner

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

const (
	wardcaseDirPerm  = 0o750
	wardcaseFilePerm = 0o755
)

// WardcasePath is where the bundled wardcase CLI is kept, outside the sealed app
// so replacing it never breaks the bundle's signature.
func WardcasePath(homeDir string) string {
	return filepath.Join(homeDir, ".local", "share", "factory-runner", "wardcase")
}

// InstallWardcase writes the wardcase CLI built into this release, replacing an
// older copy, and returns its path. The runner's self-update replaces the runner
// binary and so carries the new wardcase with it; the next start installs it.
// Empty data (a build without the CLI) installs nothing.
func InstallWardcase(homeDir string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	dst := WardcasePath(homeDir)
	if cur, err := os.ReadFile(dst); err == nil && bytes.Equal(cur, data) {
		return dst, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), wardcaseDirPerm); err != nil {
		return "", fmt.Errorf("create wardcase dir: %w", err)
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, data, wardcaseFilePerm); err != nil {
		return "", fmt.Errorf("write wardcase: %w", err)
	}
	if err := os.Chmod(tmp, wardcaseFilePerm); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("chmod wardcase: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("install wardcase: %w", err)
	}
	return dst, nil
}
