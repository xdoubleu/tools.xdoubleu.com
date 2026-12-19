package runner

import (
	"context"
	"errors"
	"time"

	"tools.xdoubleu.com/wardcase/vm"
)

// What the host injects into a job run: the sandbox, the egress proxy's routes
// and the harness adapters are wardcase's (docs/engineering/wardcase.md).
type (
	Sandbox         = vm.Sandbox
	SandboxSession  = vm.SandboxSession
	SessionSandbox  = vm.SessionSandbox
	SandboxSpec     = vm.SandboxSpec
	ProxyListener   = vm.ProxyListener
	Execer          = vm.Execer
	MCPServer       = vm.MCPServer
	CredentialRoute = vm.CredentialRoute
	Harness         = vm.Harness
	ClaudeCode      = vm.ClaudeCode
	OpenCode        = vm.OpenCode
)

const (
	HarnessClaudeCode = vm.HarnessClaudeCode
	HarnessOpenCode   = vm.HarnessOpenCode
	MCPServersEnv     = vm.MCPServersEnv
	CredentialsEnv    = vm.CredentialsEnv

	SandboxOutcomePath    = vm.SandboxOutcomePath
	SandboxSessionDir     = vm.SandboxSessionDir
	CredentialPlaceholder = vm.CredentialPlaceholder
)

// ValidModel reports whether model is a usable OpenRouter model id.
func ValidModel(model string) bool { return vm.ValidModel(model) }

// DefaultBotEmail is the address commits carry until `config bot-email` sets the
// factory App's. It is on a reserved domain, so it matches no GitHub account.
const DefaultBotEmail = "factory-bot@users.invalid"

// Activity counts the jobs running now on the host.
type Activity interface {
	// Reconcile lowers the count of running jobs to live and returns how many it
	// dropped.
	Reconcile(live int) int
	Begin() error
	End()
	BeginVM()
	EndVM()
}

// Secret names a job's prod-pentest test account is given from, only to that
// routine's job.
const (
	SecretPentestEmail    = "pentest-email"
	SecretPentestPassword = "pentest-password"
	SecretPentestTOTP     = "pentest-totp"
)

// PentestEnv maps each pentest secret to the env var the routine's job reads it from.
func PentestEnv() map[string]string {
	return map[string]string{ //nolint:gosec // env var names, not credentials
		SecretPentestEmail:    "PENTEST_EMAIL",
		SecretPentestPassword: "PENTEST_PASSWORD",
		SecretPentestTOTP:     "PENTEST_TOTP_SECRET",
	}
}

// ErrRevoked ends the daemon: the server no longer accepts its token.
var ErrRevoked = errors.New("device token revoked: pair again with a new code")

// Backoff of a polling loop after a failure.
const (
	MinLoop       = time.Second
	MaxBackoff    = 30 * time.Second
	BackoffFactor = 2
)

// Clock is what a loop waits and reads time with, swapped in tests.
type Clock struct {
	Sleep func(context.Context, time.Duration)
	Now   func() time.Time
}

// SleepCtx waits d or until ctx ends.
func SleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

// Error is a Connect error answered by the server.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return "server: " + e.Code + ": " + e.Message
}

// Unauthenticated reports a rejected device token: the runner was revoked.
func Unauthenticated(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "unauthenticated"
}

func openSession(
	ctx context.Context, box Sandbox, spec SandboxSpec,
) (SandboxSession, error) {
	return vm.OpenSession(ctx, box, spec)
}

// The repo a sandbox without host mounts clones, named in the job's environment.
const (
	EnvRepoURL = vm.EnvRepoURL
	EnvBranch  = vm.EnvBranch
	EnvBase    = vm.EnvBase
)
