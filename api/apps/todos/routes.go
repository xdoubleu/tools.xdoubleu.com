package todos

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/apps/todos/connect"
	"tools.xdoubleu.com/apps/todos/internal/services"
	todosmcp "tools.xdoubleu.com/apps/todos/mcp"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	iapp "tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

func (a *Todos) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			todosv1connect.RegisterTodosServiceHandler(
				s,
				connect.NewHandler(a.services.Todos),
			)
		},
	)
	mux.HandleFunc(
		fmt.Sprintf("POST /%s/quickadd", prefix),
		a.services.Auth.AppAccess(prefix, a.quickAddRoute),
	)
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Todos) RegisterMCPTools(srv *mcp.Server) {
	todosmcp.Register(srv, a.services.Todos)
}

const maxQuickAddBytes = 4 << 10

// quickAddRoute creates a task from a raw-text body, for clients such as an iOS
// Shortcut that cannot speak ConnectRPC. An optional ?today=YYYY-MM-DD sets the
// caller's local date.
func (a *Todos) quickAddRoute(w http.ResponseWriter, r *http.Request) {
	user := contexttools.GetValue[sharedmodels.User](r.Context(), constants.UserContextKey)
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxQuickAddBytes))
	if err != nil {
		http.Error(w, "text too long", http.StatusRequestEntityTooLarge)
		return
	}
	var today time.Time
	if raw := r.URL.Query().Get("today"); raw != "" {
		if today, err = time.Parse(time.DateOnly, raw); err != nil {
			http.Error(w, "today must be YYYY-MM-DD", http.StatusBadRequest)
			return
		}
	}
	task, err := a.services.Todos.QuickAdd(
		r.Context(), user.ID, strings.TrimSpace(string(body)), today,
	)
	if err != nil {
		if errors.Is(err, services.ErrInvalid) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		a.Logger.ErrorContext(r.Context(), "quick add", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = fmt.Fprintln(w, task.Title)
}
