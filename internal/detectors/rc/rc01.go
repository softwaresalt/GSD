package rc

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
		path := filepath.Join(ctx.WorkspaceRoot, filepath.FromSlash(rel))
		info, statErr := os.Lstat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			findings = append(findings, finding(rel, RuleMD041Docs, "unable to read governed document: "+err.Error()))
			continue
		}
		if isGovernedDoc(rel) {
			parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
			if enabled[RuleMD041Docs] {
				if parsed.Error != nil {
					findings = append(findings, finding(rel, RuleMD041Docs, parsed.Error.Message))
				} else if !hasH1(raw) {
					findings = append(findings, finding(rel, RuleMD041Docs, "document must contain exactly one H1"))
				}
			}
			if enabled[RuleCompoundRefs] && parsed.Error == nil {
				if detail := compoundRefsMismatch(parsed.Data, raw); detail != "" {
					findings = append(findings, finding(rel, RuleCompoundRefs, detail))
				}
			}
		}
		if enabled[RuleRoleBoundary] && isPipelineAgent(rel) {
			if detail := roleBoundaryDrift(rel, raw); detail != "" {
				findings = append(findings, finding(rel, RuleRoleBoundary, detail))
			}
		}
		if enabled[RuleP014Authority] && reviewerPayloadAuthorityLeak(raw) {
			findings = append(findings, finding(rel, RuleP014Authority, "ReviewerPayload contains caller-authoritative scope fields"))
		}
	}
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

var compoundCountPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[` + "`*" + `]*([0-9]+)[` + "`*" + `]*\s+unique\s+(?:` + "`?" + `docs/compound/` + "`?" + `\s+)?(?:institutional\s+)?learnings`),
	regexp.MustCompile(`(?i)[` + "`*" + `]*([0-9]+)[` + "`*" + `]*(?:/[0-9]+)?\s+compound_refs\s+parity`),
	regexp.MustCompile(`(?i)[` + "`*" + `]*([0-9]+)[` + "`*" + `]*\s+(?:unique\s+)?(?:institutional\s+)?learnings?\b.{0,120}\bcompound_refs\b`),
}

func compoundRefsMismatch(data map[string]any, raw []byte) string {
	value, ok := data["compound_refs"]
	if !ok {
		return ""
	}
	refs, ok := value.([]any)
	if !ok {
		return "compound_refs must be a YAML sequence"
	}
	seen := make(map[string]bool)
	for _, item := range refs {
		ref, ok := item.(string)
		if !ok || strings.TrimSpace(ref) == "" {
			return "compound_refs must contain non-empty paths"
		}
		seen[ref] = true
	}
	if len(seen) != len(refs) {
		return "compound_refs contains duplicate paths"
	}
	text := frontmatterBody(raw)
	for _, pattern := range compoundCountPatterns {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			claim, err := strconv.Atoi(match[1])
			if err == nil && claim != len(refs) {
				return "compound_refs declares " + strconv.Itoa(len(refs)) + " paths but prose claims " + strconv.Itoa(claim)
			}
		}
	}
	return ""
}

func frontmatterBody(raw []byte) string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return text
	}
	rest := strings.TrimPrefix(text, "---\n")
	if end := strings.Index(rest, "\n---\n"); end >= 0 {
		return rest[end+5:]
	}
	return text
}

func isPipelineAgent(rel string) bool {
	return rel == ".github/agents/_stage.agent.md" || rel == ".github/agents/_orchestrator.agent.md"
}

func roleBoundaryDrift(rel string, raw []byte) string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.HasSuffix(rel, "_orchestrator.agent.md") {
		low := strings.ToLower(text)
		if !strings.Contains(low, "orchestration layer only") ||
			(!strings.Contains(low, "route but never perform") && !strings.Contains(low, "do not perform stage or ship work directly")) {
			return "orchestrator must state that it routes but never performs Stage or Ship work"
		}
		return ""
	}
	if !strings.Contains(text, "## Role Boundary (NON-NEGOTIABLE)") {
		return "Stage Role Boundary heading is missing"
	}
	required := map[string]bool{"Source code": false, "Build": false, "PR": false}
	for _, line := range strings.Split(text, "\n") {
		parts := strings.Split(line, "|")
		if len(parts) != 5 {
			continue
		}
		category := strings.TrimSpace(parts[1])
		allowed := strings.ToLower(strings.TrimSpace(parts[2]))
		_ = strings.TrimSpace(parts[3])
		if _, ok := required[category]; !ok {
			continue
		}
		required[category] = true
		if allowed != "—" && allowed != "-" && allowed != "" {
			for _, verb := range []string{"write", "modify", "delete", "run ", "build", "test", "lint", "create", "push", "merge", "claim", "close"} {
				if strings.Contains(allowed, verb) {
					return category + " row grants forbidden mutation"
				}
			}
		}
	}
	for category, present := range required {
		if !present {
			return category + " Role Boundary row is missing"
		}
	}
	return ""
}

var reviewerAuthorityPattern = regexp.MustCompile(`(?i)reviewerpayload[^.\n]{0,300}(assignedrequiredpaths|allowedscopepaths|deletedpaths|assigned_required_paths|allowed_scope_paths|deleted_paths)`)

func reviewerPayloadAuthorityLeak(raw []byte) bool {
	return reviewerAuthorityPattern.Match(raw)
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
