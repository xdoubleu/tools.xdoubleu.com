package ward

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Render targets: the bare harnesses `wardcase config render` writes for.
const (
	RenderClaude   = Claude
	RenderOpenCode = OpenCode
)

const (
	agentsSkillsDir = ".agents/skills"
	claudeSkillsDir = ".claude/skills"

	agentsRepoJSON   = ".agents/repo.json"
	claudeRepoConfig = ".claude/repo.config.json"
	renderedPerm     = 0o644
)

// RenderConfig writes the device's marketplaces, plugins, repo skills and MCP
// server names into target's project-scoped config of checkout, narrowed by the
// repo file, and returns the files it changed. Only names and URLs are written,
// never a secret or token; keys it doesn't own are kept, and a rerun changes
// nothing. Marketplaces are fetched like a session's.
func (r *Runner) RenderConfig(
	ctx context.Context, target, checkout string,
) ([]string, error) {
	repo, err := LoadRepoConfig(checkout)
	if err != nil {
		return nil, err
	}
	servers, unknown := repo.narrow(r.Config.MCP)
	for _, n := range unknown {
		fmt.Fprintf(r.Notes, "wardcase: the repo lists MCP server %s, which the device "+
			"does not configure\n", n)
	}
	m := r.renderMarketplaces(ctx, repo)
	switch target {
	case RenderClaude:
		return r.renderClaude(checkout, servers, m)
	case RenderOpenCode:
		return renderOpenCode(checkout, servers, m)
	}
	return nil, fmt.Errorf("unknown render target %q (claude or opencode)", target)
}

// renderedMarketplace is a fetched marketplace with the plugins the repo gets.
type renderedMarketplace struct {
	name, dir string
	plugins   []string
	// skills are the plugins' skill directories, absolute.
	skills []string
}

func (r *Runner) renderMarketplaces(
	ctx context.Context, repo RepoConfig,
) []renderedMarketplace {
	enabled := r.enabledPlugins(repo)
	var out []renderedMarketplace
	for _, m := range r.Config.Marketplace {
		if len(enabled[m.Name]) == 0 {
			continue
		}
		dir, _, err := r.fetchMarketplace(ctx, m)
		if err != nil {
			fmt.Fprintf(r.Notes, "wardcase: marketplace %s is skipped: %v\n", m.Name, err)
			continue
		}
		dirs, listed := r.pluginDirs(m, dir, enabled[m.Name])
		if len(listed) == 0 {
			continue
		}
		rm := renderedMarketplace{name: m.Name, dir: dir, plugins: listed, skills: nil}
		for _, d := range dirs {
			rm.skills = append(rm.skills, filepath.Join(dir, filepath.FromSlash(d), "skills"))
		}
		out = append(out, rm)
	}
	return out
}

func (r *Runner) renderClaude(
	checkout string, servers []MCPConfig, marketplaces []renderedMarketplace,
) ([]string, error) {
	known := map[string]any{}
	enabled := map[string]any{}
	for _, m := range marketplaces {
		known[m.name] = map[string]any{
			keySource: map[string]any{keySource: "directory", "path": m.dir},
		}
		for _, p := range m.plugins {
			enabled[p+"@"+m.name] = true
		}
	}
	var changed []string
	settings := filepath.Join(checkout, ".claude", "settings.json")
	didSettings, err := mergeJSON(settings, func(doc map[string]any) {
		setMembers(doc, "extraKnownMarketplaces", known)
		setMembers(doc, "enabledPlugins", enabled)
	})
	if err != nil {
		return nil, err
	}
	if didSettings {
		changed = append(changed, settings)
	}
	mcp := filepath.Join(checkout, ".mcp.json")
	remote := map[string]any{}
	for _, s := range servers {
		remote[s.Name] = map[string]any{keyType: mcpHTTP, keyURL: s.URL}
	}
	didMCP, err := mergeJSON(mcp, func(doc map[string]any) {
		setMembers(doc, "mcpServers", remote)
	})
	if err != nil {
		return nil, err
	}
	if didMCP {
		changed = append(changed, mcp)
	}
	link, err := linkRepoSkills(checkout)
	if err != nil {
		return nil, err
	}
	if link != "" {
		changed = append(changed, link)
	}
	cfgLink, err := linkRepoJSON(checkout)
	if err != nil {
		return nil, err
	}
	if cfgLink != "" {
		changed = append(changed, cfgLink)
	}
	return changed, nil
}

// linkRepoSkills makes the repo's skills visible to Claude Code, which reads
// .claude/skills, by a symlink to .agents/skills. An existing .claude/skills of
// someone else's is left alone.
func linkRepoSkills(checkout string) (string, error) {
	return linkAgentsPath(checkout, agentsSkillsDir, claudeSkillsDir, true)
}

// linkRepoJSON exposes .agents/repo.json at .claude/repo.config.json, where the
// marketplace task-lifecycle skills read it.
func linkRepoJSON(checkout string) (string, error) {
	return linkAgentsPath(checkout, agentsRepoJSON, claudeRepoConfig, false)
}

// linkAgentsPath symlinks the checkout's dst to its src, skipping a missing src
// and leaving an existing dst alone.
func linkAgentsPath(checkout, src, dst string, dir bool) (string, error) {
	info, err := os.Stat(filepath.Join(checkout, src))
	if err != nil || info.IsDir() != dir {
		return "", nil //nolint:nilerr // nothing to link
	}
	link := filepath.Join(checkout, dst)
	want, err := filepath.Rel(filepath.Dir(link), filepath.Join(checkout, src))
	if err != nil {
		return "", fmt.Errorf("link %s: %w", link, err)
	}
	if got, readErr := os.Readlink(link); readErr == nil && got == want {
		return "", nil
	}
	if _, statErr := os.Lstat(link); statErr == nil {
		return "", nil
	}
	if err = os.MkdirAll(filepath.Dir(link), stateDirPerm); err != nil {
		return "", fmt.Errorf("create %s: %w", filepath.Dir(link), err)
	}
	if err = os.Symlink(want, link); err != nil {
		return "", fmt.Errorf("link %s: %w", link, err)
	}
	return link, nil
}

func renderOpenCode(
	checkout string, servers []MCPConfig, marketplaces []renderedMarketplace,
) ([]string, error) {
	paths := []any{}
	if info, err := os.Stat(filepath.Join(checkout, agentsSkillsDir)); err == nil &&
		info.IsDir() {
		paths = append(paths, agentsSkillsDir)
	}
	for _, m := range marketplaces {
		for _, s := range m.skills {
			paths = append(paths, s)
		}
	}
	remote := map[string]any{}
	for _, s := range servers {
		remote[s.Name] = map[string]any{keyType: "remote", keyURL: s.URL}
	}
	file := filepath.Join(checkout, "opencode.json")
	if _, statErr := os.Stat(file); statErr != nil && len(remote) == 0 &&
		len(paths) == 0 {
		return nil, nil
	}
	did, err := mergeJSON(file, func(doc map[string]any) {
		if _, ok := doc["$schema"]; !ok {
			doc["$schema"] = "https://opencode.ai/config.json"
		}
		setMembers(doc, "mcp", remote)
		skills, _ := doc["skills"].(map[string]any)
		if skills == nil {
			skills = map[string]any{}
		}
		if len(paths) == 0 {
			delete(skills, "paths")
		} else {
			skills["paths"] = paths
		}
		setMembers(doc, "skills", skills)
	})
	if err != nil || !did {
		return nil, err
	}
	return []string{file}, nil
}

// setMembers makes doc[key] hold exactly want; an empty want drops the key.
func setMembers(doc map[string]any, key string, want map[string]any) {
	if len(want) == 0 {
		delete(doc, key)
		return
	}
	doc[key] = want
}

// mergeJSON applies edit to the JSON object in file (empty when missing) and
// writes it back only when the bytes change, reporting whether they did.
func mergeJSON(file string, edit func(map[string]any)) (bool, error) {
	old, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", file, err)
	}
	doc := map[string]any{}
	if len(bytes.TrimSpace(old)) > 0 {
		if err = json.Unmarshal(old, &doc); err != nil {
			return false, fmt.Errorf("parse %s: %w", file, err)
		}
	}
	edit(doc)
	if len(doc) == 0 && len(old) == 0 {
		return false, nil
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, fmt.Errorf("encode %s: %w", file, err)
	}
	data = append(data, '\n')
	if bytes.Equal(data, old) {
		return false, nil
	}
	if err = os.MkdirAll(filepath.Dir(file), stateDirPerm); err != nil {
		return false, fmt.Errorf("create %s: %w", filepath.Dir(file), err)
	}
	err = os.WriteFile(file, data, renderedPerm) //nolint:gosec // sandbox reads it
	if err != nil {
		return false, fmt.Errorf("write %s: %w", file, err)
	}
	return true, nil
}
