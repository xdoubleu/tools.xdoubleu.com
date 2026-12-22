package services

import (
	"log/slog"

	"tools.xdoubleu.com/apps/mealplans/internal/repositories"
	"tools.xdoubleu.com/internal/platform/auth"
)

type Services struct {
	Auth  auth.Service
	Plans *PlanService
}

func New(
	_ *slog.Logger,
	repos *repositories.Repositories,
	authService auth.Service,
	family familyStore,
) *Services {
	return &Services{
		Auth: authService,
		Plans: &PlanService{
			plans:  repos.Plans,
			meals:  repos.Plans,
			family: family,
		},
	}
}
