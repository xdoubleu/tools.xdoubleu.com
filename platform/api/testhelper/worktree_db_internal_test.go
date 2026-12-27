package testhelper

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveWorktreeDSNKeepsExplicit(t *testing.T) {
	dsn, err := resolveWorktreeDSN("postgres://x@h/db", false, nil)
	require.NoError(t, err)
	assert.Equal(t, "postgres://x@h/db", dsn)
}

func TestResolveWorktreeDSNGetwdError(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("boom") }
	_, err := resolveWorktreeDSN("", false, failing)
	require.Error(t, err)
}

func TestEveryPackageGetsAFreshCopyOfTheTemplate(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	gitFile := filepath.Join(root, ".git")
	require.NoError(t, os.WriteFile(gitFile, []byte("gitdir: x"), 0o600))
	at := func(name string) func() (string, error) {
		dir := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(dir, 0o700))
		return func() (string, error) { return dir, nil }
	}
	run := func(dsn, sql string) error {
		conn, err := pgx.Connect(ctx, dsn)
		require.NoError(t, err)
		defer func() { _ = conn.Close(ctx) }()
		_, err = conn.Exec(ctx, sql)
		return err
	}
	base := WorktreeDBName(root)
	t.Cleanup(func() {
		for _, name := range []string{
			packageDBName(root, filepath.Join(root, "a")),
			packageDBName(root, filepath.Join(root, "b")), base,
		} {
			assert.NoError(t, run(adminDSN, "DROP DATABASE IF EXISTS "+name))
		}
	})

	template, err := resolveWorktreeDSN("", true, at("cmd"))
	require.NoError(t, err)
	assert.Equal(t, "postgres://postgres@localhost/"+base, template)
	require.NoError(t, run(template, "CREATE TABLE migrated (id int)"))

	a, err := resolveWorktreeDSN("", false, at("a"))
	require.NoError(t, err)
	b, err := resolveWorktreeDSN("", false, at("b"))
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
	require.NoError(t, run(a, "ALTER TABLE migrated ADD COLUMN only_in_a int"))
	require.Error(t, run(b, "SELECT only_in_a FROM migrated"))

	again, err := resolveWorktreeDSN("", false, at("a"))
	require.NoError(t, err)
	assert.Equal(t, a, again)
	require.Error(t, run(a, "SELECT only_in_a FROM migrated"), "a fresh copy")
	require.NoError(t, run(a, "SELECT id FROM migrated"))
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
