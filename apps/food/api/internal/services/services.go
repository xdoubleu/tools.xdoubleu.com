// Package services holds food's use cases: the recipe book, meal planning, the
// shopping list and its store layout.
package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/platform/api/auth"
)

type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type Services struct {
	Auth     auth.Service
	Recipes  *RecipeService
	Videos   *VideoService
	Plans    *PlanService
	Shopping *ShoppingService
}

func New(
	authService auth.Service,
	family familyStore,
	recipes recipesStore,
	videos VideoFetcher,
	plans plansStore,
	shopping shoppingRepo,
) *Services {
	return &Services{
		Auth:     authService,
		Recipes:  &RecipeService{repo: recipes, family: family},
		Videos:   NewVideoService(videos),
		Plans:    &PlanService{repo: plans, family: family},
		Shopping: NewShoppingService(shopping, family),
	}
}
