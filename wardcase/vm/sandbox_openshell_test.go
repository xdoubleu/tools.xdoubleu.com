package vm_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell/gen/sandboxv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/openshelltest"
	"tools.xdoubleu.com/wardcase/vm"
)

func TestOpenShellSpecHasNoMountsAndTheEgressPolicy(t *testing.T) {
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client:    nil,
		Image:     "img:1",
		Providers: []string{"anthropic"}, BoardTools: nil,
		ReadOnly: []string{"/nix"},
		Egress: []vm.EgressRule{
			{Host: "api.github.com", Port: 443, ReadOnly: true, Inspect: false,
				Binaries: []string{"/usr/bin/git-remote-http"}},
			{Host: "registry.npmjs.org", Port: 443, Binaries: nil, ReadOnly: false,
				Inspect: false},
		},
	}
	spec, err := vm.OpenShellSpecForTest(box, vm.SandboxSpec{
		CloneDir: "/h/clone", OutcomeDir: "/h/out", SessionDir: "/h/sess",
		Env: map[string]string{"A": "b"}, Command: nil, Proxy: nil, Stdin: "",
		Log: nil, SkipInstall: false, Mounts: nil,
	})
	require.NoError(t, err)

	assert.Equal(t, "img:1", spec.GetTemplate().GetImage())
	assert.Equal(t, []string{"anthropic"}, spec.GetProviders())
	assert.Equal(t, "b", spec.GetEnvironment()["A"])
	assert.Equal(t, "/tmp/home", spec.GetEnvironment()["HOME"])
	assert.Equal(t, "/tmp/go-build", spec.GetEnvironment()["GOCACHE"])
	assert.Equal(t, "/tmp/gomodcache", spec.GetEnvironment()["GOMODCACHE"])
	assert.Nil(t, spec.GetTemplate().GetDriverConfig(), "no host mounts")

	fs := spec.GetPolicy().GetFilesystem()
	assert.Contains(t, fs.GetReadWrite(), "/work")
	assert.Contains(t, fs.GetReadWrite(), "/nix")
	assert.Contains(t, fs.GetReadOnly(), "/nix")
	assert.Contains(t, fs.GetReadOnly(), vm.ClaudeConfigSeed)

	rules := spec.GetPolicy().GetNetworkPolicies()
	require.Len(t, rules, 2)
	gh := rules["api_github_com"].GetEndpoints()[0]
	assert.Equal(t, "rest", gh.GetProtocol())
	assert.Equal(t, sandboxv1.NetworkAccessPreset_NETWORK_ACCESS_PRESET_READ_ONLY,
		gh.GetAccess())
	assert.Equal(t, "/usr/bin/git-remote-http",
		rules["api_github_com"].GetBinaries()[0].GetPath())
	assert.Empty(t, rules["registry_npmjs_org"].GetEndpoints()[0].GetProtocol())
}

func TestOpenShellOpenRefusals(t *testing.T) {
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: nil, Image: "", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	spec := hostJob(t)
	spec.Env = map[string]string{"WARDCASE_RUN": "r1"}
	_, err := box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "RepoURL")

	spec.Env = nil
	_, err = box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "WARDCASE_RUN")

	spec.Env = repoEnv("r1")
	spec.Mounts = []vm.Mount{{Source: "/a", Target: "/a", ReadOnly: false}}
	_, err = box.Open(context.Background(), spec)
	require.ErrorContains(t, err, "no host mounts")
}

func repoEnv(run string) map[string]string {
	return map[string]string{
		"WARDCASE_RUN": run, vm.EnvRepoURL: "https://github.com/o/r.git",
		vm.EnvBranch: "b", vm.EnvBase: "main",
	}
}

func jobSpec(t *testing.T, run string) vm.SandboxSpec {
	t.Helper()
	spec := hostJob(t)
	spec.Env = repoEnv(run)
	spec.Command = []string{"echo", "hi"}
	return spec
}

func TestOpenShellSessionsStageAndSyncBack(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	ctx := context.Background()
	var log bytes.Buffer
	s, err := box.Open(ctx, jobSpec(t, "run2"))
	require.NoError(t, err)
	require.Len(t, fake.Created, 1)
	assert.Contains(t, fake.Created[0].GetName(), "wco-run2-")
	assert.Equal(t, "b", fake.Created[0].GetSpec().GetEnvironment()["WARDCASE_BRANCH"])

	// The fake sandbox answers with no archive, so taking its work over fails.
	_, err = s.Exec(ctx, []string{"a"}, "", &log)
	require.ErrorContains(t, err, "take over")
	// The setup step ran before the agent's command and trusted the clone once.
	var setups int
	for _, e := range fake.Exec {
		cmd := strings.Join(e.GetCommand(), " ")
		if strings.Contains(cmd, "safe.directory /work") &&
			strings.Contains(cmd, "nix_lock") {
			setups++
			assert.Equal(t, "/work", e.GetWorkdir())
		}
	}
	assert.Equal(t, 1, setups)

	_, err = s.Exec(ctx, nil, "", &log)
	require.ErrorContains(t, err, "no command")
	s.Close()
	require.Len(t, fake.Deleted, 1)
}

func TestOpenShellRetriesASandboxThatErrorsOnStart(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.FailStarts = 2
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	session, err := box.Open(context.Background(), jobSpec(t, "run5"))
	require.NoError(t, err)
	defer session.Close()
	assert.Len(t, fake.Created, 3)
	assert.Len(t, fake.Deleted, 2)
}

func TestOpenShellOpenFailureDeletes(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.Failing = true
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	_, err := box.Open(context.Background(), jobSpec(t, "run3"))
	require.ErrorContains(t, err, "SANDBOX_PHASE_ERROR")
	assert.Len(t, fake.Created, 3)
	assert.Len(t, fake.Deleted, 3)

	code, err := box.Run(context.Background(), jobSpec(t, "run4"))
	require.Error(t, err)
	assert.Equal(t, -1, code)
}

func TestOpenShellSetupFailureIsASetupError(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 1
	fake.ExitOnly = "nix_lock"
	fake.Stdout = []byte("wardcase: building the flake dev shell failed")
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	_, err := box.Open(context.Background(), jobSpec(t, "run5"))
	var setup *vm.SetupError
	require.ErrorAs(t, err, &setup)
	assert.Equal(t, 1, setup.Code)
	assert.Contains(t, setup.SetupLog(), "building the flake dev shell failed")
	assert.Contains(t, err.Error(), "sandbox setup exit 1")
	assert.Len(t, fake.Deleted, 1)
}

func TestOpenShellSweepDeletesOnlyItsOwnSandboxesNoSessionHolds(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ExitCode = 0
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	ctx := context.Background()
	s, err := box.Open(ctx, jobSpec(t, "run3"))
	require.NoError(t, err)
	open := fake.Created[0].GetName()
	fake.Listed = []string{open, "wco-old-1", "someone-else", "wco-old-2"}

	assert.Equal(t, []string{"wco-old-1", "wco-old-2"}, box.Sweep(ctx))
	assert.Equal(t, []string{"wco-old-1", "wco-old-2"}, fake.Deleted)

	s.Close()
	assert.Equal(t, []string{open}, box.Sweep(ctx)[:1], "a closed session is not held")
}

func TestOpenShellCheckAnswersFromTheGateway(t *testing.T) {
	c, _ := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{NixStoreMax: 0,
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil, BoardTools: nil,
	}
	require.NoError(t, box.Check(context.Background()))
}
