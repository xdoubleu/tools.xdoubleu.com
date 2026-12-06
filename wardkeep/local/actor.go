package local

import (
	"context"
	"net/http"

	"tools.xdoubleu.com/wardkeep/models"
)

type actorKey struct{}

// localUser is the id of the one person the board serves.
const localUser = "local"

// uiActor is the person at the board in a browser; only it may mark a task Ready
// or change a repo's settings.
func uiActor() models.Actor {
	return models.Actor{
		Kind: models.ActorHuman, ID: localUser, Browser: true, Admin: true, Via: "",
	}
}

// otherActor is a client that is not the board: a script or another program on
// this machine. It can read and file tasks, but cannot approve work.
func otherActor() models.Actor {
	return models.Actor{
		Kind: models.ActorHuman, ID: localUser, Browser: false, Admin: false, Via: "",
	}
}

// withActor records who a request is. A browser marks a request from the board's
// own page with Sec-Fetch-Site: same-origin, which a page cannot forge and a
// script rarely sends; anything else is otherActor.
func withActor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := otherActor()
		if r.Header.Get("Sec-Fetch-Site") == "same-origin" {
			actor = uiActor()
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actor)))
	})
}

func actorFrom(ctx context.Context) models.Actor {
	if actor, ok := ctx.Value(actorKey{}).(models.Actor); ok {
		return actor
	}
	return otherActor()
}
