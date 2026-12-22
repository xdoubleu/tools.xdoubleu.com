package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

type createJobs struct {
	JobStore
	created []models.Job
}

func (c *createJobs) Create(_ context.Context, j models.Job) (*models.Job, error) {
	c.created = append(c.created, j)
	return &j, nil
}

func TestATimedOutJobIsRetriedOnceFromItsSession(t *testing.T) {
	store := &createJobs{}                       //nolint:exhaustruct // test
	svc := &JobService{jobs: newJobRoles(store)} //nolint:exhaustruct // test
	job := &models.Job{                          //nolint:exhaustruct // test
		ID: uuid.New(), TaskID: uuid.New(), Branch: "agent/x", SessionID: "s1",
		Prompt: "do it",
	}

	ok, err := svc.retryTimeout(t.Context(), job, "Timed out after 60 minutes.\n\nx")
	require.NoError(t, err)
	assert.True(t, ok)
	require.Len(t, store.created, 1)
	assert.Equal(t, models.TimeoutRetryAuthor, store.created[0].CreatedBy)
	assert.Equal(t, timeoutContinuation, store.created[0].Prompt)
	assert.Equal(t, "agent/x", store.created[0].Branch)

	ok, err = svc.retryTimeout(t.Context(), job, "The agent exited with status 1.")
	require.NoError(t, err)
	assert.False(t, ok, "only a timeout is retried")

	job.CreatedBy = models.TimeoutRetryAuthor
	ok, err = svc.retryTimeout(t.Context(), job, "Timed out after 60 minutes.")
	require.NoError(t, err)
	assert.False(t, ok, "a retry is not retried again")
	assert.Len(t, store.created, 1)
}
