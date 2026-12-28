package main

import (
	"fmt"
	"runtime/debug"
)

// versionInfo describes the version of this binary, using what go build recorded from the git tag and commit.
func versionInfo() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "nw-updater unknown version"
	}
	version := fmt.Sprintf("nw-updater %s\ngo: %s", info.Main.Version, info.GoVersion)
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			version += "\ncommit: " + setting.Value
		case "vcs.time":
			version += "\ncommit date: " + setting.Value
		}
	}
	return version
}
