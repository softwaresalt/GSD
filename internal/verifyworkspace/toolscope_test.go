package verifyworkspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"gopkg.in/yaml.v3"
)

// memFS is an in-memory SourceFS used to build fixtures (including synthetic
// registries) without touching the repository.
type memFS map[string]string

func (m memFS) ReadFile(p string) ([]byte, error) {
	s, ok := m[p]
	if !ok {
		return nil, os.ErrNotExist
	}
	return []byte(s), nil
}

func (m memFS) List(prefix string) ([]string, error) {
	var out []string
	for k := range m {
		if k == prefix || strings.HasPrefix(k, prefix+"/") {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

// realFS copies the registry directory and the two schemas from the repository.
func realFS(t *testing.T) memFS {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	b, err := bundle.Open(repo)
	if err != nil {
		t.Fatalf("open bundle: %v", err)
	}
	t.Cleanup(func() { _ = b.Close() })
	fs := memFS{}
	names, err := b.List(registriesPath)
	if err != nil {
		t.Fatalf("list registries: %v", err)
	}
	for _, n := range append(names, workspaceProfileSch, harnessConfigSch) {
		raw, err := b.ReadFile(n)
		if err != nil {
			t.Fatalf("read %s: %v", n, err)
		}
		fs[n] = string(raw)
	}
	return fs
}

// syntheticRegistry is a minimal registry for a tool name that exists nowhere
// else in the repository, renderer, templates or tests.
func syntheticRegistry(tool, createOp string, features string) string {
	return fmt.Sprintf(`tool_name: %q
features:
%s
operations:
  create_task:
    mcp_tool: %q
status_values:
  queued: "synthetic-queued"
field_mapping:
  labels: "synthetic-labels"
`, tool, features, createOp)
}

func activeVars(extra map[string]string) map[string]string {
	v := map[string]string{
		"BACKLOG_TOOL_NAME": "backlogit",
		"OP_CREATE_MCP":     "ACTIVE_CREATE",
		"STATUS_QUEUED":     "ACTIVE_QUEUED",
		"FIELD_LABELS":      "ACTIVE_LABELS",
	}
	for k, val := range extra {
		v[k] = val
	}
	return v
}

func blockSrc(tool, body string) string {
	head := "{{#TOOL_SCOPE}}"
	if tool != "" {
		head = "{{#TOOL_SCOPE " + tool + "}}"
	}
	return "before\n" + head + "\n" + body + "\n{{/TOOL_SCOPE}}\nafter\n"
}

func registryCreateOp(t *testing.T, fs memFS, file string) string {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(fs[file]), &m); err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	ops, _ := m["operations"].(map[string]any)
	ct, _ := ops["create_task"].(map[string]any)
	return fmt.Sprint(ct["mcp_tool"])
}

// 156.002-T: a block binds to the tool it declares, not the active tool.
func TestToolScopeBlockResolvesAgainstDeclaredTool(t *testing.T) {
	fs := realFS(t)
	ctx := LoadToolScopeContext(fs)
	if ctx.Err != nil {
		t.Fatalf("156.002-T:declared-tool: context error: %v", ctx.Err)
	}
	want := registryCreateOp(t, fs, registriesPath+"/backlog-md.registry.yaml")
	got, err := RenderTemplateWithToolScopes("x.tmpl", blockSrc("backlog-md", "use `{{OP_CREATE_MCP}}`"), activeVars(nil), ctx)
	if err != nil {
		t.Fatalf("156.002-T:declared-tool: %v", err)
	}
	if got != "before\nuse `"+want+"`\nafter\n" {
		t.Fatalf("156.002-T:declared-tool: got %q want create op %q", got, want)
	}
}

// A block for the active tool resolves with the active variables unchanged.
func TestToolScopeActiveToolBlockUsesActiveVariables(t *testing.T) {
	fs := realFS(t)
	ctx := LoadToolScopeContext(fs)
	got, err := RenderTemplateWithToolScopes("x.tmpl", blockSrc("backlogit", "use `{{OP_CREATE_MCP}}`"), activeVars(nil), ctx)
	if err != nil || got != "before\nuse `ACTIVE_CREATE`\nafter\n" {
		t.Fatalf("156.002-T:active-tool: got %q err %v", got, err)
	}
}

// H1: an unbound or unknown tool is a hard error, never a fallback.
func TestToolScopeFailsClosedOnUnboundOrUnknownTool(t *testing.T) {
	ctx := LoadToolScopeContext(realFS(t))
	_, err := RenderTemplateWithToolScopes("a.tmpl", blockSrc("", "x"), activeVars(nil), ctx)
	if err == nil || !strings.Contains(err.Error(), "a.tmpl") || !strings.Contains(err.Error(), "declares no tool") {
		t.Fatalf("156.002-T:H1-unbound: want named error, got %v", err)
	}
	_, err = RenderTemplateWithToolScopes("b.tmpl", blockSrc("no-such-tool", "x"), activeVars(nil), ctx)
	if err == nil || !strings.Contains(err.Error(), "b.tmpl") || !strings.Contains(err.Error(), "no-such-tool") ||
		!strings.Contains(err.Error(), registriesPath) || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("156.002-T:H1-unknown: want error naming file, tool and both sources, got %v", err)
	}
}

// The no-registry sentinel is accepted by identity and has no registry values.
func TestToolScopeNoRegistrySentinel(t *testing.T) {
	fs := realFS(t)
	ctx := LoadToolScopeContext(fs)
	if !ctx.Accepted["manual"] {
		t.Fatalf("156.002-T:sentinel: schema-declared sentinel not accepted: %v", ctx.Accepted)
	}
	if _, has := ctx.Vars["manual"]; has {
		t.Fatalf("156.002-T:sentinel: a no-registry tool must carry no registry variables")
	}
	got, err := RenderTemplateWithToolScopes("m.tmpl", blockSrc("manual", "append to the stash file"), activeVars(nil), ctx)
	if err != nil || got != "before\nappend to the stash file\nafter\n" {
		t.Fatalf("156.002-T:sentinel-plain: got %q err %v", got, err)
	}
	_, err = RenderTemplateWithToolScopes("m.tmpl", blockSrc("manual", "use {{OP_CREATE_MCP}}"), activeVars(nil), ctx)
	if err == nil || !strings.Contains(err.Error(), "no registry") {
		t.Fatalf("156.002-T:sentinel-token: registry token under a no-registry tool must fail closed, got %v", err)
	}
}

// A no-registry tool that is also the active tool must still reject registry-bound
// tokens, even when the manifest retained non-empty registry values.
func TestToolScopeNoRegistryToolActiveRejectsRegistryTokens(t *testing.T) {
	ctx := LoadToolScopeContext(realFS(t))
	vars := activeVars(map[string]string{"BACKLOG_TOOL_NAME": "manual", "OP_CREATE_MCP": "retained_op"})
	_, err := RenderTemplateWithToolScopes("m2.tmpl", blockSrc("manual", "use {{OP_CREATE_MCP}}"), vars, ctx)
	if err == nil || !strings.Contains(err.Error(), "no registry") {
		t.Fatalf("156.002-T:sentinel-active: want fail-closed error, got %v", err)
	}
}

// H6a: a synthetic registry with a NEW tool_name resolves with no code edit.
func TestToolScopeDerivesAcceptedSetFromRegistries(t *testing.T) {
	fs := realFS(t)
	fs[registriesPath+"/synthetic.registry.yaml"] = syntheticRegistry("synthetic-tool", "SYN_CREATE", "  shipments: true")
	ctx := LoadToolScopeContext(fs)
	if ctx.Err != nil {
		t.Fatalf("156.002-T:H6a: context error: %v", ctx.Err)
	}
	got, err := RenderTemplateWithToolScopes("s.tmpl", blockSrc("synthetic-tool", "{{OP_CREATE_MCP}} {{STATUS_QUEUED}}"), activeVars(nil), ctx)
	if err != nil || got != "before\nSYN_CREATE synthetic-queued\nafter\n" {
		t.Fatalf("156.002-T:H6a: got %q err %v", got, err)
	}
}

// H6a: a schema enum value that is neither registry-derived nor the sentinel
// fails closed, naming the value and both sources.
func TestToolScopeSchemaEnumDivergenceFailsClosed(t *testing.T) {
	fs := realFS(t)
	fs[harnessConfigSch] = strings.Replace(fs[harnessConfigSch], `"manual"`, `"manual",
            "rogue-tool"`, 1)
	ctx := LoadToolScopeContext(fs)
	if ctx.Err == nil || !strings.Contains(ctx.Err.Error(), "rogue-tool") ||
		!strings.Contains(ctx.Err.Error(), registriesPath) || !strings.Contains(ctx.Err.Error(), "schema") {
		t.Fatalf("156.002-T:H6a-divergence: got %v", ctx.Err)
	}
	if _, err := RenderTemplateWithToolScopes("d.tmpl", blockSrc("backlog-md", "x"), activeVars(nil), ctx); err == nil {
		t.Fatalf("156.002-T:H6a-divergence: render must fail closed when the context is invalid")
	}
}

// H6b: feature flags never influence block resolution.
func TestToolScopeIgnoresFeatureFlags(t *testing.T) {
	render := func(features string) string {
		fs := realFS(t)
		fs[registriesPath+"/synthetic.registry.yaml"] = syntheticRegistry("synthetic-tool", "SYN_CREATE", features)
		ctx := LoadToolScopeContext(fs)
		got, err := RenderTemplateWithToolScopes("f.tmpl", blockSrc("synthetic-tool", "{{OP_CREATE_MCP}}"), activeVars(nil), ctx)
		if err != nil {
			t.Fatalf("156.002-T:H6b: %v", err)
		}
		return got
	}
	a := render("  shipments: true\n  sizing: true")
	b := render("  shipments: false\n  stash: false\n  telemetry: true")
	c := render("  other: true")
	if a != b || b != c {
		t.Fatalf("156.002-T:H6b: feature flags changed resolution: %q %q %q", a, b, c)
	}
}

// H6c: nested and malformed constructs are hard errors naming file and line.
func TestToolScopeFailsClosedOnNestingAndMalformedMarkers(t *testing.T) {
	ctx := LoadToolScopeContext(realFS(t))
	cases := map[string]string{
		"nested":     "{{#TOOL_SCOPE backlog-md}}\n{{#TOOL_SCOPE backlogit}}\nx\n{{/TOOL_SCOPE}}\n{{/TOOL_SCOPE}}\n",
		"omit":       "{{#TOOL_SCOPE backlog-md}}\n" + omitMarker + "{{OP_CREATE_MCP}}\n{{/TOOL_SCOPE}}\n",
		"unclosed":   "{{#TOOL_SCOPE backlog-md}}\nx\n",
		"stray":      "x\n{{/TOOL_SCOPE}}\n",
		"inline":     "prose {{#TOOL_SCOPE backlog-md}} more\n",
		"omit-block": omitMarker + "{{#TOOL_SCOPE backlog-md}}\n",
	}
	for name, src := range cases {
		_, err := RenderTemplateWithToolScopes("n.tmpl", src, activeVars(nil), ctx)
		if err == nil || !strings.Contains(err.Error(), "n.tmpl") || !strings.Contains(err.Error(), "line") {
			t.Errorf("156.002-T:H6c-%s: want a named error with a line, got %v", name, err)
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// A token the tool's registry leaves empty must fail closed inside a block.
func TestToolScopeFailsClosedOnEmptyRegistryValue(t *testing.T) {
	fs := realFS(t)
	fs[registriesPath+"/synthetic.registry.yaml"] = syntheticRegistry("synthetic-tool", "SYN_CREATE", "  shipments: true")
	ctx := LoadToolScopeContext(fs)
	_, err := RenderTemplateWithToolScopes("e.tmpl", blockSrc("synthetic-tool", "{{FIELD_TITLE}}"), activeVars(map[string]string{"FIELD_TITLE": "ACTIVE_TITLE"}), ctx)
	if err == nil || !strings.Contains(err.Error(), "e.tmpl") || !strings.Contains(err.Error(), "FIELD_TITLE") {
		t.Fatalf("156.002-T:empty-value: want a named error, got %v", err)
	}
}

var scopeMarkerRe = regexp.MustCompile(`\{\{[#/]TOOL_SCOPE`)

// repoTemplates lists every template file under templates/ (slash paths).
func repoTemplates(t *testing.T) (string, []string) {
	t.Helper()
	repo := harnessArchitectRepoRoot(t)
	var out []string
	root := filepath.Join(repo, "templates")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".tmpl") {
			rel, _ := filepath.Rel(repo, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk templates: %v", err)
	}
	sort.Strings(out)
	return repo, out
}

// legacyRender is the pre-SHIP-6 reference: plain sorted substitution.
func legacyRender(source string, vars map[string]string) string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := source
	for _, k := range keys {
		out = strings.ReplaceAll(out, "{{"+k+"}}", vars[k])
	}
	return out
}

func varsFor(src string) map[string]string {
	v := map[string]string{}
	for _, m := range placeholderNameRe.FindAllStringSubmatch(src, -1) {
		v[m[1]] = "v-" + m[1]
	}
	v["BACKLOG_TOOL_NAME"] = "backlogit"
	return v
}

// expectedToolScopedTemplates is the enumerated H3 corpus: a template using the
// construct must be added here deliberately, never silently.
var expectedToolScopedTemplates = []string{
	"templates/agents/_ship.agent.md.tmpl",
	"templates/agents/_stage.agent.md.tmpl",
	"templates/skills/brainstorm/SKILL.md.tmpl",
	"templates/skills/deliberate/SKILL.md.tmpl",
	"templates/skills/spike/SKILL.md.tmpl",
}

// H3: templates without tool-scoped blocks render byte-identically to the
// legacy reference (normalized), and the tool-scoped set is exactly enumerated.
func TestToolScopeWholeCorpusParity(t *testing.T) {
	repo, all := repoTemplates(t)
	ctx := LoadToolScopeContext(realFS(t))
	var scoped []string
	for _, rel := range all {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if scopeMarkerRe.MatchString(src) {
			scoped = append(scoped, rel)
			continue
		}
		vars := varsFor(src)
		got, err := RenderTemplateWithToolScopes(rel, src, vars, ctx)
		if err != nil {
			t.Errorf("156.002-T:H3: %s: %v", rel, err)
			continue
		}
		// Independent reference: plain sorted substitution. A template that opts
		// into line omission is compared with every gate configured, where the
		// only difference allowed is the removed marker prefix.
		want := legacyRender(strings.ReplaceAll(src, omitMarker, ""), vars)
		if got != want {
			t.Errorf("156.002-T:H3: %s is not byte-identical to the reference render", rel)
		}
	}
	if strings.Join(scoped, ",") != strings.Join(expectedToolScopedTemplates, ",") {
		t.Errorf("156.002-T:H3: tool-scoped template set changed: got %v want %v", scoped, expectedToolScopedTemplates)
	}
}

// H2 + defect: every enumerated template renders cleanly for every supported
// registry binding, and each backlog-md branch carries backlog-md values.
func TestToolScopedTemplatesRenderForEveryBinding(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	fs := realFS(t)
	ctx := LoadToolScopeContext(fs)
	if ctx.Err != nil {
		t.Fatalf("156.002-T:H2: context error: %v", ctx.Err)
	}
	for _, rel := range expectedToolScopedTemplates {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		for _, tool := range sortedKeys(ctx.Vars) {
			vars := varsFor(src)
			vars["BACKLOG_TOOL_NAME"] = tool
			for k, v := range ctx.Vars[tool] {
				vars[k] = v
			}
			got, err := RenderTemplateWithToolScopes(rel, src, vars, ctx)
			if err != nil {
				t.Fatalf("156.002-T:H2: %s/%s: %v", rel, tool, err)
			}
			if left := placeholderTokenRe.FindAllString(got, -1); len(left) != 0 {
				t.Errorf("156.002-T:H2: %s/%s: unresolved placeholders %v", rel, tool, left)
			}
			if strings.Contains(got, "TOOL_SCOPE") {
				t.Errorf("156.002-T:H2: %s/%s: scope marker survived", rel, tool)
			}
			phrase := "`backlog-md` is the installed backlog tool"
			idx := strings.Index(got, phrase)
			if idx < 0 {
				t.Fatalf("156.002-T:defect: %s/%s: backlog-md branch missing from render", rel, tool)
			}
			end := idx + 420
			if end > len(got) {
				end = len(got)
			}
			window := got[idx:end]
			foundMD := false
			for _, key := range []string{"OP_CREATE_MCP", "OP_COMPLETE_MCP"} {
				mdVal, bVal := ctx.Vars["backlog-md"][key], ctx.Vars["backlogit"][key]
				if mdVal == "" || mdVal == bVal {
					continue
				}
				if strings.Contains(window, bVal) && bVal != "" {
					t.Errorf("156.002-T:defect: %s/%s: backlog-md branch carries the backlogit value %q for %s", rel, tool, bVal, key)
				}
				if strings.Contains(window, mdVal) {
					foundMD = true
				}
			}
			if !foundMD {
				t.Errorf("156.002-T:defect: %s/%s: backlog-md branch carries no backlog-md operation value", rel, tool)
			}
		}
	}
}
