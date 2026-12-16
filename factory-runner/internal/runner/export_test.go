package runner

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// BundleInfoPlistForTest returns the Info.plist of a made-up bundle.
func BundleInfoPlistForTest() string {
	return strings.ReplaceAll(bundleInfoPlist, "__RELEASE__", "v1")
}

// NewKeychainWith returns a Keychain whose `security` calls go to run.
func NewKeychainWith(run func(args ...string) ([]byte, int, error)) *Keychain {
	return &Keychain{run: run}
}

// RunForTest runs the daemon loop with a stubbed sleep and a clock that advances
// only by what the loop sleeps.
func RunForTest(
	ctx context.Context,
	hb Heartbeater,
	token string,
	log *slog.Logger,
	opts Options,
	sleep func(context.Context, time.Duration),
	clk func() time.Time,
) error {
	return run(ctx, hb, token, log, opts, clock{Sleep: sleep, Now: clk})
}

// NewCaffeinateWith returns a Caffeinate with its process starter replaced.
func NewCaffeinateWith(start func(pid int) (func(), error)) *Caffeinate {
	return &Caffeinate{start: start}
}

// SetExecutable points an Updater at another executable.
func (u *Updater) SetExecutable(path string) {
	u.inner.ExecutablePath = func() (string, error) { return path, nil }
}

// SetExecutableError makes an Updater fail to find its executable.
func (u *Updater) SetExecutableError(err error) {
	u.inner.ExecutablePath = func() (string, error) { return "", err }
}

// SleepForTest exposes the real sleep.
func SleepForTest(ctx context.Context, d time.Duration) { sleepCtx(ctx, d) }

// LaunchAgentPlistForTest exposes the plist renderer.
func LaunchAgentPlistForTest(
	homeDir, execPath string,
) string {
	return launchAgentPlist(homeDir, execPath)
}

// SystemFilesWith reads the file counts through sysctl.
func SystemFilesWith(sysctl func(string) (uint32, error)) (uint32, uint32, error) {
	return systemFiles(sysctl)
}

// RaiseFileLimitWith raises the open-file limit through the given getrlimit and
// setrlimit.
func RaiseFileLimitWith(
	want uint64,
	get func(int, *unix.Rlimit) error,
	set func(int, *unix.Rlimit) error,
) (uint64, uint64, error) {
	return raiseFileLimit(want, get, set)
}

// NewPhaseTimings builds phase times for tests.
func NewPhaseTimings(
	agent, publish, ci, merge time.Duration,
	retries map[string]int,
) *PhaseTimes {
	return &PhaseTimes{
		Agent: agent, Gates: 0, Publish: publish, CI: ci, Merge: merge,
		Retries: retries,
	}
}

// StaleImagesForTest exposes staleImages.
func StaleImagesForTest(lines []string, keep string, now time.Time) []string {
	return staleImages(lines, keep, now)
}

// ParseDFForTest exposes parseDF.
func ParseDFForTest(out string) (uint64, error) { return parseDF(out) }
