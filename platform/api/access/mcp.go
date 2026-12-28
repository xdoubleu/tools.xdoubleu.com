package access

import (
	_ "embed"
	"encoding/json"
	"slices"
)

// What a person can allow a program per app. An app that isn't in mcp.json, such as
// the factory, can't be reached through the MCP address.
//
//go:embed mcp.json
var mcpJSON []byte

//nolint:gochecknoglobals // read once from the embedded file
var programs = mustParsePrograms(mcpJSON)

// Rights are the apps a program may read and those it may also change.
type Rights struct{ Read, Write []string }

// ForProgram returns what a program may do for a person in groups who allowed it
// scopes, such as "food:read". Changing an app takes reading it too.
func ForProgram(groups, scopes []string) Rights {
	rights := Rights{Read: []string{}, Write: []string{}}
	groups = Held(groups)
	for app, offered := range programs {
		allowed := func(right string) bool {
			return slices.Contains(offered, right) &&
				slices.Contains(scopes, app+":"+right)
		}
		if !slices.Contains(groups, Of(app).Users) || !allowed("read") {
			continue
		}
		rights.Read = append(rights.Read, app)
		if allowed("write") {
			rights.Write = append(rights.Write, app)
		}
	}
	return rights
}

// Programs are the rights a program can ask for, per app.
func Programs() map[string][]string { return programs }

func mustParsePrograms(data []byte) map[string][]string {
	var parsed map[string][]string
	if err := json.Unmarshal(data, &parsed); err != nil {
		panic("access: mcp.json: " + err.Error())
	}
	return parsed
}
