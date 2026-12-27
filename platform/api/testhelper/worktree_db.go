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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	duplicateDatabase = "42P04"
	objectInUse       = "55006"

	adminDSN = "postgres://postgres@localhost/postgres"

	// templateEnv makes the run use the checkout's own database, which every
	// package's database is a copy of. `make db/migrate` sets it.
	templateEnv = "TEST_DB_TEMPLATE"

	templateBusyRetries = 50
	templateBusyWait    = 200 * time.Millisecond
)

//nolint:gochecknoglobals // one database per test process, resolved once
var worktreeDSN = sync.OnceValues(func() (string, error) {
	return resolveWorktreeDSN(
		os.Getenv("DB_DSN"), os.Getenv(templateEnv) != "", os.Getwd,
	)
})

// resolveWorktreeDSN keeps an explicit DB_DSN. Otherwise a test process gets a
// fresh copy of its checkout's migrated database, named after its package, so
// packages and worktrees can run at the same time without sharing tables.
func resolveWorktreeDSN(
	explicit string,
	template bool,
	getwd func() (string, error),
) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	dir, err := getwd()
	if err != nil {
		return "", err
	}
	dsn, err := url.Parse(adminDSN)
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close(ctx) }()

	root := checkoutRoot(dir)
	name := WorktreeDBName(root)
	if err = ensureDatabase(ctx, conn, name); err != nil {
		return "", err
	}
	if !template {
		base := name
		name = packageDBName(root, dir)
		if err = copyDatabase(ctx, conn, base, name); err != nil {
			return "", err
		}
	}
	dsn.Path = "/" + name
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

// packageDBName names the copy for the package in dir. It starts with the
// checkout's name, which is how `make test/db/clean` finds the copies.
func packageDBName(root, dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return WorktreeDBName(root) + "_" + hex.EncodeToString(sum[:5])
}

func ensureDatabase(ctx context.Context, conn *pgx.Conn, name string) error {
	var exists bool
	err := conn.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name,
	).Scan(&exists)
	if err != nil || exists {
		return err
	}
	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	if hasCode(err, duplicateDatabase) {
		return nil
	}
	return err
}

// copyDatabase replaces name with a copy of base. Postgres refuses to copy a
// database someone is connected to, so it waits for them to leave.
func copyDatabase(ctx context.Context, conn *pgx.Conn, base, name string) error {
	to := pgx.Identifier{name}.Sanitize()
	_, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+to+" WITH (FORCE)")
	if err != nil {
		return err
	}
	for range templateBusyRetries {
		_, err = conn.Exec(ctx,
			"CREATE DATABASE "+to+" TEMPLATE "+pgx.Identifier{base}.Sanitize())
		if !hasCode(err, objectInUse) {
			return err
		}
		time.Sleep(templateBusyWait)
	}
	return err
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
