package vm_test

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	big := bytes.Repeat([]byte("x"), 4<<20)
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
