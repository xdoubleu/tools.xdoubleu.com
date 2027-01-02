package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

func (r *ShoppingRepository) ListStores(
	ctx context.Context,
	userID string,
) ([]domain.Store, error) {
	rows, err := sqlc.New(r.db).ListStores(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Store, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Store{ID: row.ID, Name: row.Name})
	}
	return result, nil
}

// CreateStore inserts a store; a valid id makes repeats idempotent like
// AddCustomItem.
func (r *ShoppingRepository) CreateStore(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name string,
) (domain.Store, error) {
	row, err := sqlc.New(r.db).CreateStore(ctx, sqlc.CreateStoreParams{
		ID: nullableUUID(id), UserID: userID, Name: name,
	})
	if err != nil {
		return domain.Store{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Store{ID: row.ID, Name: row.Name}, nil
}

func (r *ShoppingRepository) RenameStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (domain.Store, error) {
	row, err := sqlc.New(r.db).RenameStore(ctx, sqlc.RenameStoreParams{
		ID: id, UserID: userID, Name: name,
	})
	if err != nil {
		return domain.Store{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.Store{ID: row.ID, Name: row.Name}, nil
}

func (r *ShoppingRepository) DeleteStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteStore(ctx, sqlc.DeleteStoreParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// GetStoreCategories returns userID's store's categories in walk-through
// order.
func (r *ShoppingRepository) GetStoreCategories(
	ctx context.Context,
	userID string,
	storeID uuid.UUID,
) ([]domain.Category, error) {
	if err := r.checkStoreOwnership(ctx, userID, storeID); err != nil {
		return nil, err
	}

	rows, err := sqlc.New(r.db).GetStoreCategories(ctx, storeID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Category, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.Category{ID: row.CID, Name: row.Name})
	}
	return result, nil
}

// SetStoreCategories replaces the store's category order (array index =
// sort_order), silently skipping ids not in familyID.
func (r *ShoppingRepository) SetStoreCategories(
	ctx context.Context,
	userID string,
	familyID uuid.UUID,
	storeID uuid.UUID,
	categoryIDs []uuid.UUID,
) error {
	if err := r.checkStoreOwnership(ctx, userID, storeID); err != nil {
		return err
	}

	q := sqlc.New(r.db)
	if err := q.DeleteStoreCategories(ctx, storeID); err != nil {
		return err
	}

	for i, categoryID := range categoryIDs {
		err := q.InsertStoreCategory(ctx, sqlc.InsertStoreCategoryParams{
			StoreID:    storeID,
			CategoryID: categoryID,
			SortOrder:  int32(i),
			FamilyID:   familyID,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *ShoppingRepository) checkStoreOwnership(
	ctx context.Context,
	userID string,
	storeID uuid.UUID,
) error {
	exists, err := sqlc.New(r.db).CheckStoreOwnership(
		ctx, sqlc.CheckStoreOwnershipParams{ID: storeID, UserID: userID},
	)
	if err != nil {
		return err
	}
	if !exists {
		return database.ErrResourceNotFound
	}
	return nil
}
