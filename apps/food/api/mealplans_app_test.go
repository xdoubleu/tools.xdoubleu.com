package food_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetDisplayName(t *testing.T) {
	assert.Equal(t, "Food", testApp.GetDisplayName())
}
