package ward_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/ward"
)

func renderRunner(t *testing.T, cfg ward.Config) (*ward.Runner, *bytes.Buffer) {
	t.Helper()
	notes := &bytes.Buffer{}
	return &ward.Runner{HostRun: nil,
		Box: nil, Secrets: nil, Config: cfg, StateDir: t.TempDir(), TempDir: "",
		Git: ward.HostGit, GitEnv: nil, GH: nil, NewProxy: nil, In: nil, Out: notes,
		Notes: notes, Terminal: false, Ask: nil, Now: nil, Credentials: nil,
		MCPLogin: nil,
	}, notes
}

func renderConfig(t *testing.T, mk ward.MarketplaceConfig) ward.Config {
	t.Helper()
	return ward.Config{
		Order: nil, Overflow: "", OpenCode: ward.OpenCodeConfig{Model: ""},
		Provider: nil, Harness: nil, Credential: nil,
		Marketplace: []ward.MarketplaceConfig{mk},
		MCP: []ward.MCPConfig{
			{Name: "board", URL: "https://tools.example/mcp", Jobs: false},
			{Name: "docs", URL: "https://docs.example/mcp", Jobs: true},
		},
	}
}

func readJSON(t *testing.T, file string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(data, &doc))
	return doc
}

func TestRenderClaudeWritesMarketplacesPluginsMCPAndSkills(t *testing.T) {
	repo := newMarketplaceRepo(t)
	r, _ := renderRunner(t, renderConfig(t, skillsMarketplace(repo.bare, "", "dev")))
	checkout := t.TempDir()
	writeFile(t, filepath.Join(checkout, ".agents", "skills", "s", "SKILL.md"), "x")
	writeFile(t, filepath.Join(checkout, ".agents", "repo.json"), `{"a":1}`)

	changed, err := r.RenderConfig(context.Background(), ward.RenderClaude, checkout)
	require.NoError(t, err)
	assert.Len(t, changed, 4)
	assert.Equal(t, map[string]any{"a": float64(1)},
		readJSON(t, filepath.Join(checkout, ".claude", "repo.config.json")))

	settings := readJSON(t, filepath.Join(checkout, ".claude", "settings.json"))
	assert.Equal(t, map[string]any{"dev@skills": true}, settings["enabledPlugins"])
	assert.Contains(t, settings["extraKnownMarketplaces"], "skills")
	mcp := readJSON(t, filepath.Join(checkout, ".mcp.json"))
	assert.Equal(t, map[string]any{
		"board": map[string]any{"type": "http", "url": "https://tools.example/mcp"},
		"docs":  map[string]any{"type": "http", "url": "https://docs.example/mcp"},
	}, mcp["mcpServers"])
	target, err := os.Readlink(filepath.Join(checkout, ".claude", "skills"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("..", ".agents", "skills"), target)

	again, err := r.RenderConfig(context.Background(), ward.RenderClaude, checkout)
	require.NoError(t, err)
	assert.Empty(t, again, "a rerun changes nothing")
}

func TestRenderOpenCodeWritesSkillPathsAndMCP(t *testing.T) {
	repo := newMarketplaceRepo(t)
	r, _ := renderRunner(t, renderConfig(t, skillsMarketplace(repo.bare, "", "dev")))
	checkout := t.TempDir()
	writeFile(t, filepath.Join(checkout, ".agents", "skills", "s", "SKILL.md"), "x")

	changed, err := r.RenderConfig(context.Background(), ward.RenderOpenCode, checkout)
	require.NoError(t, err)
	require.Len(t, changed, 1)

	doc := readJSON(t, filepath.Join(checkout, "opencode.json"))
	paths, _ := doc["skills"].(map[string]any)["paths"].([]any)
	require.Len(t, paths, 2)
	assert.Equal(t, ".agents/skills", paths[0])
	skill, _ := paths[1].(string)
	assert.FileExists(t, filepath.Join(skill, "s", "SKILL.md"))
	servers, _ := doc["mcp"].(map[string]any)
	assert.Equal(t, map[string]any{"type": "remote", "url": "https://docs.example/mcp"},
		servers["docs"])

	again, err := r.RenderConfig(context.Background(), ward.RenderOpenCode, checkout)
	require.NoError(t, err)
	assert.Empty(t, again)
}

func TestRenderNarrowsByTheRepoFileAndKeepsForeignKeys(t *testing.T) {
	repo := newMarketplaceRepo(t)
	mk := skillsMarketplace(repo.bare, "", "dev", "other")
	r, notes := renderRunner(t, renderConfig(t, mk))
	checkout := writeRepo(t, "mcp = [\"docs\", \"nope\"]\nplugins = [\"skills/other\"]\n")
	writeFile(t, filepath.Join(checkout, ".mcp.json"),
		`{"mcpServers":{"mine":{"type":"http","url":"https://x"}},"other":1}`)
	writeFile(t, filepath.Join(checkout, "opencode.json"), `{"theme":"dark"}`)

	_, err := r.RenderConfig(context.Background(), ward.RenderClaude, checkout)
	require.NoError(t, err)
	settings := readJSON(t, filepath.Join(checkout, ".claude", "settings.json"))
	assert.Equal(t, map[string]any{"other@skills": true}, settings["enabledPlugins"])
	mcp := readJSON(t, filepath.Join(checkout, ".mcp.json"))
	assert.Equal(t, 1.0, mcp["other"])
	assert.Contains(t, mcp["mcpServers"], "docs")
	assert.NotContains(t, mcp["mcpServers"], "board")
	assert.Contains(t, notes.String(), "MCP server nope")

	_, err = r.RenderConfig(context.Background(), ward.RenderOpenCode, checkout)
	require.NoError(t, err)
	assert.Equal(t, "dark", readJSON(t, filepath.Join(checkout, "opencode.json"))["theme"])
}

func TestRenderWritesNothingForAnEmptyDeviceAndRefusesBadInput(t *testing.T) {
	r, _ := renderRunner(t, emptyConfig())
	checkout := t.TempDir()
	changed, err := r.RenderConfig(context.Background(), ward.RenderClaude, checkout)
	require.NoError(t, err)
	assert.Empty(t, changed)
	assert.NoFileExists(t, filepath.Join(checkout, ".mcp.json"))

	_, err = r.RenderConfig(context.Background(), "codex", checkout)
	require.ErrorContains(t, err, "unknown render target")

	writeFile(t, filepath.Join(checkout, ".mcp.json"), "{nope")
	_, err = r.RenderConfig(context.Background(), ward.RenderClaude, checkout)
	require.ErrorContains(t, err, "parse")

	bad := writeRepo(t, "[mcp_server]\nurl = \"x\"\n")
	_, err = r.RenderConfig(context.Background(), ward.RenderClaude, bad)
	require.Error(t, err)
}

func writeFile(t *testing.T, file, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
	require.NoError(t, os.WriteFile(file, []byte(body), 0o600))
}

func emptyConfig() ward.Config {
	return ward.Config{
		Order: nil, Overflow: "", OpenCode: ward.OpenCodeConfig{Model: ""},
		Provider: nil, Harness: nil, MCP: nil, Credential: nil, Marketplace: nil,
	}
}
