package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

func TestParsePlayMode(t *testing.T) {
	valid := map[string]domain.PlayMode{
		"":      domain.PlayModeAll,
		"all":   domain.PlayModeAll,
		"solo":  domain.PlayModeSolo,
		"co-op": domain.PlayModeCoOp,
	}
	for input, want := range valid {
		got, err := domain.ParsePlayMode(input)
		require.NoError(t, err, input)
		assert.Equal(t, want, got, input)
	}

	_, err := domain.ParsePlayMode("bogus")
	require.Error(t, err)
}

func TestPlayModeMatches(t *testing.T) {
	assert.True(t, domain.PlayModeAll.Matches(true))
	assert.True(t, domain.PlayModeAll.Matches(false))
	assert.False(t, domain.PlayModeSolo.Matches(true))
	assert.True(t, domain.PlayModeSolo.Matches(false))
	assert.True(t, domain.PlayModeCoOp.Matches(true))
	assert.False(t, domain.PlayModeCoOp.Matches(false))
}
