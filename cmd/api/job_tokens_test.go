package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/identity/jobtokens"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// runningJob stores a job that runs, for a routine or else for a task.
func runningJob(t *testing.T, routine string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	repo, task, job := uuid.New(), uuid.New(), uuid.New()
	_, err := testApp.db.Exec(ctx, `
		INSERT INTO factory.repos (id, owner, name) VALUES ($1, 'o', $2)`,
		repo, "jobs-"+repo.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, query := range []string{
			`DELETE FROM factory.jobs WHERE repo_id = $1`,
			`DELETE FROM factory.tasks WHERE repo_id = $1`,
			`DELETE FROM factory.repos WHERE id = $1`,
		} {
			_, cleanErr := testApp.db.Exec(ctx, query, repo)
			require.NoError(t, cleanErr)
		}
	})
	var taskID *uuid.UUID
	if routine == "" {
		taskID = &task
		_, err = testApp.db.Exec(ctx, `
			INSERT INTO factory.tasks (id, repo_id, title, created_by,
				body_edited_by, body_edited_channel)
			VALUES ($1, $2, 'A task', 'human:x', 'human:x', 'browser')`, task, repo)
		require.NoError(t, err)
	}
	_, err = testApp.db.Exec(ctx, `
		INSERT INTO factory.jobs
			(id, task_id, repo_id, prompt, branch, created_by, routine, status)
		VALUES ($1, $2, $3, 'p', 'agent/x', 'human:x', $4, 'running')`,
		job, taskID, repo, routine)
	require.NoError(t, err)
	return job
}

func runningJobToken(t *testing.T, routine string) string {
	t.Helper()
	permissions := []string{jobtokens.Write("factory")}
	if routine != "" {
		permissions = append(permissions, jobtokens.Read(mcptools.ObservabilityGrant))
	}
	token, err := testApp.jobTokens.signer.Issue(runningJob(t, routine), permissions...)
	require.NoError(t, err)
	return token
}

func TestJobToken_ReachesOnlyTheBoardAndStopsWithTheJob(t *testing.T) {
	ctx := context.Background()
	job := runningJob(t, "")
	token, err := testApp.jobTokens.signer.Issue(job, jobtokens.Write("factory"))
	require.NoError(t, err)

	session := appsMCPSession(t, token)
	list, err := session.CallTool(ctx, toolCall("factory_list_tasks"))
	require.NoError(t, err)
	assert.False(t, list.IsError, toolMessage(list, err))
	books, err := session.CallTool(ctx, toolCall("books_get_library"))
	assert.True(t, err != nil || books.IsError, "no other app")

	// Nowhere but on the MCP server.
	_, err = testApp.auth.ResolveToken(ctx, token)
	require.Error(t, err)

	require.NotEqual(t, http.StatusUnauthorized, mcpStatus(t, token))
	_, err = testApp.db.Exec(ctx,
		`UPDATE factory.jobs SET status = 'succeeded', finished_at = now()
		WHERE id = $1`, job)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, mcpStatus(t, token))
}
