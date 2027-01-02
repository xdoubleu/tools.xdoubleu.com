package progressws_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/common/api/jobqueue"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/progressws"
)

// newTestService uses an idle JobQueue; its nil db is never touched.
func newTestService(t *testing.T) *progressws.Service {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	const workers = 1
	const queueSize = 10
	logger := logging.NewNopLogger()
	jq := jobqueue.NewJobQueue(ctx, logger, workers, queueSize, nil)

	return progressws.NewService(ctx, logger, []string{"*"}, jq)
}

func TestUpdateProgress_UnknownTopic(t *testing.T) {
	svc := newTestService(t)
	svc.UpdateProgress("unknown", 5, 10)
}

func TestUpdateState_UnknownTopic(t *testing.T) {
	svc := newTestService(t)
	svc.UpdateState("unknown", true, nil)
}

func TestProgress_TracksCountsAndClearsWhenDone(t *testing.T) {
	svc := newTestService(t)
	_, _, ok := svc.Progress("scan")
	assert.False(t, ok)

	svc.UpdateProgress("scan", 2, 5)
	processed, total, ok := svc.Progress("scan")
	assert.True(t, ok)
	assert.Equal(t, 2, processed)
	assert.Equal(t, 5, total)

	svc.UpdateState("scan", false, nil)
	_, _, ok = svc.Progress("scan")
	assert.False(t, ok)
}

func TestSubscribeMessageDtoTopic(t *testing.T) {
	dto := progressws.SubscribeMessageDto{Subject: "steam"}
	assert.Equal(t, "steam", dto.Topic())
}

func TestSubscribeMessageDtoValidate(t *testing.T) {
	dto := progressws.SubscribeMessageDto{Subject: "steam"}
	ok, errs := dto.Validate()
	assert.True(t, ok)
	assert.Empty(t, errs)
}
