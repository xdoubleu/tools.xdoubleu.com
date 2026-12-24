// Package bookstest holds the fakes other packages' tests need to run the
// books app.
package bookstest

import (
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
)

// NewObjectStore is an in-memory object store.
func NewObjectStore() storage.ObjectStore {
	return objectstore.NewFake()
}
