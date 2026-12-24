package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

type Repositories struct {
	Plans *PlansRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		Plans: &PlansRepository{db: db},
	}
}
