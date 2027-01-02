package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
)

// ListItemNames returns distinct normalized names from the custom
// items of people, recipe ingredients and meal-plan custom entries, with an
// excluded flag. A name is excluded only when no active source remains, so
// the UI can offer to restore it. Canonicals of active aliases count as
// active, since they're what the export shows.
func (r *ShoppingRepository) ListItemNames(
	ctx context.Context,
	people []string,
) ([]domain.ItemName, error) {
	rows, err := sqlc.New(r.db).ListItemNames(ctx, people)
	if err != nil {
		return nil, err
	}
	result := make([]domain.ItemName, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.ItemName{
			Name: row.Name, Excluded: row.Excluded, MergedInto: row.MergedInto,
		})
	}
	return result, nil
}

// ListItemCategories returns the raw name -> category map for a family.
func (r *ShoppingRepository) ListItemCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.ItemCategory, error) {
	rows, err := sqlc.New(r.db).ListItemCategories(ctx, familyID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.ItemCategory, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.ItemCategory{
			Name: row.Name, CategoryID: row.CategoryID,
		})
	}
	return result, nil
}

// SetItemCategory assigns categoryID to name; uuid.Nil removes the mapping.
func (r *ShoppingRepository) SetItemCategory(
	ctx context.Context,
	familyID uuid.UUID,
	name string,
	categoryID uuid.UUID,
) error {
	q := sqlc.New(r.db)
	if categoryID == uuid.Nil {
		return q.DeleteItemCategory(ctx, sqlc.DeleteItemCategoryParams{
			FamilyID: familyID, Btrim: name,
		})
	}

	done, err := q.SetItemCategory(ctx, sqlc.SetItemCategoryParams{
		FamilyID: familyID, Name: name, CategoryID: categoryID,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetItemExcluded removes a name and its aliases from the export (flagging
// matching meal-plan entries and deleting matching custom items) or restores
// them (clearing the flag only). Recipe ingredients are never touched.
func (r *ShoppingRepository) SetItemExcluded(
	ctx context.Context,
	people []string,
	name string,
	excluded bool,
) error {
	q := sqlc.New(r.db)
	err := q.SetItemExcludedMeals(ctx, sqlc.SetItemExcludedMealsParams{
		People: people, Name: name, Excluded: excluded,
	})
	if err != nil {
		return err
	}

	if !excluded {
		return nil
	}

	return q.DeleteCustomItemsWithAliases(
		ctx, sqlc.DeleteCustomItemsWithAliasesParams{
			People: people, Name: name,
		},
	)
}
