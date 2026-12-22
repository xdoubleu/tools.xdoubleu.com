package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

func TestATaskParkedOnAnOpenPullRequestIsLeftToThePoll(t *testing.T) {
	parked := &models.Task{ //nolint:exhaustruct // only the wait and the state
		Wait:    &models.TaskWait{Kind: models.WaitPullRequest}, //nolint:exhaustruct // kind
		PRState: "open",
	}
	assert.True(t, parkedOnOpenPullRequest(parked))

	parked.PRState = StateMerged
	assert.False(t, parkedOnOpenPullRequest(parked), "a merged one is settled")

	owner := &models.Task{ //nolint:exhaustruct // only the wait and the state
		Wait: &models.TaskWait{Kind: models.WaitOwner}, //nolint:exhaustruct // kind
	}
	assert.False(t, parkedOnOpenPullRequest(owner))
	assert.False(t, parkedOnOpenPullRequest(&models.Task{})) //nolint:exhaustruct // none
}
