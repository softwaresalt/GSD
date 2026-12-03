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
	if gmCount != 18 {
		t.Errorf("expected 18 submodules in .gitmodules, got %d", gmCount)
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
		"permissions:\n      contents: write",
		"persist-credentials: false",
		"actions/checkout@34e114876b0b11c390a56381ad16ebd13914f8d5",
		"actions/setup-go@0aaccfd150d50ccaeb58ebd88d36e91967a5f35b",
		`./dist/gsd-linux-amd64 bundle build --source . --output "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip"`,
		`cp "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip" dist/gsd-assets.zip`,
		"Smoke-verify built gsd-assets bundle and offline single-binary bootstrap",
		"GOOS=linux GOARCH=amd64 go build -trimpath -o dist/gsd-linux-amd64 ./cmd/gsd",
		"GOOS=darwin GOARCH=arm64 go build -trimpath -o dist/gsd-darwin-arm64 ./cmd/gsd",
		"GOOS=windows GOARCH=amd64 go build -trimpath -o dist/gsd-windows-amd64.exe ./cmd/gsd",
		`"$smoke_ws/.bin/gsd" home`,
		`test "$resolved_home" = "$smoke_ws/.bin/gsd-assets-v$VERSION.zip"`,
		"SHA256SUMS",
		"sha256sum -c SHA256SUMS",
	}
	for _, snip := range requiredWorkflowSnippets {
		if !strings.Contains(wf, snip) {
			t.Errorf("251-S-A33:TestReleaseWorkflowAndInstallTuneZipProvenanceContract: release.yml missing required snippet %q", snip)
		}
	}
	if strings.Contains(wf, "id-token: write") {
		t.Error("227.004-T:TestReleaseWorkflowAndInstallTuneZipProvenanceContract: release.yml must not grant unused id-token: write")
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

func TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables(t *testing.T) {
	const marker = "234.002-T:TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables"
	repoHome := version.Home()

	writeFile := func(root, rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	homeAbs := t.TempDir()
	wsAbs := t.TempDir()

	validBody := strings.Join([]string{
		"# Escalation",
		"",
		"## Escalation",
		"Use `escalation.chain`, `gsd routing resolve`, `--unavailable`, `ESCALATION_DEGRADED: chain-exhausted`, `AMBIGUOUS_ESCALATION_CONFIG`, and `ROUTING_ESCALATION_CHAIN_INVALID`.",
		"",
	}, "\n")

	type manifestArt struct {
		Path     string `yaml:"path"`
		Template string `yaml:"template"`
		Checksum string `yaml:"checksum"`
	}
	var arts []manifestArt
	for _, pair := range escalationChainParityPairs {
		tmplRel, mirrorRel := pair[0], pair[1]
		writeFile(homeAbs, tmplRel, validBody)
		writeFile(wsAbs, mirrorRel, validBody)
		arts = append(arts, manifestArt{
			Path:     mirrorRel,
			Template: strings.TrimPrefix(tmplRel, "templates/"),
			Checksum: canonicalInstalledArtifactDigest(mirrorRel, []byte(validBody)),
		})
	}
	// Copy schemas dir or create minimal harness-config schema files? No, VerifyWorkspaceMap reads schema via homeAbs if needed;
	// symlink/copy schemas from repoHome into homeAbs? Better: copy schemas/ or test with repoHome? Wait: VerifyWorkspaceMap needs schemas/ in homeAbs.
	// Let's write minimal valid config & manifest into wsAbs and copy schemas from repoHome into homeAbs? Or copy schemas/harness-config.schema.json.
	for _, srel := range []string{
		"schemas/harness-config.schema.json",
		"schemas/harness-config/1.3.0.schema.json",
		"schemas/harness-config/1.4.0.schema.json",
		"schemas/harness-manifest.schema.json",
		"schemas/workspace-profile.schema.json",
	} {
		if b, err := os.ReadFile(filepath.Join(repoHome, filepath.FromSlash(srel))); err == nil {
			writeFile(homeAbs, srel, string(b))
		}
	}

	writeManifest := func(entries []manifestArt) {
		b, err := yaml.Marshal(map[string]any{
			"schema_version": "1.1.0",
			"install_mode":   "full",
			"artifacts":      entries,
		})
		if err != nil {
			t.Fatal(err)
		}
		writeFile(wsAbs, ".gsd/harness-manifest.yaml", string(b))
	}
	writeManifest(arts)

	t.Run("consumer_workspace_valid_parity", func(t *testing.T) {
		if errs := CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, nil); len(errs) != 0 {
			t.Fatalf("%s: expected 0 parity errors for valid consumer workspace, got %v", marker, errs)
		}
		rep, verr := VerifyWorkspaceMap(wsAbs, homeAbs, t.TempDir())
		if verr != nil {
			t.Fatalf("%s: VerifyWorkspaceMap error: %v", marker, verr)
		}
		tc, _ := rep["targeted_checks"].(map[string]any)
		ec, ok := tc["escalation_chain_directive_parity"].(map[string]any)
		if !ok || ec["ok"] != true {
			t.Fatalf("%s: expected VerifyWorkspaceMap targeted_checks.escalation_chain_directive_parity ok=true, got %+v (blockers=%v)", marker, tc["escalation_chain_directive_parity"], rep["blockers"])
		}
	})

	t.Run("consumer_workspace_missing_token_and_stale_route_claim", func(t *testing.T) {
		missingTokBody := strings.ReplaceAll(validBody, "--unavailable", "--removed")
		mirrorRel := escalationChainParityPairs[0][1]
		writeFile(wsAbs, mirrorRel, missingTokBody)
		arts[0].Checksum = canonicalInstalledArtifactDigest(mirrorRel, []byte(missingTokBody))
		writeManifest(arts)

		errs := CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, nil)
		if len(errs) == 0 {
			t.Fatalf("%s: expected parity error for missing --unavailable token", marker)
		}
		rep, verr := VerifyWorkspaceMap(wsAbs, homeAbs, t.TempDir())
		if verr != nil {
			t.Fatalf("%s: VerifyWorkspaceMap error: %v", marker, verr)
		}
		tc, _ := rep["targeted_checks"].(map[string]any)
		ec, _ := tc["escalation_chain_directive_parity"].(map[string]any)
		if ec["ok"] != false {
			t.Fatalf("%s: expected escalation_chain_directive_parity ok=false on missing token, got %+v", marker, ec)
		}

		staleBody := validBody + "\nFallback uses gpt-6-sol.\n"
		writeFile(wsAbs, mirrorRel, staleBody)
		arts[0].Checksum = canonicalInstalledArtifactDigest(mirrorRel, []byte(staleBody))
		writeManifest(arts)
		staleErrs := CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, nil)
		if len(staleErrs) == 0 || !strings.Contains(strings.Join(staleErrs, "\n"), "gpt-6-sol") {
			t.Fatalf("%s: expected stale route claim error for gpt-6-sol, got %v", marker, staleErrs)
		}
	})

	t.Run("deriveTemplateVariables_140_slots", func(t *testing.T) {
		varsDefault := deriveTemplateVariables(wsAbs, map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}, true)
		for k, want := range map[string]string{
			"CONFIG_SCHEMA_VERSION":          "1.3.0",
			"UNAVAILABLE_ROUTES_YAML":        "",
			"UNAVAILABLE_FAMILIES_YAML":      "",
			"STAGE_ESCALATION_CHAIN_YAML":    "",
			"STAGE_ESCALATION_DIRECT_PREFIX": "",
			"SHIP_ESCALATION_CHAIN_YAML":     "",
			"SHIP_ESCALATION_DIRECT_PREFIX":  "",
		} {
			if varsDefault[k] != want {
				t.Fatalf("%s: default %s = %q, want %q", marker, k, varsDefault[k], want)
			}
		}

		cfg140 := map[string]any{
			"schema_version": "1.4.0",
			"model_routing": map[string]any{
				"unavailable_routes":   []any{"fast_code"},
				"unavailable_families": []any{"gpt-5.4"},
				"stage": map[string]any{
					"escalation": map[string]any{
						"chain": []any{map[string]any{"route": "tier3"}},
					},
				},
				"ship": map[string]any{
					"escalation": map[string]any{
						"model_family": "gpt-6.1-sol",
					},
				},
			},
		}
		legacyManifest := map[string]any{
			"variables_used": map[string]any{
				"STAGE_ESCALATION_FAMILY": "stale-legacy-family",
			},
		}
		vars140 := deriveTemplateVariables(wsAbs, legacyManifest, cfg140, map[string]any{}, map[string]any{}, true)
		if vars140["CONFIG_SCHEMA_VERSION"] != "1.4.0" {
			t.Fatalf("%s: CONFIG_SCHEMA_VERSION = %q, want 1.4.0", marker, vars140["CONFIG_SCHEMA_VERSION"])
		}
		if vars140["UNAVAILABLE_ROUTES_YAML"] != `["fast_code"]` {
			t.Fatalf("%s: UNAVAILABLE_ROUTES_YAML = %q", marker, vars140["UNAVAILABLE_ROUTES_YAML"])
		}
		if vars140["UNAVAILABLE_FAMILIES_YAML"] != `["gpt-5.4"]` {
			t.Fatalf("%s: UNAVAILABLE_FAMILIES_YAML = %q", marker, vars140["UNAVAILABLE_FAMILIES_YAML"])
		}
		if vars140["STAGE_ESCALATION_CHAIN_YAML"] == "" || vars140["STAGE_ESCALATION_DIRECT_PREFIX"] != "# " {
			t.Fatalf("%s: stage chain vars wrong: chain=%q prefix=%q", marker, vars140["STAGE_ESCALATION_CHAIN_YAML"], vars140["STAGE_ESCALATION_DIRECT_PREFIX"])
		}
		for _, k := range []string{"STAGE_ESCALATION_FAMILY", "STAGE_ESCALATION_PROVIDER", "STAGE_ESCALATION_REASONING_EFFORT", "STAGE_ESCALATION_CONTEXT_TIER"} {
			if vars140[k] != "" {
				t.Fatalf("%s: %s must be forced empty when stage.escalation.chain is declared, got %q", marker, k, vars140[k])
			}
		}
		if vars140["SHIP_ESCALATION_CHAIN_YAML"] != "" || vars140["SHIP_ESCALATION_DIRECT_PREFIX"] != "" {
			t.Fatalf("%s: chain-free ship vars must be empty: chain=%q prefix=%q", marker, vars140["SHIP_ESCALATION_CHAIN_YAML"], vars140["SHIP_ESCALATION_DIRECT_PREFIX"])
		}
		if vars140["SHIP_ESCALATION_FAMILY"] != "gpt-6.1-sol" {
			t.Fatalf("%s: SHIP_ESCALATION_FAMILY = %q, want gpt-6.1-sol", marker, vars140["SHIP_ESCALATION_FAMILY"])
		}

		// End-to-end render + YAML unmarshal + CheckModelRoutingEscalationConfig for 1.4.0 chain config.
		tmplBytes, err := os.ReadFile(filepath.Join(repoHome, "templates", "harness-config.yaml.tmpl"))
		if err != nil {
			t.Fatalf("read harness-config.yaml.tmpl: %v", err)
		}
		vars140["TIER_1_FAMILY"] = "gpt-5.4-mini"
		vars140["TIER_2_FAMILY"] = "claude-sonnet-5"
		vars140["TIER_3_FAMILY"] = "claude-opus-5"
		vars140["BACKLOG_TOOL_NAME"] = `"backlogit"`
		vars140["BACKLOG_DIRECTORY"] = `".backlogit"`
		vars140["INSTALL_PRESET"] = `"full"`
		vars140["PRIMARY_STACK_PACK"] = `"cli-tool"`
		rendered := renderTemplate(string(tmplBytes), vars140)
		var parsedCfg map[string]any
		if err := yaml.Unmarshal([]byte(rendered), &parsedCfg); err != nil {
			t.Fatalf("%s: rendered 1.4.0 harness-config.yaml invalid YAML: %v\n%s", marker, err, rendered)
		}
		if parsedCfg["schema_version"] != "1.4.0" {
			t.Fatalf("%s: rendered schema_version = %v, want 1.4.0", marker, parsedCfg["schema_version"])
		}
		if parsedMR, _ := parsedCfg["model_routing"].(map[string]any); parsedMR == nil {
			t.Fatalf("%s: rendered model_routing missing", marker)
		} else if escErrs := CheckModelRoutingEscalationConfig(parsedMR); len(escErrs) != 0 {
			t.Fatalf("%s: rendered 1.4.0 chain config triggered escalation errors: %v\n%s", marker, escErrs, rendered)
		}
	})
}

func TestHarnessConfigBacklogCompatibilityPresenceRoundTrip(t *testing.T) {
	templateRaw, err := os.ReadFile(filepath.Join(version.Home(), "templates", "harness-config.yaml.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, placeholder := range []string{
		"{{BACKLOG_VERIFIED_CASCADE_MINOR_LINES_YAML}}",
		"{{BACKLOG_VERIFIED_MINOR_LINES_YAML}}",
		"{{BACKLOG_MIN_VERSION}}",
		"{{BACKLOG_MIN_CASCADE_VERSION}}",
		"{{BACKLOG_ENGINE_COMPATIBILITY_YAML}}",
	} {
		if !strings.Contains(string(templateRaw), placeholder) {
			t.Fatalf("harness-config template is missing %s", placeholder)
		}
	}

	tests := []struct {
		name     string
		backlog  map[string]any
		wantKeys map[string]bool
	}{
		{
			name:     "omitted compatibility fields",
			backlog:  map[string]any{},
			wantKeys: map[string]bool{},
		},
		{
			name: "null compatibility fields",
			backlog: map[string]any{
				"verified_cascade_minor_lines": nil,
				"verified_minor_lines":         nil,
				"min_version":                  nil,
				"engine_compatibility":         nil,
			},
			wantKeys: map[string]bool{
				"verified_cascade_minor_lines": true,
				"verified_minor_lines":         true,
				"min_version":                  true,
				"engine_compatibility":         true,
			},
		},
		{
			name: "explicit empty lists",
			backlog: map[string]any{
				"verified_cascade_minor_lines": []any{},
				"verified_minor_lines":         []any{},
			},
			wantKeys: map[string]bool{
				"verified_cascade_minor_lines": true,
				"verified_minor_lines":         true,
			},
		},
		{
			name: "minimum-only compatibility",
			backlog: map[string]any{
				"min_version":         "1.13.0",
				"min_cascade_version": "1.14.0",
			},
			wantKeys: map[string]bool{
				"min_version":         true,
				"min_cascade_version": true,
			},
		},
		{
			name: "exact pins and minimums",
			backlog: map[string]any{
				"verified_cascade_minor_lines": []any{"1.14"},
				"verified_minor_lines":         []any{"1.13", "1.14"},
				"min_version":                  "1.13.0",
				"min_cascade_version":          "1.14.0",
			},
			wantKeys: map[string]bool{
				"verified_cascade_minor_lines": true,
				"verified_minor_lines":         true,
				"min_version":                  true,
				"min_cascade_version":          true,
			},
		},
		{
			name: "nested compatibility state",
			backlog: map[string]any{
				"engine_compatibility": map[string]any{
					"verified_minor_lines": []any{"1.13+"},
					"min_version":          "1.13.0",
					"behaviors": map[string]any{
						"shipment_ship_flat_cascade": map[string]any{"verified_minor_lines": []any{}},
					},
				},
			},
			wantKeys: map[string]bool{
				"engine_compatibility": true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			config := map[string]any{"backlog": tc.backlog}
			vars := deriveTemplateVariables(t.TempDir(), map[string]any{}, config, map[string]any{}, map[string]any{}, true)
			fragment := strings.Join([]string{
				"backlog:",
				vars["BACKLOG_VERIFIED_CASCADE_MINOR_LINES_YAML"],
				vars["BACKLOG_VERIFIED_MINOR_LINES_YAML"],
				vars["BACKLOG_MIN_VERSION"],
				vars["BACKLOG_MIN_CASCADE_VERSION"],
				vars["BACKLOG_ENGINE_COMPATIBILITY_YAML"],
			}, "\n") + "\n"
			var parsed map[string]any
			if err := yaml.Unmarshal([]byte(fragment), &parsed); err != nil {
				t.Fatalf("round-trip YAML invalid: %v\n%s", err, fragment)
			}
			got, ok := parsed["backlog"].(map[string]any)
			if !ok {
				if len(tc.wantKeys) == 0 && len(tc.backlog) == 0 && parsed["backlog"] == nil {
					return
				}
				t.Fatalf("round-trip backlog=%T, want mapping", parsed["backlog"])
			}
			for _, key := range []string{
				"verified_cascade_minor_lines", "verified_minor_lines",
				"min_version", "min_cascade_version", "engine_compatibility",
			} {
				wantPresent := tc.wantKeys[key]
				_, present := got[key]
				if present != wantPresent {
					t.Fatalf("presence %s=%v, want %v\n%s", key, present, wantPresent, fragment)
				}
			}
			for key, want := range tc.backlog {
				gotJSON, _ := json.Marshal(got[key])
				wantJSON, _ := json.Marshal(want)
				if string(gotJSON) != string(wantJSON) {
					t.Fatalf("%s round-trip=%s, want %s\n%s", key, gotJSON, wantJSON, fragment)
				}
			}
		})
	}
}
