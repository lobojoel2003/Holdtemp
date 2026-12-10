// SPDX-License-Identifier: AGPL-3.0-or-later

// Package version holds build metadata, set at link time:
//
//	go build -ldflags "-X github.com/lobojoel2003/holdtemp/internal/version.Version=v0.1.0 ..."
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Set by the linker. Defaults describe an untagged development build.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
	Build   = "0" // CI build number (GitHub Actions run number)
)

func init() {
	if Commit != "" {
		return
	}
	// Fall back to the VCS stamp `go build` embeds in module builds.
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				Commit = s.Value
			case "vcs.time":
				if Date == "" {
					Date = s.Value
				}
			}
		}
		if Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			Version = bi.Main.Version
		}
	}
}

// Short returns the commit shortened to 7 characters.
func Short() string {
	if len(Commit) > 7 {
		return Commit[:7]
	}
	return Commit
}

// String is the one line description printed by `holdtemp version`.
func String() string {
	s := fmt.Sprintf("holdtemp %s (build %s", Version, Build)
	if c := Short(); c != "" {
		s += ", commit " + c
	}
	if Date != "" {
		s += ", " + Date
	}
	return s + fmt.Sprintf(", %s, %s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
