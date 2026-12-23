package irail

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// iRail sends numbers as strings; unreadable ones count as unset.
func TestUnreadableNumbers(t *testing.T) {
	assert.Zero(t, atoi("late"))
	assert.True(t, unixTime("soon").IsZero())
	assert.True(t, unixTime("0").IsZero())
}
