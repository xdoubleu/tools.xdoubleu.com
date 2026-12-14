package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestInstallWardcaseWritesAndReplacesTheBundledCLI(t *testing.T) {
	home := t.TempDir()

	path, err := runner.InstallWardcase(home, nil)
	require.NoError(t, err)
	assert.Empty(t, path, "a build without the CLI installs nothing")

	path, err = runner.InstallWardcase(home, []byte("v1"))
	require.NoError(t, err)
	assert.Equal(t, runner.WardcasePath(home), path)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "v1", string(got))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&0o100, "executable")

	_, err = runner.InstallWardcase(home, []byte("v1")) // unchanged: no-op
	require.NoError(t, err)
	_, err = runner.InstallWardcase(home, []byte("v2"))
	require.NoError(t, err)
	got, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "v2", string(got))
	assert.NoFileExists(t, path+".new")
}

func TestInstallWardcaseFailsWhenTheDirIsBlocked(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, ".local"), nil, 0o600))
	_, err := runner.InstallWardcase(home, []byte("x"))
	require.Error(t, err)
}

func TestLinkCommandLinksUnderItsOwnName(t *testing.T) {
	root := t.TempDir()
	useCLIDirs(t, filepath.Join(root, "bin"))
	link, err := runner.LinkCommand(root, "wardcase", "/x/wardcase")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(root, "bin", "wardcase"), link)
}
