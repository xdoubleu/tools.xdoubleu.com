package testhelper

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/logging"
)

// TestDBMaxConns caps a test process's pool. Four packages run at once and
// worktrees test in parallel against one Postgres, so stay well below the
// production pool size.
const TestDBMaxConns = 8

const (
	testDBConnectTimeout   = 5
	testDBSleepBeforeRetry = 15 * time.Second
	testDBMaxRetryDuration = 30 * time.Second
)

// ConnectTestDB connects to PostgreSQL using standard test parameters.
func ConnectTestDB(dsn string) *pgxpool.Pool {
	db, err := postgres.Connect(
		logging.NewNopLogger(),
		dsn,
		TestDBMaxConns,
		"15m",
		testDBConnectTimeout,
		testDBSleepBeforeRetry,
		testDBMaxRetryDuration,
	)
	if err != nil {
		panic(err)
	}
	return db
}
