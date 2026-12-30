package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// tagTable names a table shaped like projects and labels; it is never user input.
type tagTable string

const (
	projectsTable tagTable = "todos.projects"
	labelsTable   tagTable = "todos.labels"
)

func (r *Repository) ListProjects(
	ctx context.Context,
	caller domain.Caller,
) ([]domain.Project, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id::text, p.name, p.color
		FROM todos.projects AS p
		WHERE (
			p.owner_user_id = $1
			OR $2::boolean
			OR EXISTS (
				SELECT 1 FROM todos.project_shares AS ps
				WHERE ps.project_id = p.id
					AND ps.group_name = ANY($3::text[])
			)
		)
		ORDER BY lower(p.name), p.created_at`,
		caller.UserID, caller.Admin, caller.Groups,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Project
	for rows.Next() {
		var t domain.Tag
		if err = rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// GetProject reads one project the caller can use.
func (r *Repository) GetProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) (domain.Project, error) {
	var t domain.Tag
	err := r.db.QueryRow(ctx, `
		SELECT p.id::text, p.name, p.color
		FROM todos.projects AS p
		WHERE p.id = $1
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
	).Scan(&t.ID, &t.Name, &t.Color)
	if err != nil {
		return domain.Project{}, postgres.PgxErrorToHTTPError(err)
	}
	return t, nil
}

func (r *Repository) CreateProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.NullUUID,
	name, color string,
) (domain.Project, error) {
	return r.createTag(ctx, projectsTable, caller.UserID, id, name, color)
}

func (r *Repository) UpdateProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	name, color string,
) (domain.Project, error) {
	var t domain.Tag
	err := r.db.QueryRow(ctx, `
		UPDATE todos.projects AS p
		SET name = $3, color = $4
		WHERE p.id = $1
			AND (
				p.owner_user_id = $2
				OR $5::boolean
				OR EXISTS (
					SELECT 1 FROM todos.project_shares AS ps
					WHERE ps.project_id = p.id
						AND ps.group_name = ANY($6::text[])
				)
			)
		RETURNING p.id::text, p.name, p.color`,
		id, caller.UserID, name, color, caller.Admin, caller.Groups,
	).Scan(&t.ID, &t.Name, &t.Color)
	if err != nil {
		return domain.Project{}, postgres.PgxErrorToHTTPError(err)
	}
	return t, nil
}

// DeleteProject removes the project; its tasks fall back to the Inbox.
func (r *Repository) DeleteProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM todos.projects AS p
		WHERE p.id = $1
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
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *Repository) ListLabels(
	ctx context.Context,
	userID string,
) ([]domain.Label, error) {
	return r.listTags(ctx, labelsTable, userID)
}

func (r *Repository) CreateLabel(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Label, error) {
	return r.createTag(ctx, labelsTable, userID, id, name, color)
}

func (r *Repository) UpdateLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (domain.Label, error) {
	return r.updateTag(ctx, labelsTable, userID, id, name, color)
}

func (r *Repository) DeleteLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return r.deleteTag(ctx, labelsTable, userID, id)
}

func (r *Repository) listTags(
	ctx context.Context,
	table tagTable,
	userID string,
) ([]domain.Tag, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, name, color
		FROM `+string(table)+`
		WHERE owner_user_id = $1
		ORDER BY lower(name), created_at`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Tag
	for rows.Next() {
		var t domain.Tag
		if err = rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// createTag inserts a row; a valid id makes repeats idempotent.
func (r *Repository) createTag(
	ctx context.Context,
	table tagTable,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Tag, error) {
	var t domain.Tag
	err := r.db.QueryRow(ctx, `
		INSERT INTO `+string(table)+` AS t (id, owner_user_id, name, color)
		VALUES (COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE t.owner_user_id = EXCLUDED.owner_user_id
		RETURNING id::text, name, color`,
		id, userID, name, color,
	).Scan(&t.ID, &t.Name, &t.Color)
	if err != nil {
		return domain.Tag{}, postgres.PgxErrorToHTTPError(err)
	}
	return t, nil
}

func (r *Repository) updateTag(
	ctx context.Context,
	table tagTable,
	userID string,
	id uuid.UUID,
	name, color string,
) (domain.Tag, error) {
	var t domain.Tag
	err := r.db.QueryRow(ctx, `
		UPDATE `+string(table)+`
		SET name = $3, color = $4
		WHERE id = $1 AND owner_user_id = $2
		RETURNING id::text, name, color`,
		id, userID, name, color,
	).Scan(&t.ID, &t.Name, &t.Color)
	if err != nil {
		return domain.Tag{}, postgres.PgxErrorToHTTPError(err)
	}
	return t, nil
}

func (r *Repository) deleteTag(
	ctx context.Context,
	table tagTable,
	userID string,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM `+string(table)+`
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
