package protomap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/games/api/inbound/protomap"
	"tools.xdoubleu.com/apps/games/api/internal/domain"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
)

func TestPlayMode(t *testing.T) {
	solo := gamesv1.PlayMode_PLAY_MODE_SOLO
	coOp := gamesv1.PlayMode_PLAY_MODE_CO_OP
	all := gamesv1.PlayMode_PLAY_MODE_ALL
	unspecified := gamesv1.PlayMode_PLAY_MODE_UNSPECIFIED

	tests := map[*gamesv1.PlayMode]domain.PlayMode{
		nil:          domain.PlayModeAll,
		&solo:        domain.PlayModeSolo,
		&coOp:        domain.PlayModeCoOp,
		&all:         domain.PlayModeAll,
		&unspecified: domain.PlayModeAll,
	}
	for input, want := range tests {
		assert.Equal(t, want, protomap.PlayMode(input))
	}
}

func TestPlayModeAndDateRangeDefaults(t *testing.T) {
	unknown := gamesv1.PlayMode(99)
	assert.Equal(t, domain.PlayModeAll, protomap.PlayMode(&unknown))

	start, end := protomap.DateRange("2026-01-02", "2026-03-04")
	assert.Equal(t, "2026-01-02", start.Format(domain.ProgressDateFormat))
	assert.Equal(t, "2026-03-04", end.Format(domain.ProgressDateFormat))
}
