// Package access says which groups open each app. apps.json is the only place
// that names them.
package access

import (
	_ "embed"
	"encoding/json"
)

// Groups are the groups of one app.
type Groups struct {
	// Users may use the app.
	Users string `json:"users"`
	// Admins may manage it. Empty for an app nobody manages.
	Admins string `json:"admins"`
}

//go:embed apps.json
var appsJSON []byte

//nolint:gochecknoglobals // read once from the embedded file
var apps = mustParse(appsJSON)

// Of returns app's groups. An app missing from apps.json has none, so nobody
// gets in.
func Of(app string) Groups { return apps[app] }

func mustParse(data []byte) map[string]Groups {
	var parsed map[string]Groups
	if err := json.Unmarshal(data, &parsed); err != nil {
		panic("access: apps.json: " + err.Error())
	}
	return parsed
}
