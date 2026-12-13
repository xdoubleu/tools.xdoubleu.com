// Command factory-runner is the Mac-side helper of the software factory: it
// pairs with the board, keeps its heartbeat so the board shows it online, and runs
// the jobs it claims, each in its own VM.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/selfupdate/appbundle"
)

// Release, WardcaseVersion and UpdatePublicKey are set at build time. An empty
// key disables self-update; WardcaseVersion is the wardcase release whose base
// image jobs run in.
var (
	Release         = runner.DevRelease //nolint:gochecknoglobals // stamped by -ldflags
	WardcaseVersion = runner.DevRelease //nolint:gochecknoglobals // stamped by -ldflags
	UpdatePublicKey = ""                //nolint:gochecknoglobals // stamped by -ldflags
)

// exitUsage is the exit status for a command line that makes no sense.
const exitUsage = 2

const usage = `usage:
  factory-runner pair <code>          pair this Mac with the code shown on the board
  factory-runner run                  heartbeat and run jobs (run by the LaunchAgent)
  factory-runner install              install and load the LaunchAgent
  factory-runner status               why the runner does or doesn't claim jobs
  factory-runner config show
  factory-runner config server <url>
  factory-runner config repos add|remove <owner/name>
  factory-runner config repos list
  factory-runner config image <ref>
  factory-runner config data|gocache|npmcache <dir>
  factory-runner config bot-email <address>
  factory-runner config mode off|claude|opencode
  factory-runner config max-jobs <n>
  factory-runner config on-limit wait|fallback|routines
  factory-runner config fallback-model <openrouter-model-id>|none
  factory-runner config routine-model <vendor/model>|none
  factory-runner config routine-url <url>|none
  factory-runner config secret claude|openrouter|pentest-email|pentest-password|
      pentest-totp  (value read from stdin)
  factory-runner version
`

// app holds everything a command touches, so tests can swap it.
type app struct {
	home     string
	execPath string
	stdout   io.Writer
	stderr   io.Writer
	store    runner.TokenStore
	secrets  runner.SecretStore
	stdin    io.Reader
	// interactive is whether stdin is a terminal, where a secret would be echoed.
	interactive bool
	newBeat     func(server string) pairHeartbeater
	daemon      daemonFunc
	updater     func(server string) (runner.SelfUpdater, error)
	activity    *runner.Activity
	// control is the pause flag and status the menu bar shows; nil in tests.
	control *runner.Control
	// menu runs work beside the menu bar icon; nil runs it bare.
	menu menuFunc
	load func(plistPath string) error
	// reload reloads the LaunchAgent from a process that outlives this one, since
	// unloading the running agent kills it.
	reload func(plistPath string) error
	// open launches a URL in the user's browser, for the app install's pairing step.
	open func(ctx context.Context, url string) error
	// jobs builds the claim loop; nil runs the heartbeat alone.
	jobs jobsFunc
	// installedRelease reports the release stamped into the binary at path.
	installedRelease func(path string) string
	// sign seals the app bundle around an installed binary.
	sign func(ctx context.Context, binary string) error
	// log is where the watchdog speaks; nil is the default logger.
	log *slog.Logger
	// mcpNeeding names the device MCP servers jobs lack a sign-in for; mcpSignIn
	// signs one in, showing its URL with open.
	mcpNeeding func() ([]string, error)
	mcpSignIn  func(ctx context.Context, name string, open func(url string) error) error
}

// jobLoop claims and runs jobs until its context ends.
type jobLoop interface {
	Loop(ctx context.Context) error
}

// jobsFunc builds the job loop for a config and device token, and fails if jobs
// cannot run on this Mac (no container CLI, say).
type jobsFunc func(
	ctx context.Context,
	cfg runner.Config,
	token string,
) (jobLoop, error)

type daemonFunc func(
	ctx context.Context,
	hb runner.Heartbeater,
	token string,
	opts runner.Options,
) error

// pairHeartbeater is the server side the commands need.
type pairHeartbeater interface {
	runner.Heartbeater
	Pair(ctx context.Context, code string) (token, name string, err error)
}

func (a *app) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		// Double-clicking the installed app runs the binary with no args; that
		// is the drag-to-Applications install, not a bare binary usage error.
		if appbundle.Path(a.execPath) != "" {
			return a.installFromApp(ctx)
		}
		fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	var err error
	switch args[0] {
	case "pair":
		err = a.pair(ctx, args[1:])
	case "run":
		err = a.runDaemon(ctx)
	case "install":
		err = a.install(ctx)
	case "status":
		err = a.status()
	case "config":
		err = a.config(args[1:])
	case "version":
		fmt.Fprintln(a.stdout, Release)
	default:
		fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	if err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
		return 1
	}
	return 0
}

func (a *app) loadConfig() (runner.Config, string, error) {
	path := runner.ConfigPath(a.home)
	cfg, err := runner.LoadConfig(path)
	return cfg, path, err
}

func (a *app) pair(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: factory-runner pair <code>")
	}
	name, err := a.pairWith(ctx, args[0], "")
	if err != nil {
		return err
	}
	fmt.Fprintf(
		a.stdout,
		"Paired as %q. Run `factory-runner install` to keep it online.\n",
		name,
	)
	return nil
}

func (a *app) runDaemon(ctx context.Context) error {
	if a.migrateLegacyInstall(ctx) {
		return nil
	}
	token, err := a.store.Get()
	// With a menu bar the owner can pair from it; without, there is no way to.
	unpaired := errors.Is(err, runner.ErrNoToken) && a.menu != nil && a.control != nil
	if err != nil && !unpaired {
		return err
	}
	if unpaired {
		a.control.SetUnpaired()
	}
	return a.withMenu(ctx, func(ctx context.Context) error {
		if unpaired {
			if token, err = a.awaitPairing(ctx); err != nil {
				return err
			}
		}
		return a.start(ctx, token)
	})
}

// start heartbeats and runs jobs once this Mac is paired.
func (a *app) start(ctx context.Context, token string) error {
	if _, err := runner.MigrateMode(runner.ConfigPath(a.home)); err != nil {
		return err
	}
	cfg, _, err := a.loadConfig()
	if err != nil {
		return err
	}
	upd, err := a.updater(cfg.Server)
	if err != nil {
		return err
	}
	a.logFileLimits()
	opts := runner.Options{
		Updater: upd, Activity: a.activity, Control: a.control,
		UpdateEvery: 0, Sleep: nil,
	}
	beat := func(ctx context.Context) error {
		return a.daemon(ctx, a.newBeat(cfg.Server), token, opts)
	}
	return a.serve(ctx, cfg, token, beat)
}

// wantOpenFiles is the soft open-file limit the runner asks for; job VMs and the
// tools in them inherit it.
const wantOpenFiles = 65536

// logFileLimits raises the process's open-file limit and logs it with the
// system's, so a "too many open files" in a job can be matched to a number.
func (a *app) logFileLimits() {
	log := a.log
	if log == nil {
		log = slog.Default()
	}
	soft, hard, err := runner.RaiseFileLimit(wantOpenFiles)
	if err != nil {
		log.Warn("could not raise the open-file limit",
			"soft", soft, "hard", hard, "error", err)
	}
	open, limit, _ := runner.SystemFiles()
	log.Info("open-file limits", "soft", soft, "hard", hard, "system_open", open,
		"system_limit", limit)
}

// migrateLegacyInstall moves an older install (the bare binary, or the app under
// InstallDir) into the one app in /Applications, and reports whether the
// LaunchAgent is being reloaded onto it so this process should exit. Once the
// LaunchAgent runs the installed app it removes the old copies; config and data
// stay. When /Applications isn't writable it warns and carries on from where it
// is.
func (a *app) migrateLegacyInstall(ctx context.Context) bool {
	legacy := runner.LegacyBinaryPath(a.home)
	installed := runner.InstalledBinaryPath(a.home)
	support := runner.SupportBinaryPath(a.home)
	running := filepath.Clean(a.execPath)
	switch {
	case running == installed:
		_ = os.Remove(legacy)
		switch {
		case installed == support:
			fmt.Fprintln(a.stderr, "factory-runner: warning: /Applications is not "+
				"writable; staying in "+runner.SupportBundlePath(a.home))
		case runner.LaunchAgentRuns(a.home, installed):
			if err := runner.RemoveSupportBundle(a.home); err != nil {
				fmt.Fprintln(a.stderr, "factory-runner:", err)
			}
		}
		return false
	case running != support && running != legacy:
		return false
	}
	return a.moveInto(ctx)
}

// moveInto installs this executable's app, repoints the LaunchAgent at it and
// reloads, reporting whether the process should exit for the restart.
func (a *app) moveInto(ctx context.Context) bool {
	installed, err := a.installBinary(ctx)
	if err == nil {
		var plist string
		plist, err = runner.InstallLaunchAgent(a.home, installed)
		if err == nil {
			err = a.reload(plist)
		}
	}
	if err != nil {
		fmt.Fprintln(a.stderr, "factory-runner: move into app bundle:", err)
		return false
	}
	bundle := runner.InstalledBundlePath(a.home)
	fmt.Fprintln(a.stdout, "Moved into", bundle+"; restarting.")
	return true
}

// withMenu runs work beside the menu bar icon when there is one.
func (a *app) withMenu(
	ctx context.Context,
	work func(context.Context) error,
) error {
	if a.menu == nil || a.control == nil {
		return work(ctx)
	}
	return a.menu(ctx, menuInfo{
		Control:  a.control,
		Release:  Release,
		Home:     a.home,
		ExecPath: a.execPath,
		MaxJobs:  a.maxJobs, SetMaxJobs: a.setMaxJobsTo,
		Mode: a.configMode, SetMode: a.chooseMode,
		Repos: a.repos, AddRepo: a.addRepo, RemoveRepo: a.removeRepo,
		Server:           a.serverURL,
		MCPNeedingSignIn: a.mcpNeedingSignIn, SignInMCP: a.signInMCP,
		Pair: func(ctx context.Context, code, server string) error {
			_, err := a.pairWith(ctx, code, server)
			return err
		},
	}, work)
}

func (a *app) serve(
	ctx context.Context,
	cfg runner.Config,
	token string,
	beat func(context.Context) error,
) error {
	var err error
	var loop jobLoop
	if a.jobs != nil {
		if loop, err = a.jobs(ctx, cfg, token); err != nil {
			// The heartbeat and self-update still run: a newer release may be what
			// fixes this, and the board should show the runner is alive.
			fmt.Fprintln(a.stderr, "factory-runner: jobs are off:", err)
			a.control.SetJobsOff(err.Error())
			retry := &retryingJobs{
				build: func(ctx context.Context) (jobLoop, error) {
					return a.jobs(ctx, cfg, token)
				},
				out:     a.stderr,
				sleep:   jobRetrySleep,
				kick:    nil,
				control: a.control,
				mu:      sync.Mutex{},
				live:    nil,
			}
			if a.control != nil {
				retry.kick = a.control.JobsKicked()
			}
			loop = retry
		}
	}
	stopWatch := a.watch(ctx, loop)
	defer stopWatch()
	if loop == nil {
		err = beat(ctx)
	} else {
		onRestart := func(ctx context.Context) { a.awaitRestart(ctx, cfg.Server, token) }
		err = alongside(ctx, beat, loop.Loop, onRestart, a.activity.Idle, idlePoll)
	}
	if errors.Is(err, runner.ErrRestart) {
		fmt.Fprintln(a.stdout, "Updated to a new release; restarting.")
		return nil
	}
	return err
}

// idlePoll is how often a restart checks whether the last job has finished.
const idlePoll = time.Second

// alongside runs two loops until either ends, then stops the other. A revoked
// token ends both; so does a restart after an update, but only once no job runs,
// as stopping the loop would kill it. The error returned is the most telling one
// (revoked, then restart), not whichever loop happened to finish first.
func alongside(
	ctx context.Context,
	first, second func(context.Context) error,
	onRestart func(context.Context),
	idle func() bool,
	poll time.Duration,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2) //nolint:mnd // one result per loop
	go func() { errs <- first(ctx) }()
	go func() { errs <- second(ctx) }()
	one := <-errs
	if errors.Is(one, runner.ErrRestart) {
		if onRestart != nil {
			go onRestart(ctx)
		}
		waitIdle(ctx, idle, poll)
	}
	cancel()
	return mostTelling(one, <-errs)
}

// awaitRestart holds new claims and keeps the heartbeat going while running
// jobs finish before the restart, so the board still shows the runner online.
func (a *app) awaitRestart(ctx context.Context, server, token string) {
	if a.control != nil {
		a.control.SetRestarting()
	}
	hb := a.newBeat(server)
	for ctx.Err() == nil {
		if err := hb.Heartbeat(ctx, token); err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(idlePoll):
			}
		}
	}
}

// waitIdle returns once idle reports true, or ctx ends.
func waitIdle(ctx context.Context, idle func() bool, poll time.Duration) {
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for !idle() {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func mostTelling(a, b error) error {
	for _, target := range []error{runner.ErrRevoked, runner.ErrRestart} {
		if errors.Is(a, target) {
			return a
		}
		if errors.Is(b, target) {
			return b
		}
	}
	return cmp.Or(a, b)
}

func (a *app) install(ctx context.Context) error {
	installed, err := a.installBinary(ctx)
	if err != nil {
		return err
	}
	path, err := runner.InstallLaunchAgent(a.home, installed)
	if err != nil {
		return err
	}
	if err = a.load(path); err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, "Installed and loaded", path)
	a.linkCLI(installed)
	return nil
}

// linkCLI puts `factory-runner` on PATH so scripts, cron and agents can drive the
// runner with no menu bar. Best-effort: the menu bar works without it.
func (a *app) linkCLI(installed string) {
	link, err := runner.LinkCLI(a.home, installed)
	if err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
		return
	}
	fmt.Fprintln(a.stdout, "Command available as", link)
}

// installBinary installs this executable's app and seals it, so the LaunchAgent
// runs from a bundle, which macOS notifications need.
func (a *app) installBinary(ctx context.Context) (string, error) {
	installed, err := runner.InstallBinary(a.home, a.execPath, Release)
	if err != nil {
		return "", err
	}
	if err = a.sign(ctx, installed); err != nil {
		return "", fmt.Errorf("sign installed app: %w", err)
	}
	return installed, nil
}

// installFromApp runs `install` as a double-clicked .app, then opens the board's
// Runner page so the user can pair. Opening the page is best-effort: installing
// and loading the LaunchAgent is the point, and a windowless app can't tell the
// user anything else. The bundle's binary replaces the installed one when their
// releases differ, so reinstalling the app upgrades it; a stale bundle is put
// right again by the next self-update. The plist is rewritten and reloaded
// every time, which restarts the runner on the new binary.
func (a *app) installFromApp(ctx context.Context) int {
	installed := runner.InstalledBinaryPath(a.home)
	if _, err := os.Stat(installed); errors.Is(err, os.ErrNotExist) ||
		a.installedRelease(installed) != Release {
		installed, err = a.installBinary(ctx)
		if err != nil {
			fmt.Fprintln(a.stderr, "factory-runner:", err)
			return 1
		}
	} else if repaired, rerr := runner.RepairBundle(a.home, Release); rerr != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", rerr)
		return 1
	} else if repaired {
		if err = a.sign(ctx, installed); err != nil {
			fmt.Fprintln(a.stderr, "factory-runner: sign repaired app:", err)
			return 1
		}
	}
	if path, err := runner.InstallLaunchAgent(a.home, installed); err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
		return 1
	} else if err = a.load(path); err != nil {
		fmt.Fprintln(a.stderr, "factory-runner:", err)
		return 1
	}
	a.linkCLI(installed)
	cfg, _, err := a.loadConfig()
	if err != nil {
		return 0
	}
	root, err := runner.Origin(cfg.Server)
	if err != nil {
		return 0
	}
	if err = a.open(ctx, root+"/factory/runners"); err != nil {
		fmt.Fprintln(a.stderr, "factory-runner: open the runner page:", err)
	}
	return 0
}

// statusEvery is how often the running daemon rewrites the file `status` reads.
const statusEvery = 5 * time.Second

// watch keeps the status file current and runs the stall watchdog beside the
// daemon; the returned stop ends them and waits, so nothing writes after serve.
func (a *app) watch(ctx context.Context, loop jobLoop) func() {
	if a.control == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	reconcile := func() int {
		if rec, ok := loop.(interface{ Reconcile() int }); ok {
			return rec.Reconcile()
		}
		return 0
	}
	if a.log == nil {
		a.log = slog.Default()
	}
	dog := &runner.Watchdog{
		State: a.control.ClaimState, Reconcile: reconcile,
		KickJobs: a.control.KickJobs, Restart: a.control.RequestRestart,
		Log: a.log, Now: nil,
	}
	wg.Go(func() { dog.Run(ctx) })
	wg.Go(func() {
		t := time.NewTicker(statusEvery)
		defer t.Stop()
		for {
			if err := runner.WriteStatus(a.home, a.control.Report()); err != nil {
				a.log.Warn("could not write the status file", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
	return func() {
		cancel()
		wg.Wait()
	}
}

// status prints why this runner does or doesn't claim jobs, from what the
// running daemon last wrote.
func (a *app) status() error {
	report, err := runner.ReadStatus(a.home)
	if err != nil {
		return fmt.Errorf("the runner has not written a status (is it running?): %w", err)
	}
	fmt.Fprint(a.stdout, report.Render(time.Now()))
	return nil
}
