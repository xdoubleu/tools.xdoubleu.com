// Package services holds food's use cases: the recipe book, meal planning, the
// shopping list and its store layout.
package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/platform/api/auth"
)

type familyStore interface {
	// People returns userID and everyone who is in a family with them now, userID
	// first. What one of them owns, all of them may use and change.
	People(ctx context.Context, userID string) ([]string, error)
	// EnsureFamily is only for the categories and stores of the old pages.
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type Services struct {
	Auth     auth.Service
	Recipes  *RecipeService
	Videos   *VideoService
	Plans    *PlanService
	Shopping *ShoppingService
	Calendar *CalendarKeys
}

func New(
	authService auth.Service,
	family familyStore,
	recipes recipesStore,
	videos VideoFetcher,
	plans plansStore,
	shopping shoppingRepo,
	calendar CalendarOAuth,
) *Services {
	planService := &PlanService{repo: plans, family: family}
	return &Services{
		Auth:     authService,
		Recipes:  &RecipeService{repo: recipes, family: family},
		Videos:   NewVideoService(videos),
		Plans:    planService,
		Shopping: NewShoppingService(shopping, family),
		Calendar: NewCalendarKeys(planService, calendar),
	}
}
