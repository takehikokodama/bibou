// Package version はビルド時に埋め込んだバージョン情報を扱う。
package version

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// 以下はビルド時に -ldflags "-X github.com/takehikokodama/bibou/internal/version.Version=..." で埋め込む。
var (
	Version = ""
	Commit  = ""
	Date    = ""
)

// String は `bibou 0.1.0 (commit 1a2b3c4, built 2026-12-04T21:00:00Z)` の形の文字列を返す。
// ldflags の値がなければ、go install で付くビルド情報で補う。
func String() string {
	bi, _ := debug.ReadBuildInfo()
	return format(Version, Commit, Date, bi)
}

func format(version, commit, date string, bi *debug.BuildInfo) string {
	if bi != nil {
		if version == "" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			version = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if commit == "" {
					commit = s.Value
				}
			case "vcs.time":
				if date == "" {
					date = s.Value
				}
			}
		}
	}
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		version = "dev"
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	if commit == "" {
		commit = "unknown"
	}
	if date == "" {
		date = "unknown"
	}
	return fmt.Sprintf("bibou %s (commit %s, built %s)", version, commit, date)
}
