package rc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/reviewescape"
)

const (
	RuleMD041Docs     = "RC01_MD041_DOCS"
	RuleCompoundRefs  = "RC01_COMPOUND_REFS_COUNT"
	RuleRoleBoundary  = "RC01_ROLE_BOUNDARY_DRIFT"
	RuleP014Authority = "RC01_P014_AUTHORITY_LEAK"
)

func Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error) {
	if reg == nil {
		reg = detectors.NewDetectorRegistry()
	}
	if err := reg.Register(EntryRC01()); err != nil {
		return reg, err
	}
	return reg, nil
}

func EntryRC01() detectors.DetectorEntry {
	return detectors.DetectorEntry{
		DetectorID:  "RC-01",
		Domain:      "pre-review escape checks",
		Version:     "1.0.0",
		Description: "Deterministic mechanical checks for recurring review escapes.",
		Category:    "documentation",
		TargetGlobs: []string{"docs/**/*.md", ".github/**/*.md"},
		Fn:          runRC01,
	}
}

func runRC01(ctx detectors.DetectorContext) []detectors.DetectorFinding {
	if ctx.TargetFiles != nil && len(ctx.TargetFiles) == 0 {
		return nil
	}
	enabled := builtInRules()
	if index, err := reviewescape.ReadEscapeIndex(ctx.WorkspaceRoot); err == nil {
		for _, id := range index.GraduatedDetectors {
			if id != RuleRoleBoundary && id != RuleP014Authority {
				return []detectors.DetectorFinding{{
					DetectorID: "RC-01", Category: "configuration", Severity: "high",
					Summary:         "unknown graduated detector " + id,
					Recommendation:  "Remove the unknown detector from graduated_detectors.",
					RemediationType: "manual", Confidence: 1, BlastRadius: "workspace",
					RawDetail: "unknown graduated detector",
				}}
			}
			enabled[id] = true
		}
	}
	var findings []detectors.DetectorFinding
	for _, rel := range ctx.TargetFiles {
		rel = filepath.ToSlash(rel)
		if !isGovernedDoc(rel) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(ctx.WorkspaceRoot, filepath.FromSlash(rel)))
		if err != nil {
			findings = append(findings, finding(rel, RuleMD041Docs, "unable to read governed document: "+err.Error()))
			continue
		}
		parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
		if parsed.Error != nil {
			findings = append(findings, finding(rel, RuleMD041Docs, parsed.Error.Message))
		} else if !hasH1(raw) {
			findings = append(findings, finding(rel, RuleMD041Docs, "document must contain exactly one H1"))
		}
	}
	_ = enabled
	return findings
}

func builtInRules() map[string]bool {
	return map[string]bool{RuleMD041Docs: true, RuleCompoundRefs: true}
}

func isGovernedDoc(rel string) bool {
	if !strings.HasSuffix(rel, ".md") || !strings.HasPrefix(rel, "docs/") {
		return false
	}
	for _, root := range []string{"reviews", "plans", "decisions", "closure", "memory"} {
		if strings.HasPrefix(rel, "docs/"+root+"/") {
			return true
		}
	}
	return false
}

func hasH1(raw []byte) bool {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	inFence, count := false, 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(trimmed, "# ") {
			count++
		}
	}
	return count == 1
}

func finding(rel, rule, detail string) detectors.DetectorFinding {
	return detectors.DetectorFinding{
		DetectorID: "RC-01", Category: "documentation", Severity: "high",
		Summary: rule + ": " + detail, AffectedArtifacts: []string{rel},
		Recommendation:  "Correct the governed document and rerun the pre-review gate.",
		RemediationType: "auto", Confidence: 1, BlastRadius: "file",
		RawDetail: rule,
	}
}

var _ = errors.Is
var _ = fmt.Sprintf
