package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	postgres "tools.xdoubleu.com/kit/api/database/postgres"
)

const hookColumns = `id::text, name, url, created_at`

func scanHook(row pgx.Row) (domain.TodoHook, error) {
	var hook domain.TodoHook
	err := row.Scan(&hook.ID, &hook.Name, &hook.URL, &hook.CreatedAt)
	return hook, err
}

// ListTodoHooks returns every Todos hook, oldest first.
func (r *Repository) ListTodoHooks(ctx context.Context) ([]domain.TodoHook, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+hookColumns+` FROM alerts.todos_hooks ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hooks []domain.TodoHook
	for rows.Next() {
		hook, scanErr := scanHook(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		hooks = append(hooks, hook)
	}
	return hooks, rows.Err()
}

// GetTodoHook returns one hook.
func (r *Repository) GetTodoHook(
	ctx context.Context, id uuid.UUID,
) (domain.TodoHook, error) {
	hook, err := scanHook(r.db.QueryRow(ctx,
		`SELECT `+hookColumns+` FROM alerts.todos_hooks WHERE id = $1`, id))
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hook, nil
}

// TodoHookExists reports whether a hook with id exists.
func (r *Repository) TodoHookExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM alerts.todos_hooks WHERE id = $1)`, id,
	).Scan(&exists)
	return exists, err
}

// CreateTodoHook inserts a hook; a valid id makes repeats idempotent.
func (r *Repository) CreateTodoHook(
	ctx context.Context, id uuid.NullUUID, name, rawURL string,
) (domain.TodoHook, error) {
	hook, err := scanHook(r.db.QueryRow(ctx, `
		INSERT INTO alerts.todos_hooks AS h (id, name, url)
		VALUES (COALESCE($1::uuid, gen_random_uuid()), $2, $3)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
		RETURNING `+hookColumns,
		id, name, rawURL,
	))
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hook, nil
}

// UpdateTodoHook replaces a hook's name and URL.
func (r *Repository) UpdateTodoHook(
	ctx context.Context, id uuid.UUID, name, rawURL string,
) (domain.TodoHook, error) {
	hook, err := scanHook(r.db.QueryRow(ctx, `
		UPDATE alerts.todos_hooks AS h SET
			name = $2, url = $3
		WHERE h.id = $1
		RETURNING `+hookColumns,
		id, name, rawURL,
	))
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hook, nil
}

// EnsureTodoHook inserts a hook or updates the one with its id, so the deploy
// owns that row's name and URL.
func (r *Repository) EnsureTodoHook(
	ctx context.Context, id uuid.UUID, name, rawURL string,
) (domain.TodoHook, error) {
	hook, err := scanHook(r.db.QueryRow(ctx, `
		INSERT INTO alerts.todos_hooks AS h (id, name, url)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name, url = EXCLUDED.url
		RETURNING `+hookColumns,
		id, name, rawURL,
	))
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hook, nil
}

// DeleteTodoHook removes a hook.
func (r *Repository) DeleteTodoHook(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM alerts.todos_hooks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}
