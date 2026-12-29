package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	postgres "tools.xdoubleu.com/kit/api/database/postgres"
)

const ruleColumns = `
	r.id::text, r.name, r.enabled, r.match_source, r.match_rule,
	r.match_severity, r.destination, COALESCE(r.todos_hook_id::text, ''),
	r.section, r.labels, r.priority, r.created_at, r.updated_at`

func scanRule(row pgx.Row) (domain.Rule, error) {
	var rule domain.Rule
	err := row.Scan(
		&rule.ID, &rule.Name, &rule.Enabled, &rule.MatchSource, &rule.MatchRule,
		&rule.MatchSeverity, &rule.Destination, &rule.TodosHookID,
		&rule.Section, &rule.Labels, &rule.Priority, &rule.CreatedAt,
		&rule.UpdatedAt,
	)
	if rule.Labels == nil {
		rule.Labels = []string{}
	}
	return rule, err
}

func hookID(raw string) uuid.NullUUID {
	if raw == "" {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}

// ListRules returns every rule, oldest first.
func (r *Repository) ListRules(ctx context.Context) ([]domain.Rule, error) {
	return r.listRules(ctx, "ORDER BY r.created_at, r.id")
}

// ListEnabledRules returns the enabled rules, oldest first.
func (r *Repository) ListEnabledRules(ctx context.Context) ([]domain.Rule, error) {
	return r.listRules(ctx, "WHERE r.enabled ORDER BY r.created_at, r.id")
}

func (r *Repository) listRules(
	ctx context.Context, suffix string,
) ([]domain.Rule, error) {
	rows, err := r.db.Query(ctx, `SELECT `+ruleColumns+` FROM alerts.rules r `+suffix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rules []domain.Rule
	for rows.Next() {
		rule, scanErr := scanRule(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

// GetRule returns one rule.
func (r *Repository) GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	rule, err := scanRule(r.db.QueryRow(ctx,
		`SELECT `+ruleColumns+` FROM alerts.rules r WHERE r.id = $1`, id))
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return rule, nil
}

// CreateRule inserts a rule; a valid id makes repeats idempotent.
func (r *Repository) CreateRule(
	ctx context.Context, id uuid.NullUUID, in domain.RuleInput,
) (domain.Rule, error) {
	rule, err := scanRule(r.db.QueryRow(ctx, `
		INSERT INTO alerts.rules AS r (
			id, name, enabled, match_source, match_rule, match_severity,
			destination, todos_hook_id, section, labels, priority
		)
		VALUES (
			COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11
		)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
		RETURNING `+ruleColumns,
		id, in.Name, in.Enabled, in.MatchSource, in.MatchRule, in.MatchSeverity,
		in.Destination, hookID(in.TodosHookID), in.Section, in.Labels, in.Priority,
	))
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return rule, nil
}

// UpdateRule replaces a rule's editable fields.
func (r *Repository) UpdateRule(
	ctx context.Context, id uuid.UUID, in domain.RuleInput,
) (domain.Rule, error) {
	rule, err := scanRule(r.db.QueryRow(ctx, `
		UPDATE alerts.rules AS r SET
			name = $2, enabled = $3, match_source = $4, match_rule = $5,
			match_severity = $6, destination = $7, todos_hook_id = $8,
			section = $9, labels = $10, priority = $11, updated_at = now()
		WHERE r.id = $1
		RETURNING `+ruleColumns,
		id, in.Name, in.Enabled, in.MatchSource, in.MatchRule, in.MatchSeverity,
		in.Destination, hookID(in.TodosHookID), in.Section, in.Labels, in.Priority,
	))
	if err != nil {
		return domain.Rule{}, postgres.PgxErrorToHTTPError(err)
	}
	return rule, nil
}

// DeleteRule removes a rule.
func (r *Repository) DeleteRule(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM alerts.rules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}
