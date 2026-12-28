//nolint:exhaustruct // sparse fixtures
package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
)

func TestQuizCheckpoint(t *testing.T) {
	quiz := []domain.QuizQuestion{
		{Prompt: "?", Options: []string{"a", "b"}, CorrectAnswerIndex: 1},
	}
	read := domain.Item{Type: "read", Description: "read"}
	check := domain.Item{Type: "checkpoint", Description: "test", Completed: true}

	for name, c := range map[string]struct {
		module domain.Module
		want   string
		ok     bool
	}{
		"no quiz":  {domain.Module{Items: []domain.Item{check}}, "", false},
		"no items": {domain.Module{Quiz: quiz}, "", false},
		"checkpoint": {
			domain.Module{Quiz: quiz, Items: []domain.Item{check, read}},
			"test", true,
		},
		"last item": {
			domain.Module{Quiz: quiz, Items: []domain.Item{read}}, "read", true,
		},
	} {
		got, ok := c.module.QuizCheckpoint()
		assert.Equal(t, c.ok, ok, name)
		assert.Equal(t, c.want, got.Description, name)
	}
	assert.True(t, domain.Module{
		Quiz: quiz, Items: []domain.Item{check},
	}.QuizPassed())
	assert.False(t, domain.Module{Items: []domain.Item{check}}.QuizPassed())
}

func TestGrade(t *testing.T) {
	question := domain.QuizQuestion{
		Prompt: "?", Options: []string{"a", "b"}, CorrectAnswerIndex: 1,
	}
	three := domain.Module{Quiz: []domain.QuizQuestion{question, question, question}}

	assert.Equal(t, 67, three.Grade([]int{1, 1}).Percent)
	assert.True(t, three.Grade([]int{1, 1, 1}).Passed)
	assert.False(t, domain.Module{}.Grade([]int{1}).Passed)
}
