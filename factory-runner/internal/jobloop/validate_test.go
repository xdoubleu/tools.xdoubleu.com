package jobloop_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

const repoOK = "xdoubleu/tools.xdoubleu.com"

func job(repo, branch, base string) jobloop.Job {
	return jobloop.Job{Repo: repo, Branch: branch, BaseBranch: base}
}

func TestValidateAcceptsAnAgentJob(t *testing.T) {
	t.Parallel()
	require.NoError(t, jobloop.Validate(
		job("XDoubleu/Tools.xdoubleu.com", "agent/task-12", "main")))
	require.NoError(t, jobloop.Validate(
		job(repoOK, "agent/a/b.c", "release/1.0")))
}

func TestValidateRefuses(t *testing.T) {
	t.Parallel()
	for name, j := range map[string]jobloop.Job{
		"empty repo":                job("", "agent/x", "main"),
		"repo without owner":        job("tools.xdoubleu.com", "agent/x", "main"),
		"repo with a url":           job("https://github.com/a/b", "agent/x", "main"),
		"repo starting with dash":   job("-a/b", "agent/x", "main"),
		"branch outside agent":      job(repoOK, "main", "main"),
		"branch with task number 0": job(repoOK, "agent/t0-fix", "main"),
		"branch prefix only":        job(repoOK, "agent/", "main"),
		"branch starting with dash": job(repoOK, "--upload-pack=x", "main"),
		"branch with dotdot":        job(repoOK, "agent/../main", "main"),
		"branch with empty part":    job(repoOK, "agent//x", "main"),
		"branch with hidden part":   job(repoOK, "agent/.x", "main"),
		"branch ending in .lock":    job(repoOK, "agent/x.lock", "main"),
		"branch ending in dot":      job(repoOK, "agent/x.", "main"),
		"branch with a space":       job(repoOK, "agent/a b", "main"),
		"branch with a newline":     job(repoOK, "agent/a\nb", "main"),
		"base starting with dash":   job(repoOK, "agent/x", "-main"),
		"empty base":                job(repoOK, "agent/x", ""),
	} {
		err := jobloop.Validate(j)
		require.ErrorIs(t, err, jobloop.ErrRefused, name)
	}
}

func TestValidRepo(t *testing.T) {
	t.Parallel()
	assert.True(t, jobloop.ValidRepo("a/b-c.d_e"))
	assert.False(t, jobloop.ValidRepo("a/b/c"))
	assert.False(t, jobloop.ValidRepo("a/"))
}
