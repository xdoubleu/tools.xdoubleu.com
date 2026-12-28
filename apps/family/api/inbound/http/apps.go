package http

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

// ForApps adds the one question other apps can ask. They can't change anything.
func (h *Handler) ForApps(api huma.API) {
	huma.Get(api, "/people/{userId}/family", h.familyOf)
}

type personPath struct {
	UserID string `path:"userId" format:"uuid"`
}

// Family is who a person shares with now.
type Family struct {
	// Apps keep what a family shares under this ID.
	ID uuid.UUID `json:"id" format:"uuid"`
	// The Pocket ID user IDs, with the person asked about.
	Members []string `json:"members" nullable:"false"`
}

type familyAnswer struct {
	CacheControl string `header:"Cache-Control"`
	Body         Family
}

func (h *Handler) familyOf(
	ctx context.Context, in *personPath,
) (*familyAnswer, error) {
	family, err := h.families.Of(ctx, in.UserID)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &familyAnswer{
		CacheControl: "no-store",
		Body:         Family{ID: family.ID, Members: family.Members},
	}, nil
}
