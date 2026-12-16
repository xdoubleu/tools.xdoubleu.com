package runner

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

const (
	// SweepEvery is how often the disk sweep runs after the one at start.
	SweepEvery = time.Hour
	// stoppedAge and imageAge are how long a stopped container or an image
	// must have existed before the sweep removes it.
	stoppedAge = 24 * time.Hour
	imageAge   = 7 * 24 * time.Hour
	dockerBin  = "docker"
	// dockerDisk is the path inside the Colima VM that holds Docker's data.
	dockerDisk   = "/var/lib/docker"
	imageCreated = "2006-01-02 15:04:05 -0700 MST"
	kilobyte     = 1024
	dfFields     = 6
	dfMinLines   = 2
	dfAvailable  = 3
	imageFields  = 3
)

// DockerFree reads the free bytes of Docker's disk inside the Colima VM.
func DockerFree(ctx context.Context, exec Execer) (uint64, error) {
	var out bytes.Buffer
	code, err := exec.Exec(ctx,
		[]string{"colima", "ssh", "--", "df", "-Pk", dockerDisk}, nil, &out)
	if err != nil {
		return 0, fmt.Errorf("colima df: %w", err)
	}
	if code != 0 {
		return 0, fmt.Errorf("colima df failed (exit %d)", code)
	}
	return parseDF(out.String())
}

// parseDF reads the available kilobytes of `df -Pk`'s one data line.
func parseDF(out string) (uint64, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < dfMinLines {
		return 0, fmt.Errorf("unexpected df output %q", out)
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < dfFields {
		return 0, fmt.Errorf("unexpected df line %q", lines[len(lines)-1])
	}
	kb, err := strconv.ParseUint(f[dfAvailable], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("df available %q: %w", f[dfAvailable], err)
	}
	return kb * kilobyte, nil
}

// staleImages picks the images to remove from `docker image ls` lines of
// "<id>|<ref>|<created>": older than imageAge, not the sandbox image keep, and the
// runner's own kind: a wardcase image of another version, or a dangling one.
// An image another tool keeps for its sandboxes (OpenShell's supervisor, which
// no container uses between jobs) is never listed. Docker refuses to remove one
// a container still uses.
func staleImages(lines []string, keep string, now time.Time) []string {
	var ids []string
	for _, line := range lines {
		f := strings.SplitN(strings.TrimSpace(line), "|", imageFields)
		if len(f) != imageFields || f[0] == "" {
			continue
		}
		if keep != "" && (f[1] == keep || strings.HasSuffix(f[1], "/"+keep)) {
			continue
		}
		if !ownImage(f[1]) {
			continue
		}
		created, err := time.Parse(imageCreated, f[2])
		if err != nil || now.Sub(created) < imageAge {
			continue
		}
		ids = append(ids, f[0])
	}
	return ids
}

// ownImage says whether ref is an image the runner may remove: a wardcase image
// or a dangling one.
func ownImage(ref string) bool {
	if ref == "<none>:<none>" {
		return true
	}
	name, _, _ := strings.Cut(ref, ":")
	return strings.HasPrefix(name[strings.LastIndex(name, "/")+1:], "wardcase")
}

// DiskSweeper keeps the runner's own footprint bounded.
type DiskSweeper struct {
	Exec Execer
	// Image is the configured sandbox image, never removed.
	Image string
	// CleanJobs deletes the job folders of finished tasks (never a running
	// job's); nil skips.
	CleanJobs func(context.Context)
	Monitor   *DiskMonitor
	// Alert reports a disk still below the threshold after a sweep, once per
	// distinct message.
	Alert func(string)
	Log   *slog.Logger
	Now   func() time.Time

	alerted string
}

func (s *DiskSweeper) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Run sweeps now and then every SweepEvery until ctx ends.
func (s *DiskSweeper) Run(ctx context.Context) {
	t := time.NewTicker(SweepEvery)
	defer t.Stop()
	for {
		s.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Sweep removes finished job folders, containers stopped for a day and
// images unused for a week, then alerts when a disk is still below the
// threshold. Failures are logged; the next sweep tries again.
func (s *DiskSweeper) Sweep(ctx context.Context) {
	if s.CleanJobs != nil {
		s.CleanJobs(ctx)
	}
	s.pruneDocker(ctx)
	if s.Monitor == nil {
		return
	}
	msg := s.Monitor.Low(s.Monitor.Probe(ctx))
	if msg == "" {
		s.alerted = ""
		return
	}
	s.Log.Warn("the disk is still low after the sweep", "reason", msg)
	if s.Alert != nil && msg != s.alerted {
		s.alerted = msg
		s.Alert("The sweep could not free enough space: " + msg)
	}
}

func (s *DiskSweeper) docker(ctx context.Context, args ...string) ([]byte, bool) {
	var out bytes.Buffer
	code, err := s.Exec.Exec(ctx, append([]string{dockerBin}, args...), nil, &out)
	if err != nil || code != 0 {
		s.Log.Warn("disk sweep: docker", "args", args, "exit", code, "err", err)
		return nil, false
	}
	return out.Bytes(), true
}

func (s *DiskSweeper) pruneDocker(ctx context.Context) {
	if s.Exec == nil {
		return
	}
	// Only stopped containers: a running sandbox is never touched.
	s.docker(ctx, "container", "prune", "--force",
		"--filter", "until="+stoppedAge.String())
	out, ok := s.docker(ctx, "image", "ls", "--all", "--no-trunc",
		"--format", "{{.ID}}|{{.Repository}}:{{.Tag}}|{{.CreatedAt}}")
	if !ok {
		return
	}
	for _, id := range staleImages(strings.Split(string(out), "\n"), s.Image, s.now()) {
		if _, removed := s.docker(ctx, "image", "rm", id); removed {
			s.Log.Info("removed unused image", "image", id)
		}
	}
}
