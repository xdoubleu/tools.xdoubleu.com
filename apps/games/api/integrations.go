package games

import "context"

// Integrations is the public-facing settings type for Backlog integrations.
type Integrations struct {
	// SteamUserID is the Steam account connected in Connections; empty for none.
	SteamUserID string
}

func (app *Games) GetIntegrations(
	ctx context.Context,
	userID string,
) (Integrations, error) {
	steamID, err := app.services.Accounts.SteamID(ctx, userID)
	if err != nil {
		return Integrations{}, err
	}
	return Integrations{SteamUserID: steamID}, nil
}
