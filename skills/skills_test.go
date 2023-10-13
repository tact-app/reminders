package skills_test

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"go.octolab.org/tact/reminders/internal/skill"
	"go.octolab.org/tact/reminders/internal/skill/skilltest/assert"
	"go.octolab.org/tact/reminders/internal/skill/skilltest/require"
	"go.octolab.org/tact/reminders/skills"
)

// tool is metadata.tool of every skill and the name of the catalog plugin.
const tool = "reminders"

func TestSkill(t *testing.T) {
	for _, name := range skills.Names {
		for _, err := range skill.Check(tool, name, os.DirFS(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestEmbedded makes sure the binary carries every skill of this directory,
// the main one first, and every file of each.
func TestEmbedded(t *testing.T) {
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	var found []string
	for _, e := range entries {
		if _, err := os.Stat(e.Name() + "/SKILL.md"); err == nil {
			found = append(found, e.Name())
		}
	}
	assert.ElementsMatch(t, found, skills.Names)
	assert.Equal(t, []string{"cli", "sync"}, skills.Names)
	for i, name := range skills.Names {
		want, err := skill.Digest(os.DirFS(name))
		require.NoError(t, err, name)
		got, err := skill.Digest(skills.All()[i])
		require.NoError(t, err, name)
		assert.Equal(t, want, got, name)
	}
}

// TestPayload keeps build products out of the skills: skill.Files already
// refuses dotfiles and symbolic links, and the binary would leave out what
// starts with an underscore.
func TestPayload(t *testing.T) {
	for _, name := range skills.Names {
		files, err := skill.Files(os.DirFS(name))
		require.NoError(t, err, name)
		for _, file := range files {
			for _, part := range strings.Split(file, "/") {
				if strings.HasPrefix(part, "_") || strings.HasSuffix(part, ".pyc") {
					t.Errorf("%s/%s: build products such as __pycache__ are not part of a skill", name, file)
				}
			}
		}
	}
}

// TestRanges keeps the version and the range of every skill equal to the
// main skill's, and every compatibility range in their text equal to
// metadata.tool-version-range.
func TestRanges(t *testing.T) {
	metadata := func(fsys fs.FS) (map[string]string, string) {
		text, err := fs.ReadFile(fsys, "SKILL.md")
		require.NoError(t, err)
		fm, _, err := skill.ParseFrontmatter(string(text))
		require.NoError(t, err)
		meta, _ := fm.Map("metadata")
		compatibility, _ := fm.String("compatibility")
		return meta, compatibility
	}
	meta, compatibility := metadata(skills.CLI())
	declared := meta["tool-version-range"]
	if compatibility != "" {
		assert.Contains(t, compatibility, declared)
	}

	const version = `\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?`
	ranges := regexp.MustCompile(`>=` + version + ` <` + version)
	for _, name := range skills.Names {
		fsys := os.DirFS(name)
		other, _ := metadata(fsys)
		assert.Equal(t, meta["version"], other["version"], "%s: metadata.version", name)
		assert.Equal(t, declared, other["tool-version-range"], "%s: metadata.tool-version-range", name)
		files, err := skill.Files(fsys)
		require.NoError(t, err)
		for _, file := range files {
			data, err := fs.ReadFile(fsys, file)
			require.NoError(t, err)
			for _, found := range ranges.FindAllString(string(data), -1) {
				assert.Equal(t, declared, found, "%s/%s mentions another range", name, file)
			}
		}
	}
}
