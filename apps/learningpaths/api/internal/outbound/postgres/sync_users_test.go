package postgres_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
)

func TestListSyncUserIDs(t *testing.T) {
	owner := "sync-users-owner-" + t.Name()
	learningpathstest.SeedPath(t, testDB, owner)
	repo := lpdb.New(testDB, nil).LearningPaths
	ids, err := repo.ListSyncUserIDs(t.Context())
	require.NoError(t, err)
	assert.Contains(t, ids, owner)
}
