// Package postgres stores food's recipes, meal plans and shopping list.
package postgres

import (
	"github.com/google/uuid"

	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type Repositories struct {
	Recipes  *RecipesRepository
	Plans    *PlansRepository
	Shopping *ShoppingRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		Recipes:  &RecipesRepository{db: db},
		Plans:    &PlansRepository{db: db},
		Shopping: newShoppingRepository(db),
	}
}

// nullableUUID turns an optional uuid into the pointer sqlc uses.
func nullableUUID(id uuid.NullUUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	u := id.UUID
	return &u
}
