package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/review"
)

func TestEfficiencyGatesCLI(t *testing.T) {
	const marker = "240.010-T:TestEfficiencyGatesCLI"
	for _, subcommand := range []string{
		"cadence-check", "suite-governance", "provenance-check",
		"capability-reuse", "progress-report", "review-governance",
	} {
		t.Run(subcommand, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gate", subcommand, "--help"}, &stdout, &stderr)
			if code != 0 {
				t.Errorf("%s:%s: exit=%d stderr=%q", marker, subcommand, code, stderr.String())
			}
		})
	}

	writeInput := func(t *testing.T, root, name string, value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	runJSON := func(args []string) (int, map[string]any, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		argv := append([]string(nil), args...)
		code := Run(append(argv, "--json"), &stdout, &stderr)
		payload := map[string]any{}
		_ = json.Unmarshal(stdout.Bytes(), &payload)
		return code, payload, stderr.String()
	}
	t.Run("cadence pre-approval", func(t *testing.T) {
		root := t.TempDir()
		runGit := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=Test",
				"GIT_AUTHOR_EMAIL=test@example.invalid",
				"GIT_COMMITTER_NAME=Test",
				"GIT_COMMITTER_EMAIL=test@example.invalid",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		runGit("init", "-q")
		plan := `---
plan_id: cli-cadence
plan_revision: 1
review_manifest: docs/reviews/cli-cadence-review.md
---
### U1 (240.001-T): first
* **Wave**: A
* **Cadence**: per_task_full
* **Surface / Sizing**: ` + "`harness-surface:harness-architect`" + `
* **Depends On**: none
`
		if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(plan), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr := runJSON([]string{"gate", "cadence-check", "--workspace", root, "--mode", "plan-simulation", "--phase", "pre_approval", "--plan", "plan.md"})
		if code != 0 || payload["status"] != "pass" || payload["plan_graph_digest_sha256"] == "" {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		digest, _ := payload["plan_graph_digest_sha256"].(string)
		manifestFor := func(planDigest string) string {
			return "---\nplan_id: cli-cadence\nplan_revision: 1\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: review.md\nattempts:\n  - attempt: 1\n    verdict: PASS\n    plan_revision: 1\n    artifact: review.md\n---\n\n## Latest Review Summary\n\n* `plan_graph_digest_sha256: " + planDigest + "`\n"
		}
		manifest := manifestFor(digest)
		artifacts := map[string]string{
			".gsd/config.yaml":                   "docs:\n  root: docs\n  subdirectories:\n    closure: closure\nbacklog:\n  directory: .backlogit\noverrides:\n  suite_governance_pubkey_hex: pinned-key\n  suite_governance_baseline_timeouts_json: '{\"default\":600}'\n",
			"docs/reviews/cli-cadence-review.md": manifest,
			".backlogit/queue/247-S.md":          "---\nid: 247-S\nartifact_type: shipment\ncustom_fields:\n  items: [240.001-T]\n---\n",
			".backlogit/queue/240.001-T.md":      "---\nid: 240.001-T\nartifact_type: task\ntitle: 'U1: first'\nlabels: [harness-surface:harness-architect]\n---\n# U1\n* **Wave**: A\n* **Cadence**: per_task_full\n",
		}
		for name, content := range artifacts {
			abs := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		runGit("add", ".")
		runGit("commit", "-qm", "trusted cadence base")
		trustedBaseOID := runGit("rev-parse", "HEAD")
		runGit("update-ref", "refs/remotes/origin/main", trustedBaseOID)
		if err := os.WriteFile(filepath.Join(root, "candidate.txt"), []byte("candidate\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", "candidate.txt")
		runGit("commit", "-qm", "candidate head")
		preClaim := []string{"gate", "cadence-check", "--workspace", root, "--mode", "plan-simulation",
			"--phase", "pre_claim", "--plan", "plan.md", "--shipment", "247-S",
			"--trusted-base-ref", trustedBaseOID}
		if code, payload, stderr := runJSON(preClaim[:len(preClaim)-2]); code != 2 {
			t.Fatalf("pre-claim without trusted base was accepted: exit=%d payload=%v stderr=%q", code, payload, stderr)
		}
		selfHead := append([]string(nil), preClaim...)
		selfHead[len(selfHead)-1] = "HEAD"
		if code, payload, stderr := runJSON(selfHead); code != 1 ||
			!strings.Contains(payload["error"].(string), "candidate HEAD") {
			t.Fatalf("candidate-HEAD trusted base accepted: exit=%d payload=%v stderr=%q", code, payload, stderr)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("pre-claim code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		sideTree := runGit("rev-parse", "HEAD^{tree}")
		sideOID := runGit("commit-tree", sideTree, "-m", "unrelated trusted candidate")
		ancestorRefusal := append([]string(nil), preClaim...)
		ancestorRefusal[len(ancestorRefusal)-1] = sideOID
		if code, payload, stderr := runJSON(ancestorRefusal); code != 1 ||
			!strings.Contains(payload["error"].(string), "not an ancestor") {
			t.Fatalf("non-main ancestor code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		mainOnlyOID := runGit("commit-tree", trustedBaseOID+"^{tree}", "-p", trustedBaseOID,
			"-m", "main-only trusted candidate")
		runGit("update-ref", "refs/remotes/origin/main", mainOnlyOID)
		candidateUnrelated := append([]string(nil), preClaim...)
		candidateUnrelated[len(candidateUnrelated)-1] = mainOnlyOID
		if code, payload, stderr := runJSON(candidateUnrelated); code != 1 ||
			!strings.Contains(payload["error"].(string), "candidate HEAD") {
			t.Fatalf("candidate-unrelated trusted base code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		runGit("update-ref", "refs/remotes/origin/main", trustedBaseOID)

		driftPath := filepath.Join(root, ".backlogit", "queue", "240.001-T.md")
		wrongIdentity := []struct {
			name    string
			content string
		}{
			{
				name:    "title",
				content: strings.Replace(artifacts[".backlogit/queue/240.001-T.md"], "U1: first", "U1: other", 1),
			},
			{
				name:    "surface",
				content: strings.Replace(artifacts[".backlogit/queue/240.001-T.md"], "harness-surface:harness-architect", "harness-surface:none", 1),
			},
		}
		for _, test := range wrongIdentity {
			if err := os.WriteFile(driftPath, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if code, payload, stderr := runJSON(preClaim); code != 1 ||
				!strings.Contains(payload["error"].(string), test.name) {
				t.Fatalf("wrong %s accepted: code=%d payload=%v stderr=%q", test.name, code, payload, stderr)
			}
		}
		if err := os.WriteFile(driftPath, []byte(artifacts[".backlogit/queue/240.001-T.md"]), 0o600); err != nil {
			t.Fatal(err)
		}

		drifted := "---\nid: 240.001-T\nartifact_type: task\ndependencies: [240.999-T]\n---\n# U1\n* **Wave**: A\n* **Cadence**: per_task_full\n"
		if err := os.WriteFile(driftPath, []byte(drifted), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 1 || !strings.Contains(payload["error"].(string), "CADENCE_HARVEST_PLAN_DRIFT") {
			t.Fatalf("drift code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		omitted := "---\nid: 240.001-T\nartifact_type: task\n---\n# U1\n"
		if err := os.WriteFile(driftPath, []byte(omitted), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("approved harvest omission was not inherited: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		declared := "---\nid: 240.001-T\nartifact_type: task\n---\n# U1\n* **cadence_mode**: `per_task_full`\n* **wave_index**: `A`\n"
		if err := os.WriteFile(driftPath, []byte(declared), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("explicit declaration markers failed: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		ambiguous := "---\nid: 240.001-T\nartifact_type: task\n---\n# U1\nImplement Unit `U2` for this task.\n"
		if err := os.WriteFile(driftPath, []byte(ambiguous), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, payload, stderr = runJSON(preClaim); code != 1 ||
			!strings.Contains(payload["error"].(string), "ambiguous") {
			t.Fatalf("ambiguous unit markers accepted: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		if err := os.WriteFile(driftPath, []byte(artifacts[".backlogit/queue/240.001-T.md"]), 0o600); err != nil {
			t.Fatal(err)
		}

		coordinatedPlan := strings.Replace(plan, "* **Wave**: A", "* **Wave**: B", 1)
		if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(coordinatedPlan), 0o600); err != nil {
			t.Fatal(err)
		}
		code, coordinated, stderr := runJSON([]string{"gate", "cadence-check", "--workspace", root,
			"--mode", "plan-simulation", "--phase", "pre_approval", "--plan", "plan.md"})
		if code != 0 {
			t.Fatalf("coordinated plan simulation code=%d payload=%v stderr=%q", code, coordinated, stderr)
		}
		coordinatedDigest, _ := coordinated["plan_graph_digest_sha256"].(string)
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash("docs/reviews/cli-cadence-review.md")),
			[]byte(manifestFor(coordinatedDigest)), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 1 || !strings.Contains(payload["error"].(string), "CADENCE_APPROVAL_DIGEST_MISMATCH") &&
			!strings.Contains(payload["error"].(string), "CADENCE_HARVEST_PLAN_DRIFT") {
			t.Fatalf("coordinated plan/manifest edit accepted: code=%d payload=%v stderr=%q", code, payload, stderr)
		}

		baseConfig := artifacts[".gsd/config.yaml"]
		reviewRotations := []struct {
			name string
			old  string
			new  string
		}{
			{name: "docs.root", old: "root: docs", new: "root: archive"},
			{name: "docs.subdirectories.closure", old: "closure: closure", new: "closure: release-notes"},
			{name: "backlog.directory", old: "directory: .backlogit", new: "directory: shadow-backlog"},
		}
		for _, rotation := range reviewRotations {
			rotatedConfig := strings.Replace(baseConfig, rotation.old, rotation.new, 1)
			if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"), []byte(rotatedConfig), 0o600); err != nil {
				t.Fatal(err)
			}
			runGit("add", ".gsd/config.yaml")
			runGit("commit", "-qm", "rotate "+rotation.name)
			runGit("update-ref", "refs/remotes/origin/main", runGit("rev-parse", "HEAD"))
			code, payload, stderr = runJSON(preClaim)
			if code != 1 || !strings.Contains(payload["error"].(string), "config rotation") {
				t.Fatalf("trusted %s rotation accepted: code=%d payload=%v stderr=%q",
					rotation.name, code, payload, stderr)
			}
		}

		suiteRotatedConfig := strings.NewReplacer(
			"suite_governance_pubkey_hex: pinned-key", "suite_governance_pubkey_hex: rotated-key",
			`'{"default":600}'`, `'{"default":300}'`,
		).Replace(baseConfig)
		if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"), []byte(suiteRotatedConfig), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".gsd/config.yaml")
		runGit("commit", "-qm", "rotate trusted suite config")
		runGit("update-ref", "refs/remotes/origin/main", runGit("rev-parse", "HEAD"))
		if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(plan), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash("docs/reviews/cli-cadence-review.md")),
			[]byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		code, payload, stderr = runJSON(preClaim)
		if code != 1 || !strings.Contains(payload["error"].(string), "config rotation") {
			t.Fatalf("trusted config rotation accepted: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("authoritative plan parses", func(t *testing.T) {
		repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		planPath := "docs/plans/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan.md"
		code, payload, stderr := runJSON([]string{"gate", "cadence-check", "--workspace", repoRoot,
			"--mode", "plan-simulation", "--phase", "pre_approval", "--plan", planPath})
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("canonical plan code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		result, _ := payload["result"].(map[string]any)
		if result["tasks_evaluated"] != float64(16) {
			t.Fatalf("canonical plan task count=%v, want 16", result["tasks_evaluated"])
		}
	})
	t.Run("cadence backlog roots fail closed", func(t *testing.T) {
		for _, rootName := range []string{".backlog", ".backlogit"} {
			t.Run(rootName, func(t *testing.T) {
				root := t.TempDir()
				name := filepath.Join(root, rootName, "queue", "240.001-T.md")
				if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte("---\nid: 240.001-T\nartifact_type: task\n---\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("BACKLOGIT_WORKSPACE_DIR", rootName)
				raw, err := readBacklogArtifact(root, "240.001-T")
				if err != nil || !bytes.Contains(raw, []byte("240.001-T")) {
					t.Fatalf("root %s read=%q err=%v", rootName, raw, err)
				}
			})
		}
		ambiguous := t.TempDir()
		for _, rootName := range []string{".backlog", ".backlogit"} {
			if err := os.MkdirAll(filepath.Join(ambiguous, rootName), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", "")
		if _, err := readBacklogArtifact(ambiguous, "240.001-T"); err == nil {
			t.Fatal("ambiguous backlog roots were accepted")
		}
		missing := t.TempDir()
		if _, err := readBacklogArtifact(missing, "240.001-T"); err == nil {
			t.Fatal("missing backlog root was accepted")
		}
		torn := t.TempDir()
		for _, location := range []string{"queue", "archive"} {
			name := filepath.Join(torn, ".backlogit", location, "240.001-T.md")
			if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte("---\nid: 240.001-T\nartifact_type: task\n---\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
		if _, err := readBacklogArtifact(torn, "240.001-T"); err == nil || !strings.Contains(err.Error(), "torn") {
			t.Fatalf("torn queue/archive record accepted: %v", err)
		}
		if _, err := readBacklogArtifact(torn, "../240.001-T"); err == nil {
			t.Fatal("path-shaped backlog ID accepted")
		}
	})
	t.Run("cadence RED receipt identities", func(t *testing.T) {
		ambiguous := `{"Action":"run","Package":"example/one","Test":"TestExecutorRed"}
{"Action":"output","Package":"example/one","Test":"TestExecutorRed","Output":"240.002-T:TestExecutorRed\n"}
{"Action":"fail","Package":"example/one","Test":"TestExecutorRed"}
{"Action":"run","Package":"example/two","Test":"TestExecutorRed"}
{"Action":"fail","Package":"example/two","Test":"TestExecutorRed"}
`
		if err := gates.ValidateExecutorRedReceipt(gates.RedReceiptProof{
			RawStdout: []byte(ambiguous), ExpectedRosterAssertionIDs: []string{"240.002-T:TestExecutorRed"}, ExitCode: 1,
		}); err == nil || !strings.Contains(err.Error(), "ambiguous package") {
			t.Fatalf("ambiguous package/test observations accepted: %v", err)
		}
		missingPackage := `{"Action":"run","Test":"TestExecutorRed"}
{"Action":"fail","Test":"TestExecutorRed"}
`
		if err := gates.ValidateExecutorRedReceipt(gates.RedReceiptProof{
			RawStdout: []byte(missingPackage), ExpectedRosterAssertionIDs: []string{"240.002-T:TestExecutorRed"}, ExitCode: 1,
		}); err == nil || !strings.Contains(err.Error(), "package identity") {
			t.Fatalf("missing package identity accepted: %v", err)
		}
	})
	t.Run("suite governance ordinary", func(t *testing.T) {
		root := t.TempDir()
		input := writeInput(t, root, "suite.json", map[string]any{"request": map[string]any{
			"scope": "all", "timeout_seconds": 600, "mandatory_full_suite_ci_enabled": true,
			"composite_passed": true,
		}})
		code, payload, stderr := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", input})
		if code != 0 || payload["passed"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		callerClock := writeInput(t, root, "suite-caller-clock.json", map[string]any{
			"now_utc": "2999-01-01T00:00:00Z",
			"request": map[string]any{
				"scope": "all", "timeout_seconds": 600, "mandatory_full_suite_ci_enabled": true,
				"composite_passed": true,
			},
		})
		if code, _, _ := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", callerClock}); code != 2 {
			t.Fatalf("%s: candidate-controlled expiry clock was accepted: exit=%d", marker, code)
		}

		zeroComposite := writeInput(t, root, "suite-zero.json", map[string]any{"request": map[string]any{
			"scope": "all", "timeout_seconds": 600, "mandatory_full_suite_ci_enabled": true,
		}})
		if code, _, _ := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", zeroComposite}); code != 1 {
			t.Fatalf("%s: zero/default composite status passed: exit=%d", marker, code)
		}
		eventPath := filepath.Join(root, "event.json")
		if err := os.WriteFile(eventPath, []byte(`{"pull_request":{"base":{"sha":"candidate-head"}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GITHUB_EVENT_PATH", eventPath)
		t.Setenv("GSD_HOME", "")
		forged := writeInput(t, root, "suite-forged.json", map[string]any{
			"request": map[string]any{
				"scope": "all", "timeout_seconds": 900, "mandatory_full_suite_ci_enabled": true,
				"composite_passed": true, "skip_flags": []string{"TestSlow"},
				"waiver": map[string]any{"operator_id": "forger", "scope": "all", "max_timeout_seconds": 900},
			},
		})
		if code, payload, stderr := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", forged}); code != 1 ||
			!strings.Contains(payload["error"].(string), "SUITE_WAIVER_NO_TRUSTED_BASELINE") {
			t.Fatalf("%s: forged CI established trust: code=%d payload=%v stderr=%q", marker, code, payload, stderr)
		}

		t.Setenv("GIT_REPLACE_REF_BASE", filepath.Join(root, "replace"))
		t.Setenv("GIT_CONFIG_COUNT", "1")
		env := strings.Join(suiteGovernanceGitEnv(root), "\n")
		for _, forbidden := range []string{"GIT_REPLACE_REF_BASE=", "GIT_CONFIG_", "GIT_DIR=", "GIT_OBJECT_DIRECTORY="} {
			if strings.Contains(env, forbidden) {
				t.Fatalf("%s: unsafe git environment retained %s", marker, forbidden)
			}
		}
		if !strings.Contains(env, "GIT_NO_REPLACE_OBJECTS=1") {
			t.Fatalf("%s: replacement-object confinement missing", marker)
		}
		trustFile := filepath.Join(root, "trust.json")
		if err := os.WriteFile(trustFile, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(trustFile)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			if err := validateSuiteTrustManifestFile(info); err != nil {
				t.Fatalf("%s: owner/private trust mode rejected: %v", marker, err)
			}
			if err := os.Chmod(trustFile, 0o644); err != nil {
				t.Fatal(err)
			}
			info, err = os.Stat(trustFile)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateSuiteTrustManifestFile(info); err == nil {
				t.Fatalf("%s: non-0600 POSIX trust mode accepted", marker)
			}
		} else if err := validateSuiteTrustManifestFile(info); err != nil {
			t.Fatalf("%s: Windows trust mode rejected: %v", marker, err)
		}
	})
	t.Run("suite governance signed lower baseline", func(t *testing.T) {
		root := t.TempDir()
		home := t.TempDir()
		runGit := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=Test",
				"GIT_AUTHOR_EMAIL=test@example.invalid",
				"GIT_COMMITTER_NAME=Test",
				"GIT_COMMITTER_EMAIL=test@example.invalid",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		runGit("init", "-q")

		rootPublic, rootPrivate, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		waiverPublic, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		policyJSON := `{"default":600,"review":300}`
		keyDigest := sha256.Sum256(waiverPublic)
		policyDigest := sha256.Sum256([]byte(policyJSON))
		previousTrust := gates.DefaultSuiteGovernanceRootTrust
		gates.DefaultSuiteGovernanceRootTrust = gates.SuiteGovernanceRootTrust{
			RootVerifyPubKey:                ed25519.PublicKey(append([]byte(nil), rootPublic...)),
			CanonicalWaiverPubKeySHA256:     hex.EncodeToString(keyDigest[:]),
			CanonicalBaselineTimeoutsSHA256: hex.EncodeToString(policyDigest[:]),
		}
		t.Cleanup(func() { gates.DefaultSuiteGovernanceRootTrust = previousTrust })

		config := "overrides:\n  suite_governance_pubkey_hex: " + hex.EncodeToString(waiverPublic) +
			"\n  suite_governance_baseline_timeouts_json: '" + policyJSON + "'\n"
		if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".")
		runGit("commit", "-qm", "trusted lower baseline")
		trustedOID := runGit("rev-parse", "HEAD")
		runGit("update-ref", "refs/remotes/origin/main", trustedOID)
		t.Setenv("GSD_HOME", "")

		immutableRequest := map[string]any{
			"scope": "review", "timeout_seconds": 300,
			"mandatory_full_suite_ci_enabled": true, "composite_passed": true,
		}
		input := writeInput(t, root, "suite-immutable-lower.json", map[string]any{"request": immutableRequest})
		code, payload, stderr := runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", input})
		if code != 0 || payload["authoritative_baseline_timeout_sec"] != float64(300) ||
			payload["trusted_base_source"] != "immutable_base_ref" {
			t.Fatalf("immutable lower baseline pass: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		immutableRequest["timeout_seconds"] = 301
		immutableRequest["waiver"] = map[string]any{"operator_id": "unsigned", "scope": "review"}
		input = writeInput(t, root, "suite-immutable-elevation.json", map[string]any{"request": immutableRequest})
		if code, payload, stderr = runJSON([]string{"gate", "suite-governance", "--workspace", root, "--input", input}); code != 1 ||
			!strings.Contains(payload["error"].(string), "SUITE_WAIVER_NO_TRUSTED_BASELINE") {
			t.Fatalf("immutable baseline authorized timeout elevation: code=%d payload=%v stderr=%q", code, payload, stderr)
		}

		manifest := gates.SignedOperatorTrustManifest{
			RepoID: "softwaresalt/GSD", TrustedBaseOID: trustedOID,
			TrustedPubKey:          append([]byte(nil), waiverPublic...),
			PubKeySHA256:           hex.EncodeToString(keyDigest[:]),
			BaselineTimeoutsSHA256: hex.EncodeToString(policyDigest[:]),
		}
		manifest.Signature = ed25519.Sign(rootPrivate, gates.CanonicalOperatorTrustSigningPayload(
			manifest.RepoID, manifest.TrustedBaseOID, manifest.PubKeySHA256, manifest.BaselineTimeoutsSHA256,
		))
		manifestRaw, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		trustDir := filepath.Join(home, "trust")
		if err := os.MkdirAll(trustDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(trustDir, "suite-governance-trust.json"), append(manifestRaw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GSD_HOME", home)

		request := map[string]any{
			"scope": "review", "timeout_seconds": 300,
			"mandatory_full_suite_ci_enabled": true, "composite_passed": true,
		}
		input = writeInput(t, root, "suite-lower.json", map[string]any{"request": request})
		code, payload, stderr = runJSON([]string{"gate", "suite-governance", "--workspace", root,
			"--repo-id", "softwaresalt/GSD", "--input", input})
		if code != 0 || payload["authoritative_baseline_timeout_sec"] != float64(300) ||
			payload["trusted_base_source"] != "signed_operator_trust_manifest" {
			t.Fatalf("lower signed baseline pass: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		request["timeout_seconds"] = 301
		input = writeInput(t, root, "suite-lower-fail.json", map[string]any{"request": request})
		if code, payload, stderr = runJSON([]string{"gate", "suite-governance", "--workspace", root,
			"--repo-id", "softwaresalt/GSD", "--input", input}); code != 1 {
			t.Fatalf("lower signed baseline overrun: code=%d payload=%v stderr=%q", code, payload, stderr)
		}

		if err := os.WriteFile(filepath.Join(root, "candidate.txt"), []byte("candidate\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", "candidate.txt")
		runGit("commit", "-qm", "candidate head after signed trust")
		mainOnlyOID := runGit("commit-tree", trustedOID+"^{tree}", "-p", trustedOID,
			"-m", "main-only signed base")
		runGit("update-ref", "refs/remotes/origin/main", mainOnlyOID)
		unrelatedManifest := manifest
		unrelatedManifest.TrustedBaseOID = mainOnlyOID
		unrelatedManifest.Signature = ed25519.Sign(rootPrivate, gates.CanonicalOperatorTrustSigningPayload(
			unrelatedManifest.RepoID, unrelatedManifest.TrustedBaseOID,
			unrelatedManifest.PubKeySHA256, unrelatedManifest.BaselineTimeoutsSHA256,
		))
		manifestRaw, err = json.Marshal(unrelatedManifest)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(trustDir, "suite-governance-trust.json"), append(manifestRaw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadSuiteGovernanceTrust(root, "softwaresalt/GSD", "", "", ""); err == nil ||
			!strings.Contains(err.Error(), "candidate HEAD") {
			t.Fatalf("signed manifest unrelated base accepted: %v", err)
		}
		request = map[string]any{
			"scope": "review", "timeout_seconds": 301,
			"mandatory_full_suite_ci_enabled": true, "composite_passed": true,
			"waiver": map[string]any{"operator_id": "unsigned", "scope": "review"},
		}
		input = writeInput(t, root, "suite-signed-unrelated-base.json", map[string]any{"request": request})
		if code, payload, stderr = runJSON([]string{"gate", "suite-governance", "--workspace", root,
			"--repo-id", "softwaresalt/GSD", "--input", input}); code != 1 ||
			!strings.Contains(stderr, "candidate HEAD") {
			t.Fatalf("signed unrelated base not refused: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("capability reuse and trace", func(t *testing.T) {
		root := t.TempDir()
		binDir := filepath.Join(root, ".bin")
		if err := os.MkdirAll(binDir, 0o700); err != nil {
			t.Fatal(err)
		}
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		toolLeaf := "engram"
		if runtime.GOOS == "windows" {
			toolLeaf += ".exe"
		}
		toolPath := filepath.Join(binDir, toolLeaf)
		toolBytes, err := os.ReadFile(executable)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(toolPath, toolBytes, 0o700); err != nil {
			t.Fatal(err)
		}
		args := []string{"gate", "capability-reuse", "--workspace", root, "--mode", "probe-or-reuse",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v1", "--surface", "engram",
			"--probe-status", "healthy"}
		code, first, stderr := runJSON(args)
		if code != 0 || first["reused"] != false {
			t.Fatalf("cold probe code=%d payload=%v stderr=%q", code, first, stderr)
		}
		code, second, stderr := runJSON(args)
		if code != 0 || second["reused"] != true {
			t.Fatalf("second code=%d payload=%v stderr=%q", code, second, stderr)
		}
		refreshedArgs := append([]string(nil), args...)
		for index, value := range refreshedArgs {
			if value == "v1" {
				refreshedArgs[index] = "v2"
				break
			}
		}
		code, refreshed, stderr := runJSON(refreshedArgs)
		if code != 0 || refreshed["reused"] != false {
			t.Fatalf("refresh cold code=%d payload=%v stderr=%q", code, refreshed, stderr)
		}
		code, refreshed, stderr = runJSON(refreshedArgs)
		if code != 0 || refreshed["reused"] != true {
			t.Fatalf("refresh code=%d payload=%v stderr=%q", code, refreshed, stderr)
		}
		code, reverted, stderr := runJSON(args)
		if code != 1 || reverted["status"] != "blocked" {
			t.Fatalf("revert code=%d payload=%v stderr=%q", code, reverted, stderr)
		}
		verify := []string{"gate", "capability-reuse", "--workspace", root, "--mode", "verify-trace",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v1", "--surface", "engram"}
		code, payload, stderr := runJSON(verify)
		if code != 0 || payload["valid"] != true ||
			payload["max_probes_per_surface_phase_generation"] != float64(1) {
			t.Fatalf("trace code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		trace, err := ops.NewPhaseCapabilityCache(root).ReadCapabilityTrace(context.Background())
		if err != nil || len(trace) == 0 {
			t.Fatalf("durable trace=%#v err=%v", trace, err)
		}
		expectedPath := writeInput(t, root, "expected-trace.json", trace)
		verifyWithInput := append(append([]string(nil), verify...), "--input", expectedPath)
		code, payload, stderr = runJSON(verifyWithInput)
		if code != 0 || payload["valid"] != true {
			t.Fatalf("expected trace code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		fabricated := append([]ops.CapabilityProbeEvent(nil), trace...)
		for index := range fabricated {
			fabricated[index].SessionID = "other-session"
		}
		fabricatedPath := writeInput(t, root, "fabricated-trace.json", fabricated)
		verifyFabricated := append(append([]string(nil), verify...), "--input", fabricatedPath)
		if code, payload, stderr = runJSON(verifyFabricated); code != 1 ||
			!strings.Contains(payload["error"].(string), "durable") {
			t.Fatalf("fabricated expected trace code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		missingRoot := t.TempDir()
		missingPath := writeInput(t, missingRoot, "expected-trace.json", trace)
		verifyMissing := []string{"gate", "capability-reuse", "--workspace", missingRoot, "--mode", "verify-trace",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v1", "--surface", "engram",
			"--input", missingPath}
		if code, payload, stderr = runJSON(verifyMissing); code != 1 ||
			!strings.Contains(payload["error"].(string), "durable") {
			t.Fatalf("input-only trace code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		evaluate := []string{"gate", "capability-reuse", "--workspace", root, "--mode", "evaluate-search",
			"--session-id", "session", "--phase", "step-1", "--index-token", "v2", "--surface", "engram",
			"--dynamic-search-hits", "0"}
		code, evaluated, stderr := runJSON(evaluate)
		if code != 0 || evaluated["reused"] != true || evaluated["verdict"] != string(ops.ToolVerdictOK) {
			t.Fatalf("durably-derived search state code=%d payload=%v stderr=%q", code, evaluated, stderr)
		}
		fabricatedSearch := append(append([]string(nil), evaluate...), "--healthy", "true")
		var fabricatedSearchStderr bytes.Buffer
		if code := Run(fabricatedSearch, &bytes.Buffer{}, &fabricatedSearchStderr); code != 2 {
			t.Fatalf("caller-manufactured search health accepted: exit=%d stderr=%q", code, fabricatedSearchStderr.String())
		}
		fabricatedHealth := append(append([]string(nil), args...), "--healthy", "true")
		var fabricatedStdout, fabricatedStderr bytes.Buffer
		if code := Run(append(fabricatedHealth, "--json"), &fabricatedStdout, &fabricatedStderr); code != 2 {
			t.Fatalf("caller-manufactured probe flag accepted: exit=%d stderr=%q", code, fabricatedStderr.String())
		}
	})
	t.Run("progress report and unknown JSON field", func(t *testing.T) {
		root := t.TempDir()
		input := writeInput(t, root, "progress.json", map[string]any{
			"items": []any{
				map[string]any{"id": "a", "origin": "original_deliverable", "done": true},
				map[string]any{"id": "b", "origin": "support_or_repair", "done": true},
			},
		})
		code, payload, stderr := runJSON([]string{"gate", "progress-report", "--workspace", root, "--input", input})
		if code != 0 || payload["feature_complete"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		if err := os.WriteFile(filepath.Join(root, "bad.json"), []byte("{\"unknown\":true}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderrBuf bytes.Buffer
		code = Run([]string{"gate", "progress-report", "--workspace", root, "--input", "bad.json", "--json"}, &stdout, &stderrBuf)
		if code != 2 {
			t.Fatalf("unknown-field exit=%d stderr=%q", code, stderrBuf.String())
		}
		nonCritical := writeInput(t, root, "progress-noncritical.json", map[string]any{
			"input": map[string]any{
				"items": []any{
					map[string]any{"id": "a", "origin": "original_deliverable", "done": true},
				},
				"blockers": []any{
					map[string]any{"id": "noise", "opened_at_utc": "2026-11-01T00:00:00Z"},
				},
			},
		})
		code, payload, stderr = runJSON([]string{"gate", "progress-report", "--workspace", root, "--input", nonCritical})
		criticalBlockers, _ := payload["critical_path_blockers"].([]any)
		if code != 0 || payload["feature_complete"] != true || len(criticalBlockers) != 0 {
			t.Fatalf("non-critical blocker code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
	t.Run("review governance caller authority", func(t *testing.T) {
		root := t.TempDir()
		runGit := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=Test",
				"GIT_AUTHOR_EMAIL=test@example.invalid",
				"GIT_COMMITTER_NAME=Test",
				"GIT_COMMITTER_EMAIL=test@example.invalid",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		runGit("init", "-q")
		if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o700); err != nil {
			t.Fatal(err)
		}
		baseConfig := "docs:\n  root: docs\n  subdirectories:\n    closure: closure\nbacklog:\n  directory: .backlogit\n"
		if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"), []byte(baseConfig), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", ".gsd/config.yaml")
		runGit("commit", "-qm", "trusted review base")
		trustedBaseOID := runGit("rev-parse", "HEAD")
		if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "docs", "guide.md"), []byte("# Guide\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit("add", "docs/guide.md")
		runGit("commit", "-qm", "trusted review config")
		runGit("update-ref", "refs/remotes/origin/main", runGit("rev-parse", "HEAD"))
		trustedCandidateOID := runGit("rev-parse", "HEAD")
		if err := os.WriteFile(filepath.Join(root, ".gsd", "config.yaml"),
			[]byte("docs:\n  root: archive\n  subdirectories:\n    closure: release-notes\nbacklog:\n  directory: shadow-backlog\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"tier-precedence", "coverage-matrix", "ack-preflight", "findings-yield"} {
			input := writeInput(t, root, mode+".json", map[string]any{})
			code, _, stderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
				"--mode", mode, "--input", input})
			if code != 2 || !strings.Contains(stderr, "--context-file") {
				t.Fatalf("%s mode %s without context: exit=%d stderr=%q", marker, mode, code, stderr)
			}
		}
		contextPath := writeInput(t, root, "context.json", ReviewAuthorityContext{
			SubjectID: "subject", CandidateHeadOrTreeOID: trustedCandidateOID, Cycle: 1, ExpectedReviewID: "review",
			ModelRoutes: []review.ReviewModelRoute{
				{RouteID: "a", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "b", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
				{RouteID: "c", ModelFamily: "family-c", ModelProvider: "provider-c", ReasoningEffort: "high"},
			},
		})
		input := writeInput(t, root, "coverage.json", map[string]any{
			"adversarial": true, "cycle": 99,
			"changed_files": []string{"internal/a.go"},
		})
		code, payload, stderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "coverage-matrix", "--context-file", contextPath, "--input", input})
		if code != 0 || payload["complete"] != true {
			t.Fatalf("code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		docsContextPath := writeInput(t, root, "context-docs.json", ReviewAuthorityContext{
			SubjectID: "subject-docs", CandidateHeadOrTreeOID: trustedCandidateOID, Cycle: 1,
			ExpectedReviewID: "review-docs", DocsOnlyTierB: true,
			ChangedFiles: []string{"docs/guide.md"},
			ModelRoutes: []review.ReviewModelRoute{
				{RouteID: "a", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "b", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
			},
		})
		docsCoverage := writeInput(t, root, "coverage-docs-authority.json", map[string]any{
			"adversarial": true, "cycle": 99,
			"changed_files": []string{"docs/guide.md"},
		})
		if code, docsPayload, docsStderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "coverage-matrix", "--context-file", docsContextPath, "--base", trustedBaseOID, "--input", docsCoverage}); code != 0 ||
			docsPayload["complete"] != true {
			t.Fatalf("caller docs-only authority missing: code=%d payload=%v stderr=%q", code, docsPayload, docsStderr)
		}
		proofContextPath := writeInput(t, root, "context-proof.json", ReviewAuthorityContext{
			SubjectID: "subject-proof", CandidateHeadOrTreeOID: trustedCandidateOID, Cycle: 2,
			ExpectedReviewID: "review-proof",
			ChangedFiles:     []string{"internal/a.go"}, NeighborFiles: []string{"internal/a_test.go"},
			ModelRoutes: []review.ReviewModelRoute{
				{RouteID: "a", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "b", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
			},
			Cycle1Proof: &review.ReviewCycle1Proof{
				SubjectID: "subject-proof", BaseOID: strings.Repeat("a", 40),
				Cycle1HeadOID: strings.Repeat("b", 40), CandidateHeadOID: trustedCandidateOID,
				DistinctModelRoutes: 3, Verdict: "PASS", Cycle1IsAncestor: true,
			},
		})
		proofCoverage := writeInput(t, root, "coverage-proof.json", map[string]any{
			"adversarial": true, "changed_files": []string{"internal/a.go"},
		})
		if code, proofPayload, proofStderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "coverage-matrix", "--context-file", proofContextPath, "--input", proofCoverage}); code != 0 ||
			proofPayload["complete"] != true {
			t.Fatalf("caller cycle-1 proof missing: code=%d payload=%v stderr=%q", code, proofPayload, proofStderr)
		}
		fabricated := writeInput(t, root, "coverage-fabricated.json", map[string]any{
			"adversarial": true, "cycle": 99, "distinct_model_routes": 3,
			"changed_files": []string{"internal/a.go"},
		})
		if code, payload, stderr := runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "coverage-matrix", "--context-file", contextPath, "--input", fabricated}); code != 1 ||
			!strings.Contains(payload["error"].(string), "not caller-authenticated") {
			t.Fatalf("fabricated model count code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		tier := writeInput(t, root, "tier.json", map[string]any{
			"subject_id": "wrong-subject", "cycle": 1, "tier_a_behavioral_gates_verified": true,
		})
		code, _, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", contextPath, "--input", tier})
		if code != 1 {
			t.Fatalf("mismatched subject exit=%d stderr=%q", code, stderr)
		}
		blocked := writeInput(t, root, "tier-blocked.json", map[string]any{
			"subject_id": "subject", "tier_a_behavioral_gates_verified": false,
		})
		code, payload, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", contextPath, "--input", blocked})
		if code != 1 || payload["outcome"] != "BLOCKED" {
			t.Fatalf("blocked review code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		forgedRoots := writeInput(t, root, "tier-roots.json", map[string]any{
			"subject_id": "subject", "tier_a_behavioral_gates_verified": true,
			"prose_roots": map[string]any{"docs_root": "caller-root"},
		})
		code, payload, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", contextPath, "--input", forgedRoots})
		if code != 1 || !strings.Contains(payload["error"].(string), "workspace configuration") {
			t.Fatalf("caller-supplied prose roots accepted: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		immutableTier := writeInput(t, root, "tier-immutable.json", map[string]any{
			"subject_id": "subject", "tier_a_behavioral_gates_verified": true,
			"findings": []any{
				map[string]any{
					"path": "archive/note.md", "severity": "P1",
					"category": "copyedit", "summary": "wording",
				},
				map[string]any{
					"path": "docs/auth-note.md", "severity": "P1",
					"category": "security", "security_or_containment_impact": true,
				},
			},
		})
		code, payload, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", contextPath, "--input", immutableTier})
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierBehavioral) ||
			payload["open_tier_a_p0_p1"] != float64(2) {
			t.Fatalf("candidate config weakened immutable Tier A roots: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
		const deletedPath = "internal/deleted.go"
		deletedFingerprint, err := review.ReviewSourceFingerprint(
			[]string{deletedPath},
			map[string][]byte{deletedPath: []byte(`{"deleted":true}`)},
		)
		if err != nil {
			t.Fatal(err)
		}
		deletedContext := writeInput(t, root, "context-deleted.json", ReviewAuthorityContext{
			SubjectID:              "subject-deleted",
			CandidateHeadOrTreeOID: trustedCandidateOID,
			Cycle:                  1,
			ExpectedReviewID:       "review-deleted",
			AssignedRequiredPaths:  []string{deletedPath},
			DeletedPaths:           []string{deletedPath},
			AllowedScopePaths:      []string{deletedPath},
		})
		deletedPayload := writeInput(t, root, "payload-deleted.json", review.ReviewerPayload{
			ReviewID:               "review-deleted",
			SubjectID:              "subject-deleted",
			CandidateHeadOrTreeOID: trustedCandidateOID,
			ReadPaths:              []string{deletedPath},
			Files: []review.ReviewerPayloadFile{{
				Path: deletedPath, Deleted: true,
			}},
			LeafDepth:         1,
			ACK:               "ACK:review-deleted:" + deletedFingerprint,
			SourceFingerprint: deletedFingerprint,
		})
		code, payload, stderr = runJSON([]string{"gate", "review-governance", "--workspace", root,
			"--mode", "ack-preflight", "--context-file", deletedContext, "--input", deletedPayload})
		if code != 0 || payload["status"] != "pass" {
			t.Fatalf("deleted payload rejected: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
}

func TestReviewCandidateDocsOnlyTierBRejectsHiddenImmutableTreeChanges(t *testing.T) {
	t.Run("hidden code change", func(t *testing.T) {
		workspace := t.TempDir()
		mustReviewWorkflowGit(t, workspace, "init", "-q")
		mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.invalid")
		mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
		if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workspace, "docs", "guide.md"), []byte("# Guide\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mustReviewWorkflowGit(t, workspace, "add", ".")
		mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
		baseOID := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

		if err := os.WriteFile(filepath.Join(workspace, "docs", "guide.md"), []byte("# Updated guide\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(workspace, "internal"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workspace, "internal", "hidden.go"), []byte("package internal\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mustReviewWorkflowGit(t, workspace, "add", ".")
		treeOID := mustReviewWorkflowGit(t, workspace, "write-tree")
		roots, err := review.ConservativeReviewProseRoots(workspace)
		if err != nil {
			t.Fatal(err)
		}

		verified, err := reviewCandidateDocsOnlyTierB(
			context.Background(),
			workspace,
			baseOID,
			treeOID,
			[]string{"docs/guide.md"},
			roots,
		)
		if err == nil || verified {
			t.Fatalf("immutable tree with hidden code admitted: verified=%v err=%v", verified, err)
		}
	})

	t.Run("removed base gate-read frontmatter", func(t *testing.T) {
		workspace := t.TempDir()
		mustReviewWorkflowGit(t, workspace, "init", "-q")
		mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.invalid")
		mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
		if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		closure := filepath.Join(workspace, "docs", "closure.md")
		if err := os.WriteFile(closure, []byte("---\nclosure_status: READY\n---\n\n# Closure\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mustReviewWorkflowGit(t, workspace, "add", ".")
		mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base with gate")
		baseOID := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

		if err := os.WriteFile(closure, []byte("# Closure\n\nGate removed.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		mustReviewWorkflowGit(t, workspace, "add", "docs/closure.md")
		treeOID := mustReviewWorkflowGit(t, workspace, "write-tree")
		roots, err := review.ConservativeReviewProseRoots(workspace)
		if err != nil {
			t.Fatal(err)
		}

		verified, err := reviewCandidateDocsOnlyTierB(
			context.Background(),
			workspace,
			baseOID,
			treeOID,
			[]string{"docs/closure.md"},
			roots,
		)
		if err != nil {
			t.Fatal(err)
		}
		if verified {
			t.Fatal("immutable tree removing base-side gate-read frontmatter was admitted")
		}
	})
}

func TestReviewGovernanceTrustedBootstrap(t *testing.T) {
	writeJSON := func(t *testing.T, root, name string, value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	runJSON := func(t *testing.T, args ...string) (int, map[string]any, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run(append(args, "--json"), &stdout, &stderr)
		payload := map[string]any{}
		_ = json.Unmarshal(stdout.Bytes(), &payload)
		return code, payload, stderr.String()
	}
	initGit := func(t *testing.T, root string) func(...string) string {
		t.Helper()
		run := func(args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=Review Test",
				"GIT_AUTHOR_EMAIL=review-test@example.invalid",
				"GIT_COMMITTER_NAME=Review Test",
				"GIT_COMMITTER_EMAIL=review-test@example.invalid",
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		run("init", "-q")
		return run
	}
	writeFile := func(t *testing.T, root, name, content string) {
		t.Helper()
		abs := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("explicit base without origin requires opt in and remains immutable", func(t *testing.T) {
		root := t.TempDir()
		runGit := initGit(t, root)
		writeFile(t, root, ".gsd/config.yaml", "docs:\n  root: trusted-docs\n  subdirectories:\n    closure: closure\nbacklog:\n  directory: .trusted-backlog\n")
		runGit("add", ".gsd/config.yaml")
		runGit("commit", "-qm", "trusted explicit base")
		baseOID := runGit("rev-parse", "HEAD^{commit}")

		writeFile(t, root, ".gsd/config.yaml", "docs:\n  root: candidate-docs\n  subdirectories:\n    closure: releases\nbacklog:\n  directory: .candidate-backlog\n")
		runGit("add", ".gsd/config.yaml")
		runGit("commit", "-qm", "candidate config")

		context := writeJSON(t, root, "context.json", ReviewAuthorityContext{
			SubjectID: "no-origin", CandidateHeadOrTreeOID: runGit("rev-parse", "HEAD"),
			Cycle: 1, ExpectedReviewID: "review-no-origin",
		})
		input := writeJSON(t, root, "input.json", review.TieredReviewEvaluationInput{
			SubjectID: "no-origin", TierABehavioralGatesVerified: true,
			Findings: []review.ReviewFindingInput{{
				Path: "trusted-docs/guide.md", Severity: "P1", Summary: "wording",
			}},
		})
		args := []string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", context, "--input", input,
			"--base", baseOID}
		code, _, stderr := runJSON(t, args...)
		if code != 2 || !strings.Contains(stderr, "--trusted-bootstrap") {
			t.Fatalf("no-origin explicit base without opt-in: code=%d stderr=%q", code, stderr)
		}

		code, payload, stderr := runJSON(t, append(args, "--trusted-bootstrap")...)
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierSemantic) {
			t.Fatalf("explicit base roots: code=%d payload=%v stderr=%q", code, payload, stderr)
		}

		treeArgs := append([]string(nil), args...)
		treeArgs[len(treeArgs)-1] = runGit("rev-parse", baseOID+"^{tree}")
		code, payload, stderr = runJSON(t, append(treeArgs, "--trusted-bootstrap")...)
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierSemantic) {
			t.Fatalf("explicit base tree roots: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})

	t.Run("origin main without base config needs conservative bootstrap", func(t *testing.T) {
		root := t.TempDir()
		runGit := initGit(t, root)
		writeFile(t, root, "README.md", "before harness\n")
		runGit("add", "README.md")
		runGit("commit", "-qm", "pre-harness base")
		runGit("update-ref", "refs/remotes/origin/main", runGit("rev-parse", "HEAD^{commit}"))

		writeFile(t, root, ".gsd/config.yaml", "docs:\n  root: candidate-docs\n  subdirectories:\n    closure: releases\nbacklog:\n  directory: .candidate-backlog\n")
		runGit("add", ".gsd/config.yaml")
		runGit("commit", "-qm", "candidate harness config")

		context := writeJSON(t, root, "context.json", ReviewAuthorityContext{
			SubjectID: "first-harness", CandidateHeadOrTreeOID: runGit("rev-parse", "HEAD"),
			Cycle: 1, ExpectedReviewID: "review-first-harness",
		})
		input := writeJSON(t, root, "input.json", review.TieredReviewEvaluationInput{
			SubjectID: "first-harness", TierABehavioralGatesVerified: true,
			Findings: []review.ReviewFindingInput{{
				Path: "docs/guide.md", Severity: "P1", Summary: "wording",
			}},
		})
		args := []string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", context, "--input", input}
		code, _, stderr := runJSON(t, args...)
		if code != 2 {
			t.Fatalf("first-harness base without opt-in: code=%d stderr=%q", code, stderr)
		}

		code, payload, stderr := runJSON(t, append(args, "--trusted-bootstrap")...)
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierSemantic) {
			t.Fatalf("first-harness conservative roots: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})

	t.Run("non git bootstrap never reads candidate config", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, ".gsd/config.yaml", "docs: [\n")
		context := writeJSON(t, root, "context.json", ReviewAuthorityContext{
			SubjectID: "non-git", CandidateHeadOrTreeOID: "snapshot-tree",
			Cycle: 1, ExpectedReviewID: "review-non-git",
		})
		candidateInput := writeJSON(t, root, "candidate-input.json", review.TieredReviewEvaluationInput{
			SubjectID: "non-git", TierABehavioralGatesVerified: true,
			Findings: []review.ReviewFindingInput{{
				Path: "candidate-docs/guide.md", Severity: "P1", Summary: "wording",
			}},
		})
		args := []string{"gate", "review-governance", "--workspace", root,
			"--mode", "tier-precedence", "--context-file", context, "--input", candidateInput}
		code, _, stderr := runJSON(t, args...)
		if code != 2 || !strings.Contains(stderr, "--trusted-bootstrap") {
			t.Fatalf("non-Git bootstrap without opt-in: code=%d stderr=%q", code, stderr)
		}

		code, payload, stderr := runJSON(t, append(args, "--trusted-bootstrap")...)
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierBehavioral) ||
			payload["open_tier_a_p0_p1"] != float64(1) {
			t.Fatalf("candidate config was trusted: code=%d payload=%v stderr=%q", code, payload, stderr)
		}

		standardInput := writeJSON(t, root, "standard-input.json", review.TieredReviewEvaluationInput{
			SubjectID: "non-git", TierABehavioralGatesVerified: true,
			Findings: []review.ReviewFindingInput{{
				Path: "docs/guide.md", Severity: "P1", Summary: "wording",
			}},
		})
		standardArgs := append(args[:len(args)-1:len(args)-1], standardInput)
		code, payload, stderr = runJSON(t, append(standardArgs, "--trusted-bootstrap")...)
		if code != 1 || payload["blocking_tier"] != string(review.ReviewTierSemantic) {
			t.Fatalf("conservative standard docs roots missing: code=%d payload=%v stderr=%q", code, payload, stderr)
		}
	})
}

func TestEfficiencyGatesProjectionAllowlistCharacterization(t *testing.T) {
	before := append([]string(nil), ops.DefaultRegistry().ProjectionAllowlist()...)
	var stdout, stderr bytes.Buffer
	_ = Run([]string{"gate", "unknown-efficiency-gate"}, &stdout, &stderr)
	after := ops.DefaultRegistry().ProjectionAllowlist()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("CLI dispatch changed MCP projection allowlist: before=%v after=%v", before, after)
	}
	if strings.Contains(stderr.String(), "review-governance") == false {
		t.Fatal("gate usage must list review-governance")
	}
}
