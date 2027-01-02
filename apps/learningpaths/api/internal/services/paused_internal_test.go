package services

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/kit/database"
)

func TestSetPaused_StoresFlag(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	require.NoError(t, svc.SetPaused(t.Context(), uuid.New(), "owner", true))
	require.NoError(t, svc.SetPaused(t.Context(), uuid.New(), "owner", false))
	assert.Equal(t, []bool{true, false}, store.pausedWrites)
}

func TestSetPaused_OtherUserNotFound(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	err := svc.SetPaused(t.Context(), uuid.New(), "other", true)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.Empty(t, store.pausedWrites)
}

func TestSetPaused_PropagatesErrors(t *testing.T) {
	dbErr := errors.New("db error")
	for name, store := range map[string]*fakeLearningPathsStore{
		"get": {getErr: dbErr},
		"set": {lp: newFixture(), setPausedErr: dbErr},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newTestService(store)
			err := svc.SetPaused(t.Context(), uuid.New(), "owner", true)
			assert.ErrorIs(t, err, dbErr)
		})
	}
}
