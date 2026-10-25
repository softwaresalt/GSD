// Package detectors implements the drift detector contract, registry, applicability gate, assembler, and report renderer.
package detectors

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/jsonschema"
)

// SchemaVersion is the drift detector output schema version.
const SchemaVersion = "1.0.0"

var (
	detectorIDRe  = regexp.MustCompile(`^[A-Z]{2,5}-[0-9]{2,3}$`)
	semverRe      = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	validCategory = map[string]bool{
		"dependency":       true,
		"toolchain":        true,
		"ci":               true,
		"structure":        true,
		"convention":       true,
		"agent_surface":    true,
		"config":           true,
		"schema":           true,
		"template":         true,
		"artifact_hygiene": true,
		"state_integrity":  true,
		"runtime_behavior": true,
		"test_coverage":    true,
		"security":         true,
	}
	validSeverity = map[string]bool{
		"critical": true,
		"high":     true,
		"medium":   true,
		"low":      true,
	}
	validBlastRadius = map[string]bool{
		"high":   true,
		"medium": true,
		"low":    true,
	}
	validOutcomeStatus = map[string]bool{
		"ran":            true,
		"not_applicable": true,
		"skipped":        true,
		"error":          true,
	}
	severityRank = map[string]int{
		"critical": 0,
		"high":     1,
		"medium":   2,
		"low":      3,
	}
)

// DetectorContext provides immutable input context passed to every detector.
type DetectorContext struct {
	WorkspaceRoot       string
	Profile             map[string]any
	Manifest            map[string]any
	TargetFiles         []string
	DetectorMetadata    map[string]any
	GSDHome             string
	PreviousResultsPath string
}

// NewDetectorContext constructs a DetectorContext with defaults.
func NewDetectorContext(workspaceRoot string) DetectorContext {
	return DetectorContext{
		WorkspaceRoot:    workspaceRoot,
		Profile:          map[string]any{},
		Manifest:         map[string]any{},
		DetectorMetadata: map[string]any{},
	}
}

// DetectorFinding is a single structured drift finding emitted by a detector.
type DetectorFinding struct {
	DetectorID        string
	Category          string
	Severity          string
	Summary           string
	AffectedArtifacts []string
	Recommendation    string
	RemediationType   string // "auto" or "manual"
	Confidence        float64
	BlastRadius       string
	LineNumber        *int
	RawDetail         string
}

// Validate checks DetectorFinding invariants.
func (f DetectorFinding) Validate() error {
	if !detectorIDRe.MatchString(f.DetectorID) {
		return fmt.Errorf("invalid detector_id %q: must match ^[A-Z]{2,5}-[0-9]{2,3}$", f.DetectorID)
	}
	if !validCategory[f.Category] {
		return fmt.Errorf("invalid category %q", f.Category)
	}
	if !validSeverity[f.Severity] {
		return fmt.Errorf("invalid severity %q", f.Severity)
	}
	if f.Confidence < 0.0 || f.Confidence > 1.0 {
		return fmt.Errorf("confidence must be in [0.0, 1.0], got %v", f.Confidence)
	}
	if f.BlastRadius != "" && !validBlastRadius[f.BlastRadius] {
		return fmt.Errorf("invalid blast_radius %q", f.BlastRadius)
	}
	if strings.TrimSpace(f.Summary) == "" {
		return errors.New("summary must not be empty")
	}
	return nil
}

// ToMap serializes DetectorFinding to a schema-compliant map.
func (f DetectorFinding) ToMap() map[string]any {
	rem := f.RemediationType
	if rem == "" {
		rem = "manual"
	}
	arts := f.AffectedArtifacts
	if arts == nil {
		arts = []string{}
	}
	d := map[string]any{
		"detector_id":        f.DetectorID,
		"category":           f.Category,
		"severity":           f.Severity,
		"summary":            f.Summary,
		"affected_artifacts": arts,
		"recommendation":     f.Recommendation,
		"remediation_type":   rem,
		"confidence":         f.Confidence,
	}
	if f.BlastRadius != "" {
		d["blast_radius"] = f.BlastRadius
	}
	if f.LineNumber != nil {
		d["line_number"] = *f.LineNumber
	}
	if f.RawDetail != "" {
		d["raw_detail"] = f.RawDetail
	}
	return d
}

// DetectorOutcome is the execution outcome for a single detector run.
type DetectorOutcome struct {
	DetectorID     string
	DetectorDomain string
	Version        string
	Status         string // "ran", "not_applicable", "skipped", "error"
	Findings       []DetectorFinding
	SkipReason     string
	ErrorMessage   string
	DurationMs     float64
}

// Validate checks DetectorOutcome invariants.
func (o DetectorOutcome) Validate() error {
	if !detectorIDRe.MatchString(o.DetectorID) {
		return fmt.Errorf("invalid detector_id %q: must match ^[A-Z]{2,5}-[0-9]{2,3}$", o.DetectorID)
	}
	if !semverRe.MatchString(o.Version) {
		return fmt.Errorf("invalid version %q: must match semver X.Y.Z", o.Version)
	}
	if !validOutcomeStatus[o.Status] {
		return fmt.Errorf("invalid status %q", o.Status)
	}
	if (o.Status == "not_applicable" || o.Status == "skipped") && strings.TrimSpace(o.SkipReason) == "" {
		return fmt.Errorf("skip_reason is required when status is %q", o.Status)
	}
	if o.Status == "error" && strings.TrimSpace(o.ErrorMessage) == "" {
		return errors.New("error_message is required when status is 'error'")
	}
	if o.DurationMs < 0 {
		return fmt.Errorf("duration_ms must be >= 0, got %v", o.DurationMs)
	}
	return nil
}

// ToMap serializes DetectorOutcome to a schema-compliant map.
func (o DetectorOutcome) ToMap() map[string]any {
	findings := make([]any, len(o.Findings))
	for i, f := range o.Findings {
		findings[i] = f.ToMap()
	}
	r := float64(int(o.DurationMs*100+0.5)) / 100.0
	d := map[string]any{
		"detector_id":     o.DetectorID,
		"detector_domain": o.DetectorDomain,
		"version":         o.Version,
		"status":          o.Status,
		"findings":        findings,
		"duration_ms":     r,
	}
	if o.SkipReason != "" {
		d["skip_reason"] = o.SkipReason
	}
	if o.ErrorMessage != "" {
		d["error_message"] = o.ErrorMessage
	}
	return d
}

// DetectorCallable is a function that inspects workspace context and returns findings.
type DetectorCallable func(ctx DetectorContext) []DetectorFinding

// DetectorEntry holds registration metadata for a single detector.
type DetectorEntry struct {
	DetectorID           string
	Domain               string
	Version              string
	Description          string
	Category             string
	RequiredCapabilities []string
	RequiredPaths        []string
	TargetGlobs          []string
	Fn                   DetectorCallable
}

// Validate checks DetectorEntry invariants.
func (e DetectorEntry) Validate() error {
	if !detectorIDRe.MatchString(e.DetectorID) {
		return fmt.Errorf("invalid detector_id %q: must match ^[A-Z]{2,5}-[0-9]{2,3}$", e.DetectorID)
	}
	if !semverRe.MatchString(e.Version) {
		return fmt.Errorf("invalid version %q: must match semver X.Y.Z", e.Version)
	}
	if strings.TrimSpace(e.Domain) == "" {
		return errors.New("domain must not be empty")
	}
	if strings.TrimSpace(e.Description) == "" {
		return errors.New("description must not be empty")
	}
	return nil
}

// DetectorRegistry is a deterministic registry of drift detectors.
type DetectorRegistry struct {
	entries map[string]DetectorEntry
}

// NewDetectorRegistry creates an empty DetectorRegistry.
func NewDetectorRegistry() *DetectorRegistry {
	return &DetectorRegistry{entries: make(map[string]DetectorEntry)}
}

// Register adds a detector entry, returning an error on duplicate ID or invalid entry.
func (r *DetectorRegistry) Register(entry DetectorEntry) error {
	if err := entry.Validate(); err != nil {
		return err
	}
	if _, exists := r.entries[entry.DetectorID]; exists {
		return fmt.Errorf("detector %q is already registered", entry.DetectorID)
	}
	r.entries[entry.DetectorID] = entry
	return nil
}

// Unregister removes a detector by ID.
func (r *DetectorRegistry) Unregister(detectorID string) bool {
	if _, exists := r.entries[detectorID]; exists {
		delete(r.entries, detectorID)
		return true
	}
	return false
}

// Get retrieves a detector entry by ID.
func (r *DetectorRegistry) Get(detectorID string) (DetectorEntry, bool) {
	e, ok := r.entries[detectorID]
	return e, ok
}

// ListEntries returns all registered entries sorted by detector_id.
func (r *DetectorRegistry) ListEntries(domain, category string) []DetectorEntry {
	var out []DetectorEntry
	for _, e := range r.entries {
		if domain != "" && e.Domain != domain {
			continue
		}
		if category != "" && e.Category != category {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].DetectorID < out[j].DetectorID
	})
	return out
}

// DetectorIDs returns all registered detector IDs in sorted order.
func (r *DetectorRegistry) DetectorIDs() []string {
	ids := make([]string, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Len returns the number of registered detectors.
func (r *DetectorRegistry) Len() int { return len(r.entries) }

// Clear removes all registered detectors.
func (r *DetectorRegistry) Clear() { r.entries = make(map[string]DetectorEntry) }

// ApplicabilityVerdict is the result of evaluating whether a detector should run.
type ApplicabilityVerdict struct {
	Applicable bool
	Reason     string
}

// EvaluateApplicability checks whether entry is applicable to ctx.
func EvaluateApplicability(entry DetectorEntry, ctx DetectorContext) ApplicabilityVerdict {
	root := ctx.WorkspaceRoot
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ApplicabilityVerdict{Applicable: false, Reason: fmt.Sprintf("Workspace root does not exist: %s", root)}
	}
	if len(entry.RequiredCapabilities) > 0 {
		activeSet := extractCapabilities(ctx)
		var missing []string
		for _, capName := range entry.RequiredCapabilities {
			if !activeSet[capName] {
				missing = append(missing, capName)
			}
		}
		if len(missing) > 0 {
			return ApplicabilityVerdict{
				Applicable: false,
				Reason:     fmt.Sprintf("Missing required capability(ies): %s", strings.Join(missing, ", ")),
			}
		}
	}
	if len(entry.RequiredPaths) > 0 {
		var missingPaths []string
		for _, rel := range entry.RequiredPaths {
			target := filepath.Join(root, filepath.FromSlash(rel))
			if _, err := os.Stat(target); err != nil {
				missingPaths = append(missingPaths, rel)
			}
		}
		if len(missingPaths) > 0 {
			return ApplicabilityVerdict{
				Applicable: false,
				Reason:     fmt.Sprintf("Missing required workspace path(s): %s", strings.Join(missingPaths, ", ")),
			}
		}
	}
	if len(entry.TargetGlobs) > 0 && len(ctx.TargetFiles) == 0 {
		hasMatch := false
		for _, pat := range entry.TargetGlobs {
			if globHasMatch(root, pat) {
				hasMatch = true
				break
			}
		}
		if !hasMatch {
			return ApplicabilityVerdict{
				Applicable: false,
				Reason:     fmt.Sprintf("No workspace files match target globs: %s", strings.Join(entry.TargetGlobs, ", ")),
			}
		}
	}
	return ApplicabilityVerdict{Applicable: true, Reason: ""}
}

func extractCapabilities(ctx DetectorContext) map[string]bool {
	caps := make(map[string]bool)
	for _, src := range []map[string]any{ctx.Profile, ctx.Manifest} {
		if src == nil {
			continue
		}
		for _, key := range []string{"capabilities", "capability_packs"} {
			if raw, ok := src[key].([]any); ok {
				for _, item := range raw {
					if s, ok := item.(string); ok {
						caps[s] = true
					} else if m, ok := item.(map[string]any); ok {
						if name, ok := m["name"].(string); ok && name != "" {
							caps[name] = true
						} else if id, ok := m["id"].(string); ok && id != "" {
							caps[id] = true
						}
					}
				}
			}
		}
		if comp, ok := src["composition"].(map[string]any); ok {
			if raw, ok := comp["capability_packs"].([]any); ok {
				for _, item := range raw {
					if s, ok := item.(string); ok {
						caps[s] = true
					}
				}
			}
		}
	}
	return caps
}

func globHasMatch(root, pattern string) bool {
	if !strings.Contains(pattern, "**") {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		return err == nil && len(matches) > 0
	}
	suffix := strings.TrimPrefix(pattern, "**/")
	suffix = strings.TrimPrefix(suffix, "**\\")
	found := false
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if matchGlobPattern(pattern, relSlash) || (suffix != pattern && matchGlobPattern(suffix, filepath.Base(p))) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func matchGlobPattern(pattern, name string) bool {
	matched, err := filepath.Match(pattern, name)
	if err == nil && matched {
		return true
	}
	// Handle patterns like "docs/**/*.md"
	parts := strings.Split(filepath.ToSlash(pattern), "**")
	if len(parts) == 2 {
		prefix := strings.TrimSuffix(parts[0], "/")
		suffix := strings.TrimPrefix(parts[1], "/")
		if prefix != "" && !strings.HasPrefix(name, prefix+"/") && name != prefix {
			return false
		}
		rem := name
		if prefix != "" {
			rem = strings.TrimPrefix(name, prefix+"/")
		}
		if suffix == "" {
			return true
		}
		if m, err := filepath.Match(suffix, filepath.Base(rem)); err == nil && m {
			return true
		}
	}
	return false
}

// AssembleOptions configures optional filters for AssembleSignals.
type AssembleOptions struct {
	Domain     string
	Category   string
	SkipIDs    map[string]bool
	SchemaPath string
}

// AssembleSignals runs registered detectors against ctx and assembles a schema-compliant report map.
func AssembleSignals(reg *DetectorRegistry, ctx DetectorContext, opts AssembleOptions) map[string]any {
	entries := reg.ListEntries(opts.Domain, opts.Category)
	outcomes := make([]DetectorOutcome, 0, len(entries))
	for _, entry := range entries {
		if opts.SkipIDs != nil && opts.SkipIDs[entry.DetectorID] {
			outcomes = append(outcomes, DetectorOutcome{
				DetectorID:     entry.DetectorID,
				DetectorDomain: entry.Domain,
				Version:        entry.Version,
				Status:         "skipped",
				SkipReason:     fmt.Sprintf("Explicitly skipped via skip_ids filter: %s", entry.DetectorID),
				DurationMs:     0.0,
			})
			continue
		}
		verdict := EvaluateApplicability(entry, ctx)
		if !verdict.Applicable {
			outcomes = append(outcomes, DetectorOutcome{
				DetectorID:     entry.DetectorID,
				DetectorDomain: entry.Domain,
				Version:        entry.Version,
				Status:         "not_applicable",
				SkipReason:     verdict.Reason,
				DurationMs:     0.0,
			})
			continue
		}
		outcomes = append(outcomes, executeSingle(entry, ctx))
	}

	var allFindings []DetectorFinding
	for _, o := range outcomes {
		allFindings = append(allFindings, o.Findings...)
	}
	sort.Slice(allFindings, func(i, j int) bool {
		ri := 99
		if r, ok := severityRank[allFindings[i].Severity]; ok {
			ri = r
		}
		rj := 99
		if r, ok := severityRank[allFindings[j].Severity]; ok {
			rj = r
		}
		if ri != rj {
			return ri < rj
		}
		if allFindings[i].DetectorID != allFindings[j].DetectorID {
			return allFindings[i].DetectorID < allFindings[j].DetectorID
		}
		return allFindings[i].Summary < allFindings[j].Summary
	})

	sevCounts := map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0}
	for _, f := range allFindings {
		if _, ok := sevCounts[f.Severity]; ok {
			sevCounts[f.Severity]++
		}
	}
	statusCounts := map[string]int{"ran": 0, "not_applicable": 0, "skipped": 0, "error": 0}
	for _, o := range outcomes {
		if _, ok := statusCounts[o.Status]; ok {
			statusCounts[o.Status]++
		}
	}

	outcomeMaps := make([]any, len(outcomes))
	for i, o := range outcomes {
		outcomeMaps[i] = o.ToMap()
	}
	findingMaps := make([]any, len(allFindings))
	for i, f := range allFindings {
		findingMaps[i] = f.ToMap()
	}

	return map[string]any{
		"schema_version": SchemaVersion,
		"assembled_at":   time.Now().UTC().Format(time.RFC3339),
		"workspace_root": ctx.WorkspaceRoot,
		"summary": map[string]any{
			"total_detectors": len(outcomes),
			"ran":             statusCounts["ran"],
			"not_applicable":  statusCounts["not_applicable"],
			"skipped":         statusCounts["skipped"],
			"errored":         statusCounts["error"],
			"total_findings":  len(allFindings),
			"findings_by_severity": map[string]any{
				"critical": sevCounts["critical"],
				"high":     sevCounts["high"],
				"medium":   sevCounts["medium"],
				"low":      sevCounts["low"],
			},
		},
		"outcomes": outcomeMaps,
		"findings": findingMaps,
	}
}

func executeSingle(entry DetectorEntry, ctx DetectorContext) (outcome DetectorOutcome) {
	t0 := time.Now()
	defer func() {
		if r := recover(); r != nil {
			elapsed := float64(time.Since(t0).Microseconds()) / 1000.0
			outcome = DetectorOutcome{
				DetectorID:     entry.DetectorID,
				DetectorDomain: entry.Domain,
				Version:        entry.Version,
				Status:         "error",
				ErrorMessage:   fmt.Sprintf("panic: %v", r),
				DurationMs:     elapsed,
			}
		}
	}()
	rawFindings := entry.Fn(ctx)
	elapsed := float64(time.Since(t0).Microseconds()) / 1000.0
	for _, f := range rawFindings {
		if f.DetectorID != entry.DetectorID {
			return DetectorOutcome{
				DetectorID:     entry.DetectorID,
				DetectorDomain: entry.Domain,
				Version:        entry.Version,
				Status:         "error",
				ErrorMessage:   fmt.Sprintf("Finding detector_id mismatch: detector %q produced finding with detector_id %q", entry.DetectorID, f.DetectorID),
				DurationMs:     elapsed,
			}
		}
	}
	return DetectorOutcome{
		DetectorID:     entry.DetectorID,
		DetectorDomain: entry.Domain,
		Version:        entry.Version,
		Status:         "ran",
		Findings:       rawFindings,
		DurationMs:     elapsed,
	}
}

// ValidateReportDict validates a detector report map against schemas/drift-detector-output.schema.json.
func ValidateReportDict(report map[string]any, schemaPath string) []string {
	if schemaPath == "" {
		return nil
	}
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		return []string{fmt.Sprintf("Schema file not found: %s", schemaPath)}
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return []string{fmt.Sprintf("Invalid schema JSON: %v", err)}
	}
	vErrs := jsonschema.Validate(schema, report)
	if len(vErrs) == 0 {
		return nil
	}
	out := make([]string, len(vErrs))
	for i, ve := range vErrs {
		p := ve.DotPath()
		if p == "<root>" {
			p = "<root>"
		}
		out[i] = fmt.Sprintf("%s: %s", p, ve.Message)
	}
	return out
}

// RenderJSONReport serializes a detector report map to indented JSON with a trailing newline.
func RenderJSONReport(report map[string]any) (string, error) {
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// RenderMarkdownSummary renders a human-readable Markdown summary from an assembled detector report.
func RenderMarkdownSummary(report map[string]any) string {
	summary, _ := report["summary"].(map[string]any)
	bySev, _ := summary["findings_by_severity"].(map[string]any)
	outcomes, _ := report["outcomes"].([]any)
	findings, _ := report["findings"].([]any)

	asInt := func(m map[string]any, k string) int {
		if m == nil {
			return 0
		}
		switch v := m[k].(type) {
		case int:
			return v
		case float64:
			return int(v)
		default:
			return 0
		}
	}
	asStr := func(m map[string]any, k, def string) string {
		if m == nil {
			return def
		}
		if s, ok := m[k].(string); ok {
			return s
		}
		return def
	}

	lines := []string{
		"# Drift Detector Report",
		"",
		fmt.Sprintf("- **Schema Version**: `%s`", asStr(report, "schema_version", "unknown")),
		fmt.Sprintf("- **Assembled At**: `%s`", asStr(report, "assembled_at", "unknown")),
		fmt.Sprintf("- **Workspace Root**: `%s`", asStr(report, "workspace_root", "unknown")),
		"",
		"## Execution Summary",
		"",
		"| Metric | Count |",
		"| --- | ---: |",
		fmt.Sprintf("| Total Detectors | %d |", asInt(summary, "total_detectors")),
		fmt.Sprintf("| Ran | %d |", asInt(summary, "ran")),
		fmt.Sprintf("| Not Applicable | %d |", asInt(summary, "not_applicable")),
		fmt.Sprintf("| Skipped | %d |", asInt(summary, "skipped")),
		fmt.Sprintf("| Errored | %d |", asInt(summary, "errored")),
		fmt.Sprintf("| **Total Findings** | **%d** |", asInt(summary, "total_findings")),
		fmt.Sprintf("| Critical | %d |", asInt(bySev, "critical")),
		fmt.Sprintf("| High | %d |", asInt(bySev, "high")),
		fmt.Sprintf("| Medium | %d |", asInt(bySev, "medium")),
		fmt.Sprintf("| Low | %d |", asInt(bySev, "low")),
		"",
		"## Detector Outcomes",
		"",
		"| Detector | Domain | Version | Status | Findings | Duration (ms) | Notes |",
		"| --- | --- | --- | --- | ---: | ---: | --- |",
	}

	for _, rawO := range outcomes {
		o, _ := rawO.(map[string]any)
		note := asStr(o, "skip_reason", "")
		if note == "" {
			note = asStr(o, "error_message", "")
		}
		oFindings, _ := o["findings"].([]any)
		var dur float64
		if d, ok := o["duration_ms"].(float64); ok {
			dur = d
		}
		lines = append(lines, fmt.Sprintf(
			"| `%s` | %s | `%s` | `%s` | %d | %.2f | %s |",
			asStr(o, "detector_id", ""),
			asStr(o, "detector_domain", ""),
			asStr(o, "version", ""),
			asStr(o, "status", ""),
			len(oFindings),
			dur,
			note,
		))
	}

	lines = append(lines, "", "## Findings", "")
	if len(findings) == 0 {
		lines = append(lines, "_No drift findings detected._")
	} else {
		lines = append(lines,
			"| Severity | Detector | Category | Summary | Artifacts | Remediation |",
			"| --- | --- | --- | --- | --- | --- |",
		)
		for _, rawF := range findings {
			f, _ := rawF.(map[string]any)
			var arts []string
			if rawArts, ok := f["affected_artifacts"].([]string); ok {
				arts = rawArts
			} else if rawArtsAny, ok := f["affected_artifacts"].([]any); ok {
				for _, a := range rawArtsAny {
					if s, ok := a.(string); ok {
						arts = append(arts, s)
					}
				}
			}
			artStr := "—"
			if len(arts) > 0 {
				var quoted []string
				for _, a := range arts {
					quoted = append(quoted, fmt.Sprintf("`%s`", a))
				}
				artStr = strings.Join(quoted, ", ")
			}
			lines = append(lines, fmt.Sprintf(
				"| **%s** | `%s` | `%s` | %s | %s | `%s` |",
				strings.ToUpper(asStr(f, "severity", "")),
				asStr(f, "detector_id", ""),
				asStr(f, "category", ""),
				asStr(f, "summary", ""),
				artStr,
				asStr(f, "remediation_type", "manual"),
			))
		}
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}
