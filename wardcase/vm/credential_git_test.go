package vm_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

func fakeGit(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"),
		[]byte("#!/bin/sh\n"+script), 0o600))
	require.NoError(t, os.Chmod(filepath.Join(dir, "git"), 0o700))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestTheGitRouteUsesTheHostsGithubCredential(t *testing.T) {
	fakeGit(t, "cat >/dev/null\nprintf 'username=x\\npassword=tok\\n'\n")
	route := vm.HostGitRoute()

	got, err := route.Token(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "Basic eC1hY2Nlc3MtdG9rZW46dG9r", got)
	assert.Equal(t, "github.com", route.Host)
	assert.NotContains(t, route.Allow, "POST /**/git-receive-pack")
}

func TestAHostWithoutAGitCredentialCannotServeTheGitRoute(t *testing.T) {
	fakeGit(t, "cat >/dev/null\nprintf 'username=x\\n'\n")
	_, err := vm.HostGitRoute().Token(context.Background())
	require.ErrorContains(t, err, "no git credential")

	fakeGit(t, "exit 1\n")
	_, err = vm.HostGitRoute().Token(context.Background())
	require.ErrorContains(t, err, "no git credential")
}
