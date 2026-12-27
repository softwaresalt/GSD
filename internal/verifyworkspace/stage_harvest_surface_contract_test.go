package verifyworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/harnesssurfaces"
)

const (
	harvestTemplatePath  = "templates/skills/harvest/SKILL.md.tmpl"
	harvestInstalledPath = ".github/skills/harvest/SKILL.md"
	stageTemplatePath    = "templates/agents/_stage.agent.md.tmpl"
	stageInstalledPath   = ".github/agents/_stage.agent.md"
)

func TestFileBudgetHandoffAndStandaloneHarvestContract(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	for _, rel := range []string{
		"templates/agents/_stage.agent.md.tmpl", "templates/self-install/agents/_stage.agent.md.tmpl",
		"templates/agents/_ship.agent.md.tmpl", "templates/self-install/agents/_ship.agent.md.tmpl",
		"templates/agents/_orchestrator.agent.md.tmpl", "templates/self-install/agents/_orchestrator.agent.md.tmpl",
		"templates/skills/harvest/SKILL.md.tmpl",
		".github/agents/_ship.agent.md", ".github/agents/_orchestrator.agent.md", ".github/skills/harvest/SKILL.md",
	} {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		switch {
		case strings.Contains(rel, "harvest"):
			for _, clause := range []string{"gsd gate file-budgets --stdin", "gsd gate file-budgets --task", "before writing", "Re-read", "do not declare", "shipment ID", "every task created by this harvest (CLI or MCP)", "require `pass` for every new task", "row matching the actual returned ID", "missing row or `skipped`"} {
				if !strings.Contains(text, clause) {
					t.Errorf("%s missing %q", rel, clause)
				}
			}
			before := strings.Index(text, "gsd gate file-budgets --stdin")
			after := strings.Index(text, "gsd gate file-budgets --task")
			created := strings.Index(text, "Create one task")
			ready := strings.Index(text, "Return the ready backlog")
			if before < 0 || created <= before || after <= created || ready <= after {
				t.Errorf("%s must validate before task writes and re-read before readiness", rel)
			}
		case strings.Contains(rel, "_orchestrator"):
			if !strings.Contains(text, "gsd gate file-budgets --shipment") || strings.Index(text, "gsd gate file-budgets --shipment") > strings.Index(text, "Give Ship one eligible ID") ||
				!strings.Contains(text, "then continue to Step 2") || strings.Contains(text, "then invoke Ship") ||
				!strings.Contains(text, "continue through Step 1.5 and Step 2 before invoking Ship") {
				t.Errorf("%s must invoke admission before routing Ship", rel)
			}
			if !strings.Contains(text, "gsd gate file-budgets --shipment {shipment_id} --revision {source_commit} --format toon") || !strings.Contains(text, "even when backlog is clean") {
				t.Errorf("%s must admit the verified source commit even when backlog is clean", rel)
			}
		case strings.Contains(rel, "_ship"):
			for _, clause := range []string{"file_budgets", "gsd gate file-budgets", "Require `gsd ship start", "do not invoke gsd session acquire separately"} {
				if !strings.Contains(text, clause) {
					t.Errorf("%s missing %q", rel, clause)
				}
			}
			if strings.Contains(text, "If an alternate path is used") {
				t.Errorf("%s must not suggest an unspecified alternate intake path", rel)
			}
		default:
			if !strings.Contains(text, "file_budgets") || !strings.Contains(text, "gsd gate file-budgets") {
				t.Errorf("%s must name the native admission gate", rel)
			}
		}
	}
}

func TestShipStartLeaseGuidanceContract(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	for _, rel := range []string{
		"templates/skills/build-feature/SKILL.md.tmpl", ".github/skills/build-feature/SKILL.md",
		"templates/skills/pr-lifecycle/SKILL.md.tmpl", ".github/skills/pr-lifecycle/SKILL.md",
		"templates/skills/gsd-dark-mode/SKILL.md.tmpl", ".github/skills/gsd-dark-mode/SKILL.md",
		"templates/prompts/gsd-dark-mode.prompt.md.tmpl", ".github/prompts/gsd-dark-mode.prompt.md",
		"templates/policies/workflow-policies.md.tmpl", ".github/policies/workflow-policies.md",
		"templates/skills/shipment-reconcile/SKILL.md.tmpl", ".github/skills/shipment-reconcile/SKILL.md",
		"templates/skills/operational-closure/SKILL.md.tmpl", ".github/skills/operational-closure/SKILL.md",
		"templates/skills/compact-context/SKILL.md.tmpl", ".github/skills/compact-context/SKILL.md",
	} {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(raw))
		for _, clause := range []string{"gsd ship start", "do not invoke gsd session acquire separately", "gsd session resume"} {
			if !strings.Contains(text, clause) {
				t.Errorf("%s missing %q", rel, clause)
			}
		}
		if strings.Contains(rel, "pr-lifecycle") && !strings.Contains(text, "verify and reuse ship's intake lease") {
			t.Errorf("%s must reuse Ship's intake lease rather than rerun intake", rel)
		}
		if strings.Contains(rel, "build-feature") && !strings.Contains(text, "verify and reuse that lease") {
			t.Errorf("%s must verify the lease supplied by Ship", rel)
		}
		if strings.Contains(rel, "gsd-dark-mode.prompt") && !strings.Contains(text, "route ship to start") {
			t.Errorf("%s must route Ship rather than acquire a lease itself", rel)
		}
	}
}

func TestStageShipIntakeRoleContract(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	for _, rel := range []string{
		"templates/agents/_stage.agent.md.tmpl", "templates/self-install/agents/_stage.agent.md.tmpl", ".github/agents/_stage.agent.md",
	} {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.Contains(text, "gsd ship start") || strings.Contains(text, "gsd session acquire") {
			t.Errorf("%s must hand fresh Ship acquisition to gsd ship start", rel)
		}
		if rel == "templates/agents/_stage.agent.md.tmpl" {
			_, section, found := strings.Cut(text, "## Shipment Context")
			if found {
				section, _, _ = strings.Cut(section, "\n## ")
			}
			if !found || !strings.Contains(section, "gsd ship start") || !strings.Contains(section, "gsd session resume") || !strings.Contains(section, "checkpoint") {
				t.Errorf("%s must name fresh Ship intake and checkpoint recovery in the operative handoff", rel)
			}
		}
	}
	for _, rel := range []string{
		"templates/agents/_ship.agent.md.tmpl", "templates/self-install/agents/_ship.agent.md.tmpl", ".github/agents/_ship.agent.md",
	} {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "CARRY_FORWARD_ELIGIBLE") {
				if !strings.Contains(line, "P-016") || !strings.Contains(line, "independent blocker") {
					t.Errorf("%s must not publish carry-forward while an independent blocker remains", rel)
				}
				break
			}
		}
		if !strings.Contains(text, "self-supply `--operator-reason` for migration/takeover") || !strings.Contains(text, "--migrate-admission") || !strings.Contains(text, "--takeover-stage") ||
			!strings.Contains(text, "P-021 C1 review fix") {
			t.Errorf("%s must declare operator-only takeover and migration flags", rel)
		}
	}
}

// producerClauses are the declaration-contract tokens every Stage/harvest
// producer file must carry (P-004 / T1 resolver contract).
var producerClauses = []string{
	"harness-surface:harness-architect",
	"harness-surface:none",
	"FEATURE_DECLARES_SURFACE",
	"DECLARATION_MISSING",
	"Mixed-budget precedence",
	"Never default a missing declaration",
}

// TestStageAndHarvestSurfaceDeclarationContract pins the producer-side
// harness-surface declaration contract in the Stage and harvest templates and
// installed mirrors, template/mirror render parity for harvest, the Stage
// resolver preflight, and manifest checksum parity.
func TestStageAndHarvestSurfaceDeclarationContract(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)

	read := func(rel string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return b
	}

	files := map[string][]byte{}
	for _, rel := range []string{harvestTemplatePath, harvestInstalledPath, stageTemplatePath, stageInstalledPath} {
		files[rel] = read(rel)
	}

	for rel, raw := range files {
		text := strings.ToLower(strings.Join(strings.Fields(string(raw)), " "))
		for _, clause := range producerClauses {
			want := strings.ToLower(clause)
			if clause == "Never default a missing declaration" && strings.Contains(rel, "harvest") {
				// The harvest skill states the same rule as "never defaults".
				want = "never defaults a missing declaration"
			}
			if clause == "Mixed-budget precedence" && strings.Contains(rel, "_stage") {
				// Stage states the rule as mixed-budget tasks.
				want = "mixed-budget tasks"
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s missing producer contract clause %q", rel, want)
			}
		}
	}

	for _, rel := range []string{stageTemplatePath, stageInstalledPath} {
		text := string(files[rel])
		// Groups 5-6 resolve UNRESOLVED (exit 2); only Group 7 is NO_HARNESS.
		if strings.Contains(text, "Group 5-6") {
			t.Errorf("%s must not classify Group 5-6 codes under the NO_HARNESS preflight outcome", rel)
		}
		for _, want := range []string{
			"gsd harness resolve --workspace . --shipment <shipment_id> --json",
			"HARNESS_READY",
			"UNRESOLVED",
			"NO_HARNESS",
			"Group 7",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing resolver preflight token %q", rel, want)
			}
		}
	}

	manifest, err := loadYAMLFile(filepath.Join(repo, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}

	// The harvest template's operation placeholders (OP_*, FIELD_*) resolve from
	// the backlog registry rather than variables_used, so parity is asserted
	// structurally: the mirror must contain every literal template segment, in
	// order, and must carry zero unresolved placeholders itself.
	installed := string(files[harvestInstalledPath])
	if left := harnessArchitectPlaceholderRE.FindAllString(installed, -1); len(left) != 0 {
		t.Errorf("harvest mirror has %d unresolved placeholders: %v", len(left), left)
	}
	pos := 0
	for i, seg := range harnessArchitectPlaceholderRE.Split(string(files[harvestTemplatePath]), -1) {
		idx := strings.Index(installed[pos:], seg)
		if idx < 0 {
			t.Errorf("harvest mirror diverges from template at literal segment %d: %.80q", i, seg)
			break
		}
		pos += idx + len(seg)
	}
	if !strings.HasSuffix(installed, "\n") {
		t.Errorf("harvest mirror must end with a newline")
	}

	checksums := map[string]string{}
	artifacts, ok := manifest["artifacts"].([]any)
	if !ok {
		t.Fatalf("manifest has no artifacts list")
	}
	for _, a := range artifacts {
		m, ok := a.(map[string]any)
		if !ok {
			t.Fatalf("manifest artifact entry is not a mapping: %T", a)
		}
		path, _ := m["path"].(string)
		sum, _ := m["checksum"].(string)
		if _, dup := checksums[path]; dup && path != "" {
			t.Errorf("manifest has duplicate artifact entries for %s", path)
		}
		checksums[path] = sum
	}
	for _, rel := range []string{harvestInstalledPath, stageInstalledPath} {
		got, found := checksums[rel]
		if !found {
			t.Errorf("manifest has no artifact entry for %s", rel)
			continue
		}
		sum := sha256.Sum256(files[rel])
		if want := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("manifest checksum for %s is %q, want SHA-256 of installed bytes %q", rel, got, want)
		}
	}
}

// TestAllQueuedShipmentsResolveHarnessReady guards the queue as a whole: every
// live shipment record must resolve HARNESS_READY (exit 0) so Ship's T1 gate
// can never halt on a queued shipment.
func TestAllQueuedShipmentsResolveHarnessReady(t *testing.T) {
	repo := harnessArchitectRepoRoot(t)
	queue := filepath.Join(repo, ".backlogit", "queue")

	entries, err := os.ReadDir(queue)
	if err != nil {
		t.Skipf("no backlog queue in this workspace: %v", err)
	}
	var ids []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, "-S.md") {
			ids = append(ids, strings.TrimSuffix(name, ".md"))
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		t.Skip("no live shipment records in .backlogit/queue")
	}

	for _, id := range ids {
		res, err := harnesssurfaces.ResolveShipment(repo, id, nil)
		if err != nil {
			t.Errorf("%s: ResolveShipment error: %v", id, err)
			continue
		}
		if res.State != harnesssurfaces.StateHarnessReady || res.ExitCode != 0 {
			t.Errorf("%s: state=%s reason=%s exit=%d, want HARNESS_READY exit 0", id, res.State, res.ReasonCode, res.ExitCode)
		}
	}
}
