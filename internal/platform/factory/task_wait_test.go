package factory_test

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/platform/api/domain"
)

func moveWaiting(
	t *testing.T,
	c factoryv1connect.TaskServiceClient,
	id string,
	wait *factoryv1.WaitParams,
) (*factoryv1.Task, error) {
	t.Helper()
	resp, err := c.MoveTask(context.Background(),
		&factoryv1.MoveTaskRequest{
			Id: id, Status: factoryv1.TaskStatus_TASK_STATUS_WAITING, Wait: wait,
		})
	if err != nil {
		return nil, err
	}
	return resp.Task, nil
}

func TestAHumanMovesATaskIntoWaitingForEachKind(t *testing.T) {
	c := browserClient(t)
	dep := create(t, c)
	for name, wait := range map[string]*factoryv1.WaitParams{
		"tasks": {
			Kind: factoryv1.WaitKind_WAIT_KIND_TASKS, TaskIds: []string{dep.Id},
			Text: "needs the dependency", ReviewAt: "2030-01-02T03:04:05Z",
		},
		"deploy": {Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "after the deploy"},
		"owner":  {Kind: factoryv1.WaitKind_WAIT_KIND_OWNER, Text: "owner decides"},
	} {
		task := create(t, c)
		moved, err := moveWaiting(t, c, task.Id, wait)
		require.NoError(t, err, name)
		assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, moved.Status, name)
		require.NotNil(t, moved.Wait, name)
		assert.Equal(t, wait.Kind, moved.Wait.Kind, name)
		assert.Equal(t, wait.Text, moved.Wait.Text, name)
		assert.Equal(t, wait.TaskIds, moved.Wait.TaskIds, name)
		assert.Equal(t, wait.ReviewAt, moved.Wait.ReviewAt, name)
		assert.Equal(t, "human:"+adminID, moved.Wait.SetBy, name)

		got, err := c.GetTask(context.Background(),
			&factoryv1.GetTaskRequest{Id: task.Id})
		require.NoError(t, err, name)
		assert.Equal(t, wait.Text, got.Task.Wait.Text, name)

		back, err := move(c, task.Id, factoryv1.TaskStatus_TASK_STATUS_BACKLOG)
		require.NoError(t, err, name)
		assert.Nil(t, back.Wait, name)
		var rows int
		require.NoError(t, testDB.QueryRow(context.Background(),
			`SELECT count(*) FROM factory.task_wait w JOIN factory.tasks t
			 ON t.id = w.task_id WHERE t.number = $1`, taskNumber(t, task.Id)).Scan(&rows))
		assert.Zero(t, rows, name)
	}
}

func TestAMoveIntoWaitingWithoutAReasonIsRefused(t *testing.T) {
	c := browserClient(t)
	task := create(t, c)
	for name, wait := range map[string]*factoryv1.WaitParams{
		"no wait":    nil,
		"no text":    {Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY},
		"blank text": {Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "  "},
		"no kind":    {Text: "why"},
		"tasks without ids": {
			Kind: factoryv1.WaitKind_WAIT_KIND_TASKS, Text: "why",
		},
		"ids on owner": {
			Kind: factoryv1.WaitKind_WAIT_KIND_OWNER, Text: "why", TaskIds: []string{task.Id},
		},
		"pull request": {
			Kind: factoryv1.WaitKind_WAIT_KIND_PULL_REQUEST, Text: "why",
		},
		"bad review_at": {
			Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "why", ReviewAt: "soon",
		},
	} {
		_, err := moveWaiting(t, c, task.Id, wait)
		require.Error(t, err, name)
		assert.Equal(t, connect.CodeInvalidArgument, code(err), name)
	}
	got, err := move(c, task.Id, factoryv1.TaskStatus_TASK_STATUS_BACKLOG)
	require.NoError(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG, got.Status)
}

func TestAWaitOnlyGoesWithAMoveIntoWaiting(t *testing.T) {
	c := browserClient(t)
	task := create(t, c)
	_, err := c.MoveTask(context.Background(), &factoryv1.MoveTaskRequest{
		Id: task.Id, Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
		Wait: &factoryv1.WaitParams{Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "x"},
	})
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, code(err))
}

func TestAnAgentWaitsOnTasksAndDeploysAndOnTheOwner(t *testing.T) {
	c := browserClient(t)
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	dep := create(t, c)
	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "waits", "body": "body",
	})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	_, err = callTool(t, session, "factory_move_task", map[string]any{
		"id": id, "status": "waiting",
	})
	require.Error(t, err, "no reason")

	_, err = callTool(t, session, "factory_move_task", map[string]any{
		"id": id, "status": "waiting", "wait_kind": "owner", "wait_text": "me",
	})
	require.NoError(t, err, "an agent can wait on the owner")

	moved, err := callTool(t, session, "factory_move_task", map[string]any{
		"id": id, "status": "waiting", "wait_kind": "tasks",
		"wait_text": "needs it", "wait_task_ids": []string{dep.Id},
	})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_BACKLOG", str(t, moved, "task", "status"))
	assert.Equal(t, "needs it", str(t, moved, "task", "wait", "text"))

	moved, err = callTool(t, session, "factory_move_task", map[string]any{
		"id": id, "status": "waiting", "wait_kind": "deploy", "wait_text": "after deploy",
	})
	require.NoError(t, err)
	assert.Equal(t, "after deploy", str(t, moved, "task", "wait", "text"))

	listed, err := callTool(t, session, "factory_list_tasks", map[string]any{
		"status": "backlog",
	})
	require.NoError(t, err)
	tasks, ok := at(t, listed, "tasks").([]any)
	require.True(t, ok)
	assert.Contains(t, fmt.Sprint(tasks), id)
}

func TestAnAgentSetsAnOwnerWaitAndTheOwnersCommentLiftsIt(t *testing.T) {
	c := browserClient(t)
	task := create(t, c)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	_, err := callTool(t, session, "factory_move_task", map[string]any{
		"id": task.Id, "status": "waiting", "wait_kind": "owner", "wait_text": "need a call",
	})
	require.NoError(t, err)

	ctx := context.Background()
	_, err = c.AddComment(ctx,
		&factoryv1.AddCommentRequest{TaskId: task.Id, Body: "go ahead"})
	require.NoError(t, err)
	got, err := c.GetTask(ctx, &factoryv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	assert.Nil(t, got.Task.Wait)
	assert.Equal(t, task.Status, got.Task.Status)
}

func TestTheOwnersCommentLeavesOtherWaitsAlone(t *testing.T) {
	c := browserClient(t)
	task := create(t, c)
	_, err := moveWaiting(t, c, task.Id, &factoryv1.WaitParams{
		Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "x",
	})
	require.NoError(t, err)
	ctx := context.Background()
	_, err = c.AddComment(ctx, &factoryv1.AddCommentRequest{TaskId: task.Id, Body: "hi"})
	require.NoError(t, err)
	got, err := c.GetTask(ctx, &factoryv1.GetTaskRequest{Id: task.Id})
	require.NoError(t, err)
	assert.NotNil(t, got.Task.Wait)
}

func TestAWaitKeepsTheTaskInItsColumn(t *testing.T) {
	c := browserClient(t)
	task := create(t, c)
	_, err := moveWaiting(t, c, task.Id, &factoryv1.WaitParams{
		Kind: factoryv1.WaitKind_WAIT_KIND_DEPLOY, Text: "x",
	})
	require.NoError(t, err)
	resp, err := c.ListTasks(context.Background(), &factoryv1.ListTasksRequest{
		Status: factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
	})
	require.NoError(t, err)
	ids := make([]string, 0, len(resp.Tasks))
	for _, got := range resp.Tasks {
		ids = append(ids, got.Id)
	}
	assert.Contains(t, ids, task.Id)
}
