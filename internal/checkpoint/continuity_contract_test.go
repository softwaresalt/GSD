package checkpoint

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCheckpointCatalogPinningAndSchemaContinuity(t *testing.T) {
	schemaPins := map[string]string{
		"schemas/checkpoints/autoharness-checkpoint-legacy/1.0.0.schema.json": "92a8829c221085792c89e37961cc44b616116bf15970084ad2c87a0085a5cfb9",
		"schemas/checkpoints/checkpoint-amendment/1.0.0.schema.json":          "75b30daa346c67da44d36fb8df513aeb7fd13a49322ada213cf033e722d18cef",
		"schemas/checkpoints/checkpoint-amendment/1.1.0.schema.json":          "4126a83289550efa9463f27388d2002eca156da3ac4e6dda7246001ba7e3854d",
		"schemas/checkpoints/checkpoint-disposition/1.0.0.schema.json":        "48a9e32912c3a9d83b22d624bce0d1fa82118a79cc8442bc9fe63b9fe7bb2e80",
		"schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json": "97e12d0d3c6ff51a544228fc200160795a1611bb8b03154444a77fde0a4ad2b1",
		"schemas/checkpoints/gsd-checkpoint/0.0.0.schema.json":                "9ca38a5e18551820bfa69751f4e5645efd71b0f3f66b0f569ed4086cbdafc903",
		"schemas/checkpoints/gsd-checkpoint/1.0.0.schema.json":                "f49b7d8e822e86cf387b25f7b1495213f1f99136edb01a83590bf8193e47c469",
	}
	fixturePins := map[string]string{
		"internal/checkpoint/testdata/autoharness-legacy.json":                   "d5d47d1245964972a59c1c4d543cc5d6c3c567de2ab94c71d5e973ca368ee901",
		"internal/checkpoint/testdata/disposition-sidecar.json.disposition.json": "d668657c851fd45b2b1fa794127a4be970bc78a2023425512bbc08e81ce3ac99",
		"internal/checkpoint/testdata/repair-attestation.json.repair.json":       "c99a3f1dae4194abafabd19c4ddff0174d5619ee722838ec8dc35942889a633d",
		"internal/checkpoint/testdata/torn-archive.json":                         "02cf62e0c682ade94e446afe2673338028d5976988582264068466359bd4a5c7",
		"internal/checkpoint/testdata/v0-terminal.json":                          "3c45b265647ce9c22d7e92fc54838a4321aed2b2d9c7d8ea953a25777d40c08a",
		"internal/checkpoint/testdata/v1-uppercase-shipped.json":                 "e20aaf60997f041cad154b28796a39683f2545732a9282ed20dce3241e626783",
		"internal/checkpoint/testdata/v1-valid.json":                             "1ad5f212537f382db851bb441f34cac5c2518a9394bc2b1bfb8ea8284eb5dde2",
	}
	assertRawPins(t, schemaPins)
	assertRawPins(t, fixturePins)

	fixtureDir := filepath.Join(repoRoot, "internal", "checkpoint", "testdata")
	ws := t.TempDir()
	liveFixtures := map[string]CompatibilityState{
		"v1-valid.json":             CompatLiveActive,
		"v1-uppercase-shipped.json": CompatLiveTerminal,
		"v0-terminal.json":          CompatLiveTerminal,
		"autoharness-legacy.json":   CompatLiveTerminal,
	}
	for name := range liveFixtures {
		copyFixture(t, fixtureDir, ws, name, filepath.Join(".backlogit", "checkpoints", name))
	}
	copyFixture(t, fixtureDir, ws, "torn-archive.json", filepath.Join(".backlogit", "archive", "checkpoints", "torn-archive.json"))

	before, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	states := make(map[string]CompatibilityState, len(before.Records))
	for _, record := range before.Records {
		states[filepath.Base(record.File)] = record.CompatibilityState
	}
	for name, want := range liveFixtures {
		if got := states[name]; got != want {
			t.Errorf("%s compatibility_state=%q, want %q", name, got, want)
		}
	}
	if got := states["torn-archive.json"]; got != CompatUnknownSchema {
		t.Errorf("torn fixture compatibility_state=%q, want %q", got, CompatUnknownSchema)
	}

	disposition := readFixture(t, fixtureDir, "disposition-sidecar.json.disposition.json")
	if outcome := ValidateDispositionSidecar(disposition); outcome.CompatibilityState != CompatArchivedValid {
		t.Fatalf("disposition fixture outcome=%+v", outcome)
	}
	repair := readFixture(t, fixtureDir, "repair-attestation.json.repair.json")
	repairRecord, err := DecodeRepairAttestationRecord(
		ws,
		"archive/checkpoint-repairs/torn-archive.json.repair.json",
		repair,
	)
	if err != nil {
		t.Fatalf("repair fixture: %v", err)
	}
	if repairRecord.TargetPath != "archive/checkpoints/torn-archive.json" || len(repairRecord.Hops) != 1 {
		t.Fatalf("repair fixture binding=%+v", repairRecord)
	}

	pinned := []byte(`{"$schema":"http://json-schema.org/draft-07/schema#","title":"workspace-pinned checkpoint amendment"}`)
	pinnedPath := filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-amendment", "1.0.0.schema.json")
	if err := os.MkdirAll(filepath.Dir(pinnedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pinnedPath, pinned, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadCatalogSchema(ws, amendmentSchemaRel)
	if err != nil {
		t.Fatalf("load workspace-pinned schema: %v", err)
	}
	if !bytes.Equal(loaded, pinned) {
		t.Fatal("catalog lookup ignored workspace-pinned schema")
	}

	after, err := scanAfterSelfImprovementArtifacts(t, ws)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("learned overlays or compound prose changed checkpoint continuity:\nbefore=%+v\nafter=%+v", before, after)
	}
}

func TestBacklogitRepairAttestationHandoffSpecContract(t *testing.T) {
	schemaPath := filepath.Join(repoRoot, "schemas", "checkpoints", "checkpoint-repair-attestation", "1.0.0.schema.json")
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Items struct {
				Required []string `json:"required"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}

	specRel := "docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md"
	specRaw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(specRel)))
	if err != nil {
		t.Fatal(err)
	}
	spec := string(specRaw)
	frontmatter := struct {
		SourceResearch []string `yaml:"source_research"`
	}{}
	parts := strings.SplitN(spec, "---", 3)
	if len(parts) != 3 {
		t.Fatal("handoff spec is missing YAML frontmatter")
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &frontmatter); err != nil {
		t.Fatal(err)
	}
	if len(frontmatter.SourceResearch) == 0 {
		t.Fatal("handoff spec has no source_research references")
	}
	for _, source := range frontmatter.SourceResearch {
		if filepath.IsAbs(source) || strings.Contains(filepath.ToSlash(source), "../") {
			t.Errorf("source_research escapes the repository: %q", source)
			continue
		}
		info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(source)))
		if err != nil || !info.Mode().IsRegular() {
			t.Errorf("source_research path %q is not a repository file: %v", source, err)
		}
	}

	assertDocumentedFields(t, spec, "top-level", schema.Required)
	hops, ok := schema.Properties["hops"]
	if !ok || len(hops.Items.Required) == 0 {
		t.Fatal("repair schema has no hops.items required-property contract")
	}
	assertDocumentedFields(t, spec, "hops[]", hops.Items.Required)
}

func assertRawPins(t *testing.T, pins map[string]string) {
	t.Helper()
	for rel, want := range pins {
		raw, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read pin %s: %v", rel, err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s SHA-256=%s, want %s", rel, got, want)
		}
	}
}

func readFixture(t *testing.T, fixtureDir, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func copyFixture(t *testing.T, fixtureDir, workspace, name, relative string) {
	t.Helper()
	target := filepath.Join(workspace, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, readFixture(t, fixtureDir, name), 0o600); err != nil {
		t.Fatal(err)
	}
}

func scanAfterSelfImprovementArtifacts(t *testing.T, workspace string) (Report, error) {
	t.Helper()
	for rel, body := range map[string]string{
		".github/instructions/learned-checkpoint.instructions.md": "# Learned Checkpoint\n",
		".github/skills/learned-checkpoint/SKILL.md":              "# Learned Checkpoint Skill\n",
		"docs/compound/2026-12-03-checkpoint-continuity.md":       "# Checkpoint Continuity\n",
	} {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Scan(workspace)
}

func assertDocumentedFields(t *testing.T, spec, scope string, fields []string) {
	t.Helper()
	for _, field := range fields {
		row := "| `" + field + "` |"
		if !strings.Contains(spec, row) {
			t.Errorf("%s required field %q is not explicitly documented as a table row", scope, field)
		}
	}
}
