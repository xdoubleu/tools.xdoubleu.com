package services_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/platform/api/access"
)

func TestSomeAppAsksForEachService(t *testing.T) {
	for _, site := range append(domain.PlatformSites(), domain.PersonalSites()...) {
		assert.NotEmpty(t, access.Connecting(string(site)), site)
	}
	assert.True(t, services.MayConnect(domain.Steam, []string{"polls", "games"}))
	assert.False(t, services.MayConnect(domain.Steam, []string{"polls", ""}))
	assert.False(t, services.MayConnect("unknown", []string{"games"}))
}
