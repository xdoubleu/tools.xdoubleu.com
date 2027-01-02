package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/postgrestest"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

var errNotFound = database.ErrResourceNotFound

// fakeFamilyStore puts everyone in one family.
type fakeFamilyStore struct {
	familyID uuid.UUID
	people   []string
	err      error
}

func (f *fakeFamilyStore) EnsureFamily(
	_ context.Context, _ string,
) (uuid.UUID, error) {
	if f.err != nil {
		return uuid.Nil, f.err
	}
	return f.familyID, nil
}

func (f *fakeFamilyStore) People(_ context.Context, _ string) ([]string, error) {
	return f.people, f.err
}

func newFamilyStore() *fakeFamilyStore {
	return &fakeFamilyStore{
		familyID: uuid.New(), people: []string{"user1", "partner"}, err: nil,
	}
}

func baseMock() *postgrestest.ShoppingRepoMock {
	return &postgrestest.ShoppingRepoMock{
		CheckPlanAccessFn:         nil,
		GetCustomItemsFn:          nil,
		AddCustomItemFn:           nil,
		UpdateCustomItemFn:        nil,
		DeleteCustomItemFn:        nil,
		GetMealPlanExportItemsFn:  nil,
		GetPlanIngredientGroupsFn: nil,
		ListCategoriesFn:          nil,
		CreateCategoryFn:          nil,
		RenameCategoryFn:          nil,
		DeleteCategoryFn:          nil,
		ListStoresFn:              nil,
		CreateStoreFn:             nil,
		RenameStoreFn:             nil,
		DeleteStoreFn:             nil,
		GetStoreCategoriesFn:      nil,
		SetStoreCategoriesFn:      nil,
		ListItemNamesFn:           nil,
		ListItemCategoriesFn:      nil,
		SetItemCategoryFn:         nil,
		SetItemExcludedFn:         nil,
		SetItemAliasFn:            nil,
		DeleteItemAliasFn:         nil,
		ListIngredientUnitsFn:     nil,
	}
}

func accessGrantedMock() *postgrestest.ShoppingRepoMock {
	m := baseMock()
	m.CheckPlanAccessFn = func(_ context.Context, _ uuid.UUID, _ []string) error {
		return nil
	}
	return m
}

func accessDeniedMock() *postgrestest.ShoppingRepoMock {
	m := baseMock()
	m.CheckPlanAccessFn = func(_ context.Context, _ uuid.UUID, _ []string) error {
		return errNotFound
	}
	return m
}

func TestGetCustomList_ReturnsItems(t *testing.T) {
	want := []domain.ShoppingItem{
		{ID: "id-1", Name: "milk", Unit: "L", Amount: 1, RecipeName: "", GroupName: ""},
		{ID: "id-2", Name: "eggs", Unit: "", Amount: 6, RecipeName: "", GroupName: ""},
	}
	family := newFamilyStore()
	m := baseMock()
	m.GetCustomItemsFn = func(
		_ context.Context, people []string,
	) ([]domain.ShoppingItem, error) {
		assert.Equal(t, family.people, people)
		return want, nil
	}

	svc := services.NewShoppingService(m, family)
	got, err := svc.GetCustomList(context.Background(), "user1")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestGetCustomList_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := baseMock()
	m.GetCustomItemsFn = func(
		_ context.Context, _ []string,
	) ([]domain.ShoppingItem, error) {
		return nil, repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	_, err := svc.GetCustomList(context.Background(), "user1")
	assert.ErrorIs(t, err, repoErr)
}

func TestAddItem_Success(t *testing.T) {
	want := domain.ShoppingItem{
		ID:         uuid.NewString(),
		Name:       "milk",
		Unit:       "L",
		Amount:     1,
		RecipeName: "",
		GroupName:  "",
	}
	family := newFamilyStore()
	m := baseMock()
	clientID := uuid.New()
	m.AddCustomItemFn = func(
		_ context.Context,
		people []string,
		id uuid.NullUUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error) {
		assert.Equal(t, family.people, people)
		assert.Equal(t, uuid.NullUUID{UUID: clientID, Valid: true}, id)
		assert.Equal(t, "milk", name)
		assert.Equal(t, "L", unit)
		assert.InDelta(t, 1.0, amount, 1e-9)
		return want, nil
	}

	svc := services.NewShoppingService(m, family)
	got, err := svc.AddItem(
		context.Background(),
		"user1",
		uuid.NullUUID{UUID: clientID, Valid: true},
		"milk",
		"L",
		1,
	)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestAddItem_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := baseMock()
	m.AddCustomItemFn = func(
		_ context.Context, _ []string, _ uuid.NullUUID, _, _ string, _ float64,
	) (domain.ShoppingItem, error) {
		return domain.ShoppingItem{}, repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	_, err := svc.AddItem(
		context.Background(),
		"user1",
		uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		"milk",
		"L",
		1,
	)
	assert.ErrorIs(t, err, repoErr)
}

func TestUpdateItem_Success(t *testing.T) {
	itemID := uuid.New()
	want := domain.ShoppingItem{
		ID:         itemID.String(),
		Name:       "oat milk",
		Unit:       "L",
		Amount:     2,
		RecipeName: "",
		GroupName:  "",
	}
	family := newFamilyStore()
	m := baseMock()
	m.UpdateCustomItemFn = func(
		_ context.Context,
		people []string,
		iID uuid.UUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error) {
		assert.Equal(t, family.people, people)
		assert.Equal(t, itemID, iID)
		assert.Equal(t, "oat milk", name)
		assert.Equal(t, "L", unit)
		assert.InDelta(t, 2.0, amount, 1e-9)
		return want, nil
	}

	svc := services.NewShoppingService(m, family)
	got, err := svc.UpdateItem(
		context.Background(),
		"user1",
		itemID,
		"oat milk",
		"L",
		2,
	)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestUpdateItem_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := baseMock()
	m.UpdateCustomItemFn = func(
		_ context.Context, _ []string, _ uuid.UUID, _, _ string, _ float64,
	) (domain.ShoppingItem, error) {
		return domain.ShoppingItem{}, repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	_, err := svc.UpdateItem(context.Background(), "user1", uuid.New(), "milk", "L", 1)
	assert.ErrorIs(t, err, repoErr)
}

func TestDeleteItem_Success(t *testing.T) {
	itemID := uuid.New()
	family := newFamilyStore()
	m := baseMock()
	m.DeleteCustomItemFn = func(
		_ context.Context, people []string, iID uuid.UUID,
	) error {
		assert.Equal(t, family.people, people)
		assert.Equal(t, itemID, iID)
		return nil
	}

	svc := services.NewShoppingService(m, family)
	err := svc.DeleteItem(context.Background(), "user1", itemID)
	assert.NoError(t, err)
}

func TestDeleteItem_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := baseMock()
	m.DeleteCustomItemFn = func(_ context.Context, _ []string, _ uuid.UUID) error {
		return repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	err := svc.DeleteItem(context.Background(), "user1", uuid.New())
	assert.ErrorIs(t, err, repoErr)
}

func TestSetItemExcluded_PassesThrough(t *testing.T) {
	family := newFamilyStore()
	m := baseMock()
	m.SetItemExcludedFn = func(
		_ context.Context, people []string, name string, excluded bool,
	) error {
		assert.Equal(t, family.people, people)
		assert.Equal(t, "olive oil", name)
		assert.True(t, excluded)
		return nil
	}

	svc := services.NewShoppingService(m, family)
	err := svc.SetItemExcluded(context.Background(), "user1", "olive oil", true)
	assert.NoError(t, err)
}

func TestSetItemExcluded_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := baseMock()
	m.SetItemExcludedFn = func(_ context.Context, _ []string, _ string, _ bool) error {
		return repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	err := svc.SetItemExcluded(context.Background(), "user1", "olive oil", false)
	assert.ErrorIs(t, err, repoErr)
}

func TestGetMealPlanExportItems_AccessDenied(t *testing.T) {
	svc := services.NewShoppingService(accessDeniedMock(), newFamilyStore())
	start := time.Now().UTC()
	_, err := svc.GetMealPlanExportItems(
		context.Background(),
		uuid.New(),
		"user1",
		start,
		start.AddDate(0, 0, 6),
		[]string{},
		[]string{},
	)
	assert.ErrorIs(t, err, errNotFound)
}

func TestGetMealPlanExportItems_Success(t *testing.T) {
	planID := uuid.New()
	start := time.Now().UTC()
	end := start.AddDate(0, 0, 6)
	pastSlots := []string{"breakfast"}
	planItems := []domain.ShoppingItem{
		{
			ID:         "",
			Name:       "flour",
			Unit:       "g",
			Amount:     200,
			RecipeName: "Bread",
			GroupName:  "dry",
		},
	}
	m := accessGrantedMock()
	m.GetMealPlanExportItemsFn = func(
		_ context.Context, pID uuid.UUID, people []string, s, e time.Time, ps, _ []string,
	) ([]domain.ShoppingItem, error) {
		assert.Equal(t, planID, pID)
		assert.Equal(t, []string{"user1", "partner"}, people)
		assert.Equal(t, start, s)
		assert.Equal(t, end, e)
		assert.Equal(t, pastSlots, ps)
		return planItems, nil
	}
	// Custom items must not be fetched here (see GetMealPlanExportItems).
	m.GetCustomItemsFn = func(
		_ context.Context, _ []string,
	) ([]domain.ShoppingItem, error) {
		t.Fatal("GetCustomItems must not be called from GetMealPlanExportItems")
		return nil, nil
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	got, err := svc.GetMealPlanExportItems(
		context.Background(),
		planID,
		"user1",
		start,
		end,
		pastSlots,
		[]string{},
	)
	require.NoError(t, err)
	assert.Equal(t, planItems, got)
}

func TestGetMealPlanExportItems_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	m := accessGrantedMock()
	m.GetMealPlanExportItemsFn = func(
		_ context.Context, _ uuid.UUID, _ []string, _, _ time.Time, _, _ []string,
	) ([]domain.ShoppingItem, error) {
		return nil, repoErr
	}

	svc := services.NewShoppingService(m, newFamilyStore())
	start := time.Now().UTC()
	_, err := svc.GetMealPlanExportItems(
		context.Background(),
		uuid.New(),
		"user1",
		start,
		start.AddDate(0, 0, 6),
		[]string{},
		[]string{},
	)
	assert.ErrorIs(t, err, repoErr)
}

// A family-resolution failure must propagate without touching the repo.
func TestFamilyResolutionErrors_PropagateWithoutTouchingRepo(t *testing.T) {
	familyErr := errors.New("family error")
	family := &fakeFamilyStore{familyID: uuid.Nil, people: nil, err: familyErr}
	m := baseMock()
	svc := services.NewShoppingService(m, family)
	ctx := context.Background()

	_, err := svc.GetCustomList(ctx, "user1")
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.AddItem(
		ctx,
		"user1",
		uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		"milk",
		"L",
		1,
	)
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.UpdateItem(ctx, "user1", uuid.New(), "milk", "L", 1)
	assert.ErrorIs(t, err, familyErr)

	err = svc.DeleteItem(ctx, "user1", uuid.New())
	assert.ErrorIs(t, err, familyErr)

	start := time.Now().UTC()
	_, err = svc.GetMealPlanExportItems(
		ctx, uuid.New(), "user1", start, start.AddDate(0, 0, 6), []string{}, []string{},
	)
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.GetPlanIngredientGroups(
		ctx, uuid.New(), "user1", start, start.AddDate(0, 0, 6), []string{},
	)
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.ListCategories(ctx, "user1")
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.CreateCategory(
		ctx,
		"user1",
		uuid.NullUUID{UUID: uuid.Nil, Valid: false},
		"Produce",
	)
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.RenameCategory(ctx, "user1", uuid.New(), "Produce")
	assert.ErrorIs(t, err, familyErr)

	err = svc.DeleteCategory(ctx, "user1", uuid.New())
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.ListItemNames(ctx, "user1")
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.ListItemCategories(ctx, "user1")
	assert.ErrorIs(t, err, familyErr)

	err = svc.SetItemCategory(ctx, "user1", "milk", uuid.New())
	assert.ErrorIs(t, err, familyErr)

	err = svc.SetItemExcluded(ctx, "user1", "milk", true)
	assert.ErrorIs(t, err, familyErr)

	err = svc.SetItemAlias(ctx, "user1", "rode ui", "ui")
	assert.ErrorIs(t, err, familyErr)

	_, err = svc.ListIngredientUnits(ctx, "user1")
	assert.ErrorIs(t, err, familyErr)

	err = svc.SetStoreCategories(ctx, "user1", uuid.New(), []uuid.UUID{})
	assert.ErrorIs(t, err, familyErr)
}

func TestSetItemAlias_NormalizesNames(t *testing.T) {
	store := newFamilyStore()
	repo := baseMock()
	var gotAlias, gotCanonical string
	repo.SetItemAliasFn = func(
		_ context.Context, people []string, alias, canonical string,
	) error {
		assert.Equal(t, store.people, people)
		gotAlias, gotCanonical = alias, canonical
		return nil
	}
	svc := services.NewShoppingService(repo, store)

	require.NoError(t, svc.SetItemAlias(t.Context(), "user1", " Rode Ui ", "UI"))
	assert.Equal(t, "rode ui", gotAlias)
	assert.Equal(t, "ui", gotCanonical)
}

func TestSetItemAlias_EmptyCanonicalDeletes(t *testing.T) {
	repo := baseMock()
	var deleted string
	repo.DeleteItemAliasFn = func(_ context.Context, _ []string, alias string) error {
		deleted = alias
		return nil
	}
	svc := services.NewShoppingService(repo, newFamilyStore())

	require.NoError(t, svc.SetItemAlias(t.Context(), "user1", "Rode Ui", "  "))
	assert.Equal(t, "rode ui", deleted)
}

func TestSetItemAlias_RejectsSelfMerge(t *testing.T) {
	svc := services.NewShoppingService(baseMock(), newFamilyStore())

	err := svc.SetItemAlias(t.Context(), "user1", "Ui", " ui")
	assert.ErrorIs(t, err, domain.ErrSelfAlias)
}
