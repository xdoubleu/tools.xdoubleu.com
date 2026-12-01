package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/internal/models"
)

func TestParsePlayMode(t *testing.T) {
	valid := map[string]models.PlayMode{
		"":      models.PlayModeAll,
		"all":   models.PlayModeAll,
		"solo":  models.PlayModeSolo,
		"co-op": models.PlayModeCoOp,
	}
	for input, want := range valid {
		got, err := models.ParsePlayMode(input)
		require.NoError(t, err, input)
		assert.Equal(t, want, got, input)
	}

	_, err := models.ParsePlayMode("bogus")
	require.Error(t, err)
}

func TestPlayModeMatches(t *testing.T) {
	assert.True(t, models.PlayModeAll.Matches(true))
	assert.True(t, models.PlayModeAll.Matches(false))
	assert.False(t, models.PlayModeSolo.Matches(true))
	assert.True(t, models.PlayModeSolo.Matches(false))
	assert.True(t, models.PlayModeCoOp.Matches(true))
	assert.False(t, models.PlayModeCoOp.Matches(false))
}
