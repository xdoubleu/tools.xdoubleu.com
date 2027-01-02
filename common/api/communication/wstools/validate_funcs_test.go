package wstools_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/common/api/communication/wstools"
)

func TestIsGreaterThan(t *testing.T) {
	t.Parallel()

	ok, _ := wstools.IsGreaterThan(5)(6)
	assert.True(t, ok)

	ok, msg := wstools.IsGreaterThan(5)(5)
	assert.False(t, ok)
	assert.Equal(t, "must be greater than 5", msg)
}

func TestIsGreaterThanOrEqual(t *testing.T) {
	t.Parallel()

	ok, _ := wstools.IsGreaterThanOrEqual(5)(5)
	assert.True(t, ok)

	ok, msg := wstools.IsGreaterThanOrEqual(5)(4)
	assert.False(t, ok)
	assert.Equal(t, "must be greater than or equal to 5", msg)
}

func TestIsLesserThan(t *testing.T) {
	t.Parallel()

	ok, _ := wstools.IsLesserThan(5)(4)
	assert.True(t, ok)

	ok, msg := wstools.IsLesserThan(5)(5)
	assert.False(t, ok)
	assert.Equal(t, "must be lesser than 5", msg)
}

func TestIsLesserThanOrEqual(t *testing.T) {
	t.Parallel()

	ok, _ := wstools.IsLesserThanOrEqual(5)(5)
	assert.True(t, ok)

	ok, msg := wstools.IsLesserThanOrEqual(5)(6)
	assert.False(t, ok)
	assert.Equal(t, "must be lesser than or equal to 5", msg)
}

func TestIsValidTimeZone(t *testing.T) {
	t.Parallel()

	ok, _ := wstools.IsValidTimeZone("Europe/Brussels")
	assert.True(t, ok)

	ok, msg := wstools.IsValidTimeZone("not-a-timezone")
	assert.False(t, ok)
	assert.Equal(t, "must be a valid IANA value", msg)
}
