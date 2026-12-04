package main

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveVersion(t *testing.T) {
	t.Parallel()
	const revision = "bb781e028b5b1234567890abcdef1234567890ab"
	tests := []struct {
		name    string
		stamped string
		info    *debug.BuildInfo
		ok      bool
		want    string
	}{
		{
			name:    "ldflags wins over build info",
			stamped: "0.2.0",
			info:    buildInfo("v0.3.0"),
			ok:      true,
			want:    "0.2.0",
		},
		{
			name:    "dev stamp falls through to build info",
			stamped: "dev",
			info:    buildInfo("v0.2.0"),
			ok:      true,
			want:    "v0.2.0",
		},
		{
			name: "unreadable build info",
			info: nil,
			ok:   false,
			want: "dev",
		},
		{
			name: "module tag",
			info: buildInfo("v0.2.0"),
			ok:   true,
			want: "v0.2.0",
		},
		{
			name: "pseudo-version",
			info: buildInfo("v0.2.1-0.20261201195411-bb781e028b5b"),
			ok:   true,
			want: "v0.2.1-0.20261201195411-bb781e028b5b",
		},
		{
			name: "dirty pseudo-version",
			info: buildInfo("v0.2.1-0.20261201195411-bb781e028b5b+dirty"),
			ok:   true,
			want: "v0.2.1-0.20261201195411-bb781e028b5b+dirty",
		},
		{
			name: "devel build uses the revision",
			info: buildInfo("(devel)", "vcs.revision", revision),
			ok:   true,
			want: "dev-bb781e028b5b",
		},
		{
			name: "short revision is kept whole",
			info: buildInfo("(devel)", "vcs.revision", "abc1234"),
			ok:   true,
			want: "dev-abc1234",
		},
		{
			name: "modified tree is marked dirty",
			info: buildInfo(
				"(devel)",
				"vcs.revision", revision,
				"vcs.modified", "true",
			),
			ok:   true,
			want: "dev-bb781e028b5b-dirty",
		},
		{
			name: "clean tree is not marked dirty",
			info: buildInfo(
				"(devel)",
				"vcs.revision", revision,
				"vcs.modified", "false",
			),
			ok:   true,
			want: "dev-bb781e028b5b",
		},
		{
			name: "devel build without a revision",
			info: buildInfo("(devel)"),
			ok:   true,
			want: "dev",
		},
		{
			name: "empty module version uses the revision",
			info: buildInfo("", "vcs.revision", revision),
			ok:   true,
			want: "dev-bb781e028b5b",
		},
		{
			name: "empty module version without a revision",
			info: buildInfo(""),
			ok:   true,
			want: "dev",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, resolveVersion(tt.stamped, tt.info, tt.ok))
		})
	}
}

// buildInfo returns a build info with the given module version and VCS
// settings, given as key/value pairs.
func buildInfo(mainVersion string, settings ...string) *debug.BuildInfo {
	info := &debug.BuildInfo{Main: debug.Module{Version: mainVersion}}
	for i := 0; i+1 < len(settings); i += 2 {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: settings[i], Value: settings[i+1]})
	}
	return info
}
