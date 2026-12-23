package services

import (
	"time"

	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/family"
)

type Services struct {
	Auth   auth.Service
	Movies *MovieService
}

// New wires the services; tmdbClient is nil when no API key is configured.
func New(
	movies moviesStore,
	authService auth.Service,
	tmdbClient Catalog,
	familyRepo *family.Repository,
) *Services {
	return &Services{
		Auth:   authService,
		Movies: NewMovieService(movies, familyRepo, tmdbClient, time.Now),
	}
}
