package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/api/internal/domain"
	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// FilterRulesRepository stores per-user item filter rules.
type FilterRulesRepository struct {
	db postgres.DB
}

func filterRuleFromFields(
	id uuid.UUID,
	userID string,
	feedID *uuid.UUID,
	kind, value string,
	createdAt time.Time,
	filteredCount int,
) domain.FilterRule {
	return domain.FilterRule{
		ID:            id,
		UserID:        userID,
		FeedID:        feedID,
		Kind:          kind,
		Value:         value,
		CreatedAt:     createdAt,
		FilteredCount: filteredCount,
	}
}

// ListForFeed returns the user's rules applying to feedID, its own and the
// global ones.
func (repo *FilterRulesRepository) ListForFeed(
	ctx context.Context,
	userID string,
	feedID uuid.UUID,
) ([]domain.FilterRule, error) {
	rows, err := sqlc.New(repo.db).ListFilterRulesForFeed(
		ctx, sqlc.ListFilterRulesForFeedParams{UserID: userID, FeedID: &feedID},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.FilterRule
	for _, row := range rows {
		out = append(out, filterRuleFromFields(
			row.ID, row.UserID, row.FeedID, row.Kind, row.Value,
			row.CreatedAt, 0,
		))
	}
	return out, nil
}

// ListByUser returns the user's rules, oldest first, with FilteredCount.
func (repo *FilterRulesRepository) ListByUser(
	ctx context.Context,
	userID string,
) ([]domain.FilterRule, error) {
	rows, err := sqlc.New(repo.db).ListFilterRulesByUser(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.FilterRule
	for _, row := range rows {
		out = append(out, filterRuleFromFields(
			row.ID, row.UserID, row.FeedID, row.Kind, row.Value,
			row.CreatedAt, int(row.FilteredCount),
		))
	}
	return out, nil
}

// Create stores a rule and, atomically, filters the scope's existing items
// that are unread, not bookmarked, not dismissed, not yet filtered or
// expired and never restored.
// FilteredCount is how many it filtered. Returns
// database.ErrResourceNotFound when feedID isn't the user's, and
// database.ErrResourceConflict for a duplicate rule.
func (repo *FilterRulesRepository) Create(
	ctx context.Context,
	userID string,
	feedID *uuid.UUID,
	kind, value string,
) (*domain.FilterRule, error) {
	row, err := sqlc.New(repo.db).CreateFilterRule(
		ctx, sqlc.CreateFilterRuleParams{
			UserID: userID,
			FeedID: feedID,
			Kind:   kind,
			Value:  value,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	rule := filterRuleFromFields(
		row.ID, row.UserID, row.FeedID, row.Kind, row.Value,
		row.CreatedAt, int(row.FilteredCount),
	)
	return &rule, nil
}

// Delete removes one of the user's rules; its items stay filtered with
// filtered_rule_id cleared. Returns database.ErrResourceNotFound when none
// matches.
func (repo *FilterRulesRepository) Delete(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	affected, err := sqlc.New(repo.db).DeleteFilterRule(
		ctx, sqlc.DeleteFilterRuleParams{UserID: userID, ID: id},
	)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if affected == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
