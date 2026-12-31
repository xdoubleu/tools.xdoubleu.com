package access

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOf(t *testing.T) {
	assert.Equal(t, Groups{
		Users: "feeds", Admins: "feeds_admin", Needs: nil, Connections: nil,
		Sends: []string{"mail"}, Through: []string{"learningpaths", "taste"},
	}, Of("feeds"))
	assert.Equal(t, Groups{
		Users: "food", Admins: "", Needs: []string{"family"}, Connections: nil,
		Sends: nil, Through: nil,
	}, Of("food"))
	assert.Equal(t, Groups{
		Users: "", Admins: "", Needs: nil, Connections: nil, Sends: nil, Through: nil,
	}, Of("unknown"))
}

func TestFamilyOpensThroughTheAppsThatNeedIt(t *testing.T) {
	needing := []string{"food", "movies", "taste"}
	assert.Equal(t, needing, NeededBy("family"))
	assert.Equal(t, Groups{
		Users: "", Admins: "", Needs: nil, Connections: nil,
		Sends: []string{"mail"}, Through: needing,
	}, Of("family"))
	assert.Empty(t, NeededBy("food"))
}

func TestWhoManagesAnAppMayUseIt(t *testing.T) {
	assert.Equal(t, []string{"books", "books_admin"}, Held([]string{"books_admin"}))
	assert.Equal(t, []string{"alerts", "factory", "factory_admin", "food"},
		Held([]string{"food", "factory_admin"}))
	// Not the other way round, and nothing comes twice or from nowhere.
	assert.Equal(t, []string{"books"}, Held([]string{"books"}))
	assert.Equal(t, []string{"books", "books_admin"},
		Held([]string{"books", "books_admin"}))
	assert.Equal(t, []string{"todos", "tools_admin"}, Held([]string{"tools_admin"}))
	assert.Equal(t, []string{""}, Held([]string{""}))
	assert.Empty(t, Held(nil))

	allowed := []string{"books:read"}
	assert.Equal(t, []string{"books"}, ForProgram([]string{"books_admin"}, allowed).Read)
	assert.Empty(t, ForProgram([]string{"factory_admin"}, allowed).Read)
}

func TestWhatAnAppNeedsIsInTheList(t *testing.T) {
	for name, app := range apps {
		for _, needed := range app.Needs {
			assert.Contains(t, apps, needed, name)
		}
	}
}

func TestOnlyAListedAppMayAskForAConnection(t *testing.T) {
	assert.True(t, MayAskFor("factory", "github"))
	assert.True(t, MayAskFor("alerts", "github"))
	assert.True(t, MayAskFor("alerts", "sentry"))
	assert.False(t, MayAskFor("alerts", "todoist"))
	assert.False(t, MayAskFor("factory", "todoist"))
	assert.False(t, MayAskFor("polls", "github"))
	assert.False(t, MayAskFor("unknown", "github"))
	assert.False(t, MayAskFor("factory", ""))
	assert.Equal(t, []string{"games"}, Connecting("steam"))
	assert.Empty(t, Connecting("todoist"))
	assert.Empty(t, Connecting("unknown"))

	// One without the other would give an app a key for nothing, or no key.
	for name, app := range apps {
		assert.Equal(t, slices.Contains(app.Needs, "connections"),
			len(app.Connections) > 0, name)
	}
}

// GitHub and Sentry are connected for everyone at once, by who manages the app
// that uses them.
func TestAnAppsAdminsManageItsPlatformConnections(t *testing.T) {
	admins := Of("connections").Admins
	assert.NotEmpty(t, admins)
	for name, app := range apps {
		if MayAskFor(name, "github") || MayAskFor(name, "sentry") {
			assert.Equal(t, admins, app.Admins, name)
		}
	}
}

func TestSendingGivesAKeyButOpensNoPage(t *testing.T) {
	assert.True(t, MaySend("factory", "agents"))
	assert.False(t, MaySend("factory", "mail"))
	assert.True(t, MaySend("feeds", "mail"))
	assert.True(t, MaySend("family", "mail"))
	assert.False(t, MaySend("polls", "mail"))
	assert.False(t, MaySend("unknown", ""))
	assert.Equal(t, []string{
		"alerts", "factory", "family", "feeds", "games", "taste",
	}, AskersOf("connections"))
	assert.Equal(t, []string{"learningpaths"}, AskersOf("todos"))
	assert.NotContains(t, Of("connections").Through, "feeds")
	assert.Equal(t, NeededBy("family"), AskersOf("family"))
}

func TestABrokenListStopsTheServer(t *testing.T) {
	assert.Panics(t, func() { mustParse([]byte("{")) })
}
