package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres/sqlc"
	postgres "tools.xdoubleu.com/common/api/kit/database/postgres"
)

func ruleFromRow(row sqlc.GetRuleRow) domain.Rule {
	labels := row.Labels
	if labels == nil {
		labels = []string{}
	}
	return domain.Rule{
		ID:            row.ID,
		Name:          row.Name,
		Enabled:       row.Enabled,
		MatchSource:   row.MatchSource,
		MatchRule:     row.MatchRule,
		MatchSeverity: row.MatchSeverity,
		Destination:   row.Destination,
		TodosHookID:   row.TodosHookID,
		Section:       row.Section,
		Labels:        labels,
		Priority:      int(row.Priority),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

func hookID(raw string) *uuid.UUID {
	if raw == "" {
		return nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}

func nullableUUID(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	return &id.UUID
}

// ListRules returns every rule, oldest first.
func (r *Repository) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := sqlc.New(r.db).ListRules(ctx)
	if err != nil {
		return nil, err
	}
	rules := make([]domain.Rule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, ruleFromRow(sqlc.GetRuleRow(row)))
	}
	return rules, nil
}

// ListEnabledRules returns the enabled rules, oldest first.
func (r *Repository) ListEnabledRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := sqlc.New(r.db).ListEnabledRules(ctx)
	if err != nil {
		return nil, err
	}
	rules := make([]domain.Rule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, ruleFromRow(sqlc.GetRuleRow(row)))
	}
	return rules, nil
}

// GetRule returns one rule.
func (r *Repository) GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	row, err := sqlc.New(r.db).GetRule(ctx, id)
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return ruleFromRow(row), nil
}

// CreateRule inserts a rule; a valid id makes repeats idempotent.
func (r *Repository) CreateRule(
	ctx context.Context, id uuid.NullUUID, in domain.RuleInput,
) (domain.Rule, error) {
	row, err := sqlc.New(r.db).CreateRule(ctx, sqlc.CreateRuleParams{
		ID:            nullableUUID(id),
		Name:          in.Name,
		Enabled:       in.Enabled,
		MatchSource:   in.MatchSource,
		MatchRule:     in.MatchRule,
		MatchSeverity: in.MatchSeverity,
		Destination:   in.Destination,
		TodosHookID:   hookID(in.TodosHookID),
		Section:       in.Section,
		Labels:        in.Labels,
		Priority:      int32(in.Priority), //nolint:gosec // priority is 0-4
	})
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return ruleFromRow(sqlc.GetRuleRow(row)), nil
}

// UpdateRule replaces a rule's editable fields.
func (r *Repository) UpdateRule(
	ctx context.Context, id uuid.UUID, in domain.RuleInput,
) (domain.Rule, error) {
	row, err := sqlc.New(r.db).UpdateRule(ctx, sqlc.UpdateRuleParams{
		Name:          in.Name,
		Enabled:       in.Enabled,
		MatchSource:   in.MatchSource,
		MatchRule:     in.MatchRule,
		MatchSeverity: in.MatchSeverity,
		Destination:   in.Destination,
		TodosHookID:   hookID(in.TodosHookID),
		Section:       in.Section,
		Labels:        in.Labels,
		Priority:      int32(in.Priority), //nolint:gosec // priority is 0-4
		ID:            id,
	})
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return ruleFromRow(sqlc.GetRuleRow(row)), nil
}

// DeleteRule removes a rule.
func (r *Repository) DeleteRule(ctx context.Context, id uuid.UUID) error {
	done, err := sqlc.New(r.db).DeleteRule(ctx, id)
	if err != nil {
		return err
	}
	if done == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}
