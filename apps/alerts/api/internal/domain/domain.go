// Package domain holds the alert bridge types and rules that need nothing else.
package domain

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// DestinationBoard raises alerts in Todos.
	DestinationBoard = "board"
	// DestinationSlack sends alerts to Slack.
	DestinationSlack = "slack"
	// DestinationBoth sends alerts to Todos and Slack.
	DestinationBoth = "both"

	// StatusSent means every destination accepted the alert.
	StatusSent = "sent"
	// StatusFailed means a delivery failed.
	StatusFailed = "failed"
	// StatusIgnored means no rule matched.
	StatusIgnored = "ignored"
)

const (
	maxNameRunes   = 100
	maxMatchRunes  = 200
	maxURLLength   = 2048
	maxTokenLength = 4096
	maxLabels      = 50
	maxLabelRunes  = 100
)

// ErrInvalid marks input that the caller can fix.
var ErrInvalid = errors.New("invalid")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Rule is a mapping from an incoming alert to its destinations.
type Rule struct {
	ID            string
	Name          string
	Enabled       bool
	MatchSource   string
	MatchRule     string
	MatchSeverity string
	Destination   string
	TodosHookID   string
	Section       string
	Labels        []string
	Priority      int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// RuleInput holds the editable fields of a rule.
type RuleInput struct {
	Name          string
	Enabled       bool
	MatchSource   string
	MatchRule     string
	MatchSeverity string
	Destination   string
	TodosHookID   string
	Section       string
	Labels        []string
	Priority      int
}

// TodoHook is a Todos generic webhook endpoint, without its token.
type TodoHook struct {
	ID        string
	Name      string
	URL       string
	CreatedAt time.Time
}

// Settings is the bridge's stored settings. SlackConfigured says whether a
// Slack webhook is sealed in the row.
type Settings struct {
	SlackWebhookSealed []byte
	SlackConfigured    bool
}

// Delivery is one alert's outcome.
type Delivery struct {
	ID          string
	ReceivedAt  time.Time
	Source      string
	Rule        string
	Fingerprint string
	Severity    string
	Summary     string
	SourceURL   string
	Labels      map[string]string
	Destination string
	Status      string
	Error       string
	Result      string
}

// AlertEvent is a firing alert parsed from a sender webhook.
type AlertEvent struct {
	Source      string
	Rule        string
	Fingerprint string
	Severity    string
	Summary     string
	Description string
	SourceURL   string
	Labels      map[string]string
	Status      string
}

// NormalizeRule trims and validates a rule's fields.
func NormalizeRule(in RuleInput) (RuleInput, error) {
	var err error
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, invalid("name is required")
	}
	if utf8.RuneCountInString(in.Name) > maxNameRunes {
		return in, invalid("name is longer than %d characters", maxNameRunes)
	}
	if in, err = normalizeMatches(in); err != nil {
		return in, err
	}
	in.Destination = strings.TrimSpace(in.Destination)
	switch in.Destination {
	case DestinationBoard, DestinationSlack, DestinationBoth:
	default:
		return in, invalid("destination must be board, slack or both")
	}
	in.TodosHookID = strings.TrimSpace(in.TodosHookID)
	if in.TodosHookID != "" {
		if _, err = uuid.Parse(in.TodosHookID); err != nil {
			return in, invalid("todosHookId must be a UUID")
		}
	}
	if (in.Destination == DestinationBoard || in.Destination == DestinationBoth) &&
		in.TodosHookID == "" {
		return in, invalid("todosHookId is required for destination %s", in.Destination)
	}
	in.Section = strings.TrimSpace(in.Section)
	if in.Priority < 0 || in.Priority > 4 {
		return in, invalid("priority must be between 0 and 4")
	}
	if in.Labels, err = normalizeLabels(in.Labels); err != nil {
		return in, err
	}
	return in, nil
}

func normalizeMatches(in RuleInput) (RuleInput, error) {
	fields := []struct {
		name  string
		value *string
	}{
		{"matchSource", &in.MatchSource},
		{"matchRule", &in.MatchRule},
		{"matchSeverity", &in.MatchSeverity},
	}
	for _, field := range fields {
		*field.value = strings.TrimSpace(*field.value)
		if utf8.RuneCountInString(*field.value) > maxMatchRunes {
			return in, invalid(
				"%s is longer than %d characters", field.name, maxMatchRunes,
			)
		}
	}
	return in, nil
}

func normalizeLabels(raw []string) ([]string, error) {
	if len(raw) > maxLabels {
		return nil, invalid("labels has more than %d names", maxLabels)
	}
	labels := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, label := range raw {
		label = strings.TrimSpace(label)
		if label == "" {
			return nil, invalid("labels must not contain empty names")
		}
		if utf8.RuneCountInString(label) > maxLabelRunes {
			return nil, invalid("label is longer than %d characters", maxLabelRunes)
		}
		if seen[label] {
			return nil, invalid("labels must be unique")
		}
		seen[label] = true
		labels = append(labels, label)
	}
	return labels, nil
}

// NormalizeTodoHook validates a Todos hook. On create the token is required; on
// update an empty token keeps the stored one.
func NormalizeTodoHook(
	name, rawURL, token string, creating bool,
) (string, string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "", invalid("name is required")
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return "", "", "", invalid("name is longer than %d characters", maxNameRunes)
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", "", "", invalid("url is required")
	}
	if len(rawURL) > maxURLLength {
		return "", "", "", invalid("url is longer than %d characters", maxURLLength)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", "", "", invalid("url must be an http or https URL")
	}
	token = strings.TrimSpace(token)
	if creating && token == "" {
		return "", "", "", invalid("token is required")
	}
	if len(token) > maxTokenLength {
		return "", "", "", invalid("token is longer than %d characters", maxTokenLength)
	}
	return name, rawURL, token, nil
}

// NormalizeSlackWebhook validates a Slack webhook URL. Empty clears it.
func NormalizeSlackWebhook(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", nil
	}
	if len(rawURL) > maxURLLength {
		return "", invalid("slackWebhookUrl is longer than %d characters", maxURLLength)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" {
		return "", invalid("slackWebhookUrl must be an https URL")
	}
	return rawURL, nil
}

// Specificity counts the match fields a rule sets.
func (r Rule) Specificity() int {
	count := 0
	for _, field := range []string{r.MatchSource, r.MatchRule, r.MatchSeverity} {
		if field != "" {
			count++
		}
	}
	return count
}

// Matches reports whether every non-empty match field equals the event's field,
// ignoring case.
func (r Rule) Matches(event AlertEvent) bool {
	if r.MatchSource != "" && !strings.EqualFold(r.MatchSource, event.Source) {
		return false
	}
	if r.MatchRule != "" && !strings.EqualFold(r.MatchRule, event.Rule) {
		return false
	}
	if r.MatchSeverity != "" && !strings.EqualFold(r.MatchSeverity, event.Severity) {
		return false
	}
	return true
}
