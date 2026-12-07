package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

var (
	errForbiddenRoutines = fmt.Errorf("%w: only the board's own page lists routines",
		services.ErrForbidden)
	errBadRoutine = fmt.Errorf("%w: a routine needs a repo id, a flag and an interval",
		services.ErrInvalid)
)

// scheduleEvery is how often the scheduler looks for due routines.
const scheduleEvery = time.Minute

// Scheduler queues a job for each routine that is due, in this process. A routine
// is due when it is enabled and has no job within its interval, so a Mac that
// slept through several intervals queues one job on waking, and disabling a
// routine stops the next tick from queuing it.
type Scheduler struct {
	Jobs   *services.JobService
	Logger *slog.Logger
	Every  time.Duration
}

// Run queues due routines now and every Every until ctx ends.
func (s Scheduler) Run(ctx context.Context) {
	every := s.Every
	if every <= 0 {
		every = scheduleEvery
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if err := s.Jobs.EnqueueDueRoutines(ctx); err != nil {
			s.Logger.ErrorContext(ctx, "queuing due routines", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// startScheduler runs the scheduler until the returned func is called, which
// waits for it.
func startScheduler(
	ctx context.Context,
	svc *services.Services,
	logger *slog.Logger,
) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Scheduler{Jobs: svc.Jobs, Logger: logger, Every: scheduleEvery}.Run(ctx)
	}()
	return func() { cancel(); <-done }
}

type routineJobJSON struct {
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type routineJSON struct {
	Name            string          `json:"name"`
	RepoID          string          `json:"repoId"`
	Repo            string          `json:"repo"`
	Enabled         bool            `json:"enabled"`
	IntervalMinutes int             `json:"intervalMinutes"`
	UpdatedBy       string          `json:"updatedBy"`
	LastJob         *routineJobJSON `json:"lastJob"`
}

type routineRepoJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type routinesJSON struct {
	Routines []routineJSON     `json:"routines"`
	Repos    []routineRepoJSON `json:"repos"`
}

// routinesAPI is the routines section of the settings page. The services decide
// who may change a routine (the board's own page, not a script), so a request
// from anyone else gets their 403.
type routinesAPI struct {
	svc *services.Services
}

func (a routinesAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /local/routines", a.handle(a.list))
	mux.HandleFunc("PUT /local/routines/{name}", a.handle(a.save))
	mux.HandleFunc("DELETE /local/routines/{name}", a.handle(a.remove))
	mux.HandleFunc("POST /local/routines/{name}/run", a.handle(a.run))
	mux.HandleFunc("POST /local/routines/{name}/stop", a.handle(a.stop))
}

func (a routinesAPI) handle(
	h func(http.ResponseWriter, *http.Request) (any, error),
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		body, err := h(w, r)
		if err != nil {
			w.WriteHeader(routineStatus(err))
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}
}

func routineStatus(err error) int {
	switch {
	case errors.Is(err, services.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, services.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, storage.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, services.ErrInvalid):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (a routinesAPI) list(_ http.ResponseWriter, r *http.Request) (any, error) {
	if !actorFrom(r.Context()).Browser {
		return nil, errForbiddenRoutines
	}
	repos, err := a.svc.Repos.List(r.Context())
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	out := routinesJSON{Routines: []routineJSON{}, Repos: []routineRepoJSON{}}
	for i := range repos {
		name := repos[i].Owner + "/" + repos[i].Name
		names[repos[i].ID] = name
		out.Repos = append(out.Repos, routineRepoJSON{ID: repos[i].ID.String(), Name: name})
	}
	routines, err := a.svc.Jobs.ListRoutines(r.Context())
	if err != nil {
		return nil, err
	}
	for i := range routines {
		rt := &routines[i]
		item := routineJSON{
			Name: rt.Name, RepoID: rt.RepoID.String(), Repo: names[rt.RepoID],
			Enabled: rt.Enabled, IntervalMinutes: rt.IntervalMinutes,
			UpdatedBy: rt.UpdatedBy, LastJob: nil,
		}
		if rt.LastJob != nil {
			item.LastJob = &routineJobJSON{
				Status: string(rt.LastJob.Status), CreatedAt: rt.LastJob.CreatedAt,
			}
		}
		out.Routines = append(out.Routines, item)
	}
	return out, nil
}

func (a routinesAPI) save(w http.ResponseWriter, r *http.Request) (any, error) {
	var body struct {
		RepoID          string `json:"repoId"`
		Enabled         bool   `json:"enabled"`
		IntervalMinutes int    `json:"intervalMinutes"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		return nil, errBadRoutine
	}
	repo, err := uuid.Parse(body.RepoID)
	if err != nil {
		return nil, errBadRoutine
	}
	_, err = a.svc.Jobs.SaveRoutine(r.Context(), actorFrom(r.Context()),
		services.RoutineInput{
			Name: r.PathValue("name"), RepoID: repo,
			Enabled: body.Enabled, IntervalMinutes: body.IntervalMinutes,
		})
	return map[string]bool{"ok": err == nil}, err
}

func (a routinesAPI) remove(_ http.ResponseWriter, r *http.Request) (any, error) {
	err := a.svc.Jobs.DeleteRoutine(
		r.Context(), actorFrom(r.Context()), r.PathValue("name"))
	return map[string]bool{"ok": err == nil}, err
}

func (a routinesAPI) run(_ http.ResponseWriter, r *http.Request) (any, error) {
	_, err := a.svc.Jobs.RunRoutine(
		r.Context(), actorFrom(r.Context()), r.PathValue("name"))
	return map[string]bool{"ok": err == nil}, err
}

func (a routinesAPI) stop(_ http.ResponseWriter, r *http.Request) (any, error) {
	_, err := a.svc.Jobs.StopRoutine(
		r.Context(), actorFrom(r.Context()), r.PathValue("name"))
	return map[string]bool{"ok": err == nil}, err
}
