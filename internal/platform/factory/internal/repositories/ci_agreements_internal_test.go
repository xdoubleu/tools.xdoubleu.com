package repositories

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

// writtenDB accepts every write and runs nothing.
type writtenDB struct{ postgres.DB }

func (writtenDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func TestCIAgreementsRecordReturnsADatabaseFailure(t *testing.T) {
	injected := errors.New("injected")
	for calls := range 2 {
		f := &testhelper.Fuse{Left: calls, Err: injected, Blown: false}
		repo := &CIAgreementsRepository{
			db: testhelper.FailingDB{DB: writtenDB{DB: nil}, Fuse: f},
		}

		_, _, err := repo.Record(context.Background(), "o", "r", "sha", true, true)

		assert.ErrorIs(t, err, injected, "database call %d", calls+1)
	}
}
