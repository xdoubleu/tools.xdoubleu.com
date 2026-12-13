package runner

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReviewerForIsTheOwnerOnlyWhenReviewIsRequired(t *testing.T) {
	var review, auto ClaimedJob
	review.RepoOwner, review.RequireReview = "owner", true
	auto.RepoOwner = "owner"

	assert.Equal(t, "owner", reviewerFor(&review, false))
	assert.Empty(t, reviewerFor(&review, true), "a draft is not ready to review")
	assert.Empty(t, reviewerFor(&auto, false))
}
