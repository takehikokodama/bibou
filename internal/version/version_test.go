package version

import (
	"runtime/debug"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name                  string
		version, commit, date string
		bi                    *debug.BuildInfo
		want                  string
	}{
		{
			name:    "ldflagsで埋め込んだ値を使う",
			version: "0.1.0", commit: "1a2b3c4", date: "2026-12-04T21:00:00Z",
			want: "bibou 0.1.0 (commit 1a2b3c4, built 2026-12-04T21:00:00Z)",
		},
		{
			name:    "先頭のvは取り除く",
			version: "v0.1.0", commit: "1a2b3c4", date: "2026-12-04T21:00:00Z",
			want: "bibou 0.1.0 (commit 1a2b3c4, built 2026-12-04T21:00:00Z)",
		},
		{
			name: "情報がないときはdevとunknown",
			want: "bibou dev (commit unknown, built unknown)",
		},
		{
			name: "go installのビルド情報で埋める",
			bi: &debug.BuildInfo{
				Main: debug.Module{Version: "v0.2.0"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "abcdef0123456789"},
					{Key: "vcs.time", Value: "2026-12-05T01:02:03Z"},
				},
			},
			want: "bibou 0.2.0 (commit abcdef0, built 2026-12-05T01:02:03Z)",
		},
		{
			name: "ビルド情報の(devel)は使わない",
			bi:   &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			want: "bibou dev (commit unknown, built unknown)",
		},
		{
			name:    "ldflagsの値がビルド情報より優先される",
			version: "0.1.0", commit: "1a2b3c4", date: "2026-12-04T21:00:00Z",
			bi: &debug.BuildInfo{
				Main:     debug.Module{Version: "v0.2.0"},
				Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef0123456789"}},
			},
			want: "bibou 0.1.0 (commit 1a2b3c4, built 2026-12-04T21:00:00Z)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := format(tt.version, tt.commit, tt.date, tt.bi)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
