package factory

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type userForJobAccounts struct {
	JobAccounts
	user uuid.UUID
}

func (a userForJobAccounts) UserForJob(
	context.Context, uuid.UUID,
) (uuid.UUID, bool, error) {
	return a.user, true, nil
}

func TestAccountsPortPassesUserForJobThrough(t *testing.T) {
	user := uuid.New()
	port := adaptAccounts(userForJobAccounts{JobAccounts: nil, user: user})

	got, ok, err := port.UserForJob(t.Context(), uuid.New())

	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, user, got)
}
