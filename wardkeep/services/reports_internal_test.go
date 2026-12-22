package services

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestReportLimitIsPerUserAndExpires(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	s := newReportService(nil, nil, nil)
	s.now = func() time.Time { return now }

	for range reportsPerWindow {
		assert.True(t, s.allow("a"))
	}
	assert.False(t, s.allow("a"))
	assert.True(t, s.allow("b"))

	now = now.Add(reportWindow)
	assert.True(t, s.allow("a"))
}
