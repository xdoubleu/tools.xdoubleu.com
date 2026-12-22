package jobloop_test

import (
	"os"
	"testing"
)

// TestMain keeps every test off the host's job environment.
func TestMain(m *testing.M) {
	// Variables a job VM sets would leak into child processes (proxy, git identity).
	for _, k := range []string{
		"WARDCASE_PROXY", "WARDCASE_GATEWAY", "FACTORY_JOB", "WARDCASE_RUN",
		"ANTHROPIC_BASE_URL",
		"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME",
		"GIT_COMMITTER_EMAIL",
	} {
		_ = os.Unsetenv(k)
	}
	// git's fallback identity, so `git var` works on a host with no mail domain.
	_ = os.Setenv("EMAIL", "t@example.com")
	os.Exit(m.Run())
}
