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

func TestOpenShellSpecMountsAndPolicy(t *testing.T) {
	box := &vm.OpenShellSandbox{
		Client:    nil,
		Image:     "img:1",
		Providers: []string{"anthropic"},
		ReadOnly:  []string{"/nix"},
		Egress: []vm.EgressRule{
			{Host: "api.github.com", Port: 443, ReadOnly: true,
				Binaries: []string{"/usr/bin/git-remote-http"}},
			{Host: "registry.npmjs.org", Port: 443, Binaries: nil, ReadOnly: false},
		},
	}
	spec, err := vm.OpenShellSpecForTest(box, vm.SandboxSpec{
		CloneDir: "/h/clone", OutcomeDir: "/h/out", SessionDir: "/h/sess",
		Env: map[string]string{"A": "b"}, Command: nil, Proxy: nil, Stdin: "",
		Log: nil, SkipInstall: false,
		Mounts: []vm.Mount{
			{Source: "/h/git", Target: "/h/git", ReadOnly: false},
			{Source: "/h/ro", Target: "/opt/ro", ReadOnly: true},
		},
	})
	require.NoError(t, err)

	assert.Equal(t, "img:1", spec.GetTemplate().GetImage())
	assert.Equal(t, []string{"anthropic"}, spec.GetProviders())
	assert.Equal(t, map[string]string{"A": "b"}, spec.GetEnvironment())

	docker, ok := spec.GetTemplate().GetDriverConfig().AsMap()["docker"].(map[string]any)
	require.True(t, ok)
	mounts, ok := docker["mounts"].([]any)
	require.True(t, ok)
	require.Len(t, mounts, 5)
	first, ok := mounts[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "bind", first["type"])
	assert.Equal(t, "/h/clone", first["source"])
	assert.Equal(t, "/work", first["target"])
	assert.Equal(t, false, first["read_only"])
	last, ok := mounts[4].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, last["read_only"])

	fs := spec.GetPolicy().GetFilesystem()
	assert.Contains(t, fs.GetReadWrite(), "/work")
	assert.Contains(t, fs.GetReadWrite(), "/h/git")
	assert.Contains(t, fs.GetReadOnly(), "/opt/ro")
	assert.Contains(t, fs.GetReadOnly(), "/nix")
	assert.NotContains(t, fs.GetReadWrite(), "/opt/ro")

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

type noProxy struct{}

func (noProxy) Listen(string, int) (func(), string, error) {
	return func() {}, "", nil
}

func TestOpenShellOpenRefusals(t *testing.T) {
	box := &vm.OpenShellSandbox{
		Client: nil, Image: "", Egress: nil, Providers: nil, ReadOnly: nil,
	}
	base := vm.SandboxSpec{
		CloneDir: "", OutcomeDir: "", SessionDir: "", Command: nil, Proxy: nil,
		Stdin: "", Log: nil, Mounts: nil, SkipInstall: false,
		Env: map[string]string{"WARDCASE_RUN": "r1"},
	}

	noRun := base
	noRun.Env = nil
	_, err := box.Open(context.Background(), noRun)
	require.ErrorContains(t, err, "WARDCASE_RUN")

	withProxy := base
	withProxy.Proxy = noProxy{}
	_, err = box.Open(context.Background(), withProxy)
	require.ErrorContains(t, err, "providers, not an egress proxy")
}

func fakeSpec(run string) vm.SandboxSpec {
	return vm.SandboxSpec{
		CloneDir: "/h/clone", OutcomeDir: "/h/out", SessionDir: "/h/sess",
		Env:     map[string]string{"WARDCASE_RUN": run},
		Command: []string{"echo", "hi"}, Proxy: nil, Stdin: "in", Log: nil,
		Mounts:      []vm.Mount{{Source: "/h/git", Target: "/h/git", ReadOnly: false}},
		SkipInstall: false,
	}
}

func TestOpenShellRunAndSessions(t *testing.T) {
	c, fake := openshelltest.Start(t)
	box := &vm.OpenShellSandbox{
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil,
	}
	ctx := context.Background()

	var log bytes.Buffer
	spec := fakeSpec("run1")
	spec.Log = &log
	code, err := box.Run(ctx, spec)
	require.NoError(t, err)
	assert.Equal(t, 3, code)
	assert.Equal(t, "outerr", log.String())
	require.Len(t, fake.Created, 1)
	assert.Contains(t, fake.Created[0].GetName(), "wardcase-os-run1-")
	require.Len(t, fake.Deleted, 1)

	fake.ExitCode = 0
	// Setup runs once: the first successful command carries it, the next does not.
	s, err := box.Open(ctx, fakeSpec("run2"))
	require.NoError(t, err)
	defer s.Close()
	_, err = s.Exec(ctx, []string{"a"}, "", &log)
	require.NoError(t, err)
	_, err = s.Exec(ctx, []string{"b"}, "", &log)
	require.NoError(t, err)
	first := strings.Join(fake.Exec[1].GetCommand(), " ")
	second := strings.Join(fake.Exec[2].GetCommand(), " ")
	assert.Contains(t, first, "safe.directory /work")
	assert.Contains(t, first, "safe.directory '/h/git'")
	assert.NotContains(t, second, "safe.directory")
	assert.Equal(t, "/work", fake.Exec[1].GetWorkdir())

	_, err = s.Exec(ctx, nil, "", &log)
	require.ErrorContains(t, err, "no command")
}

func TestOpenShellOpenFailureDeletes(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.Failing = true
	box := &vm.OpenShellSandbox{
		Client: c, Image: "img", Egress: nil, Providers: nil, ReadOnly: nil,
	}
	_, err := box.Open(context.Background(), fakeSpec("run3"))
	require.ErrorContains(t, err, "SANDBOX_PHASE_ERROR")
	assert.Len(t, fake.Deleted, 1)

	code, err := box.Run(context.Background(), fakeSpec("run4"))
	require.Error(t, err)
	assert.Equal(t, -1, code)
}
