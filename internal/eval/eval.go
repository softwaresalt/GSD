// Package eval implements the harness evaluation framework: matrix loader, diff reviewer, runner, and summary comparator.
package eval

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"gopkg.in/yaml.v3"
)

var (
	validOperations = map[string]bool{"install": true, "tune": true, "verify": true}
	validArchetypes = map[string]bool{
		"polyglot-monorepo":    true,
		"single-lang-python":   true,
		"single-lang-rust":     true,
		"single-lang-ts":       true,
		"minimal-sparse":       true,
		"already-installed":    true,
		"drifted-installation": true,
	}
	unsubstitutedVarRe = regexp.MustCompile(`\{\{[A-Z][A-Z0-9_]*\}\}`)
)

// MatrixValidationError is returned when matrix YAML fails structural validation.
type MatrixValidationError struct {
	Errors []string
}

func (e *MatrixValidationError) Error() string {
	return "Eval matrix validation failed:\n  - " + strings.Join(e.Errors, "\n  - ")
}

// MatrixEntry is a single test case from the evaluation matrix.
type MatrixEntry struct {
	ID                       string
	Operation                string
	Archetype                string
	Description              string
	FixturePath              string
	ExpectedStatus           string
	ExpectedChecksPassedMin  int
	ExpectedDriftCategories  []string
	ExpectedArtifactsPresent []string
	ExpectedArtifactsAbsent  []string
	Tags                     []string
}

// LoadMatrix loads and validates an evaluation matrix YAML file.
func LoadMatrix(matrixPath string) ([]MatrixEntry, error) {
	raw, err := os.ReadFile(matrixPath)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, &MatrixValidationError{Errors: []string{"Matrix root must be a YAML mapping."}}
	}
	sv, _ := doc["schema_version"].(string)
	if sv == "" {
		return nil, &MatrixValidationError{Errors: []string{"Missing or invalid 'schema_version' string at root."}}
	}
	casesRaw, ok := doc["cases"].([]any)
	if !ok || len(casesRaw) == 0 {
		return nil, &MatrixValidationError{Errors: []string{"'cases' must be a non-empty list."}}
	}

	var errs []string
	seenIDs := make(map[string]bool)
	var entries []MatrixEntry

	for idx, item := range casesRaw {
		prefix := fmt.Sprintf("cases[%d]", idx)
		m, ok := item.(map[string]any)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: must be a mapping.", prefix))
			continue
		}
		caseID, _ := m["id"].(string)
		if strings.TrimSpace(caseID) == "" {
			errs = append(errs, fmt.Sprintf("%s: missing or empty 'id'.", prefix))
		} else if seenIDs[caseID] {
			errs = append(errs, fmt.Sprintf("%s: duplicate case id %q.", prefix, caseID))
		} else {
			seenIDs[caseID] = true
		}

		op, _ := m["operation"].(string)
		if !validOperations[op] {
			errs = append(errs, fmt.Sprintf("%s (%s): invalid operation %q.", prefix, caseID, op))
		}
		arch, _ := m["archetype"].(string)
		if !validArchetypes[arch] {
			errs = append(errs, fmt.Sprintf("%s (%s): invalid archetype %q.", prefix, caseID, arch))
		}
		desc, _ := m["description"].(string)
		if strings.TrimSpace(desc) == "" {
			errs = append(errs, fmt.Sprintf("%s (%s): missing or empty 'description'.", prefix, caseID))
		}
		fixPath, _ := m["fixture_path"].(string)
		if strings.TrimSpace(fixPath) == "" {
			errs = append(errs, fmt.Sprintf("%s (%s): missing or empty 'fixture_path'.", prefix, caseID))
		}
		expStatus := "PASS"
		if s, ok := m["expected_status"].(string); ok && s != "" {
			expStatus = s
		}
		if expStatus != "PASS" && expStatus != "FAIL" {
			errs = append(errs, fmt.Sprintf("%s (%s): 'expected_status' must be 'PASS' or 'FAIL', got %q.", prefix, caseID, expStatus))
		}
		minChecks := 0
		if m["expected_checks_passed_min"] != nil {
			switch v := m["expected_checks_passed_min"].(type) {
			case int:
				minChecks = v
			case float64:
				minChecks = int(v)
			default:
				minChecks = -1
			}
			if minChecks < 0 {
				errs = append(errs, fmt.Sprintf("%s (%s): 'expected_checks_passed_min' must be a non-negative integer.", prefix, caseID))
			}
		}

		readStrList := func(field string) []string {
			rawVal, exists := m[field]
			if !exists || rawVal == nil {
				return nil
			}
			arr, ok := rawVal.([]any)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s (%s): %q must be a list of strings.", prefix, caseID, field))
				return nil
			}
			var out []string
			for _, elem := range arr {
				s, ok := elem.(string)
				if !ok {
					errs = append(errs, fmt.Sprintf("%s (%s): %q must be a list of strings.", prefix, caseID, field))
					return nil
				}
				out = append(out, s)
			}
			return out
		}

		driftCats := readStrList("expected_drift_categories")
		artsPresent := readStrList("expected_artifacts_present")
		artsAbsent := readStrList("expected_artifacts_absent")
		tags := readStrList("tags")

		if len(errs) == 0 {
			entries = append(entries, MatrixEntry{
				ID:                       caseID,
				Operation:                op,
				Archetype:                arch,
				Description:              desc,
				FixturePath:              fixPath,
				ExpectedStatus:           expStatus,
				ExpectedChecksPassedMin:  minChecks,
				ExpectedDriftCategories:  driftCats,
				ExpectedArtifactsPresent: artsPresent,
				ExpectedArtifactsAbsent:  artsAbsent,
				Tags:                     tags,
			})
		}
	}

	if len(errs) > 0 {
		return nil, &MatrixValidationError{Errors: errs}
	}
	return entries, nil
}

// FilterMatrix filters loaded matrix entries by operation, archetype, tags, or case IDs.
func FilterMatrix(entries []MatrixEntry, operation, archetype string, tags, caseIDs []string) []MatrixEntry {
	idSet := make(map[string]bool, len(caseIDs))
	for _, id := range caseIDs {
		idSet[id] = true
	}
	var out []MatrixEntry
	for _, e := range entries {
		if operation != "" && e.Operation != operation {
			continue
		}
		if archetype != "" && e.Archetype != archetype {
			continue
		}
		if len(idSet) > 0 && !idSet[e.ID] {
			continue
		}
		if len(tags) > 0 {
			tagSet := make(map[string]bool, len(e.Tags))
			for _, t := range e.Tags {
				tagSet[t] = true
			}
			matched := false
			for _, t := range tags {
				if tagSet[t] {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// DimensionAssessment is a structured assessment for a single evaluation dimension.
type DimensionAssessment struct {
	Dimension string   `json:"dimension"`
	Score     float64  `json:"score"`
	Passed    bool     `json:"passed"`
	Findings  []string `json:"findings"`
}

// DiffReviewResult is the complete structured assessment comparing before and after workspace snapshots.
type DiffReviewResult struct {
	CaseID         string                `json:"case_id"`
	AddedFiles     []string              `json:"added_files"`
	RemovedFiles   []string              `json:"removed_files"`
	ModifiedFiles  []string              `json:"modified_files"`
	UnchangedFiles []string              `json:"unchanged_files"`
	Dimensions     []DimensionAssessment `json:"dimensions"`
	OverallScore   float64               `json:"overall_score"`
	Passed         bool                  `json:"passed"`
}

// ToMap serializes DiffReviewResult to a map.
func (r DiffReviewResult) ToMap() map[string]any {
	dims := make([]map[string]any, len(r.Dimensions))
	for i, d := range r.Dimensions {
		findings := d.Findings
		if findings == nil {
			findings = []string{}
		}
		dims[i] = map[string]any{
			"dimension": d.Dimension,
			"score":     round4(d.Score),
			"passed":    d.Passed,
			"findings":  findings,
		}
	}
	return map[string]any{
		"case_id":         r.CaseID,
		"added_files":     nonNilSlice(r.AddedFiles),
		"removed_files":   nonNilSlice(r.RemovedFiles),
		"modified_files":  nonNilSlice(r.ModifiedFiles),
		"unchanged_files": nonNilSlice(r.UnchangedFiles),
		"dimensions":      dims,
		"overall_score":   round4(r.OverallScore),
		"passed":          r.Passed,
	}
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func round4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000.0
}

func collectFiles(root string) map[string]string {
	files := make(map[string]string)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return files
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, ".git/") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			files[relSlash] = "<binary>"
		} else {
			files[relSlash] = strings.ReplaceAll(string(raw), "\r\n", "\n")
		}
		return nil
	})
	return files
}

// ReviewSnapshotDiff compares beforeDir and afterDir across the four quality dimensions.
func ReviewSnapshotDiff(beforeDir, afterDir, caseID string, expectedPresent, expectedAbsent []string) DiffReviewResult {
	beforeFiles := collectFiles(beforeDir)
	afterFiles := collectFiles(afterDir)

	var added, removed, modified, unchanged []string
	for k := range afterFiles {
		if _, inBefore := beforeFiles[k]; !inBefore {
			added = append(added, k)
		}
	}
	for k := range beforeFiles {
		if _, inAfter := afterFiles[k]; !inAfter {
			removed = append(removed, k)
		}
	}
	for k, afterVal := range afterFiles {
		if beforeVal, inBefore := beforeFiles[k]; inBefore {
			if beforeVal != afterVal {
				modified = append(modified, k)
			} else {
				unchanged = append(unchanged, k)
			}
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(modified)
	sort.Strings(unchanged)

	d1 := assessFileInventory(afterFiles, expectedPresent, expectedAbsent)
	d2 := assessTemplateSubstitution(afterFiles)
	d3 := assessManifestConsistency(afterDir, afterFiles)
	d4 := assessNonDestructivePreservation(beforeFiles, afterFiles)
	dims := []DimensionAssessment{d1, d2, d3, d4}

	var sum float64
	allPassed := true
	for _, d := range dims {
		sum += d.Score
		if !d.Passed {
			allPassed = false
		}
	}
	overall := 0.0
	if len(dims) > 0 {
		overall = sum / float64(len(dims))
	}
	return DiffReviewResult{
		CaseID:         caseID,
		AddedFiles:     added,
		RemovedFiles:   removed,
		ModifiedFiles:  modified,
		UnchangedFiles: unchanged,
		Dimensions:     dims,
		OverallScore:   overall,
		Passed:         allPassed,
	}
}

func assessFileInventory(afterFiles map[string]string, expectedPresent, expectedAbsent []string) DimensionAssessment {
	var findings []string
	checksTotal := len(expectedPresent) + len(expectedAbsent)
	checksFailed := 0
	for _, rel := range expectedPresent {
		norm := strings.ReplaceAll(rel, "\\", "/")
		if _, ok := afterFiles[norm]; !ok {
			findings = append(findings, fmt.Sprintf("Expected artifact missing: %s", norm))
			checksFailed++
		}
	}
	for _, rel := range expectedAbsent {
		norm := strings.ReplaceAll(rel, "\\", "/")
		if _, ok := afterFiles[norm]; ok {
			findings = append(findings, fmt.Sprintf("Unexpected artifact present: %s", norm))
			checksFailed++
		}
	}
	score := 1.0
	if checksTotal > 0 {
		score = float64(checksTotal-checksFailed) / float64(checksTotal)
		if score < 0 {
			score = 0
		}
	}
	return DimensionAssessment{
		Dimension: "file_inventory",
		Score:     score,
		Passed:    checksFailed == 0,
		Findings:  findings,
	}
}

func assessTemplateSubstitution(afterFiles map[string]string) DimensionAssessment {
	var findings []string
	scanned := 0
	clean := 0
	var paths []string
	for p := range afterFiles {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, rel := range paths {
		if !strings.HasPrefix(rel, ".github/") && !strings.HasPrefix(rel, ".gsd/") && rel != "AGENTS.md" {
			continue
		}
		scanned++
		matches := unsubstitutedVarRe.FindAllString(afterFiles[rel], -1)
		if len(matches) > 0 {
			uniqSet := make(map[string]bool)
			var uniq []string
			for _, m := range matches {
				if !uniqSet[m] {
					uniqSet[m] = true
					uniq = append(uniq, m)
				}
			}
			sort.Strings(uniq)
			findings = append(findings, fmt.Sprintf("%s: unsubstituted variables %v", rel, uniq))
		} else {
			clean++
		}
	}
	score := 1.0
	if scanned > 0 {
		score = float64(clean) / float64(scanned)
	}
	return DimensionAssessment{
		Dimension: "template_substitution",
		Score:     score,
		Passed:    len(findings) == 0,
		Findings:  findings,
	}
}

func assessManifestConsistency(afterDir string, afterFiles map[string]string) DimensionAssessment {
	var findings []string
	manifestRel := ".gsd/harness-manifest.yaml"
	if _, ok := afterFiles[manifestRel]; !ok {
		return DimensionAssessment{
			Dimension: "manifest_consistency",
			Score:     0.0,
			Passed:    false,
			Findings:  []string{"Missing .gsd/harness-manifest.yaml"},
		}
	}
	raw, err := os.ReadFile(filepath.Join(afterDir, filepath.FromSlash(manifestRel)))
	var data map[string]any
	if err != nil || yaml.Unmarshal(raw, &data) != nil || data == nil {
		return DimensionAssessment{
			Dimension: "manifest_consistency",
			Score:     0.0,
			Passed:    false,
			Findings:  []string{"Failed to parse .gsd/harness-manifest.yaml"},
		}
	}
	arts, ok := data["artifacts"].([]any)
	if !ok {
		return DimensionAssessment{
			Dimension: "manifest_consistency",
			Score:     0.0,
			Passed:    false,
			Findings:  []string{"Manifest 'artifacts' field is not a list"},
		}
	}
	if len(arts) == 0 {
		return DimensionAssessment{
			Dimension: "manifest_consistency",
			Score:     1.0,
			Passed:    true,
		}
	}
	matched := 0
	for _, entry := range arts {
		em, ok := entry.(map[string]any)
		if !ok {
			findings = append(findings, "Non-mapping entry in manifest artifacts")
			continue
		}
		artPath, _ := em["path"].(string)
		norm := strings.ReplaceAll(artPath, "\\", "/")
		if _, ok := afterFiles[norm]; ok {
			matched++
		} else {
			findings = append(findings, fmt.Sprintf("Manifest lists missing artifact: %s", norm))
		}
	}
	score := float64(matched) / float64(len(arts))
	return DimensionAssessment{
		Dimension: "manifest_consistency",
		Score:     score,
		Passed:    len(findings) == 0,
		Findings:  findings,
	}
}

func assessNonDestructivePreservation(beforeFiles, afterFiles map[string]string) DimensionAssessment {
	var findings []string
	var sourcePaths []string
	for p := range beforeFiles {
		if !strings.HasPrefix(p, ".github/") && !strings.HasPrefix(p, ".gsd/") {
			sourcePaths = append(sourcePaths, p)
		}
	}
	sort.Strings(sourcePaths)
	if len(sourcePaths) == 0 {
		return DimensionAssessment{
			Dimension: "non_destructive_preservation",
			Score:     1.0,
			Passed:    true,
		}
	}
	preserved := 0
	for _, rel := range sourcePaths {
		afterVal, ok := afterFiles[rel]
		if !ok {
			findings = append(findings, fmt.Sprintf("Non-harness file deleted: %s", rel))
		} else if afterVal != beforeFiles[rel] {
			findings = append(findings, fmt.Sprintf("Non-harness file modified: %s", rel))
		} else {
			preserved++
		}
	}
	score := float64(preserved) / float64(len(sourcePaths))
	return DimensionAssessment{
		Dimension: "non_destructive_preservation",
		Score:     score,
		Passed:    len(findings) == 0,
		Findings:  findings,
	}
}

// CaseExecutionResult is the result of executing a single evaluation matrix case.
type CaseExecutionResult struct {
	CaseID           string
	Operation        string
	Archetype        string
	Passed           bool
	VerifyStatus     string
	ChecksPassed     int
	ChecksFailed     int
	ChecksTotal      int
	DiffReview       DiffReviewResult
	DurationMs       float64
	FailureReasons   []string
	WorkspaceMutated bool
}

// ToMap serializes CaseExecutionResult to a map.
func (r CaseExecutionResult) ToMap() map[string]any {
	reasons := r.FailureReasons
	if reasons == nil {
		reasons = []string{}
	}
	return map[string]any{
		"case_id":           r.CaseID,
		"operation":         r.Operation,
		"archetype":         r.Archetype,
		"passed":            r.Passed,
		"verify_status":     r.VerifyStatus,
		"checks_passed":     r.ChecksPassed,
		"checks_failed":     r.ChecksFailed,
		"checks_total":      r.ChecksTotal,
		"diff_review":       r.DiffReview.ToMap(),
		"duration_ms":       float64(int(r.DurationMs*100+0.5)) / 100.0,
		"failure_reasons":   reasons,
		"workspace_mutated": r.WorkspaceMutated,
	}
}

func snapshotRecursive(root string) map[string][]byte {
	snap := make(map[string][]byte)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return snap
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		b, err := os.ReadFile(p)
		if err == nil {
			snap[filepath.ToSlash(rel)] = b
		}
		return nil
	})
	return snap
}

func copyDirRecursive(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}

func mapsByteEqual(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok || string(va) != string(vb) {
			return false
		}
	}
	return true
}

// RunEvalCase executes a single evaluation matrix entry against an isolated copy of its fixture.
func RunEvalCase(entry MatrixEntry, repoRoot, gsdHome string) (CaseExecutionResult, error) {
	home := gsdHome
	if home == "" {
		home = repoRoot
	}
	fixtureSrc := filepath.Join(repoRoot, filepath.FromSlash(entry.FixturePath))
	if info, err := os.Stat(fixtureSrc); err != nil || !info.IsDir() {
		return CaseExecutionResult{}, fmt.Errorf("fixture directory not found for case %q: %s", entry.ID, fixtureSrc)
	}
	sourceBefore := snapshotRecursive(fixtureSrc)

	t0 := time.Now()
	tmpRoot, err := os.MkdirTemp("", "gsd-eval-")
	if err != nil {
		return CaseExecutionResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpRoot) }()

	beforeDir := filepath.Join(tmpRoot, "before")
	workDir := filepath.Join(tmpRoot, "workspace")
	if err := copyDirRecursive(fixtureSrc, beforeDir); err != nil {
		return CaseExecutionResult{}, err
	}
	if err := copyDirRecursive(fixtureSrc, workDir); err != nil {
		return CaseExecutionResult{}, err
	}

	report, err := verifyworkspace.VerifyWorkspace(workDir, home, "")
	if err != nil {
		return CaseExecutionResult{}, err
	}
	diffResult := ReviewSnapshotDiff(
		beforeDir,
		workDir,
		entry.ID,
		entry.ExpectedArtifactsPresent,
		entry.ExpectedArtifactsAbsent,
	)

	elapsedMs := float64(time.Since(t0).Microseconds()) / 1000.0
	sourceAfter := snapshotRecursive(fixtureSrc)
	workspaceMutated := !mapsByteEqual(sourceBefore, sourceAfter)

	var failureReasons []string
	if workspaceMutated {
		failureReasons = append(failureReasons, "Frozen fixture source directory was mutated during evaluation.")
	}
	if report.Status != entry.ExpectedStatus {
		failureReasons = append(failureReasons, fmt.Sprintf("Expected verify status %q, got %q.", entry.ExpectedStatus, report.Status))
	}
	if report.Summary.Passed < entry.ExpectedChecksPassedMin {
		failureReasons = append(failureReasons, fmt.Sprintf("Expected >= %d checks passed, got %d.", entry.ExpectedChecksPassedMin, report.Summary.Passed))
	}
	if !diffResult.Passed {
		for _, dim := range diffResult.Dimensions {
			if !dim.Passed {
				for _, f := range dim.Findings {
					failureReasons = append(failureReasons, fmt.Sprintf("[%s] %s", dim.Dimension, f))
				}
			}
		}
	}

	return CaseExecutionResult{
		CaseID:           entry.ID,
		Operation:        entry.Operation,
		Archetype:        entry.Archetype,
		Passed:           len(failureReasons) == 0,
		VerifyStatus:     report.Status,
		ChecksPassed:     report.Summary.Passed,
		ChecksFailed:     report.Summary.Failed,
		ChecksTotal:      report.Summary.TotalChecks,
		DiffReview:       diffResult,
		DurationMs:       elapsedMs,
		FailureReasons:   failureReasons,
		WorkspaceMutated: workspaceMutated,
	}, nil
}

// RunEvalSuite executes a sequence of evaluation matrix entries and returns their results.
func RunEvalSuite(entries []MatrixEntry, repoRoot, gsdHome string) ([]CaseExecutionResult, error) {
	results := make([]CaseExecutionResult, 0, len(entries))
	for _, entry := range entries {
		res, err := RunEvalCase(entry, repoRoot, gsdHome)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

// DimensionDelta is a per-dimension score comparison for a single case.
type DimensionDelta struct {
	Dimension      string  `json:"dimension"`
	BaselineScore  float64 `json:"baseline_score"`
	CandidateScore float64 `json:"candidate_score"`
	Delta          float64 `json:"delta"`
}

// CaseComparison is a comparison between baseline and candidate for a single eval case.
type CaseComparison struct {
	CaseID          string           `json:"case_id"`
	BaselinePassed  bool             `json:"baseline_passed"`
	CandidatePassed bool             `json:"candidate_passed"`
	BaselineScore   float64          `json:"baseline_score"`
	CandidateScore  float64          `json:"candidate_score"`
	ScoreDelta      float64          `json:"score_delta"`
	StatusChange    string           `json:"status_change"` // "regression", "improvement", "unchanged"
	DimensionDeltas []DimensionDelta `json:"dimension_deltas"`
}

// ComparativeSummary is an aggregate comparative summary across all evaluated cases.
type ComparativeSummary struct {
	TotalCases         int              `json:"total_cases"`
	BaselinePassCount  int              `json:"baseline_pass_count"`
	CandidatePassCount int              `json:"candidate_pass_count"`
	Regressions        []string         `json:"regressions"`
	Improvements       []string         `json:"improvements"`
	Unchanged          []string         `json:"unchanged"`
	CaseComparisons    []CaseComparison `json:"case_comparisons"`
}

// ToMap serializes ComparativeSummary to a map.
func (s ComparativeSummary) ToMap() map[string]any {
	ccs := make([]map[string]any, len(s.CaseComparisons))
	for i, c := range s.CaseComparisons {
		dds := make([]map[string]any, len(c.DimensionDeltas))
		for j, d := range c.DimensionDeltas {
			dds[j] = map[string]any{
				"dimension":       d.Dimension,
				"baseline_score":  round4(d.BaselineScore),
				"candidate_score": round4(d.CandidateScore),
				"delta":           round4(d.Delta),
			}
		}
		ccs[i] = map[string]any{
			"case_id":          c.CaseID,
			"baseline_passed":  c.BaselinePassed,
			"candidate_passed": c.CandidatePassed,
			"baseline_score":   round4(c.BaselineScore),
			"candidate_score":  round4(c.CandidateScore),
			"score_delta":      round4(c.ScoreDelta),
			"status_change":    c.StatusChange,
			"dimension_deltas": dds,
		}
	}
	return map[string]any{
		"total_cases":          s.TotalCases,
		"baseline_pass_count":  s.BaselinePassCount,
		"candidate_pass_count": s.CandidatePassCount,
		"regressions":          nonNilSlice(s.Regressions),
		"improvements":         nonNilSlice(s.Improvements),
		"unchanged":            nonNilSlice(s.Unchanged),
		"case_comparisons":     ccs,
	}
}

// CompareResults compares baseline and candidate evaluation results case-by-case.
func CompareResults(baseline, candidate []CaseExecutionResult) ComparativeSummary {
	baseByID := make(map[string]CaseExecutionResult, len(baseline))
	for _, r := range baseline {
		baseByID[r.CaseID] = r
	}
	candByID := make(map[string]CaseExecutionResult, len(candidate))
	for _, r := range candidate {
		candByID[r.CaseID] = r
	}
	var commonIDs []string
	for id := range baseByID {
		if _, ok := candByID[id]; ok {
			commonIDs = append(commonIDs, id)
		}
	}
	sort.Strings(commonIDs)

	var regressions, improvements, unchanged []string
	var comparisons []CaseComparison
	basePassCount := 0
	candPassCount := 0

	for _, caseID := range commonIDs {
		b := baseByID[caseID]
		c := candByID[caseID]
		if b.Passed {
			basePassCount++
		}
		if c.Passed {
			candPassCount++
		}

		bScore := b.DiffReview.OverallScore
		cScore := c.DiffReview.OverallScore
		delta := cScore - bScore

		bDims := make(map[string]float64)
		for _, d := range b.DiffReview.Dimensions {
			bDims[d.Dimension] = d.Score
		}
		cDims := make(map[string]float64)
		for _, d := range c.DiffReview.Dimensions {
			cDims[d.Dimension] = d.Score
		}
		dimNamesSet := make(map[string]bool)
		for k := range bDims {
			dimNamesSet[k] = true
		}
		for k := range cDims {
			dimNamesSet[k] = true
		}
		var dimNames []string
		for k := range dimNamesSet {
			dimNames = append(dimNames, k)
		}
		sort.Strings(dimNames)

		var dimDeltas []DimensionDelta
		for _, dn := range dimNames {
			bs := bDims[dn]
			cs := cDims[dn]
			dimDeltas = append(dimDeltas, DimensionDelta{
				Dimension:      dn,
				BaselineScore:  bs,
				CandidateScore: cs,
				Delta:          cs - bs,
			})
		}

		statusChange := "unchanged"
		if (b.Passed && !c.Passed) || delta < -1e-6 {
			statusChange = "regression"
			regressions = append(regressions, caseID)
		} else if (!b.Passed && c.Passed) || delta > 1e-6 {
			statusChange = "improvement"
			improvements = append(improvements, caseID)
		} else {
			unchanged = append(unchanged, caseID)
		}

		comparisons = append(comparisons, CaseComparison{
			CaseID:          caseID,
			BaselinePassed:  b.Passed,
			CandidatePassed: c.Passed,
			BaselineScore:   bScore,
			CandidateScore:  cScore,
			ScoreDelta:      delta,
			StatusChange:    statusChange,
			DimensionDeltas: dimDeltas,
		})
	}

	return ComparativeSummary{
		TotalCases:         len(commonIDs),
		BaselinePassCount:  basePassCount,
		CandidatePassCount: candPassCount,
		Regressions:        regressions,
		Improvements:       improvements,
		Unchanged:          unchanged,
		CaseComparisons:    comparisons,
	}
}

// RenderSummaryMarkdown renders a single-run evaluation suite report in Markdown.
func RenderSummaryMarkdown(results []CaseExecutionResult, comparison *ComparativeSummary) string {
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	total := len(results)
	lines := []string{
		"# Evaluation Suite Summary",
		"",
		fmt.Sprintf("- **Total Cases**: %d", total),
		fmt.Sprintf("- **Passed**: %d", passed),
		fmt.Sprintf("- **Failed**: %d", total-passed),
		"",
		"| Case ID | Operation | Archetype | Verify | Diff Score | Result |",
		"| --- | --- | --- | --- | --- | --- |",
	}
	for _, r := range results {
		statusLabel := "PASS"
		if !r.Passed {
			statusLabel = "FAIL"
		}
		lines = append(lines, fmt.Sprintf(
			"| `%s` | %s | %s | %s (%d/%d) | %.2f | **%s** |",
			r.CaseID, r.Operation, r.Archetype, r.VerifyStatus, r.ChecksPassed, r.ChecksTotal, r.DiffReview.OverallScore, statusLabel,
		))
	}

	if comparison != nil {
		lines = append(lines,
			"",
			"## Comparative Delta vs Baseline",
			"",
			fmt.Sprintf("- **Regressions**: %d", len(comparison.Regressions)),
			fmt.Sprintf("- **Improvements**: %d", len(comparison.Improvements)),
			fmt.Sprintf("- **Unchanged**: %d", len(comparison.Unchanged)),
		)
	}
	return strings.Join(lines, "\n") + "\n"
}
