package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/github"
	"tools.xdoubleu.com/common/api/clients/sentryapi"
	"tools.xdoubleu.com/common/api/reposignals"
)

type stubGithubClient struct {
	prs       []github.PullRequest
	prsErr    error
	runs      []github.WorkflowRun
	runsErr   error
	alerts    []github.SecurityAlert
	alertsErr error
}

func (g stubGithubClient) ListFailingPullRequests(
	_ context.Context,
) ([]github.PullRequest, error) {
	return g.prs, g.prsErr
}

func (g stubGithubClient) ListFailingPullRequestsIn(
	_ context.Context, _ string, _ github.PRScope,
) ([]github.PullRequest, error) {
	return g.prs, g.prsErr
}

func (g stubGithubClient) ListWorkflowRuns(
	_ context.Context,
) ([]github.WorkflowRun, error) {
	return g.runs, g.runsErr
}

func (g stubGithubClient) ListSecurityAlerts(
	_ context.Context,
) ([]github.SecurityAlert, error) {
	return g.alerts, g.alertsErr
}

type stubSentryClient struct {
	issues []sentryapi.Issue
	err    error
}

func (s stubSentryClient) ListUnresolvedIssues(
	_ context.Context,
) ([]sentryapi.Issue, error) {
	return s.issues, s.err
}

type stubRepoSource struct {
	repos []reposignals.Repo
	err   error
}

func (s stubRepoSource) MonitoredRepos(
	_ context.Context,
) ([]reposignals.Repo, error) {
	return s.repos, s.err
}

type scopedGithubClient struct {
	stubGithubClient

	byRepo  map[string][]github.PullRequest
	failOn  string
	missing string
	scopes  map[string]github.PRScope
}

func (g scopedGithubClient) ListFailingPullRequestsIn(
	_ context.Context, repo string, scope github.PRScope,
) ([]github.PullRequest, error) {
	g.scopes[repo] = scope
	if repo == g.failOn {
		return nil, errors.New("boom")
	}
	if repo == g.missing {
		return nil, github.ErrNotFound
	}
	return g.byRepo[repo], nil
}

func loggerWithBuf() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewTextHandler(buf, nil)), buf
}

func resetGauges() {
	githubFailingPullRequests.Set(0)
	githubFailingPullRequestsByRepo.Reset()
	sentryUnresolvedIssuesByRepo.Reset()
	githubWorkflowRunFailed.Reset()
	githubOpenSecurityAlerts.Reset()
	githubSecurityAlertsFetchOK.Set(0)
	githubWorkflowRunDurationSeconds.Reset()
	sentryUnresolvedIssues.Set(0)
	sentryUnresolvedFetchOK.Set(0)
}

func failingPRs(n int) []github.PullRequest {
	return make([]github.PullRequest, n)
}

func issueIn(project string) sentryapi.Issue {
	//nolint:exhaustruct //only the project attributes an issue to a repo
	return sentryapi.Issue{Project: project}
}

func issueAt(id, level string) sentryapi.Issue {
	return sentryapi.Issue{
		ID: id, Level: level, Title: "", Culprit: "", Permalink: "",
		Count: 0, LastSeen: time.Time{}, Project: "",
	}
}

func alertWithSeverity(sev string) github.SecurityAlert {
	//nolint:exhaustruct //only Severity drives the security-alert gauge
	return github.SecurityAlert{Severity: sev}
}

func failedRun(branch, conclusion string) github.WorkflowRun {
	//nolint:exhaustruct //only Branch/Conclusion drive the workflow-run gauge
	return github.WorkflowRun{Branch: branch, Conclusion: conclusion}
}

func completedRun(name string, durationMs int64) github.WorkflowRun {
	//nolint:exhaustruct //only these fields drive the duration gauge
	return github.WorkflowRun{
		Name:       name,
		Branch:     "main",
		Status:     "completed",
		Conclusion: "success",
		StartedAt:  time.Unix(durationMs, 0),
		DurationMs: durationMs,
	}
}

func mainCompletedRun(
	name string, startedAt time.Time, conclusion string,
) github.WorkflowRun {
	//nolint:exhaustruct //only these fields drive the workflow-run gauges
	return github.WorkflowRun{
		Name:       name,
		Branch:     "main",
		Status:     "completed",
		Conclusion: conclusion,
		StartedAt:  startedAt,
	}
}

func inProgressMainRun(startedAt time.Time) github.WorkflowRun {
	//nolint:exhaustruct //only these fields drive the workflow-run gauges
	return github.WorkflowRun{
		Branch:    "main",
		Status:    "in_progress",
		StartedAt: startedAt,
	}
}

func workflowRunsJob(runs []github.WorkflowRun) *IssueSignalCollectorJob {
	//nolint:exhaustruct //only the github client is read
	return NewIssueSignalCollectorJob(
		stubGithubClient{runs: runs},
		stubSentryClient{},
	)
}

func twoRepos() stubRepoSource {
	return stubRepoSource{
		repos: []reposignals.Repo{
			{
				Slug: "o/tools", SentryProjects: []string{"tools"},
				RedPRLabel: "dependencies", RedPRBranchPrefix: "claude/",
			},
			{
				Slug: "o/check-in", SentryProjects: []string{"check-in", "check-in-web"},
				RedPRLabel: "", RedPRBranchPrefix: "agent/",
			},
		},
		err: nil,
	}
}

func TestLogAPIErr(t *testing.T) {
	t.Run("transient logs at warn", func(t *testing.T) {
		logger, buf := loggerWithBuf()
		logAPIErr(t.Context(), logger, "poll failed", errors.New("boom"), true)
		assert.Contains(t, buf.String(), "level=WARN")
	})
	t.Run("non-transient logs at error", func(t *testing.T) {
		logger, buf := loggerWithBuf()
		logAPIErr(t.Context(), logger, "poll failed", errors.New("boom"), false)
		assert.Contains(t, buf.String(), "level=ERROR")
	})
}

func TestIssueSignalCollectorIDAndRunEvery(t *testing.T) {
	//nolint:exhaustruct //only the IDs are read
	job := NewIssueSignalCollectorJob(stubGithubClient{}, stubSentryClient{})
	assert.Equal(t, "collect-issue-signals", job.ID())
	assert.Equal(t, 5*time.Minute, job.RunEvery())
}

func TestNewIssueSignalCollectorJobSeedsFetchOK(t *testing.T) {
	resetGauges()
	githubSecurityAlertsFetchOK.Set(0)

	//nolint:exhaustruct //only the seeded gauge is read
	_ = NewIssueSignalCollectorJob(stubGithubClient{}, stubSentryClient{})

	// A fresh process has no fetch to have failed yet; the gauge must read 1
	// so a deploy doesn't pend SecurityAlertsUnreadable before the first run.
	assert.InDelta(t, 1.0, testutil.ToFloat64(githubSecurityAlertsFetchOK), 0)
}

func TestIssueSignalCollectorWorkflowRunFailedLatestMain(t *testing.T) {
	t.Run("latest completed main run failed sets 1", func(t *testing.T) {
		resetGauges()
		job := workflowRunsJob([]github.WorkflowRun{
			mainCompletedRun("CI", time.Unix(100, 0), "success"),
			mainCompletedRun("CI", time.Unix(200, 0), "failure"),
		})
		logger, _ := loggerWithBuf()
		require.NoError(t, job.Run(t.Context(), logger))
		assert.InDelta(t, 1.0, testutil.ToFloat64(
			githubWorkflowRunFailed.WithLabelValues("main")), 0)
	})
	t.Run("newer completed success clears an older failure", func(t *testing.T) {
		resetGauges()
		job := workflowRunsJob([]github.WorkflowRun{
			mainCompletedRun("CI", time.Unix(100, 0), "failure"),
			mainCompletedRun("CI", time.Unix(200, 0), "success"),
		})
		logger, _ := loggerWithBuf()
		require.NoError(t, job.Run(t.Context(), logger))
		assert.InDelta(t, 0.0, testutil.ToFloat64(
			githubWorkflowRunFailed.WithLabelValues("main")), 0)
	})
	t.Run("in-progress newer run does not clear a completed failure", func(t *testing.T) {
		resetGauges()
		job := workflowRunsJob([]github.WorkflowRun{
			mainCompletedRun("CI", time.Unix(200, 0), "failure"),
			inProgressMainRun(time.Unix(300, 0)),
		})
		logger, _ := loggerWithBuf()
		require.NoError(t, job.Run(t.Context(), logger))
		assert.InDelta(t, 1.0, testutil.ToFloat64(
			githubWorkflowRunFailed.WithLabelValues("main")), 0)
	})
	t.Run("no completed main run keeps 0", func(t *testing.T) {
		resetGauges()
		job := workflowRunsJob([]github.WorkflowRun{
			inProgressMainRun(time.Unix(300, 0)),
			failedRun("feature", "failure"),
		})
		logger, _ := loggerWithBuf()
		require.NoError(t, job.Run(t.Context(), logger))
		assert.InDelta(t, 0.0, testutil.ToFloat64(
			githubWorkflowRunFailed.WithLabelValues("main")), 0)
	})
	t.Run("feature-branch failure is ignored", func(t *testing.T) {
		resetGauges()
		job := workflowRunsJob([]github.WorkflowRun{
			mainCompletedRun("CI", time.Unix(100, 0), "success"),
			failedRun("feature", "failure"),
		})
		logger, _ := loggerWithBuf()
		require.NoError(t, job.Run(t.Context(), logger))
		assert.InDelta(t, 0.0, testutil.ToFloat64(
			githubWorkflowRunFailed.WithLabelValues("main")), 0)
	})
}

func TestCollectFailingPullRequestsPerRepo(t *testing.T) {
	resetGauges()
	gh := scopedGithubClient{
		//nolint:exhaustruct //only the per-repo listing is read
		stubGithubClient: stubGithubClient{},
		byRepo: map[string][]github.PullRequest{
			"o/tools":    failingPRs(1),
			"o/check-in": failingPRs(2),
		},
		failOn:  "",
		missing: "",
		scopes:  map[string]github.PRScope{},
	}
	//nolint:exhaustruct //only the github client and repos are read
	job := (&IssueSignalCollectorJob{gh: gh}).WithRepos(twoRepos())
	logger, _ := loggerWithBuf()

	job.collectFailingPullRequests(t.Context(), logger)

	assert.InDelta(t, 3.0, testutil.ToFloat64(githubFailingPullRequests), 0)
	assert.InDelta(t, 1.0, testutil.ToFloat64(
		githubFailingPullRequestsByRepo.WithLabelValues("o/tools")), 0)
	assert.InDelta(t, 2.0, testutil.ToFloat64(
		githubFailingPullRequestsByRepo.WithLabelValues("o/check-in")), 0)
	assert.Equal(t,
		github.PRScope{Label: "", BranchPrefix: "agent/"}, gh.scopes["o/check-in"])
}

func TestCollectFailingPullRequestsOneRepoFailingKeepsGauges(t *testing.T) {
	resetGauges()
	githubFailingPullRequests.Set(9)
	gh := scopedGithubClient{
		//nolint:exhaustruct //only the per-repo listing is read
		stubGithubClient: stubGithubClient{},
		byRepo:           map[string][]github.PullRequest{"o/tools": failingPRs(1)},
		failOn:           "o/check-in",
		missing:          "",
		scopes:           map[string]github.PRScope{},
	}
	//nolint:exhaustruct //only the github client and repos are read
	job := (&IssueSignalCollectorJob{gh: gh}).WithRepos(twoRepos())
	logger, _ := loggerWithBuf()

	job.collectFailingPullRequests(t.Context(), logger)

	assert.InDelta(t, 9.0, testutil.ToFloat64(githubFailingPullRequests), 0)
}

func TestCollectFailingPullRequestsSkipsUnreadableRepo(t *testing.T) {
	resetGauges()
	gh := scopedGithubClient{
		//nolint:exhaustruct //only the per-repo listing is read
		stubGithubClient: stubGithubClient{},
		byRepo:           map[string][]github.PullRequest{"o/tools": failingPRs(1)},
		failOn:           "",
		missing:          "o/check-in",
		scopes:           map[string]github.PRScope{},
	}
	//nolint:exhaustruct //only the github client and repos are read
	job := (&IssueSignalCollectorJob{gh: gh}).WithRepos(twoRepos())
	logger, buf := loggerWithBuf()

	job.collectFailingPullRequests(t.Context(), logger)

	assert.InDelta(t, 1.0, testutil.ToFloat64(githubFailingPullRequests), 0)
	assert.Contains(t, buf.String(), "o/check-in")
	assert.NotContains(t, buf.String(), "ERROR")
}

func TestCollectFailingPullRequestsFallsBackWithoutRepos(t *testing.T) {
	resetGauges()
	//nolint:exhaustruct //only prs drives the fallback listing
	gh := stubGithubClient{prs: failingPRs(4)}
	//nolint:exhaustruct //only the github client and repos are read
	job := (&IssueSignalCollectorJob{gh: gh}).
		WithRepos(stubRepoSource{repos: nil, err: errors.New("db down")})
	logger, _ := loggerWithBuf()

	job.collectFailingPullRequests(t.Context(), logger)

	assert.InDelta(t, 4.0, testutil.ToFloat64(githubFailingPullRequests), 0)
}

func TestCollectSentryIssuesByRepo(t *testing.T) {
	resetGauges()
	sentry := stubSentryClient{
		issues: []sentryapi.Issue{
			issueIn("tools"), issueIn("tools"), issueIn("check-in"), issueIn("other"),
		},
		err: nil,
	}
	//nolint:exhaustruct //only the sentry client and repos are read
	job := (&IssueSignalCollectorJob{sentry: sentry}).WithRepos(twoRepos())
	logger, _ := loggerWithBuf()

	job.collectSentryIssues(t.Context(), logger)

	assert.InDelta(t, 4.0, testutil.ToFloat64(sentryUnresolvedIssues), 0)
	assert.InDelta(t, 2.0, testutil.ToFloat64(
		sentryUnresolvedIssuesByRepo.WithLabelValues("o/tools")), 0)
	assert.InDelta(t, 1.0, testutil.ToFloat64(
		sentryUnresolvedIssuesByRepo.WithLabelValues("o/check-in")), 0)
	assert.InDelta(t, 1.0, testutil.ToFloat64(
		sentryUnresolvedIssuesByRepo.WithLabelValues(unassignedRepo)), 0)
}

func TestCollectSentryIssuesFetchOK(t *testing.T) {
	tests := []struct {
		name      string
		sentry    stubSentryClient
		wantCount float64
		wantOK    float64
	}{
		{
			name: "success sets count and ok",
			//nolint:exhaustruct //only the count of issues drives the gauge
			sentry:    stubSentryClient{issues: []sentryapi.Issue{{}, {}, {}}, err: nil},
			wantCount: 3,
			wantOK:    1,
		},
		{
			name:      "success with none is a trustworthy zero",
			sentry:    stubSentryClient{issues: nil, err: nil},
			wantCount: 0,
			wantOK:    1,
		},
		{
			name:      "not configured clears ok and keeps count",
			sentry:    stubSentryClient{issues: nil, err: sentryapi.ErrNotConfigured},
			wantCount: 5,
			wantOK:    0,
		},
		{
			name:      "fetch error clears ok and keeps count",
			sentry:    stubSentryClient{issues: nil, err: errors.New("boom")},
			wantCount: 5,
			wantOK:    0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetGauges()
			sentryUnresolvedIssues.Set(5)
			sentryUnresolvedFetchOK.Set(1)
			//nolint:exhaustruct //only the sentry client is read
			job := &IssueSignalCollectorJob{sentry: tt.sentry}
			logger, _ := loggerWithBuf()
			job.collectSentryIssues(t.Context(), logger)
			assert.InDelta(t, tt.wantCount,
				testutil.ToFloat64(sentryUnresolvedIssues), 0)
			assert.InDelta(t, tt.wantOK,
				testutil.ToFloat64(sentryUnresolvedFetchOK), 0)
		})
	}
}

func TestCollectSecurityAlertsNoneSeedsZeroSeries(t *testing.T) {
	resetGauges()
	logger, buf := loggerWithBuf()

	//nolint:exhaustruct //only the security-alert lister is exercised
	(&IssueSignalCollectorJob{gh: stubGithubClient{}}).
		collectSecurityAlerts(t.Context(), logger)

	assert.Equal(t, len(seededSeverities),
		testutil.CollectAndCount(githubOpenSecurityAlerts))
	for _, severity := range seededSeverities {
		assert.InDelta(t, 0.0, testutil.ToFloat64(
			githubOpenSecurityAlerts.WithLabelValues(severity)), 0)
	}
	assert.InDelta(t, 1.0, testutil.ToFloat64(githubSecurityAlertsFetchOK), 0)
	assert.Empty(t, buf.String())
}

func TestCollectSecurityAlertsCountsUnseededSeverity(t *testing.T) {
	resetGauges()
	logger, _ := loggerWithBuf()

	//nolint:exhaustruct //only the security-alert lister is exercised
	job := &IssueSignalCollectorJob{
		gh: stubGithubClient{alerts: []github.SecurityAlert{
			alertWithSeverity("critical"),
			alertWithSeverity(""),
		}},
	}
	job.collectSecurityAlerts(t.Context(), logger)

	assert.InDelta(t, 1.0, testutil.ToFloat64(
		githubOpenSecurityAlerts.WithLabelValues("critical")), 0)
	assert.InDelta(t, 1.0, testutil.ToFloat64(
		githubOpenSecurityAlerts.WithLabelValues("")), 0)
	assert.Equal(t, len(seededSeverities)+1,
		testutil.CollectAndCount(githubOpenSecurityAlerts))
}

func TestCollectSecurityAlertsFailureClearsFetchOK(t *testing.T) {
	for name, err := range map[string]error{
		"forbidden":      errors.New("github API returned 403: forbidden"),
		"not configured": github.ErrNotConfigured,
	} {
		t.Run(name, func(t *testing.T) {
			resetGauges()
			githubSecurityAlertsFetchOK.Set(1)
			githubOpenSecurityAlerts.WithLabelValues("high").Set(3)
			logger, _ := loggerWithBuf()

			//nolint:exhaustruct //only the security-alert lister is exercised
			(&IssueSignalCollectorJob{
				gh: stubGithubClient{alertsErr: err},
			}).collectSecurityAlerts(t.Context(), logger)

			assert.InDelta(t, 0.0,
				testutil.ToFloat64(githubSecurityAlertsFetchOK), 0)
			assert.InDelta(t, 3.0, testutil.ToFloat64(
				githubOpenSecurityAlerts.WithLabelValues("high")), 0)
		})
	}
}

func TestCollectSecurityAlertsForbiddenIsLogged(t *testing.T) {
	resetGauges()
	logger, buf := loggerWithBuf()

	//nolint:exhaustruct //only the security-alert lister is exercised
	(&IssueSignalCollectorJob{
		gh: stubGithubClient{alertsErr: errors.New("github API returned 403: forbidden")},
	}).collectSecurityAlerts(t.Context(), logger)

	assert.Contains(t, buf.String(), "failed to list security alerts")
}

func TestIssueSignalCollectorConnectedSetsGauges(t *testing.T) {
	resetGauges()
	//nolint:exhaustruct //only the GitHub and Sentry clients are read
	job := NewIssueSignalCollectorJob(
		stubGithubClient{
			prs:    failingPRs(2),
			prsErr: nil,
			runs: []github.WorkflowRun{
				failedRun("feature", "failure"),
				completedRun("CI", 300),
				completedRun("CI", 420),
				completedRun("Deploy", 90),
				mainCompletedRun("triage", time.Unix(500, 0), "failure"),
			},
			runsErr: nil,
			alerts: []github.SecurityAlert{
				alertWithSeverity("high"),
				alertWithSeverity("high"),
				alertWithSeverity("low"),
			},
			alertsErr: nil,
		},
		stubSentryClient{
			//nolint:exhaustruct //only the count of issues drives the gauge
			issues: []sentryapi.Issue{{}, {}, {}},
			err:    nil,
		},
	)

	logger, _ := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 2.0, testutil.ToFloat64(githubFailingPullRequests), 0)
	assert.InDelta(t, 1.0,
		testutil.ToFloat64(githubWorkflowRunFailed.WithLabelValues("main")), 0)
	assert.InDelta(t, 2.0,
		testutil.ToFloat64(githubOpenSecurityAlerts.WithLabelValues("high")), 0)
	assert.InDelta(t, 1.0,
		testutil.ToFloat64(githubOpenSecurityAlerts.WithLabelValues("low")), 0)
	assert.InDelta(t, 3.0, testutil.ToFloat64(sentryUnresolvedIssues), 0)
	assert.InDelta(t, 0.42, testutil.ToFloat64(
		githubWorkflowRunDurationSeconds.WithLabelValues("CI")), 1e-9)
	assert.InDelta(t, 0.09, testutil.ToFloat64(
		githubWorkflowRunDurationSeconds.WithLabelValues("Deploy")), 1e-9)
}

func TestIssueSignalCollectorNotConnectedLeavesGaugesUntouched(t *testing.T) {
	resetGauges()
	githubFailingPullRequests.Set(11)
	sentryUnresolvedIssues.Set(22)

	job := NewIssueSignalCollectorJob(
		stubGithubClient{
			prs:       nil,
			prsErr:    github.ErrNotConfigured,
			runs:      nil,
			runsErr:   github.ErrNotConfigured,
			alerts:    nil,
			alertsErr: github.ErrNotConfigured,
		},
		stubSentryClient{issues: nil, err: sentryapi.ErrNotConfigured},
	)

	logger, buf := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 11.0, testutil.ToFloat64(githubFailingPullRequests), 0)
	assert.InDelta(t, 22.0, testutil.ToFloat64(sentryUnresolvedIssues), 0)
	assert.Contains(t, buf.String(), "GitHub is not connected")
	assert.Contains(t, buf.String(), "Sentry is not connected")
	assert.NotContains(t, buf.String(), "level=ERROR")
}

func TestIssueSignalCollectorTransientErrorsAreLoggedNotFatal(t *testing.T) {
	resetGauges()
	boom := errors.New("upstream down")
	job := NewIssueSignalCollectorJob(
		stubGithubClient{
			prs:       nil,
			prsErr:    boom,
			runs:      nil,
			runsErr:   boom,
			alerts:    nil,
			alertsErr: boom,
		},
		stubSentryClient{issues: nil, err: boom},
	)

	logger, buf := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))
	assert.Contains(t, buf.String(), "issue-signal-collector")
}

func TestIssueSignalCollectorPartialProviderStillCollectsOthers(t *testing.T) {
	resetGauges()
	job := NewIssueSignalCollectorJob(
		stubGithubClient{
			prs: failingPRs(1), prsErr: nil, runs: nil, runsErr: nil,
			alerts: nil, alertsErr: nil,
		},
		stubSentryClient{issues: nil, err: nil},
	)

	logger, buf := loggerWithBuf()
	require.NoError(t, job.Run(t.Context(), logger))

	assert.InDelta(t, 1.0, testutil.ToFloat64(githubFailingPullRequests), 0)
	assert.Empty(t, buf.String())
}

func TestErrorLevelIssues(t *testing.T) {
	t.Parallel()

	got := errorLevelIssues([]sentryapi.Issue{
		issueAt("1", "error"),
		issueAt("2", "info"),
		issueAt("3", "fatal"),
		issueAt("4", "warning"),
		issueAt("5", "debug"),
		issueAt("6", ""),
	})

	ids := make([]string, 0, len(got))
	for _, is := range got {
		ids = append(ids, is.ID)
	}
	assert.Equal(t, []string{"1", "3", "6"}, ids)
}
