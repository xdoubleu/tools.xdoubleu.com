package jobs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// refreshEvery is how often the verdicts are brought in step with the backlogs.
const refreshEvery = 6 * time.Hour

// RefreshBacklogID is the job's ID.
const RefreshBacklogID = "taste-refresh-backlog"

type backlogRefresher interface {
	Configured() bool
	Refresh(ctx context.Context, subject string, include func(appName string) bool) error
}

// RefreshBacklogJob keeps the triage verdicts of users with taste access, and
// of the families' shared lists, in step with the apps' backlogs. Pages only
// read the stored verdicts.
type RefreshBacklogJob struct {
	users     userLister
	refresher backlogRefresher
	appName   string
	shared    SharedLister
}

func NewRefreshBacklogJob(
	users userLister,
	refresher backlogRefresher,
	appName string,
) RefreshBacklogJob {
	return RefreshBacklogJob{
		users: users, refresher: refresher, appName: appName, shared: nil,
	}
}

// WithShared also refreshes the shared lists of the subjects lister returns.
func (j RefreshBacklogJob) WithShared(lister SharedLister) RefreshBacklogJob {
	j.shared = lister
	return j
}

func (j RefreshBacklogJob) ID() string {
	return RefreshBacklogID
}

func (j RefreshBacklogJob) RunEvery() time.Duration {
	return refreshEvery
}

func (j RefreshBacklogJob) Run(ctx context.Context, logger *slog.Logger) error {
	if !j.refresher.Configured() {
		return nil
	}
	users, err := j.users.GetAllUsers(ctx)
	if err != nil {
		return err
	}
	slices.SortFunc(users, func(a, b shareddomain.User) int {
		return cmp.Compare(a.ID, b.ID)
	})
	var errs []error
	for _, u := range users {
		if !CanAccess(u)(j.appName) {
			continue
		}
		errs = append(errs, j.refresh(ctx, logger, u.ID, CanAccess(u)))
	}
	if j.shared == nil {
		return errors.Join(errs...)
	}
	subjects, err := j.shared(ctx)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, subject := range subjects {
		errs = append(errs, j.refresh(ctx, logger, subject,
			func(appName string) bool { return appName == SharedApp }))
	}
	return errors.Join(errs...)
}

func (j RefreshBacklogJob) refresh(
	ctx context.Context,
	logger *slog.Logger,
	subject string,
	include func(appName string) bool,
) error {
	if err := j.refresher.Refresh(ctx, subject, include); err != nil {
		logger.WarnContext(ctx, "taste backlog refresh failed",
			slog.String("subject", subject), slog.Any("error", err))
		return fmt.Errorf("subject %s: %w", subject, err)
	}
	return nil
}
