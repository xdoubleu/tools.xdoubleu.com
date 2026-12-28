package http

import (
	"context"

	"github.com/google/uuid"
)

type listQuery struct {
	Offset int32 `query:"offset" minimum:"0"`

	Limit int32 `query:"limit" minimum:"1" maximum:"100" default:"20"`
}

func (h *Handler) list(
	ctx context.Context, in *listQuery,
) (*answer[PathList], error) {
	paths, hasMore, err := h.paths.List(ctx, visitor(ctx), in.Limit, in.Offset)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[PathList]{Body: listFrom(paths, hasMore)}, nil
}

func (h *Handler) get(ctx context.Context, in *ID) (*answer[Path], error) {
	lp, err := h.paths.Get(ctx, idOf(in.ID), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Path]{Body: pathFrom(lp)}, nil
}

func (h *Handler) create(
	ctx context.Context, in *struct{ Body PathFields },
) (*answer[Created], error) {
	lp, err := h.paths.Create(ctx, visitor(ctx), in.Body.domain(uuid.Nil))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Created]{Body: Created{ID: lp.ID.String()}}, nil
}

type updateInput struct {
	ID

	Body PathFields
}

func (h *Handler) update(ctx context.Context, in *updateInput) (*struct{}, error) {
	err := h.paths.Update(ctx, visitor(ctx), in.Body.domain(idOf(in.ID.ID)))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &struct{}{}, nil
}

func (h *Handler) remove(ctx context.Context, in *ID) (*struct{}, error) {
	if err := h.paths.Delete(ctx, idOf(in.ID), visitor(ctx)); err != nil {
		return nil, h.failed(ctx, err)
	}
	return &struct{}{}, nil
}

type pausedInput struct {
	ID

	Body struct {
		Paused bool `json:"paused"`
	}
}

func (h *Handler) setPaused(
	ctx context.Context, in *pausedInput,
) (*struct{}, error) {
	err := h.paths.SetPaused(ctx, idOf(in.ID.ID), visitor(ctx), in.Body.Paused)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &struct{}{}, nil
}

type completedInput struct {
	ID

	Body struct {
		Completed bool `json:"completed"`
	}
}

func (h *Handler) setCompleted(
	ctx context.Context, in *completedInput,
) (*struct{}, error) {
	err := h.paths.RecordItemProgress(
		ctx, visitor(ctx), idOf(in.ID.ID), in.Body.Completed,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &struct{}{}, nil
}

type quizInput struct {
	ID

	ModuleID string `path:"moduleId"`
	Body     struct {
		// The chosen option of each question; -1 for none.
		Answers []int `json:"answers" nullable:"false" maxItems:"1000"`
	}
}

func (h *Handler) answerQuiz(
	ctx context.Context, in *quizInput,
) (*answer[QuizResult], error) {
	result, err := h.paths.AnswerQuiz(
		ctx, visitor(ctx), idOf(in.ID.ID), idOf(in.ModuleID), in.Body.Answers,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[QuizResult]{Body: QuizResult{
		Correct: result.Correct, Percent: result.Percent, Passed: result.Passed,
	}}, nil
}
