package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type ShowsRepository struct {
	db postgres.DB
}

func NewShowsRepository(db postgres.DB) *ShowsRepository {
	return &ShowsRepository{db: db}
}

// Add favourites a show; an existing favourite is refreshed from the latest
// iTunes metadata and keeps its added_at.
func (r *ShowsRepository) Add(
	ctx context.Context,
	s domain.Show,
) (*domain.Show, error) {
	row, err := sqlc.New(r.db).AddShow(ctx, sqlc.AddShowParams{
		UserID:     s.UserID,
		ItunesID:   s.ITunesID,
		Title:      s.Title,
		Author:     s.Author,
		ArtworkUrl: s.ArtworkURL,
		AppleUrl:   s.AppleURL,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return showFromRow(row), nil
}

// List returns the user's favourites, newest first.
func (r *ShowsRepository) List(
	ctx context.Context,
	userID string,
) ([]domain.Show, error) {
	rows, err := sqlc.New(r.db).ListShows(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Show, 0, len(rows))
	for _, row := range rows {
		out = append(out, *showFromRow(row))
	}
	return out, nil
}

// Favourited returns which of the given iTunes IDs the user has favourited.
func (r *ShowsRepository) Favourited(
	ctx context.Context,
	userID string,
	itunesIDs []int64,
) (map[int64]bool, error) {
	ids, err := sqlc.New(r.db).FavouritedShows(ctx, sqlc.FavouritedShowsParams{
		UserID:  userID,
		Column2: itunesIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// Remove deletes one of the user's favourites; another user's reads as
// not found.
func (r *ShowsRepository) Remove(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).RemoveShow(ctx, sqlc.RemoveShowParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func showFromRow(row sqlc.PodcastsShow) *domain.Show {
	return &domain.Show{
		ID:         row.ID,
		UserID:     row.UserID,
		ITunesID:   row.ItunesID,
		Title:      row.Title,
		Author:     row.Author,
		ArtworkURL: row.ArtworkUrl,
		AppleURL:   row.AppleUrl,
		AddedAt:    row.AddedAt,
	}
}
