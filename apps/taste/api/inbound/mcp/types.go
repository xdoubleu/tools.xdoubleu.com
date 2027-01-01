package mcp

import (
	"time"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/platform/api/consumption"
)

// Event is one consumed item. Signal is engagement normalized within its
// domain, from -2 (strong negative) to 2 (strong positive).
type Event struct {
	Domain  string   `json:"domain"`
	ItemID  string   `json:"item_id"`
	Title   string   `json:"title"`
	Creator string   `json:"creator"`
	Tags    []string `json:"tags"`
	// RFC3339; empty when the date is unknown.
	At string `json:"at,omitempty"`
	// From -2 (strong negative) to 2 (strong positive).
	Signal int    `json:"signal"`
	Reason string `json:"reason"`
}

// DomainStats counts one kind of thing.
type DomainStats struct {
	Domain   string `json:"domain"`
	Consumed int    `json:"consumed"`
	Positive int    `json:"positive"`
	Negative int    `json:"negative"`
	// RFC3339 of the latest dated event; empty without one.
	LastAt string `json:"last_at,omitempty"`
}

// DomainCount counts a domain's events in a month.
type DomainCount struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

// MonthCounts counts a month's events per domain.
type MonthCounts struct {
	Month  string        `json:"month"`
	Counts []DomainCount `json:"counts"`
}

// RankedName is a tag or creator ranked by positively rated items.
type RankedName struct {
	Name     string   `json:"name"`
	Positive int      `json:"positive"`
	Domains  []string `json:"domains"`
}

// HitRate is how a domain and track's picks landed.
type HitRate struct {
	Domain string `json:"domain"`
	Track  string `json:"track"`
	Hits   int    `json:"hits"`
	Misses int    `json:"misses"`
}

// GetStatsResponse is the user's consumption statistics.
type GetStatsResponse struct {
	Domains     []DomainStats `json:"domains"`
	Months      []MonthCounts `json:"months"`
	TopTags     []RankedName  `json:"top_tags"`
	TopCreators []RankedName  `json:"top_creators"`
	HitRates    []HitRate     `json:"hit_rates"`
}

// ListEventsResponse is one page of the consumption log.
type ListEventsResponse struct {
	Events  []Event `json:"events"`
	HasMore bool    `json:"has_more"`
}

// ProfileSections is the LLM-written profile; lists hold short bullets.
type ProfileSections struct {
	Summary  string   `json:"summary"`
	Know     []string `json:"know"`
	Like     []string `json:"like"`
	Drifting []string `json:"drifting"`
	Bounce   []string `json:"bounce"`
}

// GetProfileResponse is the user's written taste profile.
type GetProfileResponse struct {
	Configured    bool             `json:"configured"`
	Sections      *ProfileSections `json:"sections,omitempty"`
	Model         string           `json:"model,omitempty"`
	GeneratedAt   string           `json:"generated_at,omitempty"`
	Pending       bool             `json:"pending"`
	LastError     string           `json:"last_error,omitempty"`
	NextRefreshAt string           `json:"next_refresh_at,omitempty"`
}

// Source is a web page the generator cited.
type Source struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Recommendation is a verified, scored pick.
type Recommendation struct {
	ID           string   `json:"id"`
	Domain       string   `json:"domain"`
	Track        string   `json:"track"`
	Title        string   `json:"title"`
	Creator      string   `json:"creator"`
	Year         int      `json:"year,omitempty"`
	URL          string   `json:"url"`
	ImageURL     string   `json:"image_url"`
	Why          string   `json:"why"`
	Sources      []Source `json:"sources"`
	Score        int      `json:"score"`
	Feedback     string   `json:"feedback,omitempty"`
	Saved        bool     `json:"saved"`
	Accepted     bool     `json:"accepted"`
	OnMyServices bool     `json:"on_my_services"`
	GeneratedAt  string   `json:"generated_at"`
	CanAccept    bool     `json:"can_accept"`
	CanMarkSeen  bool     `json:"can_mark_seen"`
}

// ListRecommendationsResponse is the user's picks and the last run's state.
type ListRecommendationsResponse struct {
	Recommendations []Recommendation `json:"recommendations"`
	GeneratedAt     string           `json:"generated_at,omitempty"`
	LastError       string           `json:"last_error,omitempty"`
	EmailNewPicks   bool             `json:"email_new_picks"`
	Pending         bool             `json:"pending"`
	NextRefreshAt   string           `json:"next_refresh_at,omitempty"`
}

// FavouriteShow is a podcast show the user favourited.
type FavouriteShow struct {
	ID         string `json:"id"`
	ITunesID   int64  `json:"itunes_id"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	ArtworkURL string `json:"artwork_url"`
	AppleURL   string `json:"apple_url"`
	// RFC3339.
	AddedAt string `json:"added_at"`
}

// ListFavouriteShowsResponse is the user's favourite podcast shows.
type ListFavouriteShowsResponse struct {
	Favourites []FavouriteShow `json:"favourites"`
}

// AddFavouriteShowResponse is the show that was favourited.
type AddFavouriteShowResponse struct {
	Favourite FavouriteShow `json:"favourite"`
}

// RemoveFavouriteShowResponse is empty.
type RemoveFavouriteShowResponse struct{}

// BacklogVerdict is the triage verdict on one backlog item.
type BacklogVerdict struct {
	Domain     string `json:"domain"`
	App        string `json:"app"`
	ItemID     string `json:"item_id"`
	Verdict    string `json:"verdict"`
	Reason     string `json:"reason"`
	Confidence int    `json:"confidence"`
	Dismissed  bool   `json:"dismissed"`
	// RFC3339.
	ScoredAt string `json:"scored_at"`
}

// ListBacklogVerdictsResponse is the user's backlog verdicts.
type ListBacklogVerdictsResponse struct {
	Verdicts []BacklogVerdict `json:"verdicts"`
}

func eventFrom(e consumption.Event) Event {
	tags := e.Tags
	if tags == nil {
		tags = []string{}
	}
	return Event{
		Domain:  string(e.Domain),
		ItemID:  e.ItemID,
		Title:   e.Title,
		Creator: e.Creator,
		Tags:    tags,
		At:      formatTime(e.At),
		Signal:  int(e.Signal),
		Reason:  e.Reason,
	}
}

// eventsFrom maps a page of consumption events.
func eventsFrom(page []consumption.Event, hasMore bool) *ListEventsResponse {
	out := make([]Event, len(page))
	for i, e := range page {
		out[i] = eventFrom(e)
	}
	return &ListEventsResponse{Events: out, HasMore: hasMore}
}

// statsFrom maps the stats and the recommendation hit rates.
func statsFrom(s services.Stats, rates []domain.HitRate) *GetStatsResponse {
	domains := make([]DomainStats, len(s.Domains))
	for i, d := range s.Domains {
		domains[i] = DomainStats{
			Domain:   string(d.Domain),
			Consumed: d.Consumed,
			Positive: d.Positive,
			Negative: d.Negative,
			LastAt:   formatTime(d.LastAt),
		}
	}
	months := make([]MonthCounts, len(s.Months))
	for i, m := range s.Months {
		counts := make([]DomainCount, 0, len(m.Counts))
		for _, d := range consumption.Domains() {
			if n := m.Counts[d]; n > 0 {
				counts = append(counts, DomainCount{Domain: string(d), Count: n})
			}
		}
		months[i] = MonthCounts{Month: m.Month, Counts: counts}
	}
	hitRates := make([]HitRate, len(rates))
	for i, r := range rates {
		hitRates[i] = HitRate{
			Domain: r.Domain, Track: r.Track,
			Hits: r.Hits, Misses: r.Misses,
		}
	}
	return &GetStatsResponse{
		Domains:     domains,
		Months:      months,
		TopTags:     rankedFrom(s.TopTags),
		TopCreators: rankedFrom(s.TopCreators),
		HitRates:    hitRates,
	}
}

func rankedFrom(names []services.RankedName) []RankedName {
	out := make([]RankedName, len(names))
	for i, n := range names {
		domains := make([]string, len(n.Domains))
		for j, d := range n.Domains {
			domains[j] = string(d)
		}
		out[i] = RankedName{
			Name: n.Name, Positive: n.Positive, Domains: domains,
		}
	}
	return out
}

func linesFrom(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}

// fillProfile copies a stored profile into the response.
func fillProfile(out *GetProfileResponse, p *domain.Profile) {
	if p.Sections != nil {
		out.Sections = &ProfileSections{
			Summary:  p.Sections.Summary,
			Know:     linesFrom(p.Sections.Know),
			Like:     linesFrom(p.Sections.Like),
			Drifting: linesFrom(p.Sections.Drifting),
			Bounce:   linesFrom(p.Sections.Bounce),
		}
	}
	out.Model = p.Model
	out.GeneratedAt = timePtr(p.GeneratedAt)
	out.Pending = p.Pending
	out.LastError = p.LastError
	out.NextRefreshAt = nextRefreshAt(p.RequestedAt)
}

// nextRefreshAt is when a refresh requested at requested is accepted again;
// empty when now.
func nextRefreshAt(requested *time.Time) string {
	return timePtr(services.NextRefreshAt(requested))
}

// timePtr formats t as RFC 3339, or "" when nil.
func timePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return formatTime(*t)
}

func recommendationFrom(r domain.Recommendation) Recommendation {
	sources := make([]Source, len(r.Sources))
	for i, s := range r.Sources {
		sources[i] = Source{URL: s.URL, Title: s.Title}
	}
	return Recommendation{
		ID:           r.ID,
		Domain:       r.Domain,
		Track:        r.Track,
		Title:        r.Title,
		Creator:      r.Creator,
		Year:         r.Year,
		URL:          r.URL,
		ImageURL:     r.ImageURL,
		Why:          r.Why,
		Sources:      sources,
		Score:        r.Score,
		Feedback:     r.Feedback,
		Saved:        r.Saved,
		Accepted:     r.Accepted,
		OnMyServices: r.OnMyServices,
		GeneratedAt:  r.GeneratedAt.UTC().Format(time.RFC3339),
		CanAccept:    r.CanAccept(),
		CanMarkSeen:  r.CanMarkSeen(),
	}
}

func favouriteShowFrom(s domain.Show) FavouriteShow {
	return FavouriteShow{
		ID:         s.ID.String(),
		ITunesID:   s.ITunesID,
		Title:      s.Title,
		Author:     s.Author,
		ArtworkURL: s.ArtworkURL,
		AppleURL:   s.AppleURL,
		AddedAt:    s.AddedAt.Format(time.RFC3339),
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func backlogVerdictsFrom(vs []domain.BacklogVerdict) *ListBacklogVerdictsResponse {
	out := make([]BacklogVerdict, len(vs))
	for i, v := range vs {
		out[i] = BacklogVerdict{
			Domain:     v.Domain,
			App:        v.App,
			ItemID:     v.ItemID,
			Verdict:    v.Verdict,
			Reason:     v.Reason,
			Confidence: v.Confidence,
			Dismissed:  v.Dismissed,
			ScoredAt:   v.ScoredAt.UTC().Format(time.RFC3339),
		}
	}
	return &ListBacklogVerdictsResponse{Verdicts: out}
}
