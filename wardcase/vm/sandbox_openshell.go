package vm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/gen/sandboxv1"
)

// osNamePrefix names the sandboxes this backend creates, so a sweep can tell
// them from anyone else's on the gateway.
const osNamePrefix = "wco-"

// Where the stage and a mounted directory are uploaded before they are unpacked.
const (
	stageArchive = "/tmp/stage.tar"
	mountArchive = "/tmp/mount.tar"
)

// anyBinary lets every executable open the connection.
const anyBinary = "/**"

// osIDLen keeps a name within the gateway's 19 characters: the prefix, this many
// of the run id, a dash and the sequence number.
const osIDLen = 8

// EgressRule lets the sandbox reach one host: the gateway's policy engine, not a
// wardcase proxy route, enforces it (docs/engineering/factory.md).
type EgressRule struct {
	Host string
	Port uint32
	// ReadOnly allows only GET, HEAD and OPTIONS (REST enforcement).
	ReadOnly bool
	// Inspect enforces REST rules with full access: a host that receives a
	// provider credential must be inspected, not just connected to.
	Inspect bool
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
	// NixStoreMax is the size of /nix, in bytes, above which a session collects
	// garbage; zero is the default.
	NixStoreMax int64
	// ReadOnly paths join the policy's read-only set (tool and cache dirs).
	ReadOnly []string
	// BoardTools are the board tool names (globs) a job may call; empty allows
	// every tool.
	BoardTools []string

	seq atomic.Uint64
	// live holds the names of the sandboxes this process has open, which a sweep
	// leaves alone.
	live sync.Map
}

type openShellSession struct {
	s         *OpenShellSandbox
	name      string
	spec      SandboxSpec
	ran       bool
	proxyURL  string
	stopProxy func()
	secrets   *jobSecrets
	// staged is the head the sandbox's clone and the host clone last agreed on.
	staged string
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
	if spec.Env[EnvRepoURL] == "" || spec.Env[EnvBranch] == "" {
		return nil, errNoRepo
	}
	for _, m := range spec.Mounts {
		if !m.ReadOnly || !strings.HasPrefix(m.Target, MarketplacesRoot+"/") {
			return nil, errors.New("the OpenShell sandbox has no host mounts")
		}
	}
	id := shortID(spec.Env["WARDCASE_RUN"])
	name := fmt.Sprintf("%s%s-%d", osNamePrefix, id[:min(len(id), osIDLen)],
		s.seq.Add(1))
	// The job's credentials live in the host's egress proxy, which only the
	// sandbox's own loopback-bound route reaches: the gateway allows that one
	// address and nothing of the credentials enters the sandbox.
	stopProxy, proxyURL, extra, err := s.listenProxy(spec)
	if err != nil {
		return nil, err
	}
	spec = withProxy(spec, proxyURL)
	s.live.Store(name, true)
	defer func() {
		if err != nil {
			s.live.Delete(name)
		}
	}()
	// The Claude token and the board's token go to providers: the sandbox gets
	// their placeholders, and the proxy keeps only what the git route and caches
	// need.
	spec, secrets, err := s.attachSecrets(ctx, name, spec)
	if err != nil {
		stopProxy()
		return nil, err
	}
	sbSpec, err := s.sandboxSpec(spec, extra, proxyURL)
	if err != nil {
		secrets.close()
		stopProxy()
		return nil, err
	}
	sbSpec.Providers = append(slices.Clone(sbSpec.Providers), secrets.names...)
	if err = s.create(ctx, name, sbSpec); err != nil {
		secrets.close()
		stopProxy()
		return nil, err
	}
	session := &openShellSession{
		s: s, name: name, spec: spec, ran: false, staged: "", stopProxy: stopProxy,
		proxyURL: proxyURL, secrets: secrets,
	}
	if err = session.stage(ctx); err != nil {
		session.Close()
		return nil, err
	}
	if err = session.setup(ctx); err != nil {
		session.Close()
		return nil, err
	}
	return session, nil
}

// startRetries is how often a sandbox that errors on start is deleted and
// created again before the failure is reported.
const startRetries = 2

// create starts the sandbox, deleting it after a failure and, for one that
// errored on start, creating it again.
func (s *OpenShellSandbox) create(
	ctx context.Context,
	name string,
	spec *pb.SandboxSpec,
) error {
	var err error
	for attempt := 0; ; attempt++ {
		if err = s.Client.Create(ctx, name, spec); err == nil {
			return nil
		}
		_ = s.Client.Delete(context.WithoutCancel(ctx), name)
		var phase *openshell.PhaseError
		if attempt >= startRetries || ctx.Err() != nil ||
			!errors.As(err, &phase) || !phase.IsStartError() {
			return err
		}
	}
}

// setupTimeout bounds the setup step, which a cold Nix store makes long.
const setupTimeout = 40 * time.Minute

// SetupError is a sandbox setup that failed before the agent started; its log
// is the setup script's own output.
type SetupError struct {
	Code int
	Log  string
}

func (e *SetupError) Error() string {
	return fmt.Sprintf("sandbox setup exit %d: %s", e.Code, strings.TrimSpace(e.Log))
}

// SetupLog is the output of the failed setup script.
func (e *SetupError) SetupLog() string { return e.Log }

// setup prepares the sandbox before the agent starts: git's trust of the clone,
// the Nix store and the repo's dev shell, so the agent's own command starts warm
// and a failure here is the environment's, not the agent's.
func (v *openShellSession) setup(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, setupTimeout)
	defer cancel()
	script := v.setupScript() +
		nixSetup(nixMount, nixSeed, v.proxyURL, noCollect, false) +
		`exec "$@"`
	var log bytes.Buffer
	code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
		Command: []string{"sh", "-c", script, "sh", noopCommand}, Workdir: SandboxCloneDir,
		Env: nil, Stdin: "", Timeout: 0,
	}, &log, &log)
	if err != nil {
		return err
	}
	if code != 0 {
		return &SetupError{Code: code, Log: tail(log.String(), setupLogMax)}
	}
	v.ran = true
	return nil
}

// noopCommand is what the setup step runs once the shell is ready: it exits 0.
const noopCommand = "true"

// setupLogMax is how much of a failed setup's output the error keeps.
const setupLogMax = 4 << 10

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func (s *OpenShellSandbox) sandboxSpec(
	spec SandboxSpec, extra []EgressRule, proxyURL string,
) (*pb.SandboxSpec, error) {
	readWrite := []string{SandboxCloneDir, path.Dir(SandboxOutcomePath), SandboxSessionDir}
	readOnly := append([]string{
		"/bin", "/usr", "/lib", "/etc", "/proc", "/dev/urandom", nixSeed,
		ClaudeConfigSeed,
	}, s.ReadOnly...)
	return &pb.SandboxSpec{
		Environment: s.environment(spec, proxyURL),
		Providers:   s.Providers,
		Template: &pb.SandboxTemplate{
			Image: s.Image,
		},
		Policy: &sandboxv1.SandboxPolicy{
			Version: 1,
			Filesystem: &sandboxv1.FilesystemPolicy{
				IncludeWorkdir: true,
				ReadOnly:       readOnly,
				ReadWrite:      append(readWrite, jobWritable...),
			},
			Landlock:        &sandboxv1.LandlockPolicy{Compatibility: "best_effort"},
			NetworkPolicies: s.networkPolicies(extra),
		},
	}, nil
}

func (s *OpenShellSandbox) networkPolicies(
	extra []EgressRule,
) map[string]*sandboxv1.NetworkPolicyRule {
	all := append(append([]EgressRule{}, s.Egress...), extra...)
	rules := make(map[string]*sandboxv1.NetworkPolicyRule, len(all))
	for _, e := range all {
		ep := &sandboxv1.NetworkEndpoint{Host: e.Host, Port: e.Port}
		if e.ReadOnly || e.Inspect {
			ep.Protocol = "rest"
			ep.Enforcement = sandboxv1.NetworkEnforcementMode_NETWORK_ENFORCEMENT_MODE_ENFORCE
			ep.Access = sandboxv1.NetworkAccessPreset_NETWORK_ACCESS_PRESET_FULL
			if e.ReadOnly {
				ep.Access = sandboxv1.NetworkAccessPreset_NETWORK_ACCESS_PRESET_READ_ONLY
			}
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
	if log == nil {
		log = io.Discard
	}
	script := ""
	if !v.ran {
		script = v.setupScript()
	}
	// /nix is the sandbox's own: nothing of the store is mounted from the host,
	// so the host keeps no descriptor per path a build looks up.
	script += nixSetup(nixMount, nixSeed, v.proxyURL, noCollect, false)
	argv := append([]string{"sh", "-c", script + `exec "$@"`, "sh"}, command...)
	code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
		Command: argv, Workdir: SandboxCloneDir, Env: nil, Stdin: stdin, Timeout: 0,
	}, log, log)
	v.ran = v.ran || (err == nil && code == 0)
	if err != nil {
		return code, err
	}
	if syncErr := v.syncBack(ctx); syncErr != nil {
		return code, fmt.Errorf("take over the sandbox's work: %w", syncErr)
	}
	return code, nil
}

// stage brings the sandbox's own clone to the host clone's state.
func (v *openShellSession) stage(ctx context.Context) error {
	archive, err := stageIn(ctx, v.spec)
	if err != nil {
		return err
	}
	head, err := hostGit(ctx, v.spec.CloneDir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	var log bytes.Buffer
	env := map[string]string{
		EnvRepoURL: v.spec.Env[EnvRepoURL], EnvBase: v.spec.Env[EnvBase],
		EnvBranch: v.spec.Env[EnvBranch],
	}
	if err = v.upload(ctx, archive, stageArchive); err != nil {
		return err
	}
	if err = v.copyMounts(ctx); err != nil {
		return err
	}
	code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
		Command: []string{"sh", "-c", stageScript}, Workdir: scratchDir, Env: env,
		Stdin: "", Timeout: 0,
	}, &log, &log)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("stage the clone in the sandbox: exit %d: %s", code, log.String())
	}
	v.staged = strings.TrimSpace(string(head))
	return nil
}

// upload writes an archive to dest in chunks the gateway accepts.
func (v *openShellSession) upload(
	ctx context.Context,
	archive []byte,
	dest string,
) error {
	for first := true; len(archive) > 0 || first; first = false {
		n := min(len(archive), stageChunk)
		redirect := ">>"
		if first {
			redirect = ">"
		}
		var log bytes.Buffer
		code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
			Command: []string{"sh", "-c", "cat " + redirect + " " + dest},
			Workdir: scratchDir, Env: nil, Stdin: string(archive[:n]), Timeout: 0,
		}, &log, &log)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("upload to the sandbox: exit %d: %s", code, log.String())
		}
		archive = archive[n:]
	}
	return nil
}

// copyMounts puts each read-only host directory into the sandbox at its target.
func (v *openShellSession) copyMounts(ctx context.Context) error {
	for _, m := range v.spec.Mounts {
		data, err := tarMount(m.Source)
		if err != nil {
			return err
		}
		if err = v.upload(ctx, data, mountArchive); err != nil {
			return err
		}
		var log bytes.Buffer
		script := "mkdir -p '" + m.Target + "' && tar -x -C '" + m.Target +
			"' -f " + mountArchive + " && rm -f " + mountArchive
		code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
			Command: []string{"sh", "-c", script}, Workdir: scratchDir, Env: nil,
			Stdin: "", Timeout: 0,
		}, &log, &log)
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("copy %s into the sandbox: exit %d: %s",
				m.Target, code, log.String())
		}
	}
	return nil
}

// syncBack takes the commits, edits, outcome and session back to the host.
func (v *openShellSession) syncBack(ctx context.Context) error {
	var out, errb bytes.Buffer
	code, err := v.s.Client.Exec(ctx, v.name, openshell.ExecRequest{
		Command: []string{"sh", "-c", syncScript}, Workdir: SandboxCloneDir,
		Env: map[string]string{"WARDCASE_STAGED": v.staged}, Stdin: "", Timeout: 0,
	}, &out, &errb)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("sync exit %d: %s", code, errb.String())
	}
	if err = syncOut(ctx, v.spec, out.Bytes()); err != nil {
		return err
	}
	head, err := hostGit(ctx, v.spec.CloneDir, "rev-parse", "HEAD")
	if err == nil {
		v.staged = strings.TrimSpace(string(head))
	}
	return err
}

// Close implements SandboxSession.
func (v *openShellSession) Close() {
	if v.stopProxy != nil {
		v.stopProxy()
	}
	_ = v.s.Client.Delete(context.Background(), v.name)
	v.s.live.Delete(v.name)
	v.secrets.close()
}

// Check reports whether the gateway answers.
func (s *OpenShellSandbox) Check(ctx context.Context) error {
	if _, err := s.Client.Health(ctx); err != nil {
		return fmt.Errorf("openshell gateway: %w", err)
	}
	return nil
}

// Sweep deletes the gateway's sandboxes of this backend that this process does
// not have open (a crashed runner or a job that never closed), naming them. A
// failure is ignored: the next sweep retries.
func (s *OpenShellSandbox) Sweep(ctx context.Context) []string {
	names, err := s.Client.List(ctx)
	if err != nil {
		return nil
	}
	var removed []string
	for _, name := range names {
		if !strings.HasPrefix(name, osNamePrefix) {
			continue
		}
		if _, open := s.live.Load(name); open {
			continue
		}
		if s.Client.Delete(ctx, name) == nil {
			removed = append(removed, name)
		}
	}
	return removed
}

var (
	_ SessionSandbox = (*OpenShellSandbox)(nil)
	_ SandboxSession = (*openShellSession)(nil)
)

// scratchDir is the sandbox's scratch space.
const scratchDir = "/tmp"

// jobWritable are the paths a job writes besides its own directories: scratch,
// the terminal devices Nix opens for a build, its store and the marketplaces
// copied in at the start.
//
//nolint:gochecknoglobals // a constant table
var jobWritable = []string{
	scratchDir, "/dev/null", "/dev/ptmx", "/dev/pts", "/dev/tty", nixMount,
	MarketplacesRoot,
}

// proxyHost is how a sandbox reaches the Mac: Colima's alias for it. The proxy
// itself listens on the Mac's loopback only.
const proxyHost = "host.docker.internal"

// loopbackListener is a proxy that serves a free port of the host's loopback,
// which the gateway-address Listen of the container backend refuses.
type loopbackListener interface {
	ListenLoopback() (func(), string, error)
}

var _ loopbackListener = (*EgressProxy)(nil)

// listenProxy serves the job's egress proxy on the Mac's loopback and returns
// the URL the sandbox reaches it at and the egress rule that allows just that.
func (s *OpenShellSandbox) listenProxy(
	spec SandboxSpec,
) (func(), string, []EgressRule, error) {
	if spec.Proxy == nil {
		return func() {}, "", nil, nil
	}
	listen := func() (func(), string, error) { return spec.Proxy.Listen("127.0.0.1", 0) }
	if lb, ok := spec.Proxy.(loopbackListener); ok {
		listen = lb.ListenLoopback
	}
	stop, addr, err := listen()
	if err != nil {
		return nil, "", nil, fmt.Errorf("starting the egress proxy: %w", err)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		stop()
		return nil, "", nil, fmt.Errorf("egress proxy address %q: %w", addr, err)
	}
	n, err := strconv.ParseUint(port, 10, 16) // a TCP port
	if err != nil {
		stop()
		return nil, "", nil, fmt.Errorf("egress proxy port %q: %w", port, err)
	}
	rule := EgressRule{
		Host: proxyHost, Port: uint32(n), Inspect: false, ReadOnly: false,
		Binaries: []string{anyBinary},
	}
	return stop, "http://" + proxyHost + ":" + port, []EgressRule{rule}, nil
}

// withProxy points the clone's remote at the proxy's git route when there is one,
// so the sandbox never holds a GitHub credential.
func withProxy(spec SandboxSpec, proxyURL string) SandboxSpec {
	const github = "https://github.com/"
	repo := spec.Env[EnvRepoURL]
	if proxyURL != "" && strings.HasPrefix(repo, github) {
		spec.Env = maps.Clone(spec.Env)
		spec.Env[EnvRepoURL] = proxyURL + "/cred-git/" + strings.TrimPrefix(repo, github)
	}
	return spec
}

// environment is the sandbox's variables: the registry routes and the proxy
// the harness scripts read, then the job's own.
func (s *OpenShellSandbox) environment(
	spec SandboxSpec,
	proxyURL string,
) map[string]string {
	env := (&ContainerSandbox{}).registryEnv(proxyURL) //nolint:exhaustruct // only the env
	env["HOME"] = sandboxHome
	// The caches stay on the sandbox's own disk: /session is synced back to the
	// host and staged in again, and the caches are gigabytes.
	env["GOCACHE"] = scratchDir + "/go-build"
	env["GOMODCACHE"] = scratchDir + "/gomodcache"
	if proxyURL != "" {
		env["WARDCASE_PROXY"] = proxyURL
	}
	maps.Copy(env, spec.Env)
	return env
}
