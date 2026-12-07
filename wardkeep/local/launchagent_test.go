//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
)

type recordExec struct {
	argv [][]string
	code int
	err  error
}

func (r *recordExec) Exec(
	_ context.Context, argv []string, _ io.Reader, out io.Writer,
) (int, error) {
	r.argv = append(r.argv, argv)
	_, _ = io.WriteString(out, "boom")
	return r.code, r.err
}

func TestLaunchAgentInstallWritesThePlistAndBootstrapsIt(t *testing.T) {
	home := t.TempDir()
	ex := &recordExec{}
	require.NoError(t,
		local.InstallLaunchAgent(t.Context(), ex, home, "/opt/a&b/wardkeep", 501))

	plist, err := os.ReadFile(local.LaunchAgentPath(home))
	require.NoError(t, err)
	assert.Contains(t, string(plist), "<string>/opt/a&amp;b/wardkeep</string>")
	assert.Contains(t, string(plist), "com.xdoubleu.wardkeep")
	assert.Contains(t, string(plist), home+"/Library/Logs/wardkeep.log")
	assert.Equal(t, [][]string{
		{"launchctl", "bootout", "gui/501/com.xdoubleu.wardkeep"},
		{"launchctl", "bootstrap", "gui/501", local.LaunchAgentPath(home)},
	}, ex.argv)
}

func TestLaunchAgentInstallReportsALaunchctlFailure(t *testing.T) {
	err := local.InstallLaunchAgent(
		t.Context(), &recordExec{code: 5}, t.TempDir(), "/w", 1)
	require.ErrorContains(t, err, "exit 5: boom")
	err = local.InstallLaunchAgent(t.Context(),
		&recordExec{err: errors.New("no launchctl")}, t.TempDir(), "/w", 1)
	require.ErrorContains(t, err, "no launchctl")
}

func TestLaunchAgentUninstallRemovesThePlistAndToleratesNone(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, local.InstallLaunchAgent(t.Context(), &recordExec{}, home, "/w", 1))
	ex := &recordExec{}
	require.NoError(t, local.UninstallLaunchAgent(t.Context(), ex, home, 1))
	_, err := os.Stat(local.LaunchAgentPath(home))
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, "bootout", ex.argv[0][1])
	require.NoError(t,
		local.UninstallLaunchAgent(t.Context(), &recordExec{code: 3}, home, 1))
}
