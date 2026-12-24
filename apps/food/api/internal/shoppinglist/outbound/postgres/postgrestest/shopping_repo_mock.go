package postgrestest

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/domain"
)

type ShoppingRepoMock struct {
	CheckPlanAccessFn func(
		ctx context.Context,
		planID uuid.UUID,
		familyID uuid.UUID,
	) error
	GetCustomItemsFn func(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.ShoppingItem, error)
	AddCustomItemFn func(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.NullUUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error)
	UpdateCustomItemFn func(
		ctx context.Context,
		familyID uuid.UUID,
		itemID uuid.UUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error)
	DeleteCustomItemFn func(
		ctx context.Context, familyID uuid.UUID, itemID uuid.UUID,
	) error
	GetMealPlanExportItemsFn func(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
		excludedGroups []string,
	) ([]domain.ShoppingItem, error)
	GetPlanIngredientGroupsFn func(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
	) ([]domain.PlanIngredientGroup, error)
	ListCategoriesFn func(
		ctx context.Context, familyID uuid.UUID,
	) ([]domain.Category, error)
	CreateCategoryFn func(
		ctx context.Context, familyID uuid.UUID, id uuid.NullUUID, name string,
	) (domain.Category, error)
	RenameCategoryFn func(
		ctx context.Context, familyID uuid.UUID, id uuid.UUID, name string,
	) (domain.Category, error)
	DeleteCategoryFn func(ctx context.Context, familyID uuid.UUID, id uuid.UUID) error
	ListStoresFn     func(
		ctx context.Context, userID string,
	) ([]domain.Store, error)
	CreateStoreFn func(
		ctx context.Context, userID string, id uuid.NullUUID, name string,
	) (domain.Store, error)
	RenameStoreFn func(
		ctx context.Context, userID string, id uuid.UUID, name string,
	) (domain.Store, error)
	DeleteStoreFn        func(ctx context.Context, userID string, id uuid.UUID) error
	GetStoreCategoriesFn func(
		ctx context.Context, userID string, storeID uuid.UUID,
	) ([]domain.Category, error)
	SetStoreCategoriesFn func(
		ctx context.Context,
		userID string,
		familyID uuid.UUID,
		storeID uuid.UUID,
		categoryIDs []uuid.UUID,
	) error
	ListItemNamesFn func(
		ctx context.Context, familyID uuid.UUID,
	) ([]domain.ItemName, error)
	ListItemCategoriesFn func(
		ctx context.Context, familyID uuid.UUID,
	) ([]domain.ItemCategory, error)
	SetItemCategoryFn func(
		ctx context.Context, familyID uuid.UUID, name string, categoryID uuid.UUID,
	) error
	SetItemExcludedFn func(
		ctx context.Context, familyID uuid.UUID, name string, excluded bool,
	) error
	SetItemAliasFn func(
		ctx context.Context, familyID uuid.UUID, alias, canonical string,
	) error
	DeleteItemAliasFn func(
		ctx context.Context, familyID uuid.UUID, alias string,
	) error
	ListIngredientUnitsFn func(
		ctx context.Context, familyID uuid.UUID,
	) ([]domain.IngredientUnit, error)
}

func (m *ShoppingRepoMock) CheckPlanAccess(
	ctx context.Context,
	planID uuid.UUID,
	familyID uuid.UUID,
) error {
	return m.CheckPlanAccessFn(ctx, planID, familyID)
}

func (m *ShoppingRepoMock) GetCustomItems(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.ShoppingItem, error) {
	return m.GetCustomItemsFn(ctx, familyID)
}

func (m *ShoppingRepoMock) AddCustomItem(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.NullUUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	return m.AddCustomItemFn(ctx, familyID, id, name, unit, amount)
}

func (m *ShoppingRepoMock) UpdateCustomItem(
	ctx context.Context,
	familyID uuid.UUID,
	itemID uuid.UUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	return m.UpdateCustomItemFn(ctx, familyID, itemID, name, unit, amount)
}

func (m *ShoppingRepoMock) DeleteCustomItem(
	ctx context.Context,
	familyID uuid.UUID,
	itemID uuid.UUID,
) error {
	return m.DeleteCustomItemFn(ctx, familyID, itemID)
}

func (m *ShoppingRepoMock) GetMealPlanExportItems(
	ctx context.Context,
	planID uuid.UUID,
	start, end time.Time,
	pastSlots []string,
	excludedGroups []string,
) ([]domain.ShoppingItem, error) {
	return m.GetMealPlanExportItemsFn(
		ctx,
		planID,
		start,
		end,
		pastSlots,
		excludedGroups,
	)
}

func (m *ShoppingRepoMock) GetPlanIngredientGroups(
	ctx context.Context,
	planID uuid.UUID,
	start, end time.Time,
	pastSlots []string,
) ([]domain.PlanIngredientGroup, error) {
	return m.GetPlanIngredientGroupsFn(ctx, planID, start, end, pastSlots)
}

func (m *ShoppingRepoMock) ListCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.Category, error) {
	return m.ListCategoriesFn(ctx, familyID)
}

func (m *ShoppingRepoMock) CreateCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.NullUUID,
	name string,
) (domain.Category, error) {
	return m.CreateCategoryFn(ctx, familyID, id, name)
}

func (m *ShoppingRepoMock) RenameCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
	name string,
) (domain.Category, error) {
	return m.RenameCategoryFn(ctx, familyID, id, name)
}

func (m *ShoppingRepoMock) DeleteCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
) error {
	return m.DeleteCategoryFn(ctx, familyID, id)
}

func (m *ShoppingRepoMock) ListStores(
	ctx context.Context,
	userID string,
) ([]domain.Store, error) {
	return m.ListStoresFn(ctx, userID)
}

func (m *ShoppingRepoMock) CreateStore(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name string,
) (domain.Store, error) {
	return m.CreateStoreFn(ctx, userID, id, name)
}

func (m *ShoppingRepoMock) RenameStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
	name string,
) (domain.Store, error) {
	return m.RenameStoreFn(ctx, userID, id, name)
}

func (m *ShoppingRepoMock) DeleteStore(
	ctx context.Context,
	userID string,
	id uuid.UUID,
) error {
	return m.DeleteStoreFn(ctx, userID, id)
}

func (m *ShoppingRepoMock) GetStoreCategories(
	ctx context.Context,
	userID string,
	storeID uuid.UUID,
) ([]domain.Category, error) {
	return m.GetStoreCategoriesFn(ctx, userID, storeID)
}

func (m *ShoppingRepoMock) SetStoreCategories(
	ctx context.Context,
	userID string,
	familyID uuid.UUID,
	storeID uuid.UUID,
	categoryIDs []uuid.UUID,
) error {
	return m.SetStoreCategoriesFn(ctx, userID, familyID, storeID, categoryIDs)
}

func (m *ShoppingRepoMock) ListItemNames(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.ItemName, error) {
	return m.ListItemNamesFn(ctx, familyID)
}

func (m *ShoppingRepoMock) ListItemCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.ItemCategory, error) {
	return m.ListItemCategoriesFn(ctx, familyID)
}

func (m *ShoppingRepoMock) SetItemCategory(
	ctx context.Context,
	familyID uuid.UUID,
	name string,
	categoryID uuid.UUID,
) error {
	return m.SetItemCategoryFn(ctx, familyID, name, categoryID)
}

func (m *ShoppingRepoMock) SetItemExcluded(
	ctx context.Context,
	familyID uuid.UUID,
	name string,
	excluded bool,
) error {
	return m.SetItemExcludedFn(ctx, familyID, name, excluded)
}

func (m *ShoppingRepoMock) SetItemAlias(
	ctx context.Context,
	familyID uuid.UUID,
	alias, canonical string,
) error {
	return m.SetItemAliasFn(ctx, familyID, alias, canonical)
}

func (m *ShoppingRepoMock) DeleteItemAlias(
	ctx context.Context,
	familyID uuid.UUID,
	alias string,
) error {
	return m.DeleteItemAliasFn(ctx, familyID, alias)
}

func (m *ShoppingRepoMock) ListIngredientUnits(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.IngredientUnit, error) {
	return m.ListIngredientUnitsFn(ctx, familyID)
}
