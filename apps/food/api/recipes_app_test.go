package food_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRecipesGetDisplayName(t *testing.T) {
	assert.Equal(t, "Recipes", recipesTestApp.GetDisplayName())
}
