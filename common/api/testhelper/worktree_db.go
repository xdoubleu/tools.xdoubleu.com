package testhelper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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
	// runEnv separates the template and package copies between test runs (and
	// make targets) in the same checkout, so one run cannot drop another's.
	runEnv = "TEST_DB_RUN"

	templateBusyRetries = 50
	templateBusyWait    = 200 * time.Millisecond

	// Serializes creating the template and copying it. Concurrent
	// CREATE DATABASE ... TEMPLATE calls can block each other until the retry
	// loop gives up, which must never happen: falling back to the admin
	// database would let test packages share one schema.
	dbSetupLock = "testhelper.worktree_db.setup"
)

// errWorktreeDBUnavailable means there is no reachable test Postgres at all;
// callers may keep their default DSN so tests that need no database still run.
var errWorktreeDBUnavailable = errors.New("test database unavailable")

//nolint:gochecknoglobals // one database per test process, resolved once
var worktreeDSN = sync.OnceValues(func() (string, error) {
	return resolveWorktreeDSN(
		os.Getenv("DB_DSN"), os.Getenv(templateEnv) != "",
		os.Getenv(runEnv), os.Getwd,
	)
})

// resolveWorktreeDSN keeps an explicit DB_DSN. Otherwise a test process gets a
// fresh copy of its checkout's migrated database, named after its package, so
// packages and worktrees can run at the same time without sharing tables.
func resolveWorktreeDSN(
	explicit string,
	template bool,
	run string,
	getwd func() (string, error),
) (string, error) {
	return resolveWorktreeDSNFromAdmin(
		adminDSN, explicit, template, run, getwd,
	)
}

func resolveWorktreeDSNFromAdmin(
	admin string,
	explicit string,
	template bool,
	run string,
	getwd func() (string, error),
) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	dir, err := getwd()
	if err != nil {
		return "", err
	}
	dsn, err := url.Parse(admin)
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errWorktreeDBUnavailable, err)
	}
	defer func() { _ = conn.Close(ctx) }()

	err = withDBSetupLock(ctx, conn, func() error {
		root := checkoutRoot(dir)
		base := WorktreeDBName(root)
		if run != "" {
			base += "_" + run
		}
		if setupErr := ensureDatabase(ctx, conn, base); setupErr != nil {
			return setupErr
		}
		name := base
		if !template {
			name = packageDBName(base, dir)
			if copyErr := copyDatabase(ctx, conn, base, name); copyErr != nil {
				return copyErr
			}
		}
		dsn.Path = "/" + name
		return nil
	})
	if err != nil {
		return "", err
	}
	return dsn.String(), nil
}

// withDBSetupLock serializes template creation and copies across processes.
func withDBSetupLock(
	ctx context.Context,
	conn *pgx.Conn,
	fn func() error,
) error {
	if _, err := conn.Exec(ctx,
		"SELECT pg_advisory_lock(hashtext($1))", dbSetupLock,
	); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(),
			"SELECT pg_advisory_unlock(hashtext($1))", dbSetupLock)
	}()
	return fn()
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

// packageDBName names the copy for this test process in dir. It starts with
// base, which is how `make test/db/clean` finds this run's template and copies.
func packageDBName(base, dir string) string {
	sum := sha256.Sum256([]byte(dir + "/" + strconv.Itoa(os.Getpid())))
	return base + "_" + hex.EncodeToString(sum[:5])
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
