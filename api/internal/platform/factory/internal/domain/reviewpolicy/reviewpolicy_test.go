package reviewpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain/reviewpolicy"
)

func TestFor(t *testing.T) {
	required := reviewpolicy.For(true, "owner")
	assert.True(t, required.HumanReview)
	assert.Equal(t, "owner", required.Reviewer)

	auto := reviewpolicy.For(false, "owner")
	assert.False(t, auto.HumanReview)
	assert.Empty(t, auto.Reviewer)
}
