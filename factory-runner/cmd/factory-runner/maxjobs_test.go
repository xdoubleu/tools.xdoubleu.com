package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestConfigMaxJobsIsSavedAndBounded(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, runner.DefaultMaxJobs, e.app.maxJobs())

	require.Equal(t, 0, e.do("config", "max-jobs", "3"))
	assert.Equal(t, 3, e.app.maxJobs())
	require.NoError(t, e.app.setMaxJobsTo(4))
	assert.Equal(t, 4, e.app.maxJobs())
	require.Error(t, e.app.setMaxJobsTo(0))

	assert.Equal(t, 1, e.do("config", "max-jobs", "many"))
	assert.Equal(t, 1, e.do("config", "max-jobs", "99"))
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "max-jobs: 4")
}

func TestConfigOnLimitDefaultsToWaitAndIsSaved(t *testing.T) {
	e := newEnv(t)
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "on-limit: wait")

	assert.Equal(t, 1, e.do("config", "on-limit", "fallback"))
	assert.Equal(t, 1, e.do("config", "fallback-model", "not a model"))
	require.Equal(t, 0, e.do("config", "fallback-model", "deepseek/deepseek-chat"))
	require.Equal(t, 0, e.do("config", "on-limit", "fallback"))
	assert.Equal(t, 1, e.do("config", "on-limit", "never"))
	assert.Equal(t, 1, e.do("config", "fallback-model", "none"))
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "on-limit: fallback")
	assert.Contains(t, e.out.String(), "fallback-model: deepseek/deepseek-chat")

	policy, model := e.app.onLimit()
	assert.Equal(t, "fallback", policy)
	assert.Equal(t, "deepseek/deepseek-chat", model)

	require.Equal(t, 0, e.do("config", "on-limit", "wait"))
	require.Equal(t, 0, e.do("config", "fallback-model", "none"))
	policy, model = e.app.onLimit()
	assert.Equal(t, "wait", policy)
	assert.Empty(t, model)
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "fallback-model: none")
}

func TestAnUnreadableConfigWaitsOutAUsageLimit(t *testing.T) {
	e := newEnv(t)
	path := runner.ConfigPath(e.app.home)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	policy, model := e.app.onLimit()
	assert.Equal(t, runner.OnLimitWait, policy)
	assert.Empty(t, model)
}

func TestConfigRoutineModelAndURLAreSaved(t *testing.T) {
	e := newEnv(t)
	assert.Equal(t, 1, e.do("config", "routine-model", "gpt-oss:20b"))
	assert.Equal(t, 1, e.do("config", "routine-url", "http://example.com"))
	require.Equal(t, 0, e.do("config", "routine-model", "library/gpt-oss:20b"))
	require.Equal(t, 0, e.do("config", "routine-url", "http://127.0.0.1:11434"))
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "routine-model: library/gpt-oss:20b")
	assert.Contains(t, e.out.String(), "routine-url: http://127.0.0.1:11434")

	require.Equal(t, 0, e.do("config", "routine-url", "none"))
	e.out.Reset()
	require.Equal(t, 0, e.do("config", "show"))
	assert.Contains(t, e.out.String(), "routine-url: none")
}
