package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

func TestATaskParkedOnAnOpenPullRequestIsLeftToThePoll(t *testing.T) {
	parked := &domain.Task{ //nolint:exhaustruct // only the wait and the state
		Wait:    &domain.TaskWait{Kind: domain.WaitPullRequest}, //nolint:exhaustruct // kind
		PRState: "open",
	}
	assert.True(t, parkedOnOpenPullRequest(parked))

	parked.PRState = StateMerged
	assert.False(t, parkedOnOpenPullRequest(parked), "a merged one is settled")

	owner := &domain.Task{ //nolint:exhaustruct // only the wait and the state
		Wait: &domain.TaskWait{Kind: domain.WaitOwner}, //nolint:exhaustruct // kind
	}
	assert.False(t, parkedOnOpenPullRequest(owner))
	assert.False(t, parkedOnOpenPullRequest(&domain.Task{})) //nolint:exhaustruct // none
}
