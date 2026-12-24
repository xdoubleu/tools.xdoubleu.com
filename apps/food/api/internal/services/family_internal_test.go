package services

import (
	"context"

	"github.com/google/uuid"
)

// fakeFamilyStore maps a user to a fixed family ID for tests.
type fakeFamilyStore struct {
	families map[string]uuid.UUID
	err      error
}

func (f *fakeFamilyStore) EnsureFamily(
	_ context.Context, userID string,
) (uuid.UUID, error) {
	if f.err != nil {
		return uuid.Nil, f.err
	}
	return f.families[userID], nil
}

//nolint:gochecknoglobals //shared fixtures for family-scoping tests
var (
	familyA = uuid.New()
	familyB = uuid.New()
)

func newFamilyStore() *fakeFamilyStore {
	//nolint:exhaustruct //err intentionally zero
	return &fakeFamilyStore{
		families: map[string]uuid.UUID{
			"owner":  familyA,
			"member": familyA,
			"editor": familyA,
			"viewer": familyA,
			"other":  familyB,
		},
	}
}
