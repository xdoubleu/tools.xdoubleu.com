//nolint:exhaustruct // fixtures set only what each test reads
package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/openrouter"
)

type memVerdicts struct {
	rows map[string]domain.BacklogVerdict
	err  error
}

func newMemVerdicts() *memVerdicts {
	return &memVerdicts{rows: map[string]domain.BacklogVerdict{}, err: nil}
}

func (m *memVerdicts) List(
	_ context.Context, subject string,
) ([]domain.BacklogVerdict, error) {
	var out []domain.BacklogVerdict
	for _, v := range m.rows {
		if v.Subject == subject && v.RemovedAt == nil {
			out = append(out, v)
		}
	}
	return out, m.err
}

func (m *memVerdicts) Save(_ context.Context, vs []domain.BacklogVerdict) error {
	for _, v := range vs {
		k := itemKey(v.App, v.ItemID)
		v.Dismissed = m.rows[k].Dismissed
		v.RemovedAt = nil
		m.rows[k] = v
	}
	return m.err
}

func (m *memVerdicts) Dismiss(_ context.Context, _, app, id string) (bool, error) {
	v, ok := m.rows[itemKey(app, id)]
	v.Dismissed, v.Verdict = true, domain.VerdictKeep
	m.rows[itemKey(app, id)] = v
	return ok, m.err
}

func (m *memVerdicts) MarkRemoved(
	_ context.Context, vs []domain.BacklogVerdict, at time.Time,
) error {
	for _, v := range vs {
		k := itemKey(v.App, v.ItemID)
		row := m.rows[k]
		row.RemovedAt = &at
		m.rows[k] = row
	}
	return m.err
}

func (m *memVerdicts) Feedback(
	_ context.Context, subject string, _ int,
) ([]domain.BacklogVerdict, error) {
	var out []domain.BacklogVerdict
	for _, v := range m.rows {
		if v.Subject == subject && (v.Dismissed || v.RemovedAt != nil) {
			out = append(out, v)
		}
	}
	return out, m.err
}

// verdictLLM answers each listed id with its verdict from byID, else keep.
type verdictLLM struct {
	byID     map[string]string
	conf     map[string]int
	requests []openrouter.Request
	err      error
	raw      string
}

func (l *verdictLLM) Complete(
	_ context.Context, req openrouter.Request,
) (*openrouter.Response, error) {
	l.requests = append(l.requests, req)
	if l.err != nil || l.raw != "" {
		//nolint:exhaustruct // only the answer matters
		return &openrouter.Response{Content: l.raw}, l.err
	}
	type v struct {
		ID         string `json:"id"`
		Verdict    string `json:"verdict"`
		Reason     string `json:"reason"`
		Confidence int    `json:"confidence"`
	}
	var vs []v
	for id := range l.byID {
		vs = append(vs, v{id, l.byID[id], "because", l.conf[id]})
	}
	b, _ := json.Marshal(map[string]any{"verdicts": vs})
	//nolint:exhaustruct // only the answer matters
	return &openrouter.Response{Content: string(b)}, nil
}

func movie(id string) consumption.BacklogItem {
	//nolint:exhaustruct // only identity matters
	return consumption.BacklogItem{
		Domain: consumption.DomainMovies, App: "movies", ItemID: id, Title: "T" + id,
	}
}

func triageFixture(
	llm openrouter.Client, profile *domain.Profile,
) (*TriageService, *memVerdicts) {
	store := newMemVerdicts()
	svc := NewTriageService(
		NewLogService([]Source{eventsSource{events: nil, err: nil}}),
		&memStore{profile: profile},
		store, llm, "m",
	)
	svc.now = func() time.Time { return clock }
	return svc, store
}

func profileWith(like string) *domain.Profile {
	//nolint:exhaustruct // only sections matter
	return &domain.Profile{Sections: &domain.ProfileSections{
		Summary: "S", Like: []string{like},
	}}
}

func items(n int) []consumption.BacklogItem {
	out := make([]consumption.BacklogItem, n)
	for i := range out {
		out[i] = movie(fmt.Sprint(i))
	}
	return out
}

func TestTriage_ScoresOnlyNewItemsAndRescoresOnProfileChange(t *testing.T) {
	llm := &verdictLLM{byID: map[string]string{"movies/1": "up_next"}}
	profile := profileWith("sci-fi")
	svc, store := triageFixture(llm, profile)
	in := TriageInput{Subject: "u", Members: []string{"u"}, Items: items(2)}

	got, err := svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, got, 1, "the model skipped movies/0")
	assert.Equal(t, domain.VerdictUpNext, got[0].Verdict)
	assert.Equal(t, domain.ScopePersonal, store.rows["movies/1"].Scope)
	assert.Equal(t, clock, store.rows["movies/1"].ScoredAt)
	assert.Len(t, llm.requests, 1)

	llm.byID = map[string]string{"movies/0": "keep"}
	_, err = svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, llm.requests, 2, "only the unscored item is asked again")
	assert.NotContains(t, llm.requests[1].Messages[1].Content, "movies/1")

	_, err = svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	assert.Len(t, llm.requests, 2, "all cached")

	profile.Sections.Summary = "reworded"
	_, err = svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	assert.Len(t, llm.requests, 2, "a rewording isn't a meaningful change")

	profile.Sections.Bounce = []string{"horror"}
	_, err = svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	assert.Len(t, llm.requests, 3)
	assert.Contains(t, llm.requests[2].Messages[1].Content, "movies/1")
}

func TestTriage_CapsPerApp(t *testing.T) {
	llm := &verdictLLM{byID: map[string]string{}, conf: map[string]int{}}
	for i := range 8 {
		id := fmt.Sprintf("movies/%d", i)
		llm.byID[id], llm.conf[id] = "up_next", i
		id = fmt.Sprintf("movies/%d", i+8)
		llm.byID[id], llm.conf[id] = "consider_dropping", i
	}
	svc, store := triageFixture(llm, profileWith("x"))

	got, err := svc.Refresh(t.Context(),
		TriageInput{Subject: "u", Members: []string{"u"}, Items: items(16)})
	require.NoError(t, err)

	counts := map[string]int{}
	for _, v := range got {
		counts[v.Verdict]++
	}
	assert.Equal(t, 5, counts[domain.VerdictUpNext])
	assert.Equal(t, 5, counts[domain.VerdictConsiderDropping])
	assert.Equal(t, 6, counts[domain.VerdictKeep])
	assert.Equal(t, domain.VerdictKeep, store.rows["movies/0"].Verdict, "least confident")
	assert.Equal(t, domain.VerdictUpNext, store.rows["movies/7"].Verdict)
}

func TestTriage_KeepIsNeverDroppedAgain(t *testing.T) {
	llm := &verdictLLM{byID: map[string]string{"movies/0": "consider_dropping"}}
	svc, store := triageFixture(llm, profileWith("x"))
	in := TriageInput{Subject: "u", Members: []string{"u"}, Items: items(1)}
	_, err := svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, domain.VerdictConsiderDropping, store.rows["movies/0"].Verdict)

	ok, err := svc.Keep(t.Context(), "u", "movies", "0")
	require.NoError(t, err)
	assert.True(t, ok)

	// Even a rescore against new taste can't bring it back.
	svc.profiles = &memStore{profile: profileWith("y")}
	got, err := svc.Refresh(t.Context(), in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, domain.VerdictKeep, got[0].Verdict)
	assert.True(t, got[0].Dismissed)
	assert.Equal(t, domain.VerdictKeep, store.rows["movies/0"].Verdict)
}

func TestTriage_BatchesAndSharedScope(t *testing.T) {
	llm := &verdictLLM{byID: map[string]string{}}
	svc, store := triageFixture(llm, profileWith("x"))
	shared := consumption.SharedSubject([16]byte{1})

	_, err := svc.Refresh(t.Context(), TriageInput{
		Subject: shared, Members: []string{"a", "b"}, Items: items(85),
	})
	require.NoError(t, err)
	require.Len(t, llm.requests, 3)
	assert.Contains(t, llm.requests[0].Messages[1].Content, "Family member 2")
	assert.Equal(t, "taste_backlog_verdicts", llm.requests[0].SchemaName)
	assert.Empty(t, store.rows, "the model answered nothing")

	llm.byID = map[string]string{"movies/3": "keep"}
	_, err = svc.Refresh(t.Context(), TriageInput{
		Subject: shared, Members: []string{"a", "b"}, Items: items(4),
	})
	require.NoError(t, err)
	assert.Equal(t, domain.ScopeShared, store.rows["movies/3"].Scope)
}

func TestTriage_Failures(t *testing.T) {
	boom := errors.New("boom")
	in := TriageInput{Subject: "u", Members: []string{"u"}, Items: items(1)}

	svc, _ := triageFixture(&verdictLLM{err: boom}, profileWith("x"))
	_, err := svc.Refresh(t.Context(), in)
	require.ErrorIs(t, err, boom)

	svc, _ = triageFixture(&verdictLLM{raw: "nope"}, profileWith("x"))
	_, err = svc.Refresh(t.Context(), in)
	require.ErrorContains(t, err, "not valid JSON")

	svc, _ = triageFixture(&verdictLLM{}, nil)
	_, err = svc.Refresh(t.Context(), in)
	require.ErrorIs(t, err, errNothingConsumed)

	svc, store := triageFixture(&verdictLLM{}, profileWith("x"))
	store.err = boom
	_, err = svc.Refresh(t.Context(), in)
	require.ErrorIs(t, err, boom)
}

func TestTriage_ScoreSanitisesTheReply(t *testing.T) {
	raw := `{"verdicts":[
		{"id":"movies/0","verdict":"up_next","reason":" ok ","confidence":250},
		{"id":"movies/1","verdict":"bogus","reason":"","confidence":1},
		{"id":"movies/9","verdict":"keep","reason":"","confidence":1},
		{"id":"movies/2","verdict":"keep","reason":"` + string(make([]rune, 0)) +
		`é","confidence":-4}]}`
	svc, _ := triageFixture(&verdictLLM{raw: raw}, profileWith("x"))

	got, err := svc.Score(t.Context(), "taste", items(3))
	require.NoError(t, err)
	assert.Equal(t, map[string]Scored{
		"movies/0": {Verdict: "up_next", Reason: "ok", Confidence: 100},
		"movies/2": {Verdict: "keep", Reason: "é", Confidence: 0},
	}, got)
	assert.Equal(t, "ab", truncateRunes("abc", 2))
}

func TestApplyCaps_LeavesEachAppItsOwnBudget(t *testing.T) {
	var vs []domain.BacklogVerdict
	for _, app := range []string{"movies", "books"} {
		for i := range 6 {
			vs = append(vs, domain.BacklogVerdict{
				App: app, ItemID: fmt.Sprint(i), Verdict: domain.VerdictUpNext,
				Confidence: i,
			})
		}
	}
	changed := applyCaps(vs)
	assert.Len(t, changed, 2, "one per app")
}

func TestTriage_RemovedItemsAreMarkedAndComeBack(t *testing.T) {
	llm := &verdictLLM{byID: map[string]string{"movies/1": "consider_dropping"}}
	svc, store := triageFixture(llm, profileWith("heist"))
	ctx := context.Background()
	in := TriageInput{Subject: "u", Members: []string{"u"}, Items: items(2), Include: nil}
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	assert.Equal(t, "T1", store.rows["movies/1"].Title)

	in.Items = items(1)
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	require.NotNil(t, store.rows["movies/1"].RemovedAt)
	assert.Nil(t, store.rows["movies/0"].RemovedAt)
	fb, err := svc.Feedback(ctx, "u")
	require.NoError(t, err)
	require.Len(t, fb, 1)

	// An app the scope doesn't cover is never read as removed.
	in.Items = nil
	in.Include = func(app string) bool { return app == "books" }
	store.rows["movies/0"] = domain.BacklogVerdict{
		Subject: "u",
		App:     "movies",
		ItemID:  "0",
	}
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	assert.Nil(t, store.rows["movies/0"].RemovedAt)

	// Back on the list, it is no longer removed.
	in.Items, in.Include = items(2), nil
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	assert.Nil(t, store.rows["movies/1"].RemovedAt)
}

func TestTriage_RetitlesStoredVerdicts(t *testing.T) {
	svc, store := triageFixture(
		&verdictLLM{byID: map[string]string{"movies/0": "keep"}}, profileWith("heist"))
	ctx := context.Background()
	in := TriageInput{Subject: "u", Members: []string{"u"}, Items: items(1), Include: nil}
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	row := store.rows["movies/0"]
	row.Title = ""
	store.rows["movies/0"] = row
	require.NoError(t, svc.RefreshVerdicts(ctx, in))
	assert.Equal(t, "T0", store.rows["movies/0"].Title)
}

func TestBacklogFeedback(t *testing.T) {
	assert.Empty(t, BacklogFeedback(nil))
	gone := clock
	out := BacklogFeedback([]domain.BacklogVerdict{
		{Title: "Kept", Domain: "movies", Dismissed: true},
		{Title: "Dropped", Domain: "games", RemovedAt: &gone,
			Verdict: domain.VerdictConsiderDropping},
		{Title: "Gone", Domain: "books", RemovedAt: &gone},
		{Title: "Ignored", Domain: "books"},
	})
	assert.Contains(t, out, "- Kept (movies)")
	assert.Contains(t, out, "- Dropped (games), removed after we suggested")
	assert.Contains(t, out, "- Gone (books)\n")
	assert.NotContains(t, out, "Ignored")
}

type fakeBacklog struct{ items []consumption.BacklogItem }

func (f fakeBacklog) Owned(
	context.Context, string, func(string) bool,
) ([]consumption.BacklogItem, error) {
	return f.items, nil
}

func TestBacklogRefreshService(t *testing.T) {
	svc, store := triageFixture(
		&verdictLLM{byID: map[string]string{"movies/0": "keep"}}, profileWith("heist"))
	r := NewBacklogRefreshService(fakeBacklog{items: items(1)}, svc, true)
	assert.True(t, r.Configured())
	require.NoError(
		t,
		r.Refresh(context.Background(), "u", func(string) bool { return true }),
	)
	assert.Contains(t, store.rows, "movies/0")

	// No history and no profile: nothing to score against, not an error.
	empty, _ := triageFixture(&verdictLLM{}, nil)
	require.NoError(t, NewBacklogRefreshService(fakeBacklog{items: items(1)}, empty, true).
		Refresh(context.Background(), "u", func(string) bool { return true }))
}

func TestTriageVerdictsAndKeepItem(t *testing.T) {
	store := newMemVerdicts()
	store.rows[itemKey("movies", "1")] = domain.BacklogVerdict{
		Subject: "u", App: "movies", ItemID: "1", Verdict: domain.VerdictUpNext,
	}
	store.rows[itemKey("books", "2")] = domain.BacklogVerdict{
		Subject: "u", App: "books", ItemID: "2", Verdict: domain.VerdictUpNext,
	}
	svc := &TriageService{store: store}
	ctx := context.Background()
	sc := Scope{User: "u", Subject: "u", Access: func(app string) bool {
		return app == "movies"
	}}

	got, err := svc.Verdicts(ctx, sc, "")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "movies", got[0].App)

	got, err = svc.Verdicts(ctx, sc, "books")
	require.NoError(t, err)
	assert.Empty(t, got)

	require.ErrorIs(t, svc.KeepItem(ctx, sc, "books", "2"), ErrBacklogItemNotFound)
	require.NoError(t, svc.KeepItem(ctx, sc, "movies", "1"))
	require.ErrorIs(t, svc.KeepItem(ctx, sc, "movies", "9"), ErrBacklogItemNotFound)

	store.err = errors.New("db down")
	_, err = svc.Verdicts(ctx, sc, "")
	require.Error(t, err)
	require.Error(t, svc.KeepItem(ctx, sc, "movies", "1"))
}
