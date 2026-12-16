package vm_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell/openshelltest"
	"tools.xdoubleu.com/wardcase/vm"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{
		"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t",
	}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	require.NoError(t, err, string(out))
	return string(bytes.TrimSpace(out))
}

func hostJob(t *testing.T) vm.SandboxSpec {
	t.Helper()
	root := t.TempDir()
	spec := vm.SandboxSpec{ //nolint:exhaustruct // only the dirs matter
		CloneDir:   filepath.Join(root, "clone"),
		OutcomeDir: filepath.Join(root, "outcome"),
		SessionDir: filepath.Join(root, "session"),
	}
	for _, d := range []string{spec.CloneDir, spec.OutcomeDir, spec.SessionDir} {
		require.NoError(t, os.Mkdir(d, 0o700))
	}
	git(t, spec.CloneDir, "init", "-q", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(spec.CloneDir, "a.txt"),
		[]byte("one\n"), 0o600))
	git(t, spec.CloneDir, "add", "-A")
	git(t, spec.CloneDir, "commit", "-qm", "first")
	return spec
}

func entries(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	tr := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := tr.Next()
		if err != nil {
			return out
		}
		var b bytes.Buffer
		_, err = b.ReadFrom(tr)
		require.NoError(t, err)
		out[h.Name] = b.Bytes()
	}
}

func TestStageInCarriesTheHeadEditsAndSession(t *testing.T) {
	spec := hostJob(t)
	require.NoError(t, os.WriteFile(filepath.Join(spec.CloneDir, "a.txt"),
		[]byte("two\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(spec.CloneDir, "new.txt"),
		[]byte("n\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(spec.SessionDir, "s.json"),
		[]byte("{}"), 0o600))

	archive, err := vm.StageInForTest(context.Background(), spec)
	require.NoError(t, err)
	got := entries(t, archive)
	assert.Equal(t, git(t, spec.CloneDir, "rev-parse", "HEAD"), string(got["head"]))
	assert.Contains(t, string(got["work.patch"]), "+two")
	assert.Contains(t, string(got["untracked.tar"]), "new.txt")
	assert.Equal(t, "{}", string(got["session/s.json"]))
}

func TestStageInRefusesWhatIsTooBigForTheSandbox(t *testing.T) {
	spec := hostJob(t)
	big := bytes.Repeat([]byte("x"), 65<<20)
	require.NoError(t, os.WriteFile(filepath.Join(spec.SessionDir, "big"), big, 0o600))
	_, err := vm.StageInForTest(context.Background(), spec)
	require.ErrorContains(t, err, "push the branch first")
}

// syncArchive is what the sandbox's sync script writes: a commit's bundle, an
// edit, an untracked file, the outcome and the session.
func syncArchive(t *testing.T, sandbox string, outcome string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	add := func(name string, data []byte) {
		require.NoError(t, tw.WriteHeader(&tar.Header{ //nolint:exhaustruct // plain
			Typeflag: tar.TypeReg, Name: name, Mode: 0o600, Size: int64(len(data)),
		}))
		_, err := tw.Write(data)
		require.NoError(t, err)
	}
	head := git(t, sandbox, "rev-parse", "HEAD")
	bundle := filepath.Join(t.TempDir(), "b")
	git(t, sandbox, "bundle", "create", bundle, "HEAD~1..HEAD")
	data, err := os.ReadFile(bundle)
	require.NoError(t, err)
	add("head", []byte(head+"\n"))
	add("new.bundle", data)
	add("work.patch", []byte(""))
	add("outcome/outcome.md", []byte(outcome))
	add("session/s.json", []byte("{}"))
	require.NoError(t, tw.Close())
	return buf.Bytes()
}

func TestSyncOutBringsTheSandboxsCommitAndOutcomeToTheHost(t *testing.T) {
	spec := hostJob(t)
	sandbox := t.TempDir()
	out, err := exec.Command(
		"git", "clone", "-q", spec.CloneDir, sandbox,
	).CombinedOutput()
	require.NoError(t, err, string(out))
	require.NoError(t, os.WriteFile(filepath.Join(sandbox, "b.txt"), []byte("b\n"), 0o600))
	git(t, sandbox, "add", "-A")
	git(t, sandbox, "commit", "-qm", "second")

	require.NoError(t, vm.SyncOutForTest(context.Background(), spec,
		syncArchive(t, sandbox, "done\n")))

	assert.Equal(t, "second", git(t, spec.CloneDir, "log", "-1", "--format=%s"))
	assert.FileExists(t, filepath.Join(spec.CloneDir, "b.txt"))
	got, err := os.ReadFile(filepath.Join(spec.OutcomeDir, "outcome.md"))
	require.NoError(t, err)
	assert.Equal(t, "done\n", string(got))
	assert.FileExists(t, filepath.Join(spec.SessionDir, "s.json"))
}

func TestTheProxyServesTheCloneAndTheEnvironmentNamesIt(t *testing.T) {
	spec := vm.SandboxSpec{ //nolint:exhaustruct // only the env matters
		Env: map[string]string{
			vm.EnvRepoURL: "https://github.com/o/r.git", "A": "b",
		},
	}
	spec = vm.WithProxyForTest(spec, "http://host.docker.internal:9")
	assert.Equal(t, "http://host.docker.internal:9/cred-git/o/r.git",
		spec.Env[vm.EnvRepoURL])

	box := &vm.OpenShellSandbox{NixStoreMax: 0} //nolint:exhaustruct // no client
	env := vm.EnvironmentForTest(box, spec, "http://host.docker.internal:9")
	assert.Equal(t, "http://host.docker.internal:9", env["WARDCASE_PROXY"])
	assert.Equal(t, "/tmp/home", env["HOME"])
	assert.Equal(t, "b", env["A"])
	assert.Contains(t, env["GOPROXY"], "/goproxy/")
}

func sandboxWithCommit(t *testing.T, spec vm.SandboxSpec) string {
	t.Helper()
	sandbox := t.TempDir()
	out, err := exec.Command(
		"git", "clone", "-q", spec.CloneDir, sandbox,
	).CombinedOutput()
	require.NoError(t, err, string(out))
	require.NoError(t, os.WriteFile(filepath.Join(sandbox, "b.txt"), []byte("b\n"), 0o600))
	git(t, sandbox, "add", "-A")
	git(t, sandbox, "commit", "-qm", "second")
	return sandbox
}

func TestAnExecTakesTheSandboxsWorkBackToTheHost(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	spec := jobSpec(t, "sync1")
	fake.Stdout = syncArchive(t, sandboxWithCommit(t, spec), "done\n")
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}

	code, err := box.Run(context.Background(), spec)

	require.NoError(t, err)
	assert.Equal(t, 0, code)
	assert.Equal(t, "second", git(t, spec.CloneDir, "log", "-1", "--format=%s"))
}

func TestAFailingStageRefusesTheSession(t *testing.T) {
	c, fake := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	_, err := box.Open(context.Background(), jobSpec(t, "stage1"))
	require.ErrorContains(t, err, "upload to the sandbox")
	assert.Len(t, fake.Deleted, 1)
}

type listener struct {
	addr string
	err  error
}

func (l listener) Listen(string, int) (func(), string, error) {
	return func() {}, l.addr, l.err
}

func TestTheJobsProxyIsReachedThroughTheHostAddress(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "prox1")
	spec.Proxy = listener{addr: "127.0.0.1:4242", err: nil}

	s, err := box.Open(context.Background(), spec)

	require.NoError(t, err)
	defer s.Close()
	created := fake.Created[0].GetSpec()
	assert.Equal(t, "http://host.docker.internal:4242",
		created.GetEnvironment()["WARDCASE_PROXY"])
	assert.Equal(t, "http://host.docker.internal:4242/cred-git/o/r.git",
		created.GetEnvironment()[vm.EnvRepoURL])
}

func TestAProxyThatCannotBeReachedRefusesTheSession(t *testing.T) {
	c, _ := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	for name, l := range map[string]listener{
		"listen": {addr: "", err: errors.New("busy")},
		"addr":   {addr: "nocolon", err: nil},
		"port":   {addr: "127.0.0.1:99999", err: nil},
	} {
		spec := jobSpec(t, "prox2")
		spec.Proxy = l
		_, err := box.Open(context.Background(), spec)
		require.Error(t, err, name)
	}
}

func TestTheGatewayIsNotDialledWithoutItsCertificate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, _, err := vm.NewOpenShellSandbox("img")
	require.ErrorContains(t, err, "openshell gateway")

	rules := vm.JobEgressForTest()
	require.NotEmpty(t, rules)
	assert.Equal(t, []string{"/**"}, rules[0].Binaries)
	assert.True(t, strings.Contains(rules[0].Host, "."))
}

func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, data := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{ //nolint:exhaustruct // plain
			Typeflag: tar.TypeReg, Name: name, Mode: 0o600, Size: int64(len(data)),
		}))
		_, err := tw.Write([]byte(data))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	return buf.Bytes()
}

func TestSyncOutAppliesUncommittedEditsAndUntrackedFiles(t *testing.T) {
	spec := hostJob(t)
	head := git(t, spec.CloneDir, "rev-parse", "HEAD")
	patch := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n" +
		"@@ -1 +1 @@\n-one\n+two\n"
	archive := tarOf(t, map[string]string{
		"head":          head + "\n",
		"work.patch":    patch,
		"untracked.tar": string(tarOf(t, map[string]string{"u.txt": "u\n"})),
	})

	require.NoError(t, vm.SyncOutForTest(context.Background(), spec, archive))

	got, err := os.ReadFile(filepath.Join(spec.CloneDir, "a.txt"))
	require.NoError(t, err)
	assert.Equal(t, "two\n", string(got))
	assert.FileExists(t, filepath.Join(spec.CloneDir, "u.txt"))

	require.Error(t, vm.SyncOutForTest(context.Background(), spec,
		tarOf(t, map[string]string{"x": "y"})), "an archive without a head")
}

func TestTheJobSandboxCarriesTheImageAndTheJobEgress(t *testing.T) {
	c, _ := openshelltest.Start(t)
	box := vm.JobSandboxForTest(c, "img:2")
	assert.Equal(t, "img:2", box.Image)
	assert.Equal(t, vm.JobEgressForTest(), box.Egress)
}

type hostLoopbackProxy struct{ listener }

func (hostLoopbackProxy) ListenLoopback() (func(), string, error) {
	return func() {}, "127.0.0.1:5151", nil
}

func TestAProxyThatServesTheLoopbackIsReachedThere(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "loop1")
	spec.Proxy = hostLoopbackProxy{listener{addr: "", err: errors.New("refused")}}

	s, err := box.Open(context.Background(), spec)

	require.NoError(t, err)
	defer s.Close()
	assert.Equal(t, "http://host.docker.internal:5151",
		fake.Created[0].GetSpec().GetEnvironment()["WARDCASE_PROXY"])
}

func TestASandboxNameFitsTheGatewaysLimit(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "f41a91ca-519f-4364-9938-af0f25b7ff45")

	s, err := box.Open(context.Background(), spec)

	require.NoError(t, err)
	defer s.Close()
	assert.LessOrEqual(t, len(fake.Created[0].GetName()), 19)
}

func TestALargeStageGoesUpInChunksTheGatewayAccepts(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "big1")
	noise := make([]byte, 2<<20)
	for i := range noise {
		noise[i] = byte(i*7 + i>>8)
	}
	require.NoError(t, os.WriteFile(filepath.Join(spec.SessionDir, "s.bin"), noise, 0o600))

	s, err := box.Open(context.Background(), spec)

	require.NoError(t, err)
	defer s.Close()
	uploads := 0
	for _, e := range fake.Exec {
		assert.LessOrEqual(t, len(e.GetStdin()), 1<<20)
		if strings.Contains(strings.Join(e.GetCommand(), " "), "stage.tar") &&
			len(e.GetStdin()) > 0 {
			uploads++
		}
	}
	assert.Greater(t, uploads, 3)
}

func TestAReadOnlyMarketplaceIsCopiedIntoTheSandbox(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	src := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(src, ".git"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(src, ".git", "x"), []byte("x"), 0o600))
	script := filepath.Join(src, "run.sh")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n"), 0o600))
	require.NoError(t, os.Chmod(script, 0o700))
	spec := jobSpec(t, "mkt1")
	spec.Mounts = []vm.Mount{{
		Source: src, Target: vm.MarketplacesRoot + "/m", ReadOnly: true,
	}}

	s, err := box.Open(context.Background(), spec)

	require.NoError(t, err)
	defer s.Close()
	var sent []byte
	var unpacked bool
	for _, e := range fake.Exec {
		cmd := strings.Join(e.GetCommand(), " ")
		if strings.Contains(cmd, "/tmp/mount.tar") && strings.HasPrefix(cmd, "sh -c cat") {
			sent = append(sent, e.GetStdin()...)
		}
		unpacked = unpacked || strings.Contains(cmd, "tar -x -C '/opt/marketplaces/m'")
	}
	assert.True(t, unpacked)
	got := entries(t, sent)
	assert.Contains(t, got, "run.sh")
	assert.NotContains(t, got, ".git/x")
}

func TestOnlyReadOnlyMarketplacesAreCopiedNotOtherHostDirectories(t *testing.T) {
	c, _ := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "mkt2")
	spec.Mounts = []vm.Mount{{
		Source: t.TempDir(), Target: vm.MarketplacesRoot + "/m", ReadOnly: false,
	}}
	_, err := box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "no host mounts")
}

func TestAMarketplaceThatCannotBeCopiedRefusesTheSession(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	big := t.TempDir()
	f, err := os.Create(filepath.Join(big, "huge"))
	require.NoError(t, err)
	require.NoError(t, f.Truncate(65<<20))
	require.NoError(t, f.Close())
	for name, src := range map[string]string{
		"no such file":           filepath.Join(t.TempDir(), "gone"),
		"more than the 67108864": big,
	} {
		spec := jobSpec(t, "mkt3")
		spec.Mounts = []vm.Mount{{
			Source: src, Target: vm.MarketplacesRoot + "/m", ReadOnly: true,
		}}
		_, openErr := box.Open(context.Background(), spec)
		require.ErrorContains(t, openErr, name)
	}
}

func TestNixFetchesGoDirectInASandboxWhoseProxyIsThePolicyOne(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := jobSpec(t, "nixd")
	spec.Proxy = listener{addr: "127.0.0.1:4343", err: nil}
	s, err := box.Open(context.Background(), spec)
	require.NoError(t, err)
	defer s.Close()

	_, _ = s.Exec(context.Background(), []string{"true"}, "", nil)

	var script string
	for _, e := range fake.Exec {
		if cmd := strings.Join(e.GetCommand(), " "); strings.Contains(cmd, "print-dev-env") {
			script = cmd
		}
	}
	require.NotEmpty(t, script)
	assert.NotContains(t, script, "https_proxy=")
	assert.Contains(t, script, "substituters = http://host.docker.internal:4343/nixcache/")
}
