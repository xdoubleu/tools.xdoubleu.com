package postgres_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	"tools.xdoubleu.com/internal/kit/crypto"
)

func TestReplaceModules_KeepsDue(t *testing.T) {
	testSealer, err := crypto.New(testCfg.EncryptionKey)
	require.NoError(t, err)
	repo := lpdb.New(testDB, testSealer).LearningPaths
	ctx := t.Context()

	pathID, _ := learningpathstest.SeedPath(t, testDB, "module-due-user")

	//nolint:exhaustruct //fixture sets only the fields under test
	modules := []domain.Module{{
		Title: "M1",
		Items: []domain.Item{{Description: "read", Due: "every day at 20:00"}},
	}}
	require.NoError(t, repo.ReplaceModules(ctx, pathID, modules))
	got, err := repo.GetModules(ctx, pathID)
	require.NoError(t, err)
	assert.Equal(t, "every day at 20:00", got[0].Items[0].Due)
}
