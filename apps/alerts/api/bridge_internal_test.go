package alerts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/platform/api/push"
)

func TestExternalIDShortAndHashed(t *testing.T) {
	event := domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "prometheus", Rule: "HighCPU", Fingerprint: "fp",
	}
	assert.Equal(t, "prometheus|HighCPU|fp", externalID(event))
	event.Fingerprint = strings.Repeat("x", 300)
	sum := sha256.Sum256([]byte(
		"prometheus|HighCPU|" + event.Fingerprint,
	))
	assert.Equal(t, hex.EncodeToString(sum[:]), externalID(event))
}

func TestEnvelopesAndText(t *testing.T) {
	event := domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "s", Rule: "r", Summary: "", Severity: "",
		Labels: map[string]string{"b": "2", "a": "1"},
	}
	assert.Equal(t,
		"Source: s\nRule: r\nSeverity: \nSummary: \nLabels: a=1, b=2",
		todosDescription(event))
	assert.Equal(t, "r\nSource: s\nLabels: a=1, b=2", alertText(event))
	payload := todosPayload(domain.Rule{ //nolint:exhaustruct // partial fixture
		Section: "", Labels: nil, Priority: 2,
	}, event)
	assert.Equal(t, "r", payload.Title)
	assert.Empty(t, payload.Section)
	assert.Equal(t, []string{}, payload.Labels)
	assert.Equal(t, 2, payload.Priority)

	full := domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "s", Rule: "r", Summary: "sum", Severity: "critical",
		Description: "desc", SourceURL: "https://x",
	}
	assert.Contains(t, todosDescription(full), "Description: desc\nLink: https://x")
	assert.Equal(t, "[critical] r\nSource: s\nSummary: sum\nLink: https://x",
		alertText(full))
}

func TestTodosResultParsing(t *testing.T) {
	assert.Equal(t, "todos task #42 (created)",
		todosResult([]byte(`{"created":true,"task":{"number":42}}`)))
	assert.Equal(t, "todos task #7 (updated)",
		todosResult([]byte(`{"created":false,"task":{"number":7}}`)))
	assert.Equal(t, "todos", todosResult([]byte(`{"created":true}`)))
	assert.Equal(t, "todos", todosResult([]byte("bad")))
}

func TestMatchedRuleSpecificityAndTie(t *testing.T) {
	now := time.Now().UTC()
	rules := []domain.Rule{
		{ //nolint:exhaustruct // fixture
			ID: "b", Enabled: true, MatchSource: "s", CreatedAt: now,
		},
		{ //nolint:exhaustruct // fixture
			ID: "a", Enabled: true, MatchSource: "s", CreatedAt: now,
		},
		{ //nolint:exhaustruct // fixture
			ID: "c", Enabled: true, MatchSource: "s", MatchRule: "r",
			CreatedAt: now,
		},
		{ //nolint:exhaustruct // fixture
			ID: "d", Enabled: false, MatchSource: "s", MatchRule: "r",
			MatchSeverity: "e", CreatedAt: now,
		},
	}
	got, ok := matchedRule(rules, domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "S", Rule: "R", Severity: "E",
	})
	assert.True(t, ok)
	assert.Equal(t, "c", got.ID)

	got, ok = matchedRule(rules, domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "s", Rule: "other",
	})
	assert.True(t, ok)
	assert.Equal(t, "a", got.ID, "tie goes to smallest id")

	_, ok = matchedRule(rules, domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "other",
	})
	assert.False(t, ok)
}

func TestParsedEvents(t *testing.T) {
	events := alertmanagerEvents(alertmanagerBody{
		Alerts: []alertmanagerAlert{{ //nolint:exhaustruct // fixture
			Status:      "firing",
			Labels:      map[string]string{"rule": "R", "severity": "warn"},
			Annotations: map[string]string{"summary": "s", "description": "d"},
			Fingerprint: "f", GeneratorURL: "u",
		}}})
	assert.Len(t, events, 1)
	assert.Equal(t, "prometheus", events[0].Source)
	assert.Equal(t, "R", events[0].Rule)
	assert.Equal(t, "s", events[0].Summary)
	assert.Equal(t, "d", events[0].Description)
	assert.Equal(t, "u", events[0].SourceURL)

	sentry := sentryEvents(sentryBody{ //nolint:exhaustruct // partial fixture
		Action: "triggered",
	})
	assert.Empty(t, sentry)

	posthog := posthogEvents(posthogBody{ //nolint:exhaustruct // partial fixture
		Rule: "R", Severity: "warn", Summary: "S",
		Annotations: map[string]string{"description": "D"},
		Source:      "https://posthog/x",
	})
	assert.Len(t, posthog, 1)
	assert.Equal(t, "posthog", posthog[0].Source)
	assert.Equal(t, "https://posthog/x", posthog[0].SourceURL)
	assert.Equal(t, "D", posthog[0].Description)
	assert.Len(t, posthog[0].Fingerprint, 16)
}

type fakePush struct {
	sent []push.Notification
	err  error
}

func (f *fakePush) NotifyAll(
	_ context.Context, n push.Notification,
) (int, error) {
	f.sent = append(f.sent, n)
	return 1, f.err
}

func TestPushUrgentSendsCriticalAlert(t *testing.T) {
	fake := &fakePush{sent: nil, err: nil}
	a := &Alerts{ //nolint:exhaustruct // only push is used
		push: fake,
	}
	event := domain.AlertEvent{ //nolint:exhaustruct // fixture
		Source: "prometheus", Rule: "Down", Summary: "Server down",
		Severity: "critical", Fingerprint: "fp1",
	}
	pushed, err := a.pushUrgent(context.Background(), event)
	require.NoError(t, err)
	assert.True(t, pushed)
	require.Len(t, fake.sent, 1)
	assert.Equal(t, "Urgent: Server down", fake.sent[0].Title)
	assert.Contains(t, fake.sent[0].Body, "Source: prometheus")
	assert.Equal(t, "alert-fp1", fake.sent[0].Tag)
	assert.Equal(t, webURL, fake.sent[0].URL)

	fake.err = errors.New("down")
	_, err = a.pushUrgent(context.Background(), event)
	assert.ErrorContains(t, err, "down")

	warn := event
	warn.Severity = "warning"
	pushed, err = a.pushUrgent(context.Background(), warn)
	require.NoError(t, err)
	assert.False(t, pushed)

	none := &Alerts{} //nolint:exhaustruct // no push service
	pushed, err = none.pushUrgent(context.Background(), event)
	require.NoError(t, err)
	assert.False(t, pushed)
}
