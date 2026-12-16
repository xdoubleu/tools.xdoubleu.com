package runner_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestStopSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "paused")
	c := runner.NewControl(path, "v1", nil)
	assert.False(t, c.Paused())

	require.NoError(t, c.SetPaused(true))
	assert.True(t, runner.NewControl(path, "v1", nil).Paused())

	require.NoError(t, c.SetPaused(false))
	require.NoError(t, c.SetPaused(false), "starting twice is fine")
	assert.False(t, runner.NewControl(path, "v1", nil).Paused())
}

func TestStopFailsWhereTheFlagCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	c := runner.NewControl(filepath.Join(dir, "paused", "x"), "v", nil)
	flag := runner.NewControl(filepath.Join(dir, "paused"), "v", nil)
	require.NoError(t, flag.SetPaused(true))
	require.Error(t, c.SetPaused(true))
	assert.False(t, c.Paused())
}

func TestStoppedRunnerKeepsBeatingUntilItsJobEnds(t *testing.T) {
	activity := runner.NewActivity(awakeStub())
	c := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", activity)
	require.NoError(t, activity.Begin())
	require.NoError(t, c.SetPaused(true))

	assert.False(t, c.Quiet())
	assert.Equal(t, "Stopping after the current job", c.Snapshot().Line())

	activity.End()
	assert.True(t, c.Quiet())
	assert.Equal(t, "Stopped", c.Snapshot().Line())
}

func TestStatusLines(t *testing.T) {
	assert.Equal(t, "Idle", status(func(*runner.Status) {}).Line())
	busy := status(func(s *runner.Status) { s.Busy = true })
	assert.Equal(t, "Running a job", busy.Line())
	draining := status(func(s *runner.Status) { s.Busy, s.Draining = true, true })
	assert.Equal(t, "Updating after current jobs", draining.Line())
}

func TestARequestedCheckSkipsTheHourlyWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	control := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", nil)
	upd := newFakeUpdater(false, nil)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	hb := newScripted(func(call int) error {
		if call == 1 {
			upd.waitCalled()
			control.RequestCheck()
		}
		if call == 4 {
			cancel()
		}
		return nil
	}, cancel)
	require.NoError(t, runner.RunForTest(ctx, hb, "frt_x", newQuiet(),
		options(upd, nil, control),
		func(context.Context, time.Duration) { time.Sleep(5 * time.Millisecond) },
		func() time.Time { return now }))
	assert.Equal(t, 2, int(upd.calls.Load()))
}

func TestMenuLines(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 10, 0, time.UTC)
	beat := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

	l := status(func(s *runner.Status) {
		s.LastHeartbeat, s.Update = beat, "no newer release"
	}).MenuLines("965ebd6df00af8dd973a92e2d9f3b93b8d3c0162", now)
	assert.Equal(t, runner.MenuLines{
		Header:    "Factory Runner 965ebd6",
		Status:    "Idle",
		Heartbeat: "Last heartbeat 10s ago",
		Update:    "Update: no newer release",
	}, l)

	l = status(func(s *runner.Status) { s.Paused = true }).MenuLines("dev", now)
	assert.Equal(t, "Factory Runner dev", l.Header)
	assert.Equal(t, "Offline on the board", l.Heartbeat)
	assert.Equal(t, "No update check yet", l.Update)

	fresh := status(func(*runner.Status) {}).MenuLines("dev", now)
	assert.Equal(t, "No heartbeat yet", fresh.Heartbeat)
}

// status builds a zero Status and lets set fill in what a case needs.
func status(set func(*runner.Status)) runner.Status {
	var s runner.Status
	set(&s)
	return s
}

func TestARequestedCheckWaitsForAJobToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	control := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", nil)
	activity := runner.NewActivity(awakeStub())
	require.NoError(t, activity.Begin())
	upd := newFakeUpdater(false, nil)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	control.RequestCheck()
	hb := newScripted(func(call int) error {
		if call == 3 {
			activity.End()
		}
		if call == 6 {
			upd.waitCalled()
			cancel()
		}
		return nil
	}, cancel)
	require.NoError(t, runner.RunForTest(ctx, hb, "frt_x", newQuiet(),
		options(upd, activity, control),
		func(context.Context, time.Duration) { time.Sleep(time.Millisecond) },
		func() time.Time { return now }))
	assert.GreaterOrEqual(t, int(upd.calls.Load()), 1)
}

func TestARequestedCheckIsRefusedWhileStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	control := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", nil)
	require.NoError(t, control.SetPaused(true))
	control.RequestCheck()
	upd := newFakeUpdater(false, nil)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	// A stopped idle runner never heartbeats, so the loop's sleep ends the test.
	hb := newScripted(nil, cancel)
	require.NoError(t, runner.RunForTest(ctx, hb, "frt_x", newQuiet(),
		options(upd, nil, control),
		func(context.Context, time.Duration) { cancel() },
		func() time.Time { return now }))
	assert.Zero(t, upd.calls.Load())
	assert.Contains(t, control.Snapshot().Update, "stopped")
}

func TestARequestedCheckCutsAHeldHeartbeatShort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	control := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", nil)
	upd := newFakeUpdater(false, nil)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	held := make(chan struct{})
	hb := &holdingBeat{held: held, once: sync.Once{}}
	go func() {
		<-held
		control.RequestCheck()
	}()
	done := make(chan error, 1)
	go func() {
		done <- runner.RunForTest(ctx, hb, "frt_x", newQuiet(),
			options(upd, nil, control),
			func(context.Context, time.Duration) { time.Sleep(time.Millisecond) },
			func() time.Time { return now })
	}()
	upd.waitCalled()
	cancel()
	require.NoError(t, <-done)
}

// holdingBeat blocks like the server's held heartbeat until its context ends.
type holdingBeat struct {
	held chan struct{}
	once sync.Once
}

func (h *holdingBeat) Heartbeat(ctx context.Context, _ string) error {
	h.once.Do(func() { close(h.held) })
	<-ctx.Done()
	return ctx.Err()
}

func TestStatusShowsTheConfigMode(t *testing.T) {
	c := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v1", nil)
	assert.Empty(t, c.Snapshot().Mode)

	c.SetModeSource(func() string { return runner.ModeClaude })
	s := c.Snapshot()
	assert.Equal(t, runner.ModeClaude, s.Mode)
	assert.Equal(t, "Idle", s.MenuLines("v1", time.Now()).Status)

	c.SetModeSource(func() string { return runner.ModeOff })
	assert.Equal(t, "Not claiming: mode is off",
		c.Snapshot().MenuLines("v1", time.Now()).Status)

	c.SetUnpaired()
	assert.Equal(t, "Not paired", c.Snapshot().MenuLines("v1", time.Now()).Status)
	c.MarkPaired()
	select {
	case <-c.AwaitPaired():
	default:
		t.Fatal("MarkPaired did not signal")
	}
	assert.False(t, c.Snapshot().Unpaired)
}

func TestRestartingHoldsUntilSet(t *testing.T) {
	c := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v1", nil)
	assert.False(t, c.Restarting())
	c.SetRestarting()
	assert.True(t, c.Restarting())
}

func TestMenuShowsWhyJobsAreOff(t *testing.T) {
	c := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v", nil)
	assert.Empty(t, c.JobsOff())

	c.SetJobsOff("container 0.1 unsupported")
	assert.Equal(t, "container 0.1 unsupported", c.JobsOff())
	assert.Contains(t, c.Snapshot().Claim.Reason, "jobs off: container 0.1 unsupported")
	menu := c.Snapshot().MenuLines("v", time.Now())
	assert.Contains(t, menu.Status, "jobs off: container 0.1 unsupported")

	c.SetJobsOff("")
	assert.Empty(t, c.JobsOff())
}

func pull(number int, handler string) runner.LingeringPull {
	return runner.LingeringPull{URL: "", Number: number, Reason: "", Handler: handler}
}

func TestMenuShowsTheLingeringPullRequestsHoldingPickup(t *testing.T) {
	now := time.Now()
	line := func(set func(*runner.Status)) string {
		return status(set).MenuLines("dev", now).Status
	}
	assert.Equal(t, "Paused: 2 lingering PRs",
		line(func(s *runner.Status) { s.Lingering = 2 }))
	assert.Equal(t, "Paused: 1 lingering PR",
		line(func(s *runner.Status) { s.Lingering = 1 }))
	assert.Equal(t, "Paused: 5 lingering PRs (#1 fix job, #2 task job running, "+
		"#3 repair routine off, …)",
		line(func(s *runner.Status) {
			s.Lingering = 5
			s.LingeringPulls = []runner.LingeringPull{
				pull(1, "fix_job"), pull(2, "task_job"),
				pull(3, "routine_off"), pull(4, "none"),
			}
		}))
	assert.Equal(t, "Paused: 1 lingering PR (#9 unhandled)",
		line(func(s *runner.Status) {
			s.Lingering = 1
			s.LingeringPulls = []runner.LingeringPull{pull(9, "none")}
		}))
	assert.Equal(t, "Running a job",
		line(func(s *runner.Status) { s.Lingering, s.Busy = 2, true }))
	assert.Equal(t, "Stopped",
		line(func(s *runner.Status) { s.Lingering, s.Paused = 2, true }))

	claiming := func(s *runner.Status) {
		s.Lingering, s.Claim = 2, runner.ClaimState{
			Claiming: true, Reason: "", Owner: false, Draining: false, JobsOff: "",
			Running: 0, Max: 1, Jobs: nil, Queued: runner.QueuedUnknown, Disks: nil,
		}
	}
	assert.Equal(t, "Paused: 2 lingering PRs", line(claiming))
	assert.Contains(t, line(func(s *runner.Status) {
		claiming(s)
		s.Busy = true
	}), "Claiming")
}

func TestControlSnapshotCarriesTheRecordedLingeringCount(t *testing.T) {
	c := runner.NewControl(filepath.Join(t.TempDir(), "paused"), "v1", nil)
	c.RecordLingering(3)
	assert.Equal(t, 3, c.Snapshot().Lingering)
}
