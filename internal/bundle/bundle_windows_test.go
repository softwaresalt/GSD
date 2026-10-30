//go:build windows

package bundle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildZipRefusesJunctionsUnderBundledRoots(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(filepath.Join(outside, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"secret.txt", filepath.Join("agents", "x.md")} {
		if err := os.WriteFile(filepath.Join(outside, rel), []byte("leak"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkJunction := func(t *testing.T, link string) {
		t.Helper()
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("junction creation failed: %v: %s", err, out)
		}
	}

	cases := map[string]struct {
		link string
		want string
	}{
		"bundled directory root is a junction": {
			link: filepath.Join(".github", "agents"),
			want: "refusing symlink bundled root .github/agents",
		},
		"top-level bundled root is a junction": {
			link: "templates",
			want: "refusing symlink bundled root templates",
		},
		"ancestor of a bundled root is a junction": {
			link: ".github",
			want: "refusing symlink ancestor .github of bundled root .github/agents",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			src := newBuildSource(t)
			link := filepath.Join(src, tc.link)
			if err := os.RemoveAll(link); err != nil {
				t.Fatal(err)
			}
			mkJunction(t, link)
			out := filepath.Join(t.TempDir(), DefaultBundleFilename)
			_, err := BuildZip(src, out)
			if err == nil {
				t.Fatal("BuildZip accepted a junction under a bundled root")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want it to contain %q", err, tc.want)
			}
			if _, err := os.Stat(out); err == nil {
				t.Fatal("BuildZip wrote an archive despite refusing a junction")
			}
		})
	}
}
