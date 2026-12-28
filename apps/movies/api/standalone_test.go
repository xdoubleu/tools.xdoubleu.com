package movies_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// Its own program migrates a database that already has everything, too.
func TestStandaloneMigrates(t *testing.T) {
	db, err := pgxpool.New(t.Context(), testhelper.NewTestConfig().DBDsn)
	require.NoError(t, err)
	t.Cleanup(db.Close)

	//nolint:exhaustruct // only the app is migrated
	app := movies.Standalone{Movies: newApp("someone", nil)}

	require.NoError(t, app.ApplyMigrations(t.Context(), db))

	db.Close()
	require.Error(t, app.ApplyMigrations(t.Context(), db))
}
