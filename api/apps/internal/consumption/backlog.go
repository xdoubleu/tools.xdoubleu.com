package consumption

import "time"

// Backlog sources: whose list an item sits on.
const (
	SourcePersonal = "personal"
	SourceShared   = "shared"
)

// BacklogItem is an item waiting to be consumed, exported for the taste
// app's backlog triage. App and ItemID name the item in its owning app.
type BacklogItem struct {
	Domain  Domain
	App     string
	ItemID  string
	Title   string
	Creator string
	// Year is zero when unknown.
	Year int
	// AddedAt is zero when the date is unknown.
	AddedAt time.Time
	// Source is SourcePersonal or SourceShared; apps leave it for taste to set.
	Source string
	// Reason says why the item is on the backlog, e.g. "on your wishlist".
	Reason string
}
