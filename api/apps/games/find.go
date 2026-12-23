package games

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

// FindGame looks a recommended game up in the Steam store, for the taste
// app; nil when the store has no app of that name. Known is set when it is in
// userID's synced library, and otherwise Audience to its review count unless
// that lookup fails.
func (a *Games) FindGame(
	ctx context.Context,
	userID, title string,
) (*consumption.CatalogMatch, error) {
	items, err := a.store.SearchStore(ctx, title)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	if i := consumption.BestTitle(names, title); i >= 0 {
		it := items[i]
		known, knownErr := a.services.Library.Knows(ctx, userID, it.ID)
		if knownErr != nil {
			return nil, knownErr
		}
		var audience *int
		if !known {
			audience = a.reviewCount(ctx, it.ID)
		}
		return &consumption.CatalogMatch{
			Ref:          strconv.Itoa(it.ID),
			Title:        it.Name,
			Creator:      "",
			Year:         0,
			ImageURL:     a.storeImage(ctx, it.ID, it.ImageURL),
			URL:          fmt.Sprintf("https://store.steampowered.com/app/%d", it.ID),
			Known:        known,
			OnMyServices: false,
			Audience:     audience,
		}, nil
	}
	return nil, nil //nolint:nilnil // no match is not an error
}

// storeImage upgrades a store-search image to the hashed store-browse one, so
// newer apps show art. Search reports the unhashed path; the browse API is the
// only way to reach the hash. Best effort: a failure keeps fallback.
func (a *Games) storeImage(ctx context.Context, appID int, fallback string) string {
	if a.storeItems == nil {
		return fallback
	}
	apps, err := a.storeItems.GetStoreItems(ctx, []int{appID})
	if err != nil {
		a.Logger.WarnContext(ctx, "steam store image lookup failed",
			slog.Int("app_id", appID), slog.Any("error", err))
		return fallback
	}
	for _, app := range apps {
		if app.AppID == appID {
			app.AppID = appID
			return app.ImageURL()
		}
	}
	return fallback
}

// reviewCount is appID's review count, or nil when the lookup fails, which is
// logged.
func (a *Games) reviewCount(ctx context.Context, appID int) *int {
	n, err := a.store.ReviewCount(ctx, appID)
	if err != nil {
		a.Logger.WarnContext(ctx, "steam review count lookup failed",
			slog.Int("app_id", appID), slog.Any("error", err))
		return nil
	}
	return &n
}
