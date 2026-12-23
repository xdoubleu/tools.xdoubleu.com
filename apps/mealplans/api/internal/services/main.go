package services

import (
	"log/slog"

	"tools.xdoubleu.com/internal/platform/auth"
)

type Services struct {
	Auth  auth.Service
	Plans *PlanService
}

func New(
	_ *slog.Logger,
	plans plansStore,
	authService auth.Service,
	family familyStore,
) *Services {
	return &Services{
		Auth:  authService,
		Plans: &PlanService{repo: plans, family: family},
	}
}
