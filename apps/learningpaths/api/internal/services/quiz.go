package services

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

// AnswerQuiz grades an attempt at a module's quiz. Passing completes its
// checkpoint, unless that one follows a book.
func (s *LearningPathService) AnswerQuiz(
	ctx context.Context,
	userID string,
	pathID, moduleID uuid.UUID,
	answers []int,
) (domain.QuizResult, error) {
	//nolint:exhaustruct // no attempt
	none := domain.QuizResult{}
	lp, err := s.Get(ctx, pathID, userID)
	if err != nil {
		return none, err
	}
	for _, m := range lp.Modules {
		item, ok := m.QuizCheckpoint()
		if m.ID != moduleID || !ok {
			continue
		}
		result := m.Grade(answers)
		if result.Passed && !item.Completed && item.LinkedBookID == nil {
			return result, s.RecordItemProgress(ctx, userID, item.ID, true)
		}
		return result, nil
	}
	return none, database.ErrResourceNotFound
}
