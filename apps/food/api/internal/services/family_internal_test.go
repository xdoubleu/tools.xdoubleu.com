package services

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// fakeFamilyStore knows one family; anyone else is alone.
type fakeFamilyStore struct {
	family []string
	err    error
}

func (f *fakeFamilyStore) People(
	_ context.Context, userID string,
) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	people := []string{userID}
	if slices.Contains(f.family, userID) {
		for _, other := range f.family {
			if other != userID {
				people = append(people, other)
			}
		}
	}
	return people, nil
}

func (f *fakeFamilyStore) EnsureFamily(
	context.Context, string,
) (uuid.UUID, error) {
	return uuid.Nil, f.err
}

func newFamilyStore() *fakeFamilyStore {
	return &fakeFamilyStore{
		family: []string{"owner", "editor", "member", "viewer"}, err: nil,
	}
}
