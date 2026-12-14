package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeGit(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"),
		[]byte("#!/bin/sh\n"+script), 0o700))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestTheGitRouteUsesTheHostsGithubCredential(t *testing.T) {
	fakeGit(t, "cat >/dev/null\nprintf 'username=x\\npassword=tok\\n'\n")

	got, err := hostGitToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Basic "+base64.StdEncoding.EncodeToString(
		[]byte("x-access-token:tok")), got)
	route := gitRoute()
	assert.Equal(t, "github.com", route.Host)
	assert.NotContains(t, route.Allow, "POST /**/git-receive-pack")
}

func TestAHostWithoutAGitCredentialCannotServeTheGitRoute(t *testing.T) {
	fakeGit(t, "cat >/dev/null\nprintf 'username=x\\n'\n")
	_, err := hostGitToken(context.Background())
	require.ErrorContains(t, err, "no git credential")

	fakeGit(t, "exit 1\n")
	_, err = hostGitToken(context.Background())
	require.ErrorContains(t, err, "no git credential")
}
