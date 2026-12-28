package services

import (
	"time"

	"tools.xdoubleu.com/platform/api/auth"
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
	families familyStore,
) *Services {
	return &Services{
		Auth:   authService,
		Movies: NewMovieService(movies, families, tmdbClient, time.Now),
	}
}
