package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 2026-05-08 is a Friday.
//
//nolint:gochecknoglobals //fixture
var friday = time.Date(2026, 5, 8, 10, 0, 0, 0, time.UTC)

func ymd(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(time.DateOnly)
}

func TestNextRecurringDue(t *testing.T) {
	cases := []struct {
		rule     string
		fallback int
		due      string
		days     int
	}{
		{"", 0, "", 0},
		{"", 7, "2026-05-15", 7},
		{"days:14", 0, "2026-05-22", 14},
		{"days", 3, "", 3},
		{"days:x", 3, "", 3},
		{"weekday:1", 0, "2026-05-11", 7},
		{"weekday:9", 2, "", 2},
		{"weekday", 2, "", 2},
		{"monthweekday:2:3", 0, "2026-05-13", 0},
		{"monthweekday:-1:5", 0, "2026-05-29", 0},
		{"monthweekday:9:3", 5, "", 5},
		{"monthweekday:1:9", 5, "", 5},
		{"monthweekday:1", 5, "", 5},
		{"yearly:1", 4, "", 4},
	}
	for _, c := range cases {
		due, days := NextRecurringDue(friday, c.rule, c.fallback)
		assert.Equal(t, c.due, ymd(due), c.rule)
		assert.Equal(t, c.days, days, c.rule)
	}
}

func TestParseHumanDate(t *testing.T) {
	ok := map[string]string{
		"":                       "",
		"2026-07-01":             "2026-07-01",
		"Today":                  "2026-05-08",
		"tomorrow":               "2026-05-09",
		"monday":                 "2026-05-11",
		"next sunday":            "2026-05-10",
		"next sunday at 9":       "2026-05-10",
		"every day":              "2026-05-09",
		"every thursday":         "2026-05-14",
		"every 4 days":           "2026-05-12",
		"every second tuesday":   "2026-05-12",
		"every last wednesday":   "2026-05-27",
		"every fifth friday":     "2026-05-29",
		"  every   first sunday": "2026-06-07",
	}
	for in, want := range ok {
		d, _, err := parseHumanDate(in, friday, true)
		require.NoError(t, err, in)
		assert.Equal(t, want, ymd(d), in)
	}

	for _, in := range []string{
		"someday", "every blursday", "every sixth friday", "every 0 days",
	} {
		_, _, err := parseHumanDate(in, friday, true)
		assert.Error(t, err, in)
	}
	_, _, err := parseHumanDate("every thursday", friday, false)
	assert.Error(t, err)
}

func TestParseRecurOnly(t *testing.T) {
	days, rule, err := ParseRecurrence("", friday)
	require.NoError(t, err)
	assert.Zero(t, days)
	assert.Empty(t, rule)

	days, rule, err = ParseRecurrence("5", friday)
	require.NoError(t, err)
	assert.Equal(t, 5, days)
	assert.Equal(t, "days:5", rule)

	days, rule, err = ParseRecurrence("every sunday", friday)
	require.NoError(t, err)
	assert.Equal(t, daysInWeek, days)
	assert.Equal(t, "weekday:0", rule)

	days, rule, err = ParseRecurrence("every day", friday)
	require.NoError(t, err)
	assert.Equal(t, 1, days)
	assert.Equal(t, "days:1", rule)

	for _, in := range []string{"tomorrow", "nonsense"} {
		_, _, err = ParseRecurrence(in, friday)
		assert.Error(t, err, in)
	}
}

func TestParsePositiveInt(t *testing.T) {
	n, ok := parsePositiveInt("5")
	assert.True(t, ok)
	assert.Equal(t, 5, n)
	for _, in := range []string{"0", "-1", "x", ""} {
		_, ok = parsePositiveInt(in)
		assert.False(t, ok, in)
	}
}

func TestOrdinals(t *testing.T) {
	for _, name := range []string{"first", "second", "third", "fourth", "fifth", "last"} {
		o, ok := ordinalByName(name)
		require.True(t, ok, name)
		assert.Equal(t, name, ordinalToName(o))
	}
	_, ok := ordinalByName("tenth")
	assert.False(t, ok)
	assert.Empty(t, ordinalToName(9))
}

func TestNthWeekdayOfMonth(t *testing.T) {
	d, ok := nthWeekdayOfMonth(2026, time.February, time.Sunday, 4, time.UTC)
	require.True(t, ok)
	assert.Equal(t, "2026-02-22", ymd(&d))

	_, ok = nthWeekdayOfMonth(2026, time.February, time.Sunday, 5, time.UTC)
	assert.False(t, ok)
	for _, ordinal := range []int{0, -2, 6} {
		_, ok = nthWeekdayOfMonth(2026, time.May, time.Monday, ordinal, time.UTC)
		assert.False(t, ok, ordinal)
	}
}

func TestRecurRuleToInput(t *testing.T) {
	assert.Equal(t, "every day", recurRuleToInput("days:1"))
	assert.Equal(t, "every 3 days", recurRuleToInput("days:3"))
	assert.Equal(t, "every monday", recurRuleToInput("weekday:1"))
	assert.Equal(t, "every second tuesday", recurRuleToInput("monthweekday:2:2"))
	for _, rule := range []string{
		"", "days", "weekday", "weekday:x", "weekday:7", "monthweekday:1",
		"monthweekday:x:1", "monthweekday:1:9",
	} {
		assert.Empty(t, recurRuleToInput(rule), rule)
	}
}

func TestParseDateFromTitle_Weekday(t *testing.T) {
	title, due, rule, days := ParseDateFromTitle("Call next tuesday at 10:30", friday)
	assert.Equal(t, "Call", title)
	assert.Equal(t, "2026-05-12", ymd(due))
	assert.Empty(t, rule)
	assert.Zero(t, days)
}
