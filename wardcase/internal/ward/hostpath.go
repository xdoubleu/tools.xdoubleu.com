package ward

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrCLINotFound says a host CLI is on none of the searched directories, as when
// the runner is a login item whose PATH lacks the user's bin directories.
var ErrCLINotFound = errors.New("not found on the host PATH")

const loginShellTimeout = 5 * time.Second

// loginShellPath reads PATH the way the user's login shell has it, once per
// process; a var for tests.
//
//nolint:gochecknoglobals // computed once per process
var loginShellPath = sync.OnceValue(readLoginShellPath)

// HostPath is the PATH for finding host CLIs: the process's own, the user's login
// shell's (read once), then the usual install directories that exist.
func HostPath() string {
	return buildHostPath(os.Getenv("PATH"), os.Getenv("USER"))
}

// knownBinDirs are where host CLIs are usually installed; a var for tests.
//
//nolint:gochecknoglobals // swapped by tests
var knownBinDirs = func(user, home string) []string {
	return []string{
		"/etc/profiles/per-user/" + user + "/bin",
		filepath.Join(home, ".nix-profile", "bin"),
		"/run/current-system/sw/bin",
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
}

func buildHostPath(current, user string) string {
	home, _ := os.UserHomeDir()
	known := knownBinDirs(user, home)
	var dirs []string
	seen := map[string]bool{}
	add := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	for _, d := range filepath.SplitList(current) {
		add(d)
	}
	for _, d := range filepath.SplitList(loginShellPath()) {
		add(d)
	}
	for _, d := range known {
		if isDir(d) {
			add(d)
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

func isDir(d string) bool {
	st, err := os.Stat(d)
	return err == nil && st.IsDir()
}

func readLoginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginShellTimeout)
	defer cancel()
	out, err := exec.CommandContext( //nolint:gosec // the user's own shell
		ctx, shell, "-lc", `printf %s "$PATH"`).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// LookHost finds a host CLI on HostPath. The error names the PATH searched.
func LookHost(name string) (string, error) {
	return lookIn(name, HostPath())
}

func lookIn(name, path string) (string, error) {
	if strings.Contains(name, "/") {
		return name, nil
	}
	for _, d := range filepath.SplitList(path) {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s %w (searched %s)", name, ErrCLINotFound, path)
}
