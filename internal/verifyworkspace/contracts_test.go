package verifyworkspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

func TestAllTemplateFrontmatterConformity(t *testing.T) {
	home := version.Home()
	agentsTmplDir := filepath.Join(home, "templates", "agents")
	err := filepath.WalkDir(agentsTmplDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasSuffix(d.Name(), ".agent.md.tmpl") {
			return nil
		}
		parsed := frontmatter.ReadFrontmatter(p, frontmatter.ModeTemplate)
		findings, cErr := frontmatter.CheckAgent(parsed, frontmatter.ProfileTierRouted, frontmatter.ModeTemplate)
		if cErr != nil {
			t.Errorf("%s: CheckAgent error: %v", p, cErr)
		}
		for _, f := range findings {
			if !f.Informational {
				t.Errorf("template %s frontmatter violation: %s (%s): %s", p, f.Code, f.Key, f.Message)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir templates/agents failed: %v", err)
	}

	skillsTmplDir := filepath.Join(home, "templates", "skills")
	entries, err := os.ReadDir(skillsTmplDir)
	if err != nil {
		t.Fatalf("ReadDir templates/skills failed: %v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sp := filepath.Join(skillsTmplDir, e.Name(), "SKILL.md.tmpl")
		if _, err := os.Stat(sp); err != nil {
			continue
		}
		parsed := frontmatter.ReadFrontmatter(sp, frontmatter.ModeTemplate)
		findings, cErr := frontmatter.CheckSkill(parsed, e.Name(), frontmatter.ModeTemplate)
		if cErr != nil {
			t.Errorf("%s: CheckSkill error: %v", sp, cErr)
		}
		for _, f := range findings {
			if !f.Informational {
				t.Errorf("skill template %s frontmatter violation: %s (%s): %s", sp, f.Code, f.Key, f.Message)
			}
		}
	}
}

func TestWorkflowPoliciesAndDarkFactoryContracts(t *testing.T) {
	home := version.Home()
	policiesPath := filepath.Join(home, ".github", "policies", "workflow-policies.md")
	raw, err := os.ReadFile(policiesPath)
	if err != nil {
		t.Fatalf("failed to read workflow-policies.md: %v", err)
	}
	text := string(raw)
	requiredTokens := []string{
		"P-001", "P-009", "P-010", "P-012", "P-013", "P-014", "P-015",
		"P-016", "P-017", "P-018", "P-020", "P-021",
		"DARK_MODE_ACTIVE",
		"LOCAL_REVIEW_READY",
		"backlogit_ship_shipment",
		"DEFERRED SCOPE EXPANSION",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(text, tok) {
			t.Errorf("workflow-policies.md missing required policy token %q", tok)
		}
	}
}

const escParityMarker232 = "232.010-T:TestEscalationChainDirectiveParity"

var escParityPairs232 = [][2]string{
	{"templates/instructions/escalation-protocol.instructions.md.tmpl", ".github/instructions/escalation-protocol.instructions.md"},
	{"templates/agents/_stage.agent.md.tmpl", ".github/agents/_stage.agent.md"},
	{"templates/agents/_ship.agent.md.tmpl", ".github/agents/_ship.agent.md"},
	{"templates/policies/workflow-policies.md.tmpl", ".github/policies/workflow-policies.md"},
}

// copyEscParityHome232 copies the four escalation pairs and the manifest into a scratch home.
func copyEscParityHome232(t *testing.T) string {
	t.Helper()
	src := version.Home()
	dst := t.TempDir()
	rels := []string{".gsd/harness-manifest.yaml"}
	for _, p := range escParityPairs232 {
		rels = append(rels, p[0], p[1])
	}
	for _, rel := range rels {
		raw, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s: read %s: %v", escParityMarker232, rel, err)
		}
		out := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func mutateEscParityFile232(t *testing.T, home, rel string, mutate func(string) string) {
	t.Helper()
	p := filepath.Join(home, filepath.FromSlash(rel))
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(mutate(string(raw))), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEscalationChainDirectiveParity(t *testing.T) {
	if errs := CheckEscalationChainDirectiveParity(version.Home()); len(errs) != 0 {
		t.Fatalf("%s: expected 0 parity errors on the workspace, got %v", escParityMarker232, errs)
	}

	cases := map[string]struct {
		mutate func(home string)
		want   string
	}{
		"template-missing-chain-exhausted": {
			func(home string) {
				mutateEscParityFile232(t, home, "templates/agents/_stage.agent.md.tmpl", func(s string) string {
					return strings.ReplaceAll(s, "ESCALATION_DEGRADED: chain-exhausted", "ESCALATION_DEGRADED")
				})
			},
			"ESCALATION_DEGRADED: chain-exhausted",
		},
		"mirror-missing-unavailable": {
			func(home string) {
				mutateEscParityFile232(t, home, ".github/agents/_ship.agent.md", func(s string) string {
					return strings.ReplaceAll(s, "--unavailable", "--unavail")
				})
			},
			"--unavailable",
		},
		"mirror-stale-claim": {
			func(home string) {
				mutateEscParityFile232(t, home, ".github/instructions/escalation-protocol.instructions.md", func(s string) string {
					return s + "\nStale: gpt-6-sol and claude-opus-5.5.\n"
				})
			},
			"gpt-6-sol",
		},
		"mirror-checksum-drift": {
			func(home string) {
				mutateEscParityFile232(t, home, ".github/policies/workflow-policies.md", func(s string) string {
					return s + "\n"
				})
			},
			"checksum",
		},
		"manifest-missing": {
			func(home string) {
				if err := os.Remove(filepath.Join(home, ".gsd", "harness-manifest.yaml")); err != nil {
					t.Fatal(err)
				}
			},
			"harness-manifest.yaml",
		},
	}
	for name, tc := range cases {
		home := copyEscParityHome232(t)
		if errs := CheckEscalationChainDirectiveParity(home); len(errs) != 0 {
			t.Fatalf("%s: %s: unmodified copy must pass, got %v", escParityMarker232, name, errs)
		}
		tc.mutate(home)
		errs := CheckEscalationChainDirectiveParity(home)
		if joined := strings.Join(errs, "\n"); len(errs) == 0 || !strings.Contains(joined, tc.want) {
			t.Fatalf("%s: %s: expected an error mentioning %q, got %v", escParityMarker232, name, tc.want, errs)
		}
	}

	// VerifyWorkspaceMap must populate targeted_checks["escalation_chain_directive_parity"]
	// (ok: true when clean, ok: false + blocker when drifted).
	cleanReport, err := VerifyWorkspaceMap(version.Home(), version.Home(), t.TempDir())
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap(clean): %v", err)
	}
	tcMap, _ := cleanReport["targeted_checks"].(map[string]any)
	parityCheck, ok := tcMap["escalation_chain_directive_parity"].(map[string]any)
	if !ok {
		t.Fatalf("VerifyWorkspaceMap must populate targeted_checks[escalation_chain_directive_parity], got keys=%v", tcMap)
	}
	if parityOK, _ := parityCheck["ok"].(bool); !parityOK {
		t.Fatalf("expected escalation_chain_directive_parity.ok=true on clean repo, got %+v", parityCheck)
	}

	driftedHome := copyEscParityHome232(t)
	mutateEscParityFile232(t, driftedHome, ".github/agents/_ship.agent.md", func(s string) string {
		return strings.ReplaceAll(s, "--unavailable", "--unavail")
	})
	driftReport, err := VerifyWorkspaceMap(driftedHome, driftedHome, t.TempDir())
	if err != nil {
		t.Fatalf("VerifyWorkspaceMap(drifted): %v", err)
	}
	driftTC, _ := driftReport["targeted_checks"].(map[string]any)
	driftParity, ok := driftTC["escalation_chain_directive_parity"].(map[string]any)
	if !ok {
		t.Fatalf("VerifyWorkspaceMap(drifted) missing targeted_checks[escalation_chain_directive_parity]")
	}
	if parityOK, _ := driftParity["ok"].(bool); parityOK {
		t.Fatalf("expected escalation_chain_directive_parity.ok=false on drifted mirror, got %+v", driftParity)
	}
	blockers, _ := driftReport["blockers"].([]map[string]any)
	foundParityBlocker := false
	for _, b := range blockers {
		if b["kind"] == "escalation-chain-directive-parity" {
			foundParityBlocker = true
			break
		}
	}
	if !foundParityBlocker {
		t.Fatalf("expected escalation-chain-directive-parity blocker in VerifyWorkspaceMap report, got %+v", blockers)
	}

	// Retired model names in unrelated historical notes outside the escalation directive section
	// must NOT trigger false-positive stale-route-claim errors, while the same token inside the
	// Escalation section MUST be flagged.
	noteHome := copyEscParityHome232(t)
	mutateEscParityFile232(t, noteHome, ".github/agents/_ship.agent.md", func(s string) string {
		return "# Ship\n\nHistorical note: previously used gpt-6-sol in 2026-09.\n\n" + s[strings.Index(s, "You are the Ship agent"):]
	})
	for _, errMsg := range CheckEscalationChainDirectiveParity(noteHome) {
		if strings.Contains(errMsg, "stale route claim") {
			t.Fatalf("retired model name outside escalation section must not trigger stale route claim, got: %s", errMsg)
		}
	}
	escHome := copyEscParityHome232(t)
	mutateEscParityFile232(t, escHome, ".github/agents/_ship.agent.md", func(s string) string {
		return s + "\nFallback stale note: gpt-6-sol.\n"
	})
	escErrs := strings.Join(CheckEscalationChainDirectiveParity(escHome), "\n")
	if !strings.Contains(escErrs, "stale route claim") || !strings.Contains(escErrs, "gpt-6-sol") {
		t.Fatalf("retired model name inside escalation section must trigger stale route claim, got: %s", escErrs)
	}
}

func TestCircuitBreakerYAMLSafetyRegressionCases(t *testing.T) {
	cases := []string{
		`say "hi"`,
		`C:\path\file`,
		`ends\`,
		`key: value`,
		`note #1`,
	}
	for _, rawVal := range cases {
		jsonEncoded, err := json.Marshal(rawVal)
		if err != nil {
			t.Fatalf("json.Marshal(%q) failed: %v", rawVal, err)
		}
		yamlDoc := "skill: " + string(jsonEncoded) + "\n"
		var parsed map[string]any
		if err := yaml.Unmarshal([]byte(yamlDoc), &parsed); err != nil {
			t.Fatalf("YAML unmarshal failed for %q (%s): %v", rawVal, yamlDoc, err)
		}
		if parsed["skill"] != rawVal {
			t.Errorf("YAML round-trip mismatch for %q: got %q", rawVal, parsed["skill"])
		}
	}
}

func TestGitmodulesAndBacklogIntegrity(t *testing.T) {
	home := version.Home()
	gmRaw, err := os.ReadFile(filepath.Join(home, ".gitmodules"))
	if err != nil {
		t.Fatalf("failed to read .gitmodules: %v", err)
	}
	gmCount := strings.Count(string(gmRaw), "[submodule ")
	if gmCount != 16 {
		t.Errorf("expected 16 submodules in .gitmodules, got %d", gmCount)
	}

	// Count queue plus archive: completed tasks move to the archive, so the combined total is
	// stable across checkouts (a CI checkout only has tracked files).
	qEntries, err := os.ReadDir(filepath.Join(home, ".backlogit", "queue"))
	aEntries, _ := os.ReadDir(filepath.Join(home, ".backlogit", "archive"))
	if err != nil || len(qEntries)+len(aEntries) < 100 {
		t.Errorf("expected at least 100 items in .backlogit/queue plus archive, got %d (err=%v)", len(qEntries)+len(aEntries), err)
	}
	if info, err := os.Stat(filepath.Join(home, ".backlogit", "stash.jsonl")); err != nil || info.IsDir() {
		t.Errorf("expected .backlogit/stash.jsonl to exist (err=%v)", err)
	}
}

func TestStartupScriptsAnchorEngramWorkspaceAndGSDPath(t *testing.T) {
	home := version.Home()
	for _, rel := range []string{"start.ps1", "templates/scripts/start.ps1.tmpl"} {
		raw, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		txt := string(raw)
		if !strings.Contains(txt, `$env:ENGRAM_WORKSPACE = $PSScriptRoot`) {
			t.Errorf("%s must unconditionally set $env:ENGRAM_WORKSPACE = $PSScriptRoot", rel)
		}
		if !strings.Contains(txt, `Join-Path $PSScriptRoot ".gsd"`) || !strings.Contains(txt, `Join-Path $PSScriptRoot ".kbdb\bin"`) {
			t.Errorf("%s must prepend .gsd and .kbdb\\bin to PATH", rel)
		}
		if strings.Contains(txt, "graphtor-mcp-shim.cjs") {
			t.Errorf("%s must not reference obsolete graphtor-mcp-shim.cjs", rel)
		}
	}
	for _, rel := range []string{"start.sh", "templates/scripts/start.sh.tmpl"} {
		raw, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		txt := string(raw)
		if !strings.Contains(txt, `export ENGRAM_WORKSPACE="$script_dir"`) {
			t.Errorf("%s must unconditionally export ENGRAM_WORKSPACE=\"$script_dir\"", rel)
		}
		if !strings.Contains(txt, `"$script_dir/.gsd"`) || !strings.Contains(txt, `"$script_dir/.kbdb/bin"`) {
			t.Errorf("%s must prepend $script_dir/.gsd and $script_dir/.kbdb/bin to PATH", rel)
		}
		if strings.Contains(txt, "graphtor-mcp-shim.cjs") {
			t.Errorf("%s must not reference obsolete graphtor-mcp-shim.cjs", rel)
		}
	}
}

func TestReleaseWorkflowAndInstallTuneZipProvenanceContract(t *testing.T) {
	home := version.Home()
	relWorkflowPath := filepath.Join(home, ".github", "workflows", "release.yml")
	rawWorkflow, err := os.ReadFile(relWorkflowPath)
	if err != nil {
		t.Fatalf("read .github/workflows/release.yml: %v", err)
	}
	wf := string(rawWorkflow)
	requiredWorkflowSnippets := []string{
		"permissions:\n  contents: read",
		"concurrency:\n  group: release-${{ github.ref }}",
		"permissions:\n      contents: write\n      id-token: write",
		"persist-credentials: false",
		"actions/checkout@34e114876b0b11c390a56381ad16ebd13914f8d5",
		"actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b",
		`./dist/gsd-linux-amd64 bundle build --source . --output "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip"`,
		`cp "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip" dist/gsd-assets.zip`,
		"SHA256SUMS",
		"sha256sum -c SHA256SUMS",
	}
	for _, snip := range requiredWorkflowSnippets {
		if !strings.Contains(wf, snip) {
			t.Errorf("227.004-T:TestReleaseWorkflowAndInstallTuneZipProvenanceContract: release.yml missing required snippet %q", snip)
		}
	}

	gitignorePath := filepath.Join(home, ".gitignore")
	rawGitignore, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	gi := string(rawGitignore)
	requiredIgnoreRules := []string{
		".gsd/runtime/",
		".gsd/gsd",
		".gsd/gsd.exe",
		".gsd/*.exe",
		".gsd/*.old",
		".gsd/*.bak",
		".gsd/*.zip",
		".gsd/runtime-manifest.json",
		".gsd/activation-intent.json",
		"gsd-assets-v*.zip",
	}
	for _, rule := range requiredIgnoreRules {
		if !strings.Contains(gi, rule) {
			t.Errorf("227.004-T:TestReleaseWorkflowAndInstallTuneZipProvenanceContract: .gitignore missing required rule %q", rule)
		}
	}
}
