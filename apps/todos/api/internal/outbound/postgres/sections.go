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
	caller domain.Caller,
	projectID uuid.NullUUID,
) ([]domain.Section, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id::text, s.project_id::text, s.name, s.position
		FROM todos.sections AS s
		JOIN todos.projects AS p ON p.id = s.project_id
		WHERE (
			p.owner_user_id = $1
			OR $2::boolean
			OR EXISTS (
				SELECT 1 FROM todos.project_shares AS ps
				WHERE ps.project_id = p.id
					AND ps.group_name = ANY($3::text[])
			)
		)
			AND ($4::uuid IS NULL OR s.project_id = $4)
		ORDER BY s.position, s.created_at, s.id`,
		caller.UserID, caller.Admin, caller.Groups, projectID,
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
	caller domain.Caller,
	id uuid.UUID,
) (domain.Section, error) {
	var s domain.Section
	err := r.db.QueryRow(ctx, `
		SELECT s.id::text, s.project_id::text, s.name, s.position
		FROM todos.sections AS s
		JOIN todos.projects AS p ON p.id = s.project_id
		WHERE s.id = $1
			AND (
				p.owner_user_id = $2
				OR $3::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY($4::text[])
				)
			)`,
		id, caller.UserID, caller.Admin, caller.Groups,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

// CreateSection inserts a section in a project the caller can use; a valid id
// makes repeats idempotent.
func (r *Repository) CreateSection(
	ctx context.Context,
	caller domain.Caller,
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
		FROM todos.projects AS p
		WHERE p.id = $3
			AND (
				p.owner_user_id = $2
				OR $6::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY($7::text[])
				)
			)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE s.owner_user_id = EXCLUDED.owner_user_id
		RETURNING id::text, project_id::text, name, position`,
		id, caller.UserID, projectID, name, position, caller.Admin, caller.Groups,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

func (r *Repository) UpdateSection(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	var s domain.Section
	err := r.db.QueryRow(ctx, `
		UPDATE todos.sections AS s
		SET name = $3, position = $4
		WHERE s.id = $1
			AND EXISTS (
				SELECT 1 FROM todos.projects AS p
				WHERE p.id = s.project_id
					AND (
						p.owner_user_id = $2
						OR $5::boolean
						OR EXISTS (
							SELECT 1 FROM todos.project_shares AS ps
							WHERE ps.project_id = p.id
								AND ps.group_name = ANY($6::text[])
						)
					)
			)
		RETURNING s.id::text, s.project_id::text, s.name, s.position`,
		id, caller.UserID, name, position, caller.Admin, caller.Groups,
	).Scan(&s.ID, &s.ProjectID, &s.Name, &s.Position)
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return s, nil
}

// DeleteSection removes the section; its tasks stay in their project.
func (r *Repository) DeleteSection(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.sections AS s
		WHERE s.id = $1
			AND EXISTS (
				SELECT 1 FROM todos.projects AS p
				WHERE p.id = s.project_id
					AND (
						p.owner_user_id = $2
						OR $3::boolean
						OR EXISTS (
							SELECT 1 FROM todos.project_shares AS ps
							WHERE ps.project_id = p.id
								AND ps.group_name = ANY($4::text[])
						)
					)
			)`,
		id, caller.UserID, caller.Admin, caller.Groups,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
