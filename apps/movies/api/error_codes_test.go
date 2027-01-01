package movies_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/movies/api/internal/services"
)

func TestErrorKinds(t *testing.T) {
	c := newClient(t, userID, nil)
	ctx := c.t.Context()
	unknown := uuid.New()

	tests := []struct {
		name string
		call func() error
		want string
	}{
		{"get unknown title", func() error {
			_, err := c.svc.Get(ctx, c.owner(false), unknown)
			return err
		}, "notfound"},
		{"invalid media type", func() error {
			_, err := c.svc.Add(ctx, c.owner(false), "book", 1, "want", false)
			return err
		}, "bad"},
		{"rating out of range", func() error {
			_, err := c.svc.SetRating(ctx, c.owner(false), unknown, stars(9))
			return err
		}, "bad"},
		{"tmdb not configured", func() error {
			_, err := c.svc.Search(ctx, c.owner(false), "dune")
			return err
		}, "notconfigured"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			require.Error(t, err)
			switch tt.want {
			case "notfound":
				requireNotFound(t, err)
			case "bad":
				requireBadRequest(t, err)
			case "notconfigured":
				assert.ErrorIs(t, err, services.ErrNotConfigured)
			}
		})
	}
}
