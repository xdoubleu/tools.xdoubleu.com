package ward

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A test that reaches the host PATH finds a real gh on the macOS runner
// (/opt/homebrew/bin) but not in the linux sandbox, so it must stub the lookup.
func TestHostToolLookupsStubTheInstallDirs(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	require.NoError(t, err)
	for _, f := range files {
		if f == "hosttools_guard_internal_test.go" {
			continue
		}
		src, readErr := os.ReadFile(f)
		require.NoError(t, readErr)
		s := string(src)
		if !strings.Contains(s, "HostGH(") && !strings.Contains(s, "HostPath(") &&
			!strings.Contains(s, "execRun(") {
			continue
		}
		// A fake gh first on PATH wins over the install dirs; a test of the
		// missing-CLI path must also empty knownBinDirs.
		if strings.Contains(s, "ErrCLINotFound") {
			require.Contains(t, s, "knownBinDirs =",
				"%s expects a missing host CLI without stubbing knownBinDirs", f)
		}
		require.Condition(t, func() bool {
			return strings.Contains(s, `Setenv("PATH"`) ||
				strings.Contains(s, "knownBinDirs =") ||
				strings.Contains(s, "lookIn(") ||
				strings.Contains(s, "wardcase-no-such-cli")
		}, "%s uses the host PATH without stubbing it", f)
	}
}
