package testhelper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const duplicateDatabase = "42P04"

//nolint:gochecknoglobals // one database per test process, resolved once
var worktreeDSN = sync.OnceValues(func() (string, error) {
	return resolveWorktreeDSN(os.Getenv("DB_DSN"), os.Getwd)
})

// resolveWorktreeDSN keeps an explicit DB_DSN. Otherwise it points the default
// DSN at a database named after the checkout, creating it if needed, so
// concurrent test runs from different worktrees never share tables.
func resolveWorktreeDSN(explicit string, getwd func() (string, error)) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	const admin = "postgres://postgres@localhost/postgres"
	dir, err := getwd()
	if err != nil {
		return "", err
	}
	name := WorktreeDBName(checkoutRoot(dir))
	dsn, err := url.Parse(admin)
	if err != nil {
		return "", err
	}
	dsn.Path = "/" + name
	if err := ensureDatabase(admin, name); err != nil {
		return "", err
	}
	return dsn.String(), nil
}

// WorktreeDBName names the test database for a checkout root.
func WorktreeDBName(root string) string {
	sum := sha256.Sum256([]byte(root))
	return "test_" + hex.EncodeToString(sum[:5])
}

// checkoutRoot is the nearest ancestor of dir holding .git (a directory, or the
// file a linked worktree has), or dir itself outside a checkout.
func checkoutRoot(dir string) string {
	for d := dir; ; {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return dir
		}
		d = parent
	}
}

func ensureDatabase(adminDSN, name string) error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	var exists bool
	if err = conn.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name,
	).Scan(&exists); err != nil || exists {
		return err
	}
	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == duplicateDatabase {
		return nil
	}
	return err
}
