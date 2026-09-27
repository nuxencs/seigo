package main

import (
	"runtime/debug"

	"github.com/rs/zerolog"
)

// Release builds set these values when the build context has no Git metadata.
var (
	version = "dev"
	commit  = "unknown"
)

func logBuild(logger zerolog.Logger) {
	revision := commit
	var modified *bool
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				if revision == "unknown" {
					revision = setting.Value
				}
			case "vcs.modified":
				modified = new(setting.Value == "true")
			}
		}
	}
	event := logger.Info().Str("version", version).Str("commit", revision)
	if modified != nil {
		event.Bool("modified", *modified)
	}
	event.Msg("seigo starting")
}
