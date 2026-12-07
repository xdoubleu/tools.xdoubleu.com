package runner

import (
	"context"

	"tools.xdoubleu.com/wardcase/session"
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

	JobRunner      = wk.JobRunner
	Error          = wk.Error
	PullRequest    = wk.PullRequest
	ChatSession    = wk.ChatSession
	PausedChat     = wk.PausedChat
	ChatLeft       = wk.ChatLeft
	ChatSpec       = wk.ChatSpec
	NixRemounter   = wk.NixRemounter
	CommitStatus   = wk.CommitStatus
	PullRef        = wk.PullRef
	PullStatus     = wk.PullStatus
	MCPTokenSource = wk.MCPTokenSource
	ChatFrame      = wk.ChatFrame
	ChatEvent      = wk.ChatEvent
	ChatUpdate     = wk.ChatUpdate
	ChatConn       = wk.ChatConn
	DialError      = wk.DialError
	ChatAPI        = wk.ChatAPI
	StoppedChat    = wk.StoppedChat
)

const (
	ModeClaude     = wk.ModeClaude
	ModeOpenCode   = wk.ModeOpenCode
	ModeOff        = wk.ModeOff
	PentestRoutine = wk.PentestRoutine
	CheckInEvery   = wk.CheckInEvery
	PublishRetry   = wk.PublishRetry
	EventsEvery    = wk.EventsEvery
	PullMerged     = wk.PullMerged
)

func Unauthenticated(err error) bool { return wk.Unauthenticated(err) }

func PushUnavailable(err error) bool { return wk.PushUnavailable(err) }

func NewGitHubClient() *wk.GitHubClient { return wk.NewGitHubClient() }

func NixStorePreflight(dir string) func(context.Context) error {
	return wk.NixStorePreflight(dir)
}

func FreeBytes(dir string) (uint64, error) { return wk.FreeBytes(dir) }

func NewSessionAPI(opts session.Options) wk.SessionAPI { return wk.NewSessionAPI(opts) }

const BranchPrefix = wk.BranchPrefix

var (
	ErrRefused   = wk.ErrRefused
	ErrHostCheck = wk.ErrHostCheck
)

// Validate refuses a job outside the runner's allowlist.
func Validate(job Job, allowed []string) error { return wk.Validate(job, allowed) }

// ValidRepo reports whether s is a plain owner/name.
func ValidRepo(s string) bool { return wk.ValidRepo(s) }

// GitHubURL is the usual remote.
func GitHubURL(owner, name string) string { return wk.GitHubURL(owner, name) }
