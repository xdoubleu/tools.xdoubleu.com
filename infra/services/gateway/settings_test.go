package gateway_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Apps only get an address that Pocket ID has checked, so it must be possible to
// have it checked.
func TestPeopleConfirmTheirAddress(t *testing.T) {
	deploy, err := os.ReadFile("../../../config/deploy.pocket-id.yml")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^    EMAIL_VERIFICATION: required$`, string(deploy))
}
