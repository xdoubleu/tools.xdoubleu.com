package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

func TestAPersonWithoutTheAdminRoleCantManageRoutines(t *testing.T) {
	s := new(JobService)
	person := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: false, Via: "",
	}
	ctx := context.Background()

	_, err := s.SaveRoutine(ctx, person, RoutineInput{
		Name: "noop", RepoID: uuid.Nil, Enabled: true, IntervalMinutes: 5,
	})
	assert.Equal(t, http.StatusForbidden, status(t, err))
	err = s.DeleteRoutine(ctx, person, uuid.Nil, "noop")
	assert.Equal(t, http.StatusForbidden, status(t, err))
	_, err = s.RunRoutine(ctx, person, uuid.Nil, "noop")
	assert.Equal(t, http.StatusForbidden, status(t, err))
	_, err = s.StopRoutine(ctx, person, uuid.Nil, "noop")
	assert.Equal(t, http.StatusForbidden, status(t, err))
}
