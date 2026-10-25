package jsonschema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestAllWorkspaceSchemasParseAndValidate(t *testing.T) {
	home := version.Home()
	schemasDir := filepath.Join(home, "schemas")
	var schemaFiles []string
	err := filepath.WalkDir(schemasDir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".json") {
			schemaFiles = append(schemaFiles, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir schemas failed: %v", err)
	}
	if len(schemaFiles) < 25 {
		t.Fatalf("expected at least 25 schema files, found %d", len(schemaFiles))
	}
	for _, sf := range schemaFiles {
		raw, err := os.ReadFile(sf)
		if err != nil {
			t.Fatalf("failed to read %s: %v", sf, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("invalid JSON in schema %s: %v", sf, err)
		}
		if doc["type"] == nil && doc["$schema"] == nil {
			t.Errorf("schema %s missing type or $schema", sf)
		}
	}
}

func TestDraft7ValidationFeatures(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"required":             []any{"schema_version", "name", "count", "tags"},
		"additionalProperties": false,
		"properties": map[string]any{
			"schema_version": map[string]any{"type": "string", "const": "1.0.0"},
			"name":           map[string]any{"type": "string", "minLength": float64(2), "maxLength": float64(10), "pattern": "^[a-z]+$"},
			"count":          map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(100)},
			"tags": map[string]any{
				"type":        "array",
				"minItems":    float64(1),
				"uniqueItems": true,
				"items":       map[string]any{"type": "string", "enum": []any{"alpha", "beta", "gamma"}},
			},
		},
	}

	validInstance := map[string]any{
		"schema_version": "1.0.0",
		"name":           "hello",
		"count":          10,
		"tags":           []any{"alpha", "beta"},
	}
	if errs := Validate(schema, validInstance); len(errs) != 0 {
		t.Fatalf("expected 0 errors on valid instance, got %v", errs)
	}

	missingReq := map[string]any{
		"name":  "hello",
		"count": 10,
		"tags":  []any{"alpha"},
	}
	errs := Validate(schema, missingReq)
	if len(errs) != 1 || !strings.Contains(errs[0].Message, "'schema_version' is a required property") {
		t.Fatalf("expected required property error, got %v", errs)
	}

	badEnum := map[string]any{
		"schema_version": "1.0.0",
		"name":           "hello",
		"count":          10,
		"tags":           []any{"invalid"},
	}
	errs = Validate(schema, badEnum)
	if len(errs) != 1 || errs[0].DotPath() != "tags.0" || !strings.Contains(errs[0].Message, "'invalid' is not one of") {
		t.Fatalf("expected enum error at tags.0, got %v (path=%s)", errs, errs[0].DotPath())
	}
}
