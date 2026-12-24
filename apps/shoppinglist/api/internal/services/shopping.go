package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/shoppinglist/api/internal/domain"
	"tools.xdoubleu.com/platform/api/auth"
)

const (
	// shoppingListDays is how far ahead the shopping list aggregates. Two
	// rolling weeks cover the planned week and the one after it, so meals a
	// user has already scheduled for next week are included.
	shoppingListDays = 14

	// Slot end hours in the owner's timezone — match the iCal DTEND times in
	// mealplans/ical.go.
	slotBreakfastEnd = 9
	slotNoonEnd      = 13
	slotEveningEnd   = 20

	slotBreakfast = "breakfast"
	slotNoon      = "noon"
	slotEvening   = "evening"
)

// ownerLocation is the timezone the day and slot boundaries are read in.
// cmd/api's other apps use this same owner-local timezone.
//
//nolint:gochecknoglobals // fixed timezone
var ownerLocation = mustLoadLocation("Europe/Brussels")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// ExportWindow returns the export window's day start, end, and today's
// already-passed slots. The window spans two weeks; when a slot has passed,
// the end extends a day so that slot's next occurrence is included. Boundaries
// follow the owner's local day, so the window rolls over at local midnight.
func ExportWindow(now time.Time) (time.Time, time.Time, []string) {
	local := now.In(ownerLocation)
	// A date-only UTC value keeps the comparison against mealplans.plan_meals'
	// DATE column independent of the server's timezone.
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	var pastSlots []string
	if local.Hour() >= slotBreakfastEnd {
		pastSlots = append(pastSlots, slotBreakfast)
	}
	if local.Hour() >= slotNoonEnd {
		pastSlots = append(pastSlots, slotNoon)
	}
	if local.Hour() >= slotEveningEnd {
		pastSlots = append(pastSlots, slotEvening)
	}

	endOffset := shoppingListDays - 1
	if len(pastSlots) > 0 {
		endOffset = shoppingListDays
	}
	end := start.AddDate(0, 0, endOffset)

	return start, end, pastSlots
}

// familyStore resolves a user's family, creating a family-of-one on demand.
type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type shoppingRepo interface {
	customItems
	categoryStore
	storeLayouts
	itemPreferences
}

// customItems keeps a plan's shopping items.
type customItems interface {
	CheckPlanAccess(ctx context.Context, planID uuid.UUID, familyID uuid.UUID) error
	GetCustomItems(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.ShoppingItem, error)
	AddCustomItem(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.NullUUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error)
	UpdateCustomItem(
		ctx context.Context,
		familyID uuid.UUID,
		itemID uuid.UUID,
		name, unit string,
		amount float64,
	) (domain.ShoppingItem, error)
	DeleteCustomItem(ctx context.Context, familyID uuid.UUID, itemID uuid.UUID) error
	GetMealPlanExportItems(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
		excludedGroups []string,
	) ([]domain.ShoppingItem, error)
	GetPlanIngredientGroups(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
	) ([]domain.PlanIngredientGroup, error)
}

// categoryStore keeps item categories.
type categoryStore interface {
	ListCategories(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.Category, error)
	CreateCategory(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.NullUUID,
		name string,
	) (domain.Category, error)
	RenameCategory(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.UUID,
		name string,
	) (domain.Category, error)
	DeleteCategory(ctx context.Context, familyID uuid.UUID, id uuid.UUID) error
}

// storeLayouts keeps stores and their category order.
type storeLayouts interface {
	ListStores(ctx context.Context, userID string) ([]domain.Store, error)
	CreateStore(
		ctx context.Context,
		userID string,
		id uuid.NullUUID,
		name string,
	) (domain.Store, error)
	RenameStore(
		ctx context.Context,
		userID string,
		id uuid.UUID,
		name string,
	) (domain.Store, error)
	DeleteStore(ctx context.Context, userID string, id uuid.UUID) error
	GetStoreCategories(
		ctx context.Context,
		userID string,
		storeID uuid.UUID,
	) ([]domain.Category, error)
	SetStoreCategories(
		ctx context.Context,
		userID string,
		familyID uuid.UUID,
		storeID uuid.UUID,
		categoryIDs []uuid.UUID,
	) error
}

// itemPreferences keeps what a user set per item name.
type itemPreferences interface {
	ListItemNames(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.ItemName, error)
	ListItemCategories(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.ItemCategory, error)
	SetItemCategory(
		ctx context.Context,
		familyID uuid.UUID,
		name string,
		categoryID uuid.UUID,
	) error
	SetItemExcluded(
		ctx context.Context,
		familyID uuid.UUID,
		name string,
		excluded bool,
	) error
	SetItemAlias(ctx context.Context, familyID uuid.UUID, alias, canonical string) error
	DeleteItemAlias(ctx context.Context, familyID uuid.UUID, alias string) error
	ListIngredientUnits(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]domain.IngredientUnit, error)
}

// ErrSelfAlias is returned when an item would be merged into itself.
var ErrSelfAlias = domain.ErrSelfAlias

type Services struct {
	Auth     auth.Service
	Shopping *ShoppingService
}

func New(
	repo shoppingRepo,
	authService auth.Service,
	family familyStore,
) *Services {
	return &Services{
		Auth:     authService,
		Shopping: &ShoppingService{repo: repo, family: family},
	}
}

type ShoppingService struct {
	repo   shoppingRepo
	family familyStore
}

// NewShoppingService constructs a ShoppingService.
func NewShoppingService(repo shoppingRepo, family familyStore) *ShoppingService {
	return &ShoppingService{repo: repo, family: family}
}

func (s *ShoppingService) GetCustomList(
	ctx context.Context,
	userID string,
) ([]domain.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.repo.GetCustomItems(ctx, familyID)
}

// AddItem adds a custom item; a valid id makes repeats idempotent.
func (s *ShoppingService) AddItem(
	ctx context.Context,
	userID string,
	id uuid.NullUUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return domain.ShoppingItem{}, err
	}
	return s.repo.AddCustomItem(ctx, familyID, id, name, unit, amount)
}

func (s *ShoppingService) UpdateItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return domain.ShoppingItem{}, err
	}
	return s.repo.UpdateCustomItem(ctx, familyID, itemID, name, unit, amount)
}

func (s *ShoppingService) DeleteItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
) error {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	return s.repo.DeleteCustomItem(ctx, familyID, itemID)
}

// GetMealPlanExportItems returns the plan's aggregated ingredients only. The
// frontend fetches custom items separately; including them here would
// duplicate them once per plan.
func (s *ShoppingService) GetMealPlanExportItems(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	start, end time.Time,
	pastSlots []string,
	excludedGroups []string,
) ([]domain.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err = s.repo.CheckPlanAccess(ctx, planID, familyID); err != nil {
		return nil, err
	}
	return s.repo.GetMealPlanExportItems(
		ctx, planID, start, end, pastSlots, excludedGroups,
	)
}

func (s *ShoppingService) GetPlanIngredientGroups(
	ctx context.Context,
	planID uuid.UUID,
	userID string,
	start, end time.Time,
	pastSlots []string,
) ([]domain.PlanIngredientGroup, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err = s.repo.CheckPlanAccess(ctx, planID, familyID); err != nil {
		return nil, err
	}
	return s.repo.GetPlanIngredientGroups(ctx, planID, start, end, pastSlots)
}
