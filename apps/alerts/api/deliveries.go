package alerts

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

// Delivery is one alert's outcome, newest first in the list.
//
//nolint:lll // struct tags can't wrap
type Delivery struct {
	ID          string            `json:"id"`
	ReceivedAt  string            `json:"receivedAt"  format:"date-time"`
	Source      string            `json:"source"`
	Rule        string            `json:"rule"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Summary     string            `json:"summary"`
	SourceURL   string            `json:"sourceUrl"`
	Labels      map[string]string `json:"labels"`
	Destination string            `json:"destination"`
	Status      string            `json:"status"                         enum:"sent,failed,ignored"`
	Error       string            `json:"error"`
	Result      string            `json:"result"`
}

type deliveriesQuery struct {
	Limit int `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

type deliveriesAnswer struct {
	Body []Delivery `nullable:"false"`
}

func deliveryFrom(d domain.Delivery) Delivery {
	labels := d.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	return Delivery{
		ID: d.ID, ReceivedAt: d.ReceivedAt.UTC().Format(time.RFC3339),
		Source: d.Source, Rule: d.Rule, Fingerprint: d.Fingerprint,
		Severity: d.Severity, Summary: d.Summary, SourceURL: d.SourceURL,
		Labels: labels, Destination: d.Destination, Status: d.Status,
		Error: d.Error, Result: d.Result,
	}
}

func (a *Alerts) deliveriesRoutes(api huma.API) {
	huma.Get(api, "/deliveries", a.listDeliveries)
}

func (a *Alerts) listDeliveries(
	ctx context.Context, in *deliveriesQuery,
) (*deliveriesAnswer, error) {
	deliveries, err := a.store.ListDeliveries(ctx, in.Limit)
	if err != nil {
		return nil, a.ruleErrors().Answer(ctx, err)
	}
	out := make([]Delivery, len(deliveries))
	for i, d := range deliveries {
		out[i] = deliveryFrom(d)
	}
	return &deliveriesAnswer{Body: out}, nil
}
