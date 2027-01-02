package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/trains/api/internal/domain"
	trainsdb "tools.xdoubleu.com/apps/trains/api/internal/outbound/postgres"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/testhelper"
)

// updatedDB reports one updated row and runs nothing.
type updatedDB struct{ postgres.DB }

func (updatedDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestSavedCommuteFailuresAreReturned(t *testing.T) {
	ctx := context.Background()
	injected := errors.New("injected")
	//nolint:exhaustruct // the calls fail before the fields are read
	commute := domain.SavedCommute{ID: uuid.New(), UserID: "u"}
	type commutes = *trainsdb.SavedCommutesRepository
	repo := func(db postgres.DB, left int, err error) commutes {
		f := &testhelper.Fuse{Left: left, Err: err, Blown: false}
		return trainsdb.New(testhelper.FailingDB{DB: db, Fuse: f}).SavedCommutes
	}

	_, err := repo(nil, 0, injected).Create(ctx, commute)
	assert.ErrorIs(t, err, injected)
	_, err = repo(nil, 0, injected).Update(ctx, commute)
	assert.ErrorIs(t, err, injected)
	// The row disappears between the update and the read back.
	_, err = repo(updatedDB{DB: nil}, 1, pgx.ErrNoRows).Update(ctx, commute)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}
