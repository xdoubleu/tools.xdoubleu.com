package family_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	family "tools.xdoubleu.com/apps/family/api"
	"tools.xdoubleu.com/apps/family/api/internal/familytest"
	"tools.xdoubleu.com/platform/api/service"
)

//nolint:gochecknoglobals //needed for tests
var testApp *family.Family

func TestMain(m *testing.M) {
	testApp, _ = familytest.New()
	os.Exit(m.Run())
}

func TestItRunsOnItsOwnAndOtherAppsCanAsk(t *testing.T) {
	assert.Equal(t, "family", testApp.GetName())
	assert.Implements(t, (*service.App)(nil), testApp)
	assert.Implements(t, (*service.Asked)(nil), testApp)
}
