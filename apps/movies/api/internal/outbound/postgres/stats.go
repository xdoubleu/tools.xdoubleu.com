package postgres

import (
	"context"

	"tools.xdoubleu.com/apps/movies/api/internal/domain"
	"tools.xdoubleu.com/apps/movies/api/internal/outbound/postgres/sqlc"
)

// statsTimezone buckets watches into the owner's months.
const statsTimezone = "Europe/Brussels"

func (r *MoviesRepository) Stats(
	ctx context.Context,
	userID string,
) (*domain.Stats, error) {
	//nolint:exhaustruct // filled below
	stats := &domain.Stats{}
	var err error
	if stats.Months, err = r.monthWatches(ctx, userID); err != nil {
		return nil, err
	}
	if stats.Genres, err = r.topGenres(ctx, userID); err != nil {
		return nil, err
	}
	if stats.Ratings, err = r.ratingCounts(ctx, userID); err != nil {
		return nil, err
	}
	totals, err := sqlc.New(r.db).StatsTotals(ctx, userID)
	if err != nil {
		return nil, err
	}
	stats.MoviesWatched = int(totals.MoviesWatched)
	stats.SeriesWatched = int(totals.SeriesWatched)
	stats.SeasonsWatched = int(totals.SeasonsWatched)
	return stats, nil
}

func (r *MoviesRepository) monthWatches(
	ctx context.Context,
	userID string,
) ([]domain.MonthWatches, error) {
	rows, err := sqlc.New(r.db).MonthWatches(ctx, sqlc.MonthWatchesParams{
		UserID: userID, Column2: statsTimezone,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.MonthWatches, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.MonthWatches{
			Month: row.Month, Movies: int(row.Movies), Seasons: int(row.Seasons),
		})
	}
	return out, nil
}

func (r *MoviesRepository) topGenres(
	ctx context.Context,
	userID string,
) ([]domain.GenreCount, error) {
	const topGenres = 10
	rows, err := sqlc.New(r.db).TopGenres(ctx, sqlc.TopGenresParams{
		UserID: userID, Limit: topGenres,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.GenreCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.GenreCount{
			Genre: row.Genre, Count: int(row.Count),
		})
	}
	return out, nil
}

func (r *MoviesRepository) ratingCounts(
	ctx context.Context,
	userID string,
) ([5]int, error) {
	var counts [5]int
	rows, err := sqlc.New(r.db).RatingCounts(ctx, userID)
	if err != nil {
		return counts, err
	}
	for _, row := range rows {
		counts[row.Rating.Int16-1] = int(row.Count)
	}
	return counts, nil
}
