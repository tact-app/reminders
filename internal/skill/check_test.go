package skill_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"go.octolab.org/tact/reminders/internal/skill/skilltest/assert"

	. "go.octolab.org/tact/reminders/internal/skill"
)

func skillFS(text string) fstest.MapFS {
	return fstest.MapFS{
		"SKILL.md":                {Data: []byte(text)},
		"references/workflows.md": {Data: []byte("Back to [the skill](../SKILL.md#reminders).\n")},
	}
}

func TestCheck(t *testing.T) {
	assert.Empty(t, Check("reminders", "reminders", skillFS(skillMD)))

	bad := strings.NewReplacer(
		"name: reminders", "name: other",
		`version: "0.2.0"`, `version: "0.3.0"`,
		"references/workflows.md", "references/missing.md",
	).Replace(skillMD)
	var problems []string
	for _, err := range Check("reminders", "reminders", skillFS(bad)) {
		problems = append(problems, err.Error())
	}
	joined := strings.Join(problems, "\n")
	assert.Contains(t, joined, "name: must be reminders")
	assert.Contains(t, joined, "tool-version-range: must start at the release")
	assert.Contains(t, joined, "broken link: references/missing.md")

	// An extra skill of the tool has its own name and the tool's metadata.
	sync := strings.Replace(skillMD, "name: reminders", "name: sync", 1)
	assert.Empty(t, Check("reminders", "sync", skillFS(sync)))
	assert.ErrorContains(t, Check("reminders", "sync", skillFS(skillMD))[0], "name: must be sync")

	outside := skillFS(strings.Replace(skillMD, "references/workflows.md", "../README.md", 1))
	assert.ErrorContains(t, Check("reminders", "reminders", outside)[0], "link leaves the skill")
	assert.ErrorContains(t, Check("reminders", "reminders", fstest.MapFS{"README.md": {}})[0], "SKILL.md: missing")
}
