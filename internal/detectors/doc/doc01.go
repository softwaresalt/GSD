// Package doc implements DOC-* evidence and documentation validator detectors, starting with DOC-01.
package doc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

// Identity constants for DOC-01.
const (
	DetectorID  = "DOC-01"
	Domain      = "documentation_evidence"
	Version     = "1.0.0"
	Category    = "artifact_hygiene"
	Description = "Validates post-merge closure documentation, compaction and condition completeness (gates.ClosureArtifactComplete), Markdown table/heading structure, backlog citations, and close_evidence JSON provenance."
)

// TargetGlobs lists workspace-relative path patterns monitored by DOC-01.
var TargetGlobs = []string{
	"**/*-post-merge-closure.md",
	"docs/closure/*-post-merge-closure.md",
	".gsd/config.yaml",
	".gsd/workspace-profile.yaml",
}

var (
	docFrontmatterRe = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---\r?\n?(.*)\z`)
	docSHARe         = regexp.MustCompile(`^[0-9a-f]{40}$`)
	docHeadingRe     = regexp.MustCompile(`^#{1,6}\s+\S`)
	docFenceRe       = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
)

// Detect executes DOC-01 against ctx.
func Detect(ctx detectors.DetectorContext) []detectors.DetectorFinding {
	root := ctx.WorkspaceRoot
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}

	closureDirAbs, err := gates.ResolveClosureDir(root)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure directory resolution failed (DOC-01/closure-dir-invalid): %v", err),
				[]string{".gsd/config.yaml"},
				"Set docs.root and docs.subdirectories.closure in .gsd/config.yaml to clean workspace-contained relative paths.",
			),
		}
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	relDir, err := filepath.Rel(realRoot, closureDirAbs)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure directory resolution failed (DOC-01/closure-dir-invalid): %v", err),
				[]string{".gsd/config.yaml"},
				"Ensure the configured closure directory resolves inside the workspace root.",
			),
		}
	}
	closureDirRel := strings.TrimPrefix(filepath.ToSlash(relDir), "./")

	discovered := discoverClosureFiles(root, closureDirAbs, closureDirRel)
	candidates := selectCandidateClosures(ctx, root, realRoot, closureDirRel, discovered)
	if len(candidates) == 0 {
		return nil
	}

	backlogDir, hasBacklog := resolveOptionalBacklogDir(root)

	var findings []detectors.DetectorFinding
	for _, relPath := range candidates {
		findings = append(findings, validateClosureArtifact(root, relPath, backlogDir, hasBacklog)...)
	}
	return findings
}

func docFinding(summary string, artifacts []string, rec string) detectors.DetectorFinding {
	return detectors.DetectorFinding{
		DetectorID:        DetectorID,
		Category:          Category,
		Severity:          "high",
		Summary:           summary,
		AffectedArtifacts: artifacts,
		Recommendation:    rec,
		RemediationType:   "manual",
		Confidence:        1.0,
		BlastRadius:       "medium",
	}
}

func normalizeTargetRel(root, raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		absRoot, err := filepath.Abs(root)
		if err != nil {
			absRoot = root
		}
		realRoot, err := filepath.EvalSymlinks(absRoot)
		if err != nil {
			realRoot = absRoot
		}
		if rel, rerr := filepath.Rel(absRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
			p = rel
		} else if rel, rerr := filepath.Rel(realRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
			p = rel
		}
	}
	p = filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	return strings.TrimPrefix(p, "./")
}

func discoverClosureFiles(root, closureDirAbs, closureDirRel string) []string {
	entries, err := os.ReadDir(closureDirAbs)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "-post-merge-closure.md") {
			continue
		}
		rel := closureDirRel + "/" + entry.Name()
		if closureDirRel == "." {
			rel = entry.Name()
		}
		if resolved, rerr := ops.ResolveContainedPath(root, rel); rerr == nil {
			if info, serr := os.Stat(resolved); serr == nil && info.Mode().IsRegular() {
				out = append(out, rel)
			}
		}
	}
	sort.Strings(out)
	return out
}

func selectCandidateClosures(ctx detectors.DetectorContext, root, realRoot, closureDirRel string, discovered []string) []string {
	if len(ctx.TargetFiles) == 0 {
		return discovered
	}
	targetSet := make(map[string]bool, len(ctx.TargetFiles))
	inspectAll := false
	inspectEvidenceLinks := false
	prefix := closureDirRel + "/"
	if closureDirRel == "." {
		prefix = ""
	}
	for _, tf := range ctx.TargetFiles {
		rel := normalizeTargetRel(root, tf)
		if rel == "" {
			continue
		}
		targetSet[rel] = true
		resolvedRel := ""
		if resolvedAbs, err := ops.ResolveContainedPath(root, rel); err == nil {
			if rrel, rerr := filepath.Rel(realRoot, resolvedAbs); rerr == nil {
				resolvedRel = strings.TrimPrefix(filepath.ToSlash(rrel), "./")
				if resolvedRel != "" {
					targetSet[resolvedRel] = true
				}
			}
		}
		if rel == ".gsd/config.yaml" || rel == ".gsd/workspace-profile.yaml" {
			inspectAll = true
		}
		for _, cand := range []string{rel, resolvedRel} {
			if cand == "" {
				continue
			}
			if strings.HasSuffix(strings.ToLower(cand), ".json") || ((prefix == "" || strings.HasPrefix(cand, prefix)) && !strings.HasSuffix(strings.ToLower(cand), ".md")) {
				inspectEvidenceLinks = true
			}
		}
	}
	if inspectAll {
		return discovered
	}

	selected := make(map[string]bool)
	for _, rel := range discovered {
		if targetSet[rel] {
			selected[rel] = true
			continue
		}
		if inspectEvidenceLinks {
			evLex, evResolved := extractClosureEvidenceRel(root, realRoot, rel)
			if (evLex != "" && targetSet[evLex]) || (evResolved != "" && targetSet[evResolved]) {
				selected[rel] = true
			}
		}
	}
	// Include explicitly targeted closure files inside closureDirRel even if regular check differs.
	for rel := range targetSet {
		if strings.HasSuffix(rel, "-post-merge-closure.md") && (prefix == "" || strings.HasPrefix(rel, prefix)) {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
				selected[rel] = true
			}
		}
	}

	out := make([]string, 0, len(selected))
	for rel := range selected {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

func extractClosureEvidenceRel(root, realRoot, closureRel string) (string, string) {
	resolved, err := ops.ResolveContainedPath(root, closureRel)
	if err != nil {
		return "", ""
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return "", ""
	}
	fm, _, ok := splitClosureFrontmatter(string(raw))
	if !ok {
		return "", ""
	}
	ev, _ := fm["close_evidence"].(string)
	ev = strings.TrimSpace(ev)
	if ev == "" {
		return "", ""
	}
	lexRel := normalizeTargetRel(root, ev)
	resolvedRel := ""
	if evAbs, eerr := ops.ResolveContainedPath(root, ev); eerr == nil {
		if rel, rerr := filepath.Rel(realRoot, evAbs); rerr == nil {
			resolvedRel = strings.TrimPrefix(filepath.ToSlash(rel), "./")
		}
	}
	return lexRel, resolvedRel
}

func splitClosureFrontmatter(raw string) (map[string]any, string, bool) {
	m := docFrontmatterRe.FindStringSubmatch(raw)
	if m == nil {
		return nil, "", false
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(m[1]), &fm); err != nil || fm == nil {
		return nil, "", false
	}
	return fm, m[2], true
}

func resolveOptionalBacklogDir(root string) (string, bool) {
	dir, err := backlogroot.Resolve(root, nil)
	if err != nil {
		return "", false
	}
	return dir, true
}

func validateClosureArtifact(root, relPath, backlogDir string, hasBacklog bool) []detectors.DetectorFinding {
	resolved, err := ops.ResolveContainedPath(root, relPath)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure artifact %q escapes workspace root: %v", relPath, err),
				[]string{relPath},
				"Keep closure artifacts within the configured workspace closure directory.",
			),
		}
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Failed to read closure artifact %q: %v", relPath, err),
				[]string{relPath},
				"Ensure the closure artifact exists and is readable.",
			),
		}
	}

	fm, body, ok := splitClosureFrontmatter(string(raw))
	if !ok {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure artifact %q has missing or malformed YAML frontmatter (DOC-01/frontmatter-invalid)", relPath),
				[]string{relPath},
				"Restore valid YAML frontmatter delimited by --- markers.",
			),
		}
	}

	var findings []detectors.DetectorFinding

	// Check 1: Required frontmatter fields & filename prefix agreement.
	requiredKeys := []string{
		"shipment_id",
		"feature_id",
		"closure_status",
		"compaction_status",
		"merge_commit_sha",
		"close_path",
		"close_evidence",
	}
	values := make(map[string]string, len(requiredKeys))
	for _, k := range requiredKeys {
		s, _ := fm[k].(string)
		s = strings.TrimSpace(s)
		values[k] = s
		if s == "" {
			findings = append(findings, docFinding(
				fmt.Sprintf("Closure artifact %q is missing required frontmatter key %q", relPath, k),
				[]string{relPath},
				fmt.Sprintf("Populate %s in %s frontmatter.", k, relPath),
			))
		}
	}
	if sha := values["merge_commit_sha"]; sha != "" && !docSHARe.MatchString(sha) {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q merge_commit_sha %q is not a 40-char lowercase hex SHA", relPath, sha),
			[]string{relPath},
			"Record the full 40-character lowercase merge commit SHA.",
		))
	}
	if cp := values["close_path"]; cp != "" && cp != "cascade" && cp != "safe_close" {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q close_path %q must be cascade or safe_close (DOC-01/closure-status-invalid)", relPath, cp),
			[]string{relPath},
			"Set close_path in frontmatter to cascade or safe_close.",
		))
	}
	sid := values["shipment_id"]
	fid := values["feature_id"]
	if sid != "" && fid != "" {
		expectedPrefix := sid + "-" + fid + "-"
		if !strings.HasPrefix(filepath.Base(relPath), expectedPrefix) {
			findings = append(findings, docFinding(
				fmt.Sprintf("Closure artifact %q filename does not match frontmatter prefix %q", relPath, expectedPrefix),
				[]string{relPath},
				"Align the closure filename with frontmatter shipment_id and feature_id.",
			))
		}
	}

	// Check 2: Readiness status, compaction_status, and conditions completeness via gates.ClosureArtifactComplete.
	if !gates.ClosureArtifactComplete(fm) {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q fails completeness contract (DOC-01/closure-status-invalid): closure_status=%v compaction_status=%v", relPath, fm["closure_status"], fm["compaction_status"]),
			[]string{relPath},
			"Ensure compaction_status is done/degraded, closure_status is READY or READY_WITH_CONDITIONS, and every condition is satisfied with evidence and valid UTC due_utc.",
		))
	}

	// Check 3: Markdown headings and uniform table column counts outside fenced code blocks.
	findings = append(findings, checkMarkdownStructure(relPath, body)...)

	// Check 4: Repo-relative close_evidence JSON existence + provenance + backlog citations.
	if evRel := values["close_evidence"]; evRel != "" {
		findings = append(findings, checkCloseEvidence(root, relPath, sid, values["merge_commit_sha"], values["close_path"], evRel)...)
	}
	if hasBacklog {
		for _, id := range []string{sid, fid} {
			if id == "" {
				continue
			}
			if !backlogItemExists(backlogDir, id) {
				findings = append(findings, docFinding(
					fmt.Sprintf("Closure artifact %q references backlog ID %q not found in queue/ or archive/", relPath, id),
					[]string{relPath},
					fmt.Sprintf("Verify backlog artifact %s exists in queue/ or archive/.", id),
				))
			}
		}
	}

	return findings
}

func checkMarkdownStructure(relPath, body string) []detectors.DetectorFinding {
	var findings []detectors.DetectorFinding
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	hasHeading := false
	tableCols := 0
	tableMismatchReported := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if m := docFenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			ch := marker[0]
			if !inFence {
				inFence = true
				fenceChar = ch
				fenceLen = len(marker)
				tableCols = 0
				tableMismatchReported = false
				continue
			}
			if ch == fenceChar && len(marker) >= fenceLen && strings.TrimSpace(strings.TrimLeft(trimmed, string(ch))) == "" {
				inFence = false
				fenceChar = 0
				fenceLen = 0
				continue
			}
		}
		if inFence {
			continue
		}
		if docHeadingRe.MatchString(trimmed) {
			hasHeading = true
		}
		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && len(trimmed) >= 2 {
			cols := countMarkdownTableCols(trimmed)
			if tableCols == 0 {
				tableCols = cols
			} else if cols != tableCols && !tableMismatchReported {
				tableMismatchReported = true
				findings = append(findings, docFinding(
					fmt.Sprintf("Closure artifact %q has inconsistent Markdown table column count (%d vs %d)", relPath, cols, tableCols),
					[]string{relPath},
					"Ensure every row in each Markdown table has the same number of columns.",
				))
			}
		} else {
			tableCols = 0
			tableMismatchReported = false
		}
	}

	if !hasHeading {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q contains no Markdown heading outside fenced code blocks", relPath),
			[]string{relPath},
			"Add at least one non-empty Markdown heading to the closure document body.",
		))
	}
	return findings
}

func countMarkdownTableCols(row string) int {
	inner := strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	cols := 1
	escaped := false
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '|' {
			cols++
		}
	}
	return cols
}

func checkCloseEvidence(root, relPath, shipmentID, mergeCommitSHA, closePath, evRel string) []detectors.DetectorFinding {
	evAbs, err := ops.ResolveContainedPath(root, evRel)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure artifact %q close_evidence %q escapes workspace root: %v", relPath, evRel, err),
				[]string{relPath, evRel},
				"Point close_evidence to a contained JSON file inside the workspace.",
			),
		}
	}
	info, err := os.Stat(evAbs)
	if err != nil || !info.Mode().IsRegular() {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Closure artifact %q close_evidence %q does not exist as a regular file", relPath, evRel),
				[]string{relPath, evRel},
				"Commit the referenced close-evidence JSON record alongside the closure artifact.",
			),
		}
	}
	raw, err := os.ReadFile(evAbs)
	if err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Failed to read close_evidence %q for %q: %v", evRel, relPath, err),
				[]string{relPath, evRel},
				"Ensure the referenced close-evidence JSON file is readable.",
			),
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return []detectors.DetectorFinding{
			docFinding(
				fmt.Sprintf("Malformed close_evidence JSON %q for %q: %v", evRel, relPath, err),
				[]string{relPath, evRel},
				"Fix JSON syntax in the close-evidence record.",
			),
		}
	}
	var findings []detectors.DetectorFinding
	evSID, _ := payload["shipment_id"].(string)
	evSID = strings.TrimSpace(evSID)
	if shipmentID != "" && evSID != shipmentID {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q shipment_id %q mismatches close_evidence %q shipment_id %q (DOC-01/evidence-identity-mismatch)", relPath, shipmentID, evRel, evSID),
			[]string{relPath, evRel},
			"Ensure close_evidence JSON shipment_id matches the closure frontmatter shipment_id.",
		))
	}
	evSHA, _ := payload["merge_commit_sha"].(string)
	if strings.TrimSpace(evSHA) == "" {
		evSHA, _ = payload["sha"].(string)
	}
	evSHA = strings.TrimSpace(evSHA)
	if mergeCommitSHA != "" && evSHA != "" && !strings.EqualFold(evSHA, mergeCommitSHA) {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q merge_commit_sha %q mismatches close_evidence %q sha %q (DOC-01/evidence-identity-mismatch)", relPath, mergeCommitSHA, evRel, evSHA),
			[]string{relPath, evRel},
			"Ensure close_evidence JSON merge_commit_sha/sha matches the closure frontmatter merge_commit_sha.",
		))
	}
	evClosePath, _ := payload["close_path"].(string)
	if strings.TrimSpace(evClosePath) == "" {
		evClosePath, _ = payload["selected_close_path"].(string)
	}
	if strings.TrimSpace(evClosePath) == "" {
		switch strings.ToUpper(strings.TrimSpace(fmt.Sprint(payload["classifier_verdict"]))) {
		case "CASCADE":
			evClosePath = "cascade"
		case "SAFE_CLOSE":
			evClosePath = "safe_close"
		}
	}
	evClosePath = strings.TrimSpace(evClosePath)
	if closePath != "" && evClosePath != "" && evClosePath != closePath {
		findings = append(findings, docFinding(
			fmt.Sprintf("Closure artifact %q close_path %q mismatches close_evidence %q close_path %q (DOC-01/evidence-identity-mismatch)", relPath, closePath, evRel, evClosePath),
			[]string{relPath, evRel},
			"Ensure close_evidence JSON close_path/selected_close_path/classifier_verdict matches the closure frontmatter close_path.",
		))
	}
	return findings
}

func backlogItemExists(backlogDir, id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return false
	}
	for _, sub := range []string{"queue", "archive"} {
		resolved, err := ops.ResolveContainedPath(backlogDir, sub+"/"+id+".md")
		if err != nil {
			continue
		}
		if info, err := os.Lstat(resolved); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Entry returns the DetectorEntry for DOC-01.
func Entry() detectors.DetectorEntry {
	return detectors.DetectorEntry{
		DetectorID:  DetectorID,
		Domain:      Domain,
		Version:     Version,
		Description: Description,
		Category:    Category,
		TargetGlobs: append([]string(nil), TargetGlobs...),
		Fn:          Detect,
	}
}

// Register registers DOC-01 in reg, creating a registry when reg is nil.
func Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error) {
	if reg == nil {
		reg = detectors.NewDetectorRegistry()
	}
	if _, ok := reg.Get(DetectorID); !ok {
		if err := reg.Register(Entry()); err != nil {
			return nil, err
		}
	}
	return reg, nil
}
