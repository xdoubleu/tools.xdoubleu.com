package boardmcp

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

func (t *tools) listRoutines(
	ctx context.Context, _ noArgs,
) (proto.Message, error) {
	if _, err := t.auth.Actor(ctx, false); err != nil {
		return nil, err
	}
	list, err := t.svc.Board.ListRoutines(ctx)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Routines(list), nil
}

func (t *tools) setRoutine(
	ctx context.Context, args setRoutineArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	repoID, err := t.resolveRepo(ctx, args.RepoID)
	if err != nil {
		return nil, err
	}
	routine, err := t.svc.Board.SaveRoutine(ctx, actor, services.RoutineInput{
		Name: args.Name, RepoID: repoID, Enabled: args.Enabled,
		IntervalMinutes: args.IntervalMinutes,
	})
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.RoutineSaved(routine), nil
}

func (t *tools) deleteRoutine(
	ctx context.Context, args deleteRoutineArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	repoID, err := t.resolveRepo(ctx, args.RepoID)
	if err != nil {
		return nil, err
	}
	if err = t.svc.Board.DeleteRoutine(ctx, actor, repoID, args.Name); err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.RoutineDeleted(), nil
}

func (t *tools) runRoutine(
	ctx context.Context, args runRoutineArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	repoID, err := t.resolveRepo(ctx, args.RepoID)
	if err != nil {
		return nil, err
	}
	job, err := t.svc.Board.RunRoutine(ctx, actor, repoID, args.Name)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.RoutineRun(job), nil
}

// jobUser is the id of the agent account calling a job-scoped tool.
func (t *tools) jobUser(ctx context.Context, write bool) (uuid.UUID, error) {
	actor, err := t.auth.Actor(ctx, write)
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := uuid.Parse(actor.ID)
	if err != nil || actor.Kind != models.ActorAgent {
		return uuid.Nil, errors.New("only a job's agent account can call this")
	}
	return userID, nil
}

func (t *tools) jobAlert(
	ctx context.Context, _ noArgs,
) (proto.Message, error) {
	userID, err := t.jobUser(ctx, false)
	if err != nil {
		return nil, err
	}
	alert, err := t.svc.Jobs.AlertOf(ctx, userID)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return structpb.NewStruct(map[string]any{"alert": alert})
}

func (t *tools) jobProgress(
	ctx context.Context, args progressArgs,
) (proto.Message, error) {
	userID, err := t.jobUser(ctx, true)
	if err != nil {
		return nil, err
	}
	posted, err := t.svc.Jobs.PostProgress(ctx, userID, args.Text)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return structpb.NewStruct(map[string]any{"posted": posted})
}
