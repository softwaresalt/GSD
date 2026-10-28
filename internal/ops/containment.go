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

	// Drive-less rooted paths ("\Windows\x", "/Windows/x") join under the root here
	// but resolve at the drive root when opened directly.
	if !filepath.IsAbs(candidate) && (strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, `\`)) {
		return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
	}

	// Walk the candidate one component at a time, resolving each existing
	// component (symlink, junction) BEFORE applying any ".." that follows it, so
	// the result is the file the operating system would actually open.
	start, rest := realRoot, candidate
	if filepath.IsAbs(candidate) {
		vol := filepath.VolumeName(candidate)
		if !strings.EqualFold(vol, filepath.VolumeName(absRoot)) {
			return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
		}
		start = vol + string(filepath.Separator)
		rest = candidate[len(vol):]
	}
	resolved, err := walkResolve(start, rest)
	if err != nil {
		return "", fmt.Errorf("containment: %w", err)
	}
	if !lexicallyWithin(realRoot, resolved) {
		return "", fmt.Errorf("%w: %q", ErrPathEscape, candidate)
	}
	return resolved, nil
}

// walkResolve applies the components of rest to start, following links in
// existing components. A dangling link or unreadable component fails closed.
func walkResolve(start, rest string) (string, error) {
	cur := start
	comps := strings.FieldsFunc(rest, func(r rune) bool { return r == filepath.Separator || r == '/' })
	for _, comp := range comps {
		switch comp {
		case ".":
			continue
		case "..":
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, comp)
		if _, err := os.Lstat(next); err == nil {
			real, rerr := filepath.EvalSymlinks(next)
			if rerr != nil {
				return "", rerr
			}
			cur = real
		} else if os.IsNotExist(err) {
			cur = next
		} else {
			return "", err
		}
	}
	return cur, nil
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
