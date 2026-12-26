package routines

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

func TestAPersonWithoutTheAdminRoleCantManageRoutines(t *testing.T) {
	s := new(Routines)
	person := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: false, Via: "",
	}
	ctx := context.Background()

	_, err := s.Save(ctx, person, Input{
		Name: "noop", RepoID: uuid.Nil, Enabled: true, IntervalMinutes: 5,
	})
	require.ErrorIs(t, err, domain.ErrForbidden)
	err = s.Delete(ctx, person, uuid.Nil, "noop")
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = s.Run(ctx, person, uuid.Nil, "noop")
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = s.Stop(ctx, person, uuid.Nil, "noop")
	require.ErrorIs(t, err, domain.ErrForbidden)
}

type archivedRepos struct{ Repos }

func (archivedRepos) Get(context.Context, uuid.UUID) (*domain.Repo, error) {
	at := time.Unix(1, 0)
	return &domain.Repo{ArchivedAt: &at}, nil //nolint:exhaustruct // test
}

type savedRoutines struct {
	Store
	saved int
}

func (s *savedRoutines) Save(
	_ context.Context,
	r domain.Routine,
) (*domain.Routine, error) {
	s.saved++
	return &r, nil
}

func TestArchivedRepoTakesNoRoutineJobs(t *testing.T) {
	store := &savedRoutines{} //nolint:exhaustruct // test
	//nolint:exhaustruct // a nil job store would panic if anything were queued
	s := &Routines{store: store, repos: archivedRepos{Repos: nil}}
	admin := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: true, Via: "",
	}
	in := Input{Name: "sweep", RepoID: uuid.New(), Enabled: true, IntervalMinutes: 30}

	_, err := s.Save(t.Context(), admin, in)
	require.ErrorContains(t, err, "removed from the board")
	assert.Zero(t, store.saved)

	// Disabling a routine of an archived repo stays possible.
	in.Enabled = false
	_, err = s.Save(t.Context(), admin, in)
	require.NoError(t, err)
	assert.Equal(t, 1, store.saved)

	//nolint:exhaustruct // test
	routine := &domain.Routine{Name: "sweep", RepoID: in.RepoID}
	_, err = s.Create(t.Context(), routine, "u", "", "")
	require.ErrorContains(t, err, "removed from the board")
}
