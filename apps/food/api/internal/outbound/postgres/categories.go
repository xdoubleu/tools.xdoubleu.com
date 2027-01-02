package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func (r *ShoppingRepository) ListCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.Category, error) {
	rows, err := sqlc.New(r.db).ListCategories(ctx, familyID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Category, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Category{ID: row.ID, Name: row.Name})
	}
	return result, nil
}

// CreateCategory inserts a category; a valid id makes repeats idempotent
// like AddCustomItem.
func (r *ShoppingRepository) CreateCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.NullUUID,
	name string,
) (domain.Category, error) {
	row, err := sqlc.New(r.db).CreateCategory(ctx, sqlc.CreateCategoryParams{
		ID: nullableUUID(id), FamilyID: familyID, Name: name,
	})
	if err != nil {
		return domain.Category{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Category{ID: row.ID, Name: row.Name}, nil
}

func (r *ShoppingRepository) RenameCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
	name string,
) (domain.Category, error) {
	row, err := sqlc.New(r.db).RenameCategory(ctx, sqlc.RenameCategoryParams{
		ID: id, FamilyID: familyID, Name: name,
	})
	if err != nil {
		return domain.Category{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Category{ID: row.ID, Name: row.Name}, nil
}

func (r *ShoppingRepository) DeleteCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteCategory(ctx, sqlc.DeleteCategoryParams{
		ID: id, FamilyID: familyID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
