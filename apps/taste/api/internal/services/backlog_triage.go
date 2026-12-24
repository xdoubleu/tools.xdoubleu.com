package services

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/openrouter"
)

const (
	// upNextCap and dropCap bound the verdicts of each kind per app.
	upNextCap = 5
	dropCap   = 5

	triageBatchSize = 40
	triageMaxTokens = 4000
	maxReasonRunes  = 160
	maxConfidence   = 100

	// feedbackLimit bounds the kept and removed items the profile reads.
	feedbackLimit = 30
)

// ErrBacklogItemNotFound means the scope has no verdict for the item, or its
// app is closed to the caller.
var ErrBacklogItemNotFound = errors.New("backlog item not found")

// verdictStore holds the triage verdicts.
type verdictStore interface {
	List(ctx context.Context, subject string) ([]domain.BacklogVerdict, error)
	Save(ctx context.Context, verdicts []domain.BacklogVerdict) error
	Dismiss(ctx context.Context, subject, app, itemID string) (bool, error)
	MarkRemoved(ctx context.Context, verdicts []domain.BacklogVerdict, at time.Time) error
	Feedback(
		ctx context.Context,
		subject string,
		limit int,
	) ([]domain.BacklogVerdict, error)
}

// TriageInput is one backlog to triage. Personal and shared lists use the
// same engine: a personal list's Members is its owner, a shared list's the
// family, whose tastes together are what its items are scored against.
type TriageInput struct {
	// Subject owns the verdicts: a user, or the family's shared subject.
	Subject string
	Members []string
	Items   []consumption.BacklogItem
	// Include selects the apps whose history informs the scoring.
	Include func(appName string) bool
}

// TriageService scores backlog items against the taste of whoever the list
// belongs to, and caches the verdicts.
type TriageService struct {
	log      *LogService
	profiles profileStore
	store    verdictStore
	llm      openrouter.Client
	model    string
	now      func() time.Time
}

func NewTriageService(
	log *LogService,
	profiles profileStore,
	store verdictStore,
	llm openrouter.Client,
	model string,
) *TriageService {
	return &TriageService{
		log: log, profiles: profiles, store: store, llm: llm, model: model,
		now: time.Now,
	}
}

// Keep dismisses an item's verdict: it becomes keep and never comes back as
// consider_dropping. It reports whether the item had a verdict.
func (s *TriageService) Keep(
	ctx context.Context,
	subject, app, itemID string,
) (bool, error) {
	return s.store.Dismiss(ctx, subject, app, itemID)
}

// Refresh scores the items without a verdict, or whose verdict was scored
// against other taste, then caps up next and consider dropping per app. It
// returns the verdicts of in.Items, which are all unchanged when nothing is
// new and the taste is the same.
func (s *TriageService) Refresh(
	ctx context.Context,
	in TriageInput,
) ([]domain.BacklogVerdict, error) {
	taste, hash, err := s.taste(ctx, in)
	if err != nil {
		return nil, err
	}
	stored, err := s.store.List(ctx, in.Subject)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]domain.BacklogVerdict, len(stored))
	for _, v := range stored {
		byKey[itemKey(v.App, v.ItemID)] = v
	}

	if err = s.markRemoved(ctx, in, stored); err != nil {
		return nil, err
	}

	var todo []consumption.BacklogItem
	for _, it := range in.Items {
		if v, ok := byKey[itemKey(it.App, it.ItemID)]; !ok || v.ProfileHash != hash {
			todo = append(todo, it)
		}
	}

	changed, scoreErr := s.scoreNew(ctx, in.Subject, taste, hash, todo, byKey)

	current := make([]domain.BacklogVerdict, 0, len(in.Items))
	for _, it := range in.Items {
		if v, ok := byKey[itemKey(it.App, it.ItemID)]; ok {
			current = append(current, v)
		}
	}
	changed = append(changed, s.retitle(current, in.Items, changed)...)
	for _, v := range applyCaps(current) {
		if n := slices.IndexFunc(changed, func(c domain.BacklogVerdict) bool {
			return c.App == v.App && c.ItemID == v.ItemID
		}); n >= 0 {
			changed[n] = v
		} else {
			changed = append(changed, v)
		}
	}
	if err = s.store.Save(ctx, changed); err != nil {
		return nil, errors.Join(scoreErr, err)
	}
	return current, scoreErr
}

// markRemoved records the stored verdicts of apps in.Include covers whose item
// is no longer in in.Items: the owner removed it in its app.
func (s *TriageService) markRemoved(
	ctx context.Context,
	in TriageInput,
	stored []domain.BacklogVerdict,
) error {
	present := make(map[string]bool, len(in.Items))
	for _, it := range in.Items {
		present[itemKey(it.App, it.ItemID)] = true
	}
	gone := slices.DeleteFunc(slices.Clone(stored), func(v domain.BacklogVerdict) bool {
		return present[itemKey(v.App, v.ItemID)] ||
			(in.Include != nil && !in.Include(v.App))
	})
	if len(gone) == 0 {
		return nil
	}
	return s.store.MarkRemoved(ctx, gone, s.now())
}

// retitle updates the title of verdicts whose item was renamed or predates
// titles, and returns those that aren't already in changed.
func (s *TriageService) retitle(
	current []domain.BacklogVerdict,
	items []consumption.BacklogItem,
	changed []domain.BacklogVerdict,
) []domain.BacklogVerdict {
	titles := make(map[string]string, len(items))
	for _, it := range items {
		titles[itemKey(it.App, it.ItemID)] = it.Title
	}
	var out []domain.BacklogVerdict
	for _, v := range current {
		title := titles[itemKey(v.App, v.ItemID)]
		if v.Title == title ||
			slices.ContainsFunc(changed, func(c domain.BacklogVerdict) bool {
				return c.App == v.App && c.ItemID == v.ItemID
			}) {
			continue
		}
		v.Title = title
		out = append(out, v)
	}
	return out
}

// RefreshVerdicts is Refresh without the verdicts, for the background job.
func (s *TriageService) RefreshVerdicts(ctx context.Context, in TriageInput) error {
	_, err := s.Refresh(ctx, in)
	return err
}

// scoreNew scores todo in batches and records the verdicts in byKey. A failed
// batch is skipped and reported in the error.
func (s *TriageService) scoreNew(
	ctx context.Context,
	subject, taste, hash string,
	todo []consumption.BacklogItem,
	byKey map[string]domain.BacklogVerdict,
) ([]domain.BacklogVerdict, error) {
	scope := domain.ScopePersonal
	if consumption.IsSharedSubject(subject) {
		scope = domain.ScopeShared
	}
	now := s.now()
	var changed []domain.BacklogVerdict
	var scoreErr error
	for batch := range slices.Chunk(todo, triageBatchSize) {
		scored, batchErr := s.Score(ctx, taste, batch)
		if batchErr != nil {
			scoreErr = errors.Join(scoreErr, batchErr)
			continue
		}
		for _, it := range batch {
			sc, ok := scored[itemKey(it.App, it.ItemID)]
			if !ok {
				continue
			}
			v := byKey[itemKey(it.App, it.ItemID)]
			v.Subject, v.Scope, v.Domain = subject, scope, string(it.Domain)
			v.Title, v.RemovedAt = it.Title, nil
			v.App, v.ItemID, v.ProfileHash, v.ScoredAt = it.App, it.ItemID, hash, now
			v.Verdict, v.Reason, v.Confidence = sc.Verdict, sc.Reason, sc.Confidence
			byKey[itemKey(it.App, it.ItemID)] = v
			changed = append(changed, v)
		}
	}
	return changed, scoreErr
}

// applyCaps enforces the per-app caps and the dismissal on verdicts in
// place, and returns those it changed. The most confident verdicts keep
// their place; the rest become keep.
func applyCaps(verdicts []domain.BacklogVerdict) []domain.BacklogVerdict {
	var changed []domain.BacklogVerdict
	demote := func(i int) {
		verdicts[i].Verdict = domain.VerdictKeep
		changed = append(changed, verdicts[i])
	}
	type slot struct{ app, verdict string }
	groups := map[slot][]int{}
	for i, v := range verdicts {
		if v.Dismissed && v.Verdict == domain.VerdictConsiderDropping {
			demote(i)
			continue
		}
		if v.Verdict != domain.VerdictKeep {
			groups[slot{v.App, v.Verdict}] = append(groups[slot{v.App, v.Verdict}], i)
		}
	}
	for sl, idx := range groups {
		limit := upNextCap
		if sl.verdict == domain.VerdictConsiderDropping {
			limit = dropCap
		}
		slices.SortFunc(idx, func(a, b int) int {
			return cmp.Or(
				cmp.Compare(verdicts[b].Confidence, verdicts[a].Confidence),
				cmp.Compare(verdicts[a].ItemID, verdicts[b].ItemID),
			)
		})
		for _, i := range idx[min(limit, len(idx)):] {
			demote(i)
		}
	}
	return changed
}

func itemKey(app, itemID string) string { return app + "/" + itemID }

// Feedback returns subject's kept and removed items, newest first, for the
// profile to learn from.
func (s *TriageService) Feedback(
	ctx context.Context,
	subject string,
) ([]domain.BacklogVerdict, error) {
	return s.store.Feedback(ctx, subject, feedbackLimit)
}

// taste renders the members' profiles and histories, and hashes the profile
// parts that say what they like and bounce off, so a rewording elsewhere in a
// profile doesn't re-score the whole backlog.
func (s *TriageService) taste(
	ctx context.Context,
	in TriageInput,
) (string, string, error) {
	include := in.Include
	if include == nil {
		include = func(string) bool { return true }
	}
	members := slices.Sorted(slices.Values(in.Members))
	var b strings.Builder
	h := sha256.New()
	empty := true
	for n, member := range members {
		if len(members) > 1 {
			fmt.Fprintf(&b, "\n# Family member %d\n", n+1)
		}
		p, err := s.profiles.Get(ctx, member)
		if err != nil {
			return "", "", err
		}
		if p != nil && p.Sections != nil {
			empty = false
			writeProfile(&b, *p.Sections)
			fmt.Fprintf(h, "%s\x00%q\x00%q\n", member, p.Sections.Like, p.Sections.Bounce)
		}
		events, err := s.log.Events(ctx, member, include)
		if err != nil {
			return "", "", err
		}
		if len(events) > 0 {
			empty = false
			b.WriteString(Digest(events, s.now()))
		}
	}
	if empty {
		return "", "", errNothingConsumed
	}
	return b.String(), hex.EncodeToString(h.Sum(nil)), nil
}

func writeProfile(b *strings.Builder, p domain.ProfileSections) {
	fmt.Fprintf(b, "Profile: %s\n", p.Summary)
	for _, l := range []struct {
		name  string
		lines []string
	}{{"Likes", p.Like}, {"Drifting towards", p.Drifting}, {"Bounces off", p.Bounce}} {
		if len(l.lines) > 0 {
			fmt.Fprintf(b, "%s: %s\n", l.name, strings.Join(l.lines, "; "))
		}
	}
}

// Scored is the model's verdict on one item.
type Scored struct {
	Verdict    string
	Reason     string
	Confidence int
}

// Score asks the model for a verdict on each item against taste. Items the
// reply skips or answers invalidly are missing from the result. It is the
// engine for any list of items, not only backlogs.
func (s *TriageService) Score(
	ctx context.Context,
	taste string,
	items []consumption.BacklogItem,
) (map[string]Scored, error) {
	var list strings.Builder
	for _, it := range items {
		fmt.Fprintf(&list, "- id=%s | %s | %s",
			itemKey(it.App, it.ItemID), it.Domain, it.Title)
		if it.Creator != "" {
			fmt.Fprintf(&list, " by %s", it.Creator)
		}
		if it.Year > 0 {
			fmt.Fprintf(&list, " (%d)", it.Year)
		}
		if !it.AddedAt.IsZero() {
			fmt.Fprintf(&list, " | added %s", it.AddedAt.Format(time.DateOnly))
		}
		if it.Reason != "" {
			fmt.Fprintf(&list, " | %s", it.Reason)
		}
		list.WriteByte('\n')
	}
	resp, err := s.llm.Complete(ctx, openrouter.Request{
		Model: s.model,
		Messages: []openrouter.Message{
			openrouter.System(triageSystemPrompt),
			openrouter.User(taste + "\n## Backlog\n" + list.String()),
		},
		SchemaName: "taste_backlog_verdicts",
		Schema:     triageSchema(),
		WebSearch:  nil,
		MaxTokens:  triageMaxTokens,
	})
	if err != nil {
		return nil, fmt.Errorf("scoring backlog: %w", err)
	}
	var reply struct {
		Verdicts []struct {
			ID         string `json:"id"`
			Verdict    string `json:"verdict"`
			Reason     string `json:"reason"`
			Confidence int    `json:"confidence"`
		} `json:"verdicts"`
	}
	if err = json.Unmarshal([]byte(resp.Content), &reply); err != nil {
		return nil, fmt.Errorf("backlog verdicts are not valid JSON: %w", err)
	}
	asked := make(map[string]bool, len(items))
	for _, it := range items {
		asked[itemKey(it.App, it.ItemID)] = true
	}
	out := make(map[string]Scored, len(reply.Verdicts))
	for _, v := range reply.Verdicts {
		if !asked[v.ID] || !slices.Contains(triageVerdicts, v.Verdict) {
			continue
		}
		out[v.ID] = Scored{
			Verdict:    v.Verdict,
			Reason:     truncateRunes(strings.TrimSpace(v.Reason), maxReasonRunes),
			Confidence: min(max(v.Confidence, 0), maxConfidence),
		}
	}
	return out, nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

//nolint:gochecknoglobals // read-only list of the verdicts
var triageVerdicts = []string{
	domain.VerdictUpNext, domain.VerdictKeep, domain.VerdictConsiderDropping,
}

const triageSystemPrompt = `You triage a person's backlog of books, movies, ` +
	`series and games waiting to be consumed, against their taste: a profile ` +
	`and a history with ratings, including what they abandoned or rated low. ` +
	`More than one person means a shared list: weigh everyone's taste, and ` +
	`prefer what suits them together.

Give every listed item exactly one verdict:
- up_next: a strong fit for them now; pick only the best three to five per ` +
	`app.
- keep: fine to leave on the list. The default.
- consider_dropping: unlikely to suit them, given what they dropped or ` +
	`rated low; at most five per app, and only with real evidence.

Each reason is one short sentence naming the evidence in their history or ` +
	`profile. Never invent items or ratings. confidence is 0-100 certainty in ` +
	`the verdict. Answer with each item's id exactly as listed.`

func triageSchema() map[string]any {
	return objectSchema(map[string]any{
		"verdicts": arraySchema(objectSchema(map[string]any{
			"id":         typeSchema("string"),
			"verdict":    enumSchema(triageVerdicts...),
			"reason":     typeSchema("string"),
			"confidence": typeSchema("integer"),
		})),
	})
}

// Verdicts returns the stored verdicts of the scope's subject, limited to the
// apps the caller may read and to app when set. They are the cache Refresh
// fills; nothing is scored here.
func (s *TriageService) Verdicts(
	ctx context.Context,
	sc Scope,
	app string,
) ([]domain.BacklogVerdict, error) {
	all, err := s.store.List(ctx, sc.Subject)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(v domain.BacklogVerdict) bool {
		return (app != "" && v.App != app) || !sc.Access(v.App)
	}), nil
}

// KeepItem dismisses the verdict of app's item within the scope. It never
// touches the owning app; an item the caller may not read is not found.
func (s *TriageService) KeepItem(
	ctx context.Context,
	sc Scope,
	app, itemID string,
) error {
	if !sc.Access(app) {
		return ErrBacklogItemNotFound
	}
	ok, err := s.store.Dismiss(ctx, sc.Subject, app, itemID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBacklogItemNotFound
	}
	return nil
}
