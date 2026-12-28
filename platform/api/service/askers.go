package service

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/justinas/alice"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/middleware"
)

// askersAddress is only for other apps. The gateway sends no visitor to it.
const askersAddress = ":8002"

// Asked is an App that others ask for data, such as Family.
type Asked interface {
	// RoutesForApps adds what the apps that need this one may ask, through
	// SignedIn: each of them signs in with a key of its own.
	RoutesForApps(r *gate.Router)
}

// readAskerKeys reads the key of each app that may ask the one called name, such
// as KEY_FROM_FOOD. An app without a key can't ask anything.
func readAskerKeys(
	name string, env func(string) string,
) (map[string]string, error) {
	keys := map[string]string{}
	for _, asker := range access.AskersOf(name) {
		variable := "KEY_FROM_" + strings.ToUpper(asker)
		key := env(variable)
		if key == "" {
			continue
		}
		if len(key) < minKeyLength {
			return nil, fmt.Errorf("%w: %s", errWeakAskerKey, variable)
		}
		if slices.Contains(slices.Collect(maps.Values(keys)), key) {
			return nil, fmt.Errorf("%w: %s", errSameAskerKey, variable)
		}
		keys[asker] = key
	}
	return keys, nil
}

// askers finds out which app asks, by its key. It is empty when none may.
type askers map[string]string

// TemplateAccess puts the app on the context, or answers that it isn't known.
func (a askers) TemplateAccess(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		asker := a.byKey(r.Header.Get("Authorization"))
		if asker == "" {
			http.Error(w, "only for apps that need this one", http.StatusUnauthorized)
			return
		}
		//nolint:exhaustruct // an app has no more than a name
		user := domain.User{ID: asker, Role: domain.RoleService}
		next(w, r.WithContext(
			context.WithValue(r.Context(), constants.UserContextKey, user),
		))
	}
}

func (a askers) byKey(authorization string) string {
	found := ""
	for asker, key := range a {
		want := []byte("Bearer " + key)
		if subtle.ConstantTimeCompare([]byte(authorization), want) == 1 {
			found = asker
		}
	}
	return found
}

func askersHandler(
	name string, app Asked, keys map[string]string, logger *slog.Logger,
) http.Handler {
	mux := http.NewServeMux()
	app.RoutesForApps(gate.New(mux, logger, askers(keys), access.Of(name)))
	return alice.New(middleware.Minimal(logger)...).
		Append(middleware.MaxBodyBytes(maxBodyBytes)).Then(mux)
}
