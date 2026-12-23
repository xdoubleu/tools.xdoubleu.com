package games

import (
	"context"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

// ListBacklog returns userID's unplayed or barely played owned games and
// their wishlist, for the taste app's backlog triage.
func (a *Games) ListBacklog(
	ctx context.Context,
	userID string,
) ([]consumption.BacklogItem, error) {
	return a.services.Library.ListBacklog(ctx, userID, a.GetName())
}
