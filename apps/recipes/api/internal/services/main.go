package services

import (
	"log/slog"

	"tools.xdoubleu.com/internal/platform/auth"
)

type Services struct {
	Auth    auth.Service
	Recipes *RecipeService
	Videos  *VideoService
}

func New(
	_ *slog.Logger,
	recipes recipesStore,
	authService auth.Service,
	family familyStore,
	videos VideoFetcher,
) *Services {
	return &Services{
		Auth:    authService,
		Recipes: &RecipeService{repo: recipes, family: family},
		Videos:  NewVideoService(videos),
	}
}
