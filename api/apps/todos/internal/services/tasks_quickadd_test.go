package services_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/internal/services"
)

// 2026-05-08 is a Friday.
var now = time.Date(2026, 5, 8, 0, 0, 0, 0, time.UTC) //nolint:gochecknoglobals //fixture

func day(t *testing.T, got *time.Time) string {
	t.Helper()
	require.NotNil(t, got)
	return got.Format(time.DateOnly)
}

func TestParseQuickAdd_Shortcuts(t *testing.T) {
	p := services.ParseQuickAdd("Write docs #work @docs @urgent p1 tomorrow", now)
	assert.Equal(t, "Write docs", p.Title)
	assert.Equal(t, "work", p.Project)
	assert.Equal(t, []string{"docs", "urgent"}, p.Labels)
	assert.Equal(t, 4, p.Priority)
	assert.Equal(t, "2026-05-09", day(t, p.Due))
	assert.Nil(t, p.Deadline)
	assert.Empty(t, p.RecurRule)
}

func TestParseQuickAdd_PriorityScale(t *testing.T) {
	for token, want := range map[string]int{"p1": 4, "P2": 3, "p3": 2, "p4": 1} {
		assert.Equal(t, want, services.ParseQuickAdd("x "+token, now).Priority, token)
	}
}

func TestParseQuickAdd_Deadlines(t *testing.T) {
	p := services.ParseQuickAdd("Ship !today", now)
	assert.Equal(t, "Ship", p.Title)
	assert.Equal(t, "2026-05-08", day(t, p.Deadline))

	p = services.ParseQuickAdd("Ship !next monday", now)
	assert.Equal(t, "Ship", p.Title)
	assert.Equal(t, "2026-05-11", day(t, p.Deadline))

	p = services.ParseQuickAdd("Ship !2026-06-01", now)
	assert.Equal(t, "2026-06-01", day(t, p.Deadline))

	p = services.ParseQuickAdd("Wow !nonsense", now)
	assert.Equal(t, "Wow !nonsense", p.Title)
	assert.Nil(t, p.Deadline)

	p = services.ParseQuickAdd("Wow !next", now)
	assert.Equal(t, "Wow !next", p.Title)
}

func TestParseQuickAdd_Dates(t *testing.T) {
	p := services.ParseQuickAdd("Pay rent 2026-06-01", now)
	assert.Equal(t, "Pay rent", p.Title)
	assert.Equal(t, "2026-06-01", day(t, p.Due))

	p = services.ParseQuickAdd("Pay rent 2026-13-45", now)
	assert.Equal(t, "Pay rent 2026-13-45", p.Title)
	assert.Nil(t, p.Due)

	p = services.ParseQuickAdd("Call mum today", now)
	assert.Equal(t, "2026-05-08", day(t, p.Due))

	p = services.ParseQuickAdd("Call mum next tuesday at 10:30", now)
	assert.Equal(t, "Call mum", p.Title)
	assert.Equal(t, "2026-05-12", day(t, p.Due))

	p = services.ParseQuickAdd("Plain title", now)
	assert.Equal(t, "Plain title", p.Title)
	assert.Nil(t, p.Due)
}

func TestParseQuickAdd_Recurrence(t *testing.T) {
	cases := map[string]struct{ rule, due, human string }{
		"Water plants every thursday":      {"weekday:4", "2026-05-14", "every thursday"},
		"Review every first sunday":        {"monthweekday:1:0", "2026-05-03", "every first sunday"},
		"Stretch every 3 days":             {"days:3", "2026-05-11", "every 3 days"},
		"Report every last friday": {"monthweekday:-1:5", "2026-05-29", "every last friday"},
	}
	for input, want := range cases {
		p := services.ParseQuickAdd(input, now)
		if input == "Review every first sunday" {
			want.due = "2026-06-07"
		}
		assert.Equal(t, want.rule, p.RecurRule, input)
		assert.Equal(t, want.due, day(t, p.Due), input)
		assert.Equal(t, want.human, services.FormatRecur(p.RecurRule), input)
	}
}

func TestFormatRecur_Unknown(t *testing.T) {
	assert.Empty(t, services.FormatRecur(""))
	assert.Empty(t, services.FormatRecur("weekday:9"))
	assert.Empty(t, services.FormatRecur("bogus:1"))
	assert.Equal(t, "every 2 days", services.FormatRecur("days:2"))
}
