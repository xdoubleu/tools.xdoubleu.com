// Package access says which groups open each app. apps.json is the only place
// that names them, and what an app needs of another.
package access

import (
	_ "embed"
	"encoding/json"
	"slices"
)

// Groups are the groups of one app.
type Groups struct {
	// Users may use the app.
	Users string `json:"users"`
	// Admins may manage it, and use it (Held). Empty for an app nobody manages.
	Admins string `json:"admins"`
	// Needs names the apps this one doesn't work without, such as family.
	Needs []string `json:"needs"`
	// Connections are the accounts at other services, such as github, that this
	// app may ask Connections for. It then also needs connections.
	Connections []string `json:"connections"`
	// Sends are the messages this app may have Connections send: a type of Slack
	// message, or mail. That gives it a key, but opens no page to its users.
	Sends []string `json:"sends"`
	// Through are the users of the apps that need this one. They may use it too.
	Through []string `json:"-"`
}

//go:embed apps.json
var appsJSON []byte

//nolint:gochecknoglobals // read once from the embedded file
var apps = mustParse(appsJSON)

// Of returns app's groups. An app missing from apps.json has none, so nobody
// gets in.
func Of(app string) Groups {
	groups := apps[app]
	for _, other := range NeededBy(app) {
		if users := apps[other].Users; users != "" {
			groups.Through = append(groups.Through, users)
		}
	}
	return groups
}

// Held returns the groups someone counts as being in: whoever manages an app may
// also use it. Pocket ID has no groups within groups, so every way in for people
// asks this.
func Held(groups []string) []string {
	held := slices.Clone(groups)
	for _, app := range apps {
		if app.Users != "" && !slices.Contains(held, app.Users) &&
			app.Admins != "" && slices.Contains(groups, app.Admins) {
			held = append(held, app.Users)
		}
	}
	slices.Sort(held)
	return held
}

// NeededBy returns the apps that need app, by name.
func NeededBy(app string) []string {
	var needing []string
	for other, groups := range apps {
		if slices.Contains(groups.Needs, app) {
			needing = append(needing, other)
		}
	}
	slices.Sort(needing)
	return needing
}

// AskersOf returns the apps that get a key for app: those that need it, and for
// Connections also those that send messages.
func AskersOf(app string) []string {
	asking := NeededBy(app)
	if app == "connections" {
		for other, groups := range apps {
			if len(groups.Sends) > 0 && !slices.Contains(asking, other) {
				asking = append(asking, other)
			}
		}
	}
	slices.Sort(asking)
	return asking
}

// MaySend reports whether app may have Connections send this kind of message.
func MaySend(app, message string) bool {
	return slices.Contains(apps[app].Sends, message)
}

// MayAskFor reports whether app may ask Connections for the account at site.
func MayAskFor(app, site string) bool {
	return slices.Contains(apps[app].Connections, site)
}

// Connecting returns the users of the apps that ask for an account at site.
func Connecting(site string) []string {
	var groups []string
	for _, app := range NeededBy("connections") {
		if users := apps[app].Users; users != "" && MayAskFor(app, site) {
			groups = append(groups, users)
		}
	}
	return groups
}

func mustParse(data []byte) map[string]Groups {
	var parsed map[string]Groups
	if err := json.Unmarshal(data, &parsed); err != nil {
		panic("access: apps.json: " + err.Error())
	}
	return parsed
}
