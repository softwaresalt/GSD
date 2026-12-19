package safefs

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
//
// The name rules (":" streams, reserved device stems, trailing "." or space)
// intentionally apply on every OS to the components below the workspace root,
// so repository paths stay portable between Windows and POSIX checkouts. The
// trusted root itself and ancestors above it are never judged by them.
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
	// Name rules apply on every OS so a path accepted on one platform is never a
	// stream or device reference on another. The trusted root prefix of an
	// absolute candidate is not judged, only what lies below it.
	if err := RejectUnsafePathNames(untrustedSuffix(absRoot, realRoot, candidate, rest)); err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrPathEscape, candidate, err)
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

// untrustedSuffix returns the part of rest that is subject to the name rules.
// For an absolute candidate lying under the (trusted) root, only the components
// below the root are returned. The root is recognized textually first; failing
// that, each existing ancestor prefix of the candidate is resolved (symlinks,
// junctions, 8.3 short names, case variants) and, when it resolves to realRoot,
// only the components below that prefix are returned, so ancestors above the
// workspace root are never judged. A candidate that never resolves to realRoot
// keeps all of rest: it is either outside the root (rejected afterwards by the
// containment comparison) or reaches the root only through a deeper link.
func untrustedSuffix(absRoot, realRoot, candidate, rest string) string {
	if !filepath.IsAbs(candidate) {
		return rest
	}
	for _, r := range []string{absRoot, realRoot} {
		prefix := strings.TrimRight(r, `/\`) + string(filepath.Separator)
		if len(candidate) >= len(prefix) {
			head := candidate[:len(prefix)]
			if head == prefix || (runtime.GOOS == "windows" && strings.EqualFold(head, prefix)) {
				return candidate[len(prefix):]
			}
		}
	}
	vol := filepath.VolumeName(candidate)
	comps := strings.FieldsFunc(candidate[len(vol):], func(r rune) bool { return r == filepath.Separator || r == '/' })
	sep := string(filepath.Separator)
	for i := range comps {
		prefix := vol + sep + strings.Join(comps[:i+1], sep)
		resolved, err := filepath.EvalSymlinks(prefix)
		if err != nil {
			break // deeper prefixes cannot exist either
		}
		if resolved == realRoot || (runtime.GOOS == "windows" && strings.EqualFold(resolved, realRoot)) {
			return strings.Join(comps[i+1:], sep)
		}
	}
	return rest
}

// rejectUnsafeNames fails closed on components that name a Windows alternate
// data stream, a reserved device, or a name Windows silently rewrites. The
// rules apply on every OS (see ResolveContainedPath) so a relative path that is
// valid in a POSIX checkout is never a stream or device on Windows.
// RejectUnsafePathNames rejects unsafe components in a relative path suffix.
func RejectUnsafePathNames(rest string) error {
	for _, comp := range strings.FieldsFunc(rest, func(r rune) bool { return r == filepath.Separator || r == '/' || r == '\\' }) {
		if comp == "." || comp == ".." {
			continue
		}
		switch {
		case strings.ContainsRune(comp, ':'):
			return fmt.Errorf("component %q contains ':'", comp)
		case strings.HasSuffix(comp, ".") || strings.HasSuffix(comp, " "):
			return fmt.Errorf("component %q ends with '.' or space", comp)
		case isReservedDeviceName(comp):
			return fmt.Errorf("component %q is a reserved device name", comp)
		}
	}
	return nil
}

// isReservedDeviceName reports whether the stem of name (before the first '.',
// ignoring surrounding spaces) is a Windows reserved device name.
func isReservedDeviceName(name string) bool {
	stem := name
	if i := strings.IndexByte(stem, '.'); i >= 0 {
		stem = stem[:i]
	}
	stem = strings.ToUpper(strings.TrimSpace(stem))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, p := range []string{"COM", "LPT"} {
		if d, ok := strings.CutPrefix(stem, p); ok {
			switch d {
			case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "\u00b9", "\u00b2", "\u00b3":
				return true
			}
		}
	}
	return false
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

// ClassifyDriveRelativeCandidate reports whether c is a Windows drive-relative path (e.g. "C:foo" or "Z:").
func ClassifyDriveRelativeCandidate(c string) bool {
	return len(c) >= 2 && c[1] == ':' && (len(c) < 3 || (c[2] != '\\' && c[2] != '/'))
}

// isWindowsNonLocalOrAmbiguous flags UNC, device-namespace, and drive-relative
// forms that filepath cannot safely classify.
func isWindowsNonLocalOrAmbiguous(c string) bool {
	if strings.HasPrefix(c, `\\`) || strings.HasPrefix(c, "//") {
		return true
	}
	return ClassifyDriveRelativeCandidate(c)
}
