package gates

import (
	"encoding/json"
	"fmt"
	"strings"
)

// TShirtSize represents a task complexity size bucket.
type TShirtSize string

const (
	SizeXS TShirtSize = "XS"
	SizeS  TShirtSize = "S"
	SizeM  TShirtSize = "M"
	SizeL  TShirtSize = "L"
	SizeXL TShirtSize = "XL"
)

// SizeOrder lists T-shirt sizes in ascending rank order.
var SizeOrder = []TShirtSize{SizeXS, SizeS, SizeM, SizeL, SizeXL}

// SizeRank maps each TShirtSize to its numeric rank (0..4).
var SizeRank = map[TShirtSize]int{
	SizeXS: 0,
	SizeS:  1,
	SizeM:  2,
	SizeL:  3,
	SizeXL: 4,
}

// SizeThresholdSpec defines upper bounds for a T-shirt size bucket.
type SizeThresholdSpec struct {
	MaxFiles        int
	MaxChangedLines int
	MaxSubsystems   int
	MaxDependencies int
}

// SizeThresholds maps XS..L to their threshold specs.
var SizeThresholds = map[TShirtSize]SizeThresholdSpec{
	SizeXS: {MaxFiles: 1, MaxChangedLines: 50, MaxSubsystems: 1, MaxDependencies: 0},
	SizeS:  {MaxFiles: 3, MaxChangedLines: 150, MaxSubsystems: 1, MaxDependencies: 1},
	SizeM:  {MaxFiles: 7, MaxChangedLines: 400, MaxSubsystems: 2, MaxDependencies: 3},
	SizeL:  {MaxFiles: 15, MaxChangedLines: 800, MaxSubsystems: 3, MaxDependencies: 5},
}

// SizeEstimate is the structured T-shirt size classification for a task or change set.
type SizeEstimate struct {
	Size                 TShirtSize `json:"size"`
	FilesCount           int        `json:"files_count"`
	EstimatedLines       int        `json:"estimated_lines"`
	SubsystemsCount      int        `json:"subsystems_count"`
	DependenciesCount    int        `json:"dependencies_count"`
	ExceededMaxAllowed   bool       `json:"exceeded_max_allowed"`
	MaxAllowedSize       string     `json:"max_allowed_size"`
	SplitRequired        bool       `json:"split_required"`
	Reasons              []string   `json:"reasons"`
	SplitRecommendations []string   `json:"split_recommendations"`
}

// MechanicalBatchThresholds defines expanded file/line bounds for homogeneous mechanical batches
// (complexity trivial or low) so single-pattern multi-file updates stay in 1-2 cohesive tasks.
var MechanicalBatchThresholds = map[TShirtSize]SizeThresholdSpec{
	SizeXS: {MaxFiles: 2, MaxChangedLines: 100, MaxSubsystems: 1, MaxDependencies: 0},
	SizeS:  {MaxFiles: 10, MaxChangedLines: 500, MaxSubsystems: 2, MaxDependencies: 2},
	SizeM:  {MaxFiles: 25, MaxChangedLines: 1200, MaxSubsystems: 2, MaxDependencies: 3},
	SizeL:  {MaxFiles: 25, MaxChangedLines: 1500, MaxSubsystems: 3, MaxDependencies: 5},
}

// EstimateTaskSize computes deterministic T-shirt size (XS/S/M/L/XL) for a task or diff.
func EstimateTaskSize(filesCount, estimatedLines, subsystemsCount, dependenciesCount int, maxAllowedSize string) (SizeEstimate, error) {
	return EstimateTaskSizeWithHomogeneity(filesCount, estimatedLines, subsystemsCount, dependenciesCount, maxAllowedSize, "", "")
}

// EstimateTaskSizeWithHomogeneity computes deterministic T-shirt size, honoring the homogeneous
// mechanical batch allowance (up to 25 same-domain files) when batchHomogeneity is "mechanical"
// and complexity is "", "trivial", or "low".
func EstimateTaskSizeWithHomogeneity(filesCount, estimatedLines, subsystemsCount, dependenciesCount int, maxAllowedSize, complexity, batchHomogeneity string) (SizeEstimate, error) {
	if filesCount < 0 || estimatedLines < 0 || subsystemsCount < 0 || dependenciesCount < 0 {
		return SizeEstimate{}, fmt.Errorf("task sizing inputs must be non-negative integers")
	}
	normMax := strings.ToUpper(strings.TrimSpace(maxAllowedSize))
	if normMax == "" {
		normMax = "L"
	}
	maxRank, ok := SizeRank[TShirtSize(normMax)]
	if !ok {
		return SizeEstimate{}, fmt.Errorf("invalid max_allowed_size %q; must be one of %v", maxAllowedSize, SizeOrder)
	}

	normHomogeneity := strings.ToLower(strings.TrimSpace(batchHomogeneity))
	if normHomogeneity != "" && normHomogeneity != "none" && normHomogeneity != "standard" && normHomogeneity != "mechanical" {
		return SizeEstimate{}, fmt.Errorf("invalid batch_homogeneity %q; expected none, standard, or mechanical", batchHomogeneity)
	}
	normComp := strings.ToLower(strings.TrimSpace(complexity))
	if normComp != "" && normComp != "trivial" && normComp != "low" && normComp != "medium" && normComp != "high" {
		return SizeEstimate{}, fmt.Errorf("invalid complexity %q; expected trivial, low, medium, or high", complexity)
	}

	thresholds := SizeThresholds
	isMechanicalLow := normHomogeneity == "mechanical" && (normComp == "trivial" || normComp == "low")
	if isMechanicalLow {
		thresholds = MechanicalBatchThresholds
	}

	computedSize := SizeXL
	for _, candidate := range []TShirtSize{SizeXS, SizeS, SizeM, SizeL} {
		bounds := thresholds[candidate]
		if filesCount <= bounds.MaxFiles &&
			estimatedLines <= bounds.MaxChangedLines &&
			subsystemsCount <= bounds.MaxSubsystems &&
			dependenciesCount <= bounds.MaxDependencies {
			computedSize = candidate
			break
		}
	}

	var reasons []string
	var splitRecs []string
	reasons = append(reasons, fmt.Sprintf(
		"Metrics: files=%d, lines=%d, subsystems=%d, dependencies=%d (homogeneity=%s, complexity=%s) -> classified as %s.",
		filesCount, estimatedLines, subsystemsCount, dependenciesCount, normHomogeneity, normComp, computedSize,
	))

	exceeded := SizeRank[computedSize] > maxRank
	splitRequired := computedSize == SizeXL || exceeded

	if splitRequired {
		lBounds := thresholds[SizeL]
		if filesCount > lBounds.MaxFiles {
			splitRecs = append(splitRecs, fmt.Sprintf("File count (%d) exceeds ceiling (%d): split into per-module or per-directory subtasks.", filesCount, lBounds.MaxFiles))
		}
		if estimatedLines > lBounds.MaxChangedLines {
			splitRecs = append(splitRecs, fmt.Sprintf("Changed lines (%d) exceeds ceiling (%d): separate scaffolding/interfaces from implementation and tests.", estimatedLines, lBounds.MaxChangedLines))
		}
		if subsystemsCount > lBounds.MaxSubsystems {
			splitRecs = append(splitRecs, fmt.Sprintf("Subsystems touched (%d) exceeds ceiling (%d): isolate each subsystem boundary into its own task.", subsystemsCount, lBounds.MaxSubsystems))
		}
		if dependenciesCount > lBounds.MaxDependencies {
			splitRecs = append(splitRecs, fmt.Sprintf("Dependency fan-in (%d) exceeds ceiling (%d): introduce an intermediate milestone task to reduce fan-in.", dependenciesCount, lBounds.MaxDependencies))
		}
		if len(splitRecs) == 0 {
			splitRecs = append(splitRecs, fmt.Sprintf("Task size %s exceeds max allowed size %s: decompose into smaller sequential subtasks.", computedSize, normMax))
		}
	}

	return SizeEstimate{
		Size:                 computedSize,
		FilesCount:           filesCount,
		EstimatedLines:       estimatedLines,
		SubsystemsCount:      subsystemsCount,
		DependenciesCount:    dependenciesCount,
		ExceededMaxAllowed:   exceeded,
		MaxAllowedSize:       normMax,
		SplitRequired:        splitRequired,
		Reasons:              reasons,
		SplitRecommendations: splitRecs,
	}, nil
}

// FormatSizeReport formats a SizeEstimate as Markdown.
func FormatSizeReport(estimate SizeEstimate) string {
	gateStatus := "PASS"
	if estimate.SplitRequired {
		gateStatus = "FAIL (SPLIT REQUIRED)"
	}
	lines := []string{
		"# Task T-Shirt Size Gate",
		"",
		fmt.Sprintf("- **Estimated Size**: `%s`", estimate.Size),
		fmt.Sprintf("- **Max Allowed Size**: `%s`", estimate.MaxAllowedSize),
		fmt.Sprintf("- **Gate Status**: `%s`", gateStatus),
		fmt.Sprintf("- **Metrics**: %d file(s), %d line(s), %d subsystem(s), %d dependency(ies)", estimate.FilesCount, estimate.EstimatedLines, estimate.SubsystemsCount, estimate.DependenciesCount),
	}
	if len(estimate.SplitRecommendations) > 0 {
		lines = append(lines, "", "## Decomposition Recommendations")
		for _, rec := range estimate.SplitRecommendations {
			lines = append(lines, fmt.Sprintf("- %s", rec))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatSizeReportJSON formats a SizeEstimate as JSON.
func FormatSizeReportJSON(estimate SizeEstimate) string {
	status := "PASS"
	if estimate.SplitRequired {
		status = "FAIL"
	}
	reasons := estimate.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	recs := estimate.SplitRecommendations
	if recs == nil {
		recs = []string{}
	}
	payload := map[string]any{
		"status":                status,
		"size":                  string(estimate.Size),
		"max_allowed_size":      estimate.MaxAllowedSize,
		"exceeded_max_allowed":  estimate.ExceededMaxAllowed,
		"split_required":        estimate.SplitRequired,
		"files_count":           estimate.FilesCount,
		"estimated_lines":       estimate.EstimatedLines,
		"subsystems_count":      estimate.SubsystemsCount,
		"dependencies_count":    estimate.DependenciesCount,
		"reasons":               reasons,
		"split_recommendations": recs,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}
