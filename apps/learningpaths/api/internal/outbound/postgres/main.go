package postgres

import (
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type Repositories struct {
	LearningPaths *LearningPathsRepository
}

// New wires this app's lpdb.
func New(db postgres.DB) *Repositories {
	return &Repositories{
		LearningPaths: &LearningPathsRepository{db: db},
	}
}
