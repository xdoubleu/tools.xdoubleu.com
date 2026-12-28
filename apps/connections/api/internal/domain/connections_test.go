package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
)

func TestAnAccountIsThePlatformsOrAPersons(t *testing.T) {
	for _, site := range domain.PlatformSites() {
		_, err := domain.PlatformKey(site)
		require.NoError(t, err)
		_, err = domain.PersonalKey(site, "u1")
		require.ErrorIs(t, err, domain.ErrUnknown)
	}
	for _, site := range domain.PersonalSites() {
		_, err := domain.PersonalKey(site, "u1")
		require.NoError(t, err)
		_, err = domain.PersonalKey(site, "")
		require.ErrorIs(t, err, domain.ErrUnknown)
		_, err = domain.PlatformKey(site)
		require.ErrorIs(t, err, domain.ErrUnknown)
	}
}
