package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres/sqlc"
	postgres "tools.xdoubleu.com/common/api/kit/database/postgres"
)

func hookFromRow(row sqlc.GetTodoHookRow) domain.TodoHook {
	return domain.TodoHook{
		ID: row.ID, Name: row.Name, URL: row.Url, CreatedAt: row.CreatedAt,
	}
}

// ListTodoHooks returns every Todos hook, oldest first.
func (r *Repository) ListTodoHooks(ctx context.Context) ([]domain.TodoHook, error) {
	rows, err := sqlc.New(r.db).ListTodoHooks(ctx)
	if err != nil {
		return nil, err
	}
	hooks := make([]domain.TodoHook, 0, len(rows))
	for _, row := range rows {
		hooks = append(hooks, hookFromRow(sqlc.GetTodoHookRow(row)))
	}
	return hooks, nil
}

// GetTodoHook returns one hook.
func (r *Repository) GetTodoHook(
	ctx context.Context, id uuid.UUID,
) (domain.TodoHook, error) {
	row, err := sqlc.New(r.db).GetTodoHook(ctx, id)
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hookFromRow(row), nil
}

// TodoHookExists reports whether a hook with id exists.
func (r *Repository) TodoHookExists(ctx context.Context, id uuid.UUID) (bool, error) {
	return sqlc.New(r.db).TodoHookExists(ctx, id)
}

// CreateTodoHook inserts a hook; a valid id makes repeats idempotent.
func (r *Repository) CreateTodoHook(
	ctx context.Context, id uuid.NullUUID, name, rawURL string,
) (domain.TodoHook, error) {
	row, err := sqlc.New(r.db).CreateTodoHook(ctx, sqlc.CreateTodoHookParams{
		ID: nullableUUID(id), Name: name, Url: rawURL,
	})
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hookFromRow(sqlc.GetTodoHookRow(row)), nil
}

// UpdateTodoHook replaces a hook's name and URL.
func (r *Repository) UpdateTodoHook(
	ctx context.Context, id uuid.UUID, name, rawURL string,
) (domain.TodoHook, error) {
	row, err := sqlc.New(r.db).UpdateTodoHook(ctx, sqlc.UpdateTodoHookParams{
		Name: name, Url: rawURL, ID: id,
	})
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hookFromRow(sqlc.GetTodoHookRow(row)), nil
}

// EnsureTodoHook inserts a hook or updates the one with its id, so the deploy
// owns that row's name and URL.
func (r *Repository) EnsureTodoHook(
	ctx context.Context, id uuid.UUID, name, rawURL string,
) (domain.TodoHook, error) {
	row, err := sqlc.New(r.db).EnsureTodoHook(ctx, sqlc.EnsureTodoHookParams{
		ID: id, Name: name, Url: rawURL,
	})
	if err != nil {
		return domain.TodoHook{}, postgres.PgxErrorToHTTPError(err)
	}
	return hookFromRow(sqlc.GetTodoHookRow(row)), nil
}

// DeleteTodoHook removes a hook.
func (r *Repository) DeleteTodoHook(ctx context.Context, id uuid.UUID) error {
	done, err := sqlc.New(r.db).DeleteTodoHook(ctx, id)
	if err != nil {
		return err
	}
	if done == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}
