package auth

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultPasskeyName_KnownAAGUIDWins(t *testing.T) {
	id := uuid.MustParse("fbfc3007-154e-4ecc-8c0b-6e020557d7bd")

	assert.Equal(t, "iCloud Keychain", defaultPasskeyName(id[:], "Chrome/120 Linux"))
}

func TestDefaultPasskeyName_UnknownAAGUIDUsesUserAgent(t *testing.T) {
	assert.Equal(t, "Firefox on Linux", defaultPasskeyName(
		make([]byte, 16), "(X11; Linux x86_64; rv:121.0) Firefox/121.0",
	))
	assert.Equal(t, "Passkey", defaultPasskeyName(nil, ""))
}

func TestUserAgentName(t *testing.T) {
	for _, c := range []struct{ ua, want string }{
		{"(Macintosh; Intel Mac OS X 10_15_7) Chrome/120 Safari/537", "Chrome on macOS"},
		{"(Windows NT 10.0) Chrome/120 Safari/537 Edg/120", "Edge on Windows"},
		{"(Windows NT 10.0) Chrome/120 Safari/537 OPR/106", "Opera on Windows"},
		{"(iPhone; CPU iPhone OS 17_0 like Mac OS X) Safari/604", "Safari on iOS"},
		{"(iPhone; CPU iPhone OS 17_0 like Mac OS X) CriOS/120", "Chrome on iOS"},
		{"(Linux; Android 14) Chrome/120 Mobile Safari/537", "Chrome on Android"},
		{"(X11; CrOS x86_64 14541.0.0) Chrome/120 Safari/537", "Chrome on ChromeOS"},
		{"(Macintosh; Intel Mac OS X 10_15_7) Firefox/121", "Firefox on macOS"},
		{"curl/8.0 (Windows)", "Passkey on Windows"},
		{"Safari/600", "Safari"},
		{"", "Passkey"},
	} {
		assert.Equal(t, c.want, userAgentName(c.ua), c.ua)
	}
}

func TestAAGUIDNamesParse(t *testing.T) {
	var names map[string]string
	require.NoError(t, json.Unmarshal(aaguidNamesJSON, &names))
	require.NotEmpty(t, names)
	for id := range names {
		_, err := uuid.Parse(id)
		require.NoError(t, err, id)
	}
}
