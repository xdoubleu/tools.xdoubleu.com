package repositories

import (
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

type Repositories struct {
	Feeds       *FeedsRepository
	Items       *ItemsRepository
	FilterRules *FilterRulesRepository
	Email       *EmailPreferencesRepository
}

func New(db postgres.DB) *Repositories {
	return &Repositories{
		Feeds:       &FeedsRepository{db: db},
		Items:       &ItemsRepository{db: db},
		FilterRules: &FilterRulesRepository{db: db},
		Email:       &EmailPreferencesRepository{db: db},
	}
}
