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
	dsn, err := resolveWorktreeDSN("postgres://x@h/db", false, "", nil)
	require.NoError(t, err)
	assert.Equal(t, "postgres://x@h/db", dsn)
}

func TestResolveWorktreeDSNGetwdError(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("boom") }
	_, err := resolveWorktreeDSN("", false, "", failing)
	require.Error(t, err)
}

func TestResolveWorktreeDSNUnavailable(t *testing.T) {
	dir := t.TempDir()
	_, err := resolveWorktreeDSNFromAdmin(
		"postgres://postgres@127.0.0.1:1/postgres", "", false, "",
		func() (string, error) { return dir, nil },
	)
	require.ErrorIs(t, err, errWorktreeDBUnavailable)
}

func TestWithDBSetupLockFailsOnClosedConnection(t *testing.T) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminDSN)
	require.NoError(t, err)
	require.NoError(t, conn.Close(ctx))
	err = withDBSetupLock(ctx, conn, func() error { return nil })
	require.Error(t, err)
}

func TestConfigDSN(t *testing.T) {
	dsn, ok := configDSN(func() (string, error) { return "postgres://x/y", nil })
	assert.True(t, ok)
	assert.Equal(t, "postgres://x/y", dsn)

	dsn, ok = configDSN(func() (string, error) {
		return "", errWorktreeDBUnavailable
	})
	assert.False(t, ok)
	assert.Empty(t, dsn)

	assert.Panics(t, func() {
		configDSN(func() (string, error) { return "", errors.New("copy failed") })
	})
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
	execSQL := func(dsn, sql string) error {
		conn, err := pgx.Connect(ctx, dsn)
		require.NoError(t, err)
		defer func() { _ = conn.Close(ctx) }()
		_, err = conn.Exec(ctx, sql)
		return err
	}
	const run = "run-a"
	const otherRun = "run-b"
	baseA := WorktreeDBName(root) + "_" + run
	baseB := WorktreeDBName(root) + "_" + otherRun
	dirA := filepath.Join(root, "a")
	dirB := filepath.Join(root, "b")
	t.Cleanup(func() {
		for _, name := range []string{
			packageDBName(baseA, dirA),
			packageDBName(baseA, dirB),
			baseA,
			packageDBName(baseB, dirA),
			baseB,
		} {
			assert.NoError(t, execSQL(
				adminDSN,
				"DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize(),
			))
		}
	})

	template, err := resolveWorktreeDSN("", true, run, at("cmd"))
	require.NoError(t, err)
	assert.Equal(t, "postgres://postgres@localhost/"+baseA, template)
	require.NoError(t, execSQL(template, "CREATE TABLE migrated (id int)"))

	a, err := resolveWorktreeDSN("", false, run, at("a"))
	require.NoError(t, err)
	b, err := resolveWorktreeDSN("", false, run, at("b"))
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
	require.NoError(t, execSQL(a, "ALTER TABLE migrated ADD COLUMN only_in_a int"))
	require.Error(t, execSQL(b, "SELECT only_in_a FROM migrated"))

	again, err := resolveWorktreeDSN("", false, run, at("a"))
	require.NoError(t, err)
	assert.Equal(t, a, again)
	require.Error(t, execSQL(a, "SELECT only_in_a FROM migrated"), "a fresh copy")
	require.NoError(t, execSQL(a, "SELECT id FROM migrated"))

	otherTemplate, err := resolveWorktreeDSN("", true, otherRun, at("cmd"))
	require.NoError(t, err)
	require.NoError(t, execSQL(otherTemplate, "CREATE TABLE migrated (id int)"))
	other, err := resolveWorktreeDSN("", false, otherRun, at("a"))
	require.NoError(t, err)
	assert.NotEqual(t, a, other, "different runs get separate template and copy")
	require.NoError(t, execSQL(other, "SELECT id FROM migrated"))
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
