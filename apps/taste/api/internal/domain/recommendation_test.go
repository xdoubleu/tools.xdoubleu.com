package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
)

func TestIsTrack(t *testing.T) {
	assert.True(t, domain.IsTrack("more"))
	assert.True(t, domain.IsTrack("broaden"))
	assert.False(t, domain.IsTrack("sideways"))
	assert.False(t, domain.IsTrack(""))
}

func TestCanAccept(t *testing.T) {
	for _, tt := range []struct {
		domain, ref string
		want        bool
	}{
		{"books", "hardcover:978", true},
		{"movies", "movie:1", true},
		{"series", "series:2", true},
		{"books", "", false},
		{"games", "620", false},
		{"podcasts", "1", false},
		{"feeds", "https://x.example", false},
	} {
		//nolint:exhaustruct // what CanAccept reads
		r := domain.Recommendation{Domain: tt.domain, CatalogRef: tt.ref}
		assert.Equal(t, tt.want, r.CanAccept(), tt.domain+" "+tt.ref)
	}
}

func TestIsFeedback(t *testing.T) {
	for _, f := range []string{"", "hit", "miss", "not_interested", "known"} {
		assert.True(t, domain.IsFeedback(f), f)
	}
	assert.False(t, domain.IsFeedback("meh"))
}
