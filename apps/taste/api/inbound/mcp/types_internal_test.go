//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/platform/api/consumption"
)

func TestEventAndStatsMappers(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	e := eventFrom(consumption.Event{
		Domain: consumption.DomainPodcasts, ItemID: "i", Title: "T",
		Creator: "C", Tags: []string{"x"}, At: at, Signal: 2, Reason: "r",
	})
	assert.Equal(t, "podcasts", e.Domain)
	assert.Equal(t, []string{"x"}, e.Tags)
	assert.Equal(t, at.Format(time.RFC3339), e.At)

	plain := eventFrom(consumption.Event{})
	assert.Equal(t, []string{}, plain.Tags)
	assert.Empty(t, plain.At)

	page := eventsFrom([]consumption.Event{{Title: "A"}}, true)
	assert.True(t, page.HasMore)
	require.Len(t, page.Events, 1)

	stats := statsFrom(services.Stats{
		Domains: []services.DomainStats{{
			Domain: consumption.DomainPodcasts, Consumed: 3, Positive: 2,
			Negative: 1, LastAt: at,
		}},
		Months: []services.MonthCounts{{
			Month: "2026-01",
			//nolint:exhaustive // only one domain counted
			Counts: map[consumption.Domain]int{consumption.DomainPodcasts: 2},
		}},
		TopTags: []services.RankedName{{
			Name: "tag", Positive: 2,
			Domains: []consumption.Domain{consumption.DomainPodcasts},
		}},
		TopCreators: []services.RankedName{{Name: "creator", Positive: 1}},
	}, []domain.HitRate{{Domain: "d", Track: "t", Hits: 1, Misses: 2}})
	require.Len(t, stats.Domains, 1)
	assert.Equal(t, at.Format(time.RFC3339), stats.Domains[0].LastAt)
	require.Len(t, stats.Months, 1)
	require.Len(t, stats.TopTags, 1)
	assert.Equal(t, []string{"podcasts"}, stats.TopTags[0].Domains)
	assert.Len(t, stats.HitRates, 1)
}

func TestProfileAndRecommendationMappers(t *testing.T) {
	assert.Equal(t, []string{}, linesFrom(nil))
	assert.Equal(t, []string{"a"}, linesFrom([]string{"a"}))
	assert.Empty(t, timePtr(nil))
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	assert.Equal(t, at.Format(time.RFC3339), timePtr(&at))

	requested := time.Now()
	out := new(GetProfileResponse)
	fillProfile(out, &domain.Profile{
		Sections: &domain.ProfileSections{
			Summary: "sum", Know: []string{"k"}, Like: []string{"l"},
			Drifting: []string{"d"}, Bounce: []string{"b"},
		},
		Model: "m", GeneratedAt: &at, RequestedAt: &requested, Pending: true,
		LastError: "err",
	})
	require.NotNil(t, out.Sections)
	assert.Equal(t, "sum", out.Sections.Summary)
	assert.Equal(t, []string{"k"}, out.Sections.Know)
	assert.Equal(t, at.Format(time.RFC3339), out.GeneratedAt)
	assert.Equal(t, "m", out.Model)
	assert.True(t, out.Pending)
	assert.Equal(t, "err", out.LastError)
	assert.NotEmpty(t, out.NextRefreshAt)

	empty := new(GetProfileResponse)
	fillProfile(empty, &domain.Profile{})
	assert.Nil(t, empty.Sections)
	assert.Empty(t, empty.GeneratedAt)
	assert.Empty(t, empty.NextRefreshAt)

	rec := recommendationFrom(domain.Recommendation{
		ID: "id", Domain: "books", Track: "more", Title: "T", Creator: "C",
		Year: 2020, URL: "u", ImageURL: "i", Why: "w",
		Sources: []domain.Source{{URL: "s", Title: "st"}},
		Score:   9, Feedback: "saved", Saved: true, Accepted: true,
		OnMyServices: true, GeneratedAt: at, CatalogRef: "hardcover:978",
	})
	assert.Equal(t, "id", rec.ID)
	require.Len(t, rec.Sources, 1)
	assert.Equal(t, "s", rec.Sources[0].URL)
	assert.True(t, rec.CanAccept)
	assert.True(t, rec.Saved)
	assert.Equal(t, at.Format(time.RFC3339), rec.GeneratedAt)

	show := favouriteShowFrom(domain.Show{
		ID: uuid.New(), ITunesID: 42, Title: "Show", Author: "A",
		ArtworkURL: "art", AppleURL: "apple", AddedAt: at,
	})
	assert.Equal(t, int64(42), show.ITunesID)
	assert.Equal(t, at.Format(time.RFC3339), show.AddedAt)

	verdicts := backlogVerdictsFrom([]domain.BacklogVerdict{{
		Domain: "books", App: "books", ItemID: "1", Verdict: "keep",
		Reason: "r", Confidence: 80, Dismissed: true, ScoredAt: at,
	}})
	require.Len(t, verdicts.Verdicts, 1)
	assert.Equal(t, at.Format(time.RFC3339), verdicts.Verdicts[0].ScoredAt)
}
