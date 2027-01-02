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
	Domain  Domain `json:"domain"`
	App     string `json:"app"`
	ItemID  string `json:"itemId"`
	Title   string `json:"title"`
	Creator string `json:"creator"`
	// Year is zero when unknown.
	Year int `json:"year"`
	// AddedAt is zero when the date is unknown.
	AddedAt time.Time `json:"addedAt"`
	// Source is SourcePersonal or SourceShared; apps leave it for taste to set.
	Source string `json:"source"`
	// Reason says why the item is on the backlog, e.g. "on your wishlist".
	Reason string `json:"reason"`
}
