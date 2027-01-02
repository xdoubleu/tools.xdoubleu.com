package services_test

import (
	"testing"
	"time"

	"tools.xdoubleu.com/apps/polls/api/internal/services"
)

const ownerID = "user-1"

func twoTimes() []time.Time {
	return []time.Time{time.Now().Add(time.Hour), time.Now().Add(2 * time.Hour)}
}

type pollFixture struct {
	svc  *services.PollsService
	repo *fakeRepo
}

func newPollFixture(t *testing.T) *pollFixture {
	t.Helper()
	repo := newFakeRepo()
	return &pollFixture{svc: services.NewPollsService(repo), repo: repo}
}
