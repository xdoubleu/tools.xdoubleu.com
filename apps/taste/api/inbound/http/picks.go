package http

import (
	"context"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	"tools.xdoubleu.com/platform/api/consumption"
)

type picksQuery struct {
	ListQuery

	Domain string `query:"domain" enum:"books,feeds,games,movies,series,podcasts"`
	Track  string `query:"track"  enum:"more,broaden"`
	// Every saved pick, instead of the latest ones.
	Saved bool `query:"saved"`
}

func (h *Handler) picks(ctx context.Context, in *picksQuery) (*answer[Picks], error) {
	sc, err := h.scope(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	picks, run, err := h.svc.Picks.Visible(ctx, sc, in.Domain, in.Track, in.Saved)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	email, err := h.svc.Notify.EmailNewPicks(ctx, sc.User)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Picks]{Body: Picks{
		Run: Run{
			Configured:  h.svc.Profiles.Configured(),
			GeneratedAt: run.GeneratedAt, Pending: run.Pending, LastError: run.Error,
			NextRefreshAt: services.NextRefreshAt(run.RequestedAt),
		},
		Picks: each(picks, pickFrom),
		Email: email,
	}}, nil
}

func (h *Handler) refreshPicks(ctx context.Context, in *ListQuery) (*struct{}, error) {
	sc, err := h.scope(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	if !h.svc.Profiles.Configured() {
		return nil, h.failed(ctx, services.ErrNotConfigured)
	}
	accepted, err := h.svc.Picks.Request(ctx, sc.Subject)
	return nil, h.refreshed(ctx, accepted, err)
}

type emailInput struct {
	Body struct {
		Enabled bool `json:"enabled"`
	}
}

func (h *Handler) setEmail(ctx context.Context, in *emailInput) (*struct{}, error) {
	err := h.svc.Notify.SetEmailNewPicks(ctx, visitor(ctx), in.Body.Enabled)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // there is nothing to answer
}

// PickPath is the address of a pick.
type PickPath struct {
	ListQuery

	ID string `path:"id"`
}

// change does something to a pick, and answers with the pick after.
func (h *Handler) change(
	ctx context.Context,
	in PickPath,
	do func(owner string, pick domain.Recommendation) (*domain.Recommendation, error),
) (*answer[Pick], error) {
	sc, err := h.scope(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	pick, err := h.svc.Picks.Own(ctx, sc, idOf(in.ID).String())
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	pick, err = do(sc.Subject, *pick)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Pick]{Body: pickFrom(*pick)}, nil
}

type feedbackInput struct {
	PickPath

	Body struct {
		Feedback string `json:"feedback" enum:"hit,miss,not_interested,known"`
	}
}

func (h *Handler) setFeedback(
	ctx context.Context,
	in *feedbackInput,
) (*answer[Pick], error) {
	return h.feedback(ctx, in.PickPath, in.Body.Feedback)
}

func (h *Handler) clearFeedback(
	ctx context.Context,
	in *PickPath,
) (*answer[Pick], error) {
	return h.feedback(ctx, *in, domain.FeedbackNone)
}

func (h *Handler) feedback(
	ctx context.Context,
	in PickPath,
	feedback string,
) (*answer[Pick], error) {
	return h.change(ctx, in, func(
		owner string, pick domain.Recommendation,
	) (*domain.Recommendation, error) {
		return h.svc.Picks.SetFeedback(ctx, owner, pick.ID, feedback)
	})
}

func (h *Handler) save(ctx context.Context, in *PickPath) (*answer[Pick], error) {
	return h.setSaved(ctx, *in, true)
}

func (h *Handler) unsave(ctx context.Context, in *PickPath) (*answer[Pick], error) {
	return h.setSaved(ctx, *in, false)
}

func (h *Handler) setSaved(
	ctx context.Context,
	in PickPath,
	saved bool,
) (*answer[Pick], error) {
	return h.change(ctx, in, func(
		owner string, pick domain.Recommendation,
	) (*domain.Recommendation, error) {
		return h.svc.Picks.SetSaved(ctx, owner, pick.ID, saved)
	})
}

func (h *Handler) accept(ctx context.Context, in *PickPath) (*answer[Pick], error) {
	return h.change(ctx, *in, func(
		owner string, pick domain.Recommendation,
	) (*domain.Recommendation, error) {
		return h.svc.Picks.Accept(ctx, owner, pick)
	})
}

type seenInput struct {
	PickPath

	Body struct {
		// From 1 to 5, or 0 for no rating.
		Rating int `json:"rating" minimum:"0" maximum:"5"`
		// A series that was watched a while ago, not today.
		UnknownDate bool `json:"unknownDate"`
	}
}

func (h *Handler) markSeen(ctx context.Context, in *seenInput) (*answer[Pick], error) {
	return h.change(ctx, in.PickPath, func(
		owner string, pick domain.Recommendation,
	) (*domain.Recommendation, error) {
		return h.svc.Picks.MarkSeen(ctx, owner, pick, consumption.Seen(in.Body))
	})
}
