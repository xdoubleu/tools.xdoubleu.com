package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// DefaultNoCIGrace is how long a pull request head may show no checks before
	// the repo counts as having no CI.
	DefaultNoCIGrace = 5 * time.Minute

	// maxAttempts bounds the agent runs of one job, whatever else happens.
	maxAttempts = 20
	// maxTransientRuns bounds the runs of one attempt that failed reaching the
	// provider.
	maxTransientRuns = 4
	// transientWait is the first pause before running such an attempt again; it
	// doubles.
	transientWait = 15 * time.Second
	// defaultLimitWait is how long a usage limit with no reset time is waited out.
	defaultLimitWait = time.Hour
	// vmFaultWait is how long claims pause after a VM would not start.
	vmFaultWait  = 10 * time.Minute
	maxLimitWait = 7 * 24 * time.Hour
	// tokenLife is how long a push token is reused for reading the pull request.
	tokenLife   = 20 * time.Minute
	noteTimeout = 15 * time.Second
	// retroMinutes bounds the closing retro, in runner minutes.
	retroMinutes = 5
	maxWhy       = 300
)

// jobLoop is one job's whole run in one VM: agent attempts (the first on the
// job's prompt, then resumed with what failed), the host's checks and the push
// after each, and a park once the pull request is open. The board follows the
// pull request from there and requeues a job for one that lingers. It holds no
// state shared with another job, so several can run side by side.
type jobLoop struct {
	// gateEnv is the environment fault a gate met, "" for none.
	gateEnv string
	// sandboxFixed is set once the outcome's Sandbox-fix branch was handled.
	sandboxFixed bool
	// sandboxOpened is set once the sandbox fix has its own pull request.
	sandboxOpened bool
	// startRef is the job branch's commit as the current attempt began.
	startRef string
	r        *JobRunner
	job      *ClaimedJob
	dirs     jobDirs
	// since is where host checks start on an existing branch.
	since   string
	launch  launch
	secrets []string
	// ctx ends when the board stops the job; parent also ends when the runner
	// shuts down.
	ctx     context.Context //nolint:containedctx // the loop's own lifetime
	parent  context.Context //nolint:containedctx // the loop's own lifetime
	tap     *sessionTap
	events  *eventTap
	stopped *atomic.Bool
	// nudges carries the follow-ups the server queued for the running job.
	nudges  <-chan string
	session SandboxSession
	// resume is the harness session the next run continues, "" for a new one; only
	// runs through the session API read it.
	resume string
	// limit bounds one attempt.
	limit   time.Duration
	token   string
	tokenAt time.Time
	times   PhaseTimes
	// localCIHead is the head `make ci` last ran on.
	localCIHead string
	// greenAt is when the settle read found CI passing.
	greenAt time.Time
	// began is when the job started; causes is why each retry was needed.
	began  time.Time
	causes []string
}

// loopSetup is what a job's loop is built from beyond the runner, the job and
// its contexts.
type loopSetup struct {
	dirs    jobDirs
	since   string
	launch  launch
	secrets []string
	tap     *sessionTap
	events  *eventTap
	stopped *atomic.Bool
	nudges  <-chan string
}

// newJobLoop builds a job's loop. Every jobLoop field is set here, one per line,
// so a new field adds a line only here.
func newJobLoop(
	r *JobRunner,
	job *ClaimedJob,
	ctx, parent context.Context, //nolint:revive // the job's and the runner's
	su loopSetup,
) *jobLoop {
	return &jobLoop{
		r:       r,
		job:     job,
		dirs:    su.dirs,
		since:   su.since,
		launch:  su.launch,
		secrets: su.secrets,
		ctx:     ctx,
		parent:  parent,
		tap:     su.tap,
		events:  su.events,
		stopped: su.stopped,
		nudges:  su.nudges,
		session: nil,
		resume:  job.ResumeSessionID,
		limit:   r.limitFor(job),
		token:   "",
		tokenAt: time.Time{},
		times: PhaseTimes{
			Agent: 0, Gates: 0, Publish: 0, CI: 0, Merge: 0, Retries: nil,
		},
		localCIHead:   "",
		greenAt:       time.Time{},
		began:         time.Time{},
		causes:        nil,
		gateEnv:       "",
		sandboxFixed:  false,
		sandboxOpened: false,
		startRef:      "",
	}
}

// step is how an attempt ended: the job's result when that is the end, or what
// to tell the agent next.
type step struct {
	done bool
	res  result
	// feedback is the next attempt's prompt, and why the short reason for the
	// board; sig and head identify the failure, for spotting no progress.
	feedback string
	why      string
	sig      string
	head     string
}

// over is a step that ends the job with res.
func over(res result) step {
	return step{
		done: true, res: res, feedback: "", why: "", sig: "", head: "",
	}
}

// again is a step that asks the agent for another attempt.
func again(res result, why, sig, head, feedback string) step {
	return step{
		done: false, res: res, feedback: feedback, why: why, sig: sig, head: head,
	}
}

func (l *jobLoop) now() time.Time {
	if l.r.Now != nil {
		return l.r.Now()
	}
	return time.Now()
}

func (l *jobLoop) sleep(d time.Duration) {
	if l.r.Sleep != nil {
		l.r.Sleep(l.ctx, d)
		return
	}
	SleepCtx(l.ctx, d)
}

func (l *jobLoop) vmStarted() {
	if l.r.Activity != nil {
		l.r.Activity.BeginVM()
	}
}

func (l *jobLoop) vmEnded() {
	if l.r.Activity != nil {
		l.r.Activity.EndVM()
	}
}

// repoURL is the job's repo as the host fetches it; a sandbox without host mounts
// clones it itself.
func (l *jobLoop) repoURL() string {
	if l.r.Git == nil || l.r.Git.RemoteURL == nil {
		return ""
	}
	return l.r.Git.RemoteURL(l.job.RepoOwner, l.job.RepoName)
}

// repoEnv is the job's environment with the repo a sandbox without host mounts
// clones for itself.
func (l *jobLoop) repoEnv() map[string]string {
	env := maps.Clone(l.launch.env)
	if env == nil {
		env = map[string]string{}
	}
	env[EnvRepoURL], env[EnvBranch] = l.repoURL(), l.job.Branch
	env[EnvBase] = l.job.DefaultBranch
	return env
}

// open starts the job's VM; a failure is the job's result.
func (l *jobLoop) open() *result {
	spec := SandboxSpec{
		CloneDir: l.dirs.clone, OutcomeDir: l.dirs.outcome, SessionDir: l.dirs.session,
		Env: l.repoEnv(), Command: nil,
		Proxy: l.launch.proxy, Stdin: "", Log: nil, Mounts: nil, SkipInstall: false,
	}
	session, err := openSession(l.ctx, l.r.Sandbox, spec)
	if setupLog := failedSetupLog(err); setupLog != "" &&
		environmentFailure(setupLog, false) == "" {
		// The repo's own setup failed (a flake that does not build): the task's
		// failure, not the runner's.
		res := failed("The sandbox setup failed before the agent started:\n\n" +
			setupLog)
		res.session = l.tap.Session()
		return &res
	}
	if err != nil {
		// The VM or its image is the runner's fault, so every job would meet it:
		// hold claims and hand the job back, as for a usage limit, instead of
		// failing it and its task.
		until := l.now().Add(vmFaultWait)
		reason := "The runner could not start a VM: " + err.Error()
		l.r.holdFault(short(reason), until)
		res := failed(envFaultLine("the runner could not start a VM") + "\n\n" +
			reason + "\n\nThe runner is paused and will retry.")
		res.session = l.tap.Session()
		res.limited, res.resetsAt = true, until
		return &res
	}
	l.r.clearFault()
	l.session = session
	return nil
}

// failedSetupLog is the output of a failed sandbox setup script behind err, ""
// when err is not one.
func failedSetupLog(err error) string {
	var setup interface{ SetupLog() string }
	if errors.As(err, &setup) {
		return setup.SetupLog()
	}
	return ""
}

// run is the job from its first prompt to its end; its phase times go to the
// board's log last once a pull request was opened.
func (l *jobLoop) run() result {
	start := l.now()
	l.began = start
	res := l.loop()
	res.total = l.now().Sub(start)
	times := l.times
	res.times = &times
	if res.prURL != "" {
		l.events.note(l.times.Summary(res.total))
	}
	return res
}

func (l *jobLoop) loop() result {
	if res := l.open(); res != nil {
		return *res
	}
	l.vmStarted()
	defer l.vmEnded()
	defer l.session.Close()
	l.warnLowDisk()
	res := l.attempts()
	l.retro(res)
	return res
}

func (l *jobLoop) attempts() result {
	command := l.launch.command
	prompt := fmt.Sprintf(preamble, l.job.Branch) + "\n\n"
	if (l.since != "" || l.dirs.taken) && l.job.ResumeSessionID == "" {
		prompt += fmt.Sprintf(continuePrompt, l.job.DefaultBranch) + "\n\n"
	}
	if l.dirs.note != "" {
		prompt += l.dirs.note + "\n\n"
		l.note(l.dirs.note)
	}
	// The clone was cut when the job was claimed and the sandbox cannot fetch, so
	// bring the base in before the agent runs: a change main landed while the VM
	// started then fails in the agent's own gates, not only in the runner's
	// post-merge gate. syncBase aborts a conflicting merge and says how to resolve
	// it.
	if _, c := l.syncBase(); c != "" {
		prompt += c + "\n\n"
	}
	prompt += l.job.Prompt
	var last *step
	for attempt := 1; ; attempt++ {
		s := l.attempt(command, prompt)
		if s.done {
			return s.res
		}
		if attempt >= maxAttempts {
			return l.stop(s, fmt.Sprintf("Stopped after %d attempts.", attempt))
		}
		if last != nil && last.sig == s.sig && last.head == s.head {
			return l.stop(s, "Stopped: no progress. The same failure came back with "+
				"no new commit ("+s.why+").")
		}
		last = &s
		sid := l.tap.Session()
		if sid == "" {
			return l.stop(s, "Stopped: the agent has no session to resume.")
		}
		l.causes = append(l.causes, redact(short(s.why), l.events.redactions))
		l.times.Retry(s.res.cause)
		l.note(fmt.Sprintf("Attempt %d: %s, retrying", attempt+1, s.why))
		command, prompt = l.r.harnessFor(l.job).Resume(sid), s.feedback
		l.resume = sid
	}
}

// runRoutine is a routine's job: one agent run on the runner's own prompt for it,
// with nothing to check, push or watch. It succeeds when the agent wrote an
// outcome and named no blocker.
func (l *jobLoop) runRoutine(prompt string) result {
	if res := l.open(); res != nil {
		return *res
	}
	l.vmStarted()
	defer l.vmEnded()
	defer l.session.Close()

	text, end := l.agent(l.launch.command, prompt, false)
	if end != nil {
		return end.res
	}
	res := l.baseResult()
	res.outcome = text
	if b, ok := BlockedLine(text); ok &&
		!leaks(b, l.secrets) {
		res.blocked = b
		return res
	}
	res.succeeded = true
	return res
}

// stop ends the job on a failed attempt, with the reason ahead of the agent's text.
func (l *jobLoop) stop(s step, reason string) result {
	res := s.res
	// An open pull request that cannot go on is not a success, whatever the
	// agent's work was; without one, the host's verdict on the work stands.
	res.succeeded = res.succeeded && res.prURL == ""
	res.outcome = strings.TrimSpace(reason + "\n\n" + res.outcome)
	return res
}

// ended says why the job must stop now, or "" while it may go on.
func (l *jobLoop) ended() string {
	switch {
	case l.stopped.Load():
		return "Stopped: the server no longer counts this job as running."
	case l.parent.Err() != nil:
		return "The runner shut down while the job ran."
	}
	return ""
}

// endsWithoutCommit reports whether the outcome ends the job with nothing to
// publish: Already-fixed:, or Needs-owner: for host config.
func endsWithoutCommit(text string) bool {
	_, fixed := FindLine(text, "Already-fixed:")
	_, owner := FindLine(text, "Needs-owner:")
	return fixed || owner
}

// attempt runs the agent once, then checks and publishes what it left, and, once
// the pull request is open, parks.
func (l *jobLoop) attempt(command []string, prompt string) step {
	began := l.now()
	text, end := l.agent(command, prompt, true)
	l.times.Agent += l.now().Sub(began)
	if end != nil {
		return *end
	}
	res := l.baseResult()
	if b, ok := BlockedLine(text); ok &&
		!leaks(b, l.secrets) {
		res.blocked = b
	}
	res.WaitingOn = WaitingOn(text)
	// A reported problem that no longer reproduces leaves nothing to commit,
	// check or publish; the server moves the task to Done from the outcome line.
	// A "Needs-owner:" outcome is the same: host config only the owner can fix,
	// so the task goes to Needs you with the steps and no commit.
	if endsWithoutCommit(text) && res.blocked == "" && len(res.WaitingOn) == 0 {
		res.succeeded = true
		res.outcome = text
		return over(res)
	}
	if res.blocked == "" && len(res.WaitingOn) == 0 {
		fb, why := l.runGates()
		if l.gateEnv != "" {
			// The VM failed under the gate, not the work: hand the job back.
			return *l.environmentEnd(l.gateEnv, res)
		}
		if fb != "" {
			ref, _ := os.ReadFile(filepath.Join(l.dirs.clone, ".git", "refs", "heads",
				l.job.Branch))
			return again(res, "gate failed: "+why, "gate:"+why,
				strings.TrimSpace(string(ref)), fb)
		}
	}
	began = l.now()
	res = l.r.publishable(l.parent, l.job, l.dirs.clone, l.since, text, res, l.secrets)
	res, retry := l.sandboxFix(text, res)
	if retry != nil {
		return *retry
	}
	l.times.Publish += l.now().Sub(began)
	if merged := l.alreadyMerged(res); merged != "" {
		res.succeeded, res.retry, res.failure, res.cause = true, false, "", ""
		res.prURL, res.outcome = merged, text
		l.note("The pull request " + merged + " merged while the job ran; " +
			"nothing is left to publish.")
		return over(res)
	}
	if res.head == "" {
		// Only an identity for spotting no progress, so the agent's own ref file
		// will do where the host never got to review the branch.
		ref, _ := os.ReadFile(filepath.Join(l.dirs.clone, ".git", "refs", "heads",
			l.job.Branch))
		res.head = strings.TrimSpace(string(ref))
	}
	// An open pull request is settled even when blocked: an immediate failure
	// goes back to the agent, the rest is left to the board.
	if res.prURL != "" {
		l.localCI(res)
	}
	switch {
	case res.prURL != "":
		began = l.now()
		l.greenAt = time.Time{}
		st := l.park(res, text)
		l.times.AddWatch(began, l.greenAt, l.now())
		return st
	case res.blocked != "" || len(res.WaitingOn) > 0:
		return over(res)
	case res.retry:
		return again(res, "not published: "+short(res.failure),
			"publish:"+res.failure, res.head,
			"Your last attempt produced no pull request: "+res.failure+
				"\n\nFix that, run the gates again, commit, and write the outcome "+
				"again (the first line the pull request title, the last the Checks: "+
				"line). Your work continues until its pull request merges.")
	}
	return over(res)
}

// alreadyMerged is the address of the merged pull request of a branch whose
// commits add nothing to the base, or "": the work landed while the job ran, and
// another attempt would find the same empty diff.
func (l *jobLoop) alreadyMerged(res result) string {
	if !res.retry || res.cause != causeGate || l.r.GitHub == nil ||
		res.failure != NoChangeWhy {
		return ""
	}
	token, err := l.githubToken()
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(l.ctx, publishTimeout)
	defer cancel()
	url, err := l.r.GitHub.MergedPullRequest(ctx, token, BranchRef{
		Owner: l.job.RepoOwner, Repo: l.job.RepoName, Branch: l.job.Branch})
	if err != nil {
		l.r.Log.Warn("could not look for a merged pull request", "job", l.job.ID,
			"error", scrub(err.Error(), l.token))
		return ""
	}
	return url
}

// sandboxFix publishes the outcome's Sandbox-fix branch once. A fix that is the
// job's only work ends it, or, when refused, goes back to the agent as a step.
func (l *jobLoop) sandboxFix(text string, res result) (result, *step) {
	noWork := res.retry && res.failure == NoCommitsWhy
	if _, ok := FindLine(text, "Sandbox-fix:"); ok && l.r.GitHub != nil &&
		!l.sandboxFixed {
		n, refused := l.r.publishSandboxFix(l.parent, l.job, l.dirs.clone, text, l.secrets)
		if n != "" {
			l.note(n)
		}
		l.sandboxFixed = refused == ""
		l.sandboxOpened = strings.HasPrefix(n, "Sandbox fix opened")
		if refused != "" && noWork {
			fixBranch, _ := FindLine(text, "Sandbox-fix:")
			var ref []byte
			if sandboxBranchPattern.MatchString(fixBranch) {
				ref, _ = os.ReadFile(filepath.Join(l.dirs.clone, ".git", "refs", "heads",
					filepath.FromSlash(fixBranch)))
			}
			st := again(res, "sandbox fix refused: "+short(refused),
				"sandbox:"+refused, strings.TrimSpace(string(ref)),
				sandboxRefusedFeedback(refused))
			return res, &st
		}
	}
	if l.sandboxOpened && noWork {
		// The flake fix is the job's output; the job branch has none.
		res.succeeded, res.retry, res.failure, res.cause = true, false, "", ""
		res.outcome = text
	}
	return res, nil
}

func (l *jobLoop) baseResult() result {
	res := failed("")
	res.session = l.tap.Session()
	return res
}

const noOutcomeNudge = "You finished without writing the outcome file. Write it now " +
	"to the path in $FACTORY_OUTCOME_PATH (first line the pull request title, " +
	"last line the Checks: line), then stop. Do not redo the work."

// deliverNudges hands each follow-up the server queued during the run to the
// harness session as a further turn, once the current turn is over. It stops at
// the first turn that fails or times out, and returns the last turn's result.
func (l *jobLoop) deliverNudges(
	exit int, timedOut bool, runErr error,
) (int, bool, error) {
	for runErr == nil && exit == 0 && !timedOut && l.ended() == "" {
		sid := l.tap.Session()
		if sid == "" {
			break
		}
		var nudge string
		select {
		case nudge = <-l.nudges:
		default:
			return exit, timedOut, runErr
		}
		l.note("The server sent a follow-up, resuming the agent with it")
		nudgeCtx, stop := context.WithTimeout(l.ctx, l.limit)
		l.resume = sid
		exit, runErr = l.exec(nudgeCtx, l.r.harnessFor(l.job).Resume(sid),
			nudge, io.MultiWriter(l.tap, l.events))
		timedOut = errors.Is(nudgeCtx.Err(), context.DeadlineExceeded) &&
			l.ctx.Err() == nil
		stop()
	}
	return exit, timedOut, runErr
}

// agent runs the agent once. It returns the outcome the agent wrote, or the step
// that ends or pauses the job when there is none worth publishing. acceptNonZero
// lets a job keep the outcome of a non-zero exit; a routine, which publishes
// nothing, does not.
func (l *jobLoop) agent(
	command []string, prompt string, acceptNonZero bool,
) (string, *step) {
	attemptCtx, cancel := context.WithTimeout(l.ctx, l.limit)
	defer cancel()
	l.tap.resetLimit()
	outPath := filepath.Join(l.dirs.outcome, outcomeFile)
	// An earlier attempt's outcome must not pass for this one's.
	_ = os.Remove(outPath)
	exit, timedOut, runErr := l.runAgent(attemptCtx, command, prompt)
	cancel()
	exit, timedOut, runErr = l.deliverNudges(exit, timedOut, runErr)
	// A clean exit with no outcome is usually an agent that forgot the last step:
	// ask once, in the same session, before failing the attempt.
	if sid := l.tap.Session(); runErr == nil && exit == 0 && !timedOut &&
		sid != "" && l.ended() == "" && readOutcome(outPath) == "" {
		l.note("The agent wrote no outcome file, asking once more")
		nudgeCtx, stop := context.WithTimeout(l.ctx, l.limit)
		l.resume = sid
		exit, runErr = l.exec(nudgeCtx, l.r.harnessFor(l.job).Resume(sid),
			noOutcomeNudge, io.MultiWriter(l.tap, l.events))
		timedOut = errors.Is(nudgeCtx.Err(), context.DeadlineExceeded) &&
			l.ctx.Err() == nil
		stop()
	}
	// What the agent said last is what you most want to read.
	l.r.flush(l.parent, l.job.ID, l.events)

	text := readOutcome(outPath)
	limited, resetsAt := l.tap.Limit()
	res := l.baseResult()
	if b, ok := BlockedLine(text); ok &&
		!leaks(b, l.secrets) {
		res.blocked = b
	}
	var reason string
	switch env := l.envFailure(text, limited, timedOut, exit, runErr); {
	case l.ended() != "":
		reason = l.ended()
	case timedOut:
		reason = l.timeoutReason()
	case env != "":
		return "", l.environmentEnd(env, res)
	case runErr != nil:
		reason = "The sandbox could not run the job: " + runErr.Error()
		res.blocked = noOutcomeBlock(text, reason, l.secrets, res.blocked)
	case limited && (exit != 0 || text == ""):
		// A rejection the agent worked past, to a finished outcome, is not a stop.
		reason = limitReason(resetsAt)
		res.limited, res.resetsAt = true, resetsAt
		// The limit is the account's: no other job claims until it lifts.
		l.r.holdClaims(l.limitEnd(resetsAt))
		res.outcome = strings.TrimSpace(reason + "\n\n" + text)
		// The job ends and the server requeues the task: it continues in this
		// clone, on this session, once the limit lifts.
		end := over(res)
		return "", &end
	case exit != 0 && (text == "" || !acceptNonZero):
		reason = fmt.Sprintf("The agent exited with status %d.", exit)
		if tail := l.failureTail(); tail != "" {
			reason += "\n\nIts last output:\n" + tail
		}
	case text == "":
		reason = "The agent exited cleanly but wrote no outcome file."
		res.blocked = noOutcomeBlock(text, reason, l.secrets, res.blocked)
	default:
		return text, nil
	}
	res.outcome = strings.TrimSpace(reason + "\n\n" + text)
	end := over(res)
	return "", &end
}

// envFailure names the environment fault that ended an attempt before the agent
// worked (no outcome, no commit), "" when it did not. Once the harness started,
// only the setup script's signatures count: a test the agent ran can fail on I/O.
func (l *jobLoop) envFailure(
	text string, limited, timedOut bool, exit int, runErr error,
) string {
	if text != "" || limited || timedOut || l.branchRef() != l.startRef ||
		l.ended() != "" ||
		(runErr == nil && exit == 0) {
		return ""
	}
	seen := l.failureTail()
	if runErr != nil {
		seen += "\n" + runErr.Error()
	}
	return environmentFailure(seen, l.tap.Session() != "")
}

// branchRef is the job branch's commit in the clone, "" when it has none; a
// change across an attempt is the agent's work.
func (l *jobLoop) branchRef() string {
	ref, _ := os.ReadFile(filepath.Join(l.dirs.clone, ".git", "refs", "heads",
		filepath.FromSlash(l.job.Branch)))
	return strings.TrimSpace(string(ref))
}

// runAgent runs the harness, repeating the same run when the only thing that
// failed was reaching its provider. A run that lost its route throws away a live
// session and the work it was carrying (a conflict or a CI fix), so it is worth
// a few seconds before the attempt counts as failed.
func (l *jobLoop) runAgent(
	ctx context.Context, command []string, prompt string,
) (int, bool, error) {
	outPath := filepath.Join(l.dirs.outcome, outcomeFile)
	l.startRef = l.branchRef()
	for run := 1; ; run++ {
		l.tap.resetTransient()
		exit, runErr := l.exec(ctx, command, prompt,
			io.MultiWriter(l.tap, l.events))
		timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded) &&
			l.ctx.Err() == nil
		if run >= maxTransientRuns ||
			!l.transientFailure(exit, runErr, timedOut, outPath) {
			return exit, timedOut, runErr
		}
		l.note("The model API was unreachable; running the same attempt again")
		l.sleep(transientWait << (run - 1))
		if sid := l.tap.Session(); sid != "" {
			command = l.r.harnessFor(l.job).Resume(sid)
			l.resume = sid
		}
	}
}

// transientFailure says a run failed only because the harness could not reach its
// provider, so running the same attempt again is what to do about it.
func (l *jobLoop) transientFailure(
	exit int, runErr error, timedOut bool, outPath string,
) bool {
	limited, _ := l.tap.Limit()
	return runErr == nil && exit != 0 && !timedOut && !limited &&
		l.ended() == "" && l.tap.Transient() && readOutcome(outPath) == ""
}

// failureTail is the harness's last output for a block's report, minus any line
// that carries a secret; a report nobody can act on is a report nobody reads.
func (l *jobLoop) failureTail() string {
	lines := l.tap.Tail()
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if !leaks(line, l.secrets) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// limitEnd is when claims resume after a limit: the time the harness gave, within
// reason, or an hour from now when it gave none.
func (l *jobLoop) limitEnd(until time.Time) time.Time {
	now := l.now()
	if until.IsZero() {
		return now.Add(defaultLimitWait)
	}
	return minTime(maxTime(until, now), now.Add(maxLimitWait))
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// park ends the run once the pull request is open: the board follows it from
// here, so the VM and the runner's slot are released. It settles the pull
// request, handing back the one push that can still use the session — an
// immediate conflict or a red check — and parks on anything else.
func (l *jobLoop) park(res result, text string) step {
	number, ok := PullNumber(res.prURL)
	if !ok {
		return over(res)
	}
	ref := PullRef{Owner: l.job.RepoOwner, Repo: l.job.RepoName, Number: number}
	st, err := l.settle(ref)
	if why := l.ended(); why != "" {
		return l.finish(res, why, text)
	}
	if err != nil {
		l.r.Log.Warn("could not read the pull request", "job", l.job.ID,
			"error", scrub(err.Error(), l.token))
		return over(res)
	}
	if st.State == PullMerged {
		res.succeeded, res.outcome = true, text
		return over(res)
	}
	if st.State == PullClosed {
		return l.finish(res, "The pull request was closed without merging.", text)
	}
	if res.head != "" && st.HeadSHA != res.head {
		return over(res)
	}
	if st.Conflict {
		return l.conflict(&res, st, text)
	}
	if st.CI == CIFailure {
		return l.redCheck(res, st)
	}
	res.succeeded, res.outcome = true, text
	return over(res)
}

// settle reads the pull request, waiting out the no-CI grace while its open head
// shows no checks: a repo whose checks are still starting must not be taken for
// one without CI. The head is re-read after the grace, so a check that appeared
// in the meantime is seen.
func (l *jobLoop) settle(ref PullRef) (PullStatus, error) {
	grace := cmp.Or(l.r.NoCIGrace, DefaultNoCIGrace)
	deadline := l.now().Add(grace)
	for {
		st, err := l.status(ref)
		if err != nil {
			return PullStatus{}, err
		}
		if st.State != PullOpen || !st.NoChecks || !l.now().Before(deadline) {
			return st, nil
		}
		l.sleep(grace)
	}
}

// redCheck hands a red pull request back to the agent with what failed.
func (l *jobLoop) redCheck(res result, st PullStatus) step {
	names := make([]string, len(st.Failed))
	var detail strings.Builder
	for i, f := range st.Failed {
		names[i] = f.Name
		detail.WriteString("\n\n" + f.Name + ":\n" + f.Excerpt)
	}
	joined := strings.Join(names, ", ")
	res.cause = "ci"
	return again(res, "CI failed on "+short(joined), "ci:"+joined, st.HeadSHA,
		"The pull request "+res.prURL+" is open, but CI failed on "+joined+"."+
			detail.String()+"\n\nFix it, run those gates yourself where the sandbox "+
			"allows, commit on the current branch (the runner pushes it to the same "+
			"pull request), and write the outcome again. Your work continues until "+
			"the pull request merges.")
}

// conflict handles a pull request that conflicts with its base. A conflict only
// in committed generated stubs is merged, regenerated and pushed by the runner,
// so the job parks without waking the agent; anything else goes back to the
// agent with the base fetched into the clone. A failed fetch parks: the board
// requeues a job that merges the base.
func (l *jobLoop) conflict(res *result, st PullStatus, text string) step {
	base := l.job.DefaultBranch
	pushed, advice, env := l.resolveConflict(res, base)
	if env != nil {
		return *env
	}
	if pushed {
		res.succeeded, res.outcome = true, text
		return over(*res)
	}
	if advice == "" {
		advice = mergeByHand(base)
	}
	res.cause = "conflict"
	return again(*res, "the pull request conflicts with "+base,
		"conflict:"+st.HeadSHA, st.HeadSHA, "The pull request "+res.prURL+
			" conflicts with "+base+". Run `git fetch origin` first. "+advice+
			" Your work continues until the pull request merges.")
}

// resolveConflict merges the base, runs the gates and, when the merge was made,
// pushes it. pushed says the conflict was cleared; env, when set, is the
// environment fault that ended the job; else advice is what to tell the agent.
func (l *jobLoop) resolveConflict(res *result, base string) (bool, string, *step) {
	merged, advice := l.syncBase()
	if !merged {
		return false, advice, nil
	}
	fb, _ := l.runGates()
	if l.gateEnv != "" {
		return false, "", l.environmentEnd(l.gateEnv, *res)
	}
	if fb != "" {
		return false, fb, nil
	}
	if head := l.pushMerged(); head != "" {
		res.head = head
		l.note("Merged " + base + " and regenerated the generated stubs; " +
			"the pull request is up to date and CI runs again.")
		return true, "", nil
	}
	return false, "The merge with origin/" + base + " was made and its generated " +
		"stubs regenerated, but pushing it failed. Push the current branch.", nil
}

// pushMerged pushes a merge commit the runner made resolving a conflict, so the
// open pull request picks it up (its address and title stay). It returns the
// pushed head, or "" when it could not push.
func (l *jobLoop) pushMerged() string {
	reviewed, err := l.r.Git.Inspect(l.parent, l.job.RepoOwner, l.job.RepoName,
		l.job.DefaultBranch, l.job.Branch, l.job.ID, l.dirs.clone, l.since, l.secrets)
	if err != nil {
		l.r.Log.Warn("could not review the merged branch", "job", l.job.ID,
			"error", scrub(err.Error(), l.token))
		return ""
	}
	defer reviewed.Close()
	if _, why, _ := l.r.publish(l.parent, l.job, reviewed, ""); why != "" {
		l.r.Log.Warn("could not push the merge", "job", l.job.ID)
		return ""
	}
	return reviewed.Head(l.parent)
}

// timeoutReason is the outcome's account of a timeout, with where its committed
// work went.
func (l *jobLoop) timeoutReason() string {
	return fmt.Sprintf("Timed out after %d minutes.", l.limit/l.r.minute())
}

// finish ends the job on a pull request that will not merge, keeping its link.
func (l *jobLoop) finish(res result, reason, text string) step {
	res.succeeded = false
	res.outcome = strings.TrimSpace(reason + "\n\n" + text)
	return over(res)
}

// status reads the pull request with a push token that is reused for a while.
func (l *jobLoop) status(ref PullRef) (PullStatus, error) {
	token, err := l.githubToken()
	if err != nil {
		return PullStatus{}, err
	}
	ctx, cancel := context.WithTimeout(l.ctx, publishTimeout)
	defer cancel()
	st, err := l.r.GitHub.PullRequestStatus(ctx, token, ref)
	if err == nil && st.CI == CISuccess && l.greenAt.IsZero() {
		l.greenAt = l.now()
	}
	return st, err
}

// note tells the board an attempt is starting: a line in the job's log and a
// comment on its task. Neither is worth failing the job over.
func (l *jobLoop) note(text string) {
	text = redact(strings.TrimSpace(text), l.events.redactions)
	l.events.note(text)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(l.parent), noteTimeout)
	defer cancel()
	if err := l.r.API.AddJobComment(ctx, l.r.Token, l.job.ID, text); err != nil {
		l.r.Log.Warn("could not comment on the task", "job", l.job.ID, "error", err)
	}
}

// short keeps a reason to one line fit for a comment.
func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxWhy {
		s = strings.ToValidUTF8(s[:maxWhy], "") + "..."
	}
	return s
}

// retro resumes the agent's session once more when the job needed retries, to
// file what slowed it as factory-retro tasks. It is bounded, pushes nothing (the
// runner alone publishes) and its failure changes nothing about the job's result.
func (l *jobLoop) retro(res result) {
	sid := l.tap.Session()
	if len(l.causes) == 0 || res.limited || sid == "" || l.ended() != "" {
		return
	}
	ctx, cancel := context.WithTimeout(l.ctx, retroMinutes*l.r.minute())
	defer cancel()
	prompt := fmt.Sprintf(retroPrompt, l.times.Summary(l.now().Sub(l.began)),
		"- "+strings.Join(l.causes, "\n- "))
	_, err := l.session.Exec(ctx, l.r.harnessFor(l.job).Resume(sid), prompt, l.events)
	if err != nil {
		l.r.Log.Warn("the retro did not run", "job", l.job.ID, "error", err)
	}
	l.r.flush(l.parent, l.job.ID, l.events)
}
