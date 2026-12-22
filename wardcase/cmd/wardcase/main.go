// Command wardcase runs an agent harness (Claude Code or OpenCode) in the job VM
// on the current checkout, so any ADE or terminal gets the same sandbox.
// Experimental.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"tools.xdoubleu.com/wardcase/internal/runnercli"
	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

const usage = `wardcase runs an agent harness in a sealed VM on this checkout.
(experimental)

  wardcase [--in-place] [claude|opencode] [args...]
                          interactive; args go to the harness
  wardcase exec [claude|opencode] [args...]
                          the host's own harness, no VM, same device setup
  wardcase --print [claude|opencode] [prompt]
                          headless; the prompt, else stdin
  wardcase runner <pair|run|install|status|config>   the Mac runner of the factory board
  wardcase secret set <anthropic|openrouter>
                          reads the value from stdin
  wardcase config                                    prints the config path and settings
  wardcase config render --target claude|opencode
                          writes the device's skills, plugins and MCP names
                          into a bare harness's project config
  wardcase mcp login <name>                          signs a configured MCP server in
  wardcase mcp list                                  the configured MCP servers
  wardcase mcp logout <name>                         forgets a server's sign-in

wardcase exec starts the host's claude or opencode in the current directory with the
device's skills, plugins and MCP servers behind a proxy on the loopback, which adds the
sign-ins and credentials; nothing is sandboxed. Use it for your own sessions only.

Each run gets its own git worktree on a new branch cut from HEAD; on exit wardcase
says what is left in it and removes it when nothing is. --in-place runs in the
current directory instead. --resume goes on in the checkout's latest worktree.

MCP servers are the config's [[mcp]] entries (name, url, jobs). They are signed in
here, on the Mac, with OAuth; the VM reaches them through the proxy, which adds the
token, and never holds one.

Without a harness the first in the config's order runs. At a usage limit the next
one takes over, as the config's overflow (ask, auto, off) allows.
`

// Version is the release wardcase is built at, stamped with
// -ldflags "-X main.Version=...". The base image of the same version is the only
// image wardcase runs.
//
//nolint:gochecknoglobals // set by the linker
var Version = "dev"

// ImageRef is the base image of one release.
func ImageRef(version string) string { return vm.ImageRef(version) }

// exitUsage is the exit code for a malformed command line.
const exitUsage = 2

// host is the Mac's container CLI and keychain; tests pass fakes.
type host struct {
	exec    vm.Execer
	secrets ward.Secrets
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	h := host{exec: vm.OSExecer{BinDirs: nil}, secrets: ward.NewKeychain()}
	code := run(ctx, h, cliArgs(os.Args), os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// cliArgs is the arguments to run with. One binary: installed and linked as
// factory-runner it is the Mac runner, so that name means `wardcase runner`.
func cliArgs(argv []string) []string {
	if strings.HasPrefix(filepath.Base(argv[0]), "factory-runner") {
		return append([]string{"runner"}, argv[1:]...)
	}
	return argv[1:]
}

func run(
	ctx context.Context, h host, args []string, in *os.File, out, errOut io.Writer,
) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Fprint(out, usage)
			return 0
		case "-v", "--version", "version":
			fmt.Fprintln(out, Version)
			return 0
		case "nix-setup-script":
			fmt.Fprint(out, vm.NixSetupScript())
			return 0
		case "secret":
			cfg, _ := ward.LoadConfig(ward.ConfigPath(home))
			return secret(h.secrets, cfg, args[1:], in, out, errOut)
		case "config":
			if len(args) > 1 && args[1] == "render" {
				return renderConfig(ctx, home, args[2:], out, errOut)
			}
			return showConfig(home, out, errOut)
		case "mcp":
			return mcp(ctx, h, home, args[1:], out, errOut)
		case "runner":
			return runnercli.Main(args[1:])
		case "exec":
			return execCommand(ctx, h, home, args[1:], in, out, errOut)
		}
	}
	code, err := start(ctx, h, home, args, in, out, errOut)
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	return code
}

func secret(
	store ward.Secrets, cfg ward.Config, args []string, in io.Reader, out,
	errOut io.Writer,
) int {
	if len(args) != 2 || args[0] != "set" || !cfg.ValidSecret(args[1]) {
		fmt.Fprintln(errOut,
			"usage: wardcase secret set <provider>"+
				" (anthropic, openrouter or a [[provider]] name)")
		return exitUsage
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	value := strings.TrimSpace(line)
	if value == "" || (err != nil && !errors.Is(err, io.EOF)) {
		fmt.Fprintln(errOut,
			"wardcase: pipe the value in, e.g. pbpaste | wardcase secret set", args[1])
		return 1
	}
	if err = store.Set(args[1], value); err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	fmt.Fprintf(out, "Stored the %s secret in the keychain.\n", args[1])
	return 0
}

func showConfig(home string, out, errOut io.Writer) int {
	path := ward.ConfigPath(home)
	cfg, err := ward.LoadConfig(path)
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	fmt.Fprintf(out, "%s\norder = %q\noverflow = %q\nharness.opencode.model = %q\n",
		path, cfg.Order, cfg.Overflow, cfg.HarnessModel(ward.OpenCode))
	for _, problem := range cfg.HarnessProblems() {
		fmt.Fprintln(errOut, "wardcase: warning:", problem)
	}
	return 0
}

func start(
	ctx context.Context,
	h host,
	home string,
	args []string,
	in *os.File,
	out, errOut io.Writer,
) (int, error) {
	cfg, err := ward.LoadConfig(ward.ConfigPath(home))
	if err != nil {
		return 1, err
	}
	req := ward.Request{Dir: "", Harness: "", Args: nil, Print: false, InPlace: false}
	if len(args) > 0 && args[0] == "--print" {
		req.Print, args = true, args[1:]
	}
	if len(args) > 0 && args[0] == "--in-place" {
		req.InPlace, args = true, args[1:]
	}
	if len(args) > 0 && ward.ValidHarness(args[0]) {
		req.Harness, args = args[0], args[1:]
	}
	req.Args = args
	if req.Dir, err = os.Getwd(); err != nil {
		return 1, fmt.Errorf("working directory: %w", err)
	}
	r, err := newRunner(ctx, h, home, cfg, in, out, errOut)
	if err != nil {
		return 1, err
	}
	return r.Run(ctx, req)
}

// execCommand runs the host's claude or opencode behind the loopback proxy.
func execCommand(
	ctx context.Context, h host, home string, args []string, in *os.File,
	out, errOut io.Writer,
) int {
	cfg, err := ward.LoadConfig(ward.ConfigPath(home))
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	req := ward.Request{Dir: "", Harness: "", Args: args, Print: false, InPlace: true}
	if len(args) > 0 && ward.ValidHarness(args[0]) {
		req.Harness, req.Args = args[0], args[1:]
	}
	if req.Dir, err = os.Getwd(); err != nil {
		fmt.Fprintln(errOut, "wardcase:", "working directory:", err)
		return 1
	}
	terminal := isTerminal(in)
	r := &ward.Runner{
		Box: nil, Secrets: h.secrets, Config: cfg,
		StateDir: filepath.Join(home, ".local", "state", "wardcase"), TempDir: "",
		Git: ward.HostGit, GitEnv: nil, GH: ward.HostGH, NewProxy: newProxy, In: in,
		Out: out, Notes: errOut, Terminal: terminal, Ask: ask(in, errOut), Now: nil,
		Credentials: nil, MCPLogin: mcpLogin(terminal, errOut),
		HostRun: func(c context.Context, cmd ward.HostCommand) (int, error) {
			return ward.RunHost(c, cmd, in, out, errOut)
		},
	}
	code, err := r.Exec(ctx, req)
	if err != nil {
		fmt.Fprintln(errOut, "wardcase:", err)
		return 1
	}
	return code
}

// newRunner checks the container CLI and image and returns a Runner on them.
func newRunner(
	ctx context.Context,
	h host,
	home string,
	cfg ward.Config,
	in *os.File,
	out, errOut io.Writer,
) (*ward.Runner, error) {
	execer := h.exec
	box := &vm.ContainerSandbox{
		Image: vm.ToolsImageRef(Version), Exec: execer, Proxy: nil,
		ProxyPort: vm.EgressProxyPort, GoModCache: "", NPMCache: "",
		NixStore: "", NixStoreMax: 0, ImageNix: true, CPUs: "", Memory: "", TempDir: "",
	}
	if err := box.Check(ctx); err != nil {
		return nil, err
	}
	if err := ensureImage(ctx, execer, box.Image, errOut); err != nil {
		return nil, err
	}
	terminal := isTerminal(in)
	return &ward.Runner{
		Box: box, Secrets: h.secrets, Config: cfg,
		StateDir: filepath.Join(home, ".local", "state", "wardcase"), TempDir: "",
		Git: ward.HostGit, GitEnv: nil, GH: ward.HostGH, NewProxy: newProxy, In: in,
		Out: out, Notes: errOut,
		Terminal: terminal, Ask: ask(in, errOut), Now: nil, Credentials: nil,
		MCPLogin: mcpLogin(terminal, errOut), HostRun: nil,
	}, nil
}

func newProxy(cfg vm.EgressConfig) (vm.ProxyListener, error) {
	return vm.NewEgressProxy(cfg)
}

// errDevBuild is a build with no release stamp asked to pull an image that was
// never published. A `dev` image built locally (`make image`) still runs.
var errDevBuild = errors.New(
	"this is an unstamped dev build and " + vm.ImageRepo + ":dev is not published;" +
		" use the wardcase shipped with Factory Runner (install the app, then run" +
		" `wardcase` from a new shell) or build the image with `make image`",
)

// ensureImage pulls image unless the container CLI already has it. A dev build
// never pulls: its image does not exist on the registry, so it fails with how to
// get the shipped CLI instead of a 404.
func ensureImage(
	ctx context.Context, execer vm.Execer, image string, notes io.Writer,
) error {
	if image == ImageRef("dev") {
		code, err := execer.Exec(ctx, []string{vm.ContainerCLI, "image", "inspect", image},
			nil, io.Discard)
		if err != nil || code != 0 {
			return errDevBuild
		}
		return nil
	}
	return vm.EnsureImage(ctx, execer, image, notes)
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// ask reads a yes/no answer from the terminal; an empty answer is yes.
func ask(in io.Reader, errOut io.Writer) func(string) bool {
	return func(question string) bool {
		fmt.Fprintf(errOut, "%s [Y/n] ", question)
		line, _ := bufio.NewReader(in).ReadString('\n')
		answer := strings.ToLower(strings.TrimSpace(line))
		return answer == "" || answer == "y" || answer == "yes"
	}
}
