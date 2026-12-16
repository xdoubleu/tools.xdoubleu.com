package vm

import (
	"context"
	"time"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
)

// FreeSubnets lists the job subnets free of the given `netstat` routes.
func FreeSubnets(routes string, n int) []string {
	var out []string
	for _, p := range freeSubnets(routes, n) {
		out = append(out, p.String())
	}
	return out
}

// NPMInstallScriptForTest is the VM setup step that installs node_modules.
func NPMInstallScriptForTest() string { return npmInstallScript }

// NixScriptForTest is the VM setup step that enters a flake's dev shell, with the
// Nix root and seed moved to directories the test owns.
func NixScriptForTest(s *ContainerSandbox, root, seed, proxyURL string) string {
	return s.nixScriptAt(root, seed, proxyURL)
}

// OpenShellSpecForTest is the gateway request the sandbox builds for spec.
func OpenShellSpecForTest(
	s *OpenShellSandbox,
	spec SandboxSpec,
) (*pb.SandboxSpec, error) {
	return s.sandboxSpec(spec, nil, "")
}

// StageInForTest builds the archive that stages a host clone into a sandbox.
func StageInForTest(ctx context.Context, spec SandboxSpec) ([]byte, error) {
	return stageIn(ctx, spec)
}

// SyncOutForTest takes a sync archive over into the host clone and directories.
func SyncOutForTest(ctx context.Context, spec SandboxSpec, archive []byte) error {
	return syncOut(ctx, spec, archive)
}

// WithProxyForTest points the spec's repo at the proxy's git route.
func WithProxyForTest(spec SandboxSpec, proxyURL string) SandboxSpec {
	return withProxy(spec, proxyURL)
}

// EnvironmentForTest is the environment the OpenShell sandbox gives a job.
func EnvironmentForTest(
	s *OpenShellSandbox,
	spec SandboxSpec,
	proxyURL string,
) map[string]string {
	return s.environment(spec, proxyURL)
}

// JobEgressForTest is the egress a job's own tools get.
func JobEgressForTest() []EgressRule { return jobEgress() }

// JobSandboxForTest is the sandbox for jobs on image over client.
func JobSandboxForTest(c *openshell.Client, image string) *OpenShellSandbox {
	return jobSandbox(c, image)
}

// BoardRefreshForTest sets how often a sandbox looks at its board token, and
// returns the function that restores it.
func BoardRefreshForTest(d time.Duration) func() {
	old := boardRefresh
	boardRefresh = d
	return func() { boardRefresh = old }
}
