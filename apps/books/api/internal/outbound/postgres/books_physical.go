package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// GetPhysicalCopy returns the user's physical copy details, defaulting to the
// catalog's page count and page 1.
func (repo *BooksRepository) GetPhysicalCopy(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (*domain.PhysicalCopy, error) {
	row, err := sqlc.New(repo.db).GetPhysicalCopy(
		ctx,
		sqlc.GetPhysicalCopyParams{
			Tag: domain.TagOwnPhysical, UserID: userID, BookID: bookID,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	c := domain.PhysicalCopy{ //nolint:exhaustruct // Anchors unmarshalled below
		PageCount:     int(row.PhysicalPageCount),
		TextStartPage: int(row.PhysicalTextStartPage),
		Syncable:      row.Syncable,
	}
	if len(row.PhysicalAnchors) > 0 {
		unmarshalErr := json.Unmarshal(row.PhysicalAnchors, &c.Anchors)
		if unmarshalErr != nil {
			return nil, postgres.PgxErrorToHTTPError(unmarshalErr)
		}
	}
	return &c, nil
}

// UpdatePhysicalCopy stores the copy's details; a zero page count or text
// start page falls back to its default.
func (repo *BooksRepository) UpdatePhysicalCopy(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	c domain.PhysicalCopy,
) error {
	anchors := c.Anchors
	if anchors == nil {
		anchors = []domain.PhysicalAnchor{}
	}
	anchorsJSON, err := json.Marshal(anchors)
	if err != nil {
		return err
	}
	affected, err := sqlc.New(repo.db).UpdatePhysicalCopy(
		ctx,
		sqlc.UpdatePhysicalCopyParams{
			UserID:        userID,
			BookID:        bookID,
			PageCount:     c.PageCount,
			TextStartPage: c.TextStartPage,
			Anchors:       anchorsJSON,
		},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetCurrentPageIfLatest sets current_page while the reading state is still
// the digital write stored at stateUpdatedAt, so a newer write (a page entered
// by hand included) is never overwritten.
func (repo *BooksRepository) SetCurrentPageIfLatest(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	page int,
	stateUpdatedAt time.Time,
) error {
	err := sqlc.New(repo.db).SetCurrentPageIfLatest(
		ctx,
		sqlc.SetCurrentPageIfLatestParams{
			UserID:         userID,
			BookID:         bookID,
			Page:           int32(page), //nolint:gosec // page fits int32
			StateUpdatedAt: stateUpdatedAt,
			PhysicalSource: domain.ReadingSourcePhysical,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}
