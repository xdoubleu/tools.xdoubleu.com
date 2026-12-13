package githubapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	permRead = "read"
	// Names of the installation permissions.
	permPulls  = "pull_requests"
	permChecks = "checks"
	// refreshBefore is how long before a read token expires it is replaced.
	refreshBefore = 5 * time.Minute
	// pageSize and maxPages bound what is read of a long list: 500 is far more than
	// any pull request here has.
	pageSize = 100
	maxPages = 5
)

// Pull request, CI and review states, as the factory shows them.
const (
	StateOpen   = "open"
	StateMerged = "merged"
	StateClosed = "closed"

	CIPending = "pending"
	CIPassing = "passing"
	CIFailing = "failing"

	ReviewApproved         = "approved"
	ReviewChangesRequested = "changes_requested"

	MergeConflicting = "conflicting"
	MergeBehind      = "behind"
	// MergeBlocked is a green ci-pass that another failing check holds back.
	MergeBlocked = "blocked"
)

// PullRequestStatus is where a pull request stands. CI and Review are empty when
// there is nothing to report (no checks, no reviews) or once it is no longer open.
type PullRequestStatus struct {
	State  string
	CI     string
	Review string
	// Mergeable is MergeConflicting, MergeBehind or MergeBlocked when auto-merge is
	// armed and the pull request still can't merge for that reason; empty otherwise.
	Mergeable string
	// MergeSHA is the commit a merged pull request produced; empty otherwise.
	MergeSHA string
	// HeadSHA is the tip of an open pull request's branch; empty otherwise.
	HeadSHA string
	// Armed is whether auto-merge is on for an open pull request.
	Armed bool
	// RequiredCI is the state of the required check ci-pass at HeadSHA: CIPending,
	// CIPassing or CIFailing; empty when it has not been reported.
	RequiredCI string
}

// RequiredCheck is the check run a pull request needs to merge.
const RequiredCheck = "ci-pass"

// ErrPullRequestGone is returned when GitHub has no such pull request.
var ErrPullRequestGone = errors.New("github: pull request not found")

// readToken is an installation token that can only read pull requests and their
// checks, remembered until shortly before it expires: polling every few minutes
// must not mint a token per call.
func (c *Client) readToken(ctx context.Context, owner, repo string) (string, error) {
	return c.cachedToken(ctx, owner+"/"+repo, owner, repo,
		map[string]string{
			permPulls: permRead, permChecks: permRead, "contents": permRead,
		})
}

// cachedToken is a token for the permissions, remembered under key until shortly
// before it expires.
func (c *Client) cachedToken(
	ctx context.Context,
	key, owner, repo string,
	perms map[string]string,
) (string, error) {
	c.mu.Lock()
	cached, ok := c.readTokens[key]
	c.mu.Unlock()
	if ok && c.now().Before(cached.ExpiresAt.Add(-refreshBefore)) {
		return cached.Value, nil
	}
	token, err := c.mint(ctx, owner, repo, perms)
	if err != nil {
		c.mu.Lock()
		delete(c.readTokens, key)
		c.mu.Unlock()
		return "", err
	}
	c.mu.Lock()
	c.readTokens[key] = token
	c.mu.Unlock()
	return token.Value, nil
}

// PullRequest reads a pull request of owner/repo with a read-only token: whether
// it is open, merged or closed, and for an open one its checks and reviews.
func (c *Client) PullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
) (PullRequestStatus, error) {
	if number < 1 {
		return PullRequestStatus{}, errors.New("github: invalid pull request number")
	}
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return PullRequestStatus{}, err
	}
	base := "/repos/" + owner + "/" + repo
	var pull struct {
		State  string `json:"state"`
		Merged bool   `json:"merged"`
		SHA    string `json:"merge_commit_sha"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		MergeableState string `json:"mergeable_state"`
		AutoMerge      any    `json:"auto_merge"`
	}
	status, err := c.do(ctx, http.MethodGet, base+"/pulls/"+strconv.Itoa(number),
		token, nil, &pull)
	if status == http.StatusNotFound {
		return PullRequestStatus{}, ErrPullRequestGone
	}
	if err != nil {
		return PullRequestStatus{}, err
	}
	switch {
	case pull.Merged:
		return PullRequestStatus{
			State: StateMerged, CI: "", Review: "", Mergeable: "",
			MergeSHA: pull.SHA, HeadSHA: "", Armed: false, RequiredCI: "",
		}, nil
	case pull.State != "open":
		return PullRequestStatus{State: StateClosed, CI: "", Review: "", Mergeable: "",
			MergeSHA: "", HeadSHA: "", Armed: false, RequiredCI: ""}, nil
	}

	ci, required, err := c.checks(ctx, base, pull.Head.SHA, token)
	if err != nil {
		return PullRequestStatus{}, err
	}
	review, err := c.reviews(ctx, base, number, token)
	if err != nil {
		return PullRequestStatus{}, err
	}
	mergeable := stuck(pull.MergeableState, pull.AutoMerge != nil)
	if mergeable == "" && pull.AutoMerge != nil && pull.MergeableState == "blocked" &&
		required == CIPassing && ci == CIFailing {
		mergeable = MergeBlocked
	}
	return PullRequestStatus{
		State: StateOpen, CI: ci, Review: review,
		Mergeable: mergeable,
		MergeSHA:  "", HeadSHA: pull.Head.SHA,
		Armed: pull.AutoMerge != nil, RequiredCI: required,
	}, nil
}

// MergeRefusedError is GitHub declining to merge a pull request, with its message.
type MergeRefusedError struct{ Message string }

func (e *MergeRefusedError) Error() string {
	return "github: merge refused: " + e.Message
}

// MergePullRequest squash-merges a pull request whose head is still sha. GitHub
// refusing (not mergeable, head moved, a check or review missing) is a
// *MergeRefusedError with its message; anything else is a plain error.
func (c *Client) MergePullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
	sha string,
) error {
	if number < 1 {
		return errors.New("github: invalid pull request number")
	}
	token, err := c.InstallationToken(ctx, owner, repo)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]string{"merge_method": "squash", "sha": sha})
	if err != nil {
		return err
	}
	path := "/repos/" + owner + "/" + repo + "/pulls/" + strconv.Itoa(number) + "/merge"
	status, data, err := c.send(ctx, http.MethodPut, path, token.Value,
		bytes.NewReader(raw))
	if err != nil {
		return err
	}
	switch {
	case status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusMethodNotAllowed, status == http.StatusConflict,
		status == http.StatusUnprocessableEntity:
		var refusal struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &refusal) != nil || refusal.Message == "" {
			refusal.Message = "status " + strconv.Itoa(status)
		}
		return &MergeRefusedError{Message: refusal.Message}
	}
	return fmt.Errorf("github: PUT %s: status %d", path, status)
}

// stuck maps GitHub's mergeable_state to what keeps an armed pull request from
// merging: a conflict ("dirty") or a head behind main.
func stuck(mergeableState string, armed bool) string {
	if !armed {
		return ""
	}
	switch mergeableState {
	case "dirty":
		return MergeConflicting
	case "behind":
		return MergeBehind
	}
	return ""
}

// failed reports whether a finished check run's conclusion is a failure.
func failed(conclusion string) bool {
	switch conclusion {
	case "failure", "timed_out", "cancelled", "action_required", "startup_failure",
		"stale":
		return true
	}
	return false
}

type checkRun struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// checks rolls the head commit's check runs up: failing if any failed, else
// pending if any hasn't finished, else passing; empty when there are none. The
// second result is the same for the required check alone.
func (c *Client) checks(
	ctx context.Context,
	base, sha, token string,
) (string, string, error) {
	if sha == "" {
		return "", "", nil
	}
	var all []checkRun
	for page := 1; page <= maxPages; page++ {
		var runs struct {
			Total     int        `json:"total_count"`
			CheckRuns []checkRun `json:"check_runs"`
		}
		_, err := c.do(ctx, http.MethodGet,
			base+"/commits/"+sha+"/check-runs?per_page=100&page="+strconv.Itoa(page),
			token, nil, &runs)
		if err != nil {
			return "", "", fmt.Errorf("checks: %w", err)
		}
		all = append(all, runs.CheckRuns...)
		if len(runs.CheckRuns) == 0 || len(all) >= runs.Total {
			break
		}
	}
	var required []checkRun
	for _, run := range all {
		if run.Name == RequiredCheck {
			required = append(required, run)
		}
	}
	return rollup(all), rollup(required), nil
}

// rollup is failing if any run failed, else pending if any hasn't finished, else
// passing; empty when there are none.
func rollup(runs []checkRun) string {
	if len(runs) == 0 {
		return ""
	}
	pending := false
	for _, run := range runs {
		switch {
		case run.Status != "completed":
			pending = true
		case failed(run.Conclusion):
			return CIFailing
		}
	}
	if pending {
		return CIPending
	}
	return CIPassing
}

// reviews is the pull request's standing review: changes requested if any
// reviewer's latest word is that, else approved if anyone approved, else empty.
// Comments, pending and dismissed reviews don't count.
func (c *Client) reviews(
	ctx context.Context,
	base string,
	number int,
	token string,
) (string, error) {
	type review struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		State string `json:"state"`
	}
	var all []review
	for page := 1; page <= maxPages; page++ {
		var got []review
		_, err := c.do(ctx, http.MethodGet,
			base+"/pulls/"+strconv.Itoa(number)+"/reviews?per_page="+
				strconv.Itoa(pageSize)+"&page="+strconv.Itoa(page),
			token, nil, &got)
		if err != nil {
			return "", fmt.Errorf("reviews: %w", err)
		}
		all = append(all, got...)
		if len(got) < pageSize {
			break
		}
	}
	// GitHub lists a pull request's reviews oldest first.
	latest := map[string]string{}
	for _, r := range all {
		switch r.State {
		case "APPROVED", "CHANGES_REQUESTED":
			latest[r.User.Login] = r.State
		case "DISMISSED":
			delete(latest, r.User.Login)
		}
	}
	approved := false
	for _, state := range latest {
		if state == "CHANGES_REQUESTED" {
			return ReviewChangesRequested, nil
		}
		approved = approved || state == "APPROVED"
	}
	if approved {
		return ReviewApproved, nil
	}
	return "", nil
}

// MergedPullRequest is a merged pull request, with the title, branch and body its
// tasks are linked from.
type MergedPullRequest struct {
	URL    string
	Title  string
	Branch string
	Body   string
	// MergeSHA is the commit the merge produced on the base branch.
	MergeSHA string
}

// MergedPullRequests lists the most recently updated merged pull requests of
// owner/repo with a read-only token: one page, enough to cover those merged
// since the last poll.
func (c *Client) MergedPullRequests(
	ctx context.Context,
	owner, repo string,
) ([]MergedPullRequest, error) {
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	var pulls []struct {
		URL      string  `json:"html_url"`
		Title    string  `json:"title"`
		Body     *string `json:"body"`
		MergedAt *string `json:"merged_at"`
		MergeSHA string  `json:"merge_commit_sha"`
		Head     struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	_, err = c.do(ctx, http.MethodGet,
		"/repos/"+owner+"/"+repo+
			"/pulls?state=closed&sort=updated&direction=desc&per_page="+
			strconv.Itoa(pageSize),
		token, nil, &pulls)
	if err != nil {
		return nil, err
	}
	out := []MergedPullRequest{}
	for _, p := range pulls {
		if p.MergedAt == nil {
			continue
		}
		body := ""
		if p.Body != nil {
			body = *p.Body
		}
		out = append(out, MergedPullRequest{
			URL: p.URL, Title: p.Title, Branch: p.Head.Ref, Body: body,
			MergeSHA: p.MergeSHA,
		})
	}
	return out, nil
}

// OpenPullRequest is an open pull request, with the title, branch and body its
// tasks are linked from.
type OpenPullRequest struct {
	URL    string
	Number int
	Title  string
	Branch string
	Body   string
	// SameRepo is whether the branch lives in the repo itself, not a fork.
	SameRepo bool
	// Author is the login of whoever opened it.
	Author string
	// Labels are the names of its labels.
	Labels []string
}

// Comment is a comment on a pull request.
type Comment struct {
	Author string
	Body   string
}

// OpenPullRequests lists the open pull requests of owner/repo with a read-only
// token: one page, far more than are ever open at once.
func (c *Client) OpenPullRequests(
	ctx context.Context,
	owner, repo string,
) ([]OpenPullRequest, error) {
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	var pulls []struct {
		URL    string  `json:"html_url"`
		Number int     `json:"number"`
		Title  string  `json:"title"`
		Body   *string `json:"body"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Head struct {
			Ref  string `json:"ref"`
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	}
	_, err = c.do(ctx, http.MethodGet,
		"/repos/"+owner+"/"+repo+"/pulls?state=open&per_page="+strconv.Itoa(pageSize),
		token, nil, &pulls)
	if err != nil {
		return nil, err
	}
	out := make([]OpenPullRequest, 0, len(pulls))
	for _, p := range pulls {
		body := ""
		if p.Body != nil {
			body = *p.Body
		}
		labels := make([]string, len(p.Labels))
		for i, l := range p.Labels {
			labels[i] = l.Name
		}
		out = append(out, OpenPullRequest{
			URL: p.URL, Number: p.Number, Title: p.Title, Branch: p.Head.Ref, Body: body,
			Author: p.User.Login, Labels: labels,
			SameRepo: p.Head.Repo != nil &&
				strings.EqualFold(p.Head.Repo.FullName, owner+"/"+repo),
		})
	}
	return out, nil
}

// PullRequestFiles lists the paths a pull request changes, with the old path of
// a rename. A pull request of more files than maxPages hold is an error, never a
// partial list.
func (c *Client) PullRequestFiles(
	ctx context.Context,
	owner, repo string,
	number int,
) ([]string, error) {
	if number < 1 {
		return nil, errors.New("github: invalid pull request number")
	}
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for page := 1; page <= maxPages; page++ {
		var files []struct {
			Name string `json:"filename"`
			Was  string `json:"previous_filename"`
		}
		_, err = c.do(ctx, http.MethodGet,
			"/repos/"+owner+"/"+repo+"/pulls/"+strconv.Itoa(number)+
				"/files?per_page="+strconv.Itoa(pageSize)+"&page="+strconv.Itoa(page),
			token, nil, &files)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			out = append(out, f.Name)
			if f.Was != "" {
				out = append(out, f.Was)
			}
		}
		if len(files) < pageSize {
			return out, nil
		}
	}
	return nil, errors.New("github: too many changed files to list")
}

// Deployed reports whether the commit sha is part of release, the commit a
// deployment runs: release is the same commit or a descendant of it. A sha
// GitHub doesn't know (or any failure) is an error, never "not deployed".
func (c *Client) Deployed(
	ctx context.Context,
	owner, repo, sha, release string,
) (bool, error) {
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return false, err
	}
	var cmp struct {
		Status string `json:"status"`
	}
	// per_page=1 keeps the commit list, which this doesn't read, to one entry.
	_, err = c.do(ctx, http.MethodGet,
		"/repos/"+owner+"/"+repo+"/compare/"+sha+"..."+release+"?per_page=1",
		token, nil, &cmp)
	if err != nil {
		return false, err
	}
	return cmp.Status == "ahead" || cmp.Status == "identical", nil
}

// ClosePullRequest closes a pull request without merging it.
func (c *Client) ClosePullRequest(
	ctx context.Context,
	owner, repo string,
	number int,
) error {
	if number < 1 {
		return errors.New("github: invalid pull request number")
	}
	token, err := c.InstallationToken(ctx, owner, repo)
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodPatch,
		"/repos/"+owner+"/"+repo+"/pulls/"+strconv.Itoa(number),
		token.Value, map[string]string{"state": "closed"}, nil)
	return err
}

// PullRequestComments lists the first page of a pull request's conversation
// comments with a read-only token.
func (c *Client) PullRequestComments(
	ctx context.Context,
	owner, repo string,
	number int,
) ([]Comment, error) {
	if number < 1 {
		return nil, errors.New("github: invalid pull request number")
	}
	token, err := c.readToken(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Body string `json:"body"`
		User struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	_, err = c.do(ctx, http.MethodGet,
		"/repos/"+owner+"/"+repo+"/issues/"+strconv.Itoa(number)+
			"/comments?per_page="+strconv.Itoa(pageSize),
		token, nil, &raw)
	if err != nil {
		return nil, err
	}
	out := make([]Comment, len(raw))
	for i, r := range raw {
		out[i] = Comment{Author: r.User.Login, Body: r.Body}
	}
	return out, nil
}

// ArmAutoMerge turns squash auto-merge on for a pull request. GitHub declining
// (the pull request is already clean, or the repo disallows auto-merge) is a
// *MergeRefusedError with its message.
func (c *Client) ArmAutoMerge(
	ctx context.Context,
	owner, repo string,
	number int,
) error {
	if number < 1 {
		return errors.New("github: invalid pull request number")
	}
	token, err := c.InstallationToken(ctx, owner, repo)
	if err != nil {
		return err
	}
	var pull struct {
		NodeID string `json:"node_id"`
	}
	if _, err = c.do(ctx, http.MethodGet,
		"/repos/"+owner+"/"+repo+"/pulls/"+strconv.Itoa(number),
		token.Value, nil, &pull); err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]any{
		"query": "mutation($id: ID!) { enablePullRequestAutoMerge(input: " +
			"{pullRequestId: $id, mergeMethod: SQUASH}) { clientMutationId } }",
		"variables": map[string]string{"id": pull.NodeID},
	})
	if err != nil {
		return err
	}
	status, data, err := c.send(ctx, http.MethodPost, "/graphql", token.Value,
		bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if status >= http.StatusMultipleChoices {
		return fmt.Errorf("github: POST /graphql: status %d", status)
	}
	var resp struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(data, &resp) != nil {
		return errors.New("github: POST /graphql: bad response")
	}
	if len(resp.Errors) > 0 {
		return &MergeRefusedError{Message: resp.Errors[0].Message}
	}
	return nil
}
