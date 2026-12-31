package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeRuleDestinationAndHook(t *testing.T) {
	hook := "11111111-1111-4111-8111-111111111111"
	valid := RuleInput{ //nolint:exhaustruct // fixture sets only what matters
		Name: "Rule", Destination: DestinationBoard, TodosHookID: hook,
	}
	got, err := NormalizeRule(valid)
	require.NoError(t, err)
	assert.Equal(t, DestinationBoard, got.Destination)
	assert.Equal(t, hook, got.TodosHookID)

	for name, mutate := range map[string]func(*RuleInput){
		"slack destination": func(in *RuleInput) { in.Destination = "slack" },
		"both destination":  func(in *RuleInput) { in.Destination = "both" },
		"missing hook":      func(in *RuleInput) { in.TodosHookID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			in := valid
			mutate(&in)
			_, err := NormalizeRule(in)
			assert.ErrorIs(t, err, ErrInvalid)
		})
	}
}
