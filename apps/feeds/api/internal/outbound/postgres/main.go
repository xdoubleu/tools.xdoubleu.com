package postgres

import (
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// notDismissedCond holds for an item with no dismissed signal. Needs the
// items alias i.
const notDismissedCond = `NOT EXISTS (
	SELECT 1 FROM feeds.item_signals s
	WHERE s.item_id = i.id AND s.kind = 'dismissed')`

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
