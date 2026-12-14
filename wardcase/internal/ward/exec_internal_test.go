package ward

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/wardcase/vm"
)

func TestAMarketplaceMountedInTheVMIsTheHostsCacheOnTheHost(t *testing.T) {
	mounts := []vm.Mount{{
		Source: "/state/marketplaces/skills", Target: vm.MarketplacesRoot + "/skills",
		ReadOnly: true,
	}}
	env := map[string]string{
		vm.MarketplacesEnv: "skills",
		vm.PluginsEnv:      "dev@skills",
		vm.SkillPathsEnv:   vm.MarketplacesRoot + "/skills/plugins/dev/skills",
	}
	paths := hostPaths(mounts)

	assert.JSONEq(t, `{"extraKnownMarketplaces":{"skills":{"source":{"source":`+
		`"directory","path":"/state/marketplaces/skills"}}},`+
		`"enabledPlugins":{"dev@skills":true}}`,
		mustJSON(t, claudeSettings(env, paths)))
	assert.Equal(t, []string{"/state/marketplaces/skills/plugins/dev/skills"},
		skillPaths(env, paths))
	assert.Equal(t, "/elsewhere", onHost("/elsewhere", paths))
}

func TestOpenCodeConfigListsTheSkillPaths(t *testing.T) {
	doc := openCodeConfig("http://127.0.0.1:1", "openrouter", "v/m", nil,
		[]string{"/s"})
	assert.Equal(t, map[string]any{"paths": []string{"/s"}}, doc["skills"])
	assert.NotContains(t, doc, "mcp")
}

func TestHostEnvSetsExtraOverTheBase(t *testing.T) {
	got := hostEnv([]string{"A=1", "B=2"}, map[string]string{"B": "3", "C": "4"})
	assert.Equal(t, []string{"A=1", "B=3", "C=4"}, got)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
