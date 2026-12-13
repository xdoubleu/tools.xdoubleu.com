package runner

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReviewerForIsTheOwnerOnlyWhenReviewIsRequired(t *testing.T) {
	review := &ClaimedJob{RepoOwner: "owner", RequireReview: true}
	auto := &ClaimedJob{RepoOwner: "owner", RequireReview: false}

	assert.Equal(t, "owner", reviewerFor(review, false))
	assert.Empty(t, reviewerFor(review, true), "a draft is not ready to review")
	assert.Empty(t, reviewerFor(auto, false))
}
