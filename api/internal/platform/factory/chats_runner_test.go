package factory_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/repositories"
)

func TestARunnerClaimsItsChatAndEndsItWithAReport(t *testing.T) {
	env := browserJobEnv(t)
	ctx := context.Background()
	var runnerID uuid.UUID
	require.NoError(t, testDB.QueryRow(ctx,
		`SELECT id FROM factory.runners WHERE name = 'Home Mac'`).Scan(&runnerID))
	var repoID uuid.UUID
	repoID, err := uuid.Parse(seededRepoID(t))
	require.NoError(t, err)
	var in models.ChatSession
	in.RepoID, in.RunnerID, in.Harness = repoID, runnerID, models.HarnessOpenCode
	in.Branch = "agent/chat-abcd1234"
	chat, err := repositories.New(testDB).Chats.Start(ctx, in, "human:u")
	require.NoError(t, err)

	claimed := env.claim(t)

	require.NotNil(t, claimed)
	assert.Equal(t, chat.ID.String(), claimed.ChatId)
	assert.Equal(t, chat.JobID.String(), claimed.Id)
	assert.Equal(t, "agent/chat-abcd1234", claimed.Branch)
	assert.Empty(t, claimed.TaskId)
	assert.Empty(t, claimed.Prompt)

	ended, err := env.runner.EndChat(bearer(env.token), &factoryv1.EndChatRequest{
		ChatId: chat.ID.String(), Report: "2 files left",
	})
	require.NoError(t, err)
	assert.False(t, ended.GetKeepWorktree())
	var state, report string
	require.NoError(t, testDB.QueryRow(ctx,
		`SELECT state, report FROM factory.chat_sessions WHERE id = $1`, chat.ID,
	).Scan(&state, &report))
	assert.Equal(t, "stopped", state)
	assert.Equal(t, "2 files left", report)

	_, err = env.runner.EndChat(bearer(env.token), &factoryv1.EndChatRequest{
		ChatId: "not-a-uuid",
	})
	require.Error(t, err)
}

func TestARunnerListsItsStoppedChatsAndWhichKeepTheirWorktree(t *testing.T) {
	env := browserJobEnv(t)
	ctx := context.Background()
	var runnerID uuid.UUID
	require.NoError(t, testDB.QueryRow(ctx,
		`SELECT id FROM factory.runners WHERE name = 'Home Mac'`).Scan(&runnerID))
	repoID, err := uuid.Parse(seededRepoID(t))
	require.NoError(t, err)
	chats := repositories.New(testDB).Chats
	start := func(branch string) *models.ChatSession {
		var in models.ChatSession
		in.RepoID, in.RunnerID, in.Harness = repoID, runnerID, models.HarnessOpenCode
		in.Branch = branch
		c, startErr := chats.Start(ctx, in, "human:u")
		require.NoError(t, startErr)
		return c
	}
	closed := start("agent/chat-aaaa1111")
	_, err = chats.Stop(ctx, closed.ID, "", models.JobSucceeded)
	require.NoError(t, err)
	running := start("agent/chat-bbbb2222")

	got, err := env.runner.ListStoppedChats(bearer(env.token),
		&factoryv1.ListStoppedChatsRequest{ChatIds: []string{
			closed.ID.String(), running.ID.String(), uuid.NewString(),
		}})
	require.NoError(t, err)
	require.Len(t, got.GetChats(), 1)
	assert.Equal(t, closed.ID.String(), got.GetChats()[0].GetChatId())
	assert.False(t, got.GetChats()[0].GetKeepWorktree())

	_, err = env.runner.ListStoppedChats(bearer(env.token),
		&factoryv1.ListStoppedChatsRequest{ChatIds: []string{"not-a-uuid"}})
	require.Error(t, err)
}
