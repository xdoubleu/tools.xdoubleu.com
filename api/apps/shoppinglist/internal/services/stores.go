package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/shoppinglist/internal/repositories"
)

func (s *ShoppingService) ListStores(
	ctx context.Context,
	userID string,
) ([]repositories.Store, error) {
	return s.layouts.ListStores(ctx, userID)
}

func (s *ShoppingService) CreateStore(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name string,
) (repositories.Store, error) {
	return s.layouts.CreateStore(ctx, userID, id, name)
}

func (s *ShoppingService) RenameStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (repositories.Store, error) {
	return s.layouts.RenameStore(ctx, userID, id, name)
}

func (s *ShoppingService) DeleteStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return s.layouts.DeleteStore(ctx, userID, id)
}

func (s *ShoppingService) GetStoreCategories(
	ctx context.Context,
	userID string,
	storeID uuid.UUID,
) ([]repositories.Category, error) {
	return s.layouts.GetStoreCategories(ctx, userID, storeID)
}

func (s *ShoppingService) SetStoreCategories(
	ctx context.Context,
	userID string,
	storeID uuid.UUID,
	categoryIDs []uuid.UUID,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	return s.layouts.SetStoreCategories(ctx, userID, familyID, storeID, categoryIDs)
}
