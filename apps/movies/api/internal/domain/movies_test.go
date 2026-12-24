package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
)

func TestIsRating(t *testing.T) {
	assert.True(t, domain.IsRating(nil), "unrated")
	for _, n := range []int{1, 3, 5} {
		assert.True(t, domain.IsRating(&n), n)
	}
	for _, n := range []int{0, 6, -1} {
		assert.False(t, domain.IsRating(&n), n)
	}
}
