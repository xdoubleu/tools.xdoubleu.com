package testhelper

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveWorktreeDSNKeepsExplicit(t *testing.T) {
	dsn, err := resolveWorktreeDSN("postgres://x@h/db", nil)
	require.NoError(t, err)
	assert.Equal(t, "postgres://x@h/db", dsn)
}

func TestResolveWorktreeDSNGetwdError(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("boom") }
	_, err := resolveWorktreeDSN("", failing)
	require.Error(t, err)
}

func TestResolveWorktreeDSNCreatesDatabase(t *testing.T) {
	root := t.TempDir()
	gitFile := filepath.Join(root, ".git")
	require.NoError(t, os.WriteFile(gitFile, []byte("gitdir: x"), 0o600))
	sub := filepath.Join(root, "api")
	require.NoError(t, os.Mkdir(sub, 0o700))

	dsn, err := resolveWorktreeDSN("", func() (string, error) { return sub, nil })
	require.NoError(t, err)
	assert.Equal(t, "postgres://postgres@localhost/"+WorktreeDBName(root), dsn)

	again, err := resolveWorktreeDSN("", func() (string, error) { return sub, nil })
	require.NoError(t, err, "an existing database is reused")
	assert.Equal(t, dsn, again)
}

func TestWorktreeDBNameDiffersPerCheckout(t *testing.T) {
	assert.NotEqual(t, WorktreeDBName("/a"), WorktreeDBName("/b"))
	assert.Equal(t, WorktreeDBName("/a"), WorktreeDBName("/a"))
	assert.Len(t, WorktreeDBName("/a"), len("test_")+10)
}

func TestCheckoutRootOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	assert.Equal(t, dir, checkoutRoot(dir))
}
