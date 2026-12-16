package verifyworkspace_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"gopkg.in/yaml.v3"
)

const (
	wave4AgentBaselineTokens = 84435
	wave4AgentTokenCeiling   = 54882
	wave4ColdByteCeiling     = 35000
)

var wave4VolatilePattern = regexp.MustCompile(`(?i)\{\{(?:LIVE_|CURRENT_)?(?:TIMESTAMP|UUID|PID|SHA|SESSION_ID)[^}]*\}\}|[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`)

func wave4RepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve wave4 test source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func wave4TempDir(t *testing.T) string {
	t.Helper()
	root := wave4RepoRoot(t)
	base := filepath.Join(root, ".gsd", "runtime", "tmp")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "wave4-contract-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove wave4 temp copy %s: %v", dir, err)
		}
	})
	return dir
}

func wave4CopyDirs(t *testing.T, dstRoot, srcRoot string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		src := filepath.Join(srcRoot, filepath.FromSlash(rel))
		dst := filepath.Join(dstRoot, filepath.FromSlash(rel))
		if err := filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(src, path)
			if err != nil {
				return err
			}
			target := filepath.Join(dst, relative)
			if entry.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, raw, 0o644)
		}); err != nil {
			t.Fatalf("copy %s: %v", rel, err)
		}
	}
}

func wave4Read(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func wave4Replace(t *testing.T, root, rel, old, replacement string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, old) {
		t.Fatalf("%s does not contain mutation needle %q", rel, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, old, replacement, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func wave4ReplaceAll(t *testing.T, root, rel, old, replacement string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, old) {
		t.Fatalf("%s does not contain mutation needle %q", rel, old)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, old, replacement)), 0o644); err != nil {
		t.Fatal(err)
	}
}

type wave4TokenStats struct {
	Files      int
	Total      int
	Reduction  int
	ColdFiles  int
	ColdTokens int
	ColdBytes  int
	PerFile    map[string]int
}

func wave4TokenContract(root string) (wave4TokenStats, []string) {
	stats := wave4TokenStats{PerFile: map[string]int{}}
	agents := wave4U42AgentFilesNoFatal(root)
	stats.Files = len(agents)
	if len(agents) != 19 {
		return stats, []string{fmt.Sprintf("U4.2 agent count=%d, want 19", len(agents))}
	}
	for _, rel := range agents {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return stats, []string{fmt.Sprintf("read %s: %v", rel, err)}
		}
		tokens := outputshape.EstimateTokens(string(raw))
		stats.Total += tokens
		stats.PerFile[filepath.Base(rel)] = tokens
	}
	stats.Reduction = (wave4AgentBaselineTokens - stats.Total) * 100 / wave4AgentBaselineTokens
	var problems []string
	if stats.Total > wave4AgentTokenCeiling {
		problems = append(problems, fmt.Sprintf("U4.2 tokens=%d, want <= %d", stats.Total, wave4AgentTokenCeiling))
	}
	if (wave4AgentBaselineTokens-stats.Total)*100 < 35*wave4AgentBaselineTokens {
		problems = append(problems, fmt.Sprintf("U4.2 reduction=%d%% below 35%%", stats.Reduction))
	}
	for name, ceiling := range map[string]int{
		"_ship.agent.md":              24500,
		"_orchestrator.agent.md":      10600,
		"_stage.agent.md":             10600,
		"adversarial-review.agent.md": 2520,
	} {
		if got := stats.PerFile[name]; got > ceiling {
			problems = append(problems, fmt.Sprintf("%s tokens=%d, want <= %d", name, got, ceiling))
		}
	}

	globalInstructions := map[string]bool{
		"circuit-breaker.instructions.md":   true,
		"coding-discipline.instructions.md": true,
		"constitution.instructions.md":      true,
		"output-timestamps.instructions.md": true,
		"strict-safety.instructions.md":     true,
	}
	for _, rel := range wave4FilesNoFatal(root, ".github/instructions", ".md") {
		textBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return stats, append(problems, fmt.Sprintf("read %s: %v", rel, err))
		}
		parsed := frontmatter.ParseFrontmatter(textBytes, frontmatter.ModeInstalled)
		if parsed.Error != nil {
			problems = append(problems, fmt.Sprintf("%s has invalid instruction frontmatter", rel))
			continue
		}
		scope, _ := parsed.Data["applyTo"].(string)
		if strings.TrimSpace(scope) == "" {
			problems = append(problems, fmt.Sprintf("%s has no applyTo scope", rel))
		}
		isGlobal := false
		for _, pattern := range strings.Split(scope, ",") {
			switch strings.TrimSpace(pattern) {
			case "**", "**/*":
				isGlobal = true
			}
		}
		if isGlobal {
			stats.ColdFiles++
			stats.ColdTokens += outputshape.EstimateTokens(string(textBytes))
			stats.ColdBytes += len(textBytes)
		}
		if isGlobal != globalInstructions[filepath.Base(rel)] {
			problems = append(problems, fmt.Sprintf("%s has unexpected global scope: %q", rel, scope))
		}
	}
	if stats.ColdFiles != len(globalInstructions) {
		problems = append(problems, fmt.Sprintf("cold instruction count=%d, want %d", stats.ColdFiles, len(globalInstructions)))
	}
	if stats.ColdBytes > wave4ColdByteCeiling {
		problems = append(problems, fmt.Sprintf("cold instruction bytes=%d, want <= %d", stats.ColdBytes, wave4ColdByteCeiling))
	}
	return stats, problems
}

func wave4U42AgentFilesNoFatal(root string) []string {
	var out []string
	_ = filepath.WalkDir(filepath.Join(root, ".github", "agents"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil || !strings.HasSuffix(entry.Name(), ".agent.md") {
			return relErr
		}
		slash := filepath.ToSlash(rel)
		if slash != ".github/agents/auto-mergeinstall.agent.md" && slash != ".github/agents/auto-tune.agent.md" {
			out = append(out, slash)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func wave4FilesNoFatal(root, relRoot, suffix string) []string {
	var out []string
	_ = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(relRoot)), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !strings.HasSuffix(entry.Name(), suffix) {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		return relErr
	})
	sort.Strings(out)
	return out
}

func wave4PrefixProblems(root string) []string {
	var problems []string
	for _, relRoot := range []string{".github/agents", ".github/instructions"} {
		for _, rel := range wave4FilesNoFatal(root, relRoot, ".md") {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			if volatile := wave4VolatilePattern.FindString(string(raw)); volatile != "" {
				problems = append(problems, fmt.Sprintf("%s contains volatile prefix token %q", rel, volatile))
			}
		}
	}
	healthFiles := []string{
		"agent-engram",
		"kbdb",
		"capability-pack-enforcement",
	}
	for _, stem := range healthFiles {
		for _, rel := range []string{
			".github/instructions/" + stem + ".instructions.md",
			"templates/instructions/" + stem + ".instructions.md.tmpl",
		} {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
			text := string(raw)
			for _, clause := range []string{"CAPABILITY_HEALTH:", "0ms", "DEGRADED", "UNAVAILABLE", "capability-health-cache.json"} {
				if !strings.Contains(text, clause) {
					problems = append(problems, fmt.Sprintf("%s missing %q 0ms health-skip clause", rel, clause))
				}
			}
		}
	}
	return problems
}

func TestStaticPromptTokenBudgetAndPrefixStability(t *testing.T) {
	root := wave4RepoRoot(t)
	stats, problems := wave4TokenContract(root)
	t.Logf("243.017-T AC10: agents=%d total=%d baseline=%d reduction=%d%% cold=%d files=%d",
		stats.Files, stats.Total, wave4AgentBaselineTokens, stats.Reduction, stats.ColdTokens, stats.ColdFiles)
	if len(problems) != 0 {
		t.Errorf("static token contract: %s", strings.Join(problems, "; "))
	}
	if problems := wave4PrefixProblems(root); len(problems) != 0 {
		t.Errorf("prefix stability contract: %s", strings.Join(problems, "; "))
	}

	t.Run("negative-token-budget", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions")
		path := filepath.Join(copyRoot, ".github", "agents", "subagents", "architecture-strategist.agent.md")
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.WriteString(strings.Repeat(" token-budget-mutation", 16000))
		closeErr := file.Close()
		if writeErr != nil {
			t.Fatal(writeErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		_, mutatedProblems := wave4TokenContract(copyRoot)
		if len(mutatedProblems) == 0 || !strings.Contains(strings.Join(mutatedProblems, "; "), "U4.2 tokens") {
			t.Fatalf("token budget mutation was not rejected: %v", mutatedProblems)
		}
	})

	t.Run("negative-volatile-prefix", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions", "templates/instructions")
		wave4Replace(t, copyRoot, ".github/agents/subagents/architecture-strategist.agent.md", "# Architecture Strategist", "# Architecture Strategist {{CURRENT_SHA}}")
		if problems := wave4PrefixProblems(copyRoot); len(problems) == 0 {
			t.Fatal("volatile prefix mutation was not rejected")
		}
	})
}

func TestColdInstructionApplyTo(t *testing.T) {
	root := wave4RepoRoot(t)
	stats, problems := wave4TokenContract(root)
	if len(problems) != 0 {
		t.Fatalf("cold instruction contract: %s", strings.Join(problems, "; "))
	}
	t.Logf("cold applyTo='**': files=%d bytes=%d ceiling=%d", stats.ColdFiles, stats.ColdBytes, wave4ColdByteCeiling)
	for _, rel := range []string{
		".github/instructions/copilot-code-review.instructions.md",
		"templates/instructions/copilot-code-review.instructions.md.tmpl",
	} {
		parsed := frontmatter.ParseFrontmatter([]byte(wave4Read(t, root, rel)), frontmatter.ModeTemplate)
		scope, _ := parsed.Data["applyTo"].(string)
		for _, required := range []string{"cmd/**", "internal/**"} {
			if !slices.Contains(strings.Split(scope, ","), required) {
				t.Errorf("%s must cover hosted reviews of %s (got %q)", rel, required, scope)
			}
		}
	}
	t.Run("reject global patterns inside scoped lists", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions")
		rel := ".github/instructions/backlogit.instructions.md"
		wave4Replace(t, copyRoot, rel, "applyTo: '.backlogit/", "applyTo: '**/*,.backlogit/")
		_, problems := wave4TokenContract(copyRoot)
		if !strings.Contains(strings.Join(problems, "; "), rel+" has unexpected global scope") {
			t.Fatalf("global scope mutation was not rejected: %v", problems)
		}
	})
	for _, rel := range []string{
		".github/instructions/backlogit-sql-schema.instructions.md",
		".github/instructions/backlogit-yaml-header-tooling.instructions.md",
		"templates/instructions/backlogit-sql-schema.instructions.md.tmpl",
		"templates/instructions/backlogit-yaml-header-tooling.instructions.md.tmpl",
	} {
		text := wave4Read(t, root, rel)
		if !strings.Contains(text, "applyTo: '.backlogit/**,.backlog/**'") {
			t.Errorf("%s lost backlog-only applyTo scope", rel)
		}
	}

	t.Run("negative-cold-scope-expansion", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions")
		rel := ".github/instructions/backlogit-sql-schema.instructions.md"
		wave4Replace(t, copyRoot, rel, "applyTo: '.backlogit/**,.backlog/**'", "applyTo: '**'")
		_, mutatedProblems := wave4TokenContract(copyRoot)
		joined := strings.Join(mutatedProblems, "; ")
		if len(mutatedProblems) == 0 || (!strings.Contains(joined, "cold instruction tokens") && !strings.Contains(joined, "cold instruction count")) {
			t.Fatalf("cold-scope expansion was not rejected: %s", joined)
		}
	})
}

func wave4ReadOnlyTools() []string {
	return []string{
		"read/readFile",
		"search/changes",
		"search/codebase",
		"search/fileSearch",
		"search/listDirectory",
		"search/textSearch",
		"search/usages",
	}
}

func wave4ExpectedTools(role string, guarded string) []string {
	readOnly := wave4ReadOnlyTools()
	withGuardedAndTodo := func(base []string) []string {
		if guarded != "" {
			base = append(base, guarded)
		}
		return append(base, "todo")
	}
	switch role {
	case "_orchestrator":
		return withGuardedAndTodo(append(append([]string{}, readOnly...), "agent/runSubagent", "execute/runInTerminal"))
	case "_stage":
		return withGuardedAndTodo(append(append([]string{}, readOnly...),
			"edit/createDirectory", "edit/createFile", "edit/editFiles",
			"agent/runSubagent", "execute/runInTerminal",
			"gsd/review_record-result", "gsd/review_recover-recording"))
	case "_ship":
		return withGuardedAndTodo(append(append([]string{
			"read/readFile", "read/problems",
		}, readOnly[1:]...),
			"edit/createDirectory", "edit/createFile", "edit/editFiles", "edit/rename",
			"agent/runSubagent", "execute/runInTerminal", "execute/getTerminalOutput",
			"execute/sendToTerminal", "execute/killTerminal", "execute/runTests",
			"gsd/review_record-result", "gsd/review_recover-recording"))
	case "adversarial-review":
		return append(append([]string{}, readOnly...), "agent/runSubagent")
	case "evidence-consistency-reviewer":
		return append(append([]string{}, readOnly...), "execute/runInTerminal")
	case "correctness-reviewer", "security-reviewer", "go-reviewer":
		return append(append([]string{}, readOnly...), "gsd/git_diff", "gsd/git_show_blob")
	default:
		return readOnly
	}
}

func wave4AgentRole(rel string) string {
	return strings.TrimSuffix(filepath.Base(rel), ".agent.md")
}

func wave4TemplateForAgent(rel string) string {
	base := wave4AgentRole(rel)
	switch base {
	case "_orchestrator", "_stage", "_ship":
		return "templates/agents/" + base + ".agent.md.tmpl"
	case "adversarial-review":
		return "templates/agents/adversarial-review.agent.md.tmpl"
	case "learnings-researcher":
		return "templates/agents/research/learnings-researcher.agent.md.tmpl"
	case "go-reviewer":
		return "templates/agents/review/technology-reviewer.agent.md.tmpl"
	default:
		return "templates/agents/review/" + base + ".agent.md.tmpl"
	}
}

func wave4ToolList(value any) []string {
	raw, ok := value.(string)
	if !ok {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if tool := strings.TrimSpace(part); tool != "" {
			out = append(out, tool)
		}
	}
	return out
}

func wave4EqualTools(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func wave4LeanProblems(root string) []string {
	var problems []string
	installed := wave4FilesNoFatal(root, ".github/agents", ".agent.md")
	if len(installed) != 21 {
		problems = append(problems, fmt.Sprintf("installed agent count=%d, want 21", len(installed)))
	}
	for _, rel := range installed {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", rel, err))
			continue
		}
		parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
		findings, checkErr := frontmatter.CheckAgent(parsed, frontmatter.ProfileTierRouted, frontmatter.ModeInstalled)
		if checkErr != nil {
			problems = append(problems, fmt.Sprintf("%s CheckAgent: %v", rel, checkErr))
		}
		for _, finding := range findings {
			if !finding.Informational {
				problems = append(problems, fmt.Sprintf("%s frontmatter %s %s: %s", rel, finding.Code, finding.Key, finding.Message))
			}
		}
		if rel == ".github/agents/auto-mergeinstall.agent.md" || rel == ".github/agents/auto-tune.agent.md" {
			continue
		}
		role := wave4AgentRole(rel)
		got := wave4ToolList(parsed.Data["tools"])
		want := wave4ExpectedTools(role, "")
		guarded := wave4ToolList(checkpoint.BacklogitToolDeclarations())
		if role == "_orchestrator" || role == "_stage" || role == "_ship" {
			want = append(want[:len(want)-1], guarded...)
			want = append(want, "todo")
		}
		if !wave4EqualTools(got, want) {
			problems = append(problems, fmt.Sprintf("%s tools differ from exact %s allowlist: got=%v want=%v", rel, role, got, want))
		}
		templateRel := wave4TemplateForAgent(rel)
		templateRaw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(templateRel)))
		if readErr != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", templateRel, readErr))
			continue
		}
		templateParsed := frontmatter.ParseFrontmatter(templateRaw, frontmatter.ModeTemplate)
		templateFindings, templateErr := frontmatter.CheckAgent(templateParsed, frontmatter.ProfileTierRouted, frontmatter.ModeTemplate)
		if templateErr != nil {
			problems = append(problems, fmt.Sprintf("%s CheckAgent: %v", templateRel, templateErr))
		}
		for _, finding := range templateFindings {
			if !finding.Informational {
				problems = append(problems, fmt.Sprintf("%s frontmatter %s %s: %s", templateRel, finding.Code, finding.Key, finding.Message))
			}
		}
		wantTemplate := wave4ExpectedTools(role, "{{BACKLOG_TOOLS_GUARDED}}")
		if !wave4EqualTools(wave4ToolList(templateParsed.Data["tools"]), wantTemplate) {
			problems = append(problems, fmt.Sprintf("%s tools differ from exact template allowlist", templateRel))
		}
		for _, wildcard := range []string{"vscode", "execute", "search/*", "edit/*"} {
			for _, tools := range [][]string{got, wave4ToolList(templateParsed.Data["tools"])} {
				for _, tool := range tools {
					if tool == wildcard || (wildcard == "execute" && tool == wildcard) {
						problems = append(problems, fmt.Sprintf("%s contains forbidden wildcard %q", rel, wildcard))
					}
				}
			}
		}
	}
	return problems
}

func wave4StaleModelProblems(root string) []string {
	var problems []string
	banned := []string{"gemini-4-argon", "gpt-6.1-sol", "gemini-4-hydrogen", "claude-sonnet-5.5", `reasoning_effort: "xhigh"`}
	for _, relRoot := range []string{"templates/agents", "templates/instructions", ".github/agents", ".github/instructions"} {
		for _, rel := range wave4FilesNoFatal(root, relRoot, ".md") {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			for _, token := range banned {
				if strings.Contains(string(raw), token) {
					problems = append(problems, fmt.Sprintf("%s contains stale route token %q", rel, token))
				}
			}
		}
		for _, rel := range wave4FilesNoFatal(root, relRoot, ".tmpl") {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				problems = append(problems, err.Error())
				continue
			}
			for _, token := range banned {
				if strings.Contains(string(raw), token) {
					problems = append(problems, fmt.Sprintf("%s contains stale route token %q", rel, token))
				}
			}
		}
	}
	manifestRaw, err := os.ReadFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		problems = append(problems, err.Error())
		return problems
	}
	var manifest map[string]any
	if err := yaml.Unmarshal(manifestRaw, &manifest); err != nil {
		problems = append(problems, fmt.Sprintf("parse harness manifest: %v", err))
		return problems
	}
	variables, _ := yaml.Marshal(manifest["variables_used"])
	for _, token := range banned {
		if strings.Contains(string(variables), token) {
			problems = append(problems, fmt.Sprintf("harness-manifest variables_used contains stale route token %q", token))
		}
	}
	return problems
}

func wave4ReportSliceLen(report map[string]any, key string) int {
	switch values := report[key].(type) {
	case []any:
		return len(values)
	case []map[string]any:
		return len(values)
	default:
		return 0
	}
}

func wave4RegressionWarnings(report map[string]any) []string {
	kinds := map[string]bool{
		"COST_AMPLIFICATION_WARN":    true,
		"schema-contract-regression": true,
		"removed-capability-pack":    true,
		"unsafe-installed-artifact":  true,
	}
	var found []string
	warnings, _ := report["warnings"].([]map[string]any)
	for _, warning := range warnings {
		kind, _ := warning["kind"].(string)
		if kinds[kind] || strings.HasPrefix(kind, "schema-contract-") {
			found = append(found, kind)
		}
	}
	return found
}

func TestLeanAgentToolFrontmatterProfiles(t *testing.T) {
	root := wave4RepoRoot(t)
	if problems := wave4LeanProblems(root); len(problems) != 0 {
		t.Errorf("lean agent contract: %s", strings.Join(problems, "; "))
	}
	if problems := wave4StaleModelProblems(root); len(problems) != 0 {
		t.Errorf("stale route contract: %s", strings.Join(problems, "; "))
	}

	report, err := verifyworkspace.VerifyWorkspaceMap(root, root, wave4TempDir(t))
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap: %v", err)
	}
	regressionWarnings := wave4RegressionWarnings(report)
	t.Logf("243.017-T verifier: blockers=%d wave4_warnings=%d", wave4ReportSliceLen(report, "blockers"), len(regressionWarnings))
	if blockers := wave4ReportSliceLen(report, "blockers"); blockers != 0 {
		t.Errorf("VerifyWorkspaceMap blockers=%d: %v", blockers, report["blockers"])
	}
	if len(regressionWarnings) != 0 {
		t.Errorf("VerifyWorkspaceMap Wave-4 regression warnings: %v", regressionWarnings)
	}

	t.Run("negative-wildcard-tools", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", "templates/agents")
		rel := ".github/agents/subagents/architecture-strategist.agent.md"
		text := wave4Read(t, copyRoot, rel)
		if !strings.HasPrefix(text, "---") {
			t.Fatal("architecture reviewer lacks frontmatter")
		}
		wave4Replace(t, copyRoot, rel, "search/changes, search/codebase", "vscode, search/codebase")
		problems := wave4LeanProblems(copyRoot)
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "; "), "wildcard") {
			t.Fatalf("wildcard mutation was not rejected: %v", problems)
		}
	})

	t.Run("negative-stale-model", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, "templates/agents", "templates/instructions", ".github/agents", ".github/instructions")
		manifestPath := filepath.Join(copyRoot, ".gsd", "harness-manifest.yaml")
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest, err := os.ReadFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(manifestPath, manifest, 0o644); err != nil {
			t.Fatal(err)
		}
		rel := "templates/agents/review/architecture-strategist.agent.md.tmpl"
		wave4Replace(t, copyRoot, rel, `model_family:`, `model_family: "gpt-6.1-sol" #`)
		if problems := wave4StaleModelProblems(copyRoot); len(problems) == 0 {
			t.Fatal("stale model mutation was not rejected")
		}
	})
}

func wave4PackProblems(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, "templates", "packs", "capability-pack-registry.yaml"))
	if err != nil {
		return []string{err.Error()}
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return []string{fmt.Sprintf("parse pack registry: %v", err)}
	}
	packs, _ := doc["packs"].([]any)
	wantIDs := []string{"agent-engram", "backlogit", "kbdb", "testdrive"}
	ids := make([]string, 0, len(packs))
	var testdrive map[string]any
	for _, rawPack := range packs {
		pack, _ := rawPack.(map[string]any)
		id, _ := pack["id"].(string)
		ids = append(ids, id)
		if id == "testdrive" {
			testdrive = pack
		}
	}
	var problems []string
	if !wave4EqualTools(ids, wantIDs) {
		problems = append(problems, fmt.Sprintf("registry pack order/set=%v, want %v", ids, wantIDs))
	}
	requiredKeys := []string{"id", "title", "purpose", "primitive_impact", "eligibility_signals", "overlay_instruction", "mcp_requirements", "default_in_preset"}
	if len(testdrive) != len(requiredKeys) {
		problems = append(problems, fmt.Sprintf("testdrive schema-key count=%d, want 8: %v", len(testdrive), testdrive))
	}
	for _, key := range requiredKeys {
		value, exists := testdrive[key]
		if !exists {
			problems = append(problems, "testdrive missing schema key "+key)
		}
		if (key == "mcp_requirements" || key == "default_in_preset") && fmt.Sprint(value) != "[]" {
			problems = append(problems, fmt.Sprintf("testdrive %s=%v, want []", key, value))
		}
	}
	if overlay, _ := testdrive["overlay_instruction"].(string); overlay != "" {
		problems = append(problems, fmt.Sprintf("testdrive overlay_instruction=%q, want empty", overlay))
	}
	if !wave4EqualTools(deploy.RegistryPacks(root), wantIDs) {
		problems = append(problems, fmt.Sprintf("live registry packs=%v, want %v", deploy.RegistryPacks(root), wantIDs))
	}
	return problems
}

func TestTestdriveCapabilityPack(t *testing.T) {
	root := wave4RepoRoot(t)
	if problems := wave4PackProblems(root); len(problems) != 0 {
		t.Errorf("4-pack bijection: %s", strings.Join(problems, "; "))
	}
	t.Logf("243.017-T packs=4 ids=agent-engram,backlogit,kbdb,testdrive schema_keys=8")

	installRoot := wave4TempDir(t)
	installGSD := filepath.Join(installRoot, ".gsd")
	if err := os.MkdirAll(installGSD, 0o755); err != nil {
		t.Fatal(err)
	}
	precomposedManifest := `schema_version: "1.2.0"
installed_at: "2026-11-27T00:00:00Z"
gsd_version: "1.6.0"
profile_hash: "0000000000000000000000000000000000000000000000000000000000000000"
primitives_installed: []
capability_packs:
  - testdrive
artifacts: []
variables_used:
  TESTDRIVE_BINARY_PATH: ".bin/testdrive"
`
	if err := os.WriteFile(filepath.Join(installGSD, "harness-manifest.yaml"), []byte(precomposedManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	report, code := deploy.RunInstall(deploy.InstallOptions{
		Workspace: installRoot,
		Preset:    "standard",
		Packs:     "testdrive",
		Register:  "none",
		HomePath:  root,
	}, &stdout, &stderr)
	if code != deploy.ExitOK || report == nil {
		t.Fatalf("RunInstall(testdrive): code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if len(report.SelectedPacks) != 1 || report.SelectedPacks[0] != "testdrive" {
		t.Fatalf("RunInstall selected packs=%v, want [testdrive]", report.SelectedPacks)
	}
	config := wave4Read(t, installRoot, ".gsd/config.yaml")
	for _, want := range []string{`schema_version: "1.6.0"`, "capability_packs:", "  - testdrive"} {
		if !strings.Contains(config, want) {
			t.Errorf("installed config missing %q:\n%s", want, config)
		}
	}
	manifest := wave4Read(t, installRoot, ".gsd/harness-manifest.yaml")
	if !strings.Contains(manifest, `TESTDRIVE_BINARY_PATH: ".bin/testdrive"`) {
		t.Errorf("dogfood manifest lost TESTDRIVE_BINARY_PATH binding")
	}
	verified, err := verifyworkspace.VerifyWorkspaceMap(installRoot, root, wave4TempDir(t))
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap(testdrive install): %v", err)
	}
	t.Logf("243.017-T live testdrive install: selected=1 blockers=%d warnings=%d",
		wave4ReportSliceLen(verified, "blockers"), wave4ReportSliceLen(verified, "warnings"))
	if blockers := wave4ReportSliceLen(verified, "blockers"); blockers != 0 {
		t.Errorf("live testdrive install blockers=%d: %v", blockers, verified["blockers"])
	}

	t.Run("negative-pack-bijection", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, "templates/packs")
		rel := "templates/packs/capability-pack-registry.yaml"
		wave4Replace(t, copyRoot, rel, `id: "testdrive"`, `id: "testdrive-duplicate"`)
		if problems := wave4PackProblems(copyRoot); len(problems) == 0 {
			t.Fatal("pack-bijection mutation was not rejected")
		}
	})
}

func wave4WorkflowProblems(root string) []string {
	var problems []string
	shipPaths := []string{
		"templates/agents/_ship.agent.md.tmpl",
		".github/agents/_ship.agent.md",
		"templates/skills/pr-lifecycle/SKILL.md.tmpl",
		".github/skills/pr-lifecycle/SKILL.md",
	}
	for _, rel := range shipPaths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", rel, err))
			continue
		}
		text := string(raw)
		if !strings.Contains(text, "gsd workflow pre-pr") || !strings.Contains(text, "--linux-ci") {
			problems = append(problems, rel+" missing gsd workflow pre-pr --linux-ci")
		}
	}
	escapePaths := []string{
		"templates/skills/build-feature/SKILL.md.tmpl",
		".github/skills/build-feature/SKILL.md",
		"templates/skills/review/SKILL.md.tmpl",
		".github/skills/review/SKILL.md",
		"templates/instructions/copilot-code-review.instructions.md.tmpl",
		".github/instructions/copilot-code-review.instructions.md",
		".github/copilot-review-instructions.md",
	}
	for _, rel := range escapePaths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", rel, err))
			continue
		}
		text := string(raw)
		if !strings.Contains(text, "gsd review escape-prompt") || !strings.Contains(text, "--max-tokens 150") {
			problems = append(problems, rel+" missing escape-prompt <=150 token binding")
		}
		escapeBudget := regexp.MustCompile(`gsd review escape-prompt[^\n` + "`" + `]{0,200}--max-tokens\s+([0-9]+)`)
		for _, match := range escapeBudget.FindAllStringSubmatch(text, -1) {
			var budget int
			if _, err := fmt.Sscanf(match[1], "%d", &budget); err != nil || budget > 150 {
				problems = append(problems, rel+" permits escape-prompt token budget >150")
			}
		}
	}
	for _, rel := range []string{
		"templates/skills/pr-lifecycle/SKILL.md.tmpl",
		".github/skills/pr-lifecycle/SKILL.md",
	} {
		textBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", rel, err))
			continue
		}
		if !strings.Contains(string(textBytes), "gsd review harvest-pr") {
			problems = append(problems, rel+" missing gsd review harvest-pr")
		}
	}
	for _, rel := range []string{
		".github/skills/install-harness/SKILL.md",
		".github/skills/runtime-verification/SKILL.md",
		"templates/skills/runtime-verification/SKILL.md.tmpl",
		".gsd/harness-manifest.yaml",
	} {
		textBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("read %s: %v", rel, err))
			continue
		}
		text := string(textBytes)
		if strings.HasSuffix(rel, "runtime-verification/SKILL.md") || strings.HasSuffix(rel, "runtime-verification/SKILL.md.tmpl") {
			if !strings.Contains(text, "gsd_validator_evidence") {
				problems = append(problems, rel+" missing gsd_validator_evidence")
			}
		}
		if !strings.Contains(text, "TESTDRIVE_BINARY_PATH") && !strings.Contains(text, ".bin/testdrive") {
			problems = append(problems, rel+" missing testdrive variable binding")
		}
	}
	return problems
}

func TestPREscapeLoopAndPrePRLinuxCI(t *testing.T) {
	root := wave4RepoRoot(t)
	if problems := wave4WorkflowProblems(root); len(problems) != 0 {
		t.Errorf("Wave-4 workflow/review wiring: %s", strings.Join(problems, "; "))
	}
	t.Logf("243.017-T workflow/review wiring: pre-pr --linux-ci=4 surfaces, harvest-pr=2, escape-prompt<=150=7, testdrive evidence=4")

	t.Run("negative-escape-budget", func(t *testing.T) {
		copyRoot := wave4TempDir(t)
		wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions", ".github/skills", "templates/agents", "templates/instructions", "templates/skills")
		if err := os.MkdirAll(filepath.Join(copyRoot, ".github"), 0o755); err != nil {
			t.Fatal(err)
		}
		raw := wave4Read(t, root, ".github/copilot-review-instructions.md")
		if err := os.WriteFile(filepath.Join(copyRoot, ".github", "copilot-review-instructions.md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		relManifest := ".gsd/harness-manifest.yaml"
		if err := os.MkdirAll(filepath.Join(copyRoot, ".gsd"), 0o755); err != nil {
			t.Fatal(err)
		}
		manifestRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relManifest)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(copyRoot, ".gsd", "harness-manifest.yaml"), manifestRaw, 0o644); err != nil {
			t.Fatal(err)
		}
		wave4Replace(t, copyRoot, ".github/skills/build-feature/SKILL.md", "--max-tokens 150", "--max-tokens 151")
		problems := wave4WorkflowProblems(copyRoot)
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "; "), "escape-prompt") {
			t.Fatalf("escape budget mutation was not rejected: %v", problems)
		}
	})

	t.Run("negative-linux-ci-hook", func(t *testing.T) {
		surfaces := []struct {
			name string
			rel  string
		}{
			{name: "template-ship", rel: "templates/agents/_ship.agent.md.tmpl"},
			{name: "mirror-ship", rel: ".github/agents/_ship.agent.md"},
			{name: "template-pr-lifecycle", rel: "templates/skills/pr-lifecycle/SKILL.md.tmpl"},
			{name: "mirror-pr-lifecycle", rel: ".github/skills/pr-lifecycle/SKILL.md"},
		}
		for _, surface := range surfaces {
			t.Run(surface.name, func(t *testing.T) {
				copyRoot := wave4TempDir(t)
				wave4CopyDirs(t, copyRoot, root, ".github/agents", ".github/instructions", ".github/skills", "templates/agents", "templates/instructions", "templates/skills")
				if err := os.MkdirAll(filepath.Join(copyRoot, ".github"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(copyRoot, ".github", "copilot-review-instructions.md"), []byte(wave4Read(t, root, ".github/copilot-review-instructions.md")), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(copyRoot, ".gsd"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(copyRoot, ".gsd", "harness-manifest.yaml"), []byte(wave4Read(t, root, ".gsd/harness-manifest.yaml")), 0o644); err != nil {
					t.Fatal(err)
				}
				wave4ReplaceAll(t, copyRoot, surface.rel, "--linux-ci", "")
				problems := wave4WorkflowProblems(copyRoot)
				want := surface.rel + " missing gsd workflow pre-pr --linux-ci"
				if len(problems) == 0 || !strings.Contains(strings.Join(problems, "; "), want) {
					t.Fatalf("linux-ci mutation of %s was not cited: %v", surface.rel, problems)
				}
			})
		}
	})
}
