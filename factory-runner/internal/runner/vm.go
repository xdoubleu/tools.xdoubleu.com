package runner

import (
	"context"

	"tools.xdoubleu.com/wardcase/vm"
)

// The job VM, its egress proxy and the harness adapters live in wardcase
// (docs/adr-0055); these names keep the runner's own.

type (
	SessionSandbox   = vm.SessionSandbox
	ContainerSandbox = vm.ContainerSandbox
	OSExecer         = vm.OSExecer
	EgressConfig     = vm.EgressConfig
	AuditRoutes      = vm.AuditRoutes
	EgressProxy      = vm.EgressProxy
	ProviderRoute    = vm.ProviderRoute
	ClaudeCode       = vm.ClaudeCode
	OpenCode         = vm.OpenCode
)

const (
	SandboxOutcomePath       = vm.SandboxOutcomePath
	SandboxCloneDir          = vm.SandboxCloneDir
	SandboxSessionDir        = vm.SandboxSessionDir
	ContainerVersion         = vm.ContainerVersion
	EgressProxyPort          = vm.EgressProxyPort
	AnthropicURL             = vm.AnthropicURL
	OpenRouterURL            = vm.OpenRouterURL
	ProviderAnthropic        = vm.ProviderAnthropic
	ProviderOpenAICompatible = vm.ProviderOpenAICompatible
	ClaudeConfigSeed         = vm.ClaudeConfigSeed
	CredentialPlaceholder    = vm.CredentialPlaceholder

	containerCLI = vm.ContainerCLI
)

// NewEgressProxy builds the proxy for one job.
func NewEgressProxy(cfg EgressConfig) (*EgressProxy, error) {
	return vm.NewEgressProxy(cfg)
}

func openSession(
	ctx context.Context, box Sandbox, spec SandboxSpec,
) (SandboxSession, error) {
	return vm.OpenSession(ctx, box, spec)
}
