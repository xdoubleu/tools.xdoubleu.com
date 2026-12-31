package postgres_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
)

func TestListForSyncReturnsPaths(t *testing.T) {
	owner := "sync-paths-owner-" + t.Name()
	pathID, _ := learningpathstest.SeedPath(t, testDB, owner)
	repo := lpdb.New(testDB).LearningPaths
	paths, err := repo.ListForSync(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, paths, 1)
	assert.Equal(t, pathID, paths[0].ID)
	assert.Equal(t, owner, paths[0].UserID)
}

func TestListSyncUserIDs(t *testing.T) {
	owner := "sync-users-owner-" + t.Name()
	learningpathstest.SeedPath(t, testDB, owner)
	repo := lpdb.New(testDB).LearningPaths
	ids, err := repo.ListSyncUserIDs(t.Context())
	require.NoError(t, err)
	assert.Contains(t, ids, owner)
}
