package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func dateOnly(t time.Time) time.Time {
	y, m, d := t.In(ownerLocation).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestExportWindow_BeforeBreakfastEnd(t *testing.T) {
	now := time.Date(2026, 1, 1, slotBreakfastEnd-1, 0, 0, 0, ownerLocation)
	today, end, pastSlots := ExportWindow(now)
	assert.Equal(t, dateOnly(now), today)
	assert.Equal(t, today.AddDate(0, 0, shoppingListDays-1), end)
	assert.Empty(t, pastSlots)
}

func TestExportWindow_AtBreakfastEnd(t *testing.T) {
	now := time.Date(2026, 1, 1, slotBreakfastEnd, 0, 0, 0, ownerLocation)
	today, end, pastSlots := ExportWindow(now)
	assert.Equal(t, dateOnly(now), today)
	assert.Equal(t, today.AddDate(0, 0, shoppingListDays), end)
	assert.Equal(t, []string{slotBreakfast}, pastSlots)
}

func TestExportWindow_AtNoonEnd(t *testing.T) {
	now := time.Date(2026, 1, 1, slotNoonEnd, 0, 0, 0, ownerLocation)
	today, end, pastSlots := ExportWindow(now)
	assert.Equal(t, dateOnly(now), today)
	assert.Equal(t, today.AddDate(0, 0, shoppingListDays), end)
	assert.Equal(t, []string{slotBreakfast, slotNoon}, pastSlots)
}

func TestExportWindow_AtEveningEnd(t *testing.T) {
	now := time.Date(2026, 1, 1, slotEveningEnd, 0, 0, 0, ownerLocation)
	today, end, pastSlots := ExportWindow(now)
	assert.Equal(t, dateOnly(now), today)
	assert.Equal(t, today.AddDate(0, 0, shoppingListDays), end)
	assert.Equal(t, []string{slotBreakfast, slotNoon, slotEvening}, pastSlots)
}

// The window follows the owner's local day, not UTC: 23:30 UTC in winter is
// already the next day in Brussels.
func TestExportWindow_RollsOverAtLocalMidnight(t *testing.T) {
	now := time.Date(2026, 12, 2, 23, 30, 0, 0, time.UTC)
	today, _, pastSlots := ExportWindow(now)
	assert.Equal(t, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), today)
	assert.Empty(t, pastSlots)
}
