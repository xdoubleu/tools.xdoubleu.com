package http

import (
	"time"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/platform/api/consumption"
)

// Event is something someone read, played, watched or likes to listen to.
type Event struct {
	Domain  string   `json:"domain"`
	ItemID  string   `json:"itemId"`
	Title   string   `json:"title"`
	Creator string   `json:"creator"`
	Tags    []string `json:"tags"    nullable:"false"`
	// Left out when that is unknown.
	At *time.Time `json:"at,omitempty"`
	// From -2, hated, to 2, loved.
	Signal int `json:"signal"`
	// Why it got its signal, such as "rated 5★".
	Reason string `json:"reason"`
}

func eventFrom(e consumption.Event) Event {
	tags := e.Tags
	if tags == nil {
		tags = []string{}
	}
	return Event{
		Domain: string(e.Domain), ItemID: e.ItemID, Title: e.Title,
		Creator: e.Creator, Tags: tags, At: known(e.At),
		Signal: int(e.Signal), Reason: e.Reason,
	}
}

// known leaves out a time that isn't known.
func known(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// Events is one page of the log, newest first.
type Events struct {
	Events []Event `json:"events" nullable:"false"`
	More   bool    `json:"more"`
}

// DomainStats counts one kind of thing, such as books.
type DomainStats struct {
	Domain   string `json:"domain"`
	Consumed int    `json:"consumed"`
	Liked    int    `json:"liked"`
	Disliked int    `json:"disliked"`
	// Left out when no date is known.
	LastAt *time.Time `json:"lastAt,omitempty"`
}

func domainFrom(d services.DomainStats) DomainStats {
	return DomainStats{
		Domain: string(d.Domain), Consumed: d.Consumed,
		Liked: d.Positive, Disliked: d.Negative, LastAt: known(d.LastAt),
	}
}

// Month counts what was consumed in a month, in Brussels.
type Month struct {
	Month string `json:"month" example:"2026-12"`
	// Per domain; one without anything is left out.
	Counts map[string]int `json:"counts" nullable:"false"`
}

func monthFrom(m services.MonthCounts) Month {
	counts := make(map[string]int, len(m.Counts))
	for d, n := range m.Counts {
		if n > 0 {
			counts[string(d)] = n
		}
	}
	return Month{Month: m.Month, Counts: counts}
}

// Ranked is a tag or creator, with how many liked items it has.
type Ranked struct {
	Name    string   `json:"name"`
	Liked   int      `json:"liked"`
	Domains []string `json:"domains" nullable:"false"`
}

func rankedFrom(n services.RankedName) Ranked {
	return Ranked{
		Name: n.Name, Liked: n.Positive,
		Domains: each(n.Domains, func(d consumption.Domain) string { return string(d) }),
	}
}

// HitRate counts how the picks of a domain and track landed.
type HitRate struct {
	Domain string `json:"domain"`
	Track  string `json:"track"  enum:"more,broaden"`
	Hits   int    `json:"hits"`
	Misses int    `json:"misses"`
}

func hitRateFrom(r domain.HitRate) HitRate { return HitRate(r) }

// Stats is everything the stats page shows.
type Stats struct {
	Domains     []DomainStats `json:"domains"     nullable:"false"`
	Months      []Month       `json:"months"      nullable:"false"`
	TopTags     []Ranked      `json:"topTags"     nullable:"false"`
	TopCreators []Ranked      `json:"topCreators" nullable:"false"`
	HitRates    []HitRate     `json:"hitRates"    nullable:"false"`
}

// Sections is a profile as the model wrote it.
type Sections struct {
	Summary  string   `json:"summary"`
	Know     []string `json:"know"     nullable:"false"`
	Like     []string `json:"like"     nullable:"false"`
	Drifting []string `json:"drifting" nullable:"false"`
	Bounce   []string `json:"bounce"   nullable:"false"`
}

func sectionsFrom(s *domain.ProfileSections) *Sections {
	if s == nil {
		return nil
	}
	same := func(line string) string { return line }
	return &Sections{
		Summary: s.Summary,
		Know:    each(s.Know, same), Like: each(s.Like, same),
		Drifting: each(s.Drifting, same), Bounce: each(s.Bounce, same),
	}
}

// Run is how writing something went, and when that can be asked for again.
type Run struct {
	// Whether the server can write profiles and picks at all.
	Configured bool `json:"configured"`
	// Left out before the first time.
	GeneratedAt *time.Time `json:"generatedAt,omitempty"`
	Pending     bool       `json:"pending"`
	// What went wrong the last time; empty when nothing did.
	LastError string `json:"lastError"`
	// Left out when it can be refreshed now.
	NextRefreshAt *time.Time `json:"nextRefreshAt,omitempty"`
}

// Profile is a written taste profile.
type Profile struct {
	Run

	// Left out before the first one is written.
	Sections *Sections `json:"sections,omitempty"`
	// The model that wrote it.
	Model string `json:"model"`
}

// Link is a page that a pick was found on.
type Link struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Pick is something the visitor may like.
type Pick struct {
	ID      string `json:"id"`
	Domain  string `json:"domain"`
	Track   string `json:"track"   enum:"more,broaden"`
	Title   string `json:"title"`
	Creator string `json:"creator"`
	// Left out when unknown.
	Year     int    `json:"year,omitempty"`
	URL      string `json:"url"`
	ImageURL string `json:"imageUrl"`
	Why      string `json:"why"`
	Sources  []Link `json:"sources"        nullable:"false"`
	// From 0 to 100.
	Score int `json:"score"`
	// Left out when none was given. "seen" comes from logging it as done.
	Feedback string `json:"feedback,omitempty" enum:"hit,miss,not_interested,known,seen"`

	Saved        bool `json:"saved"`
	Accepted     bool `json:"accepted"`
	OnMyServices bool `json:"onMyServices"`
	CanAccept    bool `json:"canAccept"`
	CanMarkSeen  bool `json:"canMarkSeen"`
}

func pickFrom(r domain.Recommendation) Pick {
	return Pick{
		ID: r.ID, Domain: r.Domain, Track: r.Track, Title: r.Title,
		Creator: r.Creator, Year: r.Year, URL: r.URL, ImageURL: r.ImageURL,
		Why:     r.Why,
		Sources: each(r.Sources, func(s domain.Source) Link { return Link(s) }),
		Score:   r.Score, Feedback: r.Feedback, Saved: r.Saved,
		Accepted: r.Accepted, OnMyServices: r.OnMyServices,
		CanAccept: r.CanAccept(), CanMarkSeen: r.CanMarkSeen(),
	}
}

// Picks is a list of picks and how the last run went.
type Picks struct {
	Run

	Picks []Pick `json:"picks" nullable:"false"`
	// Whether the visitor gets a mail about new picks of their own.
	Email bool `json:"email"`
}

// Show is a favourite podcast.
type Show struct {
	ID         string    `json:"id"`
	ITunesID   int64     `json:"itunesId"`
	Title      string    `json:"title"`
	Author     string    `json:"author"`
	ArtworkURL string    `json:"artworkUrl"`
	AppleURL   string    `json:"appleUrl"`
	AddedAt    time.Time `json:"addedAt"`
}

func showFrom(s domain.Show) Show {
	return Show{
		ID: s.ID.String(), ITunesID: s.ITunesID, Title: s.Title, Author: s.Author,
		ArtworkURL: s.ArtworkURL, AppleURL: s.AppleURL, AddedAt: s.AddedAt,
	}
}

// Found is a podcast on iTunes.
type Found struct {
	ITunesID   int64  `json:"itunesId"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	ArtworkURL string `json:"artworkUrl"`
	Favourite  bool   `json:"favourite"`
}

func foundFrom(r services.SearchResult) Found {
	return Found{
		ITunesID: r.ID, Title: r.Title, Author: r.Author,
		ArtworkURL: r.ArtworkURL, Favourite: r.Favourite,
	}
}

// Verdict says what to do with something on a backlog.
type Verdict struct {
	Domain string `json:"domain"`
	App    string `json:"app"`
	ItemID string `json:"itemId"`
	// Empty for a verdict from before titles were kept.
	Title   string `json:"title"`
	Verdict string `json:"verdict" enum:"up_next,keep,consider_dropping"`
	Reason  string `json:"reason"`
	// From 0 to 100.
	Confidence int  `json:"confidence"`
	Kept       bool `json:"kept"`
}

func verdictFrom(v domain.BacklogVerdict) Verdict {
	return Verdict{
		Domain: v.Domain, App: v.App, ItemID: v.ItemID, Title: v.Title,
		Verdict: v.Verdict, Reason: v.Reason, Confidence: v.Confidence,
		Kept: v.Dismissed,
	}
}
