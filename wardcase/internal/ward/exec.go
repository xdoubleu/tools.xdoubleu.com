package ward

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/wardcase/vm"
)

// HostCommand is a harness started on the host by Exec.
type HostCommand struct {
	Path string
	Args []string
	// Env is the full environment.
	Env []string
	Dir string
}

// LoopbackProxy is a proxy that can also serve on the host's loopback.
type LoopbackProxy interface {
	ListenLoopback() (stop func(), addr string, err error)
}

const (
	hostConfigPerm = 0o600
	hostStopWait   = 10 * time.Second
	mcpHTTP        = "http"
	keySource      = "source"
	keyType        = "type"
	keyURL         = "url"
)

// Exec runs the host's own Claude Code or OpenCode on the checkout, with the device
// setup (skills, plugins, MCP servers, credentials) behind an egress proxy on the
// loopback: the same one a VM session has, but no VM and no sandbox, for the owner's
// own interactive sessions (docs/engineering/wardcase.md). MCP tokens and credentials stay in the proxy;
// the rendered config, in a directory removed afterwards, names only proxy URLs.
func (r *Runner) Exec(ctx context.Context, req Request) (int, error) {
	name := req.Harness
	if name == "" {
		name = r.Config.Order[0]
	}
	if name != Claude && name != OpenCode {
		return -1, fmt.Errorf("wardcase exec runs claude or opencode, not %s", name)
	}
	if r.HostRun == nil {
		return -1, errors.New("this runner cannot start a host process")
	}
	bin, err := LookHost(name)
	if err != nil {
		return -1, err
	}
	checkout := req.Dir
	if top, ok := r.toplevel(ctx, req.Dir); ok {
		checkout = top
	}
	egress, env, err := r.hostEgress(name)
	if err != nil {
		return -1, err
	}
	if err = r.addMCP(ctx, &egress, env, false, checkout); err != nil {
		return -1, err
	}
	mounts := r.addSkills(ctx, env, checkout)
	r.addRepoEnv(ctx, env, checkout)
	proxy, err := r.NewProxy(egress)
	if err != nil {
		return -1, fmt.Errorf("the egress proxy: %w", err)
	}
	lp, ok := proxy.(LoopbackProxy)
	if !ok {
		return -1, errors.New("this proxy cannot listen on the loopback")
	}
	stop, addr, err := lp.ListenLoopback()
	if err != nil {
		return -1, err
	}
	defer stop()
	dir, err := os.MkdirTemp(r.TempDir, "wardcase-exec-")
	if err != nil {
		return -1, fmt.Errorf("config directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	args, extra, err := r.renderHost(name, dir, "http://"+addr, env, mounts, req.Args)
	if err != nil {
		return -1, err
	}
	return r.HostRun(ctx, HostCommand{
		Path: bin, Args: args, Env: hostEnv(os.Environ(), extra), Dir: req.Dir,
	})
}

// hostEgress is the proxy config of a host session and its environment. Claude Code
// signs in on the host itself, so only OpenCode gets its provider routed, which is
// where its key is added.
func (r *Runner) hostEgress(name string) (vm.EgressConfig, map[string]string, error) {
	egress := vm.EgressConfig{
		Audit:  nil,
		Server: "", MCPToken: nil, Providers: nil, MCPServers: nil, Credentials: nil,
		MCPRejected: nil, Transport: nil,
		GoProxy: "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "", Log: nil,
		FetchHosts: nil, Dial: nil,
	}
	env := map[string]string{}
	if name != OpenCode {
		return egress, env, nil
	}
	if r.Config.HarnessModel(name) == "" {
		return egress, nil, errors.New("set harness.opencode.model in the config")
	}
	prov, err := r.Config.HarnessProvider(name)
	if err != nil {
		return egress, nil, err
	}
	if _, err = r.Secrets.Get(prov.Name); err != nil {
		return egress, nil, secretErr(prov.Name, err)
	}
	getKey := func() (string, error) { return r.Secrets.Get(prov.Name) }
	egress.Providers = r.providerRoutes(name, prov, getKey)
	return egress, env, nil
}

// renderHost writes the harness's native config into dir and returns its argv and
// the environment to add. Paths the VM would see under /opt/marketplaces are the
// host's own cache directories.
func (r *Runner) renderHost(
	name, dir, proxy string, env map[string]string, mounts []vm.Mount, args []string,
) ([]string, map[string]string, error) {
	servers := strings.Fields(env[vm.MCPServersEnv])
	extra := map[string]string{
		"WARDCASE_PROXY": proxy,
	}
	for _, k := range []string{vm.CredentialsEnv, "FACTORY_REPO"} {
		if v := env[k]; v != "" {
			extra[k] = v
		}
	}
	hostPath := hostPaths(mounts)
	if name == Claude {
		mcp := filepath.Join(dir, "mcp.json")
		settings := filepath.Join(dir, "settings.json")
		if err := writeJSON(mcp, claudeMCP(proxy, servers)); err != nil {
			return nil, nil, err
		}
		if err := writeJSON(settings, claudeSettings(env, hostPath)); err != nil {
			return nil, nil, err
		}
		argv := append([]string{"--mcp-config", mcp, "--settings", settings}, args...)
		return argv, extra, nil
	}
	cfg := filepath.Join(dir, "opencode.json")
	prov, err := r.Config.HarnessProvider(name)
	if err != nil {
		return nil, nil, err
	}
	doc := openCodeConfig(proxy, prov.Name, r.Config.HarnessModel(name), servers,
		skillPaths(env, hostPath))
	if err = writeJSON(cfg, doc); err != nil {
		return nil, nil, err
	}
	extra["OPENCODE_CONFIG"] = cfg
	return args, extra, nil
}

// hostPaths maps each marketplace mount's VM path to its host directory.
func hostPaths(mounts []vm.Mount) map[string]string {
	out := make(map[string]string, len(mounts))
	for _, m := range mounts {
		out[m.Target] = m.Source
	}
	return out
}

// onHost rewrites a VM marketplace path to the host's.
func onHost(vmPath string, hostPath map[string]string) string {
	for target, source := range hostPath {
		if vmPath == target || strings.HasPrefix(vmPath, target+"/") {
			return filepath.Join(source, filepath.FromSlash(strings.TrimPrefix(vmPath, target)))
		}
	}
	return vmPath
}

func skillPaths(env map[string]string, hostPath map[string]string) []string {
	var out []string
	for _, p := range strings.Fields(env[vm.SkillPathsEnv]) {
		out = append(out, onHost(p, hostPath))
	}
	return out
}

func claudeMCP(proxy string, servers []string) map[string]any {
	list := map[string]any{}
	for _, n := range servers {
		list[n] = map[string]any{keyType: mcpHTTP, keyURL: proxy + "/mcp-" + n}
	}
	return map[string]any{"mcpServers": list}
}

func claudeSettings(env map[string]string, hostPath map[string]string) map[string]any {
	markets := map[string]any{}
	for _, n := range strings.Fields(env[vm.MarketplacesEnv]) {
		markets[n] = map[string]any{keySource: map[string]any{
			keySource: "directory",
			"path":    onHost(path.Join(vm.MarketplacesRoot, n), hostPath),
		}}
	}
	plugins := map[string]any{}
	for _, p := range strings.Fields(env[vm.PluginsEnv]) {
		plugins[p] = true
	}
	return map[string]any{"extraKnownMarketplaces": markets, "enabledPlugins": plugins}
}

func openCodeConfig(
	proxy, provider, model string, servers, skills []string,
) map[string]any {
	doc := map[string]any{
		"model": provider + "/" + model,
		"provider": map[string]any{provider: map[string]any{
			"options": map[string]any{
				"baseURL": proxy + "/provider-" + provider + "/v1",
				"apiKey":  "replaced-by-the-host-proxy",
			},
			"models": map[string]any{model: map[string]any{}},
		}},
	}
	if len(servers) > 0 {
		mcp := map[string]any{}
		for _, n := range servers {
			mcp[n] = map[string]any{
				keyType: "remote", keyURL: proxy + "/mcp-" + n, "oauth": false,
			}
		}
		doc["mcp"] = mcp
	}
	if len(skills) > 0 {
		doc["skills"] = map[string]any{"paths": skills}
	}
	return doc
}

func writeJSON(file string, doc any) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("render %s: %w", filepath.Base(file), err)
	}
	if err = os.WriteFile(file, data, hostConfigPerm); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(file), err)
	}
	return nil
}

// hostEnv is base with extra set over it.
func hostEnv(base []string, extra map[string]string) []string {
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if _, over := extra[k]; !over {
			out = append(out, kv)
		}
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		out = append(out, k+"="+extra[k])
	}
	return out
}

// RunHost starts c with the terminal's stdio and returns its exit code. The child
// gets the terminal's interrupts itself, so wardcase only waits.
func RunHost(
	ctx context.Context, c HostCommand, in io.Reader, out, errOut io.Writer,
) (int, error) {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...) //nolint:gosec // the user's own
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = hostStopWait
	cmd.Dir, cmd.Env = c.Dir, c.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return -1, fmt.Errorf("start %s: %w", filepath.Base(c.Path), err)
	}
	return 0, nil
}
