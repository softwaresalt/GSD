package verifyworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

const (
	opContractHeading       = "### Operation Substrate Invocation Contract (P-001 / D1)"
	opContractHeadingPrefix = "### Operation Substrate Invocation Contract"
)

var (
	opContractMirrors   = []string{".github/agents/_ship.agent.md", ".github/agents/_stage.agent.md"}
	opContractTemplates = []string{"templates/agents/_ship.agent.md.tmpl", "templates/agents/_stage.agent.md.tmpl"}
	opPlaceholderRe     = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)
)

func opReadRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRootRel, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func opSHA256LF(s string) string {
	sum := sha256.Sum256([]byte(strings.ReplaceAll(s, "\r\n", "\n")))
	return hex.EncodeToString(sum[:])
}

// opContractSection returns the contract subsection: the heading line through
// the line before the next heading of level <= 3, ignoring fenced code.
func opContractSection(content string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	start, inFence := -1, false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if start < 0 {
			if strings.HasPrefix(l, opContractHeadingPrefix) {
				start = i
			}
			continue
		}
		if level := opHeadingLevel(l); level > 0 && level <= 3 {
			return strings.Join(lines[start:i], "\n"), true
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(lines[start:], "\n"), true
}

func opHeadingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || len(line) <= n || line[n] != ' ' {
		return 0
	}
	return n
}

// opHeadingViolations applies MD001 (no skipped levels), MD025 (one H1) and
// MD041 (first content line is an H1) to a Markdown document.
func opHeadingViolations(content string) []string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	i := 0
	if len(lines) > 0 && lines[0] == "---" {
		for i = 1; i < len(lines) && lines[i] != "---"; i++ {
		}
		i++
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	var v []string
	if i >= len(lines) || opHeadingLevel(lines[i]) != 1 {
		v = append(v, "MD041: first content line is not a top-level heading")
	}
	prev, h1, inFence := 0, 0, false
	for ; i < len(lines); i++ {
		l := lines[i]
		if strings.HasPrefix(l, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level := opHeadingLevel(l)
		if level == 0 {
			continue
		}
		if level == 1 {
			h1++
			if h1 > 1 {
				v = append(v, "MD025: multiple top-level headings: "+l)
			}
		}
		if prev > 0 && level > prev+1 {
			v = append(v, "MD001: heading level jumps from "+string(rune('0'+prev))+" to "+string(rune('0'+level))+": "+l)
		}
		prev = level
	}
	return v
}

type opMCPServer struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Tools   []string `json:"tools"`
}

type opManifest struct {
	Artifacts []struct {
		Path     string `yaml:"path"`
		Checksum string `yaml:"checksum"`
	} `yaml:"artifacts"`
	VariablesUsed map[string]any `yaml:"variables_used"`
}

func opLoadManifest(t *testing.T) opManifest {
	t.Helper()
	var m opManifest
	if err := yaml.Unmarshal([]byte(opReadRepoFile(t, ".gsd/harness-manifest.yaml")), &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

func opRequireManifestChecksums(t *testing.T, m opManifest) {
	t.Helper()
	for _, rel := range opContractMirrors {
		var matches []string
		for _, a := range m.Artifacts {
			if a.Path == rel {
				matches = append(matches, a.Checksum)
			}
		}
		if len(matches) != 1 {
			t.Errorf("manifest must carry exactly one artifacts entry for %s, found %d", rel, len(matches))
			continue
		}
		if got := opSHA256LF(opReadRepoFile(t, rel)); got != matches[0] {
			t.Errorf("manifest checksum for %s = %s, on-disk LF sha256 = %s", rel, matches[0], got)
		}
	}
}

// TestOperationSubstrateActivationContract accepts exactly two states: fully
// inactive (pre-ACTIVATE, or after a single-commit revert of it) and fully
// active. It rejects any partial activation. GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1
// demands the active state.
func TestOperationSubstrateActivationContract(t *testing.T) {
	var cfg struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(opReadRepoFile(t, ".mcp.json")), &cfg); err != nil {
		t.Fatalf("parse .mcp.json: %v", err)
	}
	gsdRaw, registered := cfg.MCPServers["gsd"]
	active := registered || os.Getenv("GSD_REQUIRE_OP_SUBSTRATE_ACTIVE") == "1"
	manifest := opLoadManifest(t)

	if !active {
		for _, rel := range append(append([]string{}, opContractMirrors...), opContractTemplates...) {
			if strings.Contains(opReadRepoFile(t, rel), opContractHeadingPrefix) {
				t.Errorf("partial activation: %s carries the invocation contract but .mcp.json does not register gsd", rel)
			}
		}
		opRequireManifestChecksums(t, manifest)
		return
	}

	if !registered {
		t.Fatal(".mcp.json mcpServers.gsd is not registered (activation required)")
	}
	var srv opMCPServer
	if err := json.Unmarshal(gsdRaw, &srv); err != nil {
		t.Fatalf("parse mcpServers.gsd: %v", err)
	}
	allowedCommand, commandErr := operationSubstrateCommandAllowed(srv.Command)
	if srv.Type != "stdio" || commandErr != nil || !allowedCommand || !reflect.DeepEqual(srv.Args, []string{"mcp"}) {
		t.Errorf("mcpServers.gsd must be stdio/(gsd|./.bin/gsd|./.bin/gsd.exe)/[mcp], got %+v (allowed=%v err=%v)", srv, allowedCommand, commandErr)
	}
	for _, tool := range srv.Tools {
		if strings.Contains(tool, "*") {
			t.Errorf("mcpServers.gsd.tools must never contain a wildcard: %q", tool)
		}
	}
	if srv.Tools == nil || !reflect.DeepEqual(srv.Tools, ops.DefaultRegistry().ProjectionAllowlist()) {
		t.Errorf("mcpServers.gsd.tools = %v, want gsd op allowlist %v", srv.Tools, ops.DefaultRegistry().ProjectionAllowlist())
	}

	var first string
	for _, rel := range append(append([]string{}, opContractMirrors...), opContractTemplates...) {
		content := opReadRepoFile(t, rel)
		section, ok := opContractSection(content)
		if !ok {
			t.Errorf("%s lacks %q", rel, opContractHeading)
			continue
		}
		if !strings.HasPrefix(section, opContractHeading) {
			t.Errorf("%s contract heading must be exactly %q", rel, opContractHeading)
		}
		if first == "" {
			first = section
		} else if section != first {
			t.Errorf("%s contract clauses differ from the other agent surfaces", rel)
		}
		for _, v := range opHeadingViolations(content) {
			t.Errorf("%s: %s", rel, v)
		}
		for _, m := range opPlaceholderRe.FindAllStringSubmatch(section, -1) {
			isMirror := strings.HasPrefix(rel, ".github/")
			if _, known := manifest.VariablesUsed[m[1]]; isMirror || !known {
				t.Errorf("%s: unresolved or undeclared placeholder %s in the contract section", rel, m[0])
			}
		}
	}
	opRequireManifestChecksums(t, manifest)
}

func TestOpContractHelpers(t *testing.T) {
	doc := "---\nname: x\n---\n# T\n\n## A\n\n### Operation Substrate Invocation Contract (P-001 / D1)\n\nbody\n\n## B\n"
	sec, ok := opContractSection(doc)
	if !ok || !strings.HasSuffix(sec, "body\n") || strings.Contains(sec, "## B") {
		t.Fatalf("section=%q ok=%v", sec, ok)
	}
	if v := opHeadingViolations(doc); len(v) != 0 {
		t.Fatalf("clean doc flagged: %v", v)
	}
	for name, bad := range map[string]string{
		"MD001": "# T\n\n### Skipped\n",
		"MD025": "# T\n\n# Again\n",
		"MD041": "text\n\n# T\n",
	} {
		if v := opHeadingViolations(bad); len(v) == 0 || !strings.HasPrefix(v[0], name) {
			t.Errorf("%s not detected: %v", name, v)
		}
	}
	if _, ok := opContractSection("# T\n"); ok {
		t.Fatal("section found in doc without it")
	}
}

func TestOperationSubstrateCommandAllowsPOSIXWorkspaceBin(t *testing.T) {
	const marker = "244.005-T:TestOperationSubstrateCommandAllowsPOSIXWorkspaceBin"
	for _, command := range []string{"gsd", "./.bin/gsd", "./.bin/gsd.exe"} {
		allowed, err := operationSubstrateCommandAllowed(command)
		if err != nil || !allowed {
			t.Fatalf("%s: command %q allowed=%v err=%v", marker, command, allowed, err)
		}
	}
}

func TestVerifyWorkspacePrefersWorkspaceBacklogit(t *testing.T) {
	const marker = "244.005-T:TestVerifyWorkspacePrefersWorkspaceBacklogit"
	ws := t.TempDir()
	binaryName := "backlogit"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	localBinary := filepath.Join(ws, ".bin", binaryName)
	if err := os.MkdirAll(filepath.Dir(localBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localBinary, []byte("test binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	init := exec.Command("git", "init", "--quiet", ws)
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("%s: initialize fixture repository: %v: %s", marker, err, output)
	}

	origProbe := gates.ProbeBacklogitVersionFunc
	t.Cleanup(func() {
		gates.ProbeBacklogitVersionFunc = origProbe
	})
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(gitPath))
	var probed string
	gates.ProbeBacklogitVersionFunc = func(path string, _ time.Duration) (string, string, time.Duration, error) {
		probed = path
		return "1.13.0", "5d47e8d", time.Millisecond, nil
	}

	check, _ := checkBacklogitEngineCompatibility(ws)
	if probed != localBinary {
		t.Fatalf("%s: probed %q, want workspace-local %q; check=%v", marker, probed, localBinary, check)
	}
}
