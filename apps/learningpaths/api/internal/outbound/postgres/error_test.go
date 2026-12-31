package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
)

// TestLearningPathsRepository_ErrorPropagation forces every method's error
// branch with an already-canceled context.
func TestLearningPathsRepository_ErrorPropagation(t *testing.T) {
	repos := lpdb.New(testDB)
	repo := repos.LearningPaths

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := repo.ListForUser(ctx, userID, 10, 0)
	assert.Error(t, err)

	_, err = repo.GetByID(ctx, uuid.New())
	assert.Error(t, err)

	//nolint:exhaustruct //other fields optional
	_, err = repo.Create(ctx, domain.LearningPath{UserID: userID, Title: "x"})
	assert.Error(t, err)

	//nolint:exhaustruct //other fields optional
	err = repo.Update(ctx, domain.LearningPath{ID: uuid.New(), UserID: userID})
	assert.Error(t, err)

	err = repo.Delete(ctx, uuid.New(), userID)
	assert.Error(t, err)

	//nolint:exhaustruct //other fields optional
	err = repo.ReplaceModules(ctx, uuid.New(), []domain.Module{{Title: "M1"}})
	assert.Error(t, err)

	_, err = repo.GetModules(ctx, uuid.New())
	assert.Error(t, err)

	//nolint:exhaustruct //other fields optional
	err = repo.ReplaceResources(ctx, uuid.New(), []domain.Resource{{Text: "x"}})
	assert.Error(t, err)

	_, err = repo.GetResources(ctx, uuid.New())
	assert.Error(t, err)

	err = repo.RecordItemProgress(ctx, uuid.New(), userID, true)
	assert.Error(t, err)

	_, err = repo.GetItemForUser(ctx, uuid.New(), userID)
	assert.Error(t, err)
}
