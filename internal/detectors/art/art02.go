package art

import (
	"errors"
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

// Identity constants for ART-02.
const (
	DetectorIDART02 = "ART-02"
	DomainART02     = "artifact_hygiene"
	VersionART02    = "1.0.0"
	CategoryART02   = "artifact_hygiene"
	// DescriptionART02 documents what ART-02 verifies.
	DescriptionART02 = "Plan and work-item soundness linter: validates queued/active backlog task items for task width, backticked File Budget paths, harness-surface labels, acceptance criteria, resolvable parent/dependency/reference links, dependency cycles, and duplicate sibling titles."

	// defaultMaxFilesPerTask is the default task-width budget (files per task).
	defaultMaxFilesPerTask = 3

	// art02MaxItemBytes bounds how large a single backlog item file ART-02 will read.
	art02MaxItemBytes = 1 << 20
)

var (
	art02ItemDirs   = []string{"queue", "archive"}
	art02SchemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]+:`)
	art02BacktickRe = regexp.MustCompile("^`[^`]+`(\\s.*)?$")
	art02FenceRe    = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	art02SpaceRe    = regexp.MustCompile(`\s+`)
)

// art02Item is a parsed backlog work item (queue or archive).
type art02Item struct {
	ID                   string
	ArtifactType         string
	ParentID             string
	Title                string
	Status               string
	Complexity           string
	BatchHomogeneity     string
	ImplementationBranch string
	Labels               []string
	Deps                 []string
	Refs                 []string
	Rel                  string // workspace-relative slash path
	Body                 string
	InQueue              bool
	Parsed               bool
}

type art02Frontmatter struct {
	ID               string         `yaml:"id"`
	ArtifactType     string         `yaml:"artifact_type"`
	ParentID         string         `yaml:"parent_id"`
	Title            string         `yaml:"title"`
	Status           string         `yaml:"status"`
	Complexity       string         `yaml:"complexity"`
	BatchHomogeneity string         `yaml:"batch_homogeneity"`
	Labels           []string       `yaml:"labels"`
	Dependencies     []any          `yaml:"dependencies"`
	References       []string       `yaml:"references"`
	CustomFields     map[string]any `yaml:"custom_fields"`
}

func (it art02Item) isTask() bool {
	return strings.HasSuffix(it.ID, "-T")
}

func (it art02Item) isOpen() bool {
	s := strings.ToLower(strings.TrimSpace(it.Status))
	// A queue item whose frontmatter could not be parsed and whose status could not be recovered
	// is treated as open so that validateART02Task reports it instead of silently skipping it.
	return it.InQueue && (s == "queued" || s == "active" || (!it.Parsed && s == ""))
}

// DetectART02 executes ART-02 against ctx. It validates queued/active task items under the
// workspace backlog queue. ctx.TargetFiles limits which items findings are emitted for, but the
// full queued/active dependency graph is always loaded so cycles are detected across scope.
func DetectART02(ctx detectors.DetectorContext) []detectors.DetectorFinding {
	root := ctx.WorkspaceRoot
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	items, rootFindings := loadART02Items(root)
	if len(rootFindings) > 0 {
		return rootFindings
	}
	if len(items) == 0 {
		return nil
	}
	scope := art02Scope(ctx)
	maxFiles := art02MaxFiles(ctx)

	known := make(map[string]bool, len(items))
	for _, it := range items {
		if it.ID != "" {
			known[it.ID] = true
		}
	}
	open := make(map[string]*art02Item)
	var openIDs []string
	for i := range items {
		it := &items[i]
		if it.isOpen() && it.ID != "" {
			if _, dup := open[it.ID]; !dup {
				open[it.ID] = it
				openIDs = append(openIDs, it.ID)
			}
		}
	}
	sort.Strings(openIDs)
	inScope := func(rel string) bool { return scope == nil || scope[rel] }

	var findings []detectors.DetectorFinding
	for _, id := range openIDs {
		it := open[id]
		if inScope(it.Rel) && it.ImplementationBranch != "" {
			if bErr := gates.ValidateSemanticBranchSlug(it.ImplementationBranch); bErr != nil {
				findings = append(findings, art02Finding("high",
					fmt.Sprintf("Invalid custom_fields.implementation_branch %q in %s: %v", it.ImplementationBranch, it.ID, bErr),
					"Set custom_fields.implementation_branch to a clean customer-meaningful semantic branch slug without backlogit artifact IDs (e.g. feat/capability-slug).",
					1.0, it.Rel))
			}
		}
		if !it.isTask() || !inScope(it.Rel) {
			continue
		}
		findings = append(findings, validateART02Task(root, *it, known, maxFiles)...)
	}
	findings = append(findings, art02Duplicates(openIDs, open, inScope)...)
	findings = append(findings, art02Cycles(openIDs, open, inScope)...)
	return findings
}

// EntryART02 returns the DetectorEntry for ART-02.
func EntryART02() detectors.DetectorEntry {
	return detectors.DetectorEntry{
		DetectorID:  DetectorIDART02,
		Domain:      DomainART02,
		Version:     VersionART02,
		Description: DescriptionART02,
		Category:    CategoryART02,
		TargetGlobs: []string{"**/*-T.md"},
		Fn:          DetectART02,
	}
}

// RegisterART02 registers ART-02 in reg, creating a registry when reg is nil.
func RegisterART02(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error) {
	if reg == nil {
		reg = detectors.NewDetectorRegistry()
	}
	if _, ok := reg.Get(DetectorIDART02); !ok {
		if err := reg.Register(EntryART02()); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

func art02MaxFiles(ctx detectors.DetectorContext) int {
	if ctx.DetectorMetadata == nil {
		return defaultMaxFilesPerTask
	}
	var n int
	switch v := ctx.DetectorMetadata["max_files_per_task"].(type) {
	case int:
		n = v
	case int32:
		n = int(v)
	case int64:
		n = int(v)
	case float64:
		n = int(v)
	default:
		return defaultMaxFilesPerTask
	}
	if n < 1 {
		return defaultMaxFilesPerTask
	}
	return n
}

// art02Scope returns the normalized set of TargetFiles, or nil when all items are in scope.
func art02Scope(ctx detectors.DetectorContext) map[string]bool {
	if len(ctx.TargetFiles) == 0 {
		return nil
	}
	absRoot, err := filepath.Abs(ctx.WorkspaceRoot)
	if err != nil {
		absRoot = ctx.WorkspaceRoot
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	scope := make(map[string]bool, len(ctx.TargetFiles))
	for _, tf := range ctx.TargetFiles {
		p := tf
		if filepath.IsAbs(p) {
			if rel, rerr := filepath.Rel(absRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			} else if rel, rerr := filepath.Rel(realRoot, p); rerr == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			}
		}
		p = strings.TrimPrefix(filepath.ToSlash(p), "./")
		scope[p] = true
	}
	return scope
}

func loadART02Items(root string) ([]art02Item, []detectors.DetectorFinding) {
	resolvedRoot, err := backlogroot.Resolve(root, nil)
	if err != nil {
		_, hasOverride := os.LookupEnv(backlogroot.OverrideEnv)
		var unavail *backlogroot.UnavailableError
		if !hasOverride && errors.As(err, &unavail) && !unavail.Ambiguous && unavail.Reason == "backlog directory is unavailable" {
			return nil, nil
		}
		return nil, []detectors.DetectorFinding{
			art02Finding(
				"high",
				fmt.Sprintf("Backlog root resolution failed (ART-02/backlog-root-error): %v", err),
				"Resolve duplicate backlog directories, invalid BACKLOGIT_WORKSPACE_DIR override, or symlinked/reparse backlog root.",
				1.0,
				backlogroot.OverrideEnv,
			),
		}
	}
	br := filepath.Base(resolvedRoot)
	var items []art02Item
	for _, sub := range art02ItemDirs {
		dir := filepath.Join(resolvedRoot, sub)
		if backlogroot.IsSymlinkOrReparsePoint(dir) {
			return nil, []detectors.DetectorFinding{
				art02Finding(
					"high",
					fmt.Sprintf("Backlog subdirectory %s/%s is a symlink or reparse point (ART-02/backlog-root-error)", br, sub),
					"Replace the symlinked or reparse-point backlog subdirectory with a regular directory.",
					1.0,
					br+"/"+sub,
				),
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			// Only regular files are read: symlinks, devices and directories are skipped.
			if !e.Type().IsRegular() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
				continue
			}
			if info, ierr := e.Info(); ierr != nil || info.Size() > art02MaxItemBytes {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			it := parseART02Item(string(raw))
			if it.ID == "" {
				it.ID = strings.TrimSuffix(name, ".md")
			}
			it.Rel = br + "/" + sub + "/" + name
			it.InQueue = sub == "queue"
			items = append(items, it)
		}
	}
	return items, nil
}

func parseART02Item(raw string) art02Item {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return art02Item{Body: text}
	}
	rest := text[len("---\n"):]
	var fmText, body string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		fmText, body = rest[:idx], rest[idx+len("\n---\n"):]
	} else if strings.HasSuffix(rest, "\n---") {
		fmText = strings.TrimSuffix(rest, "\n---")
	} else {
		return art02Item{Body: text}
	}
	var fm art02Frontmatter
	if err := yaml.Unmarshal([]byte(fmText), &fm); err != nil {
		var loose struct {
			ID     string `yaml:"id"`
			Status string `yaml:"status"`
		}
		_ = yaml.Unmarshal([]byte(fmText), &loose)
		return art02Item{ID: loose.ID, Status: loose.Status, Body: body}
	}
	comp := strings.TrimSpace(fm.Complexity)
	hom := strings.TrimSpace(fm.BatchHomogeneity)
	implBranch := ""
	if fm.CustomFields != nil {
		if comp == "" {
			if c, ok := fm.CustomFields["complexity"].(string); ok {
				comp = strings.TrimSpace(c)
			}
		}
		if hom == "" {
			if bh, ok := fm.CustomFields["batch_homogeneity"].(string); ok {
				hom = strings.TrimSpace(bh)
			}
		}
		if ib, ok := fm.CustomFields["implementation_branch"].(string); ok {
			implBranch = strings.TrimSpace(ib)
		}
	}
	it := art02Item{
		ID: fm.ID, ArtifactType: strings.TrimSpace(fm.ArtifactType), ParentID: strings.TrimSpace(fm.ParentID),
		Title: fm.Title, Status: fm.Status, Complexity: comp, BatchHomogeneity: hom,
		ImplementationBranch: implBranch, Labels: fm.Labels, Refs: fm.References, Body: body, Parsed: true,
	}
	for _, d := range fm.Dependencies {
		switch v := d.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				it.Deps = append(it.Deps, s)
			}
		case map[string]any:
			if s, ok := v["id"].(string); ok && strings.TrimSpace(s) != "" {
				it.Deps = append(it.Deps, strings.TrimSpace(s))
			}
		}
	}
	return it
}

// art02Section returns the non-fenced lines of a level-2 section and whether it exists. Fence
// markers and the lines they enclose are excluded; a fence closes only on a marker of the same
// character that is at least as long as the opening marker.
func art02Section(body, heading string) ([]string, bool) {
	var lines []string
	found := false
	var fenceChar byte
	fenceLen := 0
	for _, line := range strings.Split(body, "\n") {
		if m := art02FenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			switch {
			case fenceLen == 0:
				fenceChar, fenceLen = marker[0], len(marker)
			case marker[0] == fenceChar && len(marker) >= fenceLen:
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceLen > 0 {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			if found {
				break
			}
			if strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(line, "## ")), heading) {
				found = true
			}
			continue
		}
		if found {
			lines = append(lines, line)
		}
	}
	return lines, found
}

func art02Finding(severity, summary, recommendation string, confidence float64, rels ...string) detectors.DetectorFinding {
	return detectors.DetectorFinding{
		DetectorID:        DetectorIDART02,
		Category:          CategoryART02,
		Severity:          severity,
		Summary:           summary,
		AffectedArtifacts: rels,
		Recommendation:    recommendation,
		RemediationType:   "manual",
		Confidence:        confidence,
		BlastRadius:       "low",
	}
}

func validateART02Task(root string, it art02Item, known map[string]bool, maxFiles int) []detectors.DetectorFinding {
	if !it.Parsed {
		return []detectors.DetectorFinding{art02Finding("high",
			fmt.Sprintf("Unparseable frontmatter in work item %s", it.ID),
			"Repair the YAML frontmatter so the work item can be validated.", 0.9, it.Rel)}
	}
	var out []detectors.DetectorFinding

	// File budget: width and backticked paths.
	budgetLines, _ := art02Section(it.Body, "File Budget")
	entries := 0
	for _, line := range budgetLines {
		if !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "* ") {
			continue
		}
		text := strings.TrimSpace(line[2:])
		if text == "" {
			continue
		}
		entries++
		if !art02BacktickRe.MatchString(text) {
			out = append(out, art02Finding("low",
				fmt.Sprintf("File Budget entry in %s is not a backticked path: %s", it.ID, text),
				"Wrap each File Budget path in backticks, e.g. - `internal/pkg/file.go`.", 0.9, it.Rel))
		}
	}
	effMaxFiles := maxFiles
	isMech := strings.EqualFold(it.BatchHomogeneity, "mechanical")
	if !isMech {
		for _, lbl := range it.Labels {
			if strings.EqualFold(strings.TrimSpace(lbl), "batch-homogeneity:mechanical") {
				isMech = true
				break
			}
		}
	}
	if isMech && (strings.EqualFold(it.Complexity, "trivial") || strings.EqualFold(it.Complexity, "low")) && effMaxFiles < 25 {
		effMaxFiles = 25
	}
	if entries > effMaxFiles {
		out = append(out, art02Finding("medium",
			fmt.Sprintf("Task width budget exceeded in %s: File Budget lists %d files (max %d)", it.ID, entries, effMaxFiles),
			fmt.Sprintf("Split the task so its File Budget names at most %d files.", effMaxFiles), 0.95, it.Rel))
	}

	// Harness surface label.
	surfaceLabels := 0
	for _, l := range it.Labels {
		if strings.HasPrefix(strings.TrimSpace(l), "harness-surface:") {
			surfaceLabels++
		}
	}
	switch {
	case surfaceLabels == 0:
		out = append(out, art02Finding("medium",
			fmt.Sprintf("Task %s is missing a harness-surface:* label", it.ID),
			"Declare exactly one harness-surface:<id> label on the task.", 0.95, it.Rel))
	case surfaceLabels > 1:
		out = append(out, art02Finding("medium",
			fmt.Sprintf("Task %s declares %d harness-surface:* labels", it.ID, surfaceLabels),
			"Declare exactly one harness-surface:<id> label on the task.", 0.95, it.Rel))
	}

	// Acceptance criteria.
	acLines, found := art02Section(it.Body, "Acceptance Criteria")
	hasAC := false
	if found {
		for _, l := range acLines {
			if strings.TrimSpace(l) != "" {
				hasAC = true
				break
			}
		}
	}
	if !hasAC {
		out = append(out, art02Finding("medium",
			fmt.Sprintf("Task %s has a missing or empty Acceptance Criteria section", it.ID),
			"Add testable acceptance criteria under ## Acceptance Criteria.", 0.95, it.Rel))
	}

	// parent_id / dependencies resolvability.
	if it.ParentID == "" {
		out = append(out, art02Finding("high",
			fmt.Sprintf("Task %s declares no parent_id", it.ID),
			"Set parent_id to the covering feature or chore.", 0.95, it.Rel))
	} else if !known[it.ParentID] {
		out = append(out, art02Finding("high",
			fmt.Sprintf("Task %s has unresolved parent_id %s", it.ID, it.ParentID),
			"Point parent_id at an existing queued or archived work item.", 0.97, it.Rel))
	}
	for _, d := range it.Deps {
		switch {
		case d == it.ID:
			out = append(out, art02Finding("high",
				fmt.Sprintf("Task %s has a self-dependency", it.ID),
				"Remove the task's own ID from its dependencies.", 0.99, it.Rel))
		case !known[d]:
			out = append(out, art02Finding("high",
				fmt.Sprintf("Task %s has unresolved dependency %s", it.ID, d),
				"Point each dependency at an existing queued or archived work item.", 0.97, it.Rel))
		}
	}

	// Repo-relative references.
	for _, ref := range it.Refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || art02SchemeRe.MatchString(ref) {
			continue
		}
		if !art02RefExists(root, ref) {
			out = append(out, art02Finding("medium",
				fmt.Sprintf("Task %s has an unresolved reference path %s", it.ID, ref),
				"Fix the reference to an existing repo-relative file or remove it.", 0.9, it.Rel))
		}
	}
	return out
}

func art02RefExists(root, ref string) bool {
	if i := strings.Index(ref, "#"); i >= 0 {
		ref = ref[:i]
	}
	ref = filepath.ToSlash(ref)
	if ref == "" || filepath.IsAbs(ref) || strings.HasPrefix(ref, "/") {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(ref))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return false
	}
	resolved, err := ops.ResolveContainedPath(root, clean)
	if err != nil {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && info.Mode().IsRegular()
}

func art02DuplicateKey(it *art02Item) (string, bool) {
	title := strings.TrimSpace(it.Title)
	if !it.isTask() || it.ParentID == "" || title == "" {
		return "", false
	}
	return it.ParentID + "\x00" + strings.ToLower(art02SpaceRe.ReplaceAllString(title, " ")), true
}

func art02Duplicates(openIDs []string, open map[string]*art02Item, inScope func(string) bool) []detectors.DetectorFinding {
	groups := map[string][]string{}
	for _, id := range openIDs {
		if key, ok := art02DuplicateKey(open[id]); ok {
			groups[key] = append(groups[key], id)
		}
	}
	var out []detectors.DetectorFinding
	for _, id := range openIDs {
		it := open[id]
		key, ok := art02DuplicateKey(it)
		if !ok || !inScope(it.Rel) || len(groups[key]) < 2 {
			continue
		}
		var others []string
		for _, o := range groups[key] {
			if o != id {
				others = append(others, o)
			}
		}
		out = append(out, art02Finding("low",
			fmt.Sprintf("Duplicate title under parent %s: %s shares its title with %s", it.ParentID, id, strings.Join(others, ", ")),
			"Give sibling tasks distinct titles or merge the duplicates.", 0.9, it.Rel))
	}
	return out
}

// art02Cycles finds the strongly connected components (Tarjan) of the full queued/active
// dependency graph and reports one finding per cyclic component (two or more members), naming a
// representative cycle through the component's smallest ID and affecting every member. A
// component is emitted when at least one member is in scope, so TargetFiles never hides a cycle
// that traverses out-of-scope nodes and overlapping cycles are never partially dropped.
func art02Cycles(openIDs []string, open map[string]*art02Item, inScope func(string) bool) []detectors.DetectorFinding {
	adj := make(map[string][]string, len(openIDs))
	for _, id := range openIDs {
		var deps []string
		seen := map[string]bool{}
		for _, d := range open[id].Deps {
			if d == id || seen[d] || open[d] == nil {
				continue
			}
			seen[d] = true
			deps = append(deps, d)
		}
		sort.Strings(deps)
		adj[id] = deps
	}

	index := make(map[string]int, len(openIDs))
	low := make(map[string]int, len(openIDs))
	onStack := make(map[string]bool, len(openIDs))
	var stack []string
	var comps [][]string
	next := 0

	var strong func(id string)
	strong = func(id string) {
		index[id], low[id] = next, next
		next++
		stack = append(stack, id)
		onStack[id] = true
		for _, w := range adj[id] {
			if _, seen := index[w]; !seen {
				strong(w)
				if low[w] < low[id] {
					low[id] = low[w]
				}
			} else if onStack[w] && index[w] < low[id] {
				low[id] = index[w]
			}
		}
		if low[id] == index[id] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == id {
					break
				}
			}
			if len(comp) > 1 {
				sort.Strings(comp)
				comps = append(comps, comp)
			}
		}
	}
	for _, id := range openIDs {
		if _, seen := index[id]; !seen {
			strong(id)
		}
	}
	sort.Slice(comps, func(i, j int) bool { return comps[i][0] < comps[j][0] })

	var out []detectors.DetectorFinding
	for _, comp := range comps {
		members := make(map[string]bool, len(comp))
		rels := make([]string, 0, len(comp))
		anyInScope := false
		for _, id := range comp {
			members[id] = true
			rels = append(rels, open[id].Rel)
			if inScope(open[id].Rel) {
				anyInScope = true
			}
		}
		if !anyInScope {
			continue
		}
		path := strings.Join(art02CyclePath(comp[0], adj, members), " -> ")
		out = append(out, art02Finding("high",
			fmt.Sprintf("Dependency cycle among queued/active work items: %s", path),
			"Break the cycle by removing or reversing one dependency edge.", 0.99, rels...))
	}
	return out
}

// art02CyclePath returns a shortest dependency cycle that starts and ends at start, staying
// inside members (a strongly connected component containing start, so a cycle always exists).
func art02CyclePath(start string, adj map[string][]string, members map[string]bool) []string {
	prev := map[string]string{}
	queue := []string{start}
	visited := map[string]bool{start: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, w := range adj[cur] {
			if !members[w] {
				continue
			}
			if w == start {
				path := []string{start}
				var rev []string
				for n := cur; n != start; n = prev[n] {
					rev = append(rev, n)
				}
				for i := len(rev) - 1; i >= 0; i-- {
					path = append(path, rev[i])
				}
				return append(path, start)
			}
			if !visited[w] {
				visited[w] = true
				prev[w] = cur
				queue = append(queue, w)
			}
		}
	}
	return []string{start, start}
}
