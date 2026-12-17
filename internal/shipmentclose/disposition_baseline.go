package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
)

// The baseline covers Backlogit artifacts, not the engine's DB, logs, or locks.
// Stash JSONL is covered separately by the stash digest.
func captureDispositionBaseline(ctx context.Context, root string) (map[string]string, error) {
	files := make(map[string]string)
	for _, area := range []string{"queue", "archive"} {
		dir := filepath.Join(root, area)
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if path == dir && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if backlogroot.IsSymlinkOrReparsePoint(path) {
				return fmt.Errorf("linked path in disposition baseline: %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if filepath.ToSlash(rel) == "archive/stash.jsonl" {
				return nil
			}
			raw, _, err := ops.ReadContainedReviewFile(root, rel, 16<<20)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("read %s disposition baseline: %w", area, err)
		}
	}
	return files, nil
}

func verifyDispositionBaseline(ctx context.Context, root string, before map[string]string, allowedID string) (map[string]string, error) {
	if before == nil {
		return nil, fmt.Errorf("missing original disposition baseline")
	}
	after, err := captureDispositionBaseline(ctx, root)
	if err != nil {
		return nil, err
	}
	allowed := func(path string) bool {
		return allowedID != "" && (path == "queue/"+allowedID+".md" || path == "archive/"+allowedID+".md")
	}
	for path, hash := range before {
		if !allowed(path) && after[path] != hash {
			return nil, fmt.Errorf("unexpected backlog artifact change during disposition: %s", path)
		}
	}
	for path := range after {
		if !allowed(path) && before[path] == "" {
			return nil, fmt.Errorf("unexpected new backlog artifact during disposition: %s", path)
		}
	}
	return after, nil
}
