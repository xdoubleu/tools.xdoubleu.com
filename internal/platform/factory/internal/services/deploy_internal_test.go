package services

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type stubGitHub struct{ GitHub }

func deployTask(sha string, status domain.Status) domain.Task {
	var t domain.Task
	t.MergeSHA, t.Status, t.UpdatedAt = sha, status, time.Unix(1000, 0)
	return t
}

func TestFillDeployGivesAReasonForEachUnknown(t *testing.T) {
	cases := []struct {
		name    string
		github  GitHub
		release string
		task    domain.Task
		want    domain.DeployState
		reason  string
	}{
		{"no merge commit", nil, "abc", deployTask("", domain.StatusTesting),
			domain.DeployUnknown, ReasonNoMergeCommit},
		{"no github app", nil, "abc", deployTask("sha", domain.StatusTesting),
			domain.DeployUnknown, ReasonNoGitHub},
		{
			"dev release",
			stubGitHub{GitHub: nil},
			devRelease,
			deployTask("sha", domain.StatusDone),
			domain.DeployUnknown,
			ReasonNoRelease,
		},
		{"empty release", stubGitHub{GitHub: nil}, "", deployTask("sha", domain.StatusDone),
			domain.DeployUnknown, ReasonNoRelease},
		{"done without a commit says nothing", nil, "abc",
			deployTask("", domain.StatusDone), domain.DeployNone, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := &JobService{ //nolint:exhaustruct // only what FillDeploy reads
				github: NewGitHubRef(c.github), release: c.release, deploys: newDeployCache(),
				now: func() time.Time { return time.Unix(2000, 0) },
			}
			tasks := []domain.Task{c.task}
			svc.FillDeploy(context.Background(), tasks)
			assert.Equal(t, c.want, tasks[0].Deploy)
			assert.Equal(t, c.reason, tasks[0].DeployReason)
		})
	}
}
