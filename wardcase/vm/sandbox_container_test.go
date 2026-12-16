package vm_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

// scriptedExec records every host command and answers from a handler.
type scriptedExec struct {
	mu     sync.Mutex
	calls  [][]string
	answer func(argv []string) (int, string, error)
	// onExec sees a `container exec` as it runs, while the env file still exists.
	onExec func(argv []string, stdin string)
}

func (e *scriptedExec) Exec(
	_ context.Context,
	argv []string,
	stdin io.Reader,
	out io.Writer,
) (int, error) {
	e.mu.Lock()
	e.calls = append(e.calls, argv)
	e.mu.Unlock()
	if len(argv) > 1 && argv[1] == "exec" && e.onExec != nil {
		var in []byte
		if stdin != nil {
			in, _ = io.ReadAll(stdin)
		}
		e.onExec(argv, string(in))
	}
	code, text, err := 0, "", error(nil)
	if e.answer != nil {
		code, text, err = e.answer(argv)
	}
	_, _ = io.WriteString(out, text)
	return code, err
}

func (e *scriptedExec) find(verb string) [][]string {
	var found [][]string
	for _, c := range e.calls {
		if len(c) > 1 && strings.Join(c[:2], " ") == "container "+verb {
			found = append(found, c)
		}
	}
	return found
}

func newExecScript(answer func(argv []string) (int, string, error)) *scriptedExec {
	return &scriptedExec{
		mu:     sync.Mutex{},
		calls:  nil,
		answer: answer,
		onExec: nil,
	}
}

// steps names each recorded command by what it does, in order.
func (e *scriptedExec) steps() []string {
	var out []string
	for _, c := range e.calls {
		switch {
		case c[0] != "container":
			out = append(out, c[0]+" "+c[1])
		case c[1] == "network":
			out = append(out, "network "+c[2])
		default:
			out = append(out, c[1])
		}
	}
	return out
}

const hostRoutes = `Routing tables

Internet:
Destination        Gateway            Flags               Netif Expire
default            192.168.128.1      UGScg                 en0
127                127.0.0.1          UCS                   lo0
192.168.128/23     link#11            UCS                   en0      !
`

func sandboxWith(t *testing.T, exec *scriptedExec) *vm.ContainerSandbox {
	t.Helper()
	return &vm.ContainerSandbox{
		Image:       "factory-job:test",
		Exec:        exec,
		Proxy:       nil,
		GoModCache:  "",
		NPMCache:    "",
		NixStore:    "",
		NixStoreMax: 0, ImageNix: false,
		CPUs:      "",
		Memory:    "",
		ProxyPort: 0,
		TempDir:   t.TempDir(),
	}
}

func spec(t *testing.T, log io.Writer) vm.SandboxSpec {
	t.Helper()
	return vm.SandboxSpec{
		CloneDir:    "/data/jobs/j1/clone",
		OutcomeDir:  "/data/jobs/j1/outcome",
		SessionDir:  "/data/sessions/t1",
		Env:         map[string]string{"WARDCASE_RUN": "0a1b2c3d-4e5f", "SECRET": "s3cret"},
		Command:     []string{"claude", "-p"},
		Proxy:       nil,
		Stdin:       "do the thing",
		Log:         log,
		Mounts:      nil,
		SkipInstall: false,
	}
}

func routesAnswer(argv []string) (int, string, error) {
	if argv[0] == "netstat" {
		return 0, hostRoutes, nil
	}
	return 0, "", nil
}

func TestTheSandboxStartsAPlaceholderVMOnItsOwnNetworkThenRunsTheJobInIt(t *testing.T) {
	var envFile, envBody string
	exec := newExecScript(routesAnswer)
	exec.onExec = func(argv []string, stdin string) {
		assert.Equal(t, "do the thing", stdin)
		for i, a := range argv {
			if a == "--env-file" {
				envFile = argv[i+1]
			}
		}
		body, err := os.ReadFile(envFile)
		require.NoError(t, err)
		envBody = string(body)
		info, err := os.Stat(envFile)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	var gateway string
	box := sandboxWith(t, exec)
	box.Proxy = &fakeProxy{
		gateway: &gateway, err: nil, port: nil,
		onStop: func() {
			exec.mu.Lock()
			defer exec.mu.Unlock()
			exec.calls = append(exec.calls, []string{"proxy", "stop"})
		},
	}

	code, err := box.Run(context.Background(), spec(t, &bytes.Buffer{}))
	require.NoError(t, err)
	assert.Zero(t, code)

	assert.Equal(t, "10.231.7.1", gateway)
	assert.Equal(t, []string{
		"kill", "delete", "network delete", // whatever a crash left behind
		"netstat -rn", "network create", "run", "exec",
		"proxy stop", // before the VM goes
		"kill", "delete", "network delete",
	}, exec.steps())

	create := exec.find("network")[1]
	assert.Contains(t, strings.Join(create, " "), "--internal --subnet 10.231.7.0/24")

	run := strings.Join(exec.find("run")[0], " ")
	for _, want := range []string{
		"--read-only", "--tmpfs /tmp", "--cap-drop ALL", "--user 1000:1000",
		"--network wardcase-0a1b2c3d4e5f",
		"type=bind,source=/data/jobs/j1/clone,target=/work",
		"type=bind,source=/data/jobs/j1/outcome,target=/outcome",
		"type=bind,source=/data/sessions/t1,target=/session",
		"--entrypoint sleep factory-job:test infinity",
	} {
		assert.Contains(t, run, want)
	}
	assert.NotContains(t, run, "readonly", "no cache mounts unless configured")

	assert.Contains(t, envBody, "WARDCASE_RUN=0a1b2c3d-4e5f\n")
	assert.Contains(t, envBody, "GOPROXY=file:///opt/gomodcache/cache/download,http://")
	assert.Contains(t, envBody, "/goproxy/\n")
	assert.Contains(t, envBody, "/npm/\n")
	assert.Contains(t, envBody, "GOVULNDB=http://")
	assert.Contains(t, envBody, "/govuln\n")
	assert.Contains(t, envBody, "WARDCASE_GATEWAY=10.231.7.1\n")
	assert.NoFileExists(t, envFile, "the env file is removed afterwards")

	// The secret is in the file, never in argv.
	for _, c := range exec.calls {
		assert.NotContains(t, strings.Join(c, " "), "s3cret")
	}
	execLine := strings.Join(exec.find("exec")[0], " ")
	assert.Contains(t, execLine, "--workdir /work wardcase-0a1b2c3d4e5f sh -c")
	assert.Contains(t, execLine, "npm ci")
	assert.True(t, strings.HasSuffix(execLine, "exec \"$@\" sh claude -p"), execLine)
}

func TestTheSandboxMountsTheRegistryCachesReadOnlyWhenConfigured(t *testing.T) {
	exec := newExecScript(routesAnswer)
	box := sandboxWith(t, exec)
	box.GoModCache = "/cache/go"
	box.NPMCache = "/cache/npm"
	box.CPUs = "2"
	box.Memory = "4G"

	_, err := box.Run(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)

	run := strings.Join(exec.find("run")[0], " ")
	assert.Contains(t, run, "type=bind,source=/cache/go,target=/gomodcache,readonly")
	assert.Contains(t, run, "type=bind,source=/cache/npm,target=/npmcache,readonly")
	assert.Contains(t, run, "--cpus 2 --memory 4G")
	execLine := strings.Join(exec.find("exec")[0], " ")
	assert.Contains(t, execLine, "cp -R /npmcache /tmp/npmcache")
}

func TestAJobWithoutAProxyStillUsesTheBakedCachesAndALocalPostgres(t *testing.T) {
	var envBody string
	exec := newExecScript(routesAnswer)
	exec.onExec = func(argv []string, _ string) {
		for i, a := range argv {
			if a == "--env-file" {
				body, err := os.ReadFile(argv[i+1])
				require.NoError(t, err)
				envBody = string(body)
			}
		}
	}

	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)

	assert.Contains(t, envBody, "GOPROXY=file:///opt/gomodcache/cache/download\n")
	assert.Contains(t, envBody, "npm_config_cache=/tmp/npmcache\n")
	assert.Contains(t, envBody, "npm_config_offline=true\n")
	assert.NotContains(t, envBody, "GOVULNDB")
	assert.Contains(t, envBody, "GOSUMDB=off\n")
	assert.Contains(t, envBody, "GOTOOLCHAIN=local\n")
	execLine := strings.Join(exec.find("exec")[0], " ")
	assert.Contains(t, execLine, "cp -R /opt/npmcache /tmp/npmcache")
	assert.Contains(t, execLine, `initdb" -D /tmp/pgdata -U postgres --auth=trust`)
	assert.Contains(t, execLine, "drop schema %I cascade")
}

func TestSetupInstallsNodeModulesForEachLockfileThatLacksThem(t *testing.T) {
	clone, bin := t.TempDir(), t.TempDir()
	for _, dir := range []string{"web", "done", "docs"} {
		require.NoError(t, os.MkdirAll(filepath.Join(clone, dir), 0o755))
	}
	for _, lock := range []string{
		"package-lock.json", "web/package-lock.json", "done/package-lock.json",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(clone, lock), []byte("{}"), 0o600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(clone, "done", "node_modules"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(clone, "done", "node_modules", "x"), nil, 0o600))
	npm := "#!/bin/sh\npwd >> \"$CALLS\"\n" +
		"[ \"$(basename \"$PWD\")\" != web ] || { echo 'E400 registry blip' >&2; exit 1; }\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "npm"), []byte(npm), 0o700))
	calls := filepath.Join(t.TempDir(), "calls")

	cmd := osexec.Command("sh", "-c", vm.NPMInstallScriptForTest())
	cmd.Dir = clone
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "CALLS="+calls)
	out, err := cmd.CombinedOutput()
	require.Error(t, err, "a failed install stops setup")

	got, err := os.ReadFile(calls)
	require.NoError(t, err)
	root, err := filepath.EvalSymlinks(clone)
	require.NoError(t, err)
	web := filepath.Join(root, "web")
	assert.Equal(t, root+"\n"+web+"\n"+web+"\n", string(got), "web is retried once")
	assert.Contains(t, string(out), "wardcase: npm ci failed twice in web")
	assert.Contains(t, string(out), "E400 registry blip")
}

func TestSetupFailsWhenNpmCiLeavesNodeModulesEmpty(t *testing.T) {
	clone, bin := t.TempDir(), t.TempDir()
	lock := `{"packages":{"node_modules/left-pad":{}}}`
	require.NoError(t, os.WriteFile(
		filepath.Join(clone, "package-lock.json"), []byte(lock), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "npm"),
		[]byte("#!/bin/sh\nmkdir -p node_modules\n"), 0o700))

	cmd := osexec.Command("sh", "-c", vm.NPMInstallScriptForTest())
	cmd.Dir = clone
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()

	require.Error(t, err)
	assert.Contains(t, string(out), "wardcase: npm ci failed twice in .")
}

func TestTheJobsExitCodeIsReturnedAndTheVMStillCleanedUp(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if len(argv) > 1 && argv[1] == "exec" {
			return 3, "", nil
		}
		return routesAnswer(argv)
	})
	code, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)
	assert.Equal(t, 3, code)
	last := exec.calls[len(exec.calls)-1]
	assert.Equal(t, []string{"container", "network", "delete", "wardcase-0a1b2c3d4e5f"},
		last)
}

func TestANetworkThatCannotBeCreatedOnOneSubnetTriesTheNext(t *testing.T) {
	exec := newExecScript(nil)
	exec.answer = func(argv []string) (int, string, error) {
		if argv[0] == "netstat" {
			return 0, hostRoutes, nil
		}
		if len(argv) > 3 && argv[2] == "create" && strings.Contains(strings.Join(argv, " "),
			"10.231.7.0/24") {
			return 1, "subnet in use", nil
		}
		return 0, "", nil
	}
	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)
	creates := exec.find("network")
	var subnets []string
	for _, c := range creates {
		if c[2] == "create" {
			subnets = append(subnets, c[len(c)-2])
		}
	}
	assert.Equal(t, []string{"10.231.7.0/24", "10.231.8.0/24"}, subnets)
}

func TestNoFreeSubnetFailsBeforeAnyVMStarts(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if argv[0] == "netstat" {
			return 0, "10/8   10.0.0.1   UGSc   en0\n172.16/12 x UGSc en1\n" +
				"192.168/16 x UGSc en2\n", nil
		}
		return 0, "", nil
	})
	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "no free subnet")
	assert.Empty(t, exec.find("run"))
}

func TestEverySubnetRefusedReportsWhyAndStartsNoVM(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if argv[0] == "netstat" {
			return 0, hostRoutes, nil
		}
		if len(argv) > 2 && argv[2] == "create" {
			return 1, "no vmnet", nil
		}
		return 0, "", nil
	})
	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "no vmnet")
	assert.Empty(t, exec.find("run"))
}

func TestARouteListThatCannotBeReadFailsTheJob(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if argv[0] == "netstat" {
			return -1, "", errors.New("netstat: not found")
		}
		return 0, "", nil
	})
	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "reading host routes")
}

func TestAVMThatFailsToStartFailsTheJobAndIsCleanedUp(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if len(argv) > 1 && argv[1] == "run" {
			return 1, "image not found", nil
		}
		return routesAnswer(argv)
	})
	_, err := sandboxWith(t, exec).Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "image not found")
	assert.Empty(t, exec.find("exec"))
	assert.Equal(t, "network", exec.calls[len(exec.calls)-1][1])
}

func TestAProxyThatCannotStartStopsTheJobBeforeTheAgentRuns(t *testing.T) {
	exec := newExecScript(routesAnswer)
	box := sandboxWith(t, exec)
	box.Proxy = &fakeProxy{
		gateway: new(string), err: errors.New("address in use"), port: nil,
		onStop: func() {},
	}
	_, err := box.Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "address in use")
	assert.Empty(t, exec.find("exec"))
	assert.NotEmpty(t, exec.find("kill"))
}

func TestAnEnvironmentValueWithALineBreakIsRefused(t *testing.T) {
	exec := newExecScript(routesAnswer)
	s := spec(t, io.Discard)
	s.Env["BAD"] = "a\nPATH=/evil"
	_, err := sandboxWith(t, exec).Run(context.Background(), s)
	require.ErrorContains(t, err, "line break")
	assert.Empty(t, exec.find("run"))
}

func TestCheckAcceptsTheMinimumContainerReleaseOrNewer(t *testing.T) {
	for name, tc := range map[string]struct {
		code    int
		out     string
		err     error
		wantErr string
	}{
		"supported":   {0, "container CLI version 1.6.1 (build: release)", nil, ""},
		"newer minor": {0, "container CLI version 1.7.1 (build: release)", nil, ""},
		"newer major": {0, "container CLI version 2.0.0", nil, ""},
		"older":       {0, "container CLI version 1.5.9", nil, "1.6 or newer is required"},
		"older major": {0, "container CLI version 0.9.0", nil, "1.6 or newer is required"},
		"unparsable":  {0, "container CLI", nil, "1.6 or newer is required"},
		"missing":     {-1, "", errors.New("container: not found"), "not usable"},
		"bad status":  {2, "boom", nil, "not usable"},
	} {
		exec := newExecScript(func([]string) (int, string, error) {
			return tc.code, tc.out, tc.err
		})
		err := sandboxWith(t, exec).Check(context.Background())
		if tc.wantErr == "" {
			require.NoError(t, err, name)
		} else {
			require.ErrorContains(t, err, tc.wantErr, name)
		}
	}
}

func TestSubnetsAvoidEveryHostRouteThatOverlaps(t *testing.T) {
	routes := hostRoutes +
		"10.231.7/24       link#20            UC            bridge100\n" +
		"10.231.8.0/22     link#21            UC            utun3\n" +
		"10.231.20.5       link#21            UHW           utun3\n" +
		"192.168           link#2             UC            en1\n"
	got := vm.FreeSubnets(routes, 3)
	assert.Equal(t, []string{"10.231.12.0/24", "10.231.13.0/24", "10.231.14.0/24"}, got)
}

func TestARouteTableWithNoOverlapStartsAtTheFirstSubnet(t *testing.T) {
	assert.Equal(t, []string{"10.231.7.0/24"}, vm.FreeSubnets(hostRoutes, 1))
}

func TestAVPNHoldingTenSlashEightMovesTheJobNetworkToAnotherRange(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if argv[0] == "netstat" {
			return 0, "10/8   10.0.0.1   UGSc   utun3\n", nil
		}
		return 0, "", nil
	})
	var gateway string
	box := sandboxWith(t, exec)
	box.Proxy = &fakeProxy{
		gateway: &gateway, err: nil, port: nil, onStop: func() {},
	}
	_, err := box.Run(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)
	assert.Equal(t, "172.29.7.1", gateway)
}

func TestASpecTheVMCannotCarryFaithfullyIsRefusedBeforeAnythingStarts(t *testing.T) {
	for name, mutate := range map[string]func(*vm.SandboxSpec){
		"bad env name":  func(s *vm.SandboxSpec) { s.Env["A=B"] = "x" },
		"empty env":     func(s *vm.SandboxSpec) { s.Env[""] = "x" },
		"comma clone":   func(s *vm.SandboxSpec) { s.CloneDir = "/data/a,b/clone" },
		"comma outcome": func(s *vm.SandboxSpec) { s.OutcomeDir = "/data/a,b" },
		"newline home":  func(s *vm.SandboxSpec) { s.SessionDir = "/data/a\nb" },
	} {
		exec := newExecScript(routesAnswer)
		s := spec(t, io.Discard)
		mutate(&s)
		_, err := sandboxWith(t, exec).Run(context.Background(), s)
		require.Error(t, err, name)
		assert.Empty(t, exec.calls, name)
	}

	exec := newExecScript(routesAnswer)
	box := sandboxWith(t, exec)
	box.GoModCache = "/cache/a,readonly=false"
	_, err := box.Run(context.Background(), spec(t, io.Discard))
	require.ErrorContains(t, err, "cannot be mounted")
	assert.Empty(t, exec.find("exec"))
}

func TestStopRunsStopsEachRunsVMAndNamesTheFailures(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		if argv[len(argv)-1] == "wardcase-bad" {
			return 1, "", nil
		}
		return 0, "", nil
	})
	box := sandboxWith(t, exec)

	failed := box.StopRuns(context.Background(), []string{"Job-1234", "bad"})

	assert.Equal(t, [][]string{
		{"container", "stop", "wardcase-job1234"},
		{"container", "stop", "wardcase-bad"},
	}, exec.find("stop"))
	assert.Equal(t, []string{"wardcase-bad"}, failed)
}

func TestSweepRemovesWardcaseContainersAndNetworksNoSessionOwns(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		switch {
		case argv[0] == "netstat":
			return 0, hostRoutes, nil
		case len(argv) > 1 && argv[1] == "ls":
			return 0, `[{"configuration":{"name":"wardcase-aaaaaaaa"}},` +
				`{"configuration":{"name":"other-thing"}}]`, nil
		case len(argv) > 2 && argv[1] == "network" && argv[2] == "list":
			return 0, `[{"configuration":{"name":"wardcase-aaaaaaaa"}},` +
				`{"configuration":{"name":"wardcase-bbbbbbbb"}},` +
				`{"name":"default"}]`, nil
		}
		return 0, "", nil
	})
	box := sandboxWith(t, exec)

	removed := box.Sweep(context.Background())

	assert.ElementsMatch(t, []string{"wardcase-aaaaaaaa", "wardcase-bbbbbbbb"}, removed)
	for _, want := range [][]string{
		{"container", "kill", "wardcase-aaaaaaaa"},
		{"container", "delete", "--force", "wardcase-aaaaaaaa"},
		{"container", "network", "delete", "wardcase-aaaaaaaa"},
		{"container", "network", "delete", "wardcase-bbbbbbbb"},
	} {
		assert.Contains(t, exec.calls, want)
	}
	for _, c := range exec.calls {
		assert.NotContains(t, strings.Join(c, " "), "other-thing")
		assert.NotContains(t, strings.Join(c, " "), "default")
	}
}

func TestSweepSparesAVMsSessionThatIsStillOpen(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		switch {
		case argv[0] == "netstat":
			return 0, hostRoutes, nil
		case len(argv) > 1 && argv[1] == "ls":
			return 0, `[{"configuration":{"name":"wardcase-0a1b2c3d4e5f"}}]`, nil
		case len(argv) > 2 && argv[1] == "network" && argv[2] == "list":
			return 0, `[{"configuration":{"name":"wardcase-0a1b2c3d4e5f"}}]`, nil
		}
		return 0, "", nil
	})
	box := sandboxWith(t, exec)
	session, err := box.Open(context.Background(), spec(t, io.Discard))
	require.NoError(t, err)

	assert.Empty(t, box.Sweep(context.Background()), "a running job's VM is kept")

	session.Close()
	assert.Equal(t, []string{"wardcase-0a1b2c3d4e5f"},
		box.Sweep(context.Background()), "once closed it is swept")
}

func TestSweepReadsANetworkTableWhenJSONIsNotSupported(t *testing.T) {
	exec := newExecScript(func(argv []string) (int, string, error) {
		switch {
		case len(argv) > 1 && argv[1] == "ls":
			return 1, "unknown flag: --format", nil
		case len(argv) > 2 && argv[1] == "network" && argv[2] == "list":
			return 0, "NAME MODE\nwardcase-cccccccc nat\ndefault nat\n", nil
		}
		return 0, "", nil
	})
	box := sandboxWith(t, exec)

	assert.Equal(t, []string{"wardcase-cccccccc"}, box.Sweep(context.Background()))
}

func TestBuildOutputDirsOfEachNPMProjectAreVMLocalTmpfs(t *testing.T) {
	clone := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(clone, "web"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(clone, "api"), 0o755))
	for _, lock := range []string{"package-lock.json", "web/package-lock.json"} {
		require.NoError(t, os.WriteFile(filepath.Join(clone, lock), []byte("{}"), 0o600))
	}
	run := func(skip bool) string {
		exec := newExecScript(routesAnswer)
		s := spec(t, io.Discard)
		s.CloneDir, s.SkipInstall = clone, skip
		_, err := sandboxWith(t, exec).Run(context.Background(), s)
		require.NoError(t, err)
		return strings.Join(exec.find("run")[0], " ")
	}

	got := run(false)
	for _, dir := range []string{"/work", "/work/web"} {
		for _, name := range []string{"node_modules", "dist", "coverage"} {
			assert.Contains(t, got, "--tmpfs "+dir+"/"+name+" ")
		}
	}
	assert.NotContains(t, got, "/work/api/node_modules")
	assert.NotContains(t, run(true), "node_modules", "own checkout is left alone")
}

func TestGoCachesAreVMLocalTmpfs(t *testing.T) {
	run := func(skip bool) string {
		exec := newExecScript(routesAnswer)
		s := spec(t, io.Discard)
		s.SkipInstall = skip
		_, err := sandboxWith(t, exec).Run(context.Background(), s)
		require.NoError(t, err)
		return strings.Join(exec.find("run")[0], " ")
	}

	for _, skip := range []bool{false, true} {
		got := run(skip)
		assert.Contains(t, got, "--tmpfs /session/go-build ",
			"the build cache holds a host fd on the session share")
		assert.Contains(t, got, "--tmpfs /session/gomodcache ",
			"the module cache holds a host fd on the session share")
	}
}
