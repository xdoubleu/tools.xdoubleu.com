package services

import (
	"context"
	"strings"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
)

// SetItemAlias exports name as canonical; an empty canonical unmerges name.
func (s *ShoppingService) SetItemAlias(
	ctx context.Context,
	userID, name, canonical string,
) error {
	alias := normalizeItemName(name)
	canonical = normalizeItemName(canonical)
	if alias == canonical {
		return ErrSelfAlias
	}

	people, err := s.family.People(ctx, userID)
	if err != nil {
		return err
	}
	if canonical == "" {
		return s.repo.DeleteItemAlias(ctx, people, alias)
	}
	return s.repo.SetItemAlias(ctx, people, alias, canonical)
}

func (s *ShoppingService) ListIngredientUnits(
	ctx context.Context,
	userID string,
) ([]domain.IngredientUnit, error) {
	people, err := s.family.People(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListIngredientUnits(ctx, people)
}

// normalizeItemName matches the SQL LOWER(TRIM(name)) catalog key.
func normalizeItemName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
