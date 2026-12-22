package boardmcp

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
)

func (t *tools) listRepos(
	ctx context.Context, _ noArgs,
) (proto.Message, error) {
	if _, err := t.auth.Actor(ctx, false); err != nil {
		return nil, err
	}
	repos, err := t.svc.Repos.List(ctx)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Repos(repos), nil
}

func (t *tools) listTasks(
	ctx context.Context, args listTasksArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, false)
	if err != nil {
		return nil, err
	}
	filter := models.TaskFilter{
		Query: args.Query, Status: models.Status(args.Status), RepoID: nil,
		Label: args.Label, Signal: args.Signal,
	}
	if args.RepoID != "" {
		repoID, idErr := t.resolveRepo(ctx, args.RepoID)
		if idErr != nil {
			return nil, idErr
		}
		filter.RepoID = &repoID
	}
	board, err := t.svc.Board.ListTasks(ctx, actor, filter)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Tasks(ctx, board), nil
}

func (t *tools) getTask(
	ctx context.Context, args taskArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, false)
	if err != nil {
		return nil, err
	}
	detail, err := t.svc.Board.GetTask(ctx, actor, args.ID)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Detail(ctx, detail), nil
}

func (t *tools) getJob(
	ctx context.Context, args jobArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, false)
	if err != nil {
		return nil, err
	}
	id, err := parseID(args.JobID)
	if err != nil {
		return nil, err
	}
	job, events, err := t.svc.Board.GetJob(ctx, actor, id, args.Tail)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Job(job, events), nil
}

func (t *tools) jobStats(
	ctx context.Context, args jobStatsArgs,
) (proto.Message, error) {
	if _, err := t.auth.Actor(ctx, false); err != nil {
		return nil, err
	}
	st, err := t.svc.Jobs.Stats(ctx, args.Days)
	if err != nil {
		return nil, t.present.Error(err)
	}
	phases := make([]any, 0, len(st.Phases))
	for _, p := range st.Phases {
		phases = append(phases, map[string]any{
			"phase": p.Phase, "jobs": p.Jobs,
			"median_seconds": p.Median, "p90_seconds": p.P90,
		})
	}
	var green, red int
	days := make([]any, 0, len(st.Days))
	for _, d := range st.Days {
		green += d.FirstGreen
		red += d.FirstRed
		days = append(days, map[string]any{
			"day": d.Day.Format(time.DateOnly), "jobs": d.Jobs,
			"median_total_seconds": d.MedianTotal,
			"first_ci_green":       d.FirstGreen, "first_ci_red": d.FirstRed,
			"first_ci_green_rate": rate(d.FirstGreen, d.FirstRed),
		})
	}
	reds := make([]any, 0, len(st.Red))
	for _, f := range st.Red {
		reds = append(reds, map[string]any{
			"job_id": f.JobID.String(), "task": f.TaskNumber, "pr_url": f.PRURL,
			"created_at": f.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return structpb.NewStruct(map[string]any{
		"phases": phases, "days": days, "first_red_runs": reds,
		"first_ci_green_rate": rate(green, red),
	})
}

// rate is the share of settled first CI runs that passed, nil with none.
func rate(green, red int) any {
	if green+red == 0 {
		return nil
	}
	return float64(green) / float64(green+red)
}

func (t *tools) createTask(
	ctx context.Context, args createTaskArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	repoID, err := t.resolveRepo(ctx, args.RepoID)
	if err != nil {
		return nil, err
	}
	in := services.TaskInput{
		Title:    args.Title,
		Body:     args.Body,
		Priority: models.Priority(args.Priority),
		Labels:   args.Labels,
		Status:   models.Status(args.Status),
	}
	var task *models.Task
	if args.Slice {
		task, err = t.svc.Board.CreateSlice(ctx, actor, in, args.DependsOn)
	} else {
		task, err = t.svc.Board.CreateTask(ctx, actor, repoID, in)
	}
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Created(ctx, task), nil
}

func (t *tools) commentTask(
	ctx context.Context, args commentArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	comment, err := t.svc.Board.AddComment(ctx, actor, args.TaskID, args.Body)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Commented(ctx, comment), nil
}

func (t *tools) moveTask(
	ctx context.Context, args moveArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	var wait *services.WaitInput
	if args.WaitKind != "" || args.WaitText != "" || len(args.WaitTasks) > 0 {
		wait = &services.WaitInput{
			Kind: models.WaitKind(args.WaitKind), TaskRefs: args.WaitTasks,
			Text: args.WaitText, ReviewAt: args.WaitReviewAt,
		}
	}
	task, err := t.svc.Board.MoveTask(
		ctx, actor, args.ID, models.Status(args.Status), wait)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Moved(ctx, task), nil
}

func (t *tools) updateTask(
	ctx context.Context, args updateArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	// An omitted field is left as it is.
	patch := services.TaskPatch{
		Title: nil, Body: nil, Priority: nil, Labels: nil,
		AddLabels: args.AddLabels, RemoveLabels: args.RemoveLabels,
	}
	if args.Title != "" {
		patch.Title = &args.Title
	}
	if args.Body != "" {
		patch.Body = &args.Body
	}
	if args.Priority != "" {
		priority := models.Priority(args.Priority)
		patch.Priority = &priority
	}
	task, err := t.svc.Board.UpdateTask(ctx, actor, args.ID, patch)
	if err != nil {
		return nil, t.present.Error(err)
	}
	return t.present.Updated(ctx, task), nil
}

func (t *tools) moveTasks(
	ctx context.Context, args moveManyArgs,
) (proto.Message, error) {
	actor, err := t.auth.Actor(ctx, true)
	if err != nil {
		return nil, err
	}
	res, err := t.svc.Board.MoveTasks(
		ctx, actor, args.IDs, models.Status(args.Status))
	if err != nil {
		return nil, t.present.Error(err)
	}
	moved := make([]any, len(res.Moved))
	for i, id := range res.Moved {
		moved[i] = id
	}
	failed := make([]any, len(res.Failed))
	for i, f := range res.Failed {
		failed[i] = map[string]any{"id": f.ID, "error": f.Error}
	}
	return structpb.NewStruct(map[string]any{"moved": moved, "failed": failed})
}

type noArgs struct{}
