package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The consumer inventory is a RULE, not a hand-maintained list: tracked files
// that sit on a harness-surface root AND contain a review-verdict marker.

// ReviewVerdictMarkers is the review-verdict marker set. A file is a consumer
// when it reads or writes the plan-review verdict through any of these.
var ReviewVerdictMarkers = []string{
	"decision: PASS",  // the inline gate value Harvest reads today
	"## Plan Review",  // the inline section plan-review appends today
	"review_manifest", // the manifest reference of the normalized gate
}

// ReviewConsumerSurfaceRoots are the slash-separated directories whose files
// are harness surfaces (templates, installed skills, agents, instructions).
// Documentation, plans, backlog state, tests, fixtures and Go sources are not
// surfaces: they describe or test the gate, they do not execute it.
var ReviewConsumerSurfaceRoots = []string{
	"templates/skills/", "templates/agents/", "templates/instructions/",
	".github/skills/", ".github/agents/", ".github/instructions/",
}

// ReviewConsumerExcludedPrefixes are generated paths excluded BY RULE even
// when tracked or matched by a root. .gsd/staging/ is a gitignored,
// verify-workspace-generated copy of the skills, not a mirror; excluding it by
// name rather than by accident is what keeps the inventory from drifting.
var ReviewConsumerExcludedPrefixes = []string{
	".gsd/staging/",
}

const maxConsumerFileBytes = 1 << 20

// DiscoverReviewVerdictConsumers returns the sorted, slash-separated paths of
// tracked files (git ls-files) that are on a surface root, not under an
// excluded prefix, and contain at least one review-verdict marker.
func DiscoverReviewVerdictConsumers(root string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("discover consumers: %w", err)
	}
	res, err := ExecFixedArgv(ctx, ExecSpec{
		Allowlist: []string{"git"},
		Argv:      []string{"git", "ls-files", "-z"},
		Dir:       absRoot,
		Env:       append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(absRoot)),
	})
	if err != nil {
		return nil, fmt.Errorf("discover consumers: git ls-files: %w", err)
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("discover consumers: git ls-files exited %d: %s", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	var out []string
	var errs []error
	for _, rel := range strings.Split(string(res.Stdout), "\x00") {
		if rel == "" || !onSurfaceRoot(rel) || excludedByRule(rel) {
			continue
		}
		abs, err := ResolveContainedPath(root, rel)
		if err != nil {
			errs = append(errs, fmt.Errorf("discover consumers: %s: %w", rel, err))
			continue
		}
		data, err := readBounded(abs)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue // tracked but absent from the work tree (deleted): not a consumer
		case err != nil:
			errs = append(errs, fmt.Errorf("discover consumers: %s: %w", rel, err))
			continue
		}
		for _, m := range ReviewVerdictMarkers {
			if bytes.Contains(data, []byte(m)) {
				out = append(out, rel)
				break
			}
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	sort.Strings(out)
	return out, nil
}

func onSurfaceRoot(rel string) bool {
	for _, r := range ReviewConsumerSurfaceRoots {
		if strings.HasPrefix(rel, r) {
			return true
		}
	}
	return false
}

func excludedByRule(rel string) bool {
	for _, p := range ReviewConsumerExcludedPrefixes {
		if strings.HasPrefix(rel, p) {
			return true
		}
	}
	return false
}

func readBounded(p string) ([]byte, error) {
	st, err := os.Stat(p)
	switch {
	case err != nil:
		return nil, err
	case !st.Mode().IsRegular():
		return nil, fmt.Errorf("not a regular file: %s", p)
	case st.Size() > maxConsumerFileBytes:
		return nil, fmt.Errorf("file exceeds %d bytes: %s", maxConsumerFileBytes, p)
	}
	return os.ReadFile(p)
}
