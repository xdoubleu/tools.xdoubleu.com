package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type filesGitHub struct {
	GitHub
	files []string
}

func (g filesGitHub) PullRequestFiles(
	context.Context, string, string, int,
) ([]string, error) {
	return g.files, nil
}

func TestSelfCheckedRuleSendsDecisionDocsToAPerson(t *testing.T) {
	assert.Equal(t, "", selfCheckedRule("docs/engineering/factory.md"))
	assert.Equal(t, "docs", selfCheckedRule("docs/README.md"))
	assert.Equal(t, "docs", selfCheckedRule("README.md"))
	assert.Equal(t, "", selfCheckedBy([]string{"README.md", "docs/product/x.md"}))
}

func TestAfterMergeStatusDecisionDocGoesToTesting(t *testing.T) {
	const pr = "https://github.com/xdoubleu/tools.xdoubleu.com/pull/7"
	tests := []struct {
		name   string
		labels []string
		files  []string
		want   domain.Status
		note   bool
	}{
		{"adr only", nil, []string{"docs/engineering/x.md"}, domain.StatusTesting, true},
		{"plain docs", nil, []string{"docs/notes.md"}, domain.StatusDone, false},
		{"sandbox label with adr", []string{"factory-sandbox"},
			[]string{"docs/engineering/x.md", "factory-runner/Containerfile"},
			domain.StatusTesting, true},
		{"routine-found", []string{"routine-found"},
			[]string{"web/a.tsx"}, domain.StatusDone, false},
		{"routine-found with adr", []string{"routine-found"},
			[]string{"docs/engineering/x.md"}, domain.StatusTesting, true},
		{"sandbox label without adr", []string{"factory-sandbox"},
			[]string{"web/a.tsx"}, domain.StatusDone, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := new(JobService)
			s.github = NewGitHubRef(filesGitHub{GitHub: nil, files: tt.files})
			task := new(domain.Task)
			task.Labels = tt.labels
			got, note := s.afterMergeStatus(t.Context(), task, pr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.note, note != "")
		})
	}
}
