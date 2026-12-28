// Package mcp exposes the games app's read RPCs as MCP tools.
package mcp

import (
	"context"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/games/api/inbound/protomap"
	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/services"
	gamesv1 "tools.xdoubleu.com/gen/games/v1"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/connecttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

type gameIDArgs struct {
	GameID int32 `json:"game_id" jsonschema:"games-app game id"`
}

type steamRangeArgs struct {
	DateStart string `json:"date_start,omitempty" jsonschema:"window start (YYYY-MM-DD)"`
	DateEnd   string `json:"date_end,omitempty"   jsonschema:"window end (YYYY-MM-DD)"`
}

// bucketArgs indexes services.DistributionLabels (0 = 0-9%, ..., 10 = 100%).
// Keep the documented range in step with it, or agents miss buckets.
type bucketArgs struct {
	Bucket int32  `json:"bucket,omitempty" jsonschema:"bucket (0-10; 10=100%)"`
	Mode   string `json:"mode,omitempty"   jsonschema:"play mode: all, solo or co-op"`
}

// Account returns who a user of the server with the tools is in Games.
type Account func(ctx context.Context, userID string) (string, error)

type tools struct {
	s       *services.Services
	account Account
}

// Register exposes the app's read-only RPCs as MCP tools, scoped to the
// caller.
func Register(add *mcptools.Tools, svc *services.Services, account Account) {
	t := tools{s: svc, account: account}

	mcptools.AddReadTool(add, "games_get_steam",
		"Steam backlog overview: not-started/in-progress/completed games, "+
			"backlog size, completion-rate progress (current_rate skips "+
			"not-started games, real_rate counts them as 0%), and the delisted games "+
			"absent from every list (in_completion_average says which of "+
			"those still count towards the rate).", t.mcpGetSteam)
	mcptools.AddReadTool(add, "games_get_steam_game",
		"A single Steam game with its achievements.", t.mcpGetSteamGame)
	mcptools.AddReadTool(add, "games_get_steam_distribution",
		"Games in one completion-rate distribution bucket.",
		t.mcpGetSteamDistribution)
	mcptools.AddReadTool(add, "games_get_recently_active_games",
		"Games with recently unlocked achievements.",
		t.mcpGetRecentlyActiveGames)
	mcptools.AddReadTool(add, "games_get_wishlist",
		"The user's synced Steam wishlist, highest priority first.",
		t.mcpGetWishlist)
	mcptools.AddReadTool(add, "games_get_series",
		"The user's owned games grouped by Wikidata series (P179), each "+
			"ordered by position, with played and completed counts.",
		t.mcpGetSeries)
	mcptools.AddReadTool(add, "games_get_wikidata_gaps",
		"Library games the weekly Wikidata sync found lacking: gap is no_item "+
			"(no Wikidata item), no_series (item without a series) or "+
			"no_position (series without a position). Games not yet synced "+
			"are not listed.", t.mcpGetWikidataGaps)
	mcptools.AddReadTool(add, "games_get_integrations",
		"The user's games-app integration settings (Steam user id).",
		t.mcpGetIntegrations)
}

func (t tools) userID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.NewError(connect.CodeUnauthenticated, "unauthorized")
	}
	return t.account(ctx, user.ID)
}

func (t tools) mcpGetSteam(
	ctx context.Context, args steamRangeArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	dateStart, dateEnd := protomap.DateRange(args.DateStart, args.DateEnd)
	o, err := t.s.Library.GetSteam(
		ctx, uid, dateStart, dateEnd, domain.PlayModeAll,
	)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetSteamResponse{Steam: protomap.Steam(o)}, nil
}

func (t tools) mcpGetSteamGame(
	ctx context.Context, args gameIDArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	d, err := t.s.Library.GetSteamGame(ctx, uid, int(args.GameID))
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetSteamGameResponse{Data: protomap.SteamGame(d)}, nil
}

func (t tools) mcpGetSteamDistribution(
	ctx context.Context, args bucketArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	mode, err := domain.ParsePlayMode(args.Mode)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	label, bucketGames, err := t.s.Progress.GetDistributionBucket(
		ctx, uid, int(args.Bucket), mode,
	)
	if err != nil {
		return nil, connecttools.MapError(
			err,
			connecttools.Code(services.ErrInvalidBucket, connect.CodeInvalidArgument),
		)
	}
	return &gamesv1.GetSteamDistributionResponse{
		Data: &gamesv1.SteamDistributionResponse{
			Label: label,
			Games: protomap.Games(bucketGames),
		},
	}, nil
}

func (t tools) mcpGetRecentlyActiveGames(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	games, err := t.s.Steam.GetRecentlyActive(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetRecentlyActiveGamesResponse{
		Games: protomap.RecentGames(games),
	}, nil
}

func (t tools) mcpGetIntegrations(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	integrations, err := t.s.Integrations.Get(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetIntegrationsResponse{
		Integrations: &gamesv1.Integrations{SteamUserId: integrations.SteamUserID},
	}, nil
}

func (t tools) mcpGetWishlist(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	items, err := t.s.Steam.GetWishlist(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetWishlistResponse{Games: protomap.Wishlist(items)}, nil
}

func (t tools) mcpGetSeries(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	series, err := t.s.Series.GetSeries(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetSeriesResponse{Series: protomap.Series(series)}, nil
}

func (t tools) mcpGetWikidataGaps(
	ctx context.Context, _ mcptools.NoArgs,
) (proto.Message, error) {
	uid, err := t.userID(ctx)
	if err != nil {
		return nil, err
	}
	gaps, err := t.s.Wikidata.Gaps(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	return &gamesv1.GetWikidataGapsResponse{Gaps: protomap.WikidataGaps(gaps)}, nil
}
