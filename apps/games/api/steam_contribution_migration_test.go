package games_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestContributionMigrationConvertsLegacyVarchar builds the older column
// shape, where contribution was VARCHAR and stored empty strings, then runs
// the migration that brings it in line with the REAL queries.
func TestContributionMigrationConvertsLegacyVarchar(t *testing.T) {
	ctx := t.Context()
	tx, err := testDB.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	_, err = tx.Exec(ctx, `
		ALTER TABLE games.steam_games
			ALTER COLUMN contribution DROP DEFAULT,
			ALTER COLUMN contribution DROP NOT NULL,
			ALTER COLUMN contribution TYPE VARCHAR(255)
				USING contribution::text,
			ALTER COLUMN contribution SET DEFAULT ''`)
	require.NoError(t, err)
	const user = "legacy-contribution-user"
	_, err = tx.Exec(ctx, `
		INSERT INTO games.steam_games (id, user_id, name, contribution)
		VALUES (1, $1, 'empty', ''), (2, $1, 'value', '0.25')`, user)
	require.NoError(t, err)

	raw, err := os.ReadFile("migrations/20261231093911_contribution_real.sql")
	require.NoError(t, err)
	up, _, found := strings.Cut(string(raw), "-- +goose Down")
	require.True(t, found)
	_, err = tx.Exec(ctx, up)
	require.NoError(t, err)

	var dataType string
	require.NoError(t, tx.QueryRow(ctx, `
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'games'
			AND table_name = 'steam_games'
			AND column_name = 'contribution'`).Scan(&dataType))
	assert.Equal(t, "real", dataType)

	rows, err := tx.Query(ctx, `
		SELECT contribution FROM games.steam_games
		WHERE user_id = $1 ORDER BY id`, user)
	require.NoError(t, err)
	defer rows.Close()
	var got []float32
	for rows.Next() {
		var value float32
		require.NoError(t, rows.Scan(&value))
		got = append(got, value)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []float32{0, 0.25}, got)
}
