package factory_test

import (
	"context"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/platform/factory"
)

type sentMail struct{ to, subject, body string }

type mailbox struct {
	mu   sync.Mutex
	sent []sentMail
}

func (m *mailbox) send(to, subject, body string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to, subject, body})
}

func (m *mailbox) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// reporterEnv is one app that files a report and moves tasks, mailing into box.
func reporterEnv(
	t *testing.T,
	email string,
) (factoryv1connect.TaskServiceClient, factoryv1connect.ReportServiceClient, *mailbox) {
	t.Helper()
	box := &mailbox{mu: sync.Mutex{}, sent: nil}
	app := newAppWith(true, constants.ChannelBrowser, factory.WithReporterMail(
		func(context.Context, string) (string, error) { return email, nil },
		box.send,
	))
	tr := newTransport(t, app)
	return factoryv1connect.NewTaskServiceClient(connect.NewClient(tr)),
		factoryv1connect.NewReportServiceClient(connect.NewClient(tr)), box
}

func reportedTask(
	t *testing.T,
	r factoryv1connect.ReportServiceClient,
) string {
	t.Helper()
	resp, err := report(t, r, &factoryv1.ReportProblemRequest{
		Kind: factoryv1.ReportKind_REPORT_KIND_BUG, Text: "it broke",
	})
	require.NoError(t, err)
	return resp.TaskId
}

func TestReporterIsEmailedOnceWhenTheirTaskIsDone(t *testing.T) {
	tasks, reports, box := reporterEnv(t, "reporter@example.com")
	id := reportedTask(t, reports)

	_, err := move(tasks, id, factoryv1.TaskStatus_TASK_STATUS_TESTING)
	require.NoError(t, err)
	assert.Equal(t, 0, box.count(), "Testing is not Done")

	_, err = move(tasks, id, factoryv1.TaskStatus_TASK_STATUS_DONE)
	require.NoError(t, err)
	require.Equal(t, 1, box.count())
	assert.Equal(t, "reporter@example.com", box.sent[0].to)
	assert.Contains(t, box.sent[0].subject, "it broke")
	assert.NotNil(t, storedTask(t, id).notifiedAt)

	// Reopened and done again: told once only.
	_, err = move(tasks, id, factoryv1.TaskStatus_TASK_STATUS_BACKLOG)
	require.NoError(t, err)
	_, err = move(tasks, id, factoryv1.TaskStatus_TASK_STATUS_DONE)
	require.NoError(t, err)
	assert.Equal(t, 1, box.count())
}

func TestNoEmailForATaskWithoutAReporter(t *testing.T) {
	tasks, _, box := reporterEnv(t, "reporter@example.com")
	created, err := tasks.CreateTask(context.Background(), &factoryv1.CreateTaskRequest{
		Title: "plain", Body: "no reporter", RepoId: seededRepoID(t),
	})
	require.NoError(t, err)

	_, err = move(tasks, created.Task.Id, factoryv1.TaskStatus_TASK_STATUS_DONE)
	require.NoError(t, err)
	assert.Equal(t, 0, box.count())
}

func TestNoEmailWhenTheReporterHasNoAddress(t *testing.T) {
	tasks, reports, box := reporterEnv(t, "")
	id := reportedTask(t, reports)

	_, err := move(tasks, id, factoryv1.TaskStatus_TASK_STATUS_DONE)
	require.NoError(t, err)
	assert.Equal(t, 0, box.count())
}
