// Package skills holds the agent skills that ship with remindersctl.
package skills

import (
	"embed"
	"io/fs"
)

//go:embed reminders sync
var files embed.FS

// Names lists the skills that ship with remindersctl, the main skill first.
// Each is a directory here and in the catalog's reminders plugin.
var Names = []string{"reminders", "sync"}

// Reminders returns the reminders skill with SKILL.md at its root.
func Reminders() fs.FS { return Skill("reminders") }

// Skill returns the named skill with SKILL.md at its root.
func Skill(name string) fs.FS {
	sub, err := fs.Sub(files, name)
	if err != nil {
		panic(err)
	}
	return sub
}

// All returns the skills in the order of Names.
func All() []fs.FS {
	list := make([]fs.FS, 0, len(Names))
	for _, name := range Names {
		list = append(list, Skill(name))
	}
	return list
}
