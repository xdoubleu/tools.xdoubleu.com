package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/kit/pagination"
)

type MoviesRepository struct {
	db postgres.DB
}

// UpsertTitle inserts or refreshes a catalog row and returns its ID.
func (r *MoviesRepository) UpsertTitle(
	ctx context.Context,
	t domain.Title,
) (uuid.UUID, error) {
	return sqlc.New(r.db).UpsertTitle(ctx, sqlc.UpsertTitleParams{
		MediaType: t.MediaType, TmdbID: t.TMDBID, Title: t.Title,
		OriginalTitle: t.OriginalTitle, ReleaseDate: dateOf(t.ReleaseDate),
		PosterPath: t.PosterPath, Overview: t.Overview, Column8: t.Genres,
		Runtime: int4Of(t.Runtime), SeasonCount: int4Of(t.SeasonCount),
		WatchLink: t.WatchLink,
	})
}

// AddEntry puts a title in the user's backlog, or updates its status when it
// is already there. unknownDate dates a new movie watch as unknown, not now.
func (r *MoviesRepository) AddEntry(
	ctx context.Context,
	userID string,
	titleID uuid.UUID,
	status string,
	unknownDate bool,
) (uuid.UUID, error) {
	// A movie added as watched gets one watch; re-adding keeps existing
	// watches.
	id, err := sqlc.New(r.db).AddEntry(ctx, sqlc.AddEntryParams{
		Column1: userID, ID: titleID, Column3: status, Column4: unknownDate,
	})
	return id, postgres.PgxErrorToHTTPError(err)
}

func (r *MoviesRepository) SetStatus(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	status string,
	unknownDate bool,
) error {
	// A movie becoming watched with no recorded watch gets one, dated now
	// unless unknownDate.
	done, err := sqlc.New(r.db).SetStatus(ctx, sqlc.SetStatusParams{
		ID: id, UserID: userID, Column3: status, Column4: unknownDate,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetRating stores the entry's rating; nil clears it.
func (r *MoviesRepository) SetRating(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	rating *int,
) error {
	done, err := sqlc.New(r.db).SetRating(ctx, sqlc.SetRatingParams{
		ID: id, UserID: userID, Rating: int2Of(rating),
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *MoviesRepository) DeleteEntry(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteEntry(ctx, sqlc.DeleteEntryParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// GetEntry returns the entry with the title's overview and watch link filled
// in. Another user's entry reads as not found.
func (r *MoviesRepository) GetEntry(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (*domain.Entry, error) {
	row, err := sqlc.New(r.db).GetEntry(ctx, sqlc.GetEntryParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.Entry{
		ID: row.ID, UserID: row.UserID, Status: row.Status,
		HasNewSeason: row.HasNewSeason, OnMyServices: row.OnMyServices,
		Rating: int2Ptr(row.Rating), WatchedAt: timesOf(row.WatchedAt),
		AddedAt: row.AddedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		Title: domain.Title{
			ID: row.TitleID, MediaType: row.MediaType, TMDBID: row.TmdbID,
			Title: row.Title, OriginalTitle: row.OriginalTitle,
			ReleaseDate: datePtr(row.ReleaseDate), PosterPath: row.PosterPath,
			Overview: row.Overview, Genres: row.Genres,
			Runtime: intPtr(row.Runtime), SeasonCount: intPtr(row.SeasonCount),
			WatchLink: row.WatchLink, ProvidersFetched: row.ProvidersFetched,
		},
		Seasons: nil, Providers: nil,
	}, nil
}

func entryFromListRow(row sqlc.ListEntriesRow) domain.Entry {
	return domain.Entry{
		ID: row.ID, UserID: row.UserID, Status: row.Status,
		HasNewSeason: row.HasNewSeason, OnMyServices: row.OnMyServices,
		Rating: int2Ptr(row.Rating), WatchedAt: timesOf(row.WatchedAt),
		AddedAt: row.AddedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		Title: domain.Title{
			ID: row.TitleID, MediaType: row.MediaType, TMDBID: row.TmdbID,
			Title: row.Title, OriginalTitle: row.OriginalTitle,
			ReleaseDate: datePtr(row.ReleaseDate), PosterPath: row.PosterPath,
			Genres:  row.Genres,
			Runtime: intPtr(row.Runtime), SeasonCount: intPtr(row.SeasonCount),
			Overview: "", WatchLink: "", ProvidersFetched: false,
		},
		Seasons: nil, Providers: nil,
	}
}

func (r *MoviesRepository) ListEntries(
	ctx context.Context,
	userID string,
	f domain.ListFilter,
) ([]domain.Entry, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(f.Limit)
	sort := domain.SortAdded
	switch f.Sort {
	case domain.SortAdded, domain.SortTitle,
		domain.SortRelease, domain.SortRating:
		sort = f.Sort
	}

	rows, err := sqlc.New(r.db).ListEntries(ctx, sqlc.ListEntriesParams{
		UserID: userID, Status: f.Status, MediaType: f.MediaType,
		NewSeason: f.NewSeason, OnMyServices: f.OnMyServices,
		Search: f.Search, Sort: sort,
		Limit:  int32(sqlLimit), //nolint:gosec // pagination clamps the limit
		Offset: f.Offset,
	})
	if err != nil {
		return nil, false, err
	}

	var result []domain.Entry
	for _, row := range rows {
		result = append(result, entryFromListRow(row))
	}

	page, hasMore := pagination.Split(result, safeLimit)
	return page, hasMore, nil
}

// StatusesByKey returns the user's status for each given title already in
// their backlog.
func (r *MoviesRepository) StatusesByKey(
	ctx context.Context,
	userID string,
	keys []domain.TitleKey,
) (map[domain.TitleKey]string, error) {
	types := make([]string, len(keys))
	ids := make([]int64, len(keys))
	for i, k := range keys {
		types[i], ids[i] = k.MediaType, k.TMDBID
	}

	rows, err := sqlc.New(r.db).StatusesByKey(ctx, sqlc.StatusesByKeyParams{
		UserID: userID, Column2: types, Column3: ids,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[domain.TitleKey]string, len(rows))
	for _, row := range rows {
		out[domain.TitleKey{MediaType: row.MediaType, TMDBID: row.TmdbID}] =
			row.Status
	}
	return out, nil
}

// EntryIDByKey returns the id of the user's entry for a catalog title, or
// database.ErrResourceNotFound when it is not in their backlog.
func (r *MoviesRepository) EntryIDByKey(
	ctx context.Context,
	userID string,
	k domain.TitleKey,
) (uuid.UUID, error) {
	id, err := sqlc.New(r.db).EntryIDByKey(ctx, sqlc.EntryIDByKeyParams{
		UserID: userID, MediaType: k.MediaType, TmdbID: k.TMDBID,
	})
	return id, postgres.PgxErrorToHTTPError(err)
}

// SharedOwners returns the owner key of every shared list with a title.
func (r *MoviesRepository) SharedOwners(ctx context.Context) ([]string, error) {
	return sqlc.New(r.db).SharedOwners(ctx)
}
