// Package postgres stores todos in the "todos" schema.
package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

type Repository struct {
	db postgres.DB
}

func New(db postgres.DB) *Repository {
	return &Repository{db: db}
}
