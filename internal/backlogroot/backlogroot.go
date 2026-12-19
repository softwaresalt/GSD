// Package backlogroot provides shared backlog storage-root resolution helpers.
package backlogroot

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// OverrideEnv is the environment variable overriding backlog root discovery.
const OverrideEnv = "BACKLOGIT_WORKSPACE_DIR"

// CandidateNames lists the only two directory names backlogit accepts, in precedence order.
var CandidateNames = []string{".backlog", ".backlogit"}

// IsStoragePath reports whether a slash-separated workspace path belongs to a
// supported Backlogit storage namespace.
func IsStoragePath(rel string) bool {
	top, _, _ := strings.Cut(rel, "/")
	for _, root := range CandidateNames {
		if strings.EqualFold(top, root) {
			return true
		}
	}
	return false
}

// UnavailableError indicates that a workspace's backlog storage root cannot be resolved safely.
type UnavailableError struct {
	Path       string
	Reason     string
	Ambiguous  bool
	Workspace  string
	Candidates [2]string
}

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("%s: %s", e.Reason, e.Path)
}

func mustBeOneOfMessage() string {
	return fmt.Sprintf("%s must be one of %s", OverrideEnv, strings.Join(CandidateNames, ", "))
}

func validateOverrideName(override string) (string, error) {
	if override == "" {
		return "", &UnavailableError{Path: ".", Reason: fmt.Sprintf("%s is set but empty", OverrideEnv)}
	}
	if strings.ContainsRune(override, '\x00') {
		return "", &UnavailableError{Path: override, Reason: fmt.Sprintf("%s contains a NUL byte", OverrideEnv)}
	}
	if override == "." || override == ".." {
		return "", &UnavailableError{Path: override, Reason: mustBeOneOfMessage()}
	}
	if strings.ContainsAny(override, `/\`) {
		return "", &UnavailableError{Path: override, Reason: mustBeOneOfMessage()}
	}
	if filepath.IsAbs(override) || (len(override) >= 2 && override[1] == ':') {
		return "", &UnavailableError{Path: override, Reason: mustBeOneOfMessage()}
	}
	for _, candidate := range CandidateNames {
		if override == candidate {
			return override, nil
		}
	}
	for _, candidate := range CandidateNames {
		if strings.EqualFold(override, candidate) {
			return "", &UnavailableError{
				Path:   override,
				Reason: fmt.Sprintf("%s must use the exact supported case (%s)", OverrideEnv, candidate),
			}
		}
	}
	return "", &UnavailableError{Path: override, Reason: mustBeOneOfMessage()}
}

// IsSymlinkOrReparsePoint returns true when path itself is a symlink or a Windows reparse point (junction).
func IsSymlinkOrReparsePoint(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if info.Mode()&os.ModeIrregular != 0 && runtime.GOOS == "windows" {
		return true
	}
	return isWindowsReparsePoint(info)
}

func rejectSymlink(candidatePath string) error {
	if IsSymlinkOrReparsePoint(candidatePath) {
		return &UnavailableError{
			Path:   candidatePath,
			Reason: "backlog directory is a symlink or reparse point",
		}
	}
	return nil
}

// Resolve resolves a workspace's backlog storage root using backlogit precedence.
// If env is nil, os.LookupEnv is used.
func Resolve(workspace string, env map[string]string) (string, error) {
	if workspace == "" {
		workspace = "."
	}
	var override string
	var hasOverride bool
	if env != nil {
		override, hasOverride = env[OverrideEnv]
	} else {
		override, hasOverride = os.LookupEnv(OverrideEnv)
	}

	if hasOverride {
		validatedName, err := validateOverrideName(override)
		if err != nil {
			return "", err
		}
		overridePath := filepath.Join(workspace, validatedName)
		if _, err := os.Lstat(overridePath); err != nil {
			return "", &UnavailableError{Path: overridePath, Reason: "configured backlog directory is unavailable"}
		}
		if err := rejectSymlink(overridePath); err != nil {
			return "", err
		}
		info, err := os.Stat(overridePath)
		if err != nil || !info.IsDir() {
			return "", &UnavailableError{Path: overridePath, Reason: "configured backlog directory is unavailable"}
		}
		return overridePath, nil
	}

	var matches []string
	for _, name := range CandidateNames {
		candidatePath := filepath.Join(workspace, name)
		if _, err := os.Lstat(candidatePath); err != nil {
			continue
		}
		if err := rejectSymlink(candidatePath); err != nil {
			return "", err
		}
		info, err := os.Stat(candidatePath)
		if err == nil && info.IsDir() {
			matches = append(matches, candidatePath)
		}
	}
	if len(matches) > 1 {
		n0 := filepath.Base(matches[0])
		n1 := filepath.Base(matches[1])
		return "", &UnavailableError{
			Path:       workspace,
			Reason:     fmt.Sprintf("multiple backlog directories are present (%s, %s)", n0, n1),
			Ambiguous:  true,
			Workspace:  workspace,
			Candidates: [2]string{matches[0], matches[1]},
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return "", &UnavailableError{Path: workspace, Reason: "backlog directory is unavailable"}
}
