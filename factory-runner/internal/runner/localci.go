package runner

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// localCIContext is the commit status the runner posts; it is not a required
	// check, so it only records what `make ci` said (shadow mode).
	localCIContext = "local-ci"
	localCILimit   = 60 * time.Minute
	localCITail    = 6000
	// maxStatusDesc is GitHub's limit on a status description.
	maxStatusDesc = 140
	localCICmd    = "nix develop --command make ci"
)

// Commit statuses as GitHub names them.
const (
	StatusSuccess = "success"
	StatusFailure = "failure"
)

// CommitStatus is a status on a commit.
type CommitStatus struct {
	Owner, Repo, SHA string
	State            string
	Context          string
	Description      string
	TargetURL        string
}

// SetCommitStatus implements GitHubAPI.
func (c *GitHubClient) SetCommitStatus(
	ctx context.Context,
	token string,
	s CommitStatus,
) error {
	path := "/repos/" + url.PathEscape(s.Owner) + "/" + url.PathEscape(s.Repo) +
		"/statuses/" + url.PathEscape(s.SHA)
	body := map[string]string{
		"state": s.State, "context": s.Context, "description": s.Description,
	}
	if s.TargetURL != "" {
		body["target_url"] = s.TargetURL
	}
	if err := c.do(ctx, http.MethodPost, path, token, body, nil); err != nil {
		return fmt.Errorf("post a commit status: %w", err)
	}
	return nil
}

// ciStep is a line `make ci` prints to name a check as it starts.
var ciStep = regexp.MustCompile(`(?m)^==> (\S.*?)\s*$`)

// localCIDescription lists the checks `make ci` ran, within GitHub's limit; the
// full list is in the job's log.
func localCIDescription(ok bool, output string) string {
	verdict := "make ci failed"
	if ok {
		verdict = "make ci passed"
	}
	var names []string
	for _, m := range ciStep.FindAllStringSubmatch(output, -1) {
		names = append(names, m[1])
	}
	if len(names) == 0 {
		return verdict
	}
	desc := verdict + ": " + strings.Join(names, ", ")
	if len(desc) > maxStatusDesc {
		desc = strings.ToValidUTF8(desc[:maxStatusDesc-3], "") + "..."
	}
	return desc
}

// githubToken is a push token for GitHub calls, reused for a while.
func (l *jobLoop) githubToken() (string, error) {
	if l.token == "" || l.now().Sub(l.tokenAt) > tokenLife {
		token, err := l.r.pushToken(l.ctx, l.job.ID)
		if err != nil || token == "" {
			return "", fmt.Errorf("get a token: %w",
				cmp.Or(err, errors.New("none given")))
		}
		l.token, l.tokenAt = token, l.now()
	}
	return l.token, nil
}

// localCI runs `make ci` in the job VM on the pushed head and posts the verdict as
// the local-ci commit status. The agent never runs or posts it, and nothing here
// can fail the job: a CI that cannot run or post is logged and skipped.
func (l *jobLoop) localCI(res result) {
	if !l.r.LocalCI || l.r.GitHub == nil || res.prURL == "" || res.head == "" ||
		l.localCIHead == res.head || l.ended() != "" {
		return
	}
	l.localCIHead = res.head
	ctx, cancel := context.WithTimeout(l.ctx, localCILimit)
	var out bytes.Buffer
	code, err := l.session.Exec(ctx, []string{bashCmd, "-c", localCICmd}, "", &out)
	cancel()
	if err != nil || l.ended() != "" {
		l.r.Log.Warn("local CI did not run", "job", l.job.ID, "error", err)
		return
	}
	output := redact(out.String(), l.events.redactions)
	passed := code == 0
	l.events.note("make ci " + map[bool]string{true: "passed", false: "failed"}[passed] +
		":\n" + gateExcerpt(output, localCITail))

	token, err := l.githubToken()
	if err == nil {
		ctx, cancel = context.WithTimeout(l.ctx, publishTimeout)
		defer cancel()
		err = l.r.GitHub.SetCommitStatus(ctx, token, CommitStatus{
			Owner: l.job.RepoOwner, Repo: l.job.RepoName, SHA: res.head,
			State:       map[bool]string{true: StatusSuccess, false: StatusFailure}[passed],
			Context:     localCIContext,
			Description: localCIDescription(passed, output),
			TargetURL:   strings.TrimRight(l.r.ServerURL, "/") + "/factory",
		})
	}
	if err != nil {
		l.r.Log.Warn("could not post the local-ci status", "job", l.job.ID,
			"error", scrub(err.Error(), l.token))
	}
}
