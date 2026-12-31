package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
)

func TestNormalizeRuleDestinationAndHook(t *testing.T) {
	hook := "11111111-1111-4111-8111-111111111111"
	valid := domain.RuleInput{ //nolint:exhaustruct // fixture sets only what matters
		Name: "Rule", Destination: domain.DestinationBoard, TodosHookID: hook,
	}
	got, err := domain.NormalizeRule(valid)
	require.NoError(t, err)
	assert.Equal(t, domain.DestinationBoard, got.Destination)
	assert.Equal(t, hook, got.TodosHookID)

	for name, mutate := range map[string]func(*domain.RuleInput){
		"slack destination": func(in *domain.RuleInput) { in.Destination = "slack" },
		"both destination":  func(in *domain.RuleInput) { in.Destination = "both" },
		"missing hook":      func(in *domain.RuleInput) { in.TodosHookID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			in := valid
			mutate(&in)
			_, reqErr := domain.NormalizeRule(in)
			assert.ErrorIs(t, reqErr, domain.ErrInvalid)
		})
	}
}
