package gitops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	shipTemplatePath = "../../templates/agents/_ship.agent.md.tmpl"
	shipMirrorPath   = "../../.github/agents/_ship.agent.md"
	manifestPath     = "../../.gsd/harness-manifest.yaml"
)

func readLF(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// branchBlockLines extracts the normalized branch comparison/creation lines
// (every line that consumes selected_branch or calls ensure-branch, plus the
// BRANCH_MISMATCH halt line for an unrelated branch).
func branchBlockLines(src string) []string {
	var out []string
	for _, l := range strings.Split(src, "\n") {
		n := strings.TrimSpace(strings.ReplaceAll(l, "{{DEFAULT_BRANCH}}", "main"))
		if strings.Contains(n, "selected_branch") || strings.Contains(n, "ensure-branch") {
			out = append(out, n)
		}
	}
	return out
}

var titleDerived = []*regexp.Regexp{
	regexp.MustCompile("git checkout -b (feat|chore)/"),
	regexp.MustCompile(`checkout -b --`),
	regexp.MustCompile("`(feat|chore)/\\{[a-z-]+\\}`"),
	regexp.MustCompile(`\{(feature|chore)-slug\}`),
	regexp.MustCompile(`derived from the shipment title`),
}

func TestShipConsumesSelectedBranchInBothCopies(t *testing.T) {
	for _, p := range []string{shipTemplatePath, shipMirrorPath} {
		src := readLF(t, p)
		for _, want := range []string{"selected_branch", "gsd op git ensure-branch --shipment {shipment_id}", "never fall back to a derived name"} {
			if !strings.Contains(src, want) {
				t.Errorf("%s: missing %q", p, want)
			}
		}
	}
}

func TestNoSurvivingTitleDerivedBranchExpression(t *testing.T) {
	for _, p := range []string{shipTemplatePath, shipMirrorPath} {
		src := readLF(t, p)
		for _, re := range titleDerived {
			if loc := re.FindStringIndex(src); loc != nil {
				t.Errorf("%s: title-derived branch expression survives: %q", p, src[loc[0]:loc[1]])
			}
		}
	}
}

func TestShipTemplateAndMirrorBranchBlocksDoNotDiverge(t *testing.T) {
	tl, ml := branchBlockLines(readLF(t, shipTemplatePath)), branchBlockLines(readLF(t, shipMirrorPath))
	if len(tl) == 0 || len(tl) != len(ml) {
		t.Fatalf("branch block line counts differ or empty: template=%d mirror=%d", len(tl), len(ml))
	}
	for i := range tl {
		if tl[i] != ml[i] {
			t.Errorf("branch block divergence at line %d:\n template: %s\n mirror:   %s", i, tl[i], ml[i])
		}
	}
}

func TestOptionLikeAdjacentBranchRoundTripsIntact(t *testing.T) {
	ws := fixture(t, "5-S", "feat/-dash-first")
	res := EnsureBranch(context.Background(), ws, "5-S")
	if res.Outcome != OutcomeEnsured {
		t.Fatalf("hyphen-adjacent name must be data, not a flag: %+v", res)
	}
	if got := head(t, ws); got != "feat/-dash-first" {
		t.Fatalf("HEAD=%q", got)
	}
}

func TestBlockedGateProducesNoBranchCreation(t *testing.T) {
	ws := fixture(t, "6-S", "-evil")
	if res := EnsureBranch(context.Background(), ws, "6-S"); res.Outcome != OutcomeRefused {
		t.Fatalf("%+v", res)
	}
	if out, _ := git(t, ws, "branch", "--list"); strings.Contains(out, "evil") || strings.Count(out, "\n") > 0 {
		t.Fatalf("no branch may be created on a refusal: %q", out)
	}
}

func TestShipMirrorManifestChecksumParity(t *testing.T) {
	sum := sha256.Sum256([]byte(readLF(t, shipMirrorPath)))
	want := hex.EncodeToString(sum[:])
	manifest := readLF(t, manifestPath)
	re := regexp.MustCompile(`(?m)- path: "\.github/agents/_ship\.agent\.md"\n\s+primitive: \d+\n\s+template: "[^"]*"\n\s+checksum: "([0-9a-f]{64})"`)
	m := re.FindAllStringSubmatch(manifest, -1)
	if len(m) != 1 {
		t.Fatalf("exactly one manifest entry for the Ship mirror required, found %d", len(m))
	}
	if m[0][1] != want {
		t.Errorf("manifest checksum %s != sha256(LF mirror) %s", m[0][1], want)
	}
}
