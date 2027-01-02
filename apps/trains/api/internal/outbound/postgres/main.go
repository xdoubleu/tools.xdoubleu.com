// Package repositories is the trains app's DB access layer.
package postgres

import "tools.xdoubleu.com/common/api/kit/database/postgres"

type Repositories struct {
	SavedCommutes *SavedCommutesRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		SavedCommutes: &SavedCommutesRepository{db: db},
	}
}
