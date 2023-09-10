package skill_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.octolab.org/tact/reminders/internal/skill/skilltest/assert"
	"go.octolab.org/tact/reminders/internal/skill/skilltest/require"

	. "go.octolab.org/tact/reminders/internal/skill"
)

func writeSkill(t *testing.T, dir, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o644))
}

func TestLocations(t *testing.T) {
	root := t.TempDir()
	env := Env{
		Home:      filepath.Join(root, "home"),
		ClaudeDir: filepath.Join(root, "claude"),
		CodexHome: filepath.Join(root, "codex"),
		Cwd:       filepath.Join(root, "repo", "sub"),
	}
	require.NoError(t, os.MkdirAll(filepath.Join(root, "repo", ".git"), 0o755))
	for _, dir := range []string{
		filepath.Join(env.ClaudeDir, "skills", "reminders"),
		filepath.Join(root, "repo", ".claude", "skills", "reminders"),
		filepath.Join(env.Cwd, ".agents", "skills", "reminders"),
		filepath.Join(env.Home, ".agents", "skills", "reminders"),
		filepath.Join(env.CodexHome, "skills", "reminders"),
		filepath.Join(root, "cache", "user", "skills", "reminders"),
		filepath.Join(root, "cache", "here", "skills", "reminders"),
		filepath.Join(root, "cache", "elsewhere", "skills", "reminders"),
		filepath.Join(root, "cache", "other", "skills", "reminders"),
	} {
		writeSkill(t, dir, "x")
	}
	registry := map[string]any{"version": 2, "plugins": map[string]any{
		"reminders@octolab": []map[string]string{
			{"scope": "user", "installPath": filepath.Join(root, "cache", "user")},
			{"scope": "project", "projectPath": filepath.Join(root, "repo"), "installPath": filepath.Join(root, "cache", "here")},
			{"scope": "project", "projectPath": filepath.Join(root, "elsewhere"), "installPath": filepath.Join(root, "cache", "elsewhere")},
		},
		"other@octolab": []map[string]string{{"scope": "user", "installPath": filepath.Join(root, "cache", "other")}},
	}}
	data, err := json.Marshal(registry)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(env.ClaudeDir, "plugins"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.ClaudeDir, "plugins", "installed_plugins.json"), data, 0o644))

	var got [][3]string
	for _, loc := range Locations(env, "reminders", "reminders") {
		rel, err := filepath.Rel(root, loc.Path)
		require.NoError(t, err)
		got = append(got, [3]string{loc.Agent, loc.Scope, rel})
	}
	assert.Equal(t, [][3]string{
		{ClaudeCode, "user", "claude/skills/reminders"},
		{ClaudeCode, "project", "repo/.claude/skills/reminders"},
		{ClaudeCode, "plugin", "cache/here/skills/reminders"},
		{ClaudeCode, "plugin", "cache/user/skills/reminders"},
		{Codex, "user", "home/.agents/skills/reminders"},
		{Codex, "project", "repo/sub/.agents/skills/reminders"},
		{Codex, "legacy", "codex/skills/reminders"},
	}, got)
}

func TestLocations_codexPlugins(t *testing.T) {
	root := t.TempDir()
	env := Env{
		Home:      filepath.Join(root, "home"),
		ClaudeDir: filepath.Join(root, "claude"),
		CodexHome: filepath.Join(root, "codex"),
		Cwd:       filepath.Join(root, "home"),
	}
	cache := filepath.Join(env.CodexHome, "plugins", "cache")
	for _, dir := range []string{
		filepath.Join(cache, "octolab", "reminders", "0.2.1", "skills", "reminders"),
		filepath.Join(cache, "octolab", "reminders", "0.2.10", "skills", "reminders"),
		filepath.Join(cache, "octolab", "reminders", "0.2.2", "skills", "reminders"),
		filepath.Join(cache, "off", "reminders", "0.2.2", "skills", "reminders"),
		filepath.Join(cache, "octolab", "other", "0.1.0", "skills", "reminders"),
	} {
		writeSkill(t, dir, "x")
	}
	config := `model = "gpt"

[marketplaces.octolab]
source_type = "git"
source = "https://github.com/octolab/skills.git"

[plugins]
auto_update = true

[plugins."reminders@octolab"]

[plugins."reminders@off"]
enabled = false

[plugins."reminders@missing"]
enabled = true

[plugins."reminders@.."]
enabled = true

[plugins."other@octolab"]
enabled = true
`
	require.NoError(t, os.MkdirAll(env.CodexHome, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.CodexHome, "config.toml"), []byte(config), 0o644))
	writeSkill(t, filepath.Join(env.CodexHome, "plugins", "reminders", "0.9.0", "skills", "reminders"), "x")

	locations := Locations(env, "reminders", "reminders")
	require.Len(t, locations, 1, "only the enabled plugin named like the skill, in the version Codex loads")
	assert.Equal(t, Location{
		Agent:        Codex,
		Skill:        "reminders",
		Scope:        "plugin",
		Path:         filepath.Join(cache, "octolab", "reminders", "0.2.10", "skills", "reminders"),
		Plugin:       "reminders@octolab",
		PluginSkills: []string{"reminders"},
	}, locations[0], "a table without enabled is enabled; a non-table value and a dot marketplace are skipped")

	require.NoError(t, os.WriteFile(filepath.Join(env.CodexHome, "config.toml"), []byte("not = [toml"), 0o644))
	assert.Empty(t, Locations(env, "reminders", "reminders"), "an unreadable config lists no plugin")
}

// The plugin of the tool holds every skill of the tool: an extra skill is
// found in it by the tool's name, not by its own.
func TestLocations_extraSkill(t *testing.T) {
	root := t.TempDir()
	env := Env{
		Home:      filepath.Join(root, "home"),
		ClaudeDir: filepath.Join(root, "claude"),
		CodexHome: filepath.Join(root, "codex"),
		Cwd:       filepath.Join(root, "home"),
	}
	claude := filepath.Join(root, "cache", "claude")
	codex := filepath.Join(env.CodexHome, "plugins", "cache", "octolab", "reminders", "0.6.0")
	for _, dir := range []string{
		filepath.Join(claude, "skills", "reminders"),
		filepath.Join(claude, "skills", "sync"),
		filepath.Join(codex, "skills", "reminders"),
		filepath.Join(root, "cache", "sync", "skills", "sync"),
		filepath.Join(env.Home, ".agents", "skills", "sync"),
	} {
		writeSkill(t, dir, "x")
	}
	data, err := json.Marshal(map[string]any{"plugins": map[string]any{
		"reminders@octolab": []map[string]string{{"scope": "user", "installPath": claude}},
		"sync@octolab":      []map[string]string{{"scope": "user", "installPath": filepath.Join(root, "cache", "sync")}},
	}})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(env.ClaudeDir, "plugins"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.ClaudeDir, "plugins", "installed_plugins.json"), data, 0o644))
	require.NoError(t, os.MkdirAll(env.CodexHome, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.CodexHome, "config.toml"), []byte("[plugins.\"reminders@octolab\"]\n"), 0o644))

	assert.Equal(t, []Plugin{
		{Agent: ClaudeCode, ID: "reminders@octolab", Path: claude, Skills: []string{"reminders", "sync"}},
		{Agent: Codex, ID: "reminders@octolab", Path: codex, Skills: []string{"reminders"}},
	}, Plugins(env, "reminders"))

	var got [][3]string
	for _, loc := range Locations(env, "reminders", "sync") {
		got = append(got, [3]string{loc.Agent, loc.Scope, loc.Plugin})
	}
	assert.Equal(t, [][3]string{
		{ClaudeCode, "plugin", "reminders@octolab"},
		{Codex, "user", ""},
	}, got, "a plugin named like the skill is another tool's; the Codex plugin has no sync")
}

func TestOfTool(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sync")
	assert.False(t, OfTool(dir, "reminders"), "a missing directory")
	writeSkill(t, dir, "---\nname: sync\nmetadata:\n  tool: other\n---\n")
	assert.False(t, OfTool(dir, "reminders"), "another tool's skill")
	writeSkill(t, dir, "---\nname: sync\nmetadata:\n  tool: reminders\n---\n")
	assert.True(t, OfTool(dir, "reminders"), "the tool's skill from any installer")
	writeSkill(t, dir, "no frontmatter")
	assert.False(t, OfTool(dir, "reminders"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, MarkerFile), []byte("{}"), 0o644))
	assert.True(t, OfTool(dir, "reminders"), "a copy remindersctl installed")
}

func TestLocations_home(t *testing.T) {
	home := t.TempDir()
	env := Env{Home: home, ClaudeDir: filepath.Join(home, ".claude"), CodexHome: filepath.Join(home, ".codex"), Cwd: home}
	writeSkill(t, filepath.Join(home, ".claude", "skills", "reminders"), "x")
	locations := Locations(env, "reminders", "reminders")
	require.Len(t, locations, 1)
	assert.Equal(t, "user", locations[0].Scope)
}

func TestInspect(t *testing.T) {
	v1, m1 := release(t, "0.2.0", skillMD)
	dir := filepath.Join(t.TempDir(), "reminders")
	_, err := Export(v1, dir, m1, false)
	require.NoError(t, err)
	loc := Location{Agent: ClaudeCode, Scope: "user", Path: dir}

	c := Inspect(loc, m1.Digest, "0.2.3")
	assert.Equal(t, "0.2.0", c.Version)
	assert.Equal(t, ">=0.2.0 <0.3.0", c.Range)
	assert.Equal(t, "exact", c.ReleaseMatch)
	assert.Equal(t, "compatible", c.Compatibility)
	assert.Equal(t, "intact", c.Integrity)
	assert.Equal(t, "reminders", c.Ownership)

	assert.Equal(t, "incompatible", Inspect(loc, m1.Digest, "0.3.0").Compatibility)
	assert.Equal(t, "unknown", Inspect(loc, m1.Digest, "dev").Compatibility)
	// A binary built from an untagged commit has a pseudo-version: its
	// compatibility is unknown, inside the range or outside it.
	for _, pseudo := range []string{
		"v0.2.1-0.20261125120000-1848546abcde",
		"v0.3.1-0.20261125120000-1848546abcde",
		"v0.0.0-20261125120000-1848546abcde",
		"v0.3.0-rc1.0.20261125120000-1848546abcde",
	} {
		assert.Equal(t, "unknown", Inspect(loc, m1.Digest, pseudo).Compatibility, pseudo)
	}
	// A prerelease tag keeps the range check.
	assert.Equal(t, "incompatible", Inspect(loc, m1.Digest, "v0.3.0-rc1").Compatibility)
	rc, mrc := release(t, "0.3.0-rc1", strings.NewReplacer(`"0.2.0"`, `"0.3.0-rc1"`, `">=0.2.0 <0.3.0"`, `"=0.3.0-rc1"`).Replace(skillMD))
	rcDir := filepath.Join(t.TempDir(), "reminders")
	_, err = Export(rc, rcDir, mrc, false)
	require.NoError(t, err)
	rcLoc := Location{Agent: ClaudeCode, Scope: "user", Path: rcDir}
	assert.Equal(t, "compatible", Inspect(rcLoc, mrc.Digest, "v0.3.0-rc1").Compatibility)
	assert.Equal(t, "incompatible", Inspect(rcLoc, mrc.Digest, "v0.3.0-rc2").Compatibility)
	assert.Equal(t, "different", Inspect(loc, "sha256:other", "0.2.0").ReleaseMatch)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "references", "a.md"), []byte("b"), 0o644))
	assert.Equal(t, "modified", Inspect(loc, m1.Digest, "0.2.0").Integrity)

	link := filepath.Join(t.TempDir(), "reminders")
	require.NoError(t, os.Symlink(dir, link))
	c = Inspect(Location{Agent: Codex, Scope: "user", Path: link}, m1.Digest, "0.2.0")
	assert.True(t, c.Symlink)
	assert.Equal(t, "external", c.Ownership)
	assert.Equal(t, "unknown", c.Integrity)

	foreign := filepath.Join(t.TempDir(), "reminders")
	writeSkill(t, foreign, "no frontmatter")
	c = Inspect(Location{Agent: Codex, Scope: "user", Path: foreign}, m1.Digest, "0.2.0")
	assert.Equal(t, "external", c.Ownership)
	assert.Equal(t, "unknown", c.Compatibility)
	assert.Empty(t, c.Version)
}

func TestEnv_Dir(t *testing.T) {
	env := Env{Home: "/h", ClaudeDir: "/c", CodexHome: "/x", Cwd: "/p"}
	assert.Equal(t, "/c/skills/reminders", env.Dir(ClaudeCode, "reminders", false))
	assert.Equal(t, "/p/.claude/skills/reminders", env.Dir(ClaudeCode, "reminders", true))
	assert.Equal(t, "/h/.agents/skills/reminders", env.Dir(Codex, "reminders", false))
	assert.Equal(t, "/p/.agents/skills/reminders", env.Dir(Codex, "reminders", true))
}
