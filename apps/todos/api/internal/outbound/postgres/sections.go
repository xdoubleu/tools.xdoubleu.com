package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func sectionFromValues(id, projectID, name string, position int32) domain.Section {
	return domain.Section{
		ID: id, ProjectID: projectID, Name: name, Position: int(position),
	}
}

func (r *Repository) ListSections(
	ctx context.Context,
	caller domain.Caller,
	projectID uuid.NullUUID,
) ([]domain.Section, error) {
	rows, err := sqlc.New(r.db).ListSections(ctx, sqlc.ListSectionsParams{
		Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
		ProjectID: optionalID(projectID),
	})
	if err != nil {
		return nil, err
	}
	var result []domain.Section
	for _, row := range rows {
		result = append(result, sectionFromValues(
			row.SID, row.SProjectID, row.Name, row.Position,
		))
	}
	return result, nil
}

func (r *Repository) GetSection(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) (domain.Section, error) {
	row, err := sqlc.New(r.db).GetSection(ctx, sqlc.GetSectionParams{
		ID: id, Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return sectionFromValues(
		row.SID, row.SProjectID, row.Name, row.Position,
	), nil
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
	row, err := sqlc.New(r.db).CreateSection(ctx, sqlc.CreateSectionParams{
		NewID: optionalID(id), Owner: caller.UserID, Name: name,
		Position:  int32(position), //nolint:gosec // small position
		ProjectID: projectID,
		Admin:     caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return sectionFromValues(
		row.ID, row.ProjectID, row.Name, row.Position,
	), nil
}

func (r *Repository) UpdateSection(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
	name string,
	position int,
) (domain.Section, error) {
	row, err := sqlc.New(r.db).UpdateSection(ctx, sqlc.UpdateSectionParams{
		Name: name, Position: int32(position), //nolint:gosec // small position
		ID:    id,
		Owner: caller.UserID, Admin: caller.Admin, Groups: caller.Groups,
	})
	if err != nil {
		return domain.Section{}, postgres.PgxErrorToHTTPError(err)
	}
	return sectionFromValues(
		row.SID, row.SProjectID, row.Name, row.Position,
	), nil
}

// DeleteSection removes the section; its tasks stay in their project.
func (r *Repository) DeleteSection(
	ctx context.Context,
	caller domain.Caller,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteSection(ctx, sqlc.DeleteSectionParams{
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
