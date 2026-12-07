package runner

import (
	"context"

	"tools.xdoubleu.com/wardcase/vm"
)

// The job VM, its egress proxy and the harness adapters live in wardcase
// (docs/adr-0055); these names keep the runner's own.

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
	SandboxOutcomePath    = vm.SandboxOutcomePath
	SandboxSessionDir     = vm.SandboxSessionDir
	HarnessClaudeCode     = vm.HarnessClaudeCode
	HarnessOpenCode       = vm.HarnessOpenCode
	MCPServersEnv         = vm.MCPServersEnv
	CredentialsEnv        = vm.CredentialsEnv
	CredentialPlaceholder = vm.CredentialPlaceholder
)

func validModel(model string) bool { return vm.ValidModel(model) }

func openSession(
	ctx context.Context, box Sandbox, spec SandboxSpec,
) (SandboxSession, error) {
	return vm.OpenSession(ctx, box, spec)
}
