package mcp

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

//nolint:exhaustruct // zero values are the point of these tests
func TestToolsRequireUser(t *testing.T) {
	ctx := t.Context()
	tl := tools{account: sameAccount}
	calls := map[string]func() error{
		"feeds": func() error {
			_, err := tl.mcpListFeeds(ctx, mcptools.NoArgs{})
			return err
		},
		"items": func() error {
			_, err := tl.mcpListItems(ctx, mcpListItemsArgs{})
			return err
		},
		"item": func() error {
			_, err := tl.mcpGetItem(ctx, mcpGetItemArgs{})
			return err
		},
		"rules": func() error {
			_, err := tl.mcpListFilterRules(ctx, mcptools.NoArgs{})
			return err
		},
		"curated": func() error {
			_, err := tl.mcpListCurated(ctx, mcpListCuratedArgs{})
			return err
		},
		"drops": func() error {
			_, err := tl.mcpGetDropSuggestions(ctx, mcptools.NoArgs{})
			return err
		},
		"suggestions": func() error {
			_, err := tl.mcpGetFilterRuleSuggestions(ctx, mcptools.NoArgs{})
			return err
		},
	}
	for name, call := range calls {
		err := call()
		require.Error(t, err, name)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), name)
	}
}

//nolint:exhaustruct // zero values are the point of these tests
func TestToolsRejectMalformedIDs(t *testing.T) {
	//nolint:exhaustruct // only the ID matters
	ctx := context.WithValue(
		t.Context(), constants.UserContextKey, shareddomain.User{ID: "u"},
	)
	tl := tools{account: sameAccount}

	_, err := tl.mcpListItems(ctx, mcpListItemsArgs{FeedID: "nope"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = tl.mcpGetItem(ctx, mcpGetItemArgs{ItemID: "nope"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = tl.mcpListItems(ctx, mcpListItemsArgs{View: "bogus"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func sameAccount(_ context.Context, userID string) (string, error) {
	return userID, nil
}
