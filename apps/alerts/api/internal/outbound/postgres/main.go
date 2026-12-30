// Package postgres stores alerts in the "alerts" schema.
package postgres

import (
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// Repository is the bridge's storage.
type Repository struct {
	db     postgres.DB
	sealer *crypto.Sealer
}

// New returns the repository on db, sealing secrets with sealer.
func New(db postgres.DB, sealer *crypto.Sealer) *Repository {
	return &Repository{db: db, sealer: sealer}
}
