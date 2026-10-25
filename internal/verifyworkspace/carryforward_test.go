package verifyworkspace

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// The dogfood file is operator-owned: it is validated independently and may be customized freely.
func TestCarryForwardDogfoodFileValidAgainstSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(version.Home(), filepath.FromSlash(carryForwardDogfoodRel)))
	if err != nil {
		t.Fatalf("read %s: %v", carryForwardDogfoodRel, err)
	}
	if bytes.Contains(raw, []byte("\r")) {
		t.Fatalf("%s must use LF line endings", carryForwardDogfoodRel)
	}
	if errs := carryForwardSchemaErrors(t, raw); len(errs) != 0 {
		t.Fatalf("%s is not valid against carry-forward 1.0.0: %v", carryForwardDogfoodRel, errs)
	}
}

func TestCarryForwardTemplateDefaultsAndSchema(t *testing.T) {
	tmpl := readHomeFile(t, carryForwardTemplateRel)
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

func writeCarryForward(t *testing.T, content string) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(filepath.Join(ws, ".gsd", "carry-forward.yaml"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func TestCheckCarryForwardConfig(t *testing.T) {
	home := version.Home()
	cases := []struct {
		name     string
		content  string
		wantWarn bool
		present  bool
	}{
		{"missing file is not a finding", "", false, false},
		{"valid file", "schema_version: \"1.0.0\"\nfiles:\n  - .gsd/config.yaml\n", false, true},
		{"denylisted path warns", "schema_version: \"1.0.0\"\nfiles:\n  - .gsd/backlog-registry.yaml\n", true, true},
		{"unknown key warns", "schema_version: \"1.0.0\"\nglobs: []\n", true, true},
		{"unparsable yaml warns", "files: [unterminated\n", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			check, warns := checkCarryForwardConfig(writeCarryForward(t, tc.content), home)
			if check["present"] != tc.present {
				t.Fatalf("present = %v, want %v", check["present"], tc.present)
			}
			if (len(warns) > 0) != tc.wantWarn || check["valid"] == tc.wantWarn || check["ok"] != true {
				t.Fatalf("warnings=%v check=%v, wantWarn=%v", warns, check, tc.wantWarn)
			}
			if tc.wantWarn && warns[0]["kind"] != "carry-forward-schema-invalid" {
				t.Fatalf("unexpected warning kind %v", warns[0]["kind"])
			}
		})
	}
}

func TestVerifyWorkspaceReportsCarryForwardCheck(t *testing.T) {
	home := version.Home()
	report, err := VerifyWorkspace(home, home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	checks, _ := report.Raw["targeted_checks"].(map[string]any)
	cf, _ := checks["carry_forward_config"].(map[string]any)
	if cf == nil || cf["ok"] != true || cf["present"] != true {
		t.Fatalf("expected passing carry_forward_config check, got %v", cf)
	}
}

func TestCarryForwardSkillLifecycleWording(t *testing.T) {
	install := string(readHomeFile(t, ".github/skills/install-harness/SKILL.md"))
	tune := string(readHomeFile(t, ".github/skills/tune-harness/SKILL.md"))
	for _, want := range []string{"templates/foundation/carry-forward.yaml.tmpl", "only when it is absent", "never overwrite"} {
		if !strings.Contains(install, want) {
			t.Errorf("install-harness skill missing %q", want)
		}
	}
	for _, want := range []string{".gsd/carry-forward.yaml", "MUST NOT overwrite", "expected operator edit", "carry-forward-schema-invalid"} {
		if !strings.Contains(tune, want) {
			t.Errorf("tune-harness skill missing %q", want)
		}
	}
}

func TestCarryForwardPolicyAndShipWordingParity(t *testing.T) {
	files := []string{
		"templates/policies/workflow-policies.md.tmpl",
		".github/policies/workflow-policies.md",
		"templates/agents/_ship.agent.md.tmpl",
		".github/agents/_ship.agent.md",
	}
	required := []string{
		".gsd/carry-forward.yaml",
		"committed `HEAD` copy",
		"builtin-fallback",
		"carry_forward_source",
		"MUST name every carried path",
	}
	for _, f := range files {
		body := string(readHomeFile(t, f))
		for _, want := range required {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing carry-forward wording %q", f, want)
			}
		}
	}
	for _, f := range files[:2] {
		if !strings.Contains(string(readHomeFile(t, f)), "| 1.40.0 ") {
			t.Errorf("%s missing version-history row 1.40.0", f)
		}
	}
}
