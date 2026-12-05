package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/shoppinglist/internal/repositories"
	"tools.xdoubleu.com/internal/platform/auth"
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
	CheckPlanAccess(ctx context.Context, planID uuid.UUID, familyID uuid.UUID) error
	GetCustomItems(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]repositories.ShoppingItem, error)
	AddCustomItem(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.NullUUID,
		name, unit string,
		amount float64,
	) (repositories.ShoppingItem, error)
	UpdateCustomItem(
		ctx context.Context,
		familyID uuid.UUID,
		itemID uuid.UUID,
		name, unit string,
		amount float64,
	) (repositories.ShoppingItem, error)
	DeleteCustomItem(ctx context.Context, familyID uuid.UUID, itemID uuid.UUID) error
	GetMealPlanExportItems(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
		excludedGroups []string,
	) ([]repositories.ShoppingItem, error)
	GetPlanIngredientGroups(
		ctx context.Context,
		planID uuid.UUID,
		start, end time.Time,
		pastSlots []string,
	) ([]repositories.PlanIngredientGroup, error)

	ListCategories(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]repositories.Category, error)
	CreateCategory(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.NullUUID,
		name string,
	) (repositories.Category, error)
	RenameCategory(
		ctx context.Context,
		familyID uuid.UUID,
		id uuid.UUID,
		name string,
	) (repositories.Category, error)
	DeleteCategory(ctx context.Context, familyID uuid.UUID, id uuid.UUID) error

	ListStores(ctx context.Context, userID string) ([]repositories.Store, error)
	CreateStore(
		ctx context.Context,
		userID string,
		id uuid.NullUUID,
		name string,
	) (repositories.Store, error)
	RenameStore(
		ctx context.Context,
		userID string,
		id uuid.UUID,
		name string,
	) (repositories.Store, error)
	DeleteStore(ctx context.Context, userID string, id uuid.UUID) error
	GetStoreCategories(
		ctx context.Context,
		userID string,
		storeID uuid.UUID,
	) ([]repositories.Category, error)
	SetStoreCategories(
		ctx context.Context,
		userID string,
		familyID uuid.UUID,
		storeID uuid.UUID,
		categoryIDs []uuid.UUID,
	) error

	ListItemNames(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]repositories.ItemName, error)
	ListItemCategories(
		ctx context.Context,
		familyID uuid.UUID,
	) ([]repositories.ItemCategory, error)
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
	) ([]repositories.IngredientUnit, error)
}

// ErrSelfAlias is returned when an item would be merged into itself.
var ErrSelfAlias = repositories.ErrSelfAlias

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
) ([]repositories.ShoppingItem, error) {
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
) (repositories.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return repositories.ShoppingItem{}, err
	}
	return s.repo.AddCustomItem(ctx, familyID, id, name, unit, amount)
}

func (s *ShoppingService) UpdateItem(
	ctx context.Context,
	userID string,
	itemID uuid.UUID,
	name, unit string,
	amount float64,
) (repositories.ShoppingItem, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return repositories.ShoppingItem{}, err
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
) ([]repositories.ShoppingItem, error) {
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
) ([]repositories.PlanIngredientGroup, error) {
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	if err = s.repo.CheckPlanAccess(ctx, planID, familyID); err != nil {
		return nil, err
	}
	return s.repo.GetPlanIngredientGroups(ctx, planID, start, end, pastSlots)
}
