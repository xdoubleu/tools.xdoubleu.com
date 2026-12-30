package http

import "context"

// Settings tells whether the person has a Steam account connected.
func (h *Handler) settings(
	ctx context.Context, _ *struct{},
) (*answer[Settings], error) {
	return one(ctx, h, func(i Settings) Settings {
		return i
	})(h.settingsFor(ctx))
}

func (h *Handler) settingsFor(ctx context.Context) (Settings, error) {
	steamID, err := h.services.Accounts.SteamID(ctx, owner(ctx))
	if err != nil {
		return Settings{}, err
	}
	return Settings{Connected: steamID != ""}, nil
}
