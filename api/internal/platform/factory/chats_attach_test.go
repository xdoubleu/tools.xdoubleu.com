package factory_test

import (
	"context"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/kit/constants"
)

func TestRepolessChatTakesARepoOverRPC(t *testing.T) {
	ctx := context.Background()
	e := newChatEnv(t, 2)
	client := factoryv1connect.NewChatServiceClient(
		connect.NewClient(newTransport(t, newApp(true, constants.ChannelBrowser))))

	started, err := client.StartChat(ctx, &factoryv1.StartChatRequest{
		RunnerId: e.runnerID.String(), Harness: factoryv1.Harness_HARNESS_CLAUDE_CODE,
	})
	require.NoError(t, err)
	assert.Empty(t, started.Chat.RepoId)

	attached, err := client.AttachChatRepo(ctx, &factoryv1.AttachChatRepoRequest{
		Id: started.Chat.Id, RepoId: e.repoID.String(),
	})
	require.NoError(t, err)
	assert.Equal(t, e.repoID.String(), attached.Chat.RepoId)

	_, err = client.AttachChatRepo(ctx, &factoryv1.AttachChatRepoRequest{
		Id: started.Chat.Id, RepoId: e.repoID.String(),
	})
	assert.Equal(t, connect.CodeAlreadyExists, code(err), "already has a repo")

	_, err = client.AttachChatRepo(ctx, &factoryv1.AttachChatRepoRequest{
		Id: "nope", RepoId: e.repoID.String(),
	})
	assert.Error(t, err)
	_, err = client.AttachChatRepo(ctx, &factoryv1.AttachChatRepoRequest{
		Id: started.Chat.Id, RepoId: "nope",
	})
	assert.Error(t, err)
	_, err = client.StartChat(ctx, &factoryv1.StartChatRequest{
		RepoId: "nope", RunnerId: e.runnerID.String(),
	})
	assert.Error(t, err)
}

func TestAChatIsHandedOffOverRPC(t *testing.T) {
	ctx := context.Background()
	e := newChatEnv(t, 2)
	client := factoryv1connect.NewChatServiceClient(
		connect.NewClient(newTransport(t, newApp(true, constants.ChannelBrowser))))
	started, err := client.StartChat(ctx, &factoryv1.StartChatRequest{
		RepoId: e.repoID.String(), RunnerId: e.runnerID.String(),
		Harness: factoryv1.Harness_HARNESS_CLAUDE_CODE,
	})
	require.NoError(t, err)

	_, err = client.HandOffChat(ctx, &factoryv1.HandOffChatRequest{Id: "nope"})
	assert.Error(t, err)
	_, err = client.HandOffChat(ctx, &factoryv1.HandOffChatRequest{Id: started.Chat.Id})
	assert.Equal(t, connect.CodeInvalidArgument, code(err), "a new task needs a title")

	done, err := client.HandOffChat(ctx, &factoryv1.HandOffChatRequest{
		Id: started.Chat.Id, Title: "Carry on",
	})
	require.NoError(t, err)
	assert.Equal(t, "stopped", done.Chat.State)
	assert.NotEmpty(t, done.Chat.HandoffTaskId)
	assert.NotEmpty(t, done.Task.Id)
	assert.Contains(t, done.Task.Body, started.Chat.Branch)
}
