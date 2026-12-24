package postgres

import "tools.xdoubleu.com/kit/api/database/postgres"

type Repositories struct {
	Recipes *RecipesRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		Recipes: &RecipesRepository{db: db},
	}
}
