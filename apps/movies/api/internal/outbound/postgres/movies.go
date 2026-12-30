package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/pagination"
)

type MoviesRepository struct {
	db postgres.DB
}

// hasNewSeason is a watched series with an aired, unticked counted season.
const hasNewSeason = `(ut.status = 'watched' AND EXISTS (
	SELECT 1 FROM movies.seasons s
	WHERE s.title_id = ut.title_id AND s.season_number > 0
		AND s.air_date <= current_date
		AND NOT EXISTS (
			SELECT 1 FROM movies.user_seasons us
			WHERE us.user_title_id = ut.id
				AND us.season_number = s.season_number
				AND cardinality(us.watched_at) > 0
		)
))`

// onMyServices is a stream, free or ad-supported offer on a service the user
// picked; rent and buy don't count.
const onMyServices = `EXISTS (
	SELECT 1 FROM movies.title_providers tp
	JOIN movies.user_settings us ON us.user_id = ut.user_id
	WHERE tp.title_id = ut.title_id
		AND tp.offer_type IN ('flatrate', 'free', 'ads')
		AND tp.provider_id = ANY(us.provider_ids)
)`

// entryColumns excludes t.overview, which only GetEntry reads.
const entryColumns = `ut.id, ut.user_id, ut.status, ` + hasNewSeason + `,
	` + onMyServices + `, ut.rating, ut.watched_at, ut.added_at, ut.updated_at,
	t.id, t.media_type, t.tmdb_id, t.title, t.original_title, t.release_date,
	t.poster_path, t.genres, t.runtime, t.season_count`

//nolint:gochecknoglobals // fixed lookup of whitelisted ORDER BY clauses
var orderBy = map[string]string{
	domain.SortAdded:   "ut.added_at DESC, ut.id",
	domain.SortTitle:   "lower(t.title), ut.id",
	domain.SortRelease: "t.release_date DESC NULLS LAST, ut.id",
	domain.SortRating:  "ut.rating DESC NULLS LAST, ut.added_at DESC, ut.id",
}

func scanEntry(row pgx.Row, extra ...any) (*domain.Entry, error) {
	var e domain.Entry
	dest := []any{
		&e.ID, &e.UserID, &e.Status, &e.HasNewSeason, &e.OnMyServices, &e.Rating,
		&e.WatchedAt,
		&e.AddedAt, &e.UpdatedAt,
		&e.Title.ID, &e.Title.MediaType, &e.Title.TMDBID, &e.Title.Title,
		&e.Title.OriginalTitle, &e.Title.ReleaseDate, &e.Title.PosterPath,
		&e.Title.Genres, &e.Title.Runtime, &e.Title.SeasonCount,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	return &e, nil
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

func (r *MoviesRepository) ListEntries(
	ctx context.Context,
	userID string,
	f domain.ListFilter,
) ([]domain.Entry, bool, error) {
	safeLimit, sqlLimit := pagination.Clamp(f.Limit)
	order, ok := orderBy[f.Sort]
	if !ok {
		order = orderBy[domain.SortAdded]
	}

	rows, err := r.db.Query(ctx, `
		SELECT `+entryColumns+`
		FROM movies.user_titles ut
		JOIN movies.titles t ON t.id = ut.title_id
		WHERE ut.user_id = $1
			AND ($2 = '' OR ut.status = $2)
			AND ($3 = '' OR t.media_type = $3)
			AND (NOT $6 OR `+hasNewSeason+`)
			AND (NOT $7 OR `+onMyServices+`)
			AND ($8 = '' OR strpos(lower(t.title), lower($8)) > 0)
		ORDER BY `+order+`
		LIMIT $4 OFFSET $5`,
		userID, f.Status, f.MediaType, sqlLimit, f.Offset, f.NewSeason,
		f.OnMyServices, f.Search,
	)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	var result []domain.Entry
	for rows.Next() {
		e, scanErr := scanEntry(rows)
		if scanErr != nil {
			return nil, false, scanErr
		}
		result = append(result, *e)
	}
	if err = rows.Err(); err != nil {
		return nil, false, err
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
