package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.octolab.org/tact/reminders/internal/buildinfo"
	"go.octolab.org/tact/reminders/internal/skill"
	"go.octolab.org/tact/reminders/internal/skill/skilltest/assert"
	"go.octolab.org/tact/reminders/internal/skill/skilltest/require"
	"go.octolab.org/tact/reminders/skills"
)

// cli runs remindersctl with the arguments and returns what it printed.
func cli(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(context.Background(), args, &out, &bytes.Buffer{})
	return out.String(), err
}

// code is the exit code main resolves err to.
func code(err error) int {
	if err == nil {
		return 0
	}
	return exitCode(err)
}

// sandbox points every agent directory into a temporary home.
func sandbox(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Chdir(t.TempDir())
	return home
}

func TestSkill_offline(t *testing.T) {
	// No service is needed, even at an address that does not parse.
	sandbox(t)
	t.Setenv("REMINDERS_URL", "::not a url")
	out, err := cli(t, "skill", "show")
	require.NoError(t, err)
	assert.Contains(t, out, "name: cli")

	out, err = cli(t, "--json", "skill", "show", "--file", "SKILL.md", "--skill", "sync")
	require.NoError(t, err)
	assert.Contains(t, out, "remindersctl sync import")

	_, err = cli(t, "skill", "show", "--file", "missing.md")
	assert.Equal(t, 2, code(err))

	out, err = cli(t, "skill", "show", "--skill", "sync")
	require.NoError(t, err)
	assert.Contains(t, out, "name: sync")
	for _, cmd := range [][]string{{"show"}, {"info"}, {"install", "--agent", "codex"}, {"status"}, {"export", "-o", "x"}} {
		_, err = cli(t, append(append([]string{"skill"}, cmd...), "--skill", "bogus")...)
		assert.Equal(t, 2, code(err), "an unknown skill is a usage error: %v", cmd)
	}

	_, err = cli(t, "skill", "install")
	assert.Equal(t, 2, code(err), "a missing required flag is a usage error")
	_, err = cli(t, "skill", "bogus")
	assert.Equal(t, 2, code(err))
}

// records decodes one JSON object per line.
func records[T any](t *testing.T, out string) []T {
	t.Helper()
	var list []T
	for _, line := range bytes.Split(bytes.TrimSpace([]byte(out)), []byte("\n")) {
		var v T
		require.NoError(t, json.Unmarshal(line, &v))
		list = append(list, v)
	}
	return list
}

func TestSkill_info(t *testing.T) {
	out, err := cli(t, "skill", "info", "--json")
	require.NoError(t, err)
	infos := records[map[string]string](t, out)
	require.Len(t, infos, len(skills.Names), "one object per skill")
	for i, info := range infos {
		digest, err := skill.Digest(skills.All()[i])
		require.NoError(t, err)
		assert.Equal(t, skills.Names[i], info["name"])
		assert.Equal(t, digest, info["digest"])
		assert.Equal(t, skill.DigestAlgorithm, info["digest_algorithm"])
		version, ok := skill.ParseVersion(info["version"])
		require.True(t, ok, info["version"])
		// A stable release declares >=X.Y.Z <..., a prerelease exactly =X.Y.Z-rcN.
		assert.NoError(t, skill.CheckRange(version, info["tool_version_range"]))
	}

	out, err = cli(t, "skill", "info", "--skill", "sync")
	require.NoError(t, err)
	assert.Contains(t, out, "sync skill:")
	assert.NotContains(t, out, "cli skill:")
	assert.Contains(t, out, "binary:")
}

func TestSkill_export(t *testing.T) {
	sandbox(t)
	out, err := cli(t, "skill", "export", "-o", "skills")
	require.NoError(t, err)
	for _, name := range skills.Names {
		assert.Contains(t, out, "installed the "+name+" skill")
		got, err := skill.CopyDigest(os.DirFS(filepath.Join("skills", name)))
		require.NoError(t, err)
		want, err := skill.Digest(skills.Skill(name))
		require.NoError(t, err)
		assert.Equal(t, want, got, name)
	}
	out, err = cli(t, "skill", "export", "-o", "one", "--skill", "sync")
	require.NoError(t, err)
	assert.Contains(t, out, filepath.Join("one", "sync"))
	assert.NoDirExists(t, filepath.Join("one", "cli"))

	// -o of an earlier release named the skill's own folder: a copy there is
	// refused, not filled with more skills.
	copyDir := filepath.Join("skills", "cli")
	before, err := skill.CopyDigest(os.DirFS(copyDir))
	require.NoError(t, err)
	out, err = cli(t, "skill", "export", "-o", copyDir, "--replace")
	assert.Equal(t, 1, code(err))
	assert.ErrorContains(t, err, "holds a skill itself; pass the directory that holds the skills instead")
	assert.NoDirExists(t, filepath.Join(copyDir, "cli"))
	after, err := skill.CopyDigest(os.DirFS(copyDir))
	require.NoError(t, err)
	assert.Equal(t, before, after)
	require.NoError(t, os.Remove(filepath.Join(copyDir, "SKILL.md")))
	_, err = cli(t, "skill", "export", "-o", copyDir)
	assert.ErrorContains(t, err, "holds a skill itself", "the marker alone marks a copy")
	assert.Empty(t, out)
}

func TestSkill_installAndStatus(t *testing.T) {
	home := sandbox(t)

	_, err := cli(t, "skill", "status", "--agent", "codex")
	assert.Equal(t, 1, code(err), "a requested agent without a copy fails")

	out, err := cli(t, "skill", "install", "--agent", "claude-code,codex")
	require.NoError(t, err)
	assert.Contains(t, out, filepath.Join(home, ".claude", "skills", "cli"))
	assert.Contains(t, out, filepath.Join(home, ".agents", "skills", "cli"))

	out, err = cli(t, "skill", "install", "--agent", "codex")
	require.NoError(t, err)
	assert.Contains(t, out, "already holds")

	out, err = cli(t, "skill", "status", "--json", "--exact")
	require.NoError(t, err)
	copies := records[skill.Copy](t, out)
	require.Len(t, copies, 2*len(skills.Names), "every skill for both agents")
	for _, c := range copies {
		assert.Equal(t, "exact", c.ReleaseMatch)
		assert.Equal(t, "intact", c.Integrity)
		assert.Equal(t, "reminders", c.Ownership)
		assert.Equal(t, "user", c.Scope)
	}
	out, err = cli(t, "skill", "status", "--json", "--skill", "sync")
	require.NoError(t, err)
	assert.Len(t, records[skill.Copy](t, out), 2)

	_, err = cli(t, "skill", "install", "--agent", "claude-code", "--project")
	require.NoError(t, err)
	out, err = cli(t, "skill", "status", "--agent", "claude-code")
	require.NoError(t, err)
	assert.Contains(t, out, "Claude Code loads 2 copies")

	_, err = cli(t, "skill", "install", "--agent", "cursor")
	assert.Equal(t, 2, code(err))
}

// A binary built from an untagged commit reports a pseudo-version: the
// compatibility of its copies is unknown, and status does not fail on it.
func TestSkill_statusPseudoVersion(t *testing.T) {
	sandbox(t)
	original := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = original })
	buildinfo.Version = "v0.5.1-0.20261125120000-1848546abcde"

	_, err := cli(t, "skill", "install", "--agent", "claude-code")
	require.NoError(t, err)
	out, err := cli(t, "skill", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "compatibility unknown, same as this release")
	assert.NotContains(t, out, "incompatible")
	assert.NotContains(t, out, "--replace")

	_, err = cli(t, "skill", "status", "--exact", "--agent", "claude-code,codex")
	assert.Equal(t, 1, code(err), "a missing copy for --agent still fails")
}

// A release binary carries its version in buildinfo.Version, as GoReleaser
// sets it: the skills of the same release are compatible with it, a copy
// from an older minor release is not.
func TestSkill_statusReleaseVersion(t *testing.T) {
	sandbox(t)
	original := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = original })
	main, err := loadBundle(skills.CLI())
	require.NoError(t, err)
	buildinfo.Version = "v" + main.version

	_, err = cli(t, "skill", "install", "--agent", "claude-code")
	require.NoError(t, err)
	out, err := cli(t, "skill", "status", "--agent", "claude-code", "--exact")
	require.NoError(t, err)
	assert.Contains(t, out, "remindersctl v"+main.version+" ships the cli skill "+main.version)
	assert.Contains(t, out, "compatible with this binary, same as this release, installed by remindersctl, intact")

	v, ok := skill.ParseVersion(main.version)
	require.True(t, ok)
	buildinfo.Version = fmt.Sprintf("v%d.%d.0", v.Major+1, v.Minor+1)
	out, err = cli(t, "skill", "status", "--agent", "claude-code")
	assert.Equal(t, 1, code(err))
	assert.ErrorContains(t, err, "is incompatible with this binary")
	assert.Contains(t, out, "update it: remindersctl skill install --agent claude-code --replace")
}

// plugin unpacks the named skills of this binary into a plugin directory,
// as the catalog lays them out.
func plugin(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		target := filepath.Join(dir, "skills", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.CopyFS(target, skills.Skill(name)))
	}
}

func TestSkill_statusCodexPlugin(t *testing.T) {
	home := sandbox(t)
	codex := filepath.Join(home, ".codex")
	dir := filepath.Join(codex, "plugins", "cache", "octolab", "reminders", "0.2.2")
	plugin(t, dir, skills.Names...)
	require.NoError(t, os.WriteFile(filepath.Join(codex, "config.toml"),
		[]byte("[plugins.\"reminders@octolab\"]\nenabled = true\n"), 0o644))

	out, err := cli(t, "skill", "status", "--agent", "codex", "--exact")
	require.NoError(t, err, "the plugin copies are the agent's copies")
	assert.Contains(t, out, "Codex plugin: reminders@octolab ~/.codex/plugins/cache/octolab/reminders/0.2.2/skills/cli")
	assert.Contains(t, out, "Codex plugin: reminders@octolab ~/.codex/plugins/cache/octolab/reminders/0.2.2/skills/sync")
	assert.Contains(t, out, "same as this release, installed by another tool")
	assert.NotContains(t, out, "holds no")

	_, err = cli(t, "skill", "install", "--agent", "codex", "--skill", "cli")
	require.NoError(t, err)
	out, err = cli(t, "skill", "status", "--agent", "codex")
	require.NoError(t, err)
	assert.Contains(t, out, "Codex loads 2 copies of the cli skill")
	assert.NotContains(t, out, "copies of the sync skill")
}

// A plugin of an earlier release holds the cli skill alone: only
// --exact fails on it.
func TestSkill_statusPluginWithoutSync(t *testing.T) {
	for _, agent := range []string{"claude-code", "codex"} {
		t.Run(agent, func(t *testing.T) {
			home := sandbox(t)
			var dir string
			if agent == "codex" {
				dir = filepath.Join(home, ".codex", "plugins", "cache", "octolab", "reminders", "0.5.2")
				require.NoError(t, os.MkdirAll(filepath.Join(home, ".codex"), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(home, ".codex", "config.toml"),
					[]byte("[plugins.\"reminders@octolab\"]\n"), 0o644))
			} else {
				dir = filepath.Join(home, ".claude", "plugins", "cache", "octolab", "reminders", "0.5.2")
				claudePlugin(t, home, dir)
			}
			plugin(t, dir, "cli")

			out, err := cli(t, "skill", "status", "--agent", agent)
			require.NoError(t, err, "a plugin without the sync skill is a note")
			assert.Regexp(t, `plugin reminders@octolab holds no sync skill; update the plugin with (Claude Code|Codex)'s plugin manager`, out)
			assert.NotContains(t, out, "has no copy of the sync skill", "the plugin note covers it")

			_, err = cli(t, "skill", "status", "--agent", agent, "--exact")
			assert.Equal(t, 1, code(err), "the plugin must hold every skill of the binary")
			assert.ErrorContains(t, err, "holds no sync skill")

			_, err = cli(t, "skill", "status", "--agent", agent, "--exact", "--skill", "cli")
			assert.ErrorContains(t, err, "holds no sync skill", "--skill does not narrow what a plugin must hold")

			_, err = cli(t, "skill", "status", "--agent", agent, "--skill", "sync")
			assert.Equal(t, 1, code(err), "a skill named by --skill must have a copy")
		})
	}
}

func TestSkill_statusClaudePlugin(t *testing.T) {
	home := sandbox(t)
	dir := filepath.Join(home, ".claude", "plugins", "cache", "octolab", "reminders", "0.6.0")
	claudePlugin(t, home, dir)
	plugin(t, dir, skills.Names...)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "skills", "extra"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skills", "extra", "SKILL.md"), []byte("x"), 0o644))

	out, err := cli(t, "skill", "status", "--agent", "claude-code")
	require.NoError(t, err)
	assert.Contains(t, out, "Claude Code plugin: reminders@octolab ~/.claude/plugins/cache/octolab/reminders/0.6.0/skills/sync")
	assert.Contains(t, out, "Claude Code plugin reminders@octolab holds the extra skill, which this binary does not ship.")

	_, err = cli(t, "skill", "status", "--agent", "claude-code", "--exact")
	assert.ErrorContains(t, err, "holds the extra skill", "a plugin holds exactly the skills of the binary")

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "skills", "extra")))
	out, err = cli(t, "skill", "status", "--agent", "claude-code", "--exact", "--json")
	require.NoError(t, err)
	for _, c := range records[skill.Copy](t, out) {
		assert.Equal(t, "plugin", c.Scope)
		assert.Equal(t, skills.Names, c.PluginSkills)
	}
}

// claudePlugin registers a user plugin reminders@octolab installed in dir.
func claudePlugin(t *testing.T, home, dir string) {
	t.Helper()
	registry := filepath.Join(home, ".claude", "plugins", "installed_plugins.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(registry), 0o755))
	data, err := json.Marshal(map[string]any{"version": 2, "plugins": map[string]any{
		"reminders@octolab": []map[string]string{{"scope": "user", "installPath": dir}},
	}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(registry, data, 0o644))
}

// A sync skill of another tool is left alone and not checked.
func TestSkill_foreignSync(t *testing.T) {
	home := sandbox(t)
	foreign := filepath.Join(home, ".claude", "skills", "sync")
	require.NoError(t, os.MkdirAll(foreign, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(foreign, "SKILL.md"),
		[]byte("---\nname: sync\ndescription: Another sync.\n---\n"), 0o644))

	out, err := cli(t, "skill", "install", "--agent", "claude-code")
	require.NoError(t, err, "a foreign sync is skipped")
	assert.Contains(t, out, "left "+foreign+" alone: it holds a sync skill of another tool")
	assert.Contains(t, out, "installed the cli skill")
	assert.Contains(t, out, "/cli in Claude Code")
	assert.NotContains(t, out, "/sync in")

	out, err = cli(t, "skill", "install", "--agent", "claude-code", "--skill", "sync")
	assert.Equal(t, 1, code(err), "a sync named by --skill is refused")
	assert.Contains(t, out, "was not installed by remindersctl")

	out, err = cli(t, "skill", "status", "--agent", "claude-code", "--exact")
	require.NoError(t, err, "the foreign sync is not a copy")
	assert.Contains(t, out, "Claude Code user: ~/.claude/skills/sync\n  a sync skill of another tool, not checked")
	assert.NotContains(t, out, "has no copy of the sync skill")
	out, err = cli(t, "skill", "status", "--json")
	require.NoError(t, err)
	assert.Len(t, records[skill.Copy](t, out), 1)

	// A missing sync next to the cli skill is a note.
	require.NoError(t, os.RemoveAll(foreign))
	out, err = cli(t, "skill", "status", "--agent", "claude-code", "--exact")
	require.NoError(t, err)
	assert.Contains(t, out, "Claude Code has no copy of the sync skill; add it: remindersctl skill install --agent claude-code --skill sync")
}

// The closing hint names, per agent of the run, only the skills it can load.
func TestSkill_installHint(t *testing.T) {
	const hint = "Start a new agent session to load the skills: "

	home := sandbox(t)
	out, err := cli(t, "skill", "install", "--agent", "codex", "--project")
	require.NoError(t, err)
	assert.Contains(t, out, hint+"$cli and $sync in Codex.\n")
	assert.NotContains(t, out, "Claude Code")

	out, err = cli(t, "skill", "install", "--agent", "claude-code", "--project")
	require.NoError(t, err)
	assert.Contains(t, out, hint+"/cli and /sync in Claude Code.\n")
	assert.NotContains(t, out, "Codex")

	foreign := filepath.Join(home, ".claude", "skills", "sync")
	require.NoError(t, os.MkdirAll(foreign, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(foreign, "SKILL.md"),
		[]byte("---\nname: sync\n---\n"), 0o644))
	out, err = cli(t, "skill", "install", "--agent", "claude-code,codex")
	require.NoError(t, err)
	assert.Contains(t, out, "left "+foreign+" alone")
	assert.Contains(t, out, hint+"/cli in Claude Code, $cli and $sync in Codex.\n")

	out, err = cli(t, "skill", "install", "--agent", "codex,claude-code", "--skill", "cli")
	require.NoError(t, err, "copies found in place are named too")
	assert.Contains(t, out, "already holds")
	assert.Contains(t, out, hint+"$cli in Codex, /cli in Claude Code.\n")
}

func TestSkill_statusAmbiguousCodexPlugin(t *testing.T) {
	home := sandbox(t)
	codex := filepath.Join(home, ".codex")
	for _, version := range []string{"1.9.0", "1.10.0", "1.11x"} {
		dir := filepath.Join(codex, "plugins", "cache", "octolab", "reminders", version, "skills", "cli")
		require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o755))
		require.NoError(t, os.CopyFS(dir, skills.CLI()))
	}
	require.NoError(t, os.WriteFile(filepath.Join(codex, "config.toml"),
		[]byte("[plugins.\"reminders@octolab\"]\n"), 0o644))

	out, err := cli(t, "skill", "status", "--agent", "codex", "--skill", "cli")
	require.NoError(t, err, "without --exact an ambiguous copy is only reported")
	assert.Contains(t, out, "Codex plugin: reminders@octolab")
	assert.Contains(t, out, "match with this release unknown")
	assert.Contains(t, out, "Codex's pick among 1.10.0, 1.11x, 1.9.0 depends on the order on disk; remove the stale ones")

	_, err = cli(t, "skill", "status", "--agent", "codex", "--exact", "--skill", "cli")
	assert.Equal(t, 1, code(err), "an ambiguous copy is never an exact match")

	out, err = cli(t, "skill", "status", "--agent", "codex", "--json", "--skill", "cli")
	require.NoError(t, err)
	var c skill.Copy
	require.NoError(t, json.Unmarshal([]byte(out), &c))
	assert.Equal(t, []string{"1.10.0", "1.11x", "1.9.0"}, c.AmbiguousVersions)
	assert.Equal(t, "unknown", c.ReleaseMatch)
}

func TestSkill_statusAmbiguousCodexPluginWithoutCopy(t *testing.T) {
	home := sandbox(t)
	codex := filepath.Join(home, ".codex")
	cache := filepath.Join(codex, "plugins", "cache", "octolab", "reminders")
	for _, version := range []string{"1.10.0", "1.11x"} {
		dir := filepath.Join(cache, version, "skills", "cli")
		require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o755))
		require.NoError(t, os.CopyFS(dir, skills.CLI()))
	}
	// The pick of the cycle holds no skill at all.
	require.NoError(t, os.MkdirAll(filepath.Join(cache, "1.9.0"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(codex, "config.toml"),
		[]byte("[plugins.\"reminders@octolab\"]\n"), 0o644))
	_, err := cli(t, "skill", "install", "--agent", "codex")
	require.NoError(t, err)

	out, err := cli(t, "skill", "status", "--agent", "codex", "--json", "--skill", "cli")
	require.NoError(t, err)
	var plugin *skill.Copy
	for _, line := range bytes.Split(bytes.TrimSpace([]byte(out)), []byte("\n")) {
		var c skill.Copy
		require.NoError(t, json.Unmarshal(line, &c))
		if c.Scope == "plugin" {
			plugin = &c
		}
	}
	require.NotNil(t, plugin, "the ambiguous plugin stays listed without a copy")
	assert.Equal(t, filepath.Join(cache, "1.9.0", "skills", "cli"), plugin.Path)
	assert.Equal(t, []string{"1.10.0", "1.11x", "1.9.0"}, plugin.AmbiguousVersions)

	out, err = cli(t, "skill", "status", "--agent", "codex", "--exact", "--skill", "cli")
	assert.Equal(t, 1, code(err), "an exact user copy does not hide the ambiguity")
	assert.Contains(t, out, "unreadable SKILL.md")
	assert.Contains(t, out, "depends on the order on disk")
}

func TestHelpListsSkill(t *testing.T) {
	out, err := cli(t, "help")
	require.NoError(t, err)
	assert.Regexp(t, `(?m)^skill show\|info\|export\|install\|status\s`, out)
	out, err = cli(t, "skill", "--help")
	require.NoError(t, err)
	for _, sub := range []string{"show", "info", "export", "install", "status"} {
		assert.Regexp(t, `(?m)^`+sub+`\s`, out)
	}
}

// TestSkillCommands keeps the skills in step with the CLI: every remindersctl
// command line in their code, fenced or inline, names a command and
// subcommand that remindersctl --help lists, and only flags that the global
// help or the command's own --help shows. Nothing contacts a service.
func TestSkillCommands(t *testing.T) {
	global, err := cli(t, "help")
	require.NoError(t, err)
	commands := helpCommands(global)
	for _, name := range []string{"list", "create", "complete", "reopen", "sync", "skill", "mcp"} {
		_, ok := commands[name]
		require.True(t, ok, "help lists no %s command", name)
	}

	lines := skillCommandLines(t)
	require.NotEmpty(t, lines)
	for _, line := range lines {
		words, err := shellWords(line.text)
		require.NoError(t, err, "%s: %s", line.at, line.text)
		args := words[1:]
		// Global options precede the command.
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			if args[0] == "--url" {
				args = args[1:]
			}
			args = args[1:]
		}
		if len(args) == 0 {
			continue
		}
		subs, ok := commands[args[0]]
		if !assert.True(t, ok, "%s: %s: remindersctl --help lists no %s command", line.at, line.text, args[0]) {
			continue
		}
		path := args[:1]
		if len(subs) > 0 && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			if !assert.Contains(t, subs, args[1], "%s: %s: no %s %s command", line.at, line.text, args[0], args[1]) {
				continue
			}
			path = args[:2]
		}
		var out, stderr bytes.Buffer
		_ = run(context.Background(), slices.Concat([]string{"--url", "http://127.0.0.1:1"}, path, []string{"--help"}), &out, &stderr)
		known := global + "\n" + out.String() + "\n" + stderr.String()
		for _, arg := range args[len(path):] {
			// Every command accepts --help.
			if !strings.HasPrefix(arg, "-") || arg == "-" || arg == "-h" || arg == "--help" {
				continue
			}
			name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
			mentioned := regexp.MustCompile(`(^|[\s\[(|,])--?` + regexp.QuoteMeta(name) + `\b`)
			assert.True(t, mentioned.MatchString(known), "%s: %s: no flag %s in the help of %s",
				line.at, line.text, arg, strings.Join(path, " "))
		}
	}
}

// helpCommands reads the command list of remindersctl --help: each line of
// its first block names a command, alternatives after a lone |, and a
// command's subcommands as a|b in the next word.
func helpCommands(help string) map[string][]string {
	commands := make(map[string][]string)
	blocks := strings.Split(help, "\n\n")
	if len(blocks) < 2 {
		return commands
	}
	for _, line := range strings.Split(blocks[1], "\n") {
		if line == "" || line[0] == ' ' {
			continue
		}
		fields := strings.Fields(line)
		var subs []string
		if len(fields) > 1 && strings.Contains(fields[1], "|") && !strings.HasPrefix(fields[1], "-") {
			subs = strings.Split(fields[1], "|")
		}
		commands[fields[0]] = subs
		for i, field := range fields {
			if field == "|" && i+1 < len(fields) {
				commands[fields[i+1]] = nil
			}
		}
	}
	return commands
}

type commandLine struct{ at, text string }

var inlineCommand = regexp.MustCompile("`(remindersctl\\s[^`]*)`")

// skillCommandLines collects the remindersctl command lines of every
// Markdown file of the skills: fenced lines joined at a trailing backslash,
// and inline code spans, which may wrap.
func skillCommandLines(t *testing.T) []commandLine {
	t.Helper()
	var list []commandLine
	for i, fsys := range skills.All() {
		files, err := skill.Files(fsys)
		require.NoError(t, err)
		for _, name := range files {
			if !strings.HasSuffix(name, ".md") {
				continue
			}
			data, err := fs.ReadFile(fsys, name)
			require.NoError(t, err)
			at := skills.Names[i] + "/" + name
			var (
				fence   bool
				pending string
				start   int
				prose   strings.Builder
			)
			for n, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "```") {
					fence = !fence
					continue
				}
				if !fence {
					prose.WriteString(line + "\n")
					continue
				}
				if pending == "" {
					start = n + 1
				}
				pending += strings.TrimSpace(line)
				if strings.HasSuffix(pending, `\`) {
					pending = strings.TrimSpace(strings.TrimSuffix(pending, `\`)) + " "
					continue
				}
				if strings.HasPrefix(pending, "remindersctl ") {
					list = append(list, commandLine{fmt.Sprintf("%s:%d", at, start), pending})
				}
				pending = ""
			}
			for _, m := range inlineCommand.FindAllStringSubmatch(prose.String(), -1) {
				list = append(list, commandLine{at, strings.Join(strings.Fields(m[1]), " ")})
			}
		}
	}
	return list
}

// shellWords splits a command line like a POSIX shell, up to the first
// unquoted pipe, redirection or command separator.
func shellWords(s string) ([]string, error) {
	var (
		words []string
		word  strings.Builder
		quote rune
		have  bool
	)
	for i := 0; i < len(s); i++ {
		c := rune(s[i])
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
				continue
			}
			word.WriteRune(c)
		case c == '\'' || c == '"':
			quote, have = c, true
		case c == '\\' && i+1 < len(s):
			i++
			word.WriteByte(s[i])
			have = true
		case c == ' ' || c == '\t':
			if have {
				words = append(words, word.String())
				word.Reset()
				have = false
			}
		case strings.ContainsRune("|&;<>", c):
			i = len(s)
		default:
			word.WriteRune(c)
			have = true
		}
	}
	if quote != 0 {
		return nil, io.ErrUnexpectedEOF
	}
	if have {
		words = append(words, word.String())
	}
	return words, nil
}

func TestSkillRename(t *testing.T) {
	home := sandbox(t)
	root := filepath.Join(home, ".agents", "skills")
	put := func(name, tool string) string {
		dir := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(dir, 0o755))
		path := filepath.Join(dir, "SKILL.md")
		text := "---\nname: " + name + "\nmetadata:\n  tool: " + tool + "\n---\nlocal edits"
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		t.Cleanup(func() {
			got, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, text, string(got))
		})
		return dir
	}
	old := put("reminders", "reminders")
	put("cli", "maintainer")
	out, err := cli(t, "skill", "install", "--agent", "codex", "--replace")
	assert.Equal(t, 1, code(err))
	assert.Contains(t, out, "old reminders skill at "+old)
	assert.Contains(t, out, "was not installed by remindersctl")
	out, err = cli(t, "skill", "status", "--agent", "codex", "--exact")
	assert.Equal(t, 1, code(err))
	assert.Contains(t, out, "a cli skill of another tool")
	assert.Contains(t, out, "old reminders skill at "+old)
	out, err = cli(t, "skill", "status", "--agent", "codex", "--json", "--skill", "cli")
	assert.Equal(t, 1, code(err))
	assert.Empty(t, out)
	out, err = cli(t, "skill", "status", "--agent", "codex", "--skill", "sync")
	require.NoError(t, err)
	assert.NotContains(t, out, "old reminders skill")
}
