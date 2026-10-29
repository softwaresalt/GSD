package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

// Pipeline stages and transitions.
var (
	ValidPipelineStages = []string{
		"stage",
		"ship",
		"shipment-reconcile",
		"compact-context",
		"operational-closure",
		"pr-lifecycle",
	}
	validPipelineStageSet = map[string]bool{
		"stage":               true,
		"ship":                true,
		"shipment-reconcile":  true,
		"compact-context":     true,
		"operational-closure": true,
		"pr-lifecycle":        true,
	}
	ShipmentRequiredPredecessorStage = map[string]string{
		"compact-context":     "shipment-reconcile",
		"operational-closure": "compact-context",
		"pr-lifecycle":        "operational-closure",
	}
)

// PipelineTransitionResult is the result of verifying a pipeline stage transition.
type PipelineTransitionResult struct {
	TargetStage         string   `json:"target_stage"`
	CompletedStages     []string `json:"completed_stages"`
	ShipmentMode        bool     `json:"shipment_mode"`
	Passed              bool     `json:"passed"`
	RequiredPredecessor string   `json:"required_predecessor"`
	MissingPredecessors []string `json:"missing_predecessors"`
	Violations          []string `json:"violations"`
}

// VerifyPipelineTransition verifies that transitioning into targetStage respects pipeline topology invariants.
func VerifyPipelineTransition(targetStage string, completedStages []string, shipmentMode bool) (PipelineTransitionResult, error) {
	normTarget := strings.ToLower(strings.TrimSpace(targetStage))
	if !validPipelineStageSet[normTarget] {
		return PipelineTransitionResult{}, fmt.Errorf("invalid target_stage %q; must be one of %v", targetStage, ValidPipelineStages)
	}
	normCompleted := make([]string, len(completedStages))
	completedSet := make(map[string]bool, len(completedStages))
	for i, s := range completedStages {
		ns := strings.ToLower(strings.TrimSpace(s))
		normCompleted[i] = ns
		completedSet[ns] = true
	}

	var violations []string
	var missing []string
	reqPred := ""

	if shipmentMode {
		reqPred = ShipmentRequiredPredecessorStage[normTarget]
		if reqPred != "" {
			chain := []string{"shipment-reconcile", "compact-context", "operational-closure", "pr-lifecycle"}
			targetIdx := -1
			for i, st := range chain {
				if st == normTarget {
					targetIdx = i
					break
				}
			}
			if targetIdx >= 0 {
				for _, prior := range chain[:targetIdx] {
					if !completedSet[prior] {
						missing = append(missing, prior)
					}
				}
			}
			if len(missing) > 0 {
				violations = append(violations, fmt.Sprintf(
					"Stage '%s' cannot execute before completing predecessor stage(s): %s. Canonical shipment sequence is: shipment-reconcile -> compact-context -> operational-closure -> pr-lifecycle.",
					normTarget, strings.Join(missing, " -> "),
				))
			}
		}
	}

	if normTarget == "ship" && completedSet["stage"] {
		for idx, st := range normCompleted {
			if st == "ship" {
				hasStageAfter := false
				for _, after := range normCompleted[idx+1:] {
					if after == "stage" {
						hasStageAfter = true
						break
					}
				}
				if hasStageAfter {
					violations = append(violations, "Out-of-order transition detected: 'stage' executed after 'ship' within the same shipment lifecycle.")
				}
				break
			}
		}
	}

	return PipelineTransitionResult{
		TargetStage:         normTarget,
		CompletedStages:     normCompleted,
		ShipmentMode:        shipmentMode,
		Passed:              len(violations) == 0,
		RequiredPredecessor: reqPred,
		MissingPredecessors: missing,
		Violations:          violations,
	}, nil
}

// FormatTopologyReport formats a PipelineTransitionResult as Markdown.
func FormatTopologyReport(result PipelineTransitionResult) string {
	statusLabel := "FAIL"
	if result.Passed {
		statusLabel = "PASS"
	}
	compStr := "(none)"
	if len(result.CompletedStages) > 0 {
		compStr = strings.Join(result.CompletedStages, ", ")
	}
	reqStr := "(none)"
	if result.RequiredPredecessor != "" {
		reqStr = result.RequiredPredecessor
	}
	lines := []string{
		"# Pipeline Topology Transition Gate",
		"",
		fmt.Sprintf("- **Target Stage**: `%s`", result.TargetStage),
		fmt.Sprintf("- **Shipment Mode**: `%v`", result.ShipmentMode),
		fmt.Sprintf("- **Completed Stages**: `%s`", compStr),
		fmt.Sprintf("- **Required Immediate Predecessor**: `%s`", reqStr),
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
	}
	if len(result.Violations) > 0 {
		lines = append(lines, "", "## Topology Violations")
		for _, v := range result.Violations {
			lines = append(lines, fmt.Sprintf("- %s", v))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatTopologyReportJSON formats a PipelineTransitionResult as JSON.
func FormatTopologyReportJSON(result PipelineTransitionResult) string {
	status := "FAIL"
	if result.Passed {
		status = "PASS"
	}
	payload := map[string]any{
		"status":               status,
		"target_stage":         result.TargetStage,
		"shipment_mode":        result.ShipmentMode,
		"completed_stages":     nonNilStrs(result.CompletedStages),
		"required_predecessor": result.RequiredPredecessor,
		"missing_predecessors": nonNilStrs(result.MissingPredecessors),
		"violations":           nonNilStrs(result.Violations),
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

// DAGNode is a single backlog work item node in a dependency DAG.
type DAGNode struct {
	ItemID       string   `json:"item_id"`
	ArtifactType string   `json:"artifact_type"`
	Status       string   `json:"status"`
	ParentID     string   `json:"parent_id"`
	Dependencies []string `json:"dependencies"`
	Children     []string `json:"children"`
	Title        string   `json:"title"`
}

// DAGValidationResult is the structured result of validating a backlog dependency DAG.
type DAGValidationResult struct {
	Passed           bool       `json:"passed"`
	TotalNodes       int        `json:"total_nodes"`
	TaskNodesCount   int        `json:"task_nodes_count"`
	Cycles           [][]string `json:"cycles"`
	MissingTargets   []string   `json:"missing_targets"`
	SelfDependencies []string   `json:"self_dependencies"`
	OrphanTasks      []string   `json:"orphan_tasks"`
	TopologicalWaves [][]string `json:"topological_waves"`
	Violations       []string   `json:"violations"`
}

// EligibilityResult is the structured result of selecting next eligible (unblocked) tasks.
type EligibilityResult struct {
	EligibleTasks   []string            `json:"eligible_tasks"`
	BlockedTasks    map[string][]string `json:"blocked_tasks"`
	CompletedTasks  []string            `json:"completed_tasks"`
	InProgressTasks []string            `json:"in_progress_tasks"`
}

var terminalCompletedStatuses = map[string]bool{
	"done":      true,
	"shipped":   true,
	"completed": true,
	"harvested": true,
}

var activePendingStatuses = map[string]bool{
	"pending": true,
	"queued":  true,
	"ready":   true,
	"open":    true,
}

// LoadDAGFromDicts constructs a mapping of item_id -> DAGNode from frontmatter dictionaries.
func LoadDAGFromDicts(items []map[string]any) (map[string]DAGNode, error) {
	nodes := make(map[string]DAGNode, len(items))
	for _, raw := range items {
		itemID := strings.TrimSpace(fmt.Sprintf("%v", raw["id"]))
		if raw["id"] == nil || itemID == "" {
			return nil, errors.New("every backlog item dictionary must have a non-empty 'id'")
		}
		if _, dup := nodes[itemID]; dup {
			return nil, fmt.Errorf("duplicate backlog item id: %q", itemID)
		}
		artType := "task"
		if at, ok := raw["artifact_type"].(string); ok && strings.TrimSpace(at) != "" {
			artType = strings.ToLower(strings.TrimSpace(at))
		}
		status := "pending"
		if st, ok := raw["status"].(string); ok && strings.TrimSpace(st) != "" {
			status = strings.ToLower(strings.TrimSpace(st))
		}
		parentID := ""
		if p := raw["parent_id"]; p != nil {
			parentID = strings.TrimSpace(fmt.Sprintf("%v", p))
		}
		var deps []string
		if rawDeps, ok := raw["dependencies"].([]any); ok {
			for _, d := range rawDeps {
				if d != nil {
					if ds := strings.TrimSpace(fmt.Sprintf("%v", d)); ds != "" {
						deps = append(deps, ds)
					}
				}
			}
		} else if rawDepsStr, ok := raw["dependencies"].([]string); ok {
			for _, d := range rawDepsStr {
				if ds := strings.TrimSpace(d); ds != "" {
					deps = append(deps, ds)
				}
			}
		}
		var children []string
		if rawCh, ok := raw["children"].([]any); ok {
			for _, c := range rawCh {
				if c != nil {
					if cs := strings.TrimSpace(fmt.Sprintf("%v", c)); cs != "" {
						children = append(children, cs)
					}
				}
			}
		} else if rawChStr, ok := raw["children"].([]string); ok {
			for _, c := range rawChStr {
				if cs := strings.TrimSpace(c); cs != "" {
					children = append(children, cs)
				}
			}
		}
		title := ""
		if t := raw["title"]; t != nil {
			title = strings.TrimSpace(fmt.Sprintf("%v", t))
		}
		nodes[itemID] = DAGNode{
			ItemID:       itemID,
			ArtifactType: artType,
			Status:       status,
			ParentID:     parentID,
			Dependencies: deps,
			Children:     children,
			Title:        title,
		}
	}
	return nodes, nil
}

// LoadDAGFromDirectory loads backlog markdown files with YAML frontmatter from a directory into a DAGNode map.
func LoadDAGFromDirectory(queueDir string) (map[string]DAGNode, error) {
	info, err := os.Stat(queueDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("backlog directory not found: %s", queueDir)
	}
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		return nil, err
	}
	var mdFiles []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		path := filepath.Join(queueDir, e.Name())
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		resolved, err := ops.ResolveContainedPath(filepath.Dir(queueDir), absPath)
		if err != nil {
			continue
		}
		mdFiles = append(mdFiles, resolved)
	}
	sort.Strings(mdFiles)

	var items []map[string]any
	for _, mdPath := range mdFiles {
		raw, err := os.ReadFile(mdPath)
		if err != nil {
			continue
		}
		m := frontmatterRegex.FindSubmatch(raw)
		if m == nil {
			continue
		}
		var parsed map[string]any
		if err := yaml.Unmarshal(m[1], &parsed); err != nil || parsed == nil {
			continue
		}
		if parsed["id"] != nil {
			items = append(items, parsed)
		}
	}
	return LoadDAGFromDicts(items)
}

// DetectCycles detects directed dependency cycles among nodes using deterministic DFS coloring.
func DetectCycles(nodes map[string]DAGNode) [][]string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(nodes))
	var pathStack []string
	var cycles [][]string
	seenRotations := make(map[string]bool)

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	var dfs func(u string)
	dfs = func(u string) {
		color[u] = gray
		pathStack = append(pathStack, u)
		node := nodes[u]
		deps := append([]string{}, node.Dependencies...)
		sort.Strings(deps)
		for _, v := range deps {
			if _, exists := nodes[v]; !exists {
				continue
			}
			c := color[v]
			if c == gray {
				idx := -1
				for i, item := range pathStack {
					if item == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycleRing := append([]string{}, pathStack[idx:]...)
					minIdx := 0
					for i, item := range cycleRing {
						if item < cycleRing[minIdx] {
							minIdx = i
						}
					}
					rotated := append(append([]string{}, cycleRing[minIdx:]...), cycleRing[:minIdx]...)
					key := strings.Join(rotated, "\x00")
					if !seenRotations[key] {
						seenRotations[key] = true
						cycles = append(cycles, append(rotated, rotated[0]))
					}
				}
			} else if c == white {
				dfs(v)
			}
		}
		pathStack = pathStack[:len(pathStack)-1]
		color[u] = black
	}

	for _, nid := range sortedIDs {
		if color[nid] == white {
			dfs(nid)
		}
	}
	return cycles
}

// ComputeTopologicalWaves computes parallel execution waves via Kahn's algorithm over task/subtask nodes.
func ComputeTopologicalWaves(nodes map[string]DAGNode) [][]string {
	taskIDs := make(map[string]bool)
	for id, n := range nodes {
		if n.ArtifactType == "task" || n.ArtifactType == "subtask" {
			taskIDs[id] = true
		}
	}
	if len(taskIDs) == 0 {
		for id := range nodes {
			taskIDs[id] = true
		}
	}

	inDegree := make(map[string]int, len(taskIDs))
	dependents := make(map[string][]string, len(taskIDs))
	for tid := range taskIDs {
		inDegree[tid] = 0
	}
	for tid := range taskIDs {
		for _, dep := range nodes[tid].Dependencies {
			if taskIDs[dep] && dep != tid {
				inDegree[tid]++
				dependents[dep] = append(dependents[dep], tid)
			}
		}
	}

	remaining := make(map[string]bool, len(taskIDs))
	for tid := range taskIDs {
		remaining[tid] = true
	}

	var waves [][]string
	for len(remaining) > 0 {
		var ready []string
		for tid := range remaining {
			if inDegree[tid] == 0 {
				ready = append(ready, tid)
			}
		}
		sort.Strings(ready)
		if len(ready) == 0 {
			break
		}
		waves = append(waves, ready)
		for _, tid := range ready {
			delete(remaining, tid)
			for _, nxt := range dependents[tid] {
				if remaining[nxt] {
					inDegree[nxt]--
				}
			}
		}
	}
	return waves
}

// ValidateDAGReadiness validates a backlog dependency DAG for harvest/shipment readiness.
func ValidateDAGReadiness(nodes map[string]DAGNode, archivedIDs map[string]bool, requireParentForTasks bool) DAGValidationResult {
	var violations []string
	var selfDeps []string
	var missingTargets []string
	var orphanTasks []string

	knownIDs := make(map[string]bool, len(nodes)+len(archivedIDs))
	for id := range nodes {
		knownIDs[id] = true
	}
	for id := range archivedIDs {
		knownIDs[id] = true
	}

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	hasFeatures := false
	for _, n := range nodes {
		if n.ArtifactType == "feature" {
			hasFeatures = true
			break
		}
	}

	taskNodesCount := 0
	for _, nid := range sortedIDs {
		node := nodes[nid]
		if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
			taskNodesCount++
		}
		for _, dep := range node.Dependencies {
			if dep == nid {
				selfDeps = append(selfDeps, nid)
				violations = append(violations, fmt.Sprintf("Self-dependency detected: '%s' depends on itself.", nid))
			} else if !knownIDs[dep] {
				ref := fmt.Sprintf("%s -> %s", nid, dep)
				missingTargets = append(missingTargets, ref)
				violations = append(violations, fmt.Sprintf("Missing dependency target: '%s' depends on unknown item '%s'.", nid, dep))
			}
		}
		if requireParentForTasks && hasFeatures && (node.ArtifactType == "task" || node.ArtifactType == "subtask") {
			if node.ParentID == "" {
				orphanTasks = append(orphanTasks, nid)
				violations = append(violations, fmt.Sprintf("Orphan %s '%s': missing parent_id.", node.ArtifactType, nid))
			} else if !knownIDs[node.ParentID] {
				orphanTasks = append(orphanTasks, nid)
				violations = append(violations, fmt.Sprintf("Orphan %s '%s': parent_id '%s' does not exist.", node.ArtifactType, nid, node.ParentID))
			}
		}
	}

	cycles := DetectCycles(nodes)
	for _, cyc := range cycles {
		violations = append(violations, fmt.Sprintf("Dependency cycle detected: %s", strings.Join(cyc, " -> ")))
	}

	var waves [][]string
	if len(cycles) == 0 {
		waves = ComputeTopologicalWaves(nodes)
	}

	return DAGValidationResult{
		Passed:           len(violations) == 0,
		TotalNodes:       len(nodes),
		TaskNodesCount:   taskNodesCount,
		Cycles:           cycles,
		MissingTargets:   missingTargets,
		SelfDependencies: selfDeps,
		OrphanTasks:      orphanTasks,
		TopologicalWaves: waves,
		Violations:       violations,
	}
}

// SelectNextEligibleTasks selects the next eligible (unblocked) tasks from a DAG given current node statuses.
func SelectNextEligibleTasks(nodes map[string]DAGNode, archivedCompletedIDs map[string]bool) EligibilityResult {
	completedSet := make(map[string]bool, len(archivedCompletedIDs))
	for id := range archivedCompletedIDs {
		completedSet[id] = true
	}
	var completedTasks []string
	var inProgressTasks []string
	var eligibleTasks []string
	blockedTasks := make(map[string][]string)

	var sortedIDs []string
	for id := range nodes {
		sortedIDs = append(sortedIDs, id)
	}
	sort.Strings(sortedIDs)

	for _, nid := range sortedIDs {
		node := nodes[nid]
		if terminalCompletedStatuses[node.Status] {
			completedSet[nid] = true
			if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
				completedTasks = append(completedTasks, nid)
			}
		} else if node.Status == "in_progress" || node.Status == "active" {
			if node.ArtifactType == "task" || node.ArtifactType == "subtask" {
				inProgressTasks = append(inProgressTasks, nid)
			}
		}
	}

	for _, nid := range sortedIDs {
		node := nodes[nid]
		if node.ArtifactType != "task" && node.ArtifactType != "subtask" {
			continue
		}
		if completedSet[nid] || inProgressTasksContains(inProgressTasks, nid) {
			continue
		}
		if !activePendingStatuses[node.Status] {
			blockedTasks[nid] = []string{fmt.Sprintf("status=%s", node.Status)}
			continue
		}
		var unmet []string
		for _, dep := range node.Dependencies {
			if !completedSet[dep] {
				unmet = append(unmet, dep)
			}
		}
		if len(unmet) > 0 {
			blockedTasks[nid] = unmet
		} else {
			eligibleTasks = append(eligibleTasks, nid)
		}
	}

	return EligibilityResult{
		EligibleTasks:   eligibleTasks,
		BlockedTasks:    blockedTasks,
		CompletedTasks:  completedTasks,
		InProgressTasks: inProgressTasks,
	}
}

func inProgressTasksContains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

// FormatDAGReport formats a DAGValidationResult as Markdown.
func FormatDAGReport(result DAGValidationResult) string {
	statusLabel := "FAIL"
	if result.Passed {
		statusLabel = "PASS"
	}
	lines := []string{
		"# Backlog DAG Readiness Gate",
		"",
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
		fmt.Sprintf("- **Total Nodes**: %d (%d task/subtask nodes)", result.TotalNodes, result.TaskNodesCount),
		fmt.Sprintf("- **Cycles Detected**: %d", len(result.Cycles)),
		fmt.Sprintf("- **Missing Dependency Targets**: %d", len(result.MissingTargets)),
		fmt.Sprintf("- **Orphan Tasks**: %d", len(result.OrphanTasks)),
	}
	if len(result.TopologicalWaves) > 0 {
		lines = append(lines, "", "## Topological Execution Waves")
		for idx, wave := range result.TopologicalWaves {
			lines = append(lines, fmt.Sprintf("- **Wave %d**: %s", idx+1, strings.Join(wave, ", ")))
		}
	}
	if len(result.Violations) > 0 {
		lines = append(lines, "", "## DAG Violations")
		for _, v := range result.Violations {
			lines = append(lines, fmt.Sprintf("- %s", v))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatDAGReportJSON formats a DAGValidationResult as JSON.
func FormatDAGReportJSON(result DAGValidationResult) string {
	status := "FAIL"
	if result.Passed {
		status = "PASS"
	}
	cycles := result.Cycles
	if cycles == nil {
		cycles = [][]string{}
	}
	waves := result.TopologicalWaves
	if waves == nil {
		waves = [][]string{}
	}
	payload := map[string]any{
		"status":            status,
		"total_nodes":       result.TotalNodes,
		"task_nodes_count":  result.TaskNodesCount,
		"cycles":            cycles,
		"missing_targets":   nonNilStrs(result.MissingTargets),
		"self_dependencies": nonNilStrs(result.SelfDependencies),
		"orphan_tasks":      nonNilStrs(result.OrphanTasks),
		"topological_waves": waves,
		"violations":        nonNilStrs(result.Violations),
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

// FormatEligibilityReport formats an EligibilityResult as Markdown.
func FormatEligibilityReport(result EligibilityResult) string {
	elStr := "(none)"
	if len(result.EligibleTasks) > 0 {
		elStr = strings.Join(result.EligibleTasks, ", ")
	}
	ipStr := "(none)"
	if len(result.InProgressTasks) > 0 {
		ipStr = strings.Join(result.InProgressTasks, ", ")
	}
	compStr := "(none)"
	if len(result.CompletedTasks) > 0 {
		compStr = strings.Join(result.CompletedTasks, ", ")
	}
	lines := []string{
		"# Next-Eligible Task Selector",
		"",
		fmt.Sprintf("- **Eligible Tasks (%d)**: %s", len(result.EligibleTasks), elStr),
		fmt.Sprintf("- **In-Progress Tasks (%d)**: %s", len(result.InProgressTasks), ipStr),
		fmt.Sprintf("- **Completed Tasks (%d)**: %s", len(result.CompletedTasks), compStr),
		fmt.Sprintf("- **Blocked Tasks (%d)**:", len(result.BlockedTasks)),
	}
	var bKeys []string
	for k := range result.BlockedTasks {
		bKeys = append(bKeys, k)
	}
	sort.Strings(bKeys)
	for _, tid := range bKeys {
		lines = append(lines, fmt.Sprintf("  - `%s` waiting on: %s", tid, strings.Join(result.BlockedTasks[tid], ", ")))
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatEligibilityReportJSON formats an EligibilityResult as JSON.
func FormatEligibilityReportJSON(result EligibilityResult) string {
	bt := result.BlockedTasks
	if bt == nil {
		bt = map[string][]string{}
	}
	payload := map[string]any{
		"eligible_tasks":    nonNilStrs(result.EligibleTasks),
		"in_progress_tasks": nonNilStrs(result.InProgressTasks),
		"completed_tasks":   nonNilStrs(result.CompletedTasks),
		"blocked_tasks":     bt,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

func nonNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
