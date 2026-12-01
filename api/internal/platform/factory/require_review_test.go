package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setRequireReview flips the seeded repo's review requirement and puts it back.
func setRequireReview(t *testing.T, on bool) {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.repos SET require_review = $1 WHERE id = $2`, on, seededRepoID(t))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, cleanErr := testDB.Exec(context.Background(),
			`UPDATE factory.repos SET require_review = false WHERE id = $1`, seededRepoID(t))
		require.NoError(t, cleanErr)
	})
}

func TestClaimCarriesTheReposReviewRequirement(t *testing.T) {
	setRequireReview(t, true)
	env := browserJobEnv(t)
	task := env.newTask(t, "Needs a review")

	env.run(t, task.Id)
	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.True(t, claimed.RequireReview, "the runner opens the PR without auto-merge")
}

func TestClaimLeavesReviewOffByDefault(t *testing.T) {
	env := browserJobEnv(t)
	task := env.newTask(t, "No review needed")

	env.run(t, task.Id)
	claimed := env.claim(t)
	require.NotNil(t, claimed)
	assert.False(t, claimed.RequireReview)
}
