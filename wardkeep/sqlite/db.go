// Package sqlite is the SQLite storage of the factory core: the board's tasks,
// repos and settings in one database file, with no cgo.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	sqlitedriver "modernc.org/sqlite"

	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// SQLite extended result codes of the constraint failures a store maps.
const (
	codePrimaryKey = 1555
	codeForeignKey = 787
	codeUnique     = 2067
)

// Store is a SQLite database with the board's stores on it.
type Store struct {
	db        *sql.DB
	Tasks     services.TaskStore
	Repos     services.RepoStore
	Settings  services.SettingsStore
	Runners   services.RunnerStore
	Jobs      services.JobStore
	Events    services.JobEventStore
	Linked    services.LinkedPullRequestStore
	Lingering services.LingeringPullRequestStore
	Routines  services.RoutineStore
	Chats     services.ChatStore
	CI        services.CIAgreementStore
}

// Open opens the database file, creating it and applying the migrations that
// have not run yet. ":memory:" opens a private in-memory database.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	// One connection serialises every write and keeps ":memory:" one database.
	db.SetMaxOpenConns(1)
	if err = migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite migrations: %w", err)
	}
	return &Store{
		db:        db,
		Tasks:     &tasks{db: db},
		Repos:     &repos{db: db},
		Settings:  &settings{db: db},
		Runners:   &runners{db: db},
		Jobs:      &jobs{db: db},
		Events:    &jobEvents{db: db},
		Linked:    &linkedPullRequests{db: db},
		Lingering: &lingeringPullRequests{db: db},
		Routines:  &routines{db: db},
		Chats:     &chats{db: db},
		CI:        &ciAgreements{db: db},
	}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name TEXT PRIMARY KEY, applied_at INTEGER NOT NULL)`)
	if err != nil {
		return err
	}
	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		if err = applyMigration(ctx, db, file); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, file string) error {
	var applied int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM schema_migrations WHERE name = ?`, file).Scan(&applied)
	if err != nil || applied > 0 {
		return err
	}
	script, err := migrationFS.ReadFile(file)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, string(script)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)`,
		file, micros(time.Now()))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// queryer is what *sql.DB and *sql.Tx share, so a query runs in either.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// storageErr maps a driver error to the errors a Store reports.
func storageErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return storage.ErrNotFound
	}
	var e *sqlitedriver.Error
	if errors.As(err, &e) {
		switch e.Code() {
		case codeForeignKey:
			return storage.ErrNotFound
		case codeUnique, codePrimaryKey:
			return storage.ErrConflict
		}
	}
	return err
}

// micros is how a timestamp is stored: unix microseconds, the precision of
// Postgres.
func micros(t time.Time) int64 {
	return t.UnixMicro()
}

func fromMicros(us int64) time.Time {
	return time.UnixMicro(us).UTC()
}

// now is the current time at stored precision.
func now() time.Time {
	return time.UnixMicro(time.Now().UnixMicro()).UTC()
}

func nullMicros(t *time.Time) any {
	if t == nil {
		return nil
	}
	return micros(*t)
}

func timePtr(us sql.NullInt64) *time.Time {
	if !us.Valid {
		return nil
	}
	t := fromMicros(us.Int64)
	return &t
}

func inTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
