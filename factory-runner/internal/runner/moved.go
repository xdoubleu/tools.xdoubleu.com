package runner

import (
	"context"
	"time"

	wk "tools.xdoubleu.com/wardkeep/runner"
)

// The job transport, validation and host checks live in wardkeep/runner; these
// names keep this package's code and tests reading as before.
type (
	ClaimedJob = wk.ClaimedJob
	JobAPI     = wk.JobAPI
	EventLine  = wk.EventLine
	JobEnd     = wk.JobEnd
	PhaseTimes = wk.PhaseTimes
	Job        = wk.Job
	Git        = wk.Git
	Reviewed   = wk.Reviewed

	PullRef      = wk.PullRef
	PullStatus   = wk.PullStatus
	CheckFailure = wk.CheckFailure
	CommitStatus = wk.CommitStatus

	Sandbox         = wk.Sandbox
	SandboxSession  = wk.SandboxSession
	SandboxSpec     = wk.SandboxSpec
	ProxyListener   = wk.ProxyListener
	Execer          = wk.Execer
	MCPServer       = wk.MCPServer
	CredentialRoute = wk.CredentialRoute
	Harness         = wk.Harness

	MCPTokenSource = wk.MCPTokenSource
	JobRunner      = wk.JobRunner
	PullRequest    = wk.PullRequest
	BranchRef      = wk.BranchRef
	NixRemounter   = wk.NixRemounter
	PausedChat     = wk.PausedChat
	ChatLeft       = wk.ChatLeft
	ChatSpec       = wk.ChatSpec
	SessionAPI     = wk.SessionAPI
	Error          = wk.Error
	clock          = wk.Clock

	ChatFrame   = wk.ChatFrame
	ChatEvent   = wk.ChatEvent
	ChatUpdate  = wk.ChatUpdate
	ChatConn    = wk.ChatConn
	ChatAPI     = wk.ChatAPI
	StoppedChat = wk.StoppedChat
	DialError   = wk.DialError
)

// The runner's Activity implements what a job run needs of one.
var _ wk.Activity = (*Activity)(nil)

const (
	BranchPrefix = wk.BranchPrefix

	ModeClaude      = wk.ModeClaude
	ModeOpenCode    = wk.ModeOpenCode
	ModeOff         = wk.ModeOff
	PentestRoutine  = wk.PentestRoutine
	CheckInEvery    = wk.CheckInEvery
	PublishRetry    = wk.PublishRetry
	EventsEvery     = wk.EventsEvery
	OnLimitWait     = wk.OnLimitWait
	OnLimitFallback = wk.OnLimitFallback
	OnLimitRoutines = wk.OnLimitRoutines

	PullOpen   = wk.PullOpen
	PullMerged = wk.PullMerged
	PullClosed = wk.PullClosed
	CIPending  = wk.CIPending
	CISuccess  = wk.CISuccess
	CIFailure  = wk.CIFailure

	StatusPending = wk.StatusPending
	StatusSuccess = wk.StatusSuccess
	StatusFailure = wk.StatusFailure

	HarnessClaudeCode = wk.HarnessClaudeCode
	HarnessOpenCode   = wk.HarnessOpenCode
	MCPServersEnv     = wk.MCPServersEnv
	CredentialsEnv    = wk.CredentialsEnv
	DefaultBotEmail   = wk.DefaultBotEmail

	minLoop       = wk.MinLoop
	maxBackoff    = wk.MaxBackoff
	backoffFactor = wk.BackoffFactor

	frameStopped      = wk.FrameStopped
	frameMessage      = wk.FrameMessage
	frameAnswer       = wk.FrameAnswer
	frameState        = wk.FrameState
	frameSwitch       = wk.FrameSwitch
	frameRepoAttached = wk.FrameRepoAttached
	frameHandOff      = wk.FrameHandOff
)

var (
	ErrRefused   = wk.ErrRefused
	ErrHostCheck = wk.ErrHostCheck
	ErrRevoked   = wk.ErrRevoked
	errChecks    = wk.ErrChecks
)

// Validate refuses a job outside the runner's allowlist.
func Validate(job Job, allowed []string) error { return wk.Validate(job, allowed) }

// ValidRepo reports whether s is a plain owner/name.
func ValidRepo(s string) bool { return wk.ValidRepo(s) }

// GitHubURL is the usual remote.
func GitHubURL(owner, name string) string { return wk.GitHubURL(owner, name) }

func findLine(text, prefix string) (string, bool) { return wk.FindLine(text, prefix) }

func waitingOn(text string) []string { return wk.WaitingOn(text) }

func checksFailure(outcome string) error { return wk.ChecksFailure(outcome) }

func routinePrompt(name string) (string, bool) { return wk.RoutinePrompt(name) }

func checkRoutine(job *ClaimedJob) error { return wk.CheckRoutine(job) }

func pullNumber(prURL string) (int, bool) { return wk.PullNumber(prURL) }

func validModel(model string) bool { return wk.ValidModel(model) }

func sleepCtx(ctx context.Context, d time.Duration) { wk.SleepCtx(ctx, d) }

// Unauthenticated reports a rejected device token: the runner was revoked.
func Unauthenticated(err error) bool { return wk.Unauthenticated(err) }

// ChatGone reports that the server will not take the runner on this chat's socket
// again.
func ChatGone(err error) bool { return wk.ChatGone(err) }

// PentestEnv maps each pentest secret to the env var the routine's job reads it from.
func PentestEnv() map[string]string { return wk.PentestEnv() }

// The job runner's host-facing constructors.
//
//nolint:gochecknoglobals // aliases of wardkeep's functions
var (
	PushUnavailable   = wk.PushUnavailable
	NewGitHubClient   = wk.NewGitHubClient
	NixStorePreflight = wk.NixStorePreflight
	FreeBytes         = wk.FreeBytes
	NewSessionAPI     = wk.NewSessionAPI
)
