package services

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/platform/api/progresshistory"
)

// SteamStore is the storage the Steam service needs.
type SteamStore interface {
	gameReader
	gameAverages
	gameWriter
	wishlistStore
}

// gameReader reads the games a user owns.
type gameReader interface {
	GetAllGames(ctx context.Context, userID string) ([]domain.Game, error)
	GetDelisted(ctx context.Context, userID string) ([]domain.Game, error)
	GetBacklog(ctx context.Context, userID string) ([]domain.Game, error)
	GetInProgress(ctx context.Context, userID string) ([]domain.Game, error)
	GetCompleted(ctx context.Context, userID string) ([]domain.Game, error)
	GetRecentlyActiveGames(
		ctx context.Context,
		userID string,
		limit int,
	) ([]domain.RecentGame, error)
	GetGameByID(ctx context.Context, gameID int, userID string) (*domain.Game, error)
	GetAchievementsForGames(
		ctx context.Context,
		gameIDs []int,
		userID string,
	) (map[int][]domain.Achievement, error)
}

// gameAverages reads completion averages.
type gameAverages interface {
	GetAveragedGames(
		ctx context.Context,
		userID string,
		mode domain.PlayMode,
	) ([]domain.Game, error)
	GetAveragedGamesWithAchievements(
		ctx context.Context,
		userID string,
	) ([]domain.Game, error)
}

// gameWriter keeps what a sync and the user set.
type gameWriter interface {
	// SaveLibrary atomically stores a library sync: games, the fetched
	// games' achievements and the progress graph.
	SaveLibrary(
		ctx context.Context,
		userID string,
		games map[int]*domain.Game,
		achievements map[int][]domain.Achievement,
		labels, values []string,
	) error
	// SaveGame atomically stores one game's refresh and the progress graph.
	SaveGame(
		ctx context.Context,
		userID string,
		game *domain.Game,
		achievements []domain.Achievement,
		labels, values []string,
	) error
	GetLastSyncedAt(ctx context.Context, userID string) (*time.Time, error)
	SetFavourite(ctx context.Context, userID string, gameID int, favourite bool) error
	SetCoOp(ctx context.Context, userID string, gameID int, coOp bool) error
}

// wishlistStore keeps the wishlist.
type wishlistStore interface {
	GetWishlist(ctx context.Context, userID string) ([]domain.WishlistItem, error)
	ReplaceWishlist(
		ctx context.Context,
		userID string,
		items []domain.WishlistItem,
	) error
}

// SeriesStore reads a user's games grouped by Wikidata series.
type SeriesStore interface {
	GetSeriesGames(ctx context.Context, userID string) ([]domain.SeriesGame, error)
}

// ProgressStore is the progress-history storage plus the latest value.
type ProgressStore interface {
	progresshistory.Repository
	GetLatest(ctx context.Context, userID string) (string, error)
}

// IntegrationsStore stores a user's integration settings.
type IntegrationsStore interface {
	Get(ctx context.Context, userID string) (domain.UserIntegrations, error)
	Upsert(ctx context.Context, i domain.UserIntegrations) error
}

// Stores are the storage ports the services are built on.
type Stores struct {
	Steam        SteamStore
	Progress     ProgressStore
	Integrations IntegrationsStore
	Series       SeriesStore
	Wikidata     WikidataStore
}
