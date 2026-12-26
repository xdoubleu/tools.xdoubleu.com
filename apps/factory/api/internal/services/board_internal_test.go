package services

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

func ptr[T any](v T) *T { return &v }

func boardTask(status domain.Status) *domain.Task {
	//nolint:exhaustruct // only these fields matter here
	return &domain.Task{
		Title: "Old title", Body: "old body", Priority: domain.PriorityP1,
		Labels: []string{"docs", "Platform"}, Status: status,
	}
}

// patch is a TaskPatch of only the fields given.
func patch(mod func(*TaskPatch)) TaskPatch {
	p := TaskPatch{
		Title: nil, Body: nil, Priority: nil, Labels: nil, AddLabels: nil,
		RemoveLabels: nil,
	}
	mod(&p)
	return p
}

func actorOf(kind domain.ActorKind, browser bool) domain.Actor {
	return domain.Actor{Kind: kind, ID: "u", Browser: browser, Admin: browser, Via: ""}
}

func TestMergeLabelsRemovesThenAddsIgnoringCase(t *testing.T) {
	got := mergeLabels(
		[]string{"docs", "Platform"}, []string{"epic:x", "DOCS"}, []string{"platform"})
	assert.Equal(t, []string{"docs", "epic:x"}, got)
	assert.Equal(t, []string{}, mergeLabels(nil, nil, nil), "never nil")
}

func TestApplyPatchKeepsWhatItLeavesOut(t *testing.T) {
	backlog := boardTask(domain.StatusBacklog)
	in := applyPatch(backlog, patch(func(p *TaskPatch) {
		p.Title = ptr("New title")
		p.AddLabels = []string{"epic:x"}
		p.RemoveLabels = []string{"platform"}
	}))
	assert.Equal(t, "New title", in.Title)
	assert.Equal(t, "old body", in.Body)
	assert.Equal(t, domain.PriorityP1, in.Priority)
	assert.Equal(t, []string{"docs", "epic:x"}, in.Labels)

	in = applyPatch(backlog, patch(func(p *TaskPatch) {
		p.Body = ptr("new body")
		p.Priority = ptr(domain.PriorityP0)
		p.Labels = ptr([]string{"only"})
	}))
	assert.Equal(t, "Old title", in.Title)
	assert.Equal(t, "new body", in.Body)
	assert.Equal(t, domain.PriorityP0, in.Priority)
	assert.Equal(t, []string{"only"}, in.Labels)
}

func TestApplyPatchEditsTextInEveryColumn(t *testing.T) {
	for _, st := range []domain.Status{domain.StatusReady, domain.StatusInProgress} {
		in := applyPatch(boardTask(st), patch(func(p *TaskPatch) {
			p.Title = ptr("new title")
			p.Body = ptr("new body")
			p.AddLabels = []string{"extra"}
		}))
		assert.Equal(t, "new title", in.Title, st)
		assert.Equal(t, "new body", in.Body, st)
		assert.Equal(t, []string{"docs", "Platform", "extra"}, in.Labels, st)
	}
}

func TestCheckBulkRefusesBadInput(t *testing.T) {
	for name, tc := range map[string]struct {
		refs   []string
		status domain.Status
	}{
		"no ids":    {[]string{}, domain.StatusDone},
		"too many":  {make([]string, MaxBulkMove+1), domain.StatusDone},
		"bad state": {[]string{"T-1"}, "later"},
	} {
		_, err := checkBulk(tc.refs, tc.status)
		require.Error(t, err, name)
		assert.Equal(t, http.StatusBadRequest, status(t, err), name)
	}
}

func TestCheckBulkSortsAndDedupes(t *testing.T) {
	got, err := checkBulk([]string{"T-2", "T-1", "T-2"}, domain.StatusDone)
	require.NoError(t, err)
	assert.Equal(t, []string{"T-1", "T-2"}, got)

	refs := make([]string, MaxBulkMove)
	for i := range refs {
		refs[i] = uuid.NewString()
	}
	_, err = checkBulk(refs, domain.StatusDone)
	assert.NoError(t, err, "exactly the limit is accepted")
}

func TestScopeConfinesOnlyAJobsOwnTask(t *testing.T) {
	assert.False(t, scope{scoped: false, task: uuid.New()}.confined())
	assert.False(t, scope{scoped: true, task: uuid.Nil}.confined(), "routine job")
	assert.True(t, scope{scoped: true, task: uuid.New()}.confined())
}

func TestListTasksRefusesAnUnknownStatus(t *testing.T) {
	b := &BoardService{tasks: nil, jobs: nil, log: nil, accounts: nil, routines: nil}
	_, err := b.ListTasks(t.Context(), actorOf(domain.ActorHuman, true),
		domain.TaskFilter{Query: "", Status: "archived", RepoID: nil, Label: "",
			Signal: ""})
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, status(t, err))
	assert.True(t, strings.Contains(err.Error(), StatusNames))
}

func TestSliceLabelsInheritTheParentsAndNeverForceBugOrSandbox(t *testing.T) {
	got := sliceLabels(
		[]string{"epic:billing", "Billing", "feature", "epic", "bug", "factory-sandbox"},
		[]string{"web", "Bug", "feature"},
	)

	assert.ElementsMatch(t, []string{"epic:billing", "Billing", "feature", "web"}, got)
}

func TestSliceBodyLeadsWithPartOfAndDependsOnLines(t *testing.T) {
	body := sliceBody("Do it.", "Big feature", 9, []int64{3, 4})

	assert.Equal(t, "Part of Big feature (T-9).\nDepends on: T-3, T-4\n\nDo it.", body)
	assert.Equal(t, "Part of Big feature (T-9).\n\nDo it.",
		sliceBody("Do it.", "Big feature", 9, nil))
}

func TestTagRoutineFoundOnABodyThatNamesARoutine(t *testing.T) {
	b := &BoardService{tasks: nil, jobs: nil, log: nil, accounts: nil, routines: nil}
	agent := domain.Actor{
		Kind: domain.ActorAgent, ID: "not-a-uuid", Browser: false, Admin: false, Via: "",
	}
	in := func(body string, labels ...string) TaskInput {
		return TaskInput{
			Title: "t", Body: body, Labels: labels, Priority: "", Status: "",
		}
	}

	got, err := b.tagRoutineFound(t.Context(), agent,
		in("Found by the `posthog-ux-discovery` routine.", "ux"))
	require.NoError(t, err)
	assert.Equal(t, []string{"ux", "routine-found"}, got)

	got, err = b.tagRoutineFound(t.Context(), agent, in("plain", "ux"))
	require.NoError(t, err)
	assert.Equal(t, []string{"ux"}, got)

	got, err = b.tagRoutineFound(t.Context(), agent,
		in("found by the sweep routine", "routine-found"))
	require.NoError(t, err)
	assert.Equal(t, []string{"routine-found"}, got)

	human := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: false, Admin: false, Via: "",
	}
	got, err = b.tagRoutineFound(t.Context(), human, in("Found by the x routine"))
	require.NoError(t, err)
	assert.Empty(t, got)
}
