package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

func (r *Repository) ListSections(
	ctx context.Context,
	userID string,
	projectID uuid.NullUUID,
) ([]domain.Section, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, project_id::text, name, position
		FROM todos.sections
		WHERE owner_user_id = $1
			AND ($2::uuid IS NULL OR project_id = $2)
		ORDER BY position, created_at, id`,
		userID, projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Section
	for rows.Next() {
		var s domain.Section
		if err = rows.Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *Repository) GetSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) (domain.Section, error) {
	var s domain.Section
	err := r.db.QueryRow(ctx, `
		SELECT id::text, project_id::text, name, position
		FROM todos.sections
		WHERE id = $1 AND owner_user_id = $2`,
		id, userID,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

// CreateSection inserts a section in a project the caller owns; a valid id
// makes repeats idempotent.
func (r *Repository) CreateSection(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	projectID uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	var s domain.Section
	err := r.db.QueryRow(ctx, `
		INSERT INTO todos.sections AS s (
			id, owner_user_id, project_id, name, position
		)
		SELECT COALESCE($1::uuid, gen_random_uuid()), $2, p.id, $4, $5
		FROM todos.projects p
		WHERE p.id = $3 AND p.owner_user_id = $2
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE s.owner_user_id = EXCLUDED.owner_user_id
		RETURNING id::text, project_id::text, name, position`,
		id, userID, projectID, name, position,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

func (r *Repository) UpdateSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	var s domain.Section
	err := r.db.QueryRow(ctx, `
		UPDATE todos.sections
		SET name = $3, position = $4
		WHERE id = $1 AND owner_user_id = $2
		RETURNING id::text, project_id::text, name, position`,
		id, userID, name, position,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

// DeleteSection removes the section; its tasks stay in their project.
func (r *Repository) DeleteSection(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.sections
		WHERE id = $1 AND owner_user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
