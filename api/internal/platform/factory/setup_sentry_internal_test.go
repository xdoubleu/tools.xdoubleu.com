package factory

import (
	"testing"

	"github.com/getsentry/sentry-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

func TestReportSetupFailureFingerprintsByCauseAndRepo(t *testing.T) {
	tr := &sentry.MockTransport{}
	require.NoError(t, sentry.Init(sentry.ClientOptions{
		Dsn: "https://k@example.com/1", Transport: tr,
	}))
	t.Cleanup(func() { sentry.CurrentHub().BindClient(nil) })

	reportSetupFailure(t.Context(), services.SetupFailure{
		Cause: "empty-node-modules", Repo: "o/r", Task: "T-1", JobID: "j", Detail: "d",
	})

	events := tr.Events()
	require.Len(t, events, 1)
	assert.Equal(t,
		[]string{"factory-setup-failure", "empty-node-modules", "o/r"}, events[0].Fingerprint)
	assert.Equal(t, "empty-node-modules", events[0].Tags["factory.setup_cause"])
}
