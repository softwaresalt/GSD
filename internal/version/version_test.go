package version

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVersionAndHome(t *testing.T) {
	if Version != "1.6.0" {
		t.Fatalf("expected Version 1.6.0, got %s", Version)
	}
	h := Home()
	if h == "" {
		t.Fatal("Home() returned empty string")
	}
	if _, err := os.Stat(filepath.Join(h, "templates")); err != nil {
		t.Fatalf("expected templates/ under Home() %s: %v", h, err)
	}
	if _, err := os.Stat(filepath.Join(h, "schemas")); err != nil {
		t.Fatalf("expected schemas/ under Home() %s: %v", h, err)
	}
}

func TestCollectVersionSitesParity(t *testing.T) {
	h := Home()
	sites := CollectVersionSites(h, Version)
	if len(sites) == 0 {
		t.Fatal("expected non-empty version sites")
	}
	for site, ver := range sites {
		if ver != Version {
			t.Errorf("version mismatch at %s: got %q, want %q", site, ver, Version)
		}
	}
}

func TestFormatUpdateStatus(t *testing.T) {
	// Marker: 236.001-T:TestFormatUpdateStatus
	tests := []struct {
		name       string
		currentVer string
		latestTag  string
		want       string
	}{
		{
			name:       "newer release lowercase v",
			currentVer: "1.6.0",
			latestTag:  "v1.7.0",
			want:       "Update available: v1.7.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "newer release uppercase V",
			currentVer: "1.6.0",
			latestTag:  "V1.7.0",
			want:       "Update available: v1.7.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "newer release no prefix",
			currentVer: "1.6.0",
			latestTag:  "1.6.1",
			want:       "Update available: v1.6.1 (run 'gsd update' to upgrade)",
		},
		{
			name:       "prerelease upgraded to stable",
			currentVer: "1.6.0-rc.1",
			latestTag:  "v1.6.0",
			want:       "Update available: v1.6.0 (run 'gsd update' to upgrade)",
		},
		{
			name:       "same version lowercase v",
			currentVer: "1.6.0",
			latestTag:  "v1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "same version uppercase V",
			currentVer: "1.6.0",
			latestTag:  "V1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "same version no prefix",
			currentVer: "1.6.0",
			latestTag:  "1.6.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "older stable release",
			currentVer: "1.6.0",
			latestTag:  "v1.5.0",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "older prerelease",
			currentVer: "1.6.0",
			latestTag:  "v1.6.0-rc.1",
			want:       "You are on the current stable version (v1.6.0).",
		},
		{
			name:       "running prerelease newer than latest stable",
			currentVer: "1.7.0-rc.1",
			latestTag:  "v1.6.0",
			want:       "No newer release available (running prerelease v1.7.0-rc.1; latest release v1.6.0).",
		},
		{
			name:       "running prerelease equal to latest prerelease",
			currentVer: "1.6.0-rc.1",
			latestTag:  "v1.6.0-rc.1",
			want:       "No newer release available (running prerelease v1.6.0-rc.1; latest release v1.6.0-rc.1).",
		},
		{
			name:       "running stable with hyphenated build metadata",
			currentVer: "1.6.0+build-1",
			latestTag:  "v1.6.0",
			want:       "You are on the current stable version (v1.6.0+build-1).",
		},
		{
			name:       "empty latest tag",
			currentVer: "1.6.0",
			latestTag:  "",
			want:       "",
		},
		{
			name:       "empty current version",
			currentVer: "",
			latestTag:  "v1.7.0",
			want:       "",
		},
		{
			name:       "invalid latest tag",
			currentVer: "1.6.0",
			latestTag:  "invalid",
			want:       "",
		},
		{
			name:       "invalid semver v1.x",
			currentVer: "1.6.0",
			latestTag:  "v1.x",
			want:       "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatUpdateStatus(tc.currentVer, tc.latestTag)
			if got != tc.want {
				t.Fatalf("FormatUpdateStatus(%q, %q) = %q, want %q", tc.currentVer, tc.latestTag, got, tc.want)
			}
		})
	}
}
