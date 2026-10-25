package verifyworkspace

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const (
	carryForwardDogfoodRel  = ".gsd/carry-forward.yaml"
	carryForwardTemplateRel = "templates/foundation/carry-forward.yaml.tmpl"
)

func readHomeFile(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(version.Home(), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
}

func carryForwardSchemaErrors(t *testing.T, raw []byte) []string {
	t.Helper()
	schema := readHomeFile(t, "schemas/carry-forward/1.0.0.schema.json")
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return []string{err.Error()}
	}
	return schemaErrorsFromBytes(schema, "carry-forward", doc)
}

func TestCarryForwardTemplateDogfoodParityAndSchema(t *testing.T) {
	tmpl := readHomeFile(t, carryForwardTemplateRel)
	dogfood := readHomeFile(t, carryForwardDogfoodRel)
	if !bytes.Equal(tmpl, dogfood) {
		t.Fatal("dogfood .gsd/carry-forward.yaml must match templates/foundation/carry-forward.yaml.tmpl")
	}
	if bytes.Contains(tmpl, []byte("{{")) {
		t.Fatal("carry-forward template must not carry template variables")
	}
	if errs := carryForwardSchemaErrors(t, tmpl); len(errs) != 0 {
		t.Fatalf("template is not valid against carry-forward 1.0.0: %v", errs)
	}
	var doc map[string]any
	_ = yaml.Unmarshal(tmpl, &doc)
	files, _ := doc["files"].([]any)
	if len(files) != 1 || files[0] != ".gsd/config.yaml" {
		t.Fatalf("default carry-forward must list exactly .gsd/config.yaml, got %v", files)
	}
}

func TestCarryForwardManifestRecord(t *testing.T) {
	manifest, err := loadYAMLFile(filepath.Join(version.Home(), ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	arts, _ := manifest["artifacts"].([]any)
	var found map[string]any
	count := 0
	for _, a := range arts {
		m, _ := a.(map[string]any)
		if m["path"] == carryForwardDogfoodRel {
			found = m
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one manifest artifact record for %s, got %d", carryForwardDogfoodRel, count)
	}
	if found["template"] != "foundation/carry-forward.yaml.tmpl" {
		t.Fatalf("unexpected template reference %v", found["template"])
	}
	cs, _ := found["checksum"].(string)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(cs) {
		t.Fatalf("checksum must be a sha256 hex digest, got %q", cs)
	}
	// The file is operator-owned, so the record pins the installed (template) content.
	if want := sha256Bytes(readHomeFile(t, carryForwardTemplateRel)); cs != want {
		t.Fatalf("manifest checksum %s does not match LF-normalized template content %s", cs, want)
	}
}
