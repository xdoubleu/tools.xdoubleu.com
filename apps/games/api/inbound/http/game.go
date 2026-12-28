package http

import "context"

// GamePath is the address of one game.
type GamePath struct {
	// The app ID that Steam gave it.
	ID int `path:"id"`
}

func (h *Handler) game(
	ctx context.Context, in *GamePath,
) (*answer[GameDetail], error) {
	return one(ctx, h, detailFrom)(
		h.services.Library.GetSteamGame(ctx, owner(ctx), in.ID),
	)
}

// changed answers with the game after a change, or with what went wrong.
func (h *Handler) changed(
	ctx context.Context, id int, err error,
) (*answer[GameDetail], error) {
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return h.game(ctx, &GamePath{ID: id})
}

type favouriteChange struct {
	GamePath

	Body struct {
		Favourite bool `json:"favourite"`
	}
}

func (h *Handler) setFavourite(
	ctx context.Context, in *favouriteChange,
) (*answer[GameDetail], error) {
	return h.changed(ctx, in.ID, h.services.Steam.SetFavourite(
		ctx, owner(ctx), in.ID, in.Body.Favourite,
	))
}

type coOpChange struct {
	GamePath

	Body struct {
		CoOp bool `json:"coOp"`
	}
}

func (h *Handler) setCoOp(
	ctx context.Context, in *coOpChange,
) (*answer[GameDetail], error) {
	return h.changed(ctx, in.ID, h.services.Steam.SetCoOp(
		ctx, owner(ctx), in.ID, in.Body.CoOp,
	))
}

func (h *Handler) refreshGame(
	ctx context.Context, in *GamePath,
) (*answer[GameDetail], error) {
	return h.changed(ctx, in.ID, h.services.Steam.SyncGame(ctx, owner(ctx), in.ID))
}
