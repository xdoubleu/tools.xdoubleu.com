// Package postgres stores alerts in the "alerts" schema.
package postgres

import (
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// Repository is the bridge's storage.
type Repository struct {
	db postgres.DB
}

// New returns the repository on db.
func New(db postgres.DB) *Repository {
	return &Repository{db: db}
}
