package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func TestIsSpecialTag(t *testing.T) {
	assert.True(t, domain.IsSpecialTag(domain.TagOwnPhysical))
	assert.True(t, domain.IsSpecialTag(domain.TagOwnDigital))
	assert.True(t, domain.IsSpecialTag(domain.TagOwnBol))
	assert.True(t, domain.IsSpecialTag(domain.TagFavourite))
	assert.False(t, domain.IsSpecialTag("classics"))
	assert.False(t, domain.IsSpecialTag(""))
}

func TestUserBook_HasTag(t *testing.T) {
	ub := domain.UserBook{ //nolint:exhaustruct //only Tags needed
		Tags: []string{"classics", domain.TagFavourite},
	}
	assert.True(t, ub.HasTag("classics"))
	assert.True(t, ub.HasTag(domain.TagFavourite))
	assert.False(t, ub.HasTag("sci-fi"))
	assert.False(t, ub.HasTag(""))
}

func TestUserBook_HasTag_Empty(t *testing.T) {
	ub := domain.UserBook{} //nolint:exhaustruct //no tags
	assert.False(t, ub.HasTag("any"))
}

func TestUserBook_DisplayTags(t *testing.T) {
	ub := domain.UserBook{ //nolint:exhaustruct //only Tags needed
		Tags: []string{
			domain.TagOwnPhysical,
			"classics",
			domain.TagFavourite,
			domain.TagOwnDigital,
			"sci-fi",
		},
	}
	got := ub.DisplayTags()
	assert.Equal(t, []string{"classics", "sci-fi"}, got)
}

func TestUserBook_DisplayTags_AllSpecial(t *testing.T) {
	ub := domain.UserBook{ //nolint:exhaustruct //only Tags needed
		Tags: []string{
			domain.TagOwnPhysical,
			domain.TagOwnDigital,
			domain.TagOwnBol,
			domain.TagFavourite,
		},
	}
	assert.Empty(t, ub.DisplayTags())
}

func TestUserBook_DisplayTags_Empty(t *testing.T) {
	ub := domain.UserBook{} //nolint:exhaustruct //no tags
	assert.Empty(t, ub.DisplayTags())
}

func intPtr(i int) *int { return &i }

func TestUserBook_DisplayProgressPercent(t *testing.T) {
	pages := func(p *int) *domain.Book {
		return &domain.Book{PageCount: p} //nolint:exhaustruct //only PageCount
	}
	tests := []struct {
		name string
		ub   domain.UserBook
		want int
	}{
		{
			name: "percent mode returns stored percent",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode:    domain.ProgressModePercent,
				ProgressPercent: 60,
			},
			want: 60,
		},
		{
			name: "percent mode clamps above 100",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode:    domain.ProgressModePercent,
				ProgressPercent: 140,
			},
			want: 100,
		},
		{
			name: "pages mode derives percent",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode: domain.ProgressModePages,
				CurrentPage:  150,
				Book:         pages(intPtr(300)),
			},
			want: 50,
		},
		{
			name: "pages mode rounds",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode: domain.ProgressModePages,
				CurrentPage:  1,
				Book:         pages(intPtr(3)),
			},
			want: 33,
		},
		{
			name: "pages mode clamps above 100",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode: domain.ProgressModePages,
				CurrentPage:  400,
				Book:         pages(intPtr(300)),
			},
			want: 100,
		},
		{
			name: "pages mode prefers the physical copy's page count",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode:      domain.ProgressModePages,
				CurrentPage:       50,
				PhysicalPageCount: intPtr(100),
				Book:              pages(intPtr(400)),
			},
			want: 50,
		},
		{
			name: "pages mode over a single page",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode:      domain.ProgressModePages,
				CurrentPage:       1,
				PhysicalPageCount: intPtr(1),
			},
			want: 100,
		},
		{
			name: "pages mode without page count returns zero",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode: domain.ProgressModePages,
				CurrentPage:  150,
				Book:         pages(nil),
			},
			want: 0,
		},
		{
			name: "pages mode without book returns zero",
			ub: domain.UserBook{ //nolint:exhaustruct //fields under test
				ProgressMode: domain.ProgressModePages,
				CurrentPage:  150,
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.ub.DisplayProgressPercent())
		})
	}
}
