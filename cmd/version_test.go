package cmd

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	buildInfo := func(version string, settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: version}, Settings: settings}
	}
	vcs := []debug.BuildSetting{
		{Key: "vcs", Value: "git"},
		{Key: "vcs.revision", Value: "abc123"},
		{Key: "vcs.time", Value: "2026-12-01T10:00:00Z"},
	}

	tests := []struct {
		name string
		set  [3]string // version, commit and date from -ldflags
		info *debug.BuildInfo
		want [3]string
	}{
		{
			name: "ldflags win over build info",
			set:  [3]string{"v1.2.3", "release-commit", "release-date"},
			info: buildInfo("v9.9.9", vcs...),
			want: [3]string{"v1.2.3", "release-commit", "release-date"},
		},
		{
			name: "ldflags win even when equal to the defaults",
			set:  [3]string{"dev", "unknown", "unknown"},
			info: buildInfo("v9.9.9", vcs...),
			want: [3]string{"dev", "unknown", "unknown"},
		},
		{
			name: "only the missing values are filled in",
			set:  [3]string{"v1.2.3", "", ""},
			info: buildInfo("v9.9.9", vcs...),
			want: [3]string{"v1.2.3", "abc123", "2026-12-01T10:00:00Z"},
		},
		{
			name: "module version without vcs settings",
			info: buildInfo("v0.4.0-rc.3"),
			want: [3]string{"v0.4.0-rc.3", "unknown", "unknown"},
		},
		{
			name: "devel with vcs settings",
			info: buildInfo("(devel)", vcs...),
			want: [3]string{"dev", "abc123", "2026-12-01T10:00:00Z"},
		},
		{
			name: "empty module version",
			info: buildInfo(""),
			want: [3]string{"dev", "unknown", "unknown"},
		},
		{
			name: "no build info",
			want: [3]string{"dev", "unknown", "unknown"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got [3]string
			got[0], got[1], got[2] = resolveVersion(tt.set[0], tt.set[1], tt.set[2], tt.info)
			if got != tt.want {
				t.Errorf("resolveVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}
