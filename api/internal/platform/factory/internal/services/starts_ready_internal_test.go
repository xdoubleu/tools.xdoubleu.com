package services

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

func TestStartsReady(t *testing.T) {
	actor := func(kind domain.ActorKind, id string) domain.Actor {
		return domain.Actor{Kind: kind, ID: id, Browser: false, Admin: false, Via: ""}
	}
	agent := actor(domain.ActorAgent, "agent-1")
	runner := actor(domain.ActorAgent, "runner:abc")
	in := func(labels ...string) TaskInput {
		return input("A title", "A body.", domain.PriorityP2, labels)
	}
	assert.True(t, startsReady(agent, in("bug")))
	assert.True(t, startsReady(agent, in("routine-found")))
	assert.True(t, startsReady(runner, in(SandboxLabel, "bug")))
	assert.True(t, startsReady(runner, in(SandboxLabel, "factory-retro")))
	assert.False(t, startsReady(agent, in("feature")))
	assert.False(t, startsReady(runner, in("bug")), "no sandbox label")
	assert.False(t, startsReady(runner, in(SandboxLabel)), "neither bug nor retro")
	assert.False(t, startsReady(actor(domain.ActorHuman, "u"), in("bug")))
}

func TestStartColumn(t *testing.T) {
	agent := domain.Actor{
		Kind: domain.ActorAgent, ID: "a", Browser: false, Admin: false, Via: "",
	}
	human := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: false, Via: "",
	}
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
		{agent, with("", "bug"), domain.StatusReady},
		{agent, with(domain.StatusBacklog, "bug"), domain.StatusBacklog},
		{agent, with(domain.StatusReady), domain.StatusReady},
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
		_, err := startColumn(agent, in)
		assert.Error(t, err, in.Status)
	}
	_, err := startColumn(human, with(domain.StatusReady))
	assert.Error(t, err, "a non-admin human can't approve")
}

func TestAJobsFindingStartsReadyAndEverythingElseItFilesInBacklog(t *testing.T) {
	filed := func(status domain.Status, labels ...string) TaskInput {
		return TaskInput{
			Title: "", Body: "", Priority: "", Labels: labels, Status: status,
		}
	}
	cases := []struct {
		name string
		in   TaskInput
		want domain.Status
	}{
		{"retro", filed("", "factory-retro"), ""},
		{"retro, any case", filed("", "Factory-Retro"), ""},
		{"retro asking for ready", filed(domain.StatusReady, "factory-retro"), ""},
		{"bug", filed("", "bug"), ""},
		{"routine find", filed("", "routine-found"), ""},
		{"epic step", filed("", "chore", "epic:x"), domain.StatusBacklog},
		{"feature asking for ready", filed(domain.StatusReady, "feature"),
			domain.StatusBacklog},
		{"no label", filed(""), domain.StatusBacklog},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, jobStartStatus(c.in), c.name)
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
