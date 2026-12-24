package kobodevices

import (
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// DeviceLacks reports whether a device holding held lacks state: the
// book is new to it, or the state changed since.
func DeviceLacks(
	held map[uuid.UUID]time.Time,
	bookID uuid.UUID,
	state *domain.BookReadingState,
) bool {
	prev, onDevice := held[bookID]
	return !onDevice || (state != nil && state.UpdatedAt.After(prev))
}
