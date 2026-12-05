// Package schemas exposes schema files that Go code must validate against
// without depending on a resolvable gsd home.
package schemas

import (
	"embed"
	"fmt"
	"io/fs"
	"sort"
)

// HarnessResolution100 is schemas/harness-resolution/1.0.0.schema.json.
//
//go:embed harness-resolution/1.0.0.schema.json
var HarnessResolution100 []byte

// CheckpointSchemasFS contains the versioned checkpoint JSON Schemas.
//
//go:embed checkpoints/*/*.schema.json
var CheckpointSchemasFS embed.FS

// CheckpointSchemaPaths returns the sorted embedded checkpoint schema paths.
func CheckpointSchemaPaths() ([]string, error) {
	paths := make([]string, 0)
	err := fs.WalkDir(CheckpointSchemasFS, "checkpoints", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk embedded checkpoint schemas: %w", err)
	}
	sort.Strings(paths)
	return paths, nil
}
