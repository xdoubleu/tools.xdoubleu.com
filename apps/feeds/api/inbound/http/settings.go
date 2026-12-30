package http

import "context"

func (h *Handler) rules(ctx context.Context, _ *struct{}) (*answers[Rule], error) {
	return many(ctx, h, ruleFrom)(h.feeds.ListFilterRules(ctx, visitor(ctx)))
}

type newRule struct {
	Body struct {
		// Without this it goes for all feeds.
		Feed  string `json:"feed,omitempty"`
		Kind  string `json:"kind"           enum:"category,title"`
		Value string `json:"value"                                maxLength:"200"`
	}
}

// addRule also hides the unread items that match already.
func (h *Handler) addRule(ctx context.Context, in *newRule) (*answer[Rule], error) {
	rule, err := h.feeds.CreateFilterRule(
		ctx, visitor(ctx), feedOf(in.Body.Feed), in.Body.Kind, in.Body.Value,
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Rule]{Body: ruleFrom(*rule)}, nil
}

func (h *Handler) removeRule(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.feeds.DeleteFilterRule(ctx, visitor(ctx), idOf(in.ID)))
}

func (h *Handler) suggestedRules(
	ctx context.Context, _ *struct{},
) (*answers[SuggestedRule], error) {
	return many(ctx, h, suggestedRuleFrom)(
		h.feeds.GetFilterRuleSuggestions(ctx, visitor(ctx)))
}

type suggestedRule struct {
	Feed     string `query:"feed"     required:"true"`
	Category string `query:"category" required:"true"`
}

func (h *Handler) dismissRule(
	ctx context.Context, in *suggestedRule,
) (*struct{}, error) {
	return h.done(ctx, h.feeds.DismissFilterRuleSuggestion(
		ctx, visitor(ctx), idOf(in.Feed), in.Category,
	))
}

// suggestedDrops lists the feeds that keep failing, or that the visitor nearly
// always dismisses.
func (h *Handler) suggestedDrops(
	ctx context.Context, _ *struct{},
) (*answers[SuggestedDrop], error) {
	return many(ctx, h, suggestedDropFrom)(
		h.feeds.GetDropSuggestions(ctx, visitor(ctx)))
}

func (h *Handler) dismissDrop(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.feeds.DismissDropSuggestion(ctx, visitor(ctx), idOf(in.ID)))
}

func (h *Handler) settings(
	ctx context.Context, _ *struct{},
) (*answer[Settings], error) {
	daily, err := h.email.DailyEmailEnabled(ctx, visitor(ctx))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	problem, err := h.email.ProblemEmailEnabled(ctx, visitor(ctx))
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[Settings]{Body: Settings{
		DailyEmail:   daily,
		ProblemEmail: problem,
	}}, nil
}

type changedSettings struct{ Body Settings }

func (h *Handler) saveSettings(
	ctx context.Context, in *changedSettings,
) (*struct{}, error) {
	if err := h.email.SetDailyEmail(
		ctx, visitor(ctx), in.Body.DailyEmail,
	); err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return h.done(ctx,
		h.email.SetProblemEmail(ctx, visitor(ctx), in.Body.ProblemEmail))
}
