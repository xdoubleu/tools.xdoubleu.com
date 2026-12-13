package vm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"strings"
	"sync/atomic"

	"google.golang.org/protobuf/types/known/structpb"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/gen/sandboxv1"
)

// osNamePrefix names the sandboxes this backend creates, so a sweep can tell
// them from anyone else's on the gateway.
const osNamePrefix = "wardcase-os-"

// EgressRule lets the sandbox reach one host: the gateway's policy engine, not a
// wardcase proxy route, enforces it (docs/adr-0081).
type EgressRule struct {
	Host string
	Port uint32
	// ReadOnly allows only GET, HEAD and OPTIONS (REST enforcement).
	ReadOnly bool
	// Binaries are the executables that may open the connection, by real path
	// (`git-remote-http`, not the `git-remote-https` symlink).
	Binaries []string
}

// OpenShellSandbox runs jobs in OpenShell sandboxes on the runner's gateway: it
// replaces ContainerSandbox's VM, egress proxy routes and keychain secrets with
// the gateway's containers, network policy and providers.
type OpenShellSandbox struct {
	Client *openshell.Client
	// Image is the job image; it must resolve a non-root user.
	Image string
	// Egress is the network policy; empty means the sandbox has no network.
	Egress []EgressRule
	// Providers are names of gateway providers (`openshell provider create`) whose
	// credentials the gateway swaps in for placeholders; the sandbox never holds
	// the secret.
	Providers []string
	// ReadOnly paths join the policy's read-only set (tool and cache dirs).
	ReadOnly []string

	seq atomic.Uint64
}

type openShellSession struct {
	s    *OpenShellSandbox
	name string
	spec SandboxSpec
	ran  bool
}

// Run implements Sandbox.
func (s *OpenShellSandbox) Run(ctx context.Context, spec SandboxSpec) (int, error) {
	session, err := s.Open(ctx, spec)
	if err != nil {
		return -1, err
	}
	defer session.Close()
	return session.Exec(ctx, spec.Command, spec.Stdin, spec.Log)
}

// Open implements SessionSandbox: it creates the job's sandbox and leaves the
// command to Exec.
func (s *OpenShellSandbox) Open(
	ctx context.Context,
	spec SandboxSpec,
) (SandboxSession, error) {
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	if spec.Proxy != nil {
		// The job's credentials live in that proxy; running without it would
		// silently drop them.
		return nil, errors.New("the OpenShell sandbox takes providers, not an egress proxy")
	}
	name := fmt.Sprintf("%s%s-%d", osNamePrefix, shortID(spec.Env["WARDCASE_RUN"]),
		s.seq.Add(1))
	sbSpec, err := s.sandboxSpec(spec)
	if err != nil {
		return nil, err
	}
	if err = s.Client.Create(ctx, name, sbSpec); err != nil {
		_ = s.Client.Delete(context.WithoutCancel(ctx), name)
		return nil, err
	}
	return &openShellSession{s: s, name: name, spec: spec, ran: false}, nil
}

func (s *OpenShellSandbox) sandboxSpec(spec SandboxSpec) (*pb.SandboxSpec, error) {
	mounts := []any{
		bindMount(spec.CloneDir, SandboxCloneDir, false),
		bindMount(spec.OutcomeDir, path.Dir(SandboxOutcomePath), false),
		bindMount(spec.SessionDir, SandboxSessionDir, false),
	}
	readWrite := []string{SandboxCloneDir, path.Dir(SandboxOutcomePath), SandboxSessionDir}
	readOnly := append([]string{
		"/bin", "/usr", "/lib", "/etc", "/proc", "/dev/urandom",
	}, s.ReadOnly...)
	for _, m := range spec.Mounts {
		mounts = append(mounts, bindMount(m.Source, m.Target, m.ReadOnly))
		if m.ReadOnly {
			readOnly = append(readOnly, m.Target)
		} else {
			readWrite = append(readWrite, m.Target)
		}
	}
	// The gateway forwards only the block keyed by its active driver.
	cfg, err := structpb.NewStruct(map[string]any{
		"docker": map[string]any{"mounts": mounts},
	})
	if err != nil {
		return nil, err
	}
	return &pb.SandboxSpec{
		Environment: maps.Clone(spec.Env),
		Providers:   s.Providers,
		Template: &pb.SandboxTemplate{
			Image:        s.Image,
			DriverConfig: cfg,
		},
		Policy: &sandboxv1.SandboxPolicy{
			Version: 1,
			Filesystem: &sandboxv1.FilesystemPolicy{
				IncludeWorkdir: true,
				ReadOnly:       readOnly,
				ReadWrite:      append(readWrite, "/tmp", "/dev/null"),
			},
			Landlock:        &sandboxv1.LandlockPolicy{Compatibility: "best_effort"},
			NetworkPolicies: s.networkPolicies(),
		},
	}, nil
}

func bindMount(source, target string, readOnly bool) map[string]any {
	return map[string]any{
		"type": "bind", "source": source, "target": target, "read_only": readOnly,
	}
}

func (s *OpenShellSandbox) networkPolicies() map[string]*sandboxv1.NetworkPolicyRule {
	rules := make(map[string]*sandboxv1.NetworkPolicyRule, len(s.Egress))
	for _, e := range s.Egress {
		ep := &sandboxv1.NetworkEndpoint{Host: e.Host, Port: e.Port}
		if e.ReadOnly {
			ep.Protocol = "rest"
			ep.Enforcement = sandboxv1.NetworkEnforcementMode_NETWORK_ENFORCEMENT_MODE_ENFORCE
			ep.Access = sandboxv1.NetworkAccessPreset_NETWORK_ACCESS_PRESET_READ_ONLY
		}
		rule := &sandboxv1.NetworkPolicyRule{
			Name:      e.Host,
			Endpoints: []*sandboxv1.NetworkEndpoint{ep},
		}
		for _, b := range e.Binaries {
			rule.Binaries = append(rule.Binaries, &sandboxv1.NetworkBinary{Path: b})
		}
		rules[strings.NewReplacer(".", "_", "-", "_").Replace(e.Host)] = rule
	}
	return rules
}

// setupScript runs before the first command: the clone belongs to another uid on
// the host, so git must be told to trust it.
func (v *openShellSession) setupScript() string {
	script := "mkdir -p \"$HOME\"\n" +
		"git config --global --add safe.directory " + SandboxCloneDir + "\n"
	for _, m := range v.spec.Mounts {
		script += "git config --global --add safe.directory '" +
			strings.ReplaceAll(m.Target, "'", `'\''`) + "'\n"
	}
	return script
}

// Exec implements SandboxSession.
func (v *openShellSession) Exec(
	ctx context.Context,
	command []string,
	stdin string,
	log io.Writer,
) (int, error) {
	if len(command) == 0 {
		return -1, errors.New("no command to run")
	}
	script := ""
	if !v.ran {
		script = v.setupScript()
	}
	argv := append([]string{"sh", "-c", script + `exec "$@"`, "sh"}, command...)
	code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
		Command: argv, Workdir: SandboxCloneDir, Env: nil, Stdin: stdin, Timeout: 0,
	}, log, log)
	v.ran = v.ran || (err == nil && code == 0)
	return code, err
}

// Close implements SandboxSession.
func (v *openShellSession) Close() {
	_ = v.s.Client.Delete(context.Background(), v.name)
}

var (
	_ SessionSandbox = (*OpenShellSandbox)(nil)
	_ SandboxSession = (*openShellSession)(nil)
)
