// Package database provides database agnostic helpers.
package database

import "tools.xdoubleu.com/wardkeep/storage"

var (
	// ErrResourceNotFound is returned when a resource doesn't exist.
	ErrResourceNotFound = storage.ErrNotFound
	// ErrResourceConflict is returned on a unique-value conflict.
	ErrResourceConflict = storage.ErrConflict
)
