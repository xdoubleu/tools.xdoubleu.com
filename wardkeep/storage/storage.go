// Package storage holds the errors a Store reports, so the board rules match
// them without knowing which database backs the store.
package storage

import "errors"

var (
	// ErrNotFound is returned when a resource doesn't exist.
	ErrNotFound = errors.New("resource not found")
	// ErrConflict is returned on a unique-value conflict.
	ErrConflict = errors.New("resource conflicts with existing resource")
)
