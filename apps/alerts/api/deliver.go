package alerts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

const (
	outboundTimeout    = 10 * time.Second
	maxResponseBody    = 1 << 20
	maxExternalIDRunes = 200
)

// todosEnvelope is the Todos generic webhook envelope.
type todosEnvelope struct {
	ExternalID  string   `json:"externalId"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Section     string   `json:"section,omitempty"`
	Labels      []string `json:"labels"`
	Priority    int      `json:"priority"`
}

func externalID(event domain.AlertEvent) string {
	raw := event.Source + "|" + event.Rule + "|" + event.Fingerprint
	if utf8.RuneCountInString(raw) <= maxExternalIDRunes {
		return raw
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func sortedLabelPairs(labels map[string]string) string {
	keys := make([]string, 0, len(labels))
	for key := range labels {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = key + "=" + labels[key]
	}
	return strings.Join(pairs, ", ")
}

func todosDescription(event domain.AlertEvent) string {
	lines := []string{
		"Source: " + event.Source,
		"Rule: " + event.Rule,
		"Severity: " + event.Severity,
		"Summary: " + event.Summary,
	}
	if event.Description != "" {
		lines = append(lines, "Description: "+event.Description)
	}
	if event.SourceURL != "" {
		lines = append(lines, "Link: "+event.SourceURL)
	}
	if len(event.Labels) > 0 {
		lines = append(lines, "Labels: "+sortedLabelPairs(event.Labels))
	}
	return strings.Join(lines, "\n")
}

func todosPayload(rule domain.Rule, event domain.AlertEvent) todosEnvelope {
	title := event.Summary
	if title == "" {
		title = event.Rule
	}
	labels := rule.Labels
	if labels == nil {
		labels = []string{}
	}
	return todosEnvelope{
		ExternalID: externalID(event), Title: title,
		Description: todosDescription(event), Section: rule.Section,
		Labels: labels, Priority: rule.Priority,
	}
}

func slackText(event domain.AlertEvent) string {
	header := event.Rule
	if event.Severity != "" {
		header = "[" + event.Severity + "] " + header
	}
	lines := []string{header, "Source: " + event.Source}
	if event.Summary != "" {
		lines = append(lines, "Summary: "+event.Summary)
	}
	if event.SourceURL != "" {
		lines = append(lines, "Link: "+event.SourceURL)
	}
	if len(event.Labels) > 0 {
		lines = append(lines, "Labels: "+sortedLabelPairs(event.Labels))
	}
	return strings.Join(lines, "\n")
}

func (a *Alerts) deliverTodos(
	ctx context.Context, rule domain.Rule, event domain.AlertEvent,
) (string, error) {
	if rule.TodosHookID == "" {
		return "", errors.New("Todos hook is not set") //nolint:staticcheck // contract
	}
	id, err := uuid.Parse(rule.TodosHookID)
	if err != nil {
		return "", errors.New("Todos hook is not set") //nolint:staticcheck // contract
	}
	hook, token, err := a.store.TodoHookWithToken(ctx, id)
	if err != nil {
		return "", fmt.Errorf("todos hook: %w", err)
	}
	body, err := json.Marshal(todosPayload(rule, event))
	if err != nil {
		return "", fmt.Errorf("todos hook: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, outboundTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(
		callCtx, http.MethodPost, hook.URL, bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("todos hook: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.settings.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("todos hook: %w", err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("todos hook returned %s", responseStatus(resp))
	}
	return todosResult(answer), nil
}

func responseStatus(resp *http.Response) string {
	if resp.Status != "" {
		return resp.Status
	}
	return strconv.Itoa(resp.StatusCode)
}

func todosResult(body []byte) string {
	var got struct {
		Created bool `json:"created"`
		Task    *struct {
			Number int `json:"number"`
		} `json:"task"`
	}
	if err := json.Unmarshal(body, &got); err != nil || got.Task == nil {
		return "todos"
	}
	action := "updated"
	if got.Created {
		action = "created"
	}
	return fmt.Sprintf("todos task #%d (%s)", got.Task.Number, action)
}

func (a *Alerts) deliverSlack(
	ctx context.Context, event domain.AlertEvent,
) (string, error) {
	set, err := a.store.SlackSettings(ctx)
	if err != nil {
		return "", fmt.Errorf("slack: %w", err)
	}
	if !set.SlackConfigured || len(set.SlackWebhookSealed) == 0 {
		return "", errors.New("Slack webhook is not set") //nolint:staticcheck // contract
	}
	rawURL, err := a.store.Open(set.SlackWebhookSealed)
	if err != nil {
		return "", errors.New("slack webhook could not be unsealed")
	}
	body, err := json.Marshal(map[string]string{"text": slackText(event)})
	if err != nil {
		return "", fmt.Errorf("slack: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, outboundTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(
		callCtx, http.MethodPost, rawURL, bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("slack: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.settings.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("slack webhook: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("slack webhook returned %s", responseStatus(resp))
	}
	return "slack", nil
}
