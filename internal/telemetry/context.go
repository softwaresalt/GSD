package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"gopkg.in/yaml.v3"
)

var frontmatterBlockRe = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---`)

func runGitQuick(workspace string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fullArgs := append([]string{"-C", workspace}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(stdout.String())
}

// CollectGitDiffStats collects lines added, lines removed, and files changed since baseRef (or HEAD).
func CollectGitDiffStats(workspace, baseRef string) (int, int, int) {
	ref := baseRef
	if ref == "" {
		ref = "HEAD"
	}
	out := runGitQuick(workspace, "diff", "--numstat", ref)
	if out == "" {
		return 0, 0, 0
	}
	addedTotal := 0
	removedTotal := 0
	filesCount := 0
	for _, line := range strings.Split(out, "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		filesCount++
		if a, err := strconv.Atoi(parts[0]); err == nil {
			addedTotal += a
		}
		if r, err := strconv.Atoi(parts[1]); err == nil {
			removedTotal += r
		}
	}
	return addedTotal, removedTotal, filesCount
}

// ResolveBacklogPath locates a backlogit markdown artifact in queue/ or archive/.
func ResolveBacklogPath(workspace, itemID string) string {
	if itemID == "" {
		return ""
	}
	var roots []string
	if r, err := backlogroot.Resolve(workspace, nil); err == nil && r != "" {
		roots = append(roots, r)
	}
	for _, name := range backlogroot.CandidateNames {
		cand := filepath.Join(workspace, name)
		found := false
		for _, existing := range roots {
			if existing == cand {
				found = true
				break
			}
		}
		if !found {
			roots = append(roots, cand)
		}
	}
	for _, rootDir := range roots {
		for _, sub := range []string{"queue", "archive"} {
			cand := filepath.Join(rootDir, sub, itemID+".md")
			if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() {
				return cand
			}
		}
	}
	return ""
}

// ExtractBacklogSizing extracts sizing metadata from a backlogit item file if present.
func ExtractBacklogSizing(workspace, itemID string) (BacklogSizingSnapshot, map[string]any) {
	path := ResolveBacklogPath(workspace, itemID)
	if path == "" {
		return BacklogSizingSnapshot{}, map[string]any{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return BacklogSizingSnapshot{}, map[string]any{}
	}
	m := frontmatterBlockRe.FindSubmatch(raw)
	if m == nil {
		return BacklogSizingSnapshot{}, map[string]any{}
	}
	var fm map[string]any
	if err := yaml.Unmarshal(m[1], &fm); err != nil || fm == nil {
		return BacklogSizingSnapshot{}, map[string]any{}
	}

	custom, _ := fm["custom_fields"].(map[string]any)
	rawSize := fm["size"]
	if rawSize == nil && custom != nil {
		rawSize = custom["size"]
		if rawSize == nil {
			rawSize = custom["estimated_size"]
		}
	}
	var estSize string
	if s, ok := rawSize.(string); ok {
		upper := strings.ToUpper(strings.TrimSpace(s))
		if ValidTShirtSizes[upper] {
			estSize = upper
		}
	}

	rawPoints := fm["points"]
	if rawPoints == nil && custom != nil {
		rawPoints = custom["points"]
		if rawPoints == nil {
			rawPoints = custom["estimated_points"]
		}
	}
	estPoints := optFloat64(rawPoints)
	if estPoints != nil && *estPoints < 0 {
		estPoints = nil
	}

	prio := optInt(fm["priority"])
	if prio != nil && *prio < 0 {
		prio = nil
	}

	var deps []string
	if rawDeps, ok := fm["dependencies"].([]any); ok {
		for _, d := range rawDeps {
			if s, ok := d.(string); ok {
				deps = append(deps, s)
			}
		}
	}

	var children []string
	if rawCh, ok := fm["children"].([]any); ok {
		for _, c := range rawCh {
			if s, ok := c.(string); ok {
				children = append(children, s)
			}
		}
	} else if custom != nil {
		if rawItems, ok := custom["items"].([]any); ok {
			for _, c := range rawItems {
				if s, ok := c.(string); ok {
					children = append(children, s)
				}
			}
		}
	}

	var labels []string
	if rawLabels, ok := fm["labels"].([]any); ok {
		for _, l := range rawLabels {
			if s, ok := l.(string); ok {
				labels = append(labels, s)
			}
		}
	}

	snap := BacklogSizingSnapshot{
		EstimatedSize:   estSize,
		EstimatedPoints: estPoints,
		Priority:        prio,
		ChildItemCount:  len(children),
		DependencyCount: len(deps),
		Labels:          labels,
	}
	_ = snap.Validate()
	return snap, fm
}

// CapturePreExecutionContext captures a PreExecutionContext snapshot at the start of a task or stage.
func CapturePreExecutionContext(workspace, itemID, activeSubagent, entryStage string) (PreExecutionContext, error) {
	ws, _ := filepath.Abs(workspace)
	if activeSubagent == "" {
		activeSubagent = "direct"
	}
	if entryStage == "" {
		entryStage = "build"
	}
	branch := runGitQuick(ws, "rev-parse", "--abbrev-ref", "HEAD")
	headSHA := runGitQuick(ws, "rev-parse", "HEAD")
	statusOut := runGitQuick(ws, "status", "--porcelain")
	dirtyCount := 0
	if statusOut != "" {
		for _, l := range strings.Split(statusOut, "\n") {
			if strings.TrimSpace(l) != "" {
				dirtyCount++
			}
		}
	}
	artPath := ResolveBacklogPath(ws, itemID)
	var relArt string
	if artPath != "" {
		if rel, err := filepath.Rel(ws, artPath); err == nil {
			relArt = filepath.ToSlash(rel)
		} else {
			relArt = filepath.ToSlash(artPath)
		}
	}
	sizing, _ := ExtractBacklogSizing(ws, itemID)
	pec := PreExecutionContext{
		CapturedAt:          UTCNowISO(),
		WorkspaceRoot:       ws,
		GitBranch:           branch,
		GitHeadSHA:          headSHA,
		DirtyFilesAtStart:   dirtyCount,
		ActiveSubagent:      activeSubagent,
		EntryStage:          entryStage,
		BacklogArtifactPath: relArt,
		BacklogSizing:       sizing,
	}
	if err := pec.Validate(); err != nil {
		return PreExecutionContext{}, err
	}
	return pec, nil
}

// SaveContextToFile persists a PreExecutionContext to a JSON file for cross-CLI-step handoff.
func SaveContextToFile(ctx PreExecutionContext, targetPath string) (string, error) {
	abs, _ := filepath.Abs(targetPath)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(ctx.ToMap(), "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, b, 0o644); err != nil {
		return "", err
	}
	return abs, nil
}

// LoadContextFromFile loads a PreExecutionContext from a JSON file.
func LoadContextFromFile(sourcePath string) (PreExecutionContext, error) {
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return PreExecutionContext{}, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return PreExecutionContext{}, err
	}
	return PreExecutionContextFromMap(data)
}

// CompleteEpochOptions holds parameters for CompleteEpochFromContext.
type CompleteEpochOptions struct {
	PreContext           PreExecutionContext
	TaskID               string
	TaskType             string
	TerminalDisposition  string
	EndedAt              string
	Title                string
	ParentID             string
	ShipmentID           string
	ArtifactStatusBefore string
	ArtifactStatusAfter  string
	FirstPassSuccess     bool
	StageTimings         []StageTiming
	ModelAttributions    []ModelAttribution
	TokenUsage           *TokenUsage
	ToolCalls            *ToolCallCounters
	GateChecks           []GateCheckTrace
	ReviewStats          *ReviewRoundStats
	PRNumber             *int
	Tags                 []string
	Notes                string
}

// CompleteEpochFromContext builds a completed TaskTelemetryEpoch from a captured PreExecutionContext.
func CompleteEpochFromContext(opts CompleteEpochOptions) (TaskTelemetryEpoch, error) {
	ws := opts.PreContext.WorkspaceRoot
	endISO := opts.EndedAt
	if endISO == "" {
		endISO = UTCNowISO()
	}
	startDt, err1 := time.Parse(time.RFC3339Nano, strings.Replace(opts.PreContext.CapturedAt, "Z", "+00:00", 1))
	endDt, err2 := time.Parse(time.RFC3339Nano, strings.Replace(endISO, "Z", "+00:00", 1))
	durationMs := 0.0
	if err1 == nil && err2 == nil {
		diff := float64(endDt.Sub(startDt).Microseconds()) / 1000.0
		if diff > 0 {
			durationMs = math.Round(diff*100) / 100
		}
	}

	endSHA := runGitQuick(ws, "rev-parse", "HEAD")
	added, removed, changed := CollectGitDiffStats(ws, opts.PreContext.GitHeadSHA)
	sizingAfter, fm := ExtractBacklogSizing(ws, opts.TaskID)

	resolvedTitle := opts.Title
	if resolvedTitle == "" {
		if t, ok := fm["title"].(string); ok {
			resolvedTitle = t
		}
	}
	resolvedParent := opts.ParentID
	if resolvedParent == "" {
		if p, ok := fm["parent_id"].(string); ok {
			resolvedParent = p
		}
	}
	resolvedStatusAfter := opts.ArtifactStatusAfter
	if resolvedStatusAfter == "" {
		if st, ok := fm["status"].(string); ok && ValidArtifactStatuses[st] {
			resolvedStatusAfter = st
		} else {
			resolvedStatusAfter = "unknown"
		}
	}
	resolvedStatusBefore := opts.ArtifactStatusBefore
	if resolvedStatusBefore == "" {
		resolvedStatusBefore = "unknown"
	}

	tu := DefaultTokenUsage()
	if opts.TokenUsage != nil {
		tu = *opts.TokenUsage
	}
	var tc ToolCallCounters
	if opts.ToolCalls != nil {
		tc = *opts.ToolCalls
	}
	var rs ReviewRoundStats
	if opts.ReviewStats != nil {
		rs = *opts.ReviewStats
	}
	sizing := sizingAfter
	if sizing.EstimatedSize == "" && len(sizing.Labels) == 0 {
		sizing = opts.PreContext.BacklogSizing
	}
	pecCopy := opts.PreContext

	epoch := TaskTelemetryEpoch{
		TaskID:               opts.TaskID,
		TaskType:             opts.TaskType,
		ParentID:             resolvedParent,
		ShipmentID:           opts.ShipmentID,
		Title:                resolvedTitle,
		Subagent:             opts.PreContext.ActiveSubagent,
		PrimaryStage:         opts.PreContext.EntryStage,
		StartedAt:            opts.PreContext.CapturedAt,
		EndedAt:              endISO,
		DurationMs:           durationMs,
		TerminalDisposition:  opts.TerminalDisposition,
		ArtifactStatusBefore: resolvedStatusBefore,
		ArtifactStatusAfter:  resolvedStatusAfter,
		FirstPassSuccess:     opts.FirstPassSuccess,
		DiffLinesAdded:       added,
		DiffLinesRemoved:     removed,
		FilesChangedCount:    changed,
		GitEndSHA:            endSHA,
		PRNumber:             opts.PRNumber,
		StageTimings:         opts.StageTimings,
		ModelAttributions:    opts.ModelAttributions,
		TokenUsage:           tu,
		ToolCalls:            tc,
		GateChecks:           opts.GateChecks,
		ReviewStats:          rs,
		PreExecutionContext:  &pecCopy,
		BacklogSizing:        sizing,
		Tags:                 opts.Tags,
		Notes:                opts.Notes,
	}
	if err := epoch.Validate(); err != nil {
		return TaskTelemetryEpoch{}, err
	}
	return epoch, nil
}
