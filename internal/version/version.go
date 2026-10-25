// Package version provides version constants, home directory resolution, and version-site consistency checking.
package version

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Version is the current release version of gsd.
const Version = "1.6.0"

var (
	goVersionRe       = regexp.MustCompile(`const\s+Version\s*=\s*"([^"]+)"`)
	manifestVersionRe = regexp.MustCompile(`(?m)^gsd_version:\s*"([^"]+)"`)
)

// Home resolves the gsd home directory containing templates/, schemas/, etc.
func Home() string {
	if env := os.Getenv("GSD_HOME"); env != "" {
		return env
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
		if isGSDHome(repoRoot) {
			return repoRoot
		}
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		for _, candidate := range []string{
			filepath.Join(exeDir, "data"),
			exeDir,
			filepath.Clean(filepath.Join(exeDir, "..")),
			filepath.Clean(filepath.Join(exeDir, "..", "..")),
		} {
			if isGSDHome(candidate) {
				return candidate
			}
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for {
			if isGSDHome(dir) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "."
}

func isGSDHome(dir string) bool {
	tmplInfo, err1 := os.Stat(filepath.Join(dir, "templates"))
	schemaInfo, err2 := os.Stat(filepath.Join(dir, "schemas"))
	return err1 == nil && tmplInfo.IsDir() && err2 == nil && schemaInfo.IsDir()
}

func missingSite(site string) string {
	return "<missing:" + site + ">"
}

// CollectVersionSites returns a mapping of version-site name to its declared version string.
func CollectVersionSites(root string, _ string) map[string]string {
	sites := make(map[string]string)

	goSite := "internal/version/version.go"
	if raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(goSite))); err == nil {
		if m := goVersionRe.FindStringSubmatch(string(raw)); m != nil {
			sites[goSite] = m[1]
		} else {
			sites[goSite] = missingSite(goSite)
		}
	}

	manifestSite := ".gsd/harness-manifest.yaml"
	if raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(manifestSite))); err == nil {
		if m := manifestVersionRe.FindStringSubmatch(strings.ReplaceAll(string(raw), "\r\n", "\n")); m != nil {
			sites[manifestSite] = m[1]
		} else {
			sites[manifestSite] = missingSite(manifestSite)
		}
	}

	return sites
}
