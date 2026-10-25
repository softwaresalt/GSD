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
