// Package postgres stores food's recipes, meal plans and shopping list.
package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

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
