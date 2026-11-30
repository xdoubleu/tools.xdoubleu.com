package factory_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
)

// reportClient is a plain user, with no factory access, reporting problems.
func reportClient(t *testing.T) factoryv1connect.ReportServiceClient {
	t.Helper()
	return factoryv1connect.NewReportServiceClient(
		connect.NewClient(newTransport(t, newApp(false, constants.ChannelBrowser))),
	)
}

func report(
	t *testing.T,
	c factoryv1connect.ReportServiceClient,
	req *factoryv1.ReportProblemRequest,
) (*factoryv1.ReportProblemResponse, error) {
	t.Helper()
	return c.ReportProblem(context.Background(), req)
}

type storedReport struct {
	status, title, body, createdBy string
	labels                         []string
	reporter                       *string
	notifiedAt                     *string
}

func storedTask(t *testing.T, ref string) storedReport {
	t.Helper()
	var s storedReport
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT status, title, body, created_by, labels, reporter_id,
			reporter_notified_at::text
		FROM factory.tasks WHERE id = $1`, taskKey(t, ref)).Scan(
		&s.status, &s.title, &s.body, &s.createdBy, &s.labels, &s.reporter,
		&s.notifiedAt))
	return s
}

func TestReportProblemFilesABacklogBugForTheReporter(t *testing.T) {
	c := reportClient(t)
	resp, err := report(t, c, &factoryv1.ReportProblemRequest{
		Kind: factoryv1.ReportKind_REPORT_KIND_BUG,
		Text: "The save button does nothing\nsecond line",
		Context: &factoryv1.ReportContext{
			App: "recipes", Route: "/recipes/1", Trail: []string{"open /recipes", "click save"},
			ReplayUrl: "https://replay.example/1", Viewport: "375x667",
			UserAgent: "Mozilla/5.0", Mobile: true,
		},
	})
	require.NoError(t, err)

	got := storedTask(t, resp.TaskId)
	// A bug normally starts in Ready; a person's report waits in Backlog.
	assert.Equal(t, "backlog", got.status)
	assert.ElementsMatch(t, []string{"bug", "user-report"}, got.labels)
	require.NotNil(t, got.reporter)
	assert.Equal(t, adminID, *got.reporter)
	assert.Nil(t, got.notifiedAt)
	assert.Equal(t, "human:"+adminID, got.createdBy)
	assert.Equal(t, "User report (bug): The save button does nothing", got.title)
	for _, want := range []string{
		"second line", "App: recipes", "Route: /recipes/1", "Mobile: true",
		"Replay: https://replay.example/1", "Viewport: 375x667", "User agent: Mozilla/5.0",
		"1. open /recipes", "1. click save",
	} {
		assert.Contains(t, got.body, want)
	}
}

func TestReportProblemIdeaIsAnEnhancement(t *testing.T) {
	resp, err := report(t, reportClient(t), &factoryv1.ReportProblemRequest{
		Kind: factoryv1.ReportKind_REPORT_KIND_IDEA, Text: "Dark mode please",
	})
	require.NoError(t, err)
	got := storedTask(t, resp.TaskId)
	assert.Equal(t, "backlog", got.status)
	assert.ElementsMatch(t, []string{"enhancement", "user-report"}, got.labels)
	assert.Contains(t, got.body, "Mobile: false")
}

func TestReportProblemRejectsBadInput(t *testing.T) {
	c := reportClient(t)
	for name, req := range map[string]*factoryv1.ReportProblemRequest{
		"no kind":    {Text: "x"},
		"empty text": {Kind: factoryv1.ReportKind_REPORT_KIND_BUG, Text: "  \n "},
		"long text": {
			Kind: factoryv1.ReportKind_REPORT_KIND_BUG, Text: strings.Repeat("x", 4001),
		},
	} {
		_, err := report(t, c, req)
		assert.Equal(t, connect.CodeInvalidArgument, code(err), name)
	}
}

func TestReportProblemCapsTheTrailAndItsEntries(t *testing.T) {
	trail := make([]string, 0, 50)
	for i := range 50 {
		trail = append(trail, fmt.Sprintf("step %d", i))
	}
	trail[49] = strings.Repeat("y", 500)
	resp, err := report(t, reportClient(t), &factoryv1.ReportProblemRequest{
		Kind:    factoryv1.ReportKind_REPORT_KIND_BUG,
		Text:    "long trail",
		Context: &factoryv1.ReportContext{Trail: trail},
	})
	require.NoError(t, err)
	body := storedTask(t, resp.TaskId).body
	assert.Equal(t, 30, strings.Count(body, "\n1. "))
	assert.NotContains(t, body, "step 19\n")
	assert.Contains(t, body, "step 20\n")
	assert.NotContains(t, body, strings.Repeat("y", 201))
}

func TestReportProblemIsRateLimitedPerUser(t *testing.T) {
	c := reportClient(t)
	req := &factoryv1.ReportProblemRequest{
		Kind: factoryv1.ReportKind_REPORT_KIND_IDEA, Text: "again",
	}
	for range 5 {
		_, err := report(t, c, req)
		require.NoError(t, err)
	}
	_, err := report(t, c, req)
	assert.Equal(t, connect.CodeResourceExhausted, code(err))
}
