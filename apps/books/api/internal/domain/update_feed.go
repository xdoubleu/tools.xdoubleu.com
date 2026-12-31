package domain

import (
	"context"
	"errors"
	"io"
)

// ErrUpdateAssetNotFound says a helper release has no such asset yet.
var ErrUpdateAssetNotFound = errors.New("update asset not found")

// UpdateFeed opens a Kobo Gateway release asset for Books to stream.
type UpdateFeed interface {
	Open(ctx context.Context, name string) (io.ReadCloser, int64, error)
}
