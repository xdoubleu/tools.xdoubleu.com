//nolint:exhaustruct // fixtures set only the fields a test reads
package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/taste/api/inbound/jobs"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/logging"
)

type fakeRefresher struct {
	configured bool
	failFor    string
	seen       map[string]bool // subject -> could read books
}

func (f *fakeRefresher) Configured() bool { return f.configured }

func (f *fakeRefresher) Refresh(
	_ context.Context, subject string, include func(string) bool,
) error {
	f.seen[subject] = include("books")
	if subject == f.failFor {
		return errors.New("boom")
	}
	return nil
}

func TestRefreshBacklogJob(t *testing.T) {
	users := fakeUsers{users: []shareddomain.User{
		{ID: "b", Role: shareddomain.RoleUser,
			Groups: []string{"taste", "books"}, AppAccess: []string{"taste", "books"}},
		{ID: "a", Role: shareddomain.RoleUser,
			Groups: []string{"taste"}, AppAccess: []string{"taste"}},
		{ID: "none"},
	}}
	f := &fakeRefresher{configured: true, failFor: "a", seen: map[string]bool{}}
	job := jobs.NewRefreshBacklogJob(users, f, "taste").
		WithShared(func(context.Context) ([]string, error) {
			return []string{"family:1"}, nil
		})
	assert.Equal(t, jobs.RefreshBacklogID, job.ID())
	assert.NotZero(t, job.RunEvery())

	err := job.Run(context.Background(), logging.NewNopLogger())
	require.ErrorContains(t, err, "subject a")
	assert.Equal(t, map[string]bool{"a": false, "b": true, "family:1": false}, f.seen)
}

func TestRefreshBacklogJob_Skips(t *testing.T) {
	f := &fakeRefresher{configured: false, seen: map[string]bool{}}
	job := jobs.NewRefreshBacklogJob(fakeUsers{}, f, "taste")
	require.NoError(t, job.Run(context.Background(), logging.NewNopLogger()))
	assert.Empty(t, f.seen)

	f.configured = true
	bad := jobs.NewRefreshBacklogJob(fakeUsers{err: errors.New("x")}, f, "taste")
	require.Error(t, bad.Run(context.Background(), logging.NewNopLogger()))

	sharedErr := jobs.NewRefreshBacklogJob(fakeUsers{}, f, "taste").
		WithShared(func(context.Context) ([]string, error) { return nil, errors.New("y") })
	require.Error(t, sharedErr.Run(context.Background(), logging.NewNopLogger()))
}
