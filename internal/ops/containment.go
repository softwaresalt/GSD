package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrPathEscape is returned when a candidate path does not resolve inside the
// declared workspace root.
var ErrPathEscape = errors.New("path escapes workspace root")

// CheckContainedPath reports whether candidate resolves inside root.
func CheckContainedPath(root, candidate string) error {
	_, err := ResolveContainedPath(root, candidate)
	return err
}

// ResolveContainedPath resolves candidate against root and returns the absolute,
// symlink-resolved path. Rejection is the default: parent traversal, absolute
// paths outside root, Windows cross-volume/UNC/device paths, and symlink or
// junction escapes are all rejected with ErrPathEscape. Containment is proven by
// resolving the deepest existing ancestor (EvalSymlinks) and comparing with the
// resolved root, never by string-prefix inspection.
func ResolveContainedPath(root, candidate string) (string, error) {
	if root == "" {
		return "", errors.New("containment: empty root")
	}
	if strings.ContainsRune(candidate, 0) || strings.ContainsRune(root, 0) {
		return "", errors.New("containment: NUL byte in path")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("containment: root: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("containment: resolve root: %w", err)
	}
	if st, serr := os.Stat(realRoot); serr != nil || !st.IsDir() {
		return "", errors.New("containment: root is not a directory")
	}

	if runtime.GOOS == "windows" && isWindowsNonLocalOrAmbiguous(candidate) {
		return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
	}

	var joined string
	if filepath.IsAbs(candidate) {
		if !strings.EqualFold(filepath.VolumeName(candidate), filepath.VolumeName(absRoot)) {
			return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
		}
		joined = filepath.Clean(candidate)
	} else {
		// Lexical traversal check before resolution: relative path may not climb above root.
		joined = filepath.Join(absRoot, candidate)
		if !lexicallyWithin(absRoot, joined) {
			return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
		}
	}

	resolved, err := resolveExistingPrefix(joined)
	if err != nil {
		return "", fmt.Errorf("containment: %w", err)
	}
	if !lexicallyWithin(realRoot, resolved) {
		return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
	}
	return resolved, nil
}

// resolveExistingPrefix resolves symlinks in the deepest existing ancestor of p
// and re-appends the not-yet-existing remainder.
func resolveExistingPrefix(p string) (string, error) {
	rest := ""
	cur := p
	for {
		if _, err := os.Lstat(cur); err == nil {
			real, rerr := filepath.EvalSymlinks(cur)
			if rerr != nil {
				return "", rerr
			}
			if rest == "" {
				return real, nil
			}
			return filepath.Join(real, rest), nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no existing ancestor for %q", p)
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func lexicallyWithin(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil { // different volumes
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// isWindowsNonLocalOrAmbiguous flags UNC, device-namespace, and drive-relative
// forms that filepath cannot safely classify.
func isWindowsNonLocalOrAmbiguous(c string) bool {
	if strings.HasPrefix(c, `\\`) || strings.HasPrefix(c, "//") {
		return true
	}
	if len(c) >= 2 && c[1] == ':' && !(len(c) >= 3 && (c[2] == '\\' || c[2] == '/')) {
		return true // drive-relative like "Z:x"
	}
	return false
}
