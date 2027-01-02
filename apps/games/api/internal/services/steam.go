package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

type SteamService struct {
	logger        *slog.Logger
	clientFactory func(apiKey string) SteamClient
	steamAPIKey   string
	steam         SteamStore
	accounts      *AccountsService
}

// SyncUser refreshes a user's Steam data without reporting progress.
func (service *SteamService) SyncUser(ctx context.Context, userID string) error {
	return service.SyncUserProgress(ctx, userID, nil)
}

// SyncUserProgress refreshes a user's Steam data: fetch and compute in memory,
// then persist in one transaction, so any error keeps the prior data. A
// per-game fetch failure only skips that game. progress, when set, reports how
// many games are done.
func (service *SteamService) SyncUserProgress(
	ctx context.Context,
	userID string,
	progress RefreshProgress,
) error {
	steamID, err := service.accounts.SteamID(ctx, userID)
	if err != nil {
		return err
	}
	if service.steamAPIKey == "" || steamID == "" {
		service.logger.DebugContext(
			ctx,
			"steam not configured for user",
			"userID",
			userID,
		)
		return nil
	}

	client := service.clientFactory(service.steamAPIKey)

	gamesMap, err := service.buildGamesMap(ctx, client, steamID, userID)
	if err != nil {
		return err
	}
	reportProgress(progress, 0, len(gamesMap))

	fetched := service.fetchAchievements(ctx, client, steamID, gamesMap, progress)

	// Include stored achievements of games whose fetch failed, so the progress
	// graph covers the whole library.
	complete, err := service.completeAchievements(ctx, userID, gamesMap, fetched)
	if err != nil {
		return err
	}

	markCompletionAverageMembership(gamesMap, complete)
	averaged := averagedGames(gamesMap)

	for id := range gamesMap {
		rows, ok := fetched[id]
		if !ok {
			// Fetch failed/skipped for this game: keep its existing values.
			continue
		}
		gamesMap[id].SetCalculatedInfo(rows, len(averaged))
	}

	labels, values := buildProgress(averagedAchievements(complete, gamesMap))

	err = service.steam.SaveLibrary(ctx, userID, gamesMap, fetched, labels, values)
	if err != nil {
		return err
	}

	service.syncWishlist(ctx, client, steamID, userID, gamesMap)
	return nil
}

// completeAchievements returns fetched rows plus stored rows for games whose
// fetch failed this run.
func (service *SteamService) completeAchievements(
	ctx context.Context,
	userID string,
	gamesMap map[int]*domain.Game,
	fetched map[int][]domain.Achievement,
) (map[int][]domain.Achievement, error) {
	complete := make(map[int][]domain.Achievement, len(gamesMap))
	for id, rows := range fetched {
		complete[id] = rows
	}

	missing := []int{}
	for id := range gamesMap {
		if _, ok := fetched[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return complete, nil
	}

	stored, err := service.steam.GetAchievementsForGames(ctx, missing, userID)
	if err != nil {
		return nil, err
	}
	for id, rows := range stored {
		complete[id] = rows
	}

	return complete, nil
}

// buildGamesMap merges owned and stored games. Owned games seed completion
// from the stored record so a failed fetch preserves it; unowned games are
// kept and marked delisted.
func (service *SteamService) buildGamesMap(
	ctx context.Context,
	client SteamClient,
	steamUserID string,
	userID string,
) (map[int]*domain.Game, error) {
	ownedResp, err := client.GetOwnedGames(ctx, steamUserID)
	if err != nil {
		return nil, err
	}
	service.logger.DebugContext(
		ctx,
		fmt.Sprintf("fetched %d owned games", len(ownedResp.Response.Games)),
	)

	existing, err := service.steam.GetAllGames(ctx, userID)
	if err != nil {
		return nil, err
	}
	existingByID := make(map[int]domain.Game, len(existing))
	for _, g := range existing {
		existingByID[g.ID] = g
	}

	images := service.ownedImages(ctx, client, ownedResp.Response.Games)

	gamesMap := map[int]*domain.Game{}
	for _, g := range ownedResp.Response.Games {
		imageURL, smallURL, headerURL := assetURLs(images, existingByID, g.AppID)
		game := domain.Game{
			ID:             g.AppID,
			Name:           g.Name,
			Playtime:       g.PlaytimeForever,
			CompletionRate: zeroRate,
			Contribution:   "0.0000",
			IsDelisted:     false,
			// set by markCompletionAverageMembership before persisting
			InCompletionAverage: false,
			ImageURL:            imageURL,
			SmallCapsuleURL:     smallURL,
			HeaderURL:           headerURL,
			LastSyncedAt:        time.Time{}, // set by DB via now() in UpsertGames
			Favourite:           false,       // user-set; never written by UpsertGames
			CoOp:                false,       // user-set; never written by UpsertGames
			LastPlayed:          rtimeLastPlayedToTime(g.RtimeLastPlayed),
		}
		if prev, ok := existingByID[g.AppID]; ok {
			game.CompletionRate = prev.CompletionRate
			game.Contribution = prev.Contribution
		}
		gamesMap[g.AppID] = &game
	}

	for _, g := range existing {
		if _, ok := gamesMap[g.ID]; ok {
			continue
		}
		service.logger.DebugContext(
			ctx,
			fmt.Sprintf("game '%s' (%d) is delisted", g.Name, g.ID),
		)
		delisted := g
		delisted.IsDelisted = true
		gamesMap[g.ID] = &delisted
	}

	return gamesMap, nil
}

// rtimeLastPlayedToTime converts rtime_last_played (Unix seconds, 0 = never).
func rtimeLastPlayedToTime(rtimeLastPlayed int64) *time.Time {
	if rtimeLastPlayed == 0 {
		return nil
	}
	t := time.Unix(rtimeLastPlayed, 0).UTC()
	return &t
}

func reportProgress(progress RefreshProgress, processed, total int) {
	if progress != nil {
		progress(processed, total)
	}
}

// fetchAchievements concurrently fetches achievement rows per game; a failed
// game is logged and omitted so its stored data is untouched.
func (service *SteamService) fetchAchievements(
	ctx context.Context,
	client SteamClient,
	steamUserID string,
	gamesMap map[int]*domain.Game,
	progress RefreshProgress,
) map[int][]domain.Achievement {
	const gamesPerWorker = 10
	eg, egCtx := errgroup.WithContext(ctx)
	eg.SetLimit(gamesPerWorker)

	total := len(gamesMap)
	mu := sync.Mutex{}
	processed := 0
	result := map[int][]domain.Achievement{}

	for id := range gamesMap {
		eg.Go(func() error {
			defer func() {
				mu.Lock()
				processed++
				current := processed
				mu.Unlock()
				reportProgress(progress, current, total)
			}()
			rows, err := service.fetchAchievementsForGame(
				egCtx,
				client,
				steamUserID,
				id,
			)
			if errors.Is(err, ErrNoSteamData) {
				service.logger.DebugContext(egCtx, fmt.Sprintf(
					"no achievements for %d; keeping existing data", id,
				))
				return nil
			}
			if err != nil {
				service.logger.WarnContext(egCtx, fmt.Sprintf(
					"failed to refresh achievements for %d; keeping existing data; error: %s",
					id,
					err,
				))
				return nil
			}

			mu.Lock()
			result[id] = rows
			mu.Unlock()
			return nil
		})
	}

	// All goroutines swallow their errors, so Wait never returns one.
	_ = eg.Wait()

	return result
}

func (service *SteamService) fetchAchievementsForGame(
	ctx context.Context,
	client SteamClient,
	steamUserID string,
	gameID int,
) ([]domain.Achievement, error) {
	playerResp, err := client.GetPlayerAchievements(ctx, steamUserID, gameID)
	if err != nil {
		return nil, err
	}

	schemaResp, err := client.GetSchemaForGame(ctx, gameID)
	if err != nil {
		return nil, err
	}

	schemas := schemaResp.Game.AvailableGameStats.Achievements
	schemaMap := make(map[string]AchievementSchema, len(schemas))
	for _, s := range schemas {
		schemaMap[s.Name] = s
	}

	globalPercents := service.fetchGlobalPercents(ctx, client, gameID)

	rows := buildAchievementRows(
		playerResp.PlayerStats.Achievements,
		schemas,
		schemaMap,
		globalPercents,
		gameID,
	)

	return service.dropArchived(ctx, client, gameID, rows), nil
}

// dropArchived removes retired achievements; on failure it keeps every row.
func (service *SteamService) dropArchived(
	ctx context.Context,
	client SteamClient,
	gameID int,
	rows []domain.Achievement,
) []domain.Achievement {
	archived, err := client.GetArchivedAchievements(ctx, gameID)
	if errors.Is(err, ErrNoSteamData) {
		return rows
	}
	if err != nil {
		service.logger.WarnContext(ctx, fmt.Sprintf(
			"failed to fetch archived achievements for %d; error: %s", gameID, err,
		))
		return rows
	}

	kept := rows[:0]
	for _, row := range rows {
		if !archived[row.Name] {
			kept = append(kept, row)
		}
	}
	return kept
}

// fetchGlobalPercents returns a game's global unlock percentages, or an empty
// map on failure.
func (service *SteamService) fetchGlobalPercents(
	ctx context.Context,
	client SteamClient,
	gameID int,
) map[string]float64 {
	resp, err := client.GetGlobalAchievementPercentagesForApp(ctx, gameID)
	if errors.Is(err, ErrNoSteamData) {
		return map[string]float64{}
	}
	if err != nil {
		service.logger.WarnContext(ctx, fmt.Sprintf(
			"failed to fetch global percents for %d; error: %s", gameID, err,
		))
		return map[string]float64{}
	}

	percents := make(map[string]float64, len(resp.AchievementPercentages.Achievements))
	for _, a := range resp.AchievementPercentages.Achievements {
		if p, parseErr := a.Percent.Float64(); parseErr == nil {
			percents[a.Name] = p
		}
	}

	return percents
}

// buildAchievementRows merges player state, schema and global percentages.
// With no player state, the schema defines the (unachieved) set.
func buildAchievementRows(
	playerAchievements []SteamAchievement,
	schemas []AchievementSchema,
	schemaMap map[string]AchievementSchema,
	globalPercents map[string]float64,
	gameID int,
) []domain.Achievement {
	if len(playerAchievements) != 0 {
		rows := make([]domain.Achievement, 0, len(playerAchievements))
		for _, a := range playerAchievements {
			schema := schemaMap[a.APIName]
			var unlockTime *time.Time
			if a.Achieved == 1 {
				value := time.Unix(a.UnlockTime, 0)
				unlockTime = &value
			}
			rows = append(rows, domain.Achievement{
				Name:          a.APIName,
				DisplayName:   schema.DisplayName,
				Description:   schema.Description,
				IconURL:       schema.Icon,
				GameID:        gameID,
				Achieved:      a.Achieved == 1,
				UnlockTime:    unlockTime,
				GlobalPercent: percentPtr(globalPercents, a.APIName),
			})
		}
		return rows
	}

	rows := make([]domain.Achievement, 0, len(schemas))
	for _, s := range schemas {
		rows = append(rows, domain.Achievement{
			Name:          s.Name,
			DisplayName:   s.DisplayName,
			Description:   s.Description,
			IconURL:       s.Icon,
			GameID:        gameID,
			Achieved:      false,
			UnlockTime:    nil,
			GlobalPercent: percentPtr(globalPercents, s.Name),
		})
	}
	return rows
}

func percentPtr(globalPercents map[string]float64, name string) *float64 {
	if p, ok := globalPercents[name]; ok {
		return &p
	}
	return nil
}

// markCompletionAverageMembership sets InCompletionAverage: a game counts in
// the library-wide averages if Steam still lists it, or it is delisted and no
// single listed game carries its full achievement set (a successor that took
// the achievements would double-count them).
func markCompletionAverageMembership(
	gamesMap map[int]*domain.Game,
	achievements map[int][]domain.Achievement,
) {
	listed := make([]map[string]struct{}, 0, len(gamesMap))
	for id, game := range gamesMap {
		if game.IsDelisted {
			continue
		}
		if names := achievementNames(achievements[id]); len(names) > 0 {
			listed = append(listed, names)
		}
	}

	for id, game := range gamesMap {
		game.InCompletionAverage = !game.IsDelisted ||
			!supersededByListedGame(achievementNames(achievements[id]), listed)
	}
}

func achievementNames(rows []domain.Achievement) map[string]struct{} {
	names := make(map[string]struct{}, len(rows))
	for _, a := range rows {
		names[a.Name] = struct{}{}
	}
	return names
}

// supersededByListedGame reports whether a single listed game carries every
// achievement in names. API names are only unique per app, so generic names
// could false-match; accepted over a name-shape heuristic.
func supersededByListedGame(
	names map[string]struct{},
	listed []map[string]struct{},
) bool {
	if len(names) == 0 {
		return false
	}
	for _, owned := range listed {
		if containsAll(owned, names) {
			return true
		}
	}
	return false
}

func containsAll(super, sub map[string]struct{}) bool {
	if len(super) < len(sub) {
		return false
	}
	for name := range sub {
		if _, ok := super[name]; !ok {
			return false
		}
	}
	return true
}

// averagedGames returns the games in the library-wide averages.
func averagedGames(gamesMap map[int]*domain.Game) map[int]*domain.Game {
	averaged := make(map[int]*domain.Game, len(gamesMap))
	for id, game := range gamesMap {
		if game.InCompletionAverage {
			averaged[id] = game
		}
	}
	return averaged
}

// averagedAchievements drops achievements of games outside the average. A
// game absent from gamesMap is kept: it is being refreshed right now.
func averagedAchievements(
	achievements map[int][]domain.Achievement,
	gamesMap map[int]*domain.Game,
) map[int][]domain.Achievement {
	averaged := make(map[int][]domain.Achievement, len(achievements))
	for id, rows := range achievements {
		if game, ok := gamesMap[id]; ok && !game.InCompletionAverage {
			continue
		}
		averaged[id] = rows
	}
	return averaged
}

// buildProgress builds the cumulative completion-rate graph by unlock date.
func buildProgress(fetched map[int][]domain.Achievement) ([]string, []string) {
	totalAchievementsPerGame := make(map[int]int, len(fetched))
	for gameID, rows := range fetched {
		totalAchievementsPerGame[gameID] = len(rows)
	}

	grapher := domain.NewAchievementsGrapher(totalAchievementsPerGame)
	for gameID, rows := range fetched {
		for _, a := range rows {
			if a.Achieved && a.UnlockTime != nil {
				grapher.AddPoint(*a.UnlockTime, gameID)
			}
		}
	}

	return grapher.ToSlices()
}

func (service *SteamService) GetAllGames(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	return service.steam.GetAllGames(ctx, userID)
}

// GetAveragedGames returns the games in the library-wide completion averages,
// filtered by play mode.
func (service *SteamService) GetAveragedGames(
	ctx context.Context,
	userID string,
	mode domain.PlayMode,
) ([]domain.Game, error) {
	return service.steam.GetAveragedGames(ctx, userID, mode)
}

// GetRealCompletionRate averages every averaged game that has achievements,
// not-started games counting as 0%.
func (service *SteamService) GetRealCompletionRate(
	ctx context.Context,
	userID string,
) (string, error) {
	games, err := service.steam.GetAveragedGamesWithAchievements(ctx, userID)
	if err != nil {
		return "", err
	}
	return realCompletionRate(games), nil
}

const (
	zeroRate     = "0.00"
	percentScale = 100.0
)

func realCompletionRate(games []domain.Game) string {
	if len(games) == 0 {
		return zeroRate
	}
	sum := 0.0
	for _, game := range games {
		rate, err := strconv.ParseFloat(game.CompletionRate, 64)
		if err == nil {
			sum += rate / percentScale
		}
	}
	return domain.CalculateAvgCompletionRate(sum, len(games))
}

// GetDelisted returns the games Steam no longer lists in the user's library.
func (service *SteamService) GetDelisted(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	return service.steam.GetDelisted(ctx, userID)
}

func (service *SteamService) GetBacklog(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	return service.steam.GetBacklog(ctx, userID)
}

func (service *SteamService) GetInProgress(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	return service.steam.GetInProgress(ctx, userID)
}

func (service *SteamService) GetCompleted(
	ctx context.Context,
	userID string,
) ([]domain.Game, error) {
	return service.steam.GetCompleted(ctx, userID)
}

// SetFavourite flips the user-set favourite flag on a game.
func (service *SteamService) SetFavourite(
	ctx context.Context,
	userID string,
	gameID int,
	favourite bool,
) error {
	return service.steam.SetFavourite(ctx, userID, gameID, favourite)
}

// SetCoOp flips the user-set co-op flag on a game.
func (service *SteamService) SetCoOp(
	ctx context.Context,
	userID string,
	gameID int,
	coOp bool,
) error {
	return service.steam.SetCoOp(ctx, userID, gameID, coOp)
}

// GetLastSyncedAt returns the latest sync time, or nil when never synced.
func (service *SteamService) GetLastSyncedAt(
	ctx context.Context,
	userID string,
) (*time.Time, error) {
	return service.steam.GetLastSyncedAt(ctx, userID)
}

// SyncGame refreshes one game's achievements and completion rate, and
// recomputes the library-wide progress graph like SyncUser.
func (service *SteamService) SyncGame(
	ctx context.Context,
	userID string,
	gameID int,
) error {
	steamID, err := service.accounts.SteamID(ctx, userID)
	if err != nil {
		return err
	}
	if service.steamAPIKey == "" || steamID == "" {
		service.logger.DebugContext(
			ctx,
			"steam not configured for user",
			"userID",
			userID,
		)
		return nil
	}

	// Looked up first: Steam rejects an app the user doesn't own, which would
	// hide the not-found.
	game, err := service.steam.GetGameByID(ctx, gameID, userID)
	if err != nil {
		return err
	}

	client := service.clientFactory(service.steamAPIKey)

	rows, err := service.fetchAchievementsForGame(
		ctx, client, steamID, gameID,
	)
	if err != nil {
		return err
	}

	allGames, err := service.steam.GetAllGames(ctx, userID)
	if err != nil {
		return err
	}

	// Other games contribute their stored achievements.
	gamesMap := make(map[int]*domain.Game, len(allGames))
	for i := range allGames {
		g := allGames[i]
		gamesMap[g.ID] = &g
	}

	fetched := map[int][]domain.Achievement{gameID: rows}
	complete, err := service.completeAchievements(ctx, userID, gamesMap, fetched)
	if err != nil {
		return err
	}

	markCompletionAverageMembership(gamesMap, complete)
	game.InCompletionAverage = gamesMap[gameID].InCompletionAverage
	game.SetCalculatedInfo(rows, len(averagedGames(gamesMap)))

	labels, values := buildProgress(averagedAchievements(complete, gamesMap))

	return service.steam.SaveGame(ctx, userID, game, rows, labels, values)
}

// GetRecentlyActive returns up to recentGamesLimit most recently played games.
func (service *SteamService) GetRecentlyActive(
	ctx context.Context,
	userID string,
) ([]domain.RecentGame, error) {
	const recentGamesLimit = 5
	return service.steam.GetRecentlyActiveGames(ctx, userID, recentGamesLimit)
}

func (service *SteamService) GetGameByID(
	ctx context.Context,
	gameID int,
	userID string,
) (*domain.Game, error) {
	return service.steam.GetGameByID(ctx, gameID, userID)
}

func (service *SteamService) GetAchievementsForGame(
	ctx context.Context,
	gameID int,
	userID string,
) ([]domain.Achievement, error) {
	achievementsMap, err := service.steam.GetAchievementsForGames(
		ctx,
		[]int{gameID},
		userID,
	)
	if err != nil {
		return nil, err
	}
	return achievementsMap[gameID], nil
}

// storeItemsBatch caps the app ids resolved per store request.
const storeItemsBatch = 100

// resolveStoreApps looks up ids in batches, keyed by app id.
func resolveStoreApps(
	ctx context.Context,
	wc SteamWishlistClient,
	ids []int,
) (map[int]StoreApp, error) {
	apps := make(map[int]StoreApp, len(ids))
	for start := 0; start < len(ids); start += storeItemsBatch {
		end := min(start+storeItemsBatch, len(ids))
		batch, err := wc.GetStoreItems(ctx, ids[start:end])
		if err != nil {
			return nil, err
		}
		for _, a := range batch {
			apps[a.AppID] = a
		}
	}
	return apps, nil
}

// ownedImages resolves each owned game's store assets. It is best effort: on
// failure the map is empty and games keep their stored or unhashed image.
func (service *SteamService) ownedImages(
	ctx context.Context,
	client SteamClient,
	owned []SteamGame,
) map[int]StoreApp {
	images := map[int]StoreApp{}
	wc, ok := client.(SteamWishlistClient)
	if !ok {
		return images
	}

	ids := make([]int, len(owned))
	for i, g := range owned {
		ids[i] = g.AppID
	}
	apps, err := resolveStoreApps(ctx, wc, ids)
	if err != nil {
		service.logger.WarnContext(ctx, "steam artwork lookup failed",
			slog.Any("error", err))
		return images
	}
	return apps
}

// assetURLs picks an app's capsule, small capsule and header: resolved store
// assets first, an earlier row's values for anything the store omits, and the
// derived unhashed capsule as the last resort.
func assetURLs(
	images map[int]StoreApp,
	existing map[int]domain.Game,
	appID int,
) (string, string, string) {
	var imageURL, smallURL, headerURL string
	if app, ok := images[appID]; ok {
		app.AppID = appID
		imageURL = app.ImageURL()
		smallURL = app.SmallCapsuleURL()
		headerURL = app.HeaderURL()
	}
	prev, hasPrev := existing[appID]
	if !hasPrev || prev.ImageURL == "" {
		if imageURL == "" {
			imageURL = CapsuleURL(appID)
		}
	} else if imageURL == "" {
		imageURL = prev.ImageURL
	}
	if smallURL == "" && hasPrev {
		smallURL = prev.SmallCapsuleURL
	}
	if headerURL == "" && hasPrev {
		headerURL = prev.HeaderURL
	}
	return imageURL, smallURL, headerURL
}

// syncWishlist replaces userID's stored wishlist with Steam's, minus owned
// games. It is best effort: a failure is logged and keeps the stored
// wishlist, so it never fails the library sync.
func (service *SteamService) syncWishlist(
	ctx context.Context,
	client SteamClient,
	steamUserID, userID string,
	games map[int]*domain.Game,
) {
	wc, ok := client.(SteamWishlistClient)
	if !ok {
		return
	}

	items, err := service.fetchWishlist(ctx, wc, steamUserID, games)
	if err == nil {
		err = service.steam.ReplaceWishlist(ctx, userID, items)
	}
	if err != nil {
		service.logger.WarnContext(ctx, "steam wishlist sync failed",
			slog.String("userID", userID), slog.Any("error", err))
	}
}

func (service *SteamService) fetchWishlist(
	ctx context.Context,
	wc SteamWishlistClient,
	steamUserID string,
	games map[int]*domain.Game,
) ([]domain.WishlistItem, error) {
	resp, err := wc.GetWishlist(ctx, steamUserID)
	if err != nil {
		return nil, err
	}

	wished := make([]WishlistItem, 0, len(resp.Response.Items))
	ids := make([]int, 0, len(resp.Response.Items))
	for _, it := range resp.Response.Items {
		if g, owned := games[it.AppID]; owned && !g.IsDelisted {
			continue
		}
		wished = append(wished, it)
		ids = append(ids, it.AppID)
	}

	apps, err := resolveStoreApps(ctx, wc, ids)
	if err != nil {
		return nil, err
	}

	items := make([]domain.WishlistItem, 0, len(wished))
	for _, it := range wished {
		app := apps[it.AppID]
		app.AppID = it.AppID
		name := app.Name
		if name == "" {
			name = fmt.Sprintf("Steam app %d", it.AppID)
		}
		items = append(items, domain.WishlistItem{
			ID:              it.AppID,
			Name:            name,
			ImageURL:        app.ImageURL(),
			SmallCapsuleURL: app.SmallCapsuleURL(),
			HeaderURL:       app.HeaderURL(),
			Priority:        it.Priority,
			AddedAt:         rtimeLastPlayedToTime(it.DateAdded),
		})
	}
	return items, nil
}

// GetWishlist returns userID's synced wishlist.
func (service *SteamService) GetWishlist(
	ctx context.Context,
	userID string,
) ([]domain.WishlistItem, error) {
	return service.steam.GetWishlist(ctx, userID)
}
