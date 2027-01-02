package testhelper

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// Fuse lets a number of database calls through and fails the next one with Err.
type Fuse struct {
	Left  int
	Err   error
	Blown bool
}

func (f *Fuse) blow() bool {
	if f.Left == 0 {
		f.Blown = true
		return true
	}
	f.Left--
	return false
}

// FailingDB is DB with a Fuse on every call, commit and row scan. DB may be nil
// when the first call is the one to fail.
type FailingDB struct {
	postgres.DB
	Fuse *Fuse
}

// Exec implements postgres.DB.
func (d FailingDB) Exec(
	ctx context.Context, sql string, args ...any,
) (pgconn.CommandTag, error) {
	if d.Fuse.blow() {
		return pgconn.CommandTag{}, d.Fuse.Err
	}
	return d.DB.Exec(ctx, sql, args...)
}

// Query implements postgres.DB.
func (d FailingDB) Query(
	ctx context.Context, sql string, args ...any,
) (pgx.Rows, error) {
	if d.Fuse.blow() {
		return nil, d.Fuse.Err
	}
	rows, err := d.DB.Query(ctx, sql, args...)
	return failingRows{Rows: rows, fuse: d.Fuse}, err
}

// QueryRow implements postgres.DB.
func (d FailingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if d.Fuse.blow() {
		return failedRow{err: d.Fuse.Err}
	}
	return d.DB.QueryRow(ctx, sql, args...)
}

// Begin implements postgres.DB.
func (d FailingDB) Begin(ctx context.Context) (pgx.Tx, error) {
	if d.Fuse.blow() {
		return nil, d.Fuse.Err
	}
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return failingTx{Tx: tx, fuse: d.Fuse}, nil
}

type failedRow struct{ err error }

func (r failedRow) Scan(...any) error { return r.err }

type failingRows struct {
	pgx.Rows
	fuse *Fuse
}

func (r failingRows) Scan(dest ...any) error {
	if r.fuse.blow() {
		return r.fuse.Err
	}
	return r.Rows.Scan(dest...)
}

type failingTx struct {
	pgx.Tx
	fuse *Fuse
}

func (t failingTx) Exec(
	ctx context.Context, sql string, args ...any,
) (pgconn.CommandTag, error) {
	if t.fuse.blow() {
		return pgconn.CommandTag{}, t.fuse.Err
	}
	return t.Tx.Exec(ctx, sql, args...)
}

func (t failingTx) Query(
	ctx context.Context, sql string, args ...any,
) (pgx.Rows, error) {
	if t.fuse.blow() {
		return nil, t.fuse.Err
	}
	rows, err := t.Tx.Query(ctx, sql, args...)
	return failingRows{Rows: rows, fuse: t.fuse}, err
}

func (t failingTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if t.fuse.blow() {
		return failedRow{err: t.fuse.Err}
	}
	return t.Tx.QueryRow(ctx, sql, args...)
}

func (t failingTx) Commit(ctx context.Context) error {
	if t.fuse.blow() {
		return t.fuse.Err
	}
	return t.Tx.Commit(ctx)
}
