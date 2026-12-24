// Package repositories is the trains app's DB access layer.
package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

type Repositories struct {
	SavedCommutes *SavedCommutesRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		SavedCommutes: &SavedCommutesRepository{db: db},
	}
}
