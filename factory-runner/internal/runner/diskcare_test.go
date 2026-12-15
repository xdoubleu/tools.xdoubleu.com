//nolint:exhaustruct // tests set only the fields they exercise
package runner_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func sweepNow() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }

func TestStaleImages(t *testing.T) {
	old := sweepNow().Add(-10 * 24 * time.Hour).Format("2006-01-02 15:04:05 -0700 MST")
	fresh := sweepNow().Add(-2 * 24 * time.Hour).Format("2006-01-02 15:04:05 -0700 MST")
	lines := []string{
		"sha:a|ghcr.io/x/sandbox:v1|" + old,   // the configured image
		"sha:b|ghcr.io/x/other:v0|" + old,     // old and unused
		"sha:c|ghcr.io/x/other:v2|" + fresh,   // too young
		"sha:d|<none>:<none>|" + old,          // dangling and old
		"garbage",                             // not a line
		"sha:e|ghcr.io/x/other:v9|not a time", // unreadable age
	}
	got := runner.StaleImagesForTest(lines, "ghcr.io/x/sandbox:v1", sweepNow())
	assert.Equal(t, []string{"sha:b", "sha:d"}, got)
}

func TestParseDF(t *testing.T) {
	free, err := runner.ParseDFForTest("Filesystem 1024-blocks Used Available " +
		"Capacity Mounted on\n/dev/vda1 100000 60000 40000 60% /var/lib/docker\n")
	require.NoError(t, err)
	assert.Equal(t, uint64(40000*1024), free)
	_, err = runner.ParseDFForTest("nothing")
	assert.Error(t, err)
	_, err = runner.ParseDFForTest("h\na b c x d e")
	assert.Error(t, err)
}

type fakeExec struct {
	calls []string
	out   map[string]string
	code  int
	err   error
}

func (f *fakeExec) Exec(
	_ context.Context, argv []string, _ io.Reader, out io.Writer,
) (int, error) {
	line := strings.Join(argv, " ")
	f.calls = append(f.calls, line)
	for k, v := range f.out {
		if strings.Contains(line, k) {
			_, _ = io.WriteString(out, v)
		}
	}
	return f.code, f.err
}

func TestDockerFree(t *testing.T) {
	ex := &fakeExec{out: map[string]string{
		"df": "h\n/dev/x 1 1 2048 1% /var/lib/docker\n",
	}}
	free, err := runner.DockerFree(context.Background(), ex)
	require.NoError(t, err)
	assert.Equal(t, uint64(2048*1024), free)
	_, err = runner.DockerFree(context.Background(), &fakeExec{code: 1})
	assert.Error(t, err)
	_, err = runner.DockerFree(context.Background(),
		&fakeExec{err: errors.New("no colima")})
	assert.Error(t, err)
}

func TestSweepPrunesAndAlertsOnce(t *testing.T) {
	old := sweepNow().Add(-10 * 24 * time.Hour).Format("2006-01-02 15:04:05 -0700 MST")
	ex := &fakeExec{out: map[string]string{
		"image ls": "sha:a|keep:1|" + old + "\nsha:b|old:1|" + old + "\n",
	}}
	var alerts []string
	cleaned := 0
	mon := &runner.DiskMonitor{Disks: []runner.Disk{disk("volume", 1<<30, nil)}}
	s := &runner.DiskSweeper{
		Exec: ex, Image: "keep:1", CleanJobs: func(context.Context) { cleaned++ },
		Monitor: mon, Alert: func(m string) { alerts = append(alerts, m) },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: sweepNow,
	}
	s.Sweep(context.Background())
	s.Sweep(context.Background())
	assert.Equal(t, 2, cleaned)
	assert.Len(t, alerts, 1, "a standing problem is raised once")
	assert.Contains(t, alerts[0], "disk nearly full: /volume")
	joined := strings.Join(ex.calls, "\n")
	assert.Contains(t, joined, "docker container prune --force --filter until=24h")
	assert.Contains(t, joined, "docker image rm sha:b")
	assert.NotContains(t, joined, "image rm sha:a")
}

func TestSweepQuietWhenRoomReturns(t *testing.T) {
	var alerts []string
	mon := &runner.DiskMonitor{Disks: []runner.Disk{disk("volume", 50<<30, nil)}}
	s := &runner.DiskSweeper{
		Exec: &fakeExec{code: 1}, Monitor: mon,
		Alert: func(m string) { alerts = append(alerts, m) },
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	s.Sweep(context.Background())
	assert.Empty(t, alerts)
}

func TestRunSweepsAtStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	s := &runner.DiskSweeper{
		CleanJobs: func(context.Context) { n++; cancel() },
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	s.Run(ctx)
	assert.Equal(t, 1, n)
}

func TestStatusShowsDisks(t *testing.T) {
	r := runner.StatusReport{Written: sweepNow(), Claim: runner.ClaimState{
		Disks:  []runner.DiskReading{{Name: "volume", Free: 40 << 30, Known: true}},
		Queued: runner.QueuedUnknown,
	}}
	assert.Contains(t, r.Render(sweepNow()), "Disk free:  volume 40 GB")
}
