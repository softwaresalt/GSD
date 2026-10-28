package checkpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Structural verification of the ACTIVATED system (172.010-T). Surface sets are
// DERIVED BY ENUMERATION (inventory entries, registry files found on disk), never
// hardcoded to the surfaces known today.

const repoRoot = "../.."

func readRepo(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func sha256LF(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func loadRealInventory(t *testing.T) Inventory {
	t.Helper()
	inv, err := LoadInventory(filepath.Join(repoRoot, filepath.FromSlash(InventoryPath)))
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

// 1. The inventory reconciles and exactly one entry is raw-allowed.
func TestActivatedInventoryReconcilesWithExactlyOneRawAllowedEntry(t *testing.T) {
	vs, err := VerifyWorkspace(repoRoot, VerifyOptions{EnforceProhibition: true})
	if err != nil || len(vs) != 0 {
		t.Fatalf("inventory must reconcile (bijection + prohibition): %v %+v", err, vs)
	}
	raw := 0
	for _, e := range loadRealInventory(t).Entries {
		if e.RawAllowed {
			raw++
			if e.Kind != KindAdapter {
				t.Errorf("the raw-allowed entry %s must be the adapter implementation", e.ID)
			}
		}
	}
	if raw != 1 {
		t.Fatalf("exactly one raw-allowed entry required, found %d", raw)
	}
}

// 2. No surface outside the adapter reaches the raw operation: asserted through the
// typed inventory and the tool declarations of every inventoried agent surface.
func TestNoInventoriedProducerDeclaresTheRawTool(t *testing.T) {
	for _, e := range loadRealInventory(t).Entries {
		if e.Kind != KindAgent {
			continue
		}
		for _, surf := range e.Surfaces {
			body := readRepo(t, surf)
			tools := frontmatterTools(body)
			if tools == "" {
				t.Errorf("%s: no tools declaration found", surf)
				continue
			}
			if strings.Contains(tools, RawCreateTool) {
				t.Errorf("%s declares the raw create tool", surf)
			}
			if strings.Contains(tools, "'backlogit/*'") || strings.Contains(tools, "backlogit/*") {
				t.Errorf("%s keeps the backlogit wildcard, which grants the raw create tool", surf)
			}
			if strings.HasPrefix(surf, "templates/") {
				if !strings.Contains(tools, "{{BACKLOG_TOOLS_GUARDED}}") || strings.Contains(tools, "{{BACKLOG_TOOLS}}") {
					t.Errorf("%s must declare tools through {{BACKLOG_TOOLS_GUARDED}}: %q", surf, tools)
				}
			} else {
				declared := 0
				for _, entry := range strings.Split(strings.TrimPrefix(tools, "tools:"), ",") {
					entry = strings.TrimSpace(entry)
					if !strings.HasPrefix(entry, "backlogit/") {
						continue
					}
					declared++
					if !containsString(BacklogitTools, strings.TrimPrefix(entry, "backlogit/")) {
						t.Errorf("%s declares a backlogit tool outside the enumerated set: %s", surf, entry)
					}
				}
				if declared == 0 {
					t.Errorf("%s declares no enumerated backlogit tools", surf)
				}
			}
		}
	}
}

func frontmatterTools(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "tools:") {
			return line
		}
		if strings.HasPrefix(line, "# ") {
			break
		}
	}
	return ""
}

// .mcp.json: the backlogit server grant is the same enumerated list (no wildcard,
// no raw create); the gsd grant equals the registry projection.
func TestMCPConfigNarrowedToTheSameEnumeratedSet(t *testing.T) {
	var cfg struct {
		MCPServers map[string]struct {
			Tools []string `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(readRepo(t, ".mcp.json")), &cfg); err != nil {
		t.Fatal(err)
	}
	got := cfg.MCPServers["backlogit"].Tools
	for _, tool := range got {
		if strings.Contains(tool, "*") || tool == RawCreateTool {
			t.Errorf("backlogit grant must not contain %q", tool)
		}
	}
	if !reflect.DeepEqual(got, BacklogitTools) {
		t.Errorf(".mcp.json backlogit tools differ from the enumerated list")
	}
	gsd := cfg.MCPServers["gsd"].Tools
	if !containsString(gsd, "checkpoint_scan") {
		t.Errorf("gsd grant must project checkpoint_scan, got %v", gsd)
	}
	if containsString(gsd, "checkpoint_create") {
		t.Errorf("checkpoint_create is CLI-only and must not be projected over MCP")
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// 3. Every registry, derived by enumeration, maps create_checkpoint to the guarded adapter.
func enumerateRegistries(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	for _, dir := range []string{".gsd", "templates/backlog"} {
		base := filepath.Join(root, filepath.FromSlash(dir))
		_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if strings.HasPrefix(rel, ".gsd/staging") || strings.HasPrefix(rel, ".gsd/gates") || strings.HasPrefix(rel, ".gsd/runtime") {
					return fs.SkipDir
				}
				return nil
			}
			name := strings.ToLower(d.Name())
			if strings.Contains(name, "registry") && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml.tmpl")) {
				found = append(found, rel)
			}
			return nil
		})
	}
	sort.Strings(found)
	return found
}

// registryViolation reports a create_checkpoint mapping that is not the guarded adapter.
func registryViolation(doc []byte) string {
	var reg struct {
		Operations map[string]struct {
			MCPTool    string `yaml:"mcp_tool"`
			CLICommand string `yaml:"cli_command"`
		} `yaml:"operations"`
	}
	if err := yaml.Unmarshal(doc, &reg); err != nil {
		return "unparseable registry"
	}
	op, ok := reg.Operations["create_checkpoint"]
	if !ok {
		return ""
	}
	if op.MCPTool != "" {
		return "create_checkpoint declares an MCP tool: " + op.MCPTool
	}
	if !strings.HasPrefix(op.CLICommand, "gsd checkpoint create ") || strings.Contains(op.CLICommand, "backlogit ") {
		return "create_checkpoint is not the guarded adapter: " + op.CLICommand
	}
	return ""
}

func TestEveryRegistryMapsTheGuardedOperation(t *testing.T) {
	regs := enumerateRegistries(t, repoRoot)
	mapped := 0
	for _, rel := range regs {
		raw := readRepo(t, rel)
		if v := registryViolation([]byte(raw)); v != "" {
			t.Errorf("%s: %s", rel, v)
		}
		if strings.Contains(raw, "create_checkpoint:") {
			mapped++
		}
	}
	if mapped < 2 {
		t.Fatalf("enumeration must find the installed and template registries mapping create_checkpoint, found %d in %v", mapped, regs)
	}
}

// The enumeration is not hardcoded: a newly added registry carrying the raw mapping is caught.
func TestRegistryEnumerationCatchesANewRawRegistry(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		".gsd/backlog-registry.yaml":                     "operations:\n  create_checkpoint:\n    cli_command: \"gsd checkpoint create --state-dump-file {{state_dump_file}}\"\n",
		"templates/backlog/registries/new.registry.yaml": "operations:\n  create_checkpoint:\n    mcp_tool: \"backlogit_create_checkpoint\"\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	regs := enumerateRegistries(t, root)
	if len(regs) != 2 {
		t.Fatalf("enumeration found %v", regs)
	}
	bad := 0
	for _, rel := range regs {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if registryViolation(b) != "" {
			bad++
		}
	}
	if bad != 1 {
		t.Fatalf("exactly the new raw registry must fail, got %d failures", bad)
	}
}

// 4. Installed and template copies agree on every activated surface.
func TestInstalledAndTemplateCopiesAgree(t *testing.T) {
	contract := func(body string) string {
		i := strings.Index(body, "### Checkpoint Payload Contract")
		j := strings.Index(body, "## Traceability Protocol")
		if i < 0 || j < i {
			t.Fatal("checkpoint contract section not found")
		}
		return body[i:j]
	}
	inst := contract(readRepo(t, ".github/instructions/backlogit.instructions.md"))
	tmpl := contract(readRepo(t, "templates/instructions/backlogit.instructions.md.tmpl"))
	if inst != tmpl {
		t.Error("installed and template Checkpoint Payload Contract blocks must be byte-identical")
	}
	// Every inventory entry's surfaces carry the same marker id and invoke the adapter.
	for _, e := range loadRealInventory(t).Entries {
		if e.Kind != KindAgent {
			continue
		}
		for _, surf := range e.Surfaces {
			body := readRepo(t, surf)
			if !strings.Contains(body, "checkpoint-producer: id="+e.ID+" via=adapter") {
				t.Errorf("%s lacks the %s marker", surf, e.ID)
			}
			if !strings.Contains(body, "gsd checkpoint create --state-dump-file") {
				t.Errorf("%s does not invoke the guarded adapter", surf)
			}
			if !strings.Contains(body, "gsd checkpoint scan --json") {
				t.Errorf("%s does not wire the startup scan", surf)
			}
		}
	}
}

// 5. The authoritative contract no longer advertises the raw create operation as a producer path.
func TestContractNoLongerAdvertisesRawCreate(t *testing.T) {
	for _, rel := range []string{".github/instructions/backlogit.instructions.md", "templates/instructions/backlogit.instructions.md.tmpl"} {
		body := readRepo(t, rel)
		i := strings.Index(body, "### Checkpoint Payload Contract")
		j := strings.Index(body, "## Traceability Protocol")
		section := body[i:j]
		if !strings.Contains(section, "gsd checkpoint create") {
			t.Errorf("%s: contract must name the guarded adapter", rel)
		}
		if strings.Contains(section, "official create operation — MCP") || strings.Contains(section, "`backlogit checkpoint create --state-dump` —") {
			t.Errorf("%s: contract still advertises the raw create operation", rel)
		}
		if !strings.Contains(section, "never calls the raw create operation directly") && !strings.Contains(section, "a producer never calls the raw create operation directly") {
			t.Errorf("%s: contract must state the prohibition", rel)
		}
	}
}

// 6. The install manifest reports no drift for every tracked file the activation modified.
func TestManifestReportsNoDriftForActivatedSurfaces(t *testing.T) {
	var m struct {
		Artifacts []struct {
			Path     string `yaml:"path"`
			Checksum string `yaml:"checksum"`
		} `yaml:"artifacts"`
	}
	if err := yaml.Unmarshal([]byte(readRepo(t, ".gsd/harness-manifest.yaml")), &m); err != nil {
		t.Fatal(err)
	}
	sums := map[string][]string{}
	for _, a := range m.Artifacts {
		sums[a.Path] = append(sums[a.Path], a.Checksum)
	}
	activated := []string{
		".github/instructions/backlogit.instructions.md", ".github/agents/_ship.agent.md", ".github/agents/_stage.agent.md",
		".gsd/backlog-registry.yaml", ".github/skills/install-harness/SKILL.md",
		".mcp.json", "templates/agents/_ship.agent.md.tmpl", "templates/agents/_stage.agent.md.tmpl",
		"templates/instructions/backlogit.instructions.md.tmpl", "templates/backlog/registries/backlogit.registry.yaml",
		"schemas/checkpoint-producer-inventory.json",
	}
	for _, p := range activated {
		got, tracked := sums[p]
		if !tracked {
			t.Logf("not manifest-tracked (recorded explicitly): %s", p)
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: expected exactly one manifest entry, found %d", p, len(got))
			continue
		}
		if want := sha256LF(readRepo(t, p)); got[0] != want {
			t.Errorf("manifest drift for %s: manifest=%s on-disk=%s", p, got[0], want)
		}
	}
	for _, p := range []string{".github/agents/_ship.agent.md", ".github/agents/_stage.agent.md", ".github/instructions/backlogit.instructions.md", ".gsd/backlog-registry.yaml"} {
		if _, tracked := sums[p]; !tracked {
			t.Errorf("%s must be manifest-tracked", p)
		}
	}
}
