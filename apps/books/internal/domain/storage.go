package domain

import (
	"errors"

	"github.com/google/uuid"
)

// ResyncProposalRow pairs a catalog book with its stored proposals JSON,
// passed through opaquely.
type ResyncProposalRow struct {
	Book          Book
	ProposalsJSON []byte
}

// SourceStats aggregates per-source coverage, uniqueness and overlap. A
// source counts as absent only when checked and empty (IS FALSE), never
// when unresolved (NULL).
type SourceStats struct {
	TotalBooks     int
	UniCatFound    int
	HardcoverFound int
	// Unique: found here and confirmed absent from the other.
	UniCatUnique    int
	HardcoverUnique int
	// Missed: checked and empty, distinct from never scanned.
	UniCatMissed    int
	HardcoverMissed int
	// BothMissed requires both explicitly empty (no NULLs), unlike
	// NotFoundAnywhere.
	Both             int
	BothMissed       int
	NotFoundAnywhere int
	NeverScanned     int
}

// ErrBookFileReplaced means Replace found the row to replace already gone.
var ErrBookFileReplaced = errors.New("book file already replaced")

// ErrUnknownSources rejects an empty or unknown exact-sources filter.
var ErrUnknownSources = errors.New("sources must be 1-2 of unicat, hardcover")

// KEPUBRequest is a pending KEPUB conversion.
type KEPUBRequest struct {
	UserID string
	BookID uuid.UUID
}
