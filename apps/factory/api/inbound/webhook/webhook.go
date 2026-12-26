package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"tools.xdoubleu.com/apps/factory/api/internal/routines"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
)

// webhookMaxBody caps a delivery; the fields read here sit in a pull request
// body.
const webhookMaxBody = 1 << 20

// ciTally compares the two CI verdicts of a commit.
type ciTally interface {
	RecordLocalCI(ctx context.Context, owner, repo, sha string, passed bool) error
	RecordCIPass(ctx context.Context, owner, repo, sha string, passed bool) error
}

// redRunQueue queues the routine a red CI run calls for.
type redRunQueue interface {
	QueueRedPRRepair(ctx context.Context, run routines.FailedRun) (bool, error)
}

// Receiver serves POST /factory/github-webhook, which the factory GitHub App
// calls when a pull request changes.
type Receiver struct {
	Jobs *services.JobService
	CI   ciTally
	// Routines queues the repair of a red pull request.
	Routines redRunQueue
	Logger   *slog.Logger
	// Secret signs the deliveries; empty answers 503.
	Secret string
}

// validSignature checks GitHub's `sha256=<hex>` HMAC of the body.
func validSignature(secret string, body []byte, header string) bool {
	sig, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

type pullRequestEvent struct {
	Action      string `json:"action"`
	PullRequest struct {
		URL    string  `json:"html_url"`
		Title  string  `json:"title"`
		Body   *string `json:"body"`
		State  string  `json:"state"`
		Merged bool    `json:"merged"`
		SHA    string  `json:"merge_commit_sha"`
		Head   struct {
			Ref string `json:"ref"`
		} `json:"head"`
	} `json:"pull_request"`
}

// Handle handles pull request, workflow run and status events. The signature is
// the only authentication; other events are acknowledged and ignored.
func (a *Receiver) Handle(w http.ResponseWriter, r *http.Request) {
	if a.Secret == "" {
		http.Error(w, "not configured", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhookMaxBody))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !validSignature(a.Secret, body, r.Header.Get("X-Hub-Signature-256")) {
		a.Logger.WarnContext(r.Context(), "github webhook: bad signature")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Header.Get("X-GitHub-Event") {
	case "pull_request":
		a.pullRequestWebhook(w, r, body)
	case "workflow_run":
		a.workflowRunWebhook(w, r, body)
	case "status":
		a.statusWebhook(w, r, body)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ciWorkflow is the workflow whose run is the ci-pass verdict, and localCIContext
// the commit status the runner posts for the same commit.
const (
	ciWorkflow     = "Main Workflow"
	localCIContext = "local-ci"
	stateFailure   = "failure"
	stateSuccess   = "success"
)

type statusEvent struct {
	State      string `json:"state"`
	Context    string `json:"context"`
	SHA        string `json:"sha"`
	Repository struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
}

// statusWebhook records the local-ci verdict of a commit; other statuses and
// pending ones are ignored.
func (a *Receiver) statusWebhook(
	w http.ResponseWriter,
	r *http.Request,
	body []byte,
) {
	var event statusEvent
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if event.Context != localCIContext || event.SHA == "" ||
		(event.State != stateSuccess && event.State != stateFailure) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	err := a.CI.RecordLocalCI(r.Context(), event.Repository.Owner.Login,
		event.Repository.Name, event.SHA, event.State == stateSuccess)
	if err != nil {
		a.Logger.ErrorContext(r.Context(), "github webhook: recording local-ci failed",
			"error", err, "sha", event.SHA)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type workflowRunEvent struct {
	Action      string `json:"action"`
	WorkflowRun struct {
		Name       string `json:"name"`
		Event      string `json:"event"`
		Conclusion string `json:"conclusion"`
		HeadBranch string `json:"head_branch"`
		HeadSHA    string `json:"head_sha"`
		Actor      struct {
			Type string `json:"type"`
		} `json:"actor"`
	} `json:"workflow_run"`
	Repository struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
}

// workflowRunWebhook queues red-pr-repair when a CI run fails.
func (a *Receiver) workflowRunWebhook(
	w http.ResponseWriter,
	r *http.Request,
	body []byte,
) {
	var event workflowRunEvent
	if err := json.Unmarshal(body, &event); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	run := event.WorkflowRun
	if event.Action == "completed" && run.Name == ciWorkflow &&
		run.Event == "pull_request" && run.HeadSHA != "" &&
		(run.Conclusion == stateSuccess || run.Conclusion == stateFailure) {
		err := a.CI.RecordCIPass(r.Context(), event.Repository.Owner.Login,
			event.Repository.Name, run.HeadSHA, run.Conclusion == stateSuccess)
		if err != nil {
			a.Logger.ErrorContext(r.Context(), "github webhook: recording ci-pass failed",
				"error", err, "sha", run.HeadSHA)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
	}
	if event.Action != "completed" || run.Conclusion != stateFailure {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_, err := a.Routines.QueueRedPRRepair(r.Context(), routines.FailedRun{
		Owner: event.Repository.Owner.Login, Name: event.Repository.Name,
		Branch: run.HeadBranch, ByBot: run.Actor.Type == "Bot",
	})
	if err != nil {
		a.Logger.ErrorContext(r.Context(), "github webhook: queueing red-pr-repair failed",
			"error", err, "branch", run.HeadBranch)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pullRequestWebhook links the tasks a pull request names and moves them: In
// review while it is open, Testing once it merges; a close without a merge only
// leaves a comment.
func (a *Receiver) pullRequestWebhook(
	w http.ResponseWriter,
	r *http.Request,
	body []byte,
) {
	var event pullRequestEvent
	var err error
	if err = json.Unmarshal(body, &event); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pr := event.PullRequest
	ref := services.PullRequestRef{
		URL: pr.URL, Title: pr.Title, Branch: pr.Head.Ref, Body: "", MergeSHA: pr.SHA,
	}
	if pr.Body != nil {
		ref.Body = *pr.Body
	}
	switch {
	case event.Action == "closed" && pr.Merged:
		_, err = a.Jobs.TestingAfterMerge(r.Context(), ref)
	case event.Action == "closed":
		err = a.Jobs.PullRequestClosed(r.Context(), ref)
	case pr.State == "open" && opensOrEdits(event.Action):
		err = a.Jobs.PullRequestOpened(r.Context(), ref)
	default:
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		// GitHub doesn't retry, so the poll is what recovers this.
		a.Logger.ErrorContext(r.Context(), "github webhook: moving the task failed",
			"error", err, "pullRequest", pr.URL)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// opensOrEdits are the events after which a pull request is open and may name
// tasks it did not before.
func opensOrEdits(action string) bool {
	switch action {
	case "opened", "reopened", "edited", "ready_for_review":
		return true
	}
	return false
}
