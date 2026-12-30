package alerts

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Rule is a mapping from incoming alerts to destinations.
//
//nolint:lll // struct tags can't wrap
type Rule struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Enabled       bool      `json:"enabled"`
	MatchSource   string    `json:"matchSource"`
	MatchRule     string    `json:"matchRule"`
	MatchSeverity string    `json:"matchSeverity"`
	Destination   string    `json:"destination"           enum:"board,slack,both"`
	TodosHookID   string    `json:"todosHookId,omitempty"`
	Section       string    `json:"section"`
	Labels        []string  `json:"labels"                                        nullable:"false"`
	Priority      int       `json:"priority"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

//nolint:lll // struct tags can't wrap
type RuleFields struct {
	Name          string   `json:"name"`
	Enabled       bool     `json:"enabled,omitempty"`
	MatchSource   string   `json:"matchSource,omitempty"`
	MatchRule     string   `json:"matchRule,omitempty"`
	MatchSeverity string   `json:"matchSeverity,omitempty"`
	Destination   string   `json:"destination"             enum:"board,slack,both"`
	TodosHookID   string   `json:"todosHookId,omitempty"`
	Section       string   `json:"section,omitempty"`
	Labels        []string `json:"labels,omitempty"                                nullable:"false"`
	Priority      int      `json:"priority,omitempty"`
}

func (f RuleFields) input() domain.RuleInput {
	return domain.RuleInput{
		Name: f.Name, Enabled: f.Enabled, MatchSource: f.MatchSource,
		MatchRule: f.MatchRule, MatchSeverity: f.MatchSeverity,
		Destination: f.Destination, TodosHookID: f.TodosHookID,
		Section: f.Section, Labels: f.Labels, Priority: f.Priority,
	}
}

func ruleFrom(r domain.Rule) Rule {
	labels := r.Labels
	if labels == nil {
		labels = []string{}
	}
	return Rule{
		ID: r.ID, Name: r.Name, Enabled: r.Enabled, MatchSource: r.MatchSource,
		MatchRule: r.MatchRule, MatchSeverity: r.MatchSeverity,
		Destination: r.Destination, TodosHookID: r.TodosHookID,
		Section: r.Section, Labels: labels, Priority: r.Priority,
		CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
}

type rulesAnswer struct {
	Body []Rule `nullable:"false"`
}

type ruleAnswer struct{ Body Rule }

type RulePath struct {
	ID string `path:"id"`
}

type newRule struct {
	Body struct {
		RuleFields
		// Chosen by the caller, so sending the same rule again adds nothing.
		ID *uuid.UUID `json:"id,omitempty" format:"uuid"`
	}
}

type changedRule struct {
	RulePath
	Body RuleFields
}

func (a *Alerts) rulesRoutes(api huma.API) {
	huma.Get(api, "/rules", a.listRules)
	huma.Post(api, "/rules", a.createRule, created)
	huma.Put(api, "/rules/{id}", a.updateRule)
	huma.Delete(api, "/rules/{id}", a.deleteRule, noContent)
}

func (a *Alerts) ruleErrors() rest.Errors {
	return rest.NewErrors(a.Logger,
		rest.Status{Err: domain.ErrInvalid, Status: http.StatusUnprocessableEntity},
	)
}

func (a *Alerts) checkedRule(
	ctx context.Context, fields RuleFields,
) (domain.RuleInput, error) {
	in, err := domain.NormalizeRule(fields.input())
	if err != nil {
		return in, err
	}
	if in.TodosHookID != "" {
		id, parseErr := uuid.Parse(in.TodosHookID)
		if parseErr != nil {
			return in, domain.ErrInvalid
		}
		exists, checkErr := a.store.TodoHookExists(ctx, id)
		if checkErr != nil {
			return in, checkErr
		}
		if !exists {
			return in, domain.ErrInvalid
		}
	}
	return in, nil
}

func (a *Alerts) listRules(
	ctx context.Context, _ *struct{},
) (*rulesAnswer, error) {
	rules, err := a.store.ListRules(ctx)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = ruleFrom(r)
	}
	return &rulesAnswer{Body: out}, nil
}

func (a *Alerts) createRule(
	ctx context.Context, in *newRule,
) (*ruleAnswer, error) {
	fields, err := a.checkedRule(ctx, in.Body.RuleFields)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	id := uuid.NullUUID{UUID: uuid.Nil, Valid: false}
	if in.Body.ID != nil {
		id = uuid.NullUUID{UUID: *in.Body.ID, Valid: true}
	}
	rule, err := a.store.CreateRule(ctx, id, fields)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	return &ruleAnswer{Body: ruleFrom(rule)}, nil
}

func (a *Alerts) updateRule(
	ctx context.Context, in *changedRule,
) (*ruleAnswer, error) {
	fields, err := a.checkedRule(ctx, in.Body)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	rule, err := a.store.UpdateRule(ctx, idOf(in.ID), fields)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	return &ruleAnswer{Body: ruleFrom(rule)}, nil
}

func (a *Alerts) deleteRule(ctx context.Context, in *RulePath) (*struct{}, error) {
	if err := a.store.DeleteRule(ctx, idOf(in.ID)); err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
