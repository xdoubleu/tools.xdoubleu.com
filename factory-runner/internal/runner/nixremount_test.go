package runner_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

type diskutilFake struct {
	calls [][]string
	exit  map[string]int
	err   error
}

func (d *diskutilFake) Exec(
	_ context.Context, argv []string, _ io.Reader, out io.Writer,
) (int, error) {
	d.calls = append(d.calls, argv)
	_, _ = io.WriteString(out, "boom\n")
	if d.err != nil {
		return 0, d.err
	}
	return d.exit[argv[1]], nil
}

func TestRemountEjectsThenAttachesAtTheSameMountPoint(t *testing.T) {
	fake := &diskutilFake{calls: nil, exit: nil, err: nil}
	m := runner.NixRemounter{Dir: "/h/wardcase/nix", Exec: fake}
	require.NoError(t, m.Remount(context.Background()))
	require.Len(t, fake.calls, 2)
	assert.Equal(t,
		[]string{"diskutil", "eject", "force", "/h/wardcase/nix"}, fake.calls[0])
	assert.Equal(t, []string{
		"diskutil", "image", "attach", "--nobrowse", "--mountOptions", "noowners",
		"--mountPoint", "/h/wardcase/nix", "/h/wardcase/nix-store.sparsebundle",
	}, fake.calls[1])
}

func TestRemountSurvivesAFailedEjectButNotAFailedAttach(t *testing.T) {
	fake := &diskutilFake{calls: nil, exit: map[string]int{"eject": 1}, err: nil}
	m := runner.NixRemounter{Dir: "/d/nix", Exec: fake}
	require.NoError(t, m.Remount(context.Background()))

	fake = &diskutilFake{
		calls: nil, exit: map[string]int{"eject": 1, "image": 2}, err: nil,
	}
	err := runner.NixRemounter{Dir: "/d/nix", Exec: fake}.Remount(context.Background())
	require.ErrorContains(t, err, "image exited 2")
	require.ErrorContains(t, err, "eject exited 1")

	fake = &diskutilFake{calls: nil, exit: nil, err: errors.New("no diskutil")}
	require.ErrorContains(t,
		runner.NixRemounter{Dir: "/d/nix", Exec: fake}.Remount(context.Background()),
		"no diskutil")
}

// remountEnv is a runner whose store preflight fails until remounted.
func remountEnv(t *testing.T) (*jobEnv, *int, *bool, *time.Time) {
	t.Helper()
	env := newEnv(t, deadNix)
	now := time.Now()
	env.runner.Now = func() time.Time { return now }
	var mounts int
	healthy := false
	env.runner.Preflight = func(context.Context) error {
		if healthy {
			return nil
		}
		return runner.NixStoreFault(errors.New("store/ is empty"))
	}
	env.runner.Remount = func(context.Context) error {
		mounts++
		healthy = true
		return nil
	}
	return env, &mounts, &healthy, &now
}

func TestADeadStoreIsReattachedAndClaimsResume(t *testing.T) {
	env, mounts, healthy, _ := remountEnv(t)
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, *mounts)
	assert.True(t, *healthy)
	assert.Empty(t, env.runner.Fault())
}

func TestAFailedReattachBacksOffAndIsTheStallReason(t *testing.T) {
	env := newEnv(t, deadNix)
	now := time.Now()
	env.runner.Now = func() time.Time { return now }
	env.runner.Preflight = func(context.Context) error {
		return runner.NixStoreFault(errors.New("store/ is empty"))
	}
	mounts := 0
	env.runner.Remount = func(context.Context) error {
		mounts++
		return errors.New("attach failed")
	}
	next := func() {
		_, err := env.runner.Next(context.Background())
		require.NoError(t, err)
	}
	next()
	assert.Equal(t, 1, mounts)
	assert.Contains(t, env.runner.Fault(), "re-attaching the Nix store failed (attempt 1")
	assert.Contains(t, env.runner.Fault(), "attach failed")

	now = now.Add(31 * time.Second)
	next()
	assert.Equal(t, 1, mounts, "backed off for a minute")

	now = now.Add(time.Minute)
	next()
	assert.Equal(t, 2, mounts)
	assert.Contains(t, env.runner.Fault(), "attempt 2, next try in 2m0s")

	for range 12 {
		now = now.Add(time.Hour)
		next()
	}
	assert.True(t, strings.Contains(env.runner.Fault(), "next try in 30m0s"),
		env.runner.Fault())
}

func TestAnotherPreflightFailureIsNotReattached(t *testing.T) {
	env := newEnv(t, deadNix)
	env.runner.Preflight = func(context.Context) error { return errors.New("files") }
	env.runner.Remount = func(context.Context) error {
		t.Fatal("only a store fault is remounted")
		return nil
	}
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
}

func TestARunningJobBlocksTheReattach(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	env := newEnv(t, func(context.Context, runner.SandboxSpec) (int, error) {
		started <- struct{}{}
		<-release
		return 0, nil
	}, newJob())
	var failing bool
	env.runner.Preflight = func(context.Context) error {
		if failing {
			return runner.NixStoreFault(errors.New("store/ is empty"))
		}
		return nil
	}
	env.runner.Remount = func(context.Context) error {
		t.Fatal("never detach while a VM runs")
		return nil
	}
	go func() { _, _ = env.runner.Next(context.Background()) }()
	<-started
	failing = true
	_, err := env.runner.Next(context.Background())
	require.NoError(t, err)
	close(release)
}

func TestTheStorePreflightFailsWithErrNixStore(t *testing.T) {
	err := runner.NixStorePreflight(t.TempDir() + "/gone")(context.Background())
	require.ErrorIs(t, err, runner.ErrNixStore)
}
