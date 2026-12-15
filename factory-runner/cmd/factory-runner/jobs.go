package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/wardcase/session"
	"tools.xdoubleu.com/wardcase/vm"
)

// newOpenShell dials the gateway; tests replace it.
var newOpenShell = vm.NewOpenShellSandbox //nolint:gochecknoglobals // tests replace it

// gatewayCheck asks the gateway for its health; tests replace it.
//
//nolint:gochecknoglobals // tests replace it
var gatewayCheck = (*vm.OpenShellSandbox).Check

// diskFree reads a volume's free bytes; tests replace it.
var diskFree = runner.FreeBytes //nolint:gochecknoglobals // tests replace it

// dockerDiskFree reads Docker's disk inside Colima; tests replace it.
var dockerDiskFree = runner.DockerFree //nolint:gochecknoglobals // tests replace it

// dataDirPerm keeps job data to this user.
const dataDirPerm = 0o700

// newJobRunner assembles the claim loop: the container sandbox (run through exec),
// the host's git and the server's job API. It fails, naming what to fix, when this
// Mac cannot run jobs.
func newJobRunner(
	ctx context.Context,
	a *app,
	cfg runner.Config,
	token string,
	log *slog.Logger,
	exec runner.Execer,
) (*runner.JobRunner, error) {
	parts, err := newSandboxParts(ctx, a, cfg, exec)
	if err != nil {
		return nil, err
	}
	dataDir := cfg.DataPath(a.home)
	if err = os.MkdirAll(dataDir, dataDirPerm); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	disks := watchedDisks(cfg, dataDir, exec)
	jobs := &runner.JobRunner{
		NoCIGrace: 0, BoardURL: "",
		OpenChat: nil, DiscardChat: nil, CommitChat: nil,
		ChatOrder: cfg.ChatOrder,
		API:       runner.NewClient(cfg.Server, Release),
		Token:     token,
		Git: &runner.Git{
			Dir:        dataDir,
			RemoteURL:  runner.GitHubURL,
			Run:        nil,
			RunWithEnv: nil,
		},
		Sandbox: parts.box,
		Preflight: runner.Preflights(append([]func(context.Context) error{
			runner.FilePressurePreflight(runner.SystemFiles),
			disks.Preflight,
		}, parts.preflights...)...),
		SweepVMs:      parts.sweep,
		Paused:        a.holdClaims,
		MaxJobs:       a.maxJobs,
		Mode:          a.mode,
		Harness:       runner.ClaudeCode{Provider: ""},
		HarnessFor:    a.harness,
		ClaudeToken:   storedSecret(a.secrets, runner.SecretClaude),
		OpenRouterKey: storedSecret(a.secrets, runner.SecretOpenRouter),
		PentestSecret: a.secrets.GetSecret,
		AuthorEmail:   cfg.BotEmail,
		MCP:           deviceMCP,
		Alert:         a.control.Notify,
		Credentials:   deviceCredentials,
		Sessions:      runner.NewSessionAPI,
		OnLimit:       a.onLimit,
		Proxy: func(
			job *runner.ClaimedJob, servers []runner.MCPServer,
			creds []runner.CredentialRoute,
		) (runner.ProxyListener, error) {
			return newJobProxy(cfg, job, a.secrets, servers, creds, log)
		},
		Activity:     a.activity,
		DataDir:      dataDir,
		DiskFree:     func() (uint64, error) { return diskFree(dataDir) },
		Secrets:      []string{token},
		GitHub:       runner.NewGitHubClient(),
		LocalCI:      true,
		ServerURL:    cfg.Server,
		PublishRetry: 0,
		CheckInEvery: 0,
		Minute:       0,
		EventsEvery:  0,
		Sleep:        nil,
		Now:          nil,
		Log:          log,
	}
	// Before a pull, which needs room, and on every retry of a failed one: a
	// runner whose jobs are off still sweeps.
	if a.control != nil {
		a.control.SetClaimSources(runner.ClaimSources{
			Max: jobs.MaxJobsNow, Jobs: jobs.RunningJobs, LimitUntil: jobs.LimitUntil,
			Fault: jobs.Fault, Disks: disks.Readings,
		})
	}
	if !cfg.UsesContainer() && exec != nil {
		go newDiskSweeper(a, cfg, jobs, disks, exec, log).Run(ctx)
	}
	if parts.container {
		jobs.MakeRoom(ctx, func(ctx context.Context) { pruneImages(ctx, cfg, exec, log) })
		if err = ensureImage(ctx, cfg, exec); err != nil {
			return nil, err
		}
		pruneImages(ctx, cfg, exec, log)
	}
	return jobs, nil
}

// watchedDisks are the volumes whose free space holds claims: the data volume
// and, on OpenShell, Docker's disk inside Colima.
func watchedDisks(
	cfg runner.Config, dataDir string, exec runner.Execer,
) *runner.DiskMonitor {
	disks := &runner.DiskMonitor{Min: 0, Disks: []runner.Disk{{
		Name: "volume", Path: dataDir,
		Free: func(context.Context) (uint64, error) { return diskFree(dataDir) },
	}}}
	if !cfg.UsesContainer() && exec != nil {
		disks.Disks = append(disks.Disks, runner.Disk{
			Name: "docker", Path: "colima:/var/lib/docker",
			Free: func(ctx context.Context) (uint64, error) {
				return dockerDiskFree(ctx, exec)
			},
		})
	}
	return disks
}

// newDiskSweeper bounds the runner's footprint on OpenShell.
func newDiskSweeper(
	a *app, cfg runner.Config, jobs *runner.JobRunner,
	disks *runner.DiskMonitor, exec runner.Execer, log *slog.Logger,
) *runner.DiskSweeper {
	return &runner.DiskSweeper{
		Exec: exec, Image: cfg.ReleaseImage(WardcaseVersion),
		CleanJobs: jobs.CleanJobs, Monitor: disks, Alert: a.control.Notify,
		Log: log, Now: nil,
	}
}

// onLimit is what a usage limit does and the model it falls back to, read each
// time so `config on-limit` takes effect without a restart.
func (a *app) onLimit() (string, string) {
	cfg, _, err := a.loadConfig()
	if err != nil {
		return runner.OnLimitWait, ""
	}
	return cfg.EffectiveOnLimit(), cfg.FallbackModel
}

// paused is whether the owner stopped this runner from the menu bar.
func (a *app) paused() bool {
	return a.control != nil && a.control.Paused()
}

// mode is this Mac's mode, read each time so `config mode` takes effect without a
// restart. A read error counts as off.
func (a *app) mode() string {
	cfg, _, err := a.loadConfig()
	if err != nil || a.paused() {
		return runner.ModeOff
	}
	return cfg.EffectiveMode()
}

// harness is the harness a job runs on, read each time so `config mode` takes
// effect without a restart: a routine job on the local model when one is set, else
// OpenCode on the configured OpenRouter model, else Claude Code.
func (a *app) harness(job *runner.ClaimedJob) runner.Harness {
	cfg, _, err := a.loadConfig()
	if err != nil {
		return runner.ClaudeCode{Provider: ""}
	}
	if job != nil && job.Routine != "" && cfg.LocalRoutines() {
		return runner.OpenCode{Model: cfg.RoutineModel, Provider: runner.LocalProvider}
	}
	if cfg.EffectiveMode() == runner.ModeOpenCode {
		return runner.OpenCode{Model: cfg.FallbackModel, Provider: ""}
	}
	return runner.ClaudeCode{Provider: ""}
}

// maxJobs is how many jobs run at once, read each time so the menu bar's choice
// takes effect without a restart.
func (a *app) maxJobs() int {
	cfg, _, err := a.loadConfig()
	if err != nil {
		return 1
	}
	return cfg.EffectiveMaxJobs()
}

// setMaxJobsTo is the menu bar's choice, saved to the config.
func (a *app) setMaxJobsTo(n int) error {
	cfg, path, err := a.loadConfig()
	if err != nil {
		return err
	}
	if err = cfg.SetMaxJobs(n); err != nil {
		return err
	}
	return cfg.Save(path)
}

// notClaiming is whether the claim loop stays idle: Stop, or no harness chosen.
func (a *app) notClaiming() bool {
	return a.mode() == runner.ModeOff
}

// holdClaims is notClaiming, or an update pending: a newer release waiting for
// running jobs, or an installed one waiting to restart.
func (a *app) holdClaims() bool {
	return a.notClaiming() ||
		(a.control != nil && (a.control.Draining() || a.control.Restarting()))
}

// pruneImages drops base images of other versions once this one is in place. It
// runs at start, so also after every self-update.
func pruneImages(
	ctx context.Context, cfg runner.Config, exec runner.Execer, log *slog.Logger,
) {
	if !cfg.JobImageAutoDownload(WardcaseVersion) {
		return
	}
	runner.PruneJobImages(ctx, exec, cfg.ReleaseImage(WardcaseVersion), log)
}

// ensureImage pulls the wardcase base image of this build's version when the
// container CLI lacks it. An explicit `config image <ref>` or a dev build skips
// the pull, so a missing image then surfaces as a `make image` error when a job
// runs.
func ensureImage(ctx context.Context, cfg runner.Config, exec runner.Execer) error {
	if !cfg.JobImageAutoDownload(WardcaseVersion) {
		return nil
	}
	image := cfg.ReleaseImage(WardcaseVersion)
	if err := vm.EnsureImage(ctx, exec, image, io.Discard); err != nil {
		return fmt.Errorf("job image %s: %w", image, err)
	}
	return nil
}

// storedSecret reads a stored credential afresh on each call.
func storedSecret(secrets runner.SecretStore, name string) func() (string, error) {
	return func() (string, error) { return secrets.GetSecret(name) }
}

// mcpCheckTimeout bounds the sign-in check of the device's MCP servers at job start.
const mcpCheckTimeout = time.Minute

// deviceMCP is the MCP servers a job gets: the signed-in ones marked for jobs, and
// the names of those it must run without.
func deviceMCP() ([]runner.MCPServer, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mcpCheckTimeout)
	defer cancel()
	return session.JobMCPServers(ctx)
}

// deviceCredentials is the credential routes a routine gets: the signed-in ones
// marked for jobs, and the names of those it must run without.
func deviceCredentials() ([]runner.CredentialRoute, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mcpCheckTimeout)
	defer cancel()
	return session.JobCredentials(ctx)
}

// sandboxParts is what the chosen sandbox backend gives the job runner.
type sandboxParts struct {
	box        runner.Sandbox
	preflights []func(context.Context) error
	sweep      func(context.Context) []string
	container  bool
}

// newSandboxParts builds the sandbox: OpenShell's, unless the config asks for the
// Apple container VMs. OpenShell mounts nothing from the host, so it has no Nix
// volume; its preflight is Colima and the gateway, and its sweep deletes the
// gateway's leftover sandboxes.
func newSandboxParts(
	ctx context.Context,
	a *app,
	cfg runner.Config,
	exec runner.Execer,
) (*sandboxParts, error) {
	if !cfg.UsesContainer() {
		box, _, err := newOpenShell(cfg.ReleaseImage(WardcaseVersion))
		if err != nil {
			return nil, fmt.Errorf("jobs cannot run on this Mac: %w", err)
		}
		return &sandboxParts{
			box: box, container: false, sweep: box.Sweep,
			preflights: []func(context.Context) error{
				runner.EnginePreflight(exec, func(ctx context.Context) error {
					return gatewayCheck(box, ctx)
				}),
			},
		}, nil
	}
	box := &runner.ContainerSandbox{
		Image:      cfg.ReleaseImage(WardcaseVersion),
		Exec:       exec,
		Proxy:      nil,
		ProxyPort:  runner.EgressProxyPort,
		GoModCache: cfg.GoModCache,
		NPMCache:   cfg.NPMCache,
		// The store wardcase's own sessions share, so a flake's tools are fetched once.
		NixStore:    filepath.Join(a.home, ".local", "state", "wardcase", "nix"),
		NixStoreMax: 0,
		CPUs:        "", Memory: "", TempDir: "",
	}
	if err := box.Check(ctx); err != nil {
		return nil, fmt.Errorf("jobs cannot run on this Mac: %w", err)
	}
	if err := os.MkdirAll(box.NixStore, dataDirPerm); err != nil {
		return nil, fmt.Errorf("nix store directory: %w", err)
	}
	return &sandboxParts{
		box: box, preflights: nil, sweep: box.Sweep, container: true,
	}, nil
}
