// Package buildinfo holds the build identifier shared by the service and CLI.
package buildinfo

import "runtime/debug"

// Version is set by GoReleaser. A versioned go install carries its module
// version in build info, while an ordinary working-tree build reports dev.
var Version = "dev"

func init() {
	if Version != "dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.modified" && setting.Value == "true" {
			return
		}
	}
	Version = info.Main.Version
}
