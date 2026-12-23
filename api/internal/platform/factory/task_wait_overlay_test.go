package factory_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
)

func seedWait(t *testing.T, taskID, kind, setBy string) {
	t.Helper()
	_, err := testDB.Exec(context.Background(), `
		INSERT INTO factory.task_wait (task_id, kind, text, set_by)
		VALUES ($1, $2, 'x', $3)`, taskID, kind, setBy)
	require.NoError(t, err)
}

func TestPickupSkipsAReadyTaskWithAnOpenWait(t *testing.T) {
	env := browserJobEnv(t)
	autoPickup(t, true)
	task := seedTask(t, "waits", "Do it.", "ready", nil)
	seedWait(t, task.id, "tasks", "human:u1")

	assert.Nil(t, env.claim(t))

	_, err := testDB.Exec(context.Background(),
		`DELETE FROM factory.task_wait WHERE task_id = $1`, task.id)
	require.NoError(t, err)
	assert.NotNil(t, env.claim(t))
}

func TestWaitOverlayMigrationMapsLegacyWaitingRows(t *testing.T) {
	ctx := context.Background()
	cases := []struct{ kind, setBy, want string }{
		{"pull_request", "system:factory", "in_review"},
		{"owner", "human:u1", "needs_you"},
		{"tasks", "system:waiting", "in_progress"},
		{"deploy", "system:job-image", "in_progress"},
		{"tasks", "human:u1", "ready"},
		{"deploy", "agent:a1", "ready"},
	}
	ids := make([]string, len(cases))
	for i, c := range cases {
		task := seedTask(t, "legacy "+c.kind, "Do it.", "waiting", nil)
		seedWait(t, task.id, c.kind, c.setBy)
		ids[i] = task.id
	}

	raw, err := os.ReadFile("migrations/20261209070145_task_wait_overlay.sql")
	require.NoError(t, err)
	up := strings.Split(strings.Split(string(raw), "-- +goose Down")[0],
		"-- +goose Up")[1]
	_, err = testDB.Exec(ctx, up)
	require.NoError(t, err)

	for i, c := range cases {
		var status string
		var waits int
		require.NoError(t, testDB.QueryRow(ctx, `
			SELECT t.status, (SELECT count(*) FROM factory.task_wait w
				WHERE w.task_id = t.id)
			FROM factory.tasks t WHERE t.id = $1`, ids[i]).Scan(&status, &waits))
		assert.Equal(t, c.want, status, "%s by %s", c.kind, c.setBy)
		assert.Equal(t, 1, waits, "the wait row is kept")
	}
}

func TestAMergedDependencyEndsAWaitWithoutMovingTheTask(t *testing.T) {
	env, _ := parkEnv(t)
	dep := env.newTask(t, "dependency "+uuid.NewString())
	task := seedTask(t, "waits", "Do it.", "in_progress", nil)
	_, err := testDB.Exec(context.Background(), `
		INSERT INTO factory.task_wait (task_id, kind, text, set_by, task_numbers)
		VALUES ($1, 'tasks', 'x', 'human:u1', $2)`, task.id, []int64{taskNumber(t, dep.Id)})
	require.NoError(t, err)
	markMerged(t, dep.Id)

	require.NoError(t, env.app.ResumeParkedNow(context.Background()))

	got := env.task(t, task.ref())
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS, got.Task.Status)
	assert.Nil(t, got.Task.Wait)
}
