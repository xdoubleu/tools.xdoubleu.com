package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
)

// DeleteOrphanTitles deletes catalog titles no backlog holds, which TMDB's
// terms don't let us cache, and returns how many it deleted. Titles fetched
// within the day are kept: one may be mid-add.
func (r *MoviesRepository) DeleteOrphanTitles(ctx context.Context) (int64, error) {
	return sqlc.New(r.db).DeleteOrphanTitles(ctx)
}

// DueTitles returns the titles to re-fetch from TMDB: any fetched over 30
// days ago, and ones someone is watching or has watched (series) or wants or
// is watching (providers), fetched over 20 hours ago (under the daily run,
// so each run catches them).
func (r *MoviesRepository) DueTitles(ctx context.Context) ([]domain.TitleKey, error) {
	rows, err := sqlc.New(r.db).DueTitles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.TitleKey, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.TitleKey{
			MediaType: row.MediaType, TMDBID: row.TmdbID,
		})
	}
	return out, nil
}

// ReplaceProviders makes a title's stored providers match providers.
func (r *MoviesRepository) ReplaceProviders(
	ctx context.Context,
	titleID uuid.UUID,
	providers []domain.Provider,
) error {
	n := len(providers)
	offers, ids := make([]string, n), make([]int64, n)
	names, logos, priorities := make([]string, n), make([]string, n), make([]int32, n)
	for i, p := range providers {
		offers[i], ids[i], names[i], logos[i] = p.OfferType, p.ID, p.Name, p.LogoPath
		priorities[i] = int32(p.DisplayPriority) //nolint:gosec // small priorities
	}

	q := sqlc.New(r.db)
	if err := q.DeleteTitleProviders(ctx, titleID); err != nil {
		return err
	}
	return q.InsertTitleProviders(ctx, sqlc.InsertTitleProvidersParams{
		TitleID: titleID, OfferTypes: offers, ProviderIds: ids,
		ProviderNames: names, LogoPaths: logos,
		DisplayPriorities: priorities,
	})
}

// ListProviders returns a title's providers by offer type (streaming first),
// then TMDB's display priority.
func (r *MoviesRepository) ListProviders(
	ctx context.Context,
	titleID uuid.UUID,
) ([]domain.Provider, error) {
	rows, err := sqlc.New(r.db).ListProviders(ctx, titleID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Provider, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Provider{
			ID: row.ProviderID, Name: row.ProviderName, LogoPath: row.LogoPath,
			OfferType: row.OfferType, DisplayPriority: int(row.DisplayPriority),
			Mine: false,
		})
	}
	return out, nil
}
