// Package version provides version constants, home directory resolution, and version-site consistency checking.
package version

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/softwaresalt/GSD/internal/bundle"
)

// Version is the current release version of gsd.
const Version = "1.6.0"

var (
	goVersionRe       = regexp.MustCompile(`const\s+Version\s*=\s*"([^"]+)"`)
	manifestVersionRe = regexp.MustCompile(`(?m)^gsd_version:\s*"([^"]+)"`)
)

func resolveArchiveCandidate(dir string) (string, error) {
	return bundle.ResolveWorkspaceArchiveForVersion(dir, Version)
}

func sourceHomeAfterUnboundAlias(dir string, err error) (string, bool) {
	if errors.Is(err, bundle.ErrBundleAliasUnbound) && isGSDHome(dir) {
		return dir, true
	}
	return "", false
}

func implicitHome(dir, archive string) string {
	// Prefer a workspace-local runtime, but keep a real development checkout
	// usable when only a legacy archive (e.g. under .gsd) is installed.
	// A .bin archive takes precedence even when the checkout is runnable.
	if filepath.Base(filepath.Dir(archive)) != ".bin" && isGSDHome(dir) {
		return dir
	}
	return archive
}

// HomeE resolves the gsd home location and propagates compatibility/recovery errors
// (such as ErrRuntimeManifestInvalid, ErrBundleVersionMismatch, or ErrActivationRecoveryRequired)
// instead of silently falling back to another installation directory.
func HomeE() (string, error) {
	if env := os.Getenv("GSD_HOME"); env != "" {
		if bundle.IsZipPath(env) {
			return bundle.ValidateDirectArchiveForVersion(env, Version)
		}
		z, err := resolveArchiveCandidate(env)
		if err != nil {
			if source, ok := sourceHomeAfterUnboundAlias(env, err); ok {
				return source, nil
			}
			return "", err
		}
		if z != "" {
			return z, nil
		}
		if isGSDHome(env) {
			return env, nil
		}
		return "", fmt.Errorf("invalid GSD_HOME %q: no version-matched archive or complete source home", env)
	}
	ceilings := gitCeilingDirectories()
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for !matchesGitCeiling(dir, ceilings) {
			z, zErr := resolveArchiveCandidate(dir)
			if zErr != nil {
				if source, ok := sourceHomeAfterUnboundAlias(dir, zErr); ok {
					return source, nil
				}
				return "", zErr
			}
			if home := implicitHome(dir, z); home != "" {
				return home, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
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
			z, zErr := resolveArchiveCandidate(candidate)
			if zErr != nil {
				if source, ok := sourceHomeAfterUnboundAlias(candidate, zErr); ok {
					return source, nil
				}
				return "", zErr
			}
			if home := implicitHome(candidate, z); home != "" {
				return home, nil
			}
		}
	}
	if uh, err := os.UserHomeDir(); err == nil && uh != "" {
		globalDir := filepath.Join(uh, ".gsd")
		z, zErr := resolveArchiveCandidate(globalDir)
		if zErr != nil {
			if source, ok := sourceHomeAfterUnboundAlias(globalDir, zErr); ok {
				return source, nil
			}
			return "", zErr
		}
		if z != "" {
			return z, nil
		}
		if isGSDHome(globalDir) {
			return globalDir, nil
		}
	}
	return "", nil
}

func gitCeilingDirectories() []string {
	raw := os.Getenv("GIT_CEILING_DIRECTORIES")
	if raw == "" {
		return nil
	}
	ceilings := make([]string, 0, 4)
	for _, candidate := range filepath.SplitList(raw) {
		if candidate == "" {
			continue
		}
		canonical, err := canonicalizeDeepestExisting(candidate)
		if err == nil {
			ceilings = append(ceilings, canonical)
		}
	}
	return ceilings
}

func matchesGitCeiling(candidate string, ceilings []string) bool {
	canonical, err := canonicalizeDeepestExisting(candidate)
	if err != nil {
		return false
	}
	for _, ceiling := range ceilings {
		if exactPathComponentsEqual(canonical, ceiling) {
			return true
		}
	}
	return false
}

func canonicalizeDeepestExisting(candidate string) (string, error) {
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	probe := filepath.Clean(abs)
	var missing []string
	for {
		resolved, evalErr := filepath.EvalSymlinks(probe)
		if evalErr == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return "", evalErr
		}
		missing = append(missing, filepath.Base(probe))
		probe = parent
	}
}

func exactPathComponentsEqual(left, right string) bool {
	leftVol, leftParts := pathVolumeAndParts(filepath.Clean(left))
	rightVol, rightParts := pathVolumeAndParts(filepath.Clean(right))
	volumesEqual := leftVol == rightVol
	if leftVol != "" || rightVol != "" {
		volumesEqual = strings.EqualFold(leftVol, rightVol)
	}
	if !volumesEqual || len(leftParts) != len(rightParts) {
		return false
	}
	for i := range leftParts {
		if leftParts[i] != rightParts[i] {
			return false
		}
	}
	return true
}

func pathVolumeAndParts(path string) (string, []string) {
	volume := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path, volume)
	parts := strings.FieldsFunc(rest, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	return volume, parts
}

// Home resolves the gsd home location (either a path to a version-compatible gsd-assets*.zip
// or a directory containing templates/ and schemas/), returning "" if a compatibility or recovery error occurs.
func Home() string {
	h, err := HomeE()
	if err != nil {
		return ""
	}
	return h
}

func isGSDHome(dir string) bool {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	b, err := bundle.Open(dir)
	if err != nil {
		return false
	}
	defer func() { _ = b.Close() }()
	return !b.IsZip() && bundle.ValidateInstallCompleteness(b) == nil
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

// FormatUpdateStatus compares currentVer against latestTag using normalized
// semver rules and returns a human-readable update status line, or "" when
// either input is empty or not valid semver.
func FormatUpdateStatus(currentVer, latestTag string) string {
	cur := bundle.NormalizeSemver(currentVer)
	lat := bundle.NormalizeSemver(latestTag)
	if !bundle.IsValidSemver(cur) || !bundle.IsValidSemver(lat) {
		return ""
	}
	if bundle.CompareSemver(lat, cur) > 0 {
		return fmt.Sprintf("Update available: v%s (run 'gsd update' to upgrade)", lat)
	}
	curCore, _, _ := strings.Cut(cur, "+")
	if strings.Contains(curCore, "-") {
		return fmt.Sprintf("No newer release available (running prerelease v%s; latest release v%s).", cur, lat)
	}
	return fmt.Sprintf("You are on the current stable version (v%s).", cur)
}
