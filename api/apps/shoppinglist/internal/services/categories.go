package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/shoppinglist/internal/repositories"
)

func (s *ShoppingService) ListCategories(
	ctx context.Context,
	userID string,
) ([]repositories.Category, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.categories.ListCategories(ctx, familyID)
}

func (s *ShoppingService) CreateCategory(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name string,
) (repositories.Category, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return repositories.Category{}, err
	}
	return s.categories.CreateCategory(ctx, familyID, id, name)
}

func (s *ShoppingService) RenameCategory(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (repositories.Category, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return repositories.Category{}, err
	}
	return s.categories.RenameCategory(ctx, familyID, id, name)
}

func (s *ShoppingService) DeleteCategory(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	return s.categories.DeleteCategory(ctx, familyID, id)
}

func (s *ShoppingService) ListItemNames(
	ctx context.Context,
	userID string,
) ([]repositories.ItemName, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.settings.ListItemNames(ctx, familyID)
}

func (s *ShoppingService) ListItemCategories(
	ctx context.Context,
	userID string,
) ([]repositories.ItemCategory, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.settings.ListItemCategories(ctx, familyID)
}

func (s *ShoppingService) SetItemCategory(
	ctx context.Context,
	userID, name string,
	categoryID uuid.UUID,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	return s.settings.SetItemCategory(ctx, familyID, name, categoryID)
}

func (s *ShoppingService) SetItemExcluded(
	ctx context.Context,
	userID, name string,
	excluded bool,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	return s.settings.SetItemExcluded(ctx, familyID, name, excluded)
}
