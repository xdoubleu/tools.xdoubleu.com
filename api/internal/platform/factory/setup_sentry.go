package factory

import (
	"context"

	"github.com/getsentry/sentry-go"

	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

// reportSetupFailure sends a job's sandbox setup failure to Sentry. The
// fingerprint is the cause and the repo, so a recurring problem is one issue
// with a count; the monitoring sweep reads it with the other issues.
func reportSetupFailure(_ context.Context, f services.SetupFailure) {
	sentry.WithScope(func(scope *sentry.Scope) {
		scope.SetLevel(sentry.LevelError)
		scope.SetFingerprint([]string{"factory-setup-failure", f.Cause, f.Repo})
		scope.SetTags(map[string]string{
			"factory.setup_cause": f.Cause,
			"factory.repo":        f.Repo,
		})
		scope.SetContext("factory job", sentry.Context{
			"task": f.Task, "job": f.JobID, "blocked": f.Detail,
		})
		sentry.CaptureMessage("Factory job setup failed: " + f.Cause + " (" + f.Repo + ")")
	})
}
