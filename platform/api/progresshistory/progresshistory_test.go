package progresshistory_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/progresshistory"
)

// known has one value, from before any period.
type known struct{ progresshistory.Repository }

func (known) GetByDates(
	context.Context, string, time.Time, time.Time,
) ([]progresshistory.Record, error) {
	return nil, nil
}

func (known) GetLastValueBefore(
	context.Context, string, time.Time,
) (string, error) {
	return "1", nil
}

func TestGetByDates(t *testing.T) {
	s := progresshistory.NewService(known{Repository: nil})
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	second := first.AddDate(0, 0, 1)

	days, values, err := s.GetByDates(t.Context(), "u", first, second)
	require.NoError(t, err)
	assert.Equal(t, []string{"2026-01-01", "2026-01-02"}, days)
	assert.Equal(t, []string{"1", "1"}, values)

	days, _, err = s.GetByDates(t.Context(), "u", first.AddDate(0, 0, 9), first)
	require.NoError(t, err)
	assert.Empty(t, days)
}
