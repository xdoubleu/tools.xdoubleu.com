package services

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

// verdict is what the board saw of an auto task's signal.
type verdict struct {
	// proven is set when the signal fired, failed when it fired the wrong way.
	proven, failed bool
	evidence       string
}

func noVerdict() verdict {
	return verdict{proven: false, failed: false, evidence: ""}
}

func provenBy(evidence string) verdict {
	return verdict{proven: true, failed: false, evidence: evidence}
}

func failedBy(evidence string) verdict {
	return verdict{proven: false, failed: true, evidence: evidence}
}

// reconcileTesting closes a Testing task whose job declared "Verify: auto:
// <signal>" once the board itself sees the signal: Done when it passes, back to
// Ready when it fails. Owner and review tasks, and a missing line, stay.
func (s *JobService) reconcileTesting(
	ctx context.Context,
	t *models.Task,
) (bool, error) {
	jobs, err := s.jobs.ByTask(ctx, t.ID)
	if err != nil || hasActive(jobs) {
		return false, err
	}
	v := verifyOf(jobs)
	if v.Kind != models.VerifyAuto {
		return false, nil
	}
	got, err := s.observe(ctx, t, v.Signal)
	if err != nil || (!got.proven && !got.failed) {
		return false, err
	}
	if got.failed {
		return true, s.finishTask(ctx, t.ID, systemAuthor,
			"Verify auto: "+v.Signal+" failed: "+got.evidence+
				". Back to Ready.", models.StatusReady)
	}
	return true, s.finishTask(ctx, t.ID, systemAuthor,
		"Verified automatically (auto: "+v.Signal+"): "+got.evidence,
		models.StatusDone)
}

// verifyOf reads the Verify line of the newest job that opened a pull request.
func verifyOf(jobs []models.Job) models.Verify {
	for i := range jobs {
		if jobs[i].PRURL != "" {
			return models.ParseVerify(jobs[i].Outcome)
		}
	}
	return models.ParseVerify("")
}

func (s *JobService) observe(
	ctx context.Context,
	t *models.Task,
	signal string,
) (verdict, error) {
	switch {
	case signal == models.SignalJob:
		return s.observeJob(ctx, t)
	case signal == models.SignalDeploy:
		return s.observeDeploy(ctx, t), nil
	case strings.HasPrefix(signal, models.SignalRoutinePrefix):
		return s.observeRoutine(ctx, t,
			strings.TrimPrefix(signal, models.SignalRoutinePrefix))
	}
	return noVerdict(), nil
}

// deployLive reports whether the task's merge commit is live; known is false
// when that can't be told.
func (s *JobService) deployLive(
	ctx context.Context,
	t *models.Task,
) (bool, bool) {
	if t.MergeSHA == "" || s.github.Get() == nil || s.release == "" ||
		s.release == devRelease {
		return false, false
	}
	repo, err := s.repos.Get(ctx, t.RepoID)
	if err != nil {
		return false, false
	}
	a := s.deployState(ctx, *repo, t.MergeSHA, s.now())
	return a.state == models.DeployLive, a.state != models.DeployUnknown
}

func (s *JobService) observeDeploy(ctx context.Context, t *models.Task) verdict {
	if live, known := s.deployLive(ctx, t); known && live {
		return provenBy("its commit " + t.MergeSHA + " is deployed")
	}
	return noVerdict()
}

// observeJob is proven by a later job of another task on the repo that started
// after the task reached Testing, succeeded and reported passing gates. A
// deploy known not to be live yet waits.
func (s *JobService) observeJob(
	ctx context.Context,
	t *models.Task,
) (verdict, error) {
	if live, known := s.deployLive(ctx, t); known && !live {
		return noVerdict(), nil
	}
	later, err := s.jobs.SucceededSince(ctx, t.RepoID, t.UpdatedAt)
	if err != nil {
		return noVerdict(), err
	}
	for i := range later {
		if later[i].TaskID != t.ID && gatesPassed(later[i].Outcome) {
			return provenBy("job " + later[i].ID.String() + " for T-" +
				strconv.FormatInt(later[i].TaskNumber, 10) + " passed its gates"), nil
		}
	}
	return noVerdict(), nil
}

// observeRoutine is decided by the routine's next run after the task reached
// Testing.
func (s *JobService) observeRoutine(
	ctx context.Context,
	t *models.Task,
	name string,
) (verdict, error) {
	last, err := s.jobs.LastForRoutine(ctx, t.RepoID, name)
	if errors.Is(err, database.ErrResourceNotFound) {
		return noVerdict(), nil
	}
	if err != nil {
		return noVerdict(), err
	}
	if last.StartedAt == nil || !last.StartedAt.After(t.UpdatedAt) {
		return noVerdict(), nil
	}
	switch last.Status {
	case models.JobSucceeded:
		return provenBy("routine " + name + " job " + last.ID.String() + " succeeded"), nil
	case models.JobFailed, models.JobLost:
		return failedBy("routine " + name + " job " + last.ID.String() + " " +
			string(last.Status)), nil
	case models.JobQueued, models.JobRunning, models.JobCancelled:
	}
	return noVerdict(), nil
}

// gatesPassed reports whether an outcome's final line is a Checks: line with no
// failing gate.
func gatesPassed(outcome string) bool {
	lines := strings.Split(strings.TrimSpace(outcome), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	return strings.HasPrefix(last, "Checks:") && !strings.Contains(last, "=fail")
}
