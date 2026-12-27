package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

func TestStartColumn(t *testing.T) {
	agent := domain.Actor{
		Kind: domain.ActorAgent, ID: "a", Browser: false, Admin: false, Via: "",
	}
	human := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: false, Via: "",
	}
	admin := human
	admin.Admin = true
	with := func(status domain.Status, labels ...string) TaskInput {
		in := input("A title", "A body.", domain.PriorityP2, labels)
		in.Status = status
		return in
	}
	for _, c := range []struct {
		actor domain.Actor
		in    TaskInput
		want  domain.Status
	}{
		{agent, with(""), domain.StatusBacklog},
		{agent, with("", "bug"), domain.StatusBacklog},
		{agent, with("", "routine-found"), domain.StatusBacklog},
		{agent, with(domain.StatusBacklog, "bug"), domain.StatusBacklog},
		{admin, with(domain.StatusReady), domain.StatusReady},
		{human, with(domain.StatusBacklog), domain.StatusBacklog},
		{human, with("", "bug"), domain.StatusBacklog},
		{human, with("", "routine-found"), domain.StatusBacklog},
	} {
		got, err := startColumn(c.actor, c.in)
		assert.NoError(t, err)
		assert.Equal(t, c.want, got)
	}
	for _, in := range []TaskInput{
		with(domain.StatusDone), with(domain.StatusTesting), with("nope"),
		with(domain.StatusReady, domain.LabelSpike),
	} {
		_, err := startColumn(admin, in)
		assert.Error(t, err, in.Status)
	}
	for _, actor := range []domain.Actor{human, agent} {
		_, err := startColumn(actor, with(domain.StatusReady))
		assert.Error(t, err, "only an admin approves work")
	}
}

func TestAJobSeesSandboxAndRetroTasksButNoOtherTaskOfAnother(t *testing.T) {
	task := func(labels ...string) *domain.Task {
		var t domain.Task
		t.Labels = labels
		return &t
	}
	assert.True(t, jobCanSee(task("factory-sandbox")))
	assert.True(t, jobCanSee(task("bug", "Factory-Retro")))
	assert.False(t, jobCanSee(task("bug")))
	assert.False(t, jobCanSee(task()))
}
