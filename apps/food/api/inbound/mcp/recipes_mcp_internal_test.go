package mcp

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
)

//nolint:exhaustruct // zero values are the point of these tests
func TestWriteToolsRequireUser(t *testing.T) {
	ctx := t.Context()
	tl := &recipesTools{account: sameAccount}

	_, err := tl.mcpCreateRecipe(ctx, mcpCreateRecipeArgs{})
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	_, err = tl.mcpUpdateRecipe(ctx, mcpUpdateRecipeArgs{})
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

//nolint:exhaustruct // zero values are the point of these tests
func TestToolsRejectMalformedRecipeID(t *testing.T) {
	//nolint:exhaustruct // only the ID matters
	ctx := context.WithValue(
		t.Context(), constants.UserContextKey, shareddomain.User{ID: "u"},
	)
	tl := &recipesTools{account: sameAccount}

	_, err := tl.mcpUpdateRecipe(ctx, mcpUpdateRecipeArgs{ID: "nope"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = tl.mcpGetRecipe(ctx, mcpRecipeArgs{ID: "nope"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func sameAccount(_ context.Context, userID string) (string, error) {
	return userID, nil
}
