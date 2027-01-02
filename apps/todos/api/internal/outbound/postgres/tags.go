package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func (r *Repository) ListProjects(
	ctx context.Context,
	caller domain.Caller,
) ([]domain.Project, error) {
	rows, err := sqlc.New(r.db).ListProjects(ctx, sqlc.ListProjectsParams{
		Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return nil, err
	}
	var result []domain.Project
	for _, row := range rows {
		result = append(result, domain.Project{
			ID: row.PID, Name: row.Name, Color: row.Color, Locked: row.Locked,
		})
	}
	return result, nil
}

// GetProject reads one project the caller can use.
func (r *Repository) GetProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) (domain.Project, error) {
	row, err := sqlc.New(r.db).GetProject(ctx, sqlc.GetProjectParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Project{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Project{
		ID: row.PID, Name: row.Name, Color: row.Color, Locked: row.Locked,
	}, nil
}

func (r *Repository) CreateProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.NullUUID,
	name, color string,
	locked bool,
) (domain.Project, error) {
	row, err := sqlc.New(r.db).CreateProject(ctx, sqlc.CreateProjectParams{
		NewID: optionalID(id), Owner: caller.UserID, Name: name, Color: color,
		Locked: locked,
	})
	if err != nil {
		return domain.Project{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Project{
		ID: row.ID, Name: row.Name, Color: row.Color, Locked: row.Locked,
	}, nil
}

func (r *Repository) UpdateProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	name, color string,
) (domain.Project, error) {
	row, err := sqlc.New(r.db).UpdateProject(ctx, sqlc.UpdateProjectParams{
		Name: name, Color: color, ID: id,
		Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Project{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Project{
		ID: row.PID, Name: row.Name, Color: row.Color, Locked: row.Locked,
	}, nil
}

// DeleteProject removes the project; its tasks fall back to the Inbox.
func (r *Repository) DeleteProject(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteProject(ctx, sqlc.DeleteProjectParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *Repository) ListLabels(
	ctx context.Context,
	caller domain.Caller,
) ([]domain.Label, error) {
	rows, err := sqlc.New(r.db).ListLabels(ctx, sqlc.ListLabelsParams{
		Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return nil, err
	}
	var result []domain.Label
	for _, row := range rows {
		result = append(result, domain.Label{
			ID: row.ID, Name: row.Name, Color: row.Color, Locked: false,
		})
	}
	return result, nil
}

func (r *Repository) CreateLabel(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, color string,
) (domain.Label, error) {
	row, err := sqlc.New(r.db).CreateLabel(ctx, sqlc.CreateLabelParams{
		NewID: optionalID(id), Owner: userID, Name: name, Color: color,
	})
	if err != nil {
		return domain.Label{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Label{
		ID: row.ID, Name: row.Name, Color: row.Color, Locked: false,
	}, nil
}

func (r *Repository) UpdateLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name, color string,
) (domain.Label, error) {
	row, err := sqlc.New(r.db).UpdateLabel(ctx, sqlc.UpdateLabelParams{
		Name: name, Color: color, ID: id, Owner: userID,
	})
	if err != nil {
		return domain.Label{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Label{
		ID: row.LID, Name: row.Name, Color: row.Color, Locked: false,
	}, nil
}

func (r *Repository) DeleteLabel(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteLabel(ctx, sqlc.DeleteLabelParams{
		ID: id, Owner: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
