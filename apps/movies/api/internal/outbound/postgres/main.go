package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

type Repositories struct {
	Movies *MoviesRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		Movies: &MoviesRepository{db: db},
	}
}
