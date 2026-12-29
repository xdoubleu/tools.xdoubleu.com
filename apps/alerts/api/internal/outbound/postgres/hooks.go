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

// GetTodoHook returns one hook without its token.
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

// CreateTodoHook inserts a hook with its sealed token; a valid id makes repeats
// idempotent.
func (r *Repository) CreateTodoHook(
	ctx context.Context, id uuid.NullUUID, name, rawURL, token string,
) (domain.TodoHook, error) {
	sealed, err := r.sealer.Encrypt([]byte(token))
	if err != nil {
		return domain.TodoHook{}, err
	}
	hook, err := scanHook(r.db.QueryRow(ctx, `
		INSERT INTO alerts.todos_hooks AS h (id, name, url, token_sealed)
		VALUES (COALESCE($1::uuid, gen_random_uuid()), $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
		RETURNING `+hookColumns,
		id, name, rawURL, sealed,
	))
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hook, nil
}

// UpdateTodoHook replaces a hook's name and URL, and its token when token is
// not empty.
func (r *Repository) UpdateTodoHook(
	ctx context.Context, id uuid.UUID, name, rawURL, token string,
) (domain.TodoHook, error) {
	var sealed []byte
	if token != "" {
		var err error
		sealed, err = r.sealer.Encrypt([]byte(token))
		if err != nil {
			return domain.TodoHook{}, err
		}
	}
	hook, err := scanHook(r.db.QueryRow(ctx, `
		UPDATE alerts.todos_hooks AS h SET
			name = $2, url = $3,
			token_sealed = COALESCE($4::bytea, h.token_sealed)
		WHERE h.id = $1
		RETURNING `+hookColumns,
		id, name, rawURL, sealed,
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

// TodoHookWithToken returns a hook and its decrypted token for a delivery.
func (r *Repository) TodoHookWithToken(
	ctx context.Context, id uuid.UUID,
) (domain.TodoHook, string, error) {
	var (
		hook   domain.TodoHook
		sealed []byte
	)
	err := r.db.QueryRow(ctx, `
		SELECT id::text, name, url, created_at, token_sealed
		FROM alerts.todos_hooks WHERE id = $1`, id,
	).Scan(&hook.ID, &hook.Name, &hook.URL, &hook.CreatedAt, &sealed)
	if err != nil {
		return domain.TodoHook{}, "", postgres.PgxErrorToHTTPError(err)
	}
	token, err := r.sealer.Decrypt(sealed)
	if err != nil {
		return domain.TodoHook{}, "", err
	}
	return hook, string(token), nil
}
