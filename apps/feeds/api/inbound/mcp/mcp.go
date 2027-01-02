// Package mcp exposes the feeds app's read RPCs as MCP tools.
package mcp

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	"tools.xdoubleu.com/common/api/connecttools"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/mcptools"
)

type mcpListCuratedArgs struct {
	Limit  int32 `json:"limit,omitempty"  jsonschema:"page size, 0 for default (10)"`
	Offset int32 `json:"offset,omitempty" jsonschema:"ranked items to skip"`
}

//nolint:lll // struct tags can't wrap
type mcpListItemsArgs struct {
	FeedID       string `json:"feed_id,omitempty"       jsonschema:"restrict to one feed"`
	View         string `json:"view,omitempty"          jsonschema:"saved, expired or filtered; default saved"`
	Limit        int32  `json:"limit,omitempty"         jsonschema:"page size, 0 for default"`
	Offset       int32  `json:"offset,omitempty"        jsonschema:"page offset"`
	UnreadOnly   bool   `json:"unread_only,omitempty"   jsonschema:"exclude read items"`
	FilteredOnly bool   `json:"filtered_only,omitempty" jsonschema:"only items filter rules hide, with the rule; ignores unread_only"`
}

// Account returns who a user of the server with the tools is in Feeds.
type Account func(ctx context.Context, userID string) (string, error)

// Register exposes the app's read-only RPCs as MCP tools, scoped to the
// caller.
func Register(
	add *mcptools.Tools,
	feeds *services.FeedService,
	logger *slog.Logger,
	account Account,
) {
	t := tools{feeds: feeds, logger: logger, account: account}

	mcptools.AddReadTool(add, "feeds_list_feeds",
		"The user's RSS/Atom and email-newsletter feed subscriptions.",
		t.mcpListFeeds)
	mcptools.AddReadTool(add, "feeds_list_items",
		"Items ingested by any of the user's feeds, or with filtered_only "+
			"the ones filter rules hide. Article bodies are omitted — use "+
			"feeds_get_item for one item's content.",
		t.mcpListItems)
	mcptools.AddReadTool(add, "feeds_get_item",
		"One feed item including its extracted article body.", t.mcpGetItem)
	mcptools.AddReadTool(add, "feeds_list_filter_rules",
		"The user's rules hiding feed items by category or title, each with "+
			"how many items it filtered.", t.mcpListFilterRules)
	mcptools.AddReadTool(add, "feeds_get_filter_rule_suggestions",
		"Feed categories the user rarely reads (at least 10 items in the last "+
			"90 days, at most 10% read), not yet covered by a rule or "+
			"dismissed, as candidate category filter rules.",
		t.mcpGetFilterRuleSuggestions)
	mcptools.AddReadTool(add, "feeds_list_curated",
		"The user's curated feed: unread items ranked from their open, read "+
			"and dismiss signals, each with source, summary and why it ranks.",
		t.mcpListCurated)
	mcptools.AddReadTool(add, "feeds_get_drop_suggestions",
		"Feeds the user rarely engages with, not yet dismissed, as candidates "+
			"to unsubscribe from.", t.mcpGetDropSuggestions)
}

type tools struct {
	feeds   *services.FeedService
	logger  *slog.Logger
	account Account
}

type mcpGetItemArgs struct {
	ItemID string `json:"item_id" jsonschema:"the item's id"`
}

// caller returns who calls a tool, as Feeds knows them.
func (a Account) caller(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.NewError(connect.CodeUnauthenticated, "unauthorized")
	}
	return a(ctx, user.ID)
}

func parseID(raw, what string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.NewError(
			connect.CodeInvalidArgument, "invalid "+what+" ID",
		)
	}
	return id, nil
}

func (t tools) mcpListFeeds(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	feeds, err := t.feeds.List(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]Feed, len(feeds))
	for i, f := range feeds {
		out[i] = feedFrom(f)
	}
	return &ListFeedsResponse{Feeds: out}, nil
}

func (t tools) mcpListItems(
	ctx context.Context, args mcpListItemsArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	var feedID *uuid.UUID
	if args.FeedID != "" {
		parsed, perr := parseID(args.FeedID, "feed")
		if perr != nil {
			return nil, perr
		}
		feedID = &parsed
	}
	view := services.ViewInbox
	switch args.View {
	case "", "saved":
	case "expired":
		view = services.ViewExpired
	case "filtered":
		view = services.ViewFiltered
	default:
		return nil, connect.NewError(
			connect.CodeInvalidArgument, "view must be saved, expired or filtered",
		)
	}
	if args.FilteredOnly {
		view = services.ViewFiltered
	}
	items, hasMore, err := t.feeds.ListItems(
		ctx, uid, args.Limit, args.Offset, args.UnreadOnly, feedID, false, view,
	)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]Item, len(items))
	for i, item := range items {
		out[i] = itemFrom(item)
	}
	return &ListFeedItemsResponse{Items: out, HasMore: hasMore}, nil
}

func (t tools) mcpGetItem(
	ctx context.Context, args mcpGetItemArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	itemID, err := parseID(args.ItemID, "item")
	if err != nil {
		return nil, err
	}
	item, err := t.feeds.GetItem(ctx, uid, itemID)
	if err != nil {
		if errors.Is(err, database.ErrResourceNotFound) {
			t.logger.WarnContext(ctx, "feed item not found",
				"item_id", itemID, "user_id", uid)
		}
		return nil, connecttools.MapError(err)
	}
	return &GetFeedItemResponse{Item: itemFrom(*item)}, nil
}

func (t tools) mcpListFilterRules(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := t.feeds.ListFilterRules(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]FilterRule, len(rules))
	for i, r := range rules {
		out[i] = filterRuleFrom(r)
	}
	return &ListFilterRulesResponse{Rules: out}, nil
}

func (t tools) mcpGetFilterRuleSuggestions(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	suggestions, err := t.feeds.GetFilterRuleSuggestions(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]FilterRuleSuggestion, len(suggestions))
	for i, sg := range suggestions {
		out[i] = filterRuleSuggestionFrom(sg)
	}
	return &GetFilterRuleSuggestionsResponse{Suggestions: out}, nil
}

func (t tools) mcpListCurated(
	ctx context.Context, args mcpListCuratedArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	items, hasMore, err := t.feeds.ListCuratedPage(
		ctx, uid, int(args.Limit), int(args.Offset),
	)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]CuratedItem, len(items))
	for i, it := range items {
		out[i] = curatedItemFrom(it)
	}
	return &ListCuratedFeedResponse{Items: out, HasMore: hasMore}, nil
}

func (t tools) mcpGetDropSuggestions(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	uid, err := t.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	suggestions, err := t.feeds.GetDropSuggestions(ctx, uid)
	if err != nil {
		return nil, connecttools.MapError(err)
	}
	out := make([]DropSuggestion, len(suggestions))
	for i, sg := range suggestions {
		out[i] = dropSuggestionFrom(sg)
	}
	return &GetDropSuggestionsResponse{Suggestions: out}, nil
}
