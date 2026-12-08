package githubapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Finding kinds, and the severities a Finding carries.
const (
	KindWorkflow   = "workflow"
	KindPullCI     = "pull_request"
	KindDependabot = "dependabot"
	KindCodeScan   = "code_scanning"
	KindSecretScan = "secret_scanning"

	SeverityCritical = "critical"
	SeverityWarning  = "warning"
)

// Finding is one open problem of a repository: a red workflow on the default
// branch, an open pull request whose checks fail, or a security alert.
type Finding struct {
	Kind     string
	Title    string
	URL      string
	Severity string
	Since    time.Time
}

// runsScan is how many recent default-branch runs are read to find each
// workflow's latest.
const runsScan = 50

// Findings reads owner/repo's open problems with read-only tokens. It returns
// what it could read together with the errors of what it could not: the alert
// reads need the App's security permissions, which it may not have been granted.
func (c *Client) Findings(
	ctx context.Context,
	owner, repo, branch string,
) ([]Finding, error) {
	token, err := c.cachedToken(ctx, owner+"/"+repo+"#ci", owner, repo,
		map[string]string{
			"actions": permRead, permChecks: permRead, permPulls: permRead,
		})
	if err != nil {
		return nil, err
	}
	base := "/repos/" + owner + "/" + repo
	var out []Finding
	var errs []error
	runs, err := c.redRuns(ctx, base, branch, token)
	out, errs = append(out, runs...), appendErr(errs, "workflow runs", err)
	pulls, err := c.failingPulls(ctx, base, token)
	out, errs = append(out, pulls...), appendErr(errs, "pull requests", err)

	alertToken, err := c.cachedToken(ctx, owner+"/"+repo+"#alerts", owner, repo,
		map[string]string{
			"security_events": permRead, "dependabot_alerts": permRead,
			"secret_scanning_alerts": permRead,
		})
	if err != nil {
		return out, errors.Join(append(errs,
			fmt.Errorf("alerts (the App needs the security read permissions): %w", err))...)
	}
	alerts, err := c.alerts(ctx, base, alertToken)
	out, errs = append(out, alerts...), appendErr(errs, "alerts", err)
	return out, errors.Join(errs...)
}

func appendErr(errs []error, what string, err error) []error {
	if err == nil {
		return errs
	}
	return append(errs, fmt.Errorf("%s: %w", what, err))
}

// redRuns are the workflows whose latest run on branch failed.
func (c *Client) redRuns(
	ctx context.Context,
	base, branch, token string,
) ([]Finding, error) {
	var got struct {
		Runs []struct {
			WorkflowID int64     `json:"workflow_id"`
			Name       string    `json:"name"`
			Conclusion string    `json:"conclusion"`
			URL        string    `json:"html_url"`
			UpdatedAt  time.Time `json:"updated_at"`
		} `json:"workflow_runs"`
	}
	path := base + "/actions/runs?status=completed&exclude_pull_requests=true&per_page=" +
		strconv.Itoa(runsScan)
	if branch != "" {
		path += "&branch=" + branch
	}
	if _, err := c.do(ctx, http.MethodGet, path, token, nil, &got); err != nil {
		return nil, err
	}
	// Runs come newest first, so the first of a workflow is its latest.
	seen := map[int64]bool{}
	var out []Finding
	for _, r := range got.Runs {
		if seen[r.WorkflowID] {
			continue
		}
		seen[r.WorkflowID] = true
		if failed(r.Conclusion) {
			out = append(out, Finding{
				Kind: KindWorkflow, Title: r.Name + " is red on " + branch,
				URL: r.URL, Severity: SeverityCritical, Since: r.UpdatedAt,
			})
		}
	}
	return out, nil
}

// failingPulls are the open pull requests whose head's checks fail.
func (c *Client) failingPulls(
	ctx context.Context,
	base, token string,
) ([]Finding, error) {
	var pulls []struct {
		URL       string    `json:"html_url"`
		Number    int       `json:"number"`
		Title     string    `json:"title"`
		UpdatedAt time.Time `json:"updated_at"`
		Head      struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if _, err := c.do(ctx, http.MethodGet,
		base+"/pulls?state=open&per_page="+strconv.Itoa(pageSize),
		token, nil, &pulls); err != nil {
		return nil, err
	}
	var out []Finding
	for _, p := range pulls {
		ci, _, err := c.checks(ctx, base, p.Head.SHA, token)
		if err != nil {
			return out, err
		}
		if ci == CIFailing {
			out = append(out, Finding{
				Kind:  KindPullCI,
				Title: fmt.Sprintf("PR #%d %s: checks failing", p.Number, p.Title),
				URL:   p.URL, Severity: SeverityWarning, Since: p.UpdatedAt,
			})
		}
	}
	return out, nil
}

// alerts lists the open Dependabot, code-scanning and secret-scanning alerts. A
// feature that is off for the repository answers 403 or 404 and counts as none.
func (c *Client) alerts(ctx context.Context, base, token string) ([]Finding, error) {
	var out []Finding
	var errs []error

	var dep []struct {
		URL       string    `json:"html_url"`
		CreatedAt time.Time `json:"created_at"`
		Advisory  struct {
			Summary  string `json:"summary"`
			Severity string `json:"severity"`
		} `json:"security_advisory"`
		Dependency struct {
			Package struct {
				Name string `json:"name"`
			} `json:"package"`
		} `json:"dependency"`
	}
	err := c.alertList(ctx, base+"/dependabot/alerts", token, &dep)
	errs = appendErr(errs, "dependabot", err)
	for _, a := range dep {
		out = append(out, Finding{
			Kind: KindDependabot, URL: a.URL, Since: a.CreatedAt,
			Title: fmt.Sprintf("Dependabot %s: %s (%s)", a.Advisory.Severity,
				a.Advisory.Summary, a.Dependency.Package.Name),
			Severity: severityOf(a.Advisory.Severity),
		})
	}

	var code []struct {
		URL       string    `json:"html_url"`
		CreatedAt time.Time `json:"created_at"`
		Rule      struct {
			Description string `json:"description"`
			Severity    string `json:"security_severity_level"`
		} `json:"rule"`
	}
	err = c.alertList(ctx, base+"/code-scanning/alerts", token, &code)
	errs = appendErr(errs, "code scanning", err)
	for _, a := range code {
		out = append(out, Finding{
			Kind: KindCodeScan, URL: a.URL, Since: a.CreatedAt,
			Title:    "Code scanning: " + a.Rule.Description,
			Severity: severityOf(a.Rule.Severity),
		})
	}

	var secrets []struct {
		URL        string    `json:"html_url"`
		CreatedAt  time.Time `json:"created_at"`
		SecretType string    `json:"secret_type_display_name"`
	}
	err = c.alertList(ctx, base+"/secret-scanning/alerts", token, &secrets)
	errs = appendErr(errs, "secret scanning", err)
	for _, a := range secrets {
		out = append(out, Finding{
			Kind: KindSecretScan, URL: a.URL, Since: a.CreatedAt,
			Title: "Secret scanning: " + a.SecretType, Severity: SeverityCritical,
		})
	}
	return out, errors.Join(errs...)
}

// alertList reads one page of open alerts into out; a feature that is off is none.
func (c *Client) alertList(
	ctx context.Context,
	path, token string,
	out any,
) error {
	status, err := c.do(ctx, http.MethodGet,
		path+"?state=open&per_page="+strconv.Itoa(pageSize), token, nil, out)
	if status == http.StatusForbidden || status == http.StatusNotFound {
		return nil
	}
	return err
}

func severityOf(level string) string {
	switch level {
	case "critical", "high":
		return SeverityCritical
	}
	return SeverityWarning
}
