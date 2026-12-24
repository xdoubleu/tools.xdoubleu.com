package domain

import (
	"math"
	"time"

	"github.com/google/uuid"
)

const (
	StatusToRead  = "to-read"
	StatusReading = "currently-reading"
	StatusRead    = "read"
	StatusDropped = "dropped"
)

const (
	TagOwnPhysical = "own-physical"
	TagOwnDigital  = "own-digital"
	TagOwnBol      = "own-bol"
	TagFavourite   = "favourite"
	TagKoboSync    = "kobo-sync"
)

const (
	ProgressModePages   = "pages"
	ProgressModePercent = "percent"
)

// MaxProgressPercent is the upper bound for a reading-progress percentage.
const MaxProgressPercent = 100

// IsSpecialTag reports whether a tag has reserved UI treatment (ownership, favourite).
func IsSpecialTag(t string) bool {
	return t == TagOwnPhysical || t == TagOwnDigital || t == TagOwnBol ||
		t == TagFavourite
}

type Book struct {
	ID          uuid.UUID
	Title       string
	Authors     []string
	ISBN13      *string
	CoverURL    *string
	Description *string
	PageCount   *int
	// SourceURL is the canonical origin URL for URL-ingested items (dedup
	// key — unique where set). Nil for books.
	SourceURL *string
	CreatedAt time.Time
	UpdatedAt time.Time

	// HasContent is true once content extraction succeeded and content_html
	// is non-empty. Always false for plain uploaded books.
	HasContent bool

	// Resync status — populated during BuildResyncProposals scans.
	// Nil means the book has never been processed by a resync run.
	UniCatFound    *bool
	HardcoverFound *bool
	LastResyncAt   *time.Time

	// Series is nil when the book isn't known to belong to one.
	Series *BookSeries

	// MetadataSource records which source's metadata was last applied
	// ("unicat" | "hardcover"). Nil for books whose metadata never came from a
	// source apply (e.g. plain CSV imports).
	MetadataSource *string
}

// BookSeries places a book in a series. Position is fractional for novellas
// (1.5) and may be 0 for prequels; nil when the series is unordered. Total is
// the series' main-volume count when Hardcover reported one. PositionEnd is
// the last volume an omnibus covers, counted from Position; nil for a single
// volume.
type BookSeries struct {
	Name        string   `json:"name"`
	Position    *float64 `json:"position,omitempty"`
	PositionEnd *float64 `json:"positionEnd,omitempty"`
	Total       *int     `json:"total,omitempty"`
}

// Covers reports whether the book is volume pos of its series: the position
// itself, or any whole volume up to PositionEnd.
func (s *BookSeries) Covers(pos float64) bool {
	if s == nil || s.Position == nil {
		return false
	}
	if pos == *s.Position {
		return true
	}
	return s.PositionEnd != nil && pos > *s.Position && pos <= *s.PositionEnd
}

// VolumeCount is how many volumes the book covers (1 for a single volume).
func (s *BookSeries) VolumeCount() int {
	if s == nil || s.Position == nil || s.PositionEnd == nil ||
		*s.PositionEnd <= *s.Position {
		return 1
	}
	return int(math.Floor(*s.PositionEnd)-math.Ceil(*s.Position)) + 1
}

// HasTag reports whether the user_book has the given tag.
func (ub UserBook) HasTag(tag string) bool {
	for _, t := range ub.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// DisplayTags returns only non-special tags for UI badge rendering.
func (ub UserBook) DisplayTags() []string {
	out := make([]string, 0, len(ub.Tags))
	for _, t := range ub.Tags {
		if !IsSpecialTag(t) {
			out = append(out, t)
		}
	}
	return out
}

type UserBook struct {
	ID              uuid.UUID
	UserID          string
	BookID          uuid.UUID
	Book            *Book
	Status          string
	Tags            []string
	Formats         []string
	FileVersions    map[string]string
	ReadSuggestion  *ReadSuggestion
	ShelfPositions  map[string]int
	Rating          *int16
	FinishedAt      []time.Time
	ProgressMode    string
	CurrentPage     int
	ProgressPercent int
	// PhysicalPageCount is the physical copy's page count; nil uses the
	// catalog's.
	PhysicalPageCount *int
	AddedAt           time.Time
	UpdatedAt         time.Time
}

// DisplayProgressPercent returns the reading progress as a 0-100 percentage. In
// percent mode the stored percent is authoritative; in pages mode it is derived
// from the current page over the book's total page count. It returns 0 when the
// page count is unknown so callers never divide by zero.
func (ub UserBook) DisplayProgressPercent() int {
	if ub.ProgressMode == ProgressModePercent {
		return clampPercent(ub.ProgressPercent)
	}
	pageCount := ub.PhysicalPageCount
	if pageCount == nil && ub.Book != nil {
		pageCount = ub.Book.PageCount
	}
	if pageCount == nil || *pageCount < 1 {
		return 0
	}
	ratio := float64(ub.CurrentPage) / float64(*pageCount)
	pct := int(math.Round(ratio * float64(MaxProgressPercent)))
	return clampPercent(pct)
}

func clampPercent(p int) int {
	if p < 0 {
		return 0
	}
	if p > MaxProgressPercent {
		return MaxProgressPercent
	}
	return p
}
