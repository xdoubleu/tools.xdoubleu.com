package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/kit/api/logging"
)

// movedTasteOn is what the old server has of Taste, with Taste's own database.
func movedTasteOn(t *testing.T) movedTaste {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	cfg.TasteDBDsn = serviceDBURL(t, "", name)
	logger := logging.NewNopLogger()
	require.NoError(t, taste.New(
		t.Context(), nil, logger, cfg, own, nil, nil,
		//nolint:exhaustruct // no catalogs needed
		taste.Catalogs{},
	).ApplyMigrations(t.Context(), own))
	moved := newMovedTaste(
		t.Context(), testApp.auth, logger, cfg, testApp.db, nil,
		//nolint:exhaustruct // no catalogs needed
		taste.Catalogs{},
	)
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved
}

func TestMovedTasteUsesItsOwnDatabaseAndKeepsJobs(t *testing.T) {
	moved := movedTasteOn(t)
	assert.Equal(t, "taste", moved.GetName())
	require.NoError(t, moved.Start())
	require.NoError(t, moved.ApplyMigrations(t.Context(), nil))
	account, err := accountIn(testApp.db)(t.Context(), subjectOf(t, freshTestUser(t)))
	require.ErrorIs(t, err, errNotLinked)
	assert.Empty(t, account)
}

func TestMovedTasteLegacyDatabaseRunsMigrations(t *testing.T) {
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	cfg := testApp.config
	moved := newMovedTaste(
		t.Context(), testApp.auth, logging.NewNopLogger(), cfg, testApp.db,
		nil,
		//nolint:exhaustruct // no catalogs needed
		taste.Catalogs{},
	)
	require.NoError(t, moved.ApplyMigrations(t.Context(), own))
}
