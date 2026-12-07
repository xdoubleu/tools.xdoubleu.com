//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

func TestMCPPresenterShapesEveryResult(t *testing.T) {
	f := newMCPFixture(t)
	p := local.MCPPresenter(f.svc)
	ctx := t.Context()
	job := &models.Job{ID: uuid.New(), TaskNumber: 7, Status: models.JobRunning}
	task := &f.other
	until := time.Now().Add(time.Hour)
	repoID := uuid.New()
	routine := &models.Routine{
		Name: "nightly", RepoID: repoID, Enabled: true, IntervalMinutes: 60, LastJob: job,
	}

	shown := map[string]string{
		"repos": marshal(t, p.Repos([]models.Repo{{ID: repoID, Owner: "o", Name: "n"}})),
		"tasks": marshal(t, p.Tasks(ctx, &services.Board{
			Tasks: []models.Task{*task}, LimitedUntil: &until, PickupPaused: true,
		})),
		"detail": marshal(t, p.Detail(ctx, &services.TaskDetail{Task: task})),
		"job": marshal(t, p.Job(job, []models.JobEvent{
			{Seq: 1, Kind: "log", Payload: "hi", CreatedAt: until},
		})),
		"created": marshal(t, p.Created(ctx, task)),
		"commented": marshal(t, p.Commented(ctx,
			&models.Comment{ID: uuid.New(), Body: "hey"})),
		"moved":    marshal(t, p.Moved(ctx, task)),
		"updated":  marshal(t, p.Updated(ctx, task)),
		"routines": marshal(t, p.Routines([]models.Routine{*routine})),
		"saved":    marshal(t, p.RoutineSaved(routine)),
		"run":      marshal(t, p.RoutineRun(job)),
		"deleted":  marshal(t, p.RoutineDeleted()),
	}
	assert.Contains(t, shown["repos"], `"owner":"o"`)
	assert.Contains(t, shown["tasks"], `"pickupPaused":true`)
	assert.Contains(t, shown["tasks"], `"claudeLimitedUntil"`)
	assert.Contains(t, shown["job"], `"payload":"hi"`)
	assert.Contains(t, shown["commented"], `"body":"hey"`)
	assert.Contains(t, shown["routines"], `"name":"nightly"`)
	assert.Contains(t, shown["saved"], `"intervalMinutes":60`)
	assert.Contains(t, shown["run"], `"id"`)
	assert.NotEmpty(t, shown["detail"])
	assert.NotEmpty(t, shown["created"])
	assert.NotEmpty(t, shown["moved"])
	assert.NotEmpty(t, shown["updated"])
	assert.NotNil(t, shown["deleted"])
	require.Error(t, p.Error(services.ErrForbidden))
}

func marshal(t *testing.T, m proto.Message) string {
	t.Helper()
	data, err := protojson.Marshal(m)
	require.NoError(t, err)
	return string(data)
}
