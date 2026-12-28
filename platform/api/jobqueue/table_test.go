package jobqueue_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/repositories"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// undone is a database whose changes are taken back at the end of the test.
type undone struct{ pgx.Tx }

func (u undone) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return u.Begin(ctx)
}

func (undone) Ping(context.Context) error { return nil }

func TestAnAppsOwnDatabaseRemembersItsJobs(t *testing.T) {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	t.Cleanup(db.Close)
	begun, err := db.Begin(t.Context())
	require.NoError(t, err)
	defer func() { _ = begun.Rollback(t.Context()) }()
	tx := undone{begun}
	_, err = tx.Exec(t.Context(), "DROP SCHEMA IF EXISTS global CASCADE")
	require.NoError(t, err)

	require.NoError(t, jobqueue.CreateTable(t.Context(), tx))
	runs := repositories.NewJobRunsRepository(tx)
	at := time.Now().Truncate(time.Second)
	require.NoError(t, runs.Insert(t.Context(), domain.JobRun{
		JobID: "nightly", StartedAt: at, DurationMs: 5, Success: true, Error: "",
	}))

	// The next start keeps what is there.
	require.NoError(t, jobqueue.CreateTable(t.Context(), tx))
	last, err := runs.LastSuccessAt(t.Context(), "nightly")
	require.NoError(t, err)
	require.NotNil(t, last)
	assert.True(t, at.Equal(*last))
}
