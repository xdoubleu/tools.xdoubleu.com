package runner

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// localCIContext is the commit status the runner posts on a head it pushed.
	// A pull request carrying one (from the factory App) skips the hosted jobs it
	// covers and lets ci-pass judge the runner's verdict instead.
	localCIContext = "local-ci"
	localCILimit   = 60 * time.Minute
	localCITail    = 6000
	// localCIBranch is the branch prefix of a pull request the runner produced;
	// it never posts local-ci for any other pull request (docs/engineering/ci-and-deploy.md).
	localCIBranch = "agent/"
	// localCIPending is the description of the status posted while make ci runs.
	localCIPending = "make ci is running"
	// maxStatusDesc is GitHub's limit on a status description.
	maxStatusDesc = 140
	localCICmd    = "nix develop --command make ci"
	// localCIReportCmd prints the JSON report scripts/ci.sh wrote.
	localCIReportCmd = `cat "${CI_REPORT:-$(git rev-parse --git-dir)/ci-report.json}"`
)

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

// nixEvalFailure matches `nix develop` failing to evaluate the flake, which says
// nothing about the change under test.
var nixEvalFailure = regexp.MustCompile(
	`(?m)^error: (path '/nix/store/[^']*' does not exist|.*while evaluating)`)

// runMakeCI runs `make ci` in the job VM, writing its output to out.
func (l *jobLoop) runMakeCI(out *bytes.Buffer) (int, error) {
	ctx, cancel := context.WithTimeout(l.ctx, localCILimit)
	defer cancel()
	return l.session.Exec(ctx, []string{bashCmd, "-c", localCICmd}, "", out)
}

// ciReport is the part of scripts/ci.sh's JSON report the runner reads.
type ciReport struct {
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Tail   string `json:"tail"`
	} `json:"checks"`
}

// failedChecks names every failing check of a report, then shows the tail of each
// one's output, within limit. It is empty when the report has no failure.
func failedChecks(report string, limit int) string {
	var r ciReport
	if json.Unmarshal([]byte(report), &r) != nil {
		return ""
	}
	var names, bodies []string
	for _, c := range r.Checks {
		if c.Status == statusFail {
			names = append(names, c.Name)
			bodies = append(bodies, "--- "+c.Name+" ---\n"+strings.TrimSpace(c.Tail))
		}
	}
	if len(names) == 0 {
		return ""
	}
	text := "failing: " + strings.Join(names, ", ") + "\n" + strings.Join(bodies, "\n")
	if len(text) > limit {
		text = "..." + strings.ToValidUTF8(text[len(text)-limit+3:], "")
	}
	return text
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
// the local-ci commit status. It posts a `pending` status first, so the hosted
// workflow can tell a factory head from any other and skip the jobs it covers; the
// agent never runs or posts it. Posting a pending status is the runner's marker
// that it owns this head, so a failure to post one leaves the hosted run to judge.
func (l *jobLoop) localCI(res result) {
	if !l.r.LocalCI || l.r.GitHub == nil || res.prURL == "" || res.head == "" ||
		l.localCIHead == res.head || l.ended() != "" ||
		!strings.HasPrefix(l.job.Branch, localCIBranch) {
		return
	}
	l.localCIHead = res.head
	token, tokenErr := l.githubToken()
	if tokenErr != nil {
		l.r.Log.Warn("local CI has no GitHub token", "job", l.job.ID,
			"error", scrub(tokenErr.Error(), l.token))
	}
	post := func(state, description string) {
		if tokenErr != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx),
			publishTimeout)
		defer cancel()
		err := l.r.GitHub.SetCommitStatus(ctx, token, CommitStatus{
			Owner: l.job.RepoOwner, Repo: l.job.RepoName, SHA: res.head,
			State: state, Context: localCIContext, Description: description,
			TargetURL: strings.TrimRight(l.r.ServerURL, "/") + "/factory",
		})
		if err != nil {
			l.r.Log.Warn("could not post the local-ci status", "job", l.job.ID,
				"state", state, "error", scrub(err.Error(), l.token))
		}
	}
	post(StatusPending, localCIPending)

	var out bytes.Buffer
	code, err := l.runMakeCI(&out)
	if err == nil && code != 0 && nixEvalFailure.MatchString(out.String()) {
		// A nix evaluation error is infrastructure (a partial store path), not the
		// change: retry once on a clean buffer before judging.
		l.r.Log.Warn("local CI hit a nix eval error, retrying", "job", l.job.ID)
		out.Reset()
		code, err = l.runMakeCI(&out)
		if err == nil && code != 0 && nixEvalFailure.MatchString(out.String()) {
			l.events.note("make ci could not evaluate the nix dev shell:\n" +
				gateExcerpt(redact(out.String(), l.events.redactions), localCITail))
			post(StatusFailure, "make ci did not run: nix eval failed")
			return
		}
	}
	if err != nil || l.ended() != "" {
		l.r.Log.Warn("local CI did not run", "job", l.job.ID, "error", err)
		// Resolve the pending status: a hosted run cannot, ci-pass waits on this.
		post(StatusFailure, "make ci did not run")
		return
	}
	output := redact(out.String(), l.events.redactions)
	passed := code == 0
	excerpt := ""
	if !passed {
		var rep bytes.Buffer
		rctx, rcancel := context.WithTimeout(l.ctx, publishTimeout)
		_, rerr := l.session.Exec(rctx, []string{bashCmd, "-c", localCIReportCmd}, "", &rep)
		rcancel()
		if rerr == nil {
			excerpt = failedChecks(redact(rep.String(), l.events.redactions), localCITail)
		}
	}
	if excerpt == "" {
		excerpt = gateExcerpt(output, localCITail)
	}
	l.events.note("make ci " + map[bool]string{true: "passed", false: "failed"}[passed] +
		":\n" + excerpt)
	post(map[bool]string{true: StatusSuccess, false: StatusFailure}[passed],
		localCIDescription(passed, output))
}
