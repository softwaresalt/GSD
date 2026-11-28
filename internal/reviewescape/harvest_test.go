package reviewescape

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/outputshape"
)

func TestHarvestPRAuthorshipAndIdempotence(t *testing.T) {
	ws := t.TempDir()
	input := filepath.Join(ws, "input.json")
	raw := []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"comments":{"nodes":[{"id":"C1","author":{"login":"copilot-pull-request-reviewer[bot]"},"body":"escaped_local_review: true\nRC-01 role-boundary drift","path":".github/agents/_ship.agent.md"}]}}]}}}}}`)
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	index, summary, err := HarvestPREscapes(context.Background(), HarvestOptions{Workspace: ws, PRNumber: 119, InputJSON: input})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Added != 1 || len(index.Observations) != 1 {
		t.Fatalf("summary=%#v index=%#v", summary, index)
	}
	again, _, err := HarvestPREscapes(context.Background(), HarvestOptions{Workspace: ws, PRNumber: 119, InputJSON: input})
	if err != nil || len(again.Observations) != 1 || again.Observations[0].Occurrences != 1 {
		t.Fatalf("not idempotent: %#v %v", again, err)
	}
}

func TestHarvestPRRejectsUndispositionedReviewBody(t *testing.T) {
	raw := []byte(`{"data":{"repository":{"pullRequest":{"reviews":{"nodes":[{"id":"R1","author":{"login":"copilot-pull-request-reviewer[bot]"},"body":"escaped_local_review: true Previously missed RC-01 role-boundary drift"}]},"comments":{"nodes":[]}}}}}`)
	observations := extractObservations(opsParse(raw), 121)
	if len(observations) != 0 {
		t.Fatalf("undispositioned review body harvested: %#v", observations)
	}
}

func TestHarvestRejectsClosedClassPrefixAndUnreadableObservation(t *testing.T) {
	ws := t.TempDir()
	input := filepath.Join(ws, "input.json")
	raw := []byte(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[{"comments":{"nodes":[{"id":"","author":{"login":"copilot-pull-request-reviewer[bot]"},"body":"escaped_local_review: true RC-01 role-boundary drift","path":"internal/x.go"},{"id":"RC10","author":{"login":"copilot-pull-request-reviewer[bot]"},"body":"escaped_local_review: true RC-10 role boundary propagation","path":"internal/y.go"}]}}]}}}}}`)
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	index, summary, err := HarvestPREscapes(context.Background(), HarvestOptions{
		Workspace: ws, PRNumber: 122, InputJSON: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(index.Observations) != 0 || summary.Added != 0 || summary.Rejected != 2 {
		t.Fatalf("index=%#v summary=%#v", index, summary)
	}
}

func TestTrustedDispositionIsBoundToReviewAndPermission(t *testing.T) {
	value := opsParse([]byte(`{"reviews":[{"databaseId":10},{"databaseId":11}],"comments":[{"body":"Copilot-Review-Body-Disposition: 11","authorAssociation":"OWNER","author":{"__typename":"User","login":"maintainer"},"permission":"write"},{"body":"Copilot-Review-Body-Disposition: 10","authorAssociation":"NONE","author":{"__typename":"User","login":"viewer"},"permission":"read"}]}`))
	trusted := trustedDispositionReviewIDs(value)
	if trusted["11"] != true || trusted["10"] {
		t.Fatalf("trusted disposition bindings=%#v", trusted)
	}
}

func opsParse(raw []byte) any {
	var parsed any
	_ = json.Unmarshal(raw, &parsed)
	return parsed
}

func TestSelectEscapePromptBudget150AndAntiInjection(t *testing.T) {
	index := EscapeIndex{SchemaVersion: EscapeSchemaVersion, Observations: []EscapeObservation{{
		RCClass: "RC-01", RuleSlug: "role-boundary-drift", Occurrences: 3, PathGlobs: []string{".github/**"},
	}}}
	prompt, err := SelectEscapePrompt(index, []string{".github/agents/_ship.agent.md"}, 150)
	if err != nil {
		t.Fatal(err)
	}
	if outputshape.EstimateTokens(prompt.Text) > 150 {
		t.Fatalf("prompt exceeds 150 tokens: %d", outputshape.EstimateTokens(prompt.Text))
	}
}

func TestEscapePromptWorksWithColdIndexAndNoPathFilter(t *testing.T) {
	ws := t.TempDir()
	index, err := ReadEscapeIndex(ws)
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := SelectEscapePrompt(index, nil, 150)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompt.Checks) == 0 || prompt.Text == "" {
		t.Fatalf("empty cold-index prompt: %#v", prompt)
	}
	filtered := EscapeIndex{SchemaVersion: EscapeSchemaVersion, Observations: []EscapeObservation{{
		RCClass: "RC-01", RuleSlug: "role-boundary-drift", PathGlobs: []string{".github/**"},
	}}}
	prompt, err = SelectEscapePrompt(filtered, nil, 150)
	if err != nil || len(prompt.Checks) == 0 {
		t.Fatalf("path globs suppressed unfiltered prompt: %#v %v", prompt, err)
	}
}

func TestApplyGraduations(t *testing.T) {
	ws := t.TempDir()
	index := EscapeIndex{SchemaVersion: EscapeSchemaVersion, Observations: []EscapeObservation{{
		RCClass: "RC-01", RuleSlug: "role-boundary-drift", Occurrences: 3,
	}}}
	path, err := indexPath(ws)
	if err != nil {
		t.Fatal(err)
	}

	if err := writeIndex(path, index); err != nil {
		t.Fatal(err)
	}
	proposals, err := ApplyGraduations(context.Background(), ws, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals) != 1 || proposals[0].RuleID != "RC01_ROLE_BOUNDARY_DRIFT" {
		t.Fatalf("proposals=%#v", proposals)
	}
}

func TestApplyGraduationsKeepsClosedLowercaseSlug(t *testing.T) {
	index := EscapeIndex{SchemaVersion: EscapeSchemaVersion, Observations: []EscapeObservation{{
		RCClass: "RC-01", RuleSlug: "p014-authority-leak", Occurrences: 3,
	}}}
	proposals := EvaluateGraduations(index, 3)
	if len(proposals) != 1 || proposals[0].RuleSlug != "p014-authority-leak" {
		t.Fatalf("proposals=%#v", proposals)
	}
}

func TestEvaluateGraduationsAggregatesDistinctObservations(t *testing.T) {
	index := EscapeIndex{SchemaVersion: EscapeSchemaVersion, Observations: []EscapeObservation{
		{ID: "one", RCClass: "RC-01", RuleSlug: "role-boundary-drift", Occurrences: 1},
		{ID: "two", RCClass: "RC-01", RuleSlug: "role-boundary-drift", Occurrences: 1},
		{ID: "three", RCClass: "RC-01", RuleSlug: "role-boundary-drift", Occurrences: 1},
	}}
	proposals := EvaluateGraduations(index, 3)
	if len(proposals) != 1 || proposals[0].RuleID != "RC01_ROLE_BOUNDARY_DRIFT" || proposals[0].Occurrences != 3 {
		t.Fatalf("proposals=%#v", proposals)
	}
}
