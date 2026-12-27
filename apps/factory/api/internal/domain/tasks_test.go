package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

func TestStatusValid(t *testing.T) {
	for _, s := range []domain.Status{
		domain.StatusBacklog, domain.StatusReady, domain.StatusInProgress,
		domain.StatusInReview, domain.StatusNeedsYou, domain.StatusDone,
		domain.StatusTesting,
	} {
		assert.True(t, s.Valid(), s)
	}
	assert.False(t, domain.Status("").Valid())
	assert.False(t, domain.Status("archived").Valid())
}

func TestPriorityValid(t *testing.T) {
	for _, p := range []domain.Priority{
		domain.PriorityP0, domain.PriorityP1, domain.PriorityP2,
	} {
		assert.True(t, p.Valid(), p)
	}
	assert.False(t, domain.Priority("").Valid())
	assert.False(t, domain.PriorityInvalid.Valid())
}

func TestActorString(t *testing.T) {
	a := domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      "u1",
		Browser: true,
		Admin:   true,
		Via:     "",
	}
	assert.Equal(t, "human:u1", a.String())
}

func TestActorChannel(t *testing.T) {
	assert.Equal(
		t,
		"browser",
		domain.Actor{
			Kind:    "",
			ID:      "",
			Browser: true,
			Admin:   false,
			Via:     "",
		}.Channel(),
	)
	assert.Equal(
		t,
		"other",
		domain.Actor{
			Kind:    "",
			ID:      "",
			Browser: false,
			Admin:   false,
			Via:     "",
		}.Channel(),
	)
}

func TestIsBrowserAdminNeedsHumanAdminInBrowser(t *testing.T) {
	ok := domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      "u",
		Browser: true,
		Admin:   true,
		Via:     "",
	}
	assert.True(t, ok.IsBrowserAdmin())

	noBrowser := ok
	noBrowser.Browser = false
	assert.False(t, noBrowser.IsBrowserAdmin())

	noAdmin := ok
	noAdmin.Admin = false
	assert.False(t, noAdmin.IsBrowserAdmin())

	otherKind := ok
	otherKind.Kind = "agent"
	assert.False(t, otherKind.IsBrowserAdmin())
}

func TestReadyAndRoutinesFollowThePermissionNotTheChannel(t *testing.T) {
	adminOverMCP := domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      "u",
		Browser: false,
		Admin:   true,
		Via:     "",
	}
	assert.True(t, adminOverMCP.CanMoveToReady())
	assert.True(t, adminOverMCP.CanManageRoutines())
	assert.False(t, adminOverMCP.IsBrowserAdmin())

	agent := domain.Actor{
		Kind:    domain.ActorAgent,
		ID:      "a",
		Browser: false,
		Admin:   false,
		Via:     "",
	}
	assert.False(t, agent.CanMoveToReady())
	agent.Admin = true
	assert.False(t, agent.CanMoveToReady(), "never an agent, whatever it holds")
	agent.Admin = false
	assert.True(t, agent.CanManageRoutines())

	person := adminOverMCP
	person.Admin = false
	assert.False(t, person.CanMoveToReady())
	assert.False(t, person.CanManageRoutines())
}

func TestHarnessValid(t *testing.T) {
	assert.True(t, domain.HarnessClaudeCode.Valid())
	assert.True(t, domain.HarnessOpenCode.Valid())
	assert.False(t, domain.Harness("").Valid())
	assert.False(t, domain.HarnessInvalid.Valid())
}

func TestTaskRefRoundTrips(t *testing.T) {
	assert.Equal(t, "T-142", domain.TaskRef(142))
	for _, ref := range []string{"T-142", "t-142", "t142", " 142 "} {
		n, ok := domain.ParseTaskRef(ref)
		assert.True(t, ok, ref)
		assert.EqualValues(t, 142, n, ref)
	}
}

func TestParseTaskRefRejectsNonNumbers(t *testing.T) {
	for _, ref := range []string{"", "T-", "T-0", "T--1", "abc", "211de0a1"} {
		_, ok := domain.ParseTaskRef(ref)
		assert.False(t, ok, ref)
	}
}

func TestHasLabel(t *testing.T) {
	assert.True(t, domain.HasLabel([]string{"bug", "Spike"}, domain.LabelSpike))
	assert.False(t, domain.HasLabel([]string{"bug"}, domain.LabelSpike))
	assert.False(t, domain.HasLabel(nil, domain.LabelSpike))
}
