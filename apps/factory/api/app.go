// Package factory is the admin-only task board of the software factory.
package factory

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/factory/api/inbound/jobs"
	fconnect "tools.xdoubleu.com/apps/factory/api/inbound/rpc"
	"tools.xdoubleu.com/apps/factory/api/internal/alerting"
	factorydb "tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/threading"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/sentryapi"
	"tools.xdoubleu.com/platform/api/slack"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Factory struct {
	app.Base
	services *services.Services
	db       postgres.DB
	jobQueue *jobqueue.JobQueue
	// stepUp checks the TOTP code that creating a runner needs.
	stepUp        StepUp
	heartbeatHold time.Duration
	jobAccounts   JobAccounts
	jobTokens     JobTokens
	github        GitHub
	sentry        sentryapi.Client
	notifier      services.Notifier
	slackURL      string
	webURL        string
	// webhookSecret signs the GitHub App's webhook deliveries; empty turns the
	// endpoint off.
	webhookSecret string
	// alertSecret signs the alert deliveries to POST /factory/routine-trigger;
	// empty turns the endpoint off.
	alertSecret string
	// sentrySecret is the Sentry integration's client secret, which signs its
	// deliveries to the same endpoint; empty answers them 401.
	sentrySecret string
	// botToken and botChannel are the Slack app that posts critical alerts and
	// their progress; either empty leaves alerts to queue their job only.
	botToken, botChannel string
	threads              alerting.Threads
	digests              services.DigestSource
	reporterMail         services.ReporterMail
}

// WithJobTokens gives every claimed job a token of its own, confined to its task.
// Without it a job can't reach the board.
func WithJobTokens(tokens JobTokens) Option {
	return func(a *Factory) { a.jobTokens = tokens }
}

// WithJobAccounts names the people behind agents, and still ends the accounts of
// jobs from before the tokens.
func WithJobAccounts(accounts JobAccounts) Option {
	return func(a *Factory) { a.jobAccounts = accounts }
}

// WithGitHub lets a running job fetch a short-lived token to push its branch and
// open its pull request. Without it jobs end in Needs you with the work on the Mac.
func WithGitHub(github GitHub) Option {
	return func(a *Factory) { a.github = github }
}

// WithNotifier posts job outcomes and runner pairings to a notifier (Slack), with
// task links under webURL. Without it nothing is posted.
func WithNotifier(notifier services.Notifier, webURL string) Option {
	return func(a *Factory) { a.notifier, a.webURL = notifier, webURL }
}

// WithSlack posts job outcomes and runner pairings to the Slack incoming webhook,
// with task links under webURL. An empty address posts nothing; one that isn't
// https is refused with a warning.
func WithSlack(webhookURL, webURL string) Option {
	return func(a *Factory) { a.slackURL, a.webURL = webhookURL, webURL }
}

// WithImageDigestSource sets where the published job image digest is read, which
// resumes tasks parked on the sandbox when it changes. Without it nothing is
// parked and a sandbox block goes to Needs you.
func WithImageDigestSource(src func(context.Context) (string, error)) Option {
	return func(a *Factory) { a.digests = src }
}

// WithReporterMail emails the user who reported a problem once, when its task
// moves to Done. email resolves a user's address and send queues the mail.
// Without it nobody is told.
func WithReporterMail(
	email func(ctx context.Context, userID string) (string, error),
	send func(to, subject, body string),
) Option {
	return func(a *Factory) {
		a.reporterMail = services.ReporterMail{Email: email, Send: send, WebURL: ""}
	}
}

// Option adjusts a Factory.
type Option func(*Factory)

// WithStepUp sets the check run before a runner is created. Without it,
// creating a runner is refused.
func WithStepUp(stepUp StepUp) Option {
	return func(a *Factory) { a.stepUp = stepUp }
}

// WithGitHubWebhookSecret turns on POST /factory/github-webhook, which the
// factory GitHub App calls when a pull request changes. Without a secret the
// endpoint answers 503 and only the poll moves merged tasks.
func WithGitHubWebhookSecret(secret string) Option {
	return func(a *Factory) { a.webhookSecret = secret }
}

// WithSentryHook lets Sentry's integration webhook post triggered metric alerts
// to POST /factory/routine-trigger, signed with its client secret.
func WithSentryHook(secret string) Option {
	return func(a *Factory) { a.sentrySecret = secret }
}

// WithAlertTrigger turns on POST /factory/routine-trigger, which Alertmanager and
// PostHog call with a firing rule, signed with secret. Without a secret the
// endpoint answers 503.
func WithAlertTrigger(secret string) Option {
	return func(a *Factory) { a.alertSecret = secret }
}

// WithSlackBot posts through a Slack app (chat:write) to channel instead of the
// incoming webhook, which also lets a critical alert's progress reply in its
// thread. Either empty keeps the webhook.
func WithSlackBot(token, channel string) Option {
	return func(a *Factory) { a.botToken, a.botChannel = token, channel }
}

// WithThreads sets where critical alerts post and reply, in place of the Slack
// bot; tests only.
func WithThreads(threads alerting.Threads) Option {
	return func(a *Factory) { a.threads = threads }
}

// StepUp refuses a session whose person didn't sign in just now.
type StepUp = fconnect.StepUp

// DefaultHeartbeatHold is how long a Heartbeat is held open before it is
// answered.
const DefaultHeartbeatHold = fconnect.DefaultHeartbeatHold

// WithHeartbeatHold sets how long a Heartbeat is held open; tests shorten it.
func WithHeartbeatHold(d time.Duration) Option {
	return func(a *Factory) { a.heartbeatHold = d }
}

const (
	amountOfWorkers = 1
	jobQueueSize    = 10
)

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	opts ...Option,
) *Factory {
	a := &Factory{
		Base:          app.NewBase(ctx, authService, logger, cfg),
		services:      nil,
		db:            db,
		jobQueue:      jobqueue.NewJobQueue(ctx, logger, amountOfWorkers, jobQueueSize, db),
		stepUp:        nil,
		heartbeatHold: DefaultHeartbeatHold,
		jobAccounts:   nil,
		jobTokens:     nil,
		github:        nil,
		sentry:        nil,
		notifier:      nil,
		slackURL:      "",
		webURL:        "",
		webhookSecret: "",
		alertSecret:   "",
		sentrySecret:  "",
		botToken:      "",
		botChannel:    "",
		threads:       nil,
		digests:       nil,
		reporterMail:  services.ReporterMail{Email: nil, Send: nil, WebURL: ""},
	}
	for _, opt := range opts {
		opt(a)
	}
	bot := slack.NewBot(a.botToken, a.botChannel, logger)
	if bot != nil && a.notifier == nil {
		a.notifier = bot
	}
	a.reporterMail.WebURL = cfg.WebURL
	a.connectSlack(logger)
	stores := newStores(factorydb.New(db))
	stores.Tasks = services.NotifyReporters(stores.Tasks, a.reporterMail)
	a.services = services.New(
		stores, adaptTokens(a.jobTokens), adaptAccounts(a.jobAccounts),
		adaptGitHub(a.github), a.notifier, a.webURL, cfg.Release,
	)
	a.services.Jobs.SetImageDigestSource(a.digests)
	a.services.Jobs.SetSetupReporter(reportSetupFailure)
	switch {
	case a.threads != nil:
		a.services.Alerting.SetThreads(a.threads)
	case bot != nil:
		a.services.Alerting.SetThreads(bot)
	}
	return a
}

// connectSlack turns a webhook address into the notifier, unless a test set one.
func (a *Factory) connectSlack(logger *slog.Logger) {
	if a.notifier != nil || a.slackURL == "" {
		return
	}
	sender := slack.New(a.slackURL, logger)
	if sender == nil {
		logger.Warn("FACTORY_SLACK_WEBHOOK_URL is not an https address; not posting")
		return
	}
	a.notifier = sender
}

func (a *Factory) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Factory) GetName() string {
	return "factory"
}

func (a *Factory) GetDisplayName() string {
	return "Factory"
}

func (a *Factory) Start() error {
	noop := func(_ string, _ bool, _ *time.Time) {}
	return errors.Join(
		a.jobQueue.AddJob(a.pruneJob(), noop),
		a.jobQueue.AddJob(a.pollJob(), noop),
		a.jobQueue.AddJob(a.checkRunnerJob(), noop),
		a.jobQueue.AddJob(a.signalsJob(), noop),
		a.jobQueue.AddJob(a.routinesJob(), noop),
		a.jobQueue.AddJob(a.resumeParkedJob(), noop),
		a.jobQueue.AddJob(a.reconcileBoardJob(), noop),
	)
}

func (a *Factory) resumeParkedJob() threading.Job {
	resume := jobs.NewResumeParkedJob(a.services.Jobs)
	return observability.NewTrackedJob(resume, a.db)
}

// ResumeParkedNow resumes parked tasks once, outside the schedule.
func (a *Factory) ResumeParkedNow(ctx context.Context) error {
	return a.resumeParkedJob().Run(ctx, a.Logger)
}

func (a *Factory) reconcileBoardJob() threading.Job {
	reconcile := jobs.NewReconcileBoardJob(a.services.Jobs)
	return observability.NewTrackedJob(reconcile, a.db)
}

// ReconcileBoardNow reconciles the board once, outside the schedule.
func (a *Factory) ReconcileBoardNow(ctx context.Context) error {
	return a.reconcileBoardJob().Run(ctx, a.Logger)
}

func (a *Factory) pollJob() threading.Job {
	poll := jobs.NewPollPullRequestsJob(a.services.Jobs)
	return observability.NewTrackedJob(poll, a.db)
}

func (a *Factory) checkRunnerJob() threading.Job {
	check := jobs.NewCheckRunnerJob(a.services.Jobs)
	return observability.NewTrackedJob(check, a.db)
}

func (a *Factory) routinesJob() threading.Job {
	enqueue := jobs.NewEnqueueRoutinesJob(a.services.Routines)
	return observability.NewTrackedJob(enqueue, a.db)
}

// EnqueueRoutinesNow queues the routines that are due once, outside the schedule.
func (a *Factory) EnqueueRoutinesNow(ctx context.Context) error {
	return a.routinesJob().Run(ctx, a.Logger)
}

func (a *Factory) signalsJob() threading.Job {
	collect := jobs.NewCollectSignalsJob(a.services.Jobs)
	return observability.NewTrackedJob(collect, a.db)
}

// CollectSignalsNow refreshes the failure gauges once, outside the schedule.
func (a *Factory) CollectSignalsNow(ctx context.Context) error {
	return a.signalsJob().Run(ctx, a.Logger)
}

// CheckRunnerNowlooks for a job waiting on an offline runner once, outside the
// schedule.
func (a *Factory) CheckRunnerNow(ctx context.Context) error {
	return a.checkRunnerJob().Run(ctx, a.Logger)
}

// PollPullRequestsNow reads every open pull request once, outside the schedule.
func (a *Factory) PollPullRequestsNow(ctx context.Context) error {
	return a.pollJob().Run(ctx, a.Logger)
}

func (a *Factory) pruneJob() threading.Job {
	prune := jobs.NewPruneJobEventsJob(a.services.Log)
	return observability.NewTrackedJob(prune, a.db)
}

// PruneEventsNow runs the job-log retention job once, outside its schedule.
func (a *Factory) PruneEventsNow(ctx context.Context) error {
	return a.pruneJob().Run(ctx, a.Logger)
}

// Shutdown drains background tasks, then the job queue.
func (a *Factory) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

// GitHub is everything the factory asks of the GitHub App.
type GitHub = githubapp.API

func newStores(r *factorydb.Repositories) services.Stores {
	return services.Stores{
		Tasks: r.Tasks, Repos: r.Repos, Runners: r.Runners, Jobs: r.Jobs,
		Events: r.Events, Settings: r.Settings, Linked: r.Linked, Lingering: r.Lingering,
		Routines: r.Routines, CI: r.CI,
	}
}

// adaptGitHub is nil for no client, which turns pushing off.
func adaptGitHub(gh GitHub) services.GitHub {
	if gh == nil {
		return nil
	}
	return githubapp.NewPort(gh)
}

// NewRepoSignals reads the repos table through db.
func NewRepoSignals(db postgres.DB) *RepoSignals {
	return &RepoSignals{repos: services.NewRepoService(factorydb.New(db).Repos)}
}
