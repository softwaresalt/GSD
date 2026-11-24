package verifyworkspace

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestReviewTierPrecedenceContract(t *testing.T) {
	const marker = "240.011-T:TestReviewTierPrecedenceContract"
	root := filepath.Clean(filepath.Join("..", ".."))
	templatePath := filepath.Join(root, "templates", "skills", "review", "SKILL.md.tmpl")
	mirrorPath := filepath.Join(root, ".github", "skills", "review", "SKILL.md")
	template, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := os.ReadFile(mirrorPath)
	if err != nil {
		t.Fatal(err)
	}
	required := []string{
		"P-014.1",
		"ReviewTierBehavioral",
		"ReviewTierSemantic",
		"SuppressTierBLoops: true",
		"MaxSemanticProsePasses = 1",
		"gsd gate review-governance --mode coverage-matrix --context-file",
		"gsd gate review-governance --mode ack-preflight --context-file",
		"--base <trusted-workspace-base>",
		"--trusted-bootstrap",
		"authenticated workspace-specific base",
		"first-harness base with no `.gsd/config.yaml`",
		"fixed conservative Tier-A-safe roots",
		"never reads candidate `.gsd/config.yaml`",
		"Without `--trusted-bootstrap`",
		"Persona responses remain a JSON array",
		"Before Step 3.5, the caller—not persona files—binds each array into a `ReviewerPayload` envelope",
		"`ReviewID`, `SubjectID`, `CandidateHeadOrTreeOID`, `ReadPaths`, `Files`, `LeafDepth`",
		"`Body`/`Text`, `ACK`/`ACKToken`, and `SourceFingerprint`",
		"`AssignedRequiredPaths`, `DeletedPaths`, and `AllowedScopePaths` remain in the caller-owned `ReviewAuthorityContext`",
		"Deleted paths stay in the coverage matrix",
		`{"path":"<path>","deleted":true}`,
		"tombstones for `DeletedPaths`",
		"fixed deterministic `{\"deleted\":true}` evidence",
		"a disk read",
		"Remaining Tier A or Tier B P2/P3 findings also require",
		"`ACK:<review_id>:<source_fingerprint>`",
		"Step 3.5 accepts that caller-bound `ReviewerPayload` envelope",
		"gsd gate review-governance --mode tier-precedence --context-file",
		"gsd gate review-governance --mode findings-yield --context-file",
		"true_positive",
		"duplicate",
		"invalid_evidence",
		"stash.jsonl",
		"archive/stash.jsonl",
		"checkpoints/**",
		"archive/checkpoints/**",
		"reconcile/**",
		"evidence/*.json",
		"closure_status",
		"compaction_status",
		"schema_version",
		"dependencies",
		"items",
		"README.md",
		"CHANGELOG.md",
	}
	for label, content := range map[string]string{"template": string(template), "mirror": string(mirror)} {
		for _, clause := range required {
			if !strings.Contains(content, clause) {
				t.Errorf("%s: %s missing clause %q", marker, label, clause)
			}
		}
	}
	const stalePayloadFieldList = "`AssignedRequiredPaths`, `ReadPaths`, `AllowedScopePaths`, `LeafDepth`"
	for label, content := range map[string]string{"template": string(template), "mirror": string(mirror)} {
		for _, stale := range []string{
			stalePayloadFieldList,
			"`AssignedRequiredPaths`, `DeletedPaths`, `ReadPaths`, `AllowedScopePaths`, `LeafDepth`",
		} {
			if strings.Contains(content, stale) {
				t.Errorf("%s: %s still places authority-only fields in ReviewerPayload", marker, label)
			}
		}
	}
	unresolved := regexp.MustCompile(`\{\{[^}]+\}\}`)
	if matches := unresolved.FindAll(mirror, -1); len(matches) != 0 {
		t.Fatalf("%s: mirror retains unresolved placeholders: %q", marker, matches)
	}
	for _, placeholder := range []string{"{{DOCS_ROOT}}", "{{BACKLOG_DIRECTORY}}", "{{DOCS_CLOSURE}}", "{{SECURITY_REVIEW_PATTERNS}}"} {
		if !bytesContains(template, []byte(placeholder)) {
			t.Errorf("%s: template no longer carries %s", marker, placeholder)
		}
	}

	rawManifest, err := os.ReadFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		VariablesUsed map[string]string `yaml:"variables_used"`
	}
	if err := yaml.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatal(err)
	}
	rendered := string(template)
	for key, value := range manifest.VariablesUsed {
		rendered = strings.ReplaceAll(rendered, "{{"+key+"}}", value)
	}
	if unresolved.MatchString(rendered) {
		t.Fatalf("%s: rendered template retains unresolved placeholders", marker)
	}
	normalizedMirror := strings.ReplaceAll(string(mirror), "Python Reviewer", "Go Reviewer")
	if got := strings.Count(string(mirror), "Python Reviewer"); got != 2 {
		t.Fatalf("%s: legacy Python Reviewer allowlist count=%d, want 2", marker, got)
	}
	if rendered != normalizedMirror {
		t.Fatalf("%s: rendered template and mirror differ outside the 2-occurrence Python/Go reviewer allowlist", marker)
	}
}

func bytesContains(data, needle []byte) bool {
	return strings.Contains(string(data), string(needle))
}
