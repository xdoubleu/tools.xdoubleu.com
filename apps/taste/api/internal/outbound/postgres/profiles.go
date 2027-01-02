// Package repositories stores the taste app's profiles.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type ProfilesRepository struct {
	db postgres.DB
}

func NewProfilesRepository(db postgres.DB) *ProfilesRepository {
	return &ProfilesRepository{db: db}
}

// Get returns userID's profile, or nil when none exists yet.
func (r *ProfilesRepository) Get(
	ctx context.Context,
	userID string,
) (*domain.Profile, error) {
	row, err := sqlc.New(r.db).GetProfile(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no profile yet is not an error
	}
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	p := domain.Profile{ //nolint:exhaustruct // fields set below
		UserID:      userID,
		Model:       row.Model,
		GeneratedAt: row.GeneratedAt,
		RequestedAt: row.RequestedAt,
		Pending:     row.Pending,
		LastError:   row.LastError,
	}
	if row.Sections != nil {
		var sections domain.ProfileSections
		if err = json.Unmarshal(row.Sections, &sections); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		p.Sections = &sections
	}
	return &p, nil
}

// Request marks userID's profile, and the picks written from it, pending as
// of at, unless a request since notBefore exists; it reports whether it did.
func (r *ProfilesRepository) Request(
	ctx context.Context,
	userID string,
	at, notBefore time.Time,
) (bool, error) {
	done, err := sqlc.New(r.db).RequestProfile(ctx, sqlc.RequestProfileParams{
		UserID:        userID,
		RequestedAt:   &at,
		RequestedAt_2: &notBefore,
	})
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return done == 1, nil
}

// SaveGenerated stores a profile generated from startedAt and clears any
// error.
func (r *ProfilesRepository) SaveGenerated(
	ctx context.Context,
	userID string,
	sections domain.ProfileSections,
	model string,
	startedAt time.Time,
) error {
	encoded, err := json.Marshal(sections)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	err = sqlc.New(r.db).SaveGeneratedProfile(ctx, sqlc.SaveGeneratedProfileParams{
		UserID:      userID,
		GeneratedAt: &startedAt,
		Sections:    encoded,
		Model:       model,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// SaveError notes a failed generation started at startedAt, keeping the
// previous profile.
func (r *ProfilesRepository) SaveError(
	ctx context.Context,
	userID, note string,
	startedAt time.Time,
) error {
	err := sqlc.New(r.db).SaveProfileError(ctx, sqlc.SaveProfileErrorParams{
		UserID:      userID,
		AttemptedAt: &startedAt,
		LastError:   note,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// SaveEmpty clears the profile with note when there was nothing to write it
// from, so no profile outlives the data it came from.
func (r *ProfilesRepository) SaveEmpty(
	ctx context.Context,
	userID, note string,
	startedAt time.Time,
) error {
	err := sqlc.New(r.db).SaveEmptyProfile(ctx, sqlc.SaveEmptyProfileParams{
		UserID:      userID,
		AttemptedAt: &startedAt,
		LastError:   note,
	})
	return postgres.PgxErrorToHTTPError(err)
}

// Due returns the users among userIDs whose profile is pending, or last
// attempted (failed or not) before staleBefore or never.
func (r *ProfilesRepository) Due(
	ctx context.Context,
	userIDs []string,
	staleBefore time.Time,
) ([]string, error) {
	due, err := sqlc.New(r.db).DueProfiles(ctx, sqlc.DueProfilesParams{
		Column1:     userIDs,
		AttemptedAt: &staleBefore,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return due, nil
}
