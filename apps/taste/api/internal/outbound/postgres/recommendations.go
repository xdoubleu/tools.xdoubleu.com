package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type RecommendationsRepository struct {
	db postgres.DB
}

func NewRecommendationsRepository(db postgres.DB) *RecommendationsRepository {
	return &RecommendationsRepository{db: db}
}

// List returns userID's picks from the latest run, or every saved pick when
// savedOnly, best first; an empty domain or track matches all.
func (r *RecommendationsRepository) List(
	ctx context.Context,
	userID, domainName, track string,
	savedOnly bool,
) ([]domain.Recommendation, error) {
	rows, err := sqlc.New(r.db).ListRecommendations(ctx,
		sqlc.ListRecommendationsParams{
			UserID:  userID,
			Column2: domainName,
			Column3: track,
			Column4: savedOnly,
		})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.Recommendation, 0, len(rows))
	for _, row := range rows {
		rec, convErr := recommendationFromRow(recommendationRow(row))
		if convErr != nil {
			return nil, convErr
		}
		out = append(out, *rec)
	}
	return out, nil
}

// Touched returns what generation reads of every pick userID acted on,
// newest feedback first.
func (r *RecommendationsRepository) Touched(
	ctx context.Context,
	userID string,
) ([]domain.Recommendation, error) {
	rows, err := sqlc.New(r.db).TouchedRecommendations(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.Recommendation, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Recommendation{ //nolint:exhaustruct // partial
			ID:         row.ID.String(),
			Domain:     row.Domain,
			Track:      row.Track,
			Title:      row.Title,
			CatalogRef: row.CatalogRef,
			Feedback:   row.Feedback,
		})
	}
	return out, nil
}

// recommendationRow mirrors the columns every pick query returns.
type recommendationRow = struct {
	ID           uuid.UUID
	Domain       string
	Track        string
	Title        string
	Creator      string
	Year         int32
	CatalogRef   string
	Url          string //nolint:revive // matches sqlc generated row fields
	ImageUrl     string //nolint:revive // matches sqlc generated row fields
	Why          string
	Sources      []byte
	Score        int32
	GeneratedAt  time.Time
	Feedback     string
	Saved        bool
	Accepted     bool
	OnMyServices bool
}

func recommendationFromRow(
	row recommendationRow,
) (*domain.Recommendation, error) {
	rec := &domain.Recommendation{ //nolint:exhaustruct // Sources decoded below
		ID:           row.ID.String(),
		Domain:       row.Domain,
		Track:        row.Track,
		Title:        row.Title,
		Creator:      row.Creator,
		Year:         int(row.Year),
		CatalogRef:   row.CatalogRef,
		URL:          row.Url,
		ImageURL:     row.ImageUrl,
		Why:          row.Why,
		Score:        int(row.Score),
		GeneratedAt:  row.GeneratedAt,
		Feedback:     row.Feedback,
		Saved:        row.Saved,
		Accepted:     row.Accepted,
		OnMyServices: row.OnMyServices,
	}
	if len(row.Sources) > 0 {
		if err := json.Unmarshal(row.Sources, &rec.Sources); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
	}
	return rec, nil
}

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, postgres.PgxErrorToHTTPError(err)
	}
	return parsed, nil
}

// Get returns userID's pick id.
func (r *RecommendationsRepository) Get(
	ctx context.Context,
	userID, id string,
) (*domain.Recommendation, error) {
	pickID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).GetRecommendation(ctx,
		sqlc.GetRecommendationParams{UserID: userID, ID: pickID})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return recommendationFromRow(recommendationRow(row))
}

// SetFeedback records feedback on userID's pick id and returns it.
func (r *RecommendationsRepository) SetFeedback(
	ctx context.Context,
	userID, id, feedback string,
	at time.Time,
) (*domain.Recommendation, error) {
	pickID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).SetRecommendationFeedback(ctx,
		sqlc.SetRecommendationFeedbackParams{
			UserID:     userID,
			ID:         pickID,
			Feedback:   feedback,
			FeedbackAt: &at,
		})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return recommendationFromRow(recommendationRow(row))
}

// SetSaved saves or unsaves userID's pick id and returns it.
func (r *RecommendationsRepository) SetSaved(
	ctx context.Context,
	userID, id string,
	saved bool,
) (*domain.Recommendation, error) {
	pickID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).SetRecommendationSaved(ctx,
		sqlc.SetRecommendationSavedParams{
			UserID: userID,
			ID:     pickID,
			Saved:  saved,
		})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return recommendationFromRow(recommendationRow(row))
}

// SetAccepted marks userID's pick id as added to its backlog and returns it.
func (r *RecommendationsRepository) SetAccepted(
	ctx context.Context,
	userID, id string,
) (*domain.Recommendation, error) {
	pickID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).SetRecommendationAccepted(ctx,
		sqlc.SetRecommendationAcceptedParams{UserID: userID, ID: pickID})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return recommendationFromRow(recommendationRow(row))
}

// SetSeen marks userID's pick id as logged done in its app and returns it.
func (r *RecommendationsRepository) SetSeen(
	ctx context.Context,
	userID, id string,
	at time.Time,
) (*domain.Recommendation, error) {
	pickID, err := parseID(id)
	if err != nil {
		return nil, err
	}
	row, err := sqlc.New(r.db).SetRecommendationSeen(ctx,
		sqlc.SetRecommendationSeenParams{
			UserID:     userID,
			ID:         pickID,
			FeedbackAt: &at,
		})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return recommendationFromRow(recommendationRow(row))
}

// HitRates counts userID's hits and misses per domain and track.
func (r *RecommendationsRepository) HitRates(
	ctx context.Context,
	userID string,
) ([]domain.HitRate, error) {
	rows, err := sqlc.New(r.db).HitRates(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.HitRate, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.HitRate{
			Domain: row.Domain,
			Track:  row.Track,
			Hits:   int(row.Hits),
			Misses: int(row.Misses),
		})
	}
	return out, nil
}

// Replace swaps userID's untouched picks for recs and records the run as
// successful; picks the user acted on stay.
func (r *RecommendationsRepository) Replace(
	ctx context.Context,
	userID string,
	recs []domain.Recommendation,
	at time.Time,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := sqlc.New(tx)
	if err = q.DeleteUntouchedRecommendations(ctx, userID); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	for _, rec := range recs {
		sources, marshalErr := json.Marshal(rec.Sources)
		if marshalErr != nil {
			return postgres.PgxErrorToHTTPError(marshalErr)
		}
		err = q.InsertRecommendation(ctx, sqlc.InsertRecommendationParams{
			UserID:       userID,
			Domain:       rec.Domain,
			Track:        rec.Track,
			Title:        rec.Title,
			Creator:      rec.Creator,
			Year:         int32(rec.Year), //nolint:gosec // DB column is INT
			CatalogRef:   rec.CatalogRef,
			Url:          rec.URL,
			ImageUrl:     rec.ImageURL,
			Why:          rec.Why,
			Sources:      sources,
			Score:        int32(rec.Score), //nolint:gosec // DB column is INT
			GeneratedAt:  at,
			OnMyServices: rec.OnMyServices,
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	// The latest run is the one whose time matches the profile's, so the
	// profile row must exist.
	err = q.SaveRecommendationsRun(ctx, sqlc.SaveRecommendationsRunParams{
		UserID:        userID,
		RecommendedAt: &at,
	})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	return postgres.PgxErrorToHTTPError(tx.Commit(ctx))
}

// SaveError notes a failed run, keeping the previous picks.
func (r *RecommendationsRepository) SaveError(
	ctx context.Context,
	userID, note string,
	at time.Time,
) error {
	err := sqlc.New(r.db).SaveRecommendationsError(ctx,
		sqlc.SaveRecommendationsErrorParams{
			UserID:                     userID,
			RecommendationsError:       note,
			RecommendationsAttemptedAt: &at,
		})
	return postgres.PgxErrorToHTTPError(err)
}

// Request marks userID's picks pending as of at, unless a request since
// notBefore exists or there is no profile to write them from; it reports
// whether it did.
func (r *RecommendationsRepository) Request(
	ctx context.Context,
	userID string,
	at, notBefore time.Time,
) (bool, error) {
	done, err := sqlc.New(r.db).RequestRecommendations(ctx,
		sqlc.RequestRecommendationsParams{
			UserID:                       userID,
			RecommendationsRequestedAt:   &at,
			RecommendationsRequestedAt_2: &notBefore,
		})
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return done == 1, nil
}

// Due returns the users among userIDs with a profile whose picks were
// requested, or are missing or older than it and weren't attempted since it
// or since retryBefore.
func (r *RecommendationsRepository) Due(
	ctx context.Context,
	userIDs []string,
	retryBefore time.Time,
) ([]string, error) {
	due, err := sqlc.New(r.db).DueRecommendations(ctx,
		sqlc.DueRecommendationsParams{
			Column1:                    userIDs,
			RecommendationsAttemptedAt: &retryBefore,
		})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return due, nil
}

// Status returns the state of userID's latest picks run; a request is only
// pending while there is a profile to write picks from.
func (r *RecommendationsRepository) Status(
	ctx context.Context,
	userID string,
) (domain.PicksStatus, error) {
	row, err := sqlc.New(r.db).RecommendationsStatus(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PicksStatus{}, nil //nolint:exhaustruct // zero value
	}
	if err != nil {
		return domain.PicksStatus{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.PicksStatus{
		GeneratedAt: row.RecommendedAt,
		Error:       row.RecommendationsError,
		RequestedAt: row.RecommendationsRequestedAt,
		Pending:     row.Pending,
	}, nil
}
