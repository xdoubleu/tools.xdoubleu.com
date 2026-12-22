package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

func TestSetupCause(t *testing.T) {
	for blocked, want := range map[string]string{
		"web/node_modules is empty, so the web gates could not run": "empty-node-modules",
		"Runner environment: npm ci left no node_modules in the VM": "empty-node-modules",
		"the npm registry is unreachable from the sandbox":          "registry-unreachable",
		"npm ERR! code ENOTFOUND registry.npmjs.org":                "registry-unreachable",
		"Runner environment: nix is missing in the VM":              "toolchain-missing",
		"Runner environment: the Nix store is unreadable":           "nix-store",
		"lint fails on foo.go:3":                                    "",
		"tests fail in the diff":                                    "",
	} {
		assert.Equal(t, want, setupCause(blocked), blocked)
	}
}

func TestReportBlockedReportsSetupFailuresOnly(t *testing.T) {
	runner := uuid.New()
	var got []SetupFailure
	job := models.Job{RunnerID: &runner, TaskNumber: 7} //nolint:exhaustruct // test
	repo := models.Repo{Owner: "o", Name: "r"}          //nolint:exhaustruct // test
	svc := &JobService{                                 //nolint:exhaustruct // test
		jobs:  newJobRoles(&archiveJobs{job: job}),             //nolint:exhaustruct // test
		tasks: newTaskRoles(&archiveTasks{repoID: uuid.New()}), //nolint:exhaustruct // test
		repos: &archiveRepos{repo: repo},                       //nolint:exhaustruct // test
		setup: func(_ context.Context, f SetupFailure) { got = append(got, f) },
	}
	const prefix = "no image change fixes it: "
	require.NoError(t, svc.ReportBlocked(
		t.Context(), runner, uuid.New(), prefix+"web/node_modules is empty", nil,
	))
	require.NoError(t, svc.ReportBlocked(
		t.Context(), runner, uuid.New(), prefix+"the build fails with a type error", nil,
	))
	require.Len(t, got, 1)
	assert.Equal(t, "empty-node-modules", got[0].Cause)
	assert.Equal(t, "o/r", got[0].Repo)
	assert.Equal(t, "T-7", got[0].Task)
}
