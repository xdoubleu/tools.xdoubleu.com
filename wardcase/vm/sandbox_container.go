package vm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ContainerVersion is the oldest Apple `container` release with the flags below
// (docs/engineering/factory.md); older releases are refused, newer ones accepted.
const ContainerVersion = "1.6"

const (
	containerMinMajor = 1
	containerMinMinor = 6
)

// containerVersionPattern finds major.minor in `container --version` output.
var containerVersionPattern = regexp.MustCompile(`version (\d+)\.(\d+)\.`)

const (
	ContainerCLI = "container"
	mountFlag    = "--mount"
	// vmNamePrefix names every job VM and its network, so a sweep can tell them
	// from anything else on the host.
	vmNamePrefix = "wardcase-"
	// networkVerb and deleteVerb are the `container` subcommands the VM's network
	// and a container are removed with.
	networkVerb = "network"
	deleteVerb  = "delete"

	// sandboxUser is the non-root user the job runs as.
	sandboxUser = "1000:1000"
	// sandboxHome is a writable home on the tmpfs, as the root is read-only.
	sandboxHome = "/tmp/home"
	// sandboxGoCache and sandboxNPMCache are the read-only registry caches.
	sandboxGoCache  = "/gomodcache"
	sandboxNPMCache = "/npmcache"
	// jobNPMCache is the writable copy npm uses: npm writes to its cache, and both
	// sources are read-only.
	jobNPMCache = "/tmp/npmcache"
	// jobGoBuildCache is the Go build cache; start mounts it VM-local, as every
	// file on the session virtiofs share holds a host file descriptor.
	jobGoBuildCache = SandboxSessionDir + "/go-build"
	// jobGoModCache is the writable module cache, mounted VM-local for the same
	// reason (about 1.5 GB).
	jobGoModCache = SandboxSessionDir + "/gomodcache"

	// imageGoDownloadCache and imageNPMCache are baked into the job image
	// (Containerfile); the root is read-only, so GOMODCACHE is VM-local.
	imageGoDownloadCache = "/opt/gomodcache/cache/download"
	imageNPMCache        = "/opt/npmcache"

	subnetFirst    = 7
	subnetLast     = 250
	subnetAttempts = 5
	cleanupTimeout = 30 * time.Second
	envFilePerm    = 0o600
	envDirPerm     = 0o700
)

// subnetPools are the /16s a job network is taken from, in order, so a VPN that
// holds one (10/8 is common) still leaves another.
//
//nolint:gochecknoglobals // a constant table
var subnetPools = []string{"10.231.%d.0/24", "172.29.%d.0/24", "192.168.%d.0/24"}

// envKeyPattern is a name `container --env-file` reads as a variable.
var envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ProxyListener serves the egress proxy on an address and reports where it bound.
type ProxyListener interface {
	Listen(gateway string, port int) (stop func(), addr string, err error)
}

// Execer runs a host command; ContainerSandbox's only way to touch the host, so
// tests replace it. It returns the exit code, and an error only if the command
// could not run at all.
type Execer interface {
	Exec(ctx context.Context, argv []string, stdin io.Reader, out io.Writer) (int, error)
}

// defaultBinDirs are where Homebrew and the installers put tools; launchd's minimal
// PATH omits them, so the LaunchAgent cannot find `container` without them.
//
//nolint:gochecknoglobals // a constant table
var defaultBinDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// OSExecer runs commands with os/exec.
type OSExecer struct {
	// BinDirs are searched for a command that is not on PATH; empty means the
	// Homebrew and /usr/local locations.
	BinDirs []string
}

// resolve returns the command's path from PATH, else from BinDirs, else name as
// given so the caller's error names it.
func (e OSExecer) resolve(name string) string {
	if p, err := exec.LookPath(name); err == nil || strings.Contains(name, "/") {
		return cmp.Or(p, name)
	}
	dirs := e.BinDirs
	if len(dirs) == 0 {
		dirs = defaultBinDirs
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() &&
			info.Mode()&0o111 != 0 {
			return p
		}
	}
	return name
}

// path is PATH with BinDirs appended, so a tool the command runs itself (colima
// calling limactl) is found under launchd's minimal PATH too.
func (e OSExecer) path() string {
	dirs := e.BinDirs
	if len(dirs) == 0 {
		dirs = defaultBinDirs
	}
	return strings.Join(append([]string{os.Getenv("PATH")}, dirs...),
		string(os.PathListSeparator))
}

// Exec implements Execer.
func (e OSExecer) Exec(
	ctx context.Context,
	argv []string,
	stdin io.Reader,
	out io.Writer,
) (int, error) {
	//nolint:gosec // fixed argv
	cmd := exec.CommandContext(ctx, e.resolve(argv[0]), argv[1:]...)
	cmd.Env = append(os.Environ(), "PATH="+e.path())
	cmd.Stdin = stdin
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, fmt.Errorf("%s: %w", argv[0], err)
	}
	return 0, nil
}

// ContainerSandbox runs each job in its own Apple `container` VM on its own
// host-only network (docs/engineering/factory.md). The VM starts as a placeholder so the host side
// of its network exists, Proxy is served there, and then the job runs in it with
// `container exec`. The job gets the gateway address as WARDCASE_GATEWAY and the
// proxy's bound address as WARDCASE_PROXY.
type ContainerSandbox struct {
	// Image is the job image, built from the Containerfile.
	Image string
	Exec  Execer
	// Proxy, when set, is served on the network's gateway at ProxyPort once the VM
	// runs, and stopped when the job ends. An error ends the job before the agent
	// starts. The one place that listens is also the one that tells the VM where.
	Proxy     ProxyListener
	ProxyPort int
	// GoModCache and NPMCache, when set, are mounted read-only: the VM has no
	// registry access, so the host fills them from the lockfiles.
	GoModCache string
	NPMCache   string
	// NixStore, when set, is a host directory mounted read-write at /nix, shared by
	// the sessions of this host. A checkout with a flake.nix then runs inside its
	// dev shell; the store is garbage-collected when it passes NixStoreMax bytes
	// (default 3 GiB). Empty leaves /nix to the image and ignores flakes.
	NixStore    string
	NixStoreMax int64
	// ImageNix, with NixStore empty, enters the dev shell from the image's own
	// /nix: prebuilt in a -tools image, built in the session for a changed flake,
	// and gone with the container.
	ImageNix bool
	CPUs     string
	Memory   string
	// TempDir holds the per-job env file; empty means os.TempDir().
	TempDir string

	// mu covers choosing a subnet through the VM starting: a network's route
	// exists only once its VM does, so a second job must wait to see it.
	mu sync.Mutex
	// liveMu and live name the VMs this sandbox has open, so Sweep spares a
	// running job's VM. A crashed runner's VMs are not here.
	liveMu sync.Mutex
	live   map[string]struct{}
}

// Check reports whether the `container` CLI is installed at ContainerVersion or newer.
func (s *ContainerSandbox) Check(ctx context.Context) error {
	var out bytes.Buffer
	code, err := s.Exec.Exec(ctx, []string{ContainerCLI, "--version"}, nil, &out)
	if err != nil || code != 0 {
		return fmt.Errorf("the container CLI is not usable: %w", errors.Join(err,
			fmt.Errorf("exit %d: %s", code, strings.TrimSpace(out.String()))))
	}
	if !atLeastContainerVersion(out.String()) {
		return fmt.Errorf("container %s or newer is required, found: %s",
			ContainerVersion, strings.TrimSpace(out.String()))
	}
	return nil
}

func atLeastContainerVersion(out string) bool {
	m := containerVersionPattern.FindStringSubmatch(out)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major != containerMinMajor {
		return major > containerMinMajor
	}
	return minor >= containerMinMinor
}

// Run implements Sandbox.
func (s *ContainerSandbox) Run(ctx context.Context, spec SandboxSpec) (int, error) {
	session, err := s.Open(ctx, spec)
	if err != nil {
		return -1, err
	}
	defer session.Close()
	return session.Exec(ctx, spec.Command, spec.Stdin, spec.Log)
}

// vmSession is a running job VM with its network, proxy and env file.
type vmSession struct {
	s       *ContainerSandbox
	name    string
	envFile string
	// proxyURL is the egress proxy as the VM reaches it; empty means none.
	proxyURL string
	spec     SandboxSpec
	// cleanups run in reverse on Close.
	cleanups []func()
	ran      bool
}

// Open implements SessionSandbox: it starts the VM, its network and egress
// proxy, and leaves the command to Exec.
func (s *ContainerSandbox) Open(
	ctx context.Context,
	spec SandboxSpec,
) (SandboxSession, error) {
	if err := checkSpec(spec); err != nil {
		return nil, err
	}
	name := vmNamePrefix + shortID(spec.Env["WARDCASE_RUN"])
	// A crashed runner may have left these behind.
	s.cleanup(name)
	s.markLive(name)
	v := &vmSession{
		s: s, name: name, envFile: "", proxyURL: "", spec: spec, cleanups: nil,
		ran: false,
	}
	v.cleanups = append(v.cleanups, func() { s.cleanup(name) })

	subnet, err := s.provision(ctx, name, spec)
	if err != nil {
		v.Close()
		return nil, err
	}
	gateway := gatewayOf(subnet)

	proxyURL := ""
	if proxy := cmp.Or(spec.Proxy, s.Proxy); proxy != nil {
		stop, addr, listenErr := proxy.Listen(gateway, s.ProxyPort)
		if listenErr != nil {
			v.Close()
			return nil, fmt.Errorf("starting the egress proxy: %w", listenErr)
		}
		v.cleanups = append(v.cleanups, stop)
		proxyURL = "http://" + addr
	}

	v.proxyURL = proxyURL
	v.envFile, err = s.writeEnvFile(spec.Env, gateway, proxyURL)
	if err != nil {
		v.Close()
		return nil, err
	}
	v.cleanups = append(v.cleanups, func() { _ = os.Remove(v.envFile) })
	return v, nil
}

// Exec implements SandboxSession. Setup runs once, in the first Exec.
func (v *vmSession) Exec(
	ctx context.Context,
	command []string,
	stdin string,
	log io.Writer,
) (int, error) {
	return v.run(ctx, command, strings.NewReader(stdin), log, false)
}

// Attacher is a session that can run a command on the caller's own terminal.
type Attacher interface {
	// Attach runs command with in and out as its terminal; tty gives it a
	// pseudo-terminal, for an interactive agent.
	Attach(
		ctx context.Context, command []string, in io.Reader, out io.Writer, tty bool,
	) (int, error)
}

// Attach implements Attacher.
func (v *vmSession) Attach(
	ctx context.Context,
	command []string,
	in io.Reader,
	out io.Writer,
	tty bool,
) (int, error) {
	return v.run(ctx, command, in, out, tty)
}

func (v *vmSession) run(
	ctx context.Context,
	command []string,
	in io.Reader,
	out io.Writer,
	tty bool,
) (int, error) {
	spec := v.spec
	spec.Command, spec.Log = command, out
	argv := execArgv(v.name, v.envFile, v.s.npmCacheSource(), v.s.nixScript(v.proxyURL),
		!v.ran, tty, spec)
	code, err := v.s.Exec.Exec(ctx, argv, in, out)
	// A first exec that never got going leaves setup to the next one.
	v.ran = v.ran || (err == nil && code == 0)
	return code, err
}

// Close implements SandboxSession.
func (v *vmSession) Close() {
	for i := len(v.cleanups) - 1; i >= 0; i-- {
		v.cleanups[i]()
	}
	v.cleanups = nil
	v.s.markGone(v.name)
}

// checkSpec refuses a spec the VM's command line or env file could not carry
// faithfully, before anything is started.
func checkSpec(spec SandboxSpec) error {
	// The VM and its network are named after the job, and two jobs without a name
	// would collide.
	if spec.Env["WARDCASE_RUN"] == "" {
		return errors.New("the run has no WARDCASE_RUN id")
	}
	for k, v := range spec.Env {
		if k == "WARDCASE_GATEWAY" || k == "WARDCASE_PROXY" {
			return fmt.Errorf("environment variable %q is set by the sandbox", k)
		}
		if !envKeyPattern.MatchString(k) {
			return fmt.Errorf("environment variable name %q is not valid", k)
		}
		if strings.ContainsAny(v, "\n\r") {
			return fmt.Errorf("environment variable %q has a line break", k)
		}
	}
	// A comma would add mount options to the comma-separated --mount value.
	dirs := []string{spec.CloneDir, spec.OutcomeDir, spec.SessionDir}
	for _, m := range spec.Mounts {
		if !path.IsAbs(m.Target) || path.Clean(m.Target) != m.Target {
			return fmt.Errorf("mount target %q is not a clean absolute path", m.Target)
		}
		dirs = append(dirs, m.Source, m.Target)
	}
	for _, dir := range dirs {
		if strings.ContainsAny(dir, ",\n\r") {
			return fmt.Errorf("directory %q cannot be mounted", dir)
		}
	}
	return nil
}

// provision creates the job's host-only network and starts its idle VM. One job
// at a time chooses a subnet, so each sees the routes of the jobs before it.
func (s *ContainerSandbox) provision(
	ctx context.Context,
	name string,
	spec SandboxSpec,
) (netip.Prefix, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subnet, err := s.createNetwork(ctx, name)
	if err != nil {
		return netip.Prefix{}, err
	}
	if err = s.start(ctx, name, spec); err != nil {
		return netip.Prefix{}, err
	}
	return subnet, nil
}

// createNetwork makes the job's host-only network on a subnet no host route
// overlaps: the default pick once collided with the Mac's LAN, and the host then sent
// the gateway's traffic to the router.
func (s *ContainerSandbox) createNetwork(
	ctx context.Context,
	name string,
) (netip.Prefix, error) {
	var routes bytes.Buffer
	if _, err := s.Exec.Exec(ctx, []string{"netstat", "-rn", "-f", "inet"}, nil,
		&routes); err != nil {
		return netip.Prefix{}, fmt.Errorf("reading host routes: %w", err)
	}
	var last string
	for _, subnet := range freeSubnets(routes.String(), subnetAttempts) {
		var out bytes.Buffer
		code, err := s.Exec.Exec(ctx, []string{
			ContainerCLI, networkVerb, "create", "--internal",
			"--subnet", subnet.String(), name,
		}, nil, &out)
		if err != nil {
			return netip.Prefix{}, err
		}
		if code == 0 {
			return subnet, nil
		}
		last = strings.TrimSpace(out.String())
	}
	return netip.Prefix{}, fmt.Errorf("no free subnet for the job network: %s", last)
}

// start runs the placeholder VM: the clone, outcome and session directories are
// its only mounts, its root is read-only and it holds no capabilities.
func (s *ContainerSandbox) start(
	ctx context.Context,
	name string,
	spec SandboxSpec,
) error {
	args := []string{
		ContainerCLI, "run", "--detach", "--rm", "--name", name, "--network", name,
		"--read-only", "--tmpfs", scratchDir, "--cap-drop", "ALL",
		"--user", sandboxUser, "--cpus", orDefault(s.CPUs, "4"),
		"--memory", orDefault(s.Memory, "8G"),
		mountFlag, mount(spec.CloneDir, SandboxCloneDir, false),
		mountFlag, mount(spec.OutcomeDir, path.Dir(SandboxOutcomePath), false),
		mountFlag, mount(spec.SessionDir, SandboxSessionDir, false),
	}
	for _, m := range spec.Mounts {
		args = append(args, mountFlag, mount(m.Source, m.Target, m.ReadOnly))
	}
	if s.NixStore != "" {
		if strings.ContainsAny(s.NixStore, ",\n\r") {
			return fmt.Errorf("directory %q cannot be mounted", s.NixStore)
		}
		args = append(args, mountFlag, mount(s.NixStore, nixMount, false))
	}
	for _, cache := range []struct{ dir, target string }{
		{s.GoModCache, sandboxGoCache}, {s.NPMCache, sandboxNPMCache},
	} {
		if cache.dir == "" {
			continue
		}
		if strings.ContainsAny(cache.dir, ",\n\r") {
			return fmt.Errorf("directory %q cannot be mounted", cache.dir)
		}
		args = append(args, mountFlag, mount(cache.dir, cache.target, true))
	}
	if !spec.SkipInstall {
		for _, dir := range localBuildDirs(spec.CloneDir) {
			args = append(args, "--tmpfs", dir)
		}
	}
	// The Go toolchain's caches hold tens of thousands of small files, and the
	// session dir is a virtiofs share: mount them VM-local, as the npm build
	// output is. They are per-job, so mounting them here loses no reuse.
	for _, dir := range []string{jobGoBuildCache, jobGoModCache} {
		args = append(args, "--tmpfs", dir)
	}
	args = append(args, "--entrypoint", "sleep", s.Image, "infinity")

	var out bytes.Buffer
	code, err := s.Exec.Exec(ctx, args, nil, &out)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("starting the VM: %s", strings.TrimSpace(out.String()))
	}
	return nil
}

// localBuildDirs are the install and build output directories of each npm project
// at the clone's root or one level down, as sandbox paths. They go on VM-local
// tmpfs: on the clone's virtiofs share every file in them holds a host file
// descriptor, tens of thousands for node_modules.
func localBuildDirs(cloneDir string) []string {
	locks, err := filepath.Glob(filepath.Join(cloneDir, "*", "package-lock.json"))
	if err != nil {
		return nil
	}
	if _, err = os.Stat(filepath.Join(cloneDir, "package-lock.json")); err == nil {
		locks = append(locks, filepath.Join(cloneDir, "package-lock.json"))
	}
	var dirs []string
	for _, lock := range locks {
		rel, relErr := filepath.Rel(cloneDir, filepath.Dir(lock))
		if relErr != nil {
			continue
		}
		for _, name := range []string{"node_modules", "dist", "coverage"} {
			dirs = append(dirs, path.Join(SandboxCloneDir, filepath.ToSlash(rel), name))
		}
	}
	slices.Sort(dirs)
	return dirs
}

// execArgv runs the job's setup commands and then its command in the VM. The
// environment goes in a file, never argv, which any process on the Mac can read.
// Setup reads no stdin, so it cannot swallow the prompt meant for the command.
func execArgv(
	name, envFile, npmCache, nix string,
	first, tty bool,
	spec SandboxSpec,
) []string {
	// The clone belongs to another uid on the host, so git must be told to trust it.
	script := "set -e\nmkdir -p \"$HOME\"\n" +
		"git config --global --add safe.directory " + SandboxCloneDir + "\n" +
		bundlerMirrorScript
	for _, m := range spec.Mounts {
		// A target is a clean absolute path; quoted for the shell.
		script += "git config --global --add safe.directory '" +
			strings.ReplaceAll(m.Target, "'", `'\''`) + "'\n"
	}
	script += "[ -d " + jobNPMCache + " ] || cp -R " + npmCache + " " + jobNPMCache +
		" 2>/dev/null || mkdir -p " + jobNPMCache + "\n" + postgresScript
	if first && !spec.SkipInstall {
		script += npmInstallScript
	}
	if nix != "" {
		// The flake's tools (Postgres) exist only inside its dev shell, so the
		// command runs through a wrapper that starts the cluster there.
		script += "pgscript=$(cat <<'PGEOF'\n" + postgresScript + "PGEOF\n)\n" +
			"set -- sh -c \"$pgscript\nexec \\\"\\$@\\\"\" sh \"$@\"\n"
	}
	script += nix + `exec "$@"`
	argv := []string{ContainerCLI, "exec", "--interactive"}
	if tty {
		argv = append(argv, "--tty")
	}
	argv = append(argv, "--env-file", envFile,
		"--user", sandboxUser, "--workdir", SandboxCloneDir, name, "sh", "-c", script, "sh")
	return append(argv, spec.Command...)
}

// bundlerMirrorScript points bundler at the proxy's read-only rubygems route. The
// mirror key is not a valid environment variable name, so `container exec
// --env-file` drops it; bundler reads it from its user config instead.
const bundlerMirrorScript = `if [ -n "$WARDCASE_PROXY" ]; then
mkdir -p "$HOME/.bundle"
printf -- '---\nBUNDLE_MIRROR__HTTPS://RUBYGEMS__ORG/: "%s/rubygems/"\n' \
  "$WARDCASE_PROXY" > "$HOME/.bundle/config"
fi
`

// postgresScript starts a throwaway trust-auth cluster on the tmpfs, reachable as
// postgres@localhost:5432, when the image or the flake's dev shell has Postgres.
// A failure is reported, not fatal. A cluster left by an earlier exec of the same
// job has every non-public schema dropped, so half-migrated state cannot fail the
// next gate.
const postgresScript = `pgbin=$(ls -d /usr/lib/postgresql/*/bin 2>/dev/null | tail -n 1)
if [ -z "$pgbin" ] && command -v initdb >/dev/null 2>&1; then
  pgbin=$(dirname "$(command -v initdb)")
fi
if [ -n "$pgbin" ] && [ ! -d /tmp/pgdata ]; then
  { "$pgbin/initdb" -D /tmp/pgdata -U postgres --auth=trust \
    -E UTF8 --locale=C.UTF-8 >/dev/null &&
    "$pgbin/pg_ctl" -D /tmp/pgdata -l /tmp/pgdata.log -w \
      -o "-k /tmp -c listen_addresses=localhost" start >/dev/null; } ||
    echo "factory: postgres did not start, see /tmp/pgdata.log" >&2
elif [ -n "$pgbin" ]; then
  for db in $("$pgbin/psql" -h /tmp -U postgres -d postgres -Atc \
    "select datname from pg_database where not datistemplate" 2>/dev/null); do
    "$pgbin/psql" -h /tmp -U postgres -d "$db" -qc "do \$\$ declare s text; begin
      for s in select nspname from pg_namespace where nspname <> 'public'
        and nspname !~ '^pg_' and nspname <> 'information_schema' loop
        execute format('drop schema %I cascade', s); end loop; end \$\$" \
      >/dev/null 2>&1 || echo "factory: could not reset schemas in $db" >&2
  done
fi
`

// npmInstallScript installs node_modules from the job's npm cache for each
// lockfile at the clone's root or one level down, so the agent's gates find them.
// One whose node_modules already has files is left alone. An install that fails or
// leaves node_modules empty although the lockfile lists packages is retried once;
// if it still does, the tail of its log is printed and setup fails, so the job
// never runs without its dependencies.
const npmInstallScript = `npm_install() {
  (cd "$1" && npm ci --prefer-offline --ignore-scripts --no-audit --no-fund) \
    >>/tmp/npm-ci.log 2>&1 || return 1
  ! grep -q '"node_modules/' "$1/package-lock.json" ||
    [ -n "$(ls -A "$1/node_modules" 2>/dev/null)" ]
}
for lock in package-lock.json */package-lock.json; do
  [ -f "$lock" ] || continue
  dir=$(dirname "$lock")
  [ -n "$(ls -A "$dir/node_modules" 2>/dev/null)" ] && continue
  : >/tmp/npm-ci.log
  npm_install "$dir" || npm_install "$dir" || {
    echo "wardcase: npm ci failed twice in $dir (no node_modules); npm said:" >&2
    tail -n 20 /tmp/npm-ci.log >&2
    exit 1
  }
done
`

// npmCacheSource is the read-only npm cache the job's writable copy starts from.
func (s *ContainerSandbox) npmCacheSource() string {
	if s.NPMCache != "" {
		return sandboxNPMCache
	}
	return imageNPMCache
}

// registryEnv points Go and npm at the caches baked into the image (or the host's
// mounted ones), falling back to the egress proxy's read-only registry routes for
// what changed since. Without a proxy the VM stays offline.
func (s *ContainerSandbox) registryEnv(proxyURL string) map[string]string {
	env := map[string]string{
		"GOMODCACHE": jobGoModCache,
		"GOCACHE":    jobGoBuildCache,
		"GOPROXY":    "file://" + imageGoDownloadCache,
		// Tools the Makefile installs by version have no sumdb route offline; the
		// image's cache was verified when it was built.
		"GOSUMDB":     "off",
		"GOTOOLCHAIN": "local",
		// The VM has no DNS, so lookups (tests fetching example.com) must fail
		// fast instead of waiting out the resolver's default retries.
		"GODEBUG":          "netdns=go",
		"RES_OPTIONS":      "timeout:1 attempts:1",
		"npm_config_cache": jobNPMCache,
	}
	if s.GoModCache != "" {
		env["GOMODCACHE"] = sandboxGoCache
		env["GOPROXY"] = "off"
	}
	if proxyURL == "" {
		env["npm_config_offline"] = "true"
		return env
	}
	if s.GoModCache == "" {
		env["GOPROXY"] += "," + proxyURL + "/goproxy/"
	} else {
		env["GOPROXY"] = proxyURL + "/goproxy/"
	}
	env["GOVULNDB"] = proxyURL + "/govuln"
	env["npm_config_registry"] = proxyURL + "/npm/"
	env["npm_config_prefer_offline"] = "true"
	return env
}

// writeEnvFile writes the job's environment for `container exec --env-file`, with
// the fixed variables of the sandbox. The file is gone again unless it was written
// whole, so a failure leaves no half-written secrets behind.
func (s *ContainerSandbox) writeEnvFile(
	env map[string]string,
	gateway, proxyURL string,
) (string, error) {
	dir := s.TempDir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, envDirPerm); err != nil {
		return "", fmt.Errorf("env file directory: %w", err)
	}
	file, err := os.CreateTemp(dir, "job-env-*") // 0600
	if err != nil {
		return "", fmt.Errorf("env file: %w", err)
	}
	fixed := s.registryEnv(proxyURL)
	fixed["HOME"] = sandboxHome
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(fixed)) {
		if _, set := env[k]; !set {
			fmt.Fprintf(&b, "%s=%s\n", k, fixed[k])
		}
	}
	fmt.Fprintf(&b, "WARDCASE_GATEWAY=%s\n", gateway)
	if proxyURL != "" {
		fmt.Fprintf(&b, "WARDCASE_PROXY=%s\n", proxyURL)
	}
	for _, k := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&b, "%s=%s\n", k, env[k])
	}
	_, werr := file.WriteString(b.String())
	cerr := file.Close()
	if err = errors.Join(werr, cerr); err != nil {
		_ = os.Remove(file.Name())
		return "", fmt.Errorf("env file: %w", err)
	}
	return file.Name(), nil
}

// cleanup kills the VM and removes it and its network, both named after the job. It
// is best effort and runs on its own context, so a cancelled job is still cleaned
// up. Kill, not stop: the idle VM's `sleep` ignores SIGTERM as PID 1 and stop would
// wait out its grace period.
func (s *ContainerSandbox) cleanup(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	var sink bytes.Buffer
	_, _ = s.Exec.Exec(ctx, []string{ContainerCLI, "kill", name}, nil, &sink)
	_, _ = s.Exec.Exec(ctx, []string{ContainerCLI, deleteVerb, "--force", name}, nil,
		&sink)
	_, _ = s.Exec.Exec(ctx, []string{ContainerCLI, networkVerb, deleteVerb, name}, nil,
		&sink)
}

// StopRuns stops the VMs of the given runs (their WARDCASE_RUN ids): a VM keeps
// its handles on a dropped /nix volume, so they must stop before it is attached
// again. It returns the names it could not stop.
func (s *ContainerSandbox) StopRuns(ctx context.Context, runs []string) []string {
	var failed []string
	for _, run := range runs {
		name := vmNamePrefix + shortID(run)
		var sink bytes.Buffer
		code, err := s.Exec.Exec(ctx, []string{ContainerCLI, "stop", name}, nil, &sink)
		if err != nil || code != 0 {
			failed = append(failed, name)
		}
	}
	return failed
}

// markLive records a VM this sandbox has open, so Sweep spares it.
func (s *ContainerSandbox) markLive(name string) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	if s.live == nil {
		s.live = map[string]struct{}{}
	}
	s.live[name] = struct{}{}
}

// markGone forgets a closed VM.
func (s *ContainerSandbox) markGone(name string) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	delete(s.live, name)
}

// isLive reports whether this sandbox still has name open.
func (s *ContainerSandbox) isLive(name string) bool {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	_, ok := s.live[name]
	return ok
}

// Sweep removes the wardcase-* containers and networks this sandbox has no open
// session for: a crashed runner, or a job whose loop ended without its network
// being removed, leaves them behind, each holding host descriptors and a vmnet
// subnet. It returns the names it removed. A failed listing is skipped, not
// fatal: the next sweep tries again.
func (s *ContainerSandbox) Sweep(ctx context.Context) []string {
	var removed []string
	seen := map[string]bool{}
	for _, args := range [][]string{
		{"ls", "--all", "--format", "json"},
		{networkVerb, "list", "--format", "json"},
	} {
		names, err := s.listNames(ctx, args...)
		if err != nil {
			continue
		}
		network := args[0] == networkVerb
		for _, name := range names {
			if !s.stale(name) {
				continue
			}
			s.remove(ctx, network, name)
			if !seen[name] {
				seen[name] = true
				removed = append(removed, name)
			}
		}
	}
	return removed
}

// stale reports whether name is a wardcase VM or network this sandbox does not
// have open.
func (s *ContainerSandbox) stale(name string) bool {
	return strings.HasPrefix(name, vmNamePrefix) && !s.isLive(name)
}

// remove deletes one leftover container or, for a network, its network; both
// named after the job. Errors are ignored and the next sweep retries.
func (s *ContainerSandbox) remove(ctx context.Context, network bool, name string) {
	var sink bytes.Buffer
	if network {
		_, _ = s.Exec.Exec(ctx,
			[]string{ContainerCLI, networkVerb, deleteVerb, name}, nil, &sink)
		return
	}
	_, _ = s.Exec.Exec(ctx, []string{ContainerCLI, "kill", name}, nil, &sink)
	_, _ = s.Exec.Exec(ctx, []string{ContainerCLI, deleteVerb, "--force", name}, nil,
		&sink)
}

// listNames reads the names a `container … --format json` listing names, falling
// back to the first column of its table output when the JSON is unsupported.
func (s *ContainerSandbox) listNames(
	ctx context.Context, args ...string,
) ([]string, error) {
	var out bytes.Buffer
	code, err := s.Exec.Exec(ctx, append([]string{ContainerCLI}, args...), nil, &out)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("container %s failed (exit %d)", args[0], code)
	}
	raw := out.Bytes()
	if names, parseErr := jsonNames(raw); parseErr == nil {
		return names, nil
	}
	return textNames(string(raw)), nil
}

// jsonNames reads container or network names from a JSON listing, which names
// them under configuration.name (older output uses name).
func jsonNames(raw []byte) ([]string, error) {
	var entries []map[string]any
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("parse container output: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if name := jsonName(entry); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func jsonName(entry map[string]any) string {
	if cfg, ok := entry["configuration"].(map[string]any); ok {
		if name, hasName := cfg["name"].(string); hasName && name != "" {
			return name
		}
	}
	name, _ := entry["name"].(string)
	return name
}

// textNames is the first column of a `container` table listing, skipping its
// header and blank lines.
func textNames(out string) []string {
	var names []string
	for i, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if i == 0 || len(fields) == 0 {
			continue
		}
		names = append(names, fields[0])
	}
	return names
}

func mount(source, target string, readonly bool) string {
	m := "type=bind,source=" + filepath.Clean(source) + ",target=" + target
	if readonly {
		m += ",readonly"
	}
	return m
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// idPattern keeps the VM's name to characters `container` accepts.
var idPattern = regexp.MustCompile(`[^a-z0-9]`)

// shortID is the first characters of a job id that are safe in a name.
func shortID(id string) string {
	id = idPattern.ReplaceAllString(strings.ToLower(id), "")
	const maxLen = 12
	if len(id) > maxLen {
		id = id[:maxLen]
	}
	if id == "" {
		return "x"
	}
	return id
}

// gatewayOf is the host's address on a /24 job network: its first host.
func gatewayOf(subnet netip.Prefix) string {
	return subnet.Addr().Next().String()
}

// freeSubnets lists up to n /24 job subnets, from the pools in order, that overlap
// no route in the output of `netstat -rn -f inet`.
func freeSubnets(routes string, n int) []netip.Prefix {
	var taken []netip.Prefix
	for _, line := range strings.Split(routes, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if p, ok := parseRouteDestination(fields[0]); ok {
			taken = append(taken, p)
		}
	}
	var out []netip.Prefix
	for _, pool := range subnetPools {
		for i := subnetFirst; i <= subnetLast && len(out) < n; i++ {
			cand := netip.MustParsePrefix(fmt.Sprintf(pool, i))
			if !overlapsAny(taken, cand) {
				out = append(out, cand)
			}
		}
	}
	return out
}

func overlapsAny(taken []netip.Prefix, cand netip.Prefix) bool {
	for _, t := range taken {
		if t.Overlaps(cand) {
			return true
		}
	}
	return false
}

// parseRouteDestination reads a netstat destination: "10.231.7/24", "10/8",
// "192.168.1.5" or "default" (not an IPv4 network, so it is skipped).
func parseRouteDestination(dest string) (netip.Prefix, bool) {
	addrPart, bitsPart, hasBits := strings.Cut(dest, "/")
	octets := strings.Split(addrPart, ".")
	if len(octets) == 0 || len(octets) > 4 || octets[0] == "" {
		return netip.Prefix{}, false
	}
	known := len(octets)
	for len(octets) < 4 {
		octets = append(octets, "0")
	}
	addr, err := netip.ParseAddr(strings.Join(octets, "."))
	if err != nil {
		return netip.Prefix{}, false
	}
	bits := known * 8 //nolint:mnd // a dotted prefix of n octets is n*8 bits
	if hasBits {
		if _, scanErr := fmt.Sscanf(bitsPart, "%d", &bits); scanErr != nil {
			return netip.Prefix{}, false
		}
	}
	p, err := addr.Prefix(bits)
	if err != nil {
		return netip.Prefix{}, false
	}
	return p, true
}
