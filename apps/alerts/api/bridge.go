package alerts

import (
	"context"
	"strings"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/platform/api/push"
)

// matchedRule picks the most specific enabled rule for event. Ties go to the
// earliest created rule, then the smallest id.
func matchedRule(rules []domain.Rule, event domain.AlertEvent) (domain.Rule, bool) {
	var (
		best      domain.Rule
		bestScore = -1
		found     bool
	)
	for _, rule := range rules {
		if !rule.Enabled || !rule.Matches(event) {
			continue
		}
		score := rule.Specificity()
		if !found || score > bestScore ||
			(score == bestScore && earlier(rule, best)) {
			best, bestScore, found = rule, score, true
		}
	}
	return best, found
}

func earlier(a, b domain.Rule) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return a.ID < b.ID
}

func (a *Alerts) pushUrgent(
	ctx context.Context, event domain.AlertEvent,
) (bool, error) {
	if a.push == nil || event.Severity != "critical" {
		return false, nil
	}
	title := event.Summary
	if title == "" {
		title = event.Rule
	}
	_, err := a.push.NotifyAll(ctx, push.Notification{
		Title: "Urgent: " + title,
		Body:  slackText(event),
		URL:   webURL,
		Tag:   "alert-" + event.Fingerprint,
	})
	return true, err
}

// processEvent matches one firing alert and records exactly one delivery.
func (a *Alerts) processEvent(
	ctx context.Context, event domain.AlertEvent,
) (domain.Delivery, error) {
	labels := event.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	rules, err := a.store.ListEnabledRules(ctx)
	if err != nil {
		return domain.Delivery{}, err
	}
	rule, ok := matchedRule(rules, event)
	if !ok {
		var d domain.Delivery
		d.Source, d.Rule, d.Fingerprint = event.Source, event.Rule, event.Fingerprint
		d.Severity, d.Summary = event.Severity, event.Summary
		d.SourceURL, d.Labels = event.SourceURL, labels
		d.Status, d.Error, d.Result = domain.StatusIgnored, "no matching rule", ""
		return a.store.InsertDelivery(ctx, d)
	}
	results := []string{}
	errs := []string{}
	if rule.Destination == domain.DestinationBoard ||
		rule.Destination == domain.DestinationBoth {
		result, sendErr := a.deliverTodos(ctx, rule, event)
		if sendErr != nil {
			errs = append(errs, sendErr.Error())
		} else {
			results = append(results, result)
		}
	}
	if rule.Destination == domain.DestinationSlack ||
		rule.Destination == domain.DestinationBoth {
		result, sendErr := a.deliverSlack(ctx, event)
		if sendErr != nil {
			errs = append(errs, sendErr.Error())
		} else {
			results = append(results, result)
		}
	}
	if pushed, sendErr := a.pushUrgent(ctx, event); sendErr != nil {
		errs = append(errs, sendErr.Error())
	} else if pushed {
		results = append(results, "push")
	}
	status := domain.StatusSent
	if len(errs) > 0 {
		status = domain.StatusFailed
	}
	var d domain.Delivery
	d.Source, d.Rule, d.Fingerprint = event.Source, event.Rule, event.Fingerprint
	d.Severity, d.Summary, d.SourceURL = event.Severity, event.Summary, event.SourceURL
	d.Labels, d.Destination, d.Status = labels, rule.Destination, status
	d.Error, d.Result = strings.Join(errs, "; "), strings.Join(results, "; ")
	return a.store.InsertDelivery(ctx, d)
}
