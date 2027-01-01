package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/config"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// itself is for a server where people have the same IDs as in Games.
func itself(_ context.Context, userID string) (string, error) { return userID, nil }

//nolint:exhaustruct // zero values are the point of these tests
func TestToolsRequireUser(t *testing.T) {
	ctx := t.Context()
	tl := tools{}
	calls := map[string]func() error{
		"steam": func() error { _, err := tl.mcpGetSteam(ctx, steamRangeArgs{}); return err },
		"game":  func() error { _, err := tl.mcpGetSteamGame(ctx, gameIDArgs{}); return err },
		"dist": func() error {
			_, err := tl.mcpGetSteamDistribution(ctx, bucketArgs{})
			return err
		},
		"recent": func() error {
			_, err := tl.mcpGetRecentlyActiveGames(ctx, mcptools.NoArgs{})
			return err
		},
		"integrations": func() error {
			_, err := tl.mcpGetIntegrations(ctx, mcptools.NoArgs{})
			return err
		},
		"series": func() error {
			_, err := tl.mcpGetSeries(ctx, mcptools.NoArgs{})
			return err
		},
		"wikidata": func() error {
			_, err := tl.mcpGetWikidataGaps(ctx, mcptools.NoArgs{})
			return err
		},
		"wishlist": func() error {
			_, err := tl.mcpGetWishlist(ctx, mcptools.NoArgs{})
			return err
		},
	}
	for name, call := range calls {
		err := call()
		require.Error(t, err, name)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), name)
	}
}

// TestGetSteamDistributionRejectsInvalidMode: the mode argument is validated
// before the read, so a typo is an invalid-argument error.
func TestGetSteamDistributionRejectsInvalidMode(t *testing.T) {
	//nolint:exhaustruct // only the user id matters
	ctx := context.WithValue(
		t.Context(), constants.UserContextKey, shareddomain.User{ID: "u"},
	)

	//nolint:exhaustruct // the tool is not reached
	tl := tools{account: itself}
	_, err := tl.mcpGetSteamDistribution(ctx, bucketArgs{Bucket: 1, Mode: "bogus"})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	//nolint:exhaustruct // only Mode matters here
	_, err = tl.mcpGetSteam(ctx, steamRangeArgs{Mode: "bogus"})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

type fakeWikidataStore struct {
	gaps []domain.WikidataGap
	err  error
}

func (f fakeWikidataStore) Gaps(context.Context, string) ([]domain.WikidataGap, error) {
	return f.gaps, f.err
}

//nolint:exhaustruct // only the Wikidata store matters
func TestGetWikidataGaps(t *testing.T) {
	ctx := context.WithValue(
		t.Context(), constants.UserContextKey, shareddomain.User{ID: "u"},
	)
	store := fakeWikidataStore{
		gaps: []domain.WikidataGap{{GameID: 7, Name: "G", Gap: "no_item"}},
	}
	svc := services.New(
		ctx, nil, config.Config{}, nil, services.Stores{Wikidata: store}, nil, nil,
	)

	msg, err := tools{s: svc, account: itself}.mcpGetWikidataGaps(ctx, mcptools.NoArgs{})
	require.NoError(t, err)
	resp, ok := msg.(*GetWikidataGapsResponse)
	require.True(t, ok)
	require.Len(t, resp.Gaps, 1)
	assert.Equal(t, 7, resp.Gaps[0].GameID)
	assert.Equal(t, "no_item", resp.Gaps[0].Gap)

	data, err := json.Marshal(msg)
	require.NoError(t, err)
	var decoded struct {
		Gaps []struct {
			GameID int    `json:"game_id"`
			Gap    string `json:"gap"`
		} `json:"gaps"`
	}
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Len(t, decoded.Gaps, 1)
	assert.Equal(t, 7, decoded.Gaps[0].GameID)
	assert.Equal(t, "no_item", decoded.Gaps[0].Gap)

	store.err = errors.New("boom")
	svc = services.New(
		ctx, nil, config.Config{}, nil, services.Stores{Wikidata: store}, nil, nil,
	)
	_, err = tools{s: svc, account: itself}.mcpGetWikidataGaps(ctx, mcptools.NoArgs{})
	require.Error(t, err)
}

//nolint:exhaustruct // only name and version matter
func TestRegister(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	tools := mcptools.NewTools(srv, access.Of("games"))
	assert.NotPanics(t, func() { Register(tools.Users(), nil, nil) })
}
