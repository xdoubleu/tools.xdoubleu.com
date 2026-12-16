package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type noGitHub struct{ GitHub }

func TestGitHubRefHoldsWhatItIsSetToAndNothingWhenEmpty(t *testing.T) {
	var none *GitHubRef
	assert.Nil(t, none.Get())

	ref := NewGitHubRef(nil)
	assert.Nil(t, ref.Get())

	gh := noGitHub{GitHub: nil}
	ref.Set(gh)
	assert.Equal(t, gh, ref.Get())

	ref.Set(nil)
	assert.Nil(t, ref.Get())
}
