package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
)

// UpsertSeasons makes a series' catalog seasons match seasons, deleting the
// ones no longer listed; the watch columns of seasons are ignored. Users'
// watches of a deleted season are kept, hidden until it returns.
func (r *MoviesRepository) UpsertSeasons(
	ctx context.Context,
	titleID uuid.UUID,
	seasons []domain.Season,
) error {
	numbers := make([]int32, len(seasons))
	for i, s := range seasons {
		numbers[i] = int32(s.Number) //nolint:gosec // season number
	}
	q := sqlc.New(r.db)
	if err := q.DeleteSeasons(ctx, sqlc.DeleteSeasonsParams{
		TitleID: titleID, SeasonNumbers: numbers,
	}); err != nil {
		return err
	}
	for _, s := range seasons {
		if err := q.UpsertSeason(ctx, sqlc.UpsertSeasonParams{
			TitleID:      titleID,
			SeasonNumber: int32(s.Number), //nolint:gosec // season number
			Name:         s.Name, AirDate: dateOf(s.AirDate),
			EpisodeCount: int32(s.EpisodeCount), //nolint:gosec // episode count
		}); err != nil {
			return err
		}
	}
	return nil
}

// ListSeasons returns the entry's catalog seasons with the user's watches, in
// season order. Another user's entry has none.
func (r *MoviesRepository) ListSeasons(
	ctx context.Context,
	userID string,
	entryID uuid.UUID,
) ([]domain.Season, error) {
	rows, err := sqlc.New(r.db).ListSeasons(ctx, sqlc.ListSeasonsParams{
		ID: entryID, UserID: userID,
	})
	if err != nil {
		return nil, err
	}
	seasons := make([]domain.Season, 0, len(rows))
	for _, row := range rows {
		seasons = append(seasons, domain.Season{
			Number: int(row.SeasonNumber), Name: row.Name,
			AirDate: datePtr(row.AirDate), EpisodeCount: int(row.EpisodeCount),
			WatchedAt: timesOf(row.WatchedAt), HasAired: false,
		})
	}
	return seasons, nil
}

// SetSeasonWatchedAt replaces the user's watches of one season of their
// entry; an empty list unticks it.
func (r *MoviesRepository) SetSeasonWatchedAt(
	ctx context.Context,
	userID string,
	entryID uuid.UUID,
	number int,
	watchedAt []*time.Time,
) error {
	q := sqlc.New(r.db)
	if len(watchedAt) == 0 {
		return q.DeleteSeasonWatch(ctx, sqlc.DeleteSeasonWatchParams{
			ID: entryID, UserID: userID,
			SeasonNumber: int32(number), //nolint:gosec // season number
		})
	}

	done, err := q.SetSeasonWatchedAt(ctx, sqlc.SetSeasonWatchedAtParams{
		ID: entryID, UserID: userID,
		Column3: int32(number), //nolint:gosec // season number
		Column4: timestampsOf(watchedAt),
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetWatchedAt replaces the watches recorded on the entry itself (movies).
func (r *MoviesRepository) SetWatchedAt(
	ctx context.Context,
	userID string,
	entryID uuid.UUID,
	watchedAt []*time.Time,
) error {
	done, err := sqlc.New(r.db).SetWatchedAt(ctx, sqlc.SetWatchedAtParams{
		ID: entryID, UserID: userID, WatchedAt: timestampsOf(watchedAt),
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SeasonWatchSummaries returns, per series entry of userID with a ticked
// season (specials excluded), its latest dated season watch and whether any
// season was watched more than once.
func (r *MoviesRepository) SeasonWatchSummaries(
	ctx context.Context,
	userID string,
) (map[uuid.UUID]domain.SeasonWatchSummary, error) {
	rows, err := sqlc.New(r.db).SeasonWatchSummaries(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.SeasonWatchSummary, len(rows))
	for _, row := range rows {
		var latest *time.Time
		if row.MaxAt.Valid {
			v := row.MaxAt.Time
			latest = &v
		}
		out[row.UserTitleID] = domain.SeasonWatchSummary{
			LatestAt: latest, Rewatched: row.Rewatched,
		}
	}
	return out, nil
}
