package auth

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// aaguidNamesJSON maps an authenticator's AAGUID to its provider name, vendored
// from passkeydeveloper/passkey-authenticator-aaguids (aaguids/refresh.sh).
//
//go:embed aaguids/aaguids.json
var aaguidNamesJSON []byte

// aaguidName is the provider of the AAGUID, if known.
func aaguidName(id uuid.UUID) (string, bool) {
	names := map[string]string{}
	if err := json.Unmarshal(aaguidNamesJSON, &names); err != nil {
		panic(err)
	}
	name, ok := names[id.String()]
	return name, ok
}

// defaultPasskeyName names a passkey nobody named: its authenticator when the
// AAGUID is known, else the browser and OS of the registering request.
func defaultPasskeyName(aaguid []byte, userAgent string) string {
	if id, err := uuid.FromBytes(aaguid); err == nil {
		if name, ok := aaguidName(id); ok {
			return name
		}
	}
	return userAgentName(userAgent)
}

// userAgentName is "Browser on OS", or "Passkey" when neither is recognised.
func userAgentName(userAgent string) string {
	browser, system := browserOf(userAgent), systemOf(userAgent)
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser != "":
		return browser
	case system != "":
		return "Passkey on " + system
	default:
		return "Passkey"
	}
}

// browserOf checks the specific tokens first: Edge and Opera also say Chrome,
// and Chrome says Safari.
func browserOf(ua string) string {
	for _, b := range []struct{ token, name string }{
		{"Edg/", "Edge"},
		{"OPR/", "Opera"},
		{"Firefox/", "Firefox"},
		{"FxiOS/", "Firefox"},
		{"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"},
		{"Safari/", "Safari"},
	} {
		if strings.Contains(ua, b.token) {
			return b.name
		}
	}
	return ""
}

// systemOf checks iOS and Android before the desktop systems their user
// agents also mention.
func systemOf(ua string) string {
	for _, s := range []struct{ token, name string }{
		{"iPhone", "iOS"},
		{"iPad", "iOS"},
		{"Android", "Android"},
		{"Windows", "Windows"},
		{"Mac OS X", "macOS"},
		{"CrOS", "ChromeOS"},
		{"Linux", "Linux"},
	} {
		if strings.Contains(ua, s.token) {
			return s.name
		}
	}
	return ""
}
