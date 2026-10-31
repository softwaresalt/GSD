package verifyworkspace

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// registryOverrideAllowList is the CLOSED set of template-owned paths whose
// installed value may legitimately differ because they encode where this
// machine finds the backlog tool (157.002-T, binding H3b). Widening it must be
// a visible edit to this list under review.
var registryOverrideAllowList = map[string]bool{
	"mcp_server.command":   true,
	"mcp_server.transport": true,
	"cli.binary":           true,
	"directory":            true,
}

// parityResult separates fatal differences from informational notes.
type parityResult struct {
	failures []string
	infos    []string
}

// isCLICommandPath reports whether path is operations.<name>.cli_command.
func isCLICommandPath(path string) bool {
	parts := strings.Split(path, ".")
	return len(parts) == 3 && parts[0] == "operations" && parts[2] == "cli_command"
}

// normalizeCLIWhitespace collapses interior whitespace runs. It is applied to
// operations.*.cli_command values only (binding H3a(e)).
func normalizeCLIWhitespace(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	return strings.Join(strings.Fields(s), " ")
}

// compareRegistryParity walks the parsed template recursively and requires an
// equal value at the same path in installed, unless the path is in the
// override allow-list. Installed-only paths are reported as INFO only.
func compareRegistryParity(template, installed any) parityResult {
	var res parityResult
	walkParity("", template, installed, true, &res)
	collectInstalledOnly("", template, installed, &res)
	sort.Strings(res.failures)
	sort.Strings(res.infos)
	return res
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

func walkParity(path string, tv, iv any, present bool, res *parityResult) {
	overridable := registryOverrideAllowList[path]
	switch t := tv.(type) {
	case map[string]any:
		im, ok := iv.(map[string]any)
		if !present || !ok {
			if overridable {
				res.infos = append(res.infos, fmt.Sprintf("INFO override-eligible path %q differs or is absent", path))
				return
			}
			res.failures = append(res.failures, fmt.Sprintf("path %q: template is a map, installed is missing or not a map", pathOrRoot(path)))
			return
		}
		for k, child := range t {
			iChild, has := im[k]
			walkParity(joinPath(path, k), child, iChild, has, res)
		}
	case []any:
		is, ok := iv.([]any)
		if !present || !ok {
			if overridable {
				res.infos = append(res.infos, fmt.Sprintf("INFO override-eligible path %q differs or is absent", path))
				return
			}
			res.failures = append(res.failures, fmt.Sprintf("path %q: template is a sequence, installed is missing or not a sequence", path))
			return
		}
		for i, child := range t {
			idxPath := fmt.Sprintf("%s[%d]", path, i)
			if i >= len(is) {
				res.failures = append(res.failures, fmt.Sprintf("path %q: missing from installed", idxPath))
				continue
			}
			walkParity(idxPath, child, is[i], true, res)
		}
		if len(is) > len(t) {
			res.infos = append(res.infos, fmt.Sprintf("INFO installed-only sequence members at %q (%d extra)", path, len(is)-len(t)))
		}
	default:
		if !present {
			if overridable {
				res.infos = append(res.infos, fmt.Sprintf("INFO override-eligible path %q absent from installed", path))
				return
			}
			res.failures = append(res.failures, fmt.Sprintf("path %q: missing from installed (missing is not equal)", path))
			return
		}
		a, b := tv, iv
		if isCLICommandPath(path) {
			a, b = normalizeCLIWhitespace(a), normalizeCLIWhitespace(b)
		}
		if reflect.DeepEqual(a, b) {
			return
		}
		if overridable {
			res.infos = append(res.infos, fmt.Sprintf("INFO override-eligible path %q differs: template=%v installed=%v", path, tv, iv))
			return
		}
		if strings.HasPrefix(path, "features.") && tv == true && iv == false {
			res.failures = append(res.failures, fmt.Sprintf("feature flag %q flipped true->false in installed (capability downgrade disarms a gate)", path))
			return
		}
		res.failures = append(res.failures, fmt.Sprintf("path %q: template=%v installed=%v", path, tv, iv))
	}
}

func pathOrRoot(p string) string {
	if p == "" {
		return "<root>"
	}
	return p
}

// collectInstalledOnly reports map keys that exist only in installed as INFO.
func collectInstalledOnly(path string, tv, iv any, res *parityResult) {
	tm, tok := tv.(map[string]any)
	im, iok := iv.(map[string]any)
	if !tok || !iok {
		return
	}
	for k, child := range im {
		p := joinPath(path, k)
		tc, has := tm[k]
		if !has {
			res.infos = append(res.infos, fmt.Sprintf("INFO installed-only path %q", p))
			continue
		}
		collectInstalledOnly(p, tc, child, res)
	}
}

// readRegistry reads and parses a registry file. Any read or parse failure, or
// an empty document, is an error so callers fail closed (binding H3).
func readRegistry(p string) (map[string]any, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", p, err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", p, err)
	}
	if len(doc) == 0 {
		return nil, fmt.Errorf("%s parsed to an empty document", p)
	}
	return doc, nil
}

// loadRegistryFile loads a repo-relative registry, failing the test closed.
func loadRegistryFile(t *testing.T, rel string) map[string]any {
	t.Helper()
	doc, err := readRegistry(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("fail-closed: %v", err)
	}
	return doc
}

func TestInstalledBacklogitRegistryParity(t *testing.T) {
	tmpl := loadRegistryFile(t, "templates/backlog/registries/backlogit.registry.yaml")
	inst := loadRegistryFile(t, ".gsd/backlog-registry.yaml")
	res := compareRegistryParity(tmpl, inst)
	for _, i := range res.infos {
		t.Log(i)
	}
	if len(res.failures) > 0 {
		t.Fatalf("installed registry drifted from template (%d differences):\n  %s",
			len(res.failures), strings.Join(res.failures, "\n  "))
	}
	// Guard against a vacuous walk: the walked template must be the full surface.
	ops, _ := tmpl["operations"].(map[string]any)
	if len(ops) == 0 {
		t.Fatal("template registry declares no operations; walk would be vacuous")
	}
}

func TestRegistryParityFailsClosedOnUnreadableInputs(t *testing.T) {
	dir := t.TempDir()
	if _, err := readRegistry(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("expected a read error for a missing registry file")
	}
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("operations: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRegistry(bad); err == nil {
		t.Fatal("expected a parse error for malformed YAML")
	}
	empty := filepath.Join(dir, "empty.yaml")
	if err := os.WriteFile(empty, []byte("# nothing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRegistry(empty); err == nil {
		t.Fatal("expected an error for an empty registry document")
	}
}

func TestRegistryTemplateBaselineCounts(t *testing.T) {
	bl := loadRegistryFile(t, "templates/backlog/registries/backlogit.registry.yaml")
	ops, _ := bl["operations"].(map[string]any)
	feats, _ := bl["features"].(map[string]any)
	if len(ops) != 54 || len(feats) != 23 {
		t.Fatalf("backlogit template baseline changed: %d operations, %d features (want 54, 23); update the docs that state these counts", len(ops), len(feats))
	}
	if feats["sizing"] != true || feats["scheduler_baseline_claim"] != false {
		t.Fatalf("backlogit features.sizing/scheduler_baseline_claim = %v/%v, want true/false", feats["sizing"], feats["scheduler_baseline_claim"])
	}
	if _, ok := ops["stash_remove"]; !ok {
		t.Fatal("stash_remove must stay declared for registry parity")
	}
	md := loadRegistryFile(t, "templates/backlog/registries/backlog-md.registry.yaml")
	mdOps, _ := md["operations"].(map[string]any)
	if len(mdOps) != 11 {
		t.Fatalf("backlog-md declares %d operations, want 11; update docs/backlog-integration.md", len(mdOps))
	}
}

func parityFixture(t *testing.T, src string) any {
	t.Helper()
	var doc any
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatalf("fixture parse: %v", err)
	}
	return doc
}

const parityBase = `
schema_version: "1.0.0"
tool_name: backlogit
directory: .backlogit
mcp_server:
  command: backlogit mcp
  transport: stdio
cli:
  binary: backlogit
operations:
  create_item:
    mcp_tool: backlogit_create_item
    cli_command: "backlogit create {{title}}"
    params:
      title: title
features:
  shipments: true
  sizing: true
`

func TestRegistryParityOverrideEligibleDifferencePasses(t *testing.T) {
	inst := strings.NewReplacer(
		"command: backlogit mcp", "command: C:/tools/backlogit.exe mcp",
		"transport: stdio", "transport: sse",
		"binary: backlogit", "binary: backlogit.exe",
		"directory: .backlogit", "directory: .backlog",
		`"backlogit create {{title}}"`, `"backlogit   create  {{title}}"`,
	).Replace(parityBase)
	res := compareRegistryParity(parityFixture(t, parityBase), parityFixture(t, inst))
	if len(res.failures) != 0 {
		t.Fatalf("override-eligible and whitespace-only differences must pass, got: %v", res.failures)
	}
	if len(res.infos) < 4 {
		t.Fatalf("expected INFO notes for the four override-eligible fields, got: %v", res.infos)
	}
}

func TestRegistryParityUnlistedDifferencesFail(t *testing.T) {
	cases := map[string]string{
		"mcp_tool changed":    strings.Replace(parityBase, "backlogit_create_item", "backlogit_other", 1),
		"param value changed": strings.Replace(parityBase, "title: title", "title: name", 1),
		"schema_version":      strings.Replace(parityBase, `"1.0.0"`, `"2.0.0"`, 1),
		"tool_name":           strings.Replace(parityBase, "tool_name: backlogit", "tool_name: other", 1),
		"feature flipped":     strings.Replace(parityBase, "sizing: true", "sizing: false", 1),
		"missing feature":     strings.Replace(parityBase, "  sizing: true\n", "", 1),
		"missing operation":   strings.Replace(parityBase, "  create_item:", "  renamed_item:", 1),
		"cli token changed":   strings.Replace(parityBase, "backlogit create", "backlogit make", 1),
		"missing top-level":   strings.Replace(parityBase, "tool_name: backlogit\n", "", 1),
		"interior ws in tool": strings.Replace(parityBase, "backlogit_create_item", "backlogit_create item", 1),
	}
	for name, inst := range cases {
		t.Run(name, func(t *testing.T) {
			res := compareRegistryParity(parityFixture(t, parityBase), parityFixture(t, inst))
			if len(res.failures) == 0 {
				t.Fatalf("expected a failure for %s", name)
			}
		})
	}
}

func TestRegistryParityFeatureFlipNamesHazard(t *testing.T) {
	inst := strings.Replace(parityBase, "sizing: true", "sizing: false", 1)
	res := compareRegistryParity(parityFixture(t, parityBase), parityFixture(t, inst))
	if len(res.failures) != 1 || !strings.Contains(res.failures[0], "flipped true->false") {
		t.Fatalf("expected a dedicated true->false flip diagnostic, got: %v", res.failures)
	}
}

func TestRegistryParityInstalledOnlyPathsAreInfo(t *testing.T) {
	inst := parityBase + "local_extension:\n  note: hello\n"
	res := compareRegistryParity(parityFixture(t, parityBase), parityFixture(t, inst))
	if len(res.failures) != 0 {
		t.Fatalf("installed-only additions must not fail: %v", res.failures)
	}
	found := false
	for _, i := range res.infos {
		if strings.Contains(i, "local_extension") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected installed-only INFO, got: %v", res.infos)
	}
}

func TestRegistryParityAllowListIsClosed(t *testing.T) {
	want := []string{"cli.binary", "directory", "mcp_server.command", "mcp_server.transport"}
	var got []string
	for k := range registryOverrideAllowList {
		got = append(got, k)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("override allow-list changed: got %v want %v", got, want)
	}
}

func TestOpAddDependencyMCPVariableDerivation(t *testing.T) {
	if got := operationVariables["add_dependency"]; got != "OP_ADD_DEPENDENCY_MCP" {
		t.Fatalf("operationVariables[add_dependency] = %q, want OP_ADD_DEPENDENCY_MCP", got)
	}
	doc := loadRegistryFile(t, ".gsd/backlog-registry.yaml")
	if got := registryScopedVariables(doc)["OP_ADD_DEPENDENCY_MCP"]; got != "backlogit_add_dependency" {
		t.Fatalf("registryScopedVariables OP_ADD_DEPENDENCY_MCP = %q, want backlogit_add_dependency", got)
	}
	vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, map[string]any{}, map[string]any{}, doc, false)
	if got := vars["OP_ADD_DEPENDENCY_MCP"]; got != "backlogit_add_dependency" {
		t.Fatalf("deriveTemplateVariables OP_ADD_DEPENDENCY_MCP = %q, want backlogit_add_dependency", got)
	}
	md := loadRegistryFile(t, "templates/backlog/registries/backlog-md.registry.yaml")
	if got, ok := registryScopedVariables(md)["OP_ADD_DEPENDENCY_MCP"]; !ok || got != "" {
		t.Fatalf("backlog-md must derive an empty OP_ADD_DEPENDENCY_MCP, got %q (present=%v)", got, ok)
	}
}

func TestBacklogMdRegistryCommandAndShipmentsDeclaration(t *testing.T) {
	doc := loadRegistryFile(t, "templates/backlog/registries/backlog-md.registry.yaml")
	mcp, _ := doc["mcp_server"].(map[string]any)
	if got := mcp["command"]; got != "bunx backlog.md mcp start" {
		t.Fatalf("backlog-md mcp_server.command = %v, want %q", got, "bunx backlog.md mcp start")
	}
	features, _ := doc["features"].(map[string]any)
	v, ok := features["shipments"]
	if !ok {
		t.Fatal("backlog-md features.shipments must be declared explicitly")
	}
	if v != false {
		t.Fatalf("backlog-md features.shipments = %v, want false", v)
	}
}
