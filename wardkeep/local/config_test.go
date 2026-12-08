package local_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
)

func TestMissingConfigRunsStandalone(t *testing.T) {
	cfg, err := local.LoadConfig(filepath.Join(t.TempDir(), "config.json"))
	require.NoError(t, err)

	var zero local.Config
	assert.Equal(t, zero, cfg)
	assert.Equal(t, local.DefaultAddr, cfg.ListenAddr())
	assert.Equal(t, filepath.Join("/cfg", "wardkeep.db"), cfg.DBPath("/cfg/config.json"))
}

func TestConfigRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	want := testConfig("127.0.0.1:9", "/data")
	want.Server = "https://x.test"
	require.NoError(t, want.Save(path))

	got, err := local.LoadConfig(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, "127.0.0.1:9", got.ListenAddr())
	assert.Equal(t, filepath.Join("/data", "wardkeep.db"), got.DBPath(path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestBadConfigIsReported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte("{"), 0o600))
	_, err := local.LoadConfig(path)
	require.Error(t, err)

	_, err = local.LoadConfig(t.TempDir())
	require.Error(t, err, "a directory cannot be read as the config")
}

func TestSaveFailsUnderAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	var cfg local.Config
	require.Error(t, cfg.Save(filepath.Join(file, "config.json")))
	require.Error(t, cfg.Save(t.TempDir()), "a directory is not a file")
}

func TestConfigPathIsUnderWardkeep(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	t.Setenv("HOME", "/home/u")
	path, err := local.ConfigPath()
	require.NoError(t, err)
	assert.Equal(t, "config.json", filepath.Base(path))
	assert.Equal(t, "wardkeep", filepath.Base(filepath.Dir(path)))
}

func TestKeychainNamespace(t *testing.T) {
	assert.Equal(t, "com.xdoubleu.tools.wardkeep", local.KeychainService)
}

func TestKeychainMapsMissingItem(t *testing.T) {
	var calls [][]string
	run := func(args ...string) ([]byte, int, error) {
		calls = append(calls, args)
		if args[0] != "find-generic-password" {
			return nil, 0, nil
		}
		switch args[4] {
		case "missing":
			return nil, 44, errors.New("exit 44")
		case "broken":
			return nil, 1, errors.New("exit 1")
		}
		return []byte("s3cret\n"), 0, nil
	}
	k := local.NewTestKeychain(run)

	got, err := k.Get("token")
	require.NoError(t, err)
	assert.Equal(t, "s3cret", got)
	assert.Equal(t, []string{
		"find-generic-password", "-s", local.KeychainService, "-a", "token", "-w",
	}, calls[0])

	_, err = k.Get("missing")
	require.ErrorIs(t, err, local.ErrNoSecret)
	_, err = k.Get("broken")
	require.Error(t, err)
	assert.NotErrorIs(t, err, local.ErrNoSecret)

	require.NoError(t, k.Set("token", "v"))
	assert.Equal(t, []string{
		"add-generic-password", "-U", "-s", local.KeychainService, "-a", "token", "-w", "v",
	}, calls[len(calls)-1])
}

func TestKeychainSetReportsFailure(t *testing.T) {
	k := local.NewTestKeychain(func(...string) ([]byte, int, error) {
		return nil, 1, errors.New("denied")
	})
	require.Error(t, k.Set("token", "v"))
}

func TestKeychainDelete(t *testing.T) {
	code := 0
	var last []string
	k := local.NewTestKeychain(func(args ...string) ([]byte, int, error) {
		last = args
		if code != 0 {
			return nil, code, errors.New("exit")
		}
		return nil, 0, nil
	})

	require.NoError(t, k.Delete("token"))
	assert.Equal(t, []string{
		"delete-generic-password", "-s", local.KeychainService, "-a", "token",
	}, last)

	code = 44
	require.NoError(t, k.Delete("token"))
	code = 1
	require.Error(t, k.Delete("token"))
}
