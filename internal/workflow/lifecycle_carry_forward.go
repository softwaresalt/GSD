package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const workflowCheckpointMaxBytes = 1 << 20

var workflowFeaturePattern = regexp.MustCompile(
	`^[A-Za-z0-9]+-F$`,
)

type workflowLifecycleRefusal struct {
	path string
	err  error
}

func (e *workflowLifecycleRefusal) Error() string {
	return fmt.Sprintf("carry-forward path %q is refused: %v", e.path, e.err)
}

func (e *workflowLifecycleRefusal) Unwrap() error {
	return e.err
}

func workflowLifecycleCarryForwardCheck(
	ctx context.Context,
	workspace, relBacklog, anchor, head string,
	residualPaths []string,
) error {
	paths := append([]string(nil), residualPaths...)
	sort.Strings(paths)
	if relBacklog == "" {
		if len(paths) > 0 {
			return &workflowLifecycleRefusal{
				path: paths[0],
				err:  fmt.Errorf("there is no backlog root"),
			}
		}
		return nil
	}

	itemIDs := make(map[string]bool)
	itemPaths := make(map[string][]string)
	checkpoints := make([]string, 0)
	recordPaths := make([]string, 0)
	headOnlyPaths := make([]string, 0)
	for _, rel := range paths {
		if id, ok := workflowLifecycleItemID(relBacklog, rel); ok {
			itemIDs[id] = true
			itemPaths[id] = append(itemPaths[id], rel)
			recordPaths = append(recordPaths,
				path.Join(relBacklog, "queue", id+".md"),
				path.Join(relBacklog, "archive", id+".md"),
			)
			continue
		}
		if workflowLifecycleCheckpointPath(relBacklog, rel) {
			checkpoints = append(checkpoints, rel)
			headOnlyPaths = append(headOnlyPaths, rel)
			continue
		}
		return &workflowLifecycleRefusal{
			path: rel,
			err:  fmt.Errorf("path is not an allowed lifecycle path"),
		}
	}
	recordPaths = UniqueStrings(recordPaths)
	anchorTree, err := workflowReadGitPathsAtRevision(
		ctx, workspace, anchor, recordPaths, true,
	)
	if err != nil {
		return fmt.Errorf("read lifecycle carry-forward anchor tree: %w", err)
	}
	headTree, err := workflowReadGitPathsAtRevision(
		ctx, workspace, head, UniqueStrings(append(append([]string(nil), recordPaths...), headOnlyPaths...)), true,
	)
	if err != nil {
		return fmt.Errorf("read lifecycle carry-forward HEAD tree: %w", err)
	}

	ids := make([]string, 0, len(itemIDs))
	for id := range itemIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := workflowLifecycleItemCheck(
			relBacklog, id, anchorTree, headTree,
		); err != nil {
			sort.Strings(itemPaths[id])
			return &workflowLifecycleRefusal{path: itemPaths[id][0], err: err}
		}
	}
	sort.Strings(checkpoints)
	for _, rel := range checkpoints {
		if err := workflowLifecycleCheckpointCheck(rel, headTree); err != nil {
			return &workflowLifecycleRefusal{path: rel, err: err}
		}
	}
	return nil
}

func workflowLifecycleItemID(relBacklog, rel string) (string, bool) {
	queuePrefix := relBacklog + "/queue/"
	archivePrefix := relBacklog + "/archive/"
	var base string
	switch {
	case strings.HasPrefix(rel, queuePrefix):
		base = strings.TrimPrefix(rel, queuePrefix)
	case strings.HasPrefix(rel, archivePrefix):
		base = strings.TrimPrefix(rel, archivePrefix)
	default:
		return "", false
	}
	if strings.Contains(base, "/") || path.Ext(base) != ".md" {
		return "", false
	}
	id := strings.TrimSuffix(base, ".md")
	return id, workflowTaskPattern.MatchString(id) ||
		workflowFeaturePattern.MatchString(id) ||
		workflowShipmentPattern.MatchString(id)
}

func workflowLifecycleCheckpointPath(relBacklog, rel string) bool {
	prefix := relBacklog + "/checkpoints/"
	if !strings.HasPrefix(rel, prefix) {
		return false
	}
	base := strings.TrimPrefix(rel, prefix)
	return !strings.Contains(base, "/") &&
		strings.HasPrefix(base, "checkpoint-") &&
		strings.HasSuffix(base, ".json")
}

func workflowLifecycleItemCheck(
	relBacklog, id string,
	anchorTree, headTree workflowGitTreeSnapshot,
) error {
	anchorRel, anchorRaw, err := workflowLifecycleItemRecord(
		relBacklog, id, anchorTree,
	)
	if err != nil {
		return fmt.Errorf("lifecycle item %q at the anchor %w", id, err)
	}
	headRel, headRaw, err := workflowLifecycleItemRecord(
		relBacklog, id, headTree,
	)
	if err != nil {
		return fmt.Errorf("lifecycle item %q at HEAD %w", id, err)
	}

	anchorFields, err := workflowLifecycleRecordFields(anchorRaw)
	if err != nil {
		return fmt.Errorf(
			"lifecycle path %q cannot be parsed at the anchor", anchorRel,
		)
	}
	headFields, err := workflowLifecycleRecordFields(headRaw)
	if err != nil {
		return fmt.Errorf(
			"lifecycle path %q cannot be parsed at HEAD", headRel,
		)
	}
	if anchorFields.ID != id {
		return fmt.Errorf(
			"lifecycle path %q has frontmatter id %q", anchorRel, anchorFields.ID,
		)
	}
	if headFields.ID != id {
		return fmt.Errorf(
			"lifecycle path %q has frontmatter id %q", headRel, headFields.ID,
		)
	}
	if anchorFields.ArtifactType != headFields.ArtifactType {
		return fmt.Errorf(
			"lifecycle item %q changed artifact_type from %q to %q",
			id, anchorFields.ArtifactType, headFields.ArtifactType,
		)
	}
	anchorBudget, anchorHasBudget, err := workflowLifecycleFileBudget(anchorRaw)
	if err != nil {
		return fmt.Errorf(
			"lifecycle path %q has an invalid File Budget at the anchor", anchorRel,
		)
	}
	headBudget, headHasBudget, err := workflowLifecycleFileBudget(headRaw)
	if err != nil {
		return fmt.Errorf(
			"lifecycle path %q has an invalid File Budget at HEAD", headRel,
		)
	}
	if anchorHasBudget != headHasBudget || !slices.Equal(anchorBudget, headBudget) {
		return fmt.Errorf(
			"lifecycle item %q changed its File Budget between %q and %q",
			id, anchorRel, headRel,
		)
	}
	// Every budget-bearing section (any heading level or count) must be
	// byte-for-byte equal after line-ending and trailing-space normalization,
	// not only the path list parseWorkflowFileBudget recognizes: other
	// consumers accept more bullet and heading syntax.
	if !slices.Equal(
		workflowLifecycleBudgetSections(anchorRaw),
		workflowLifecycleBudgetSections(headRaw),
	) {
		return fmt.Errorf(
			"lifecycle item %q changed a File Budget section between %q and %q",
			id, anchorRel, headRel,
		)
	}
	anchorAllowed, anchorHasAllowed := anchorFields.CustomFields["allowed_files"]
	headAllowed, headHasAllowed := headFields.CustomFields["allowed_files"]
	if anchorHasAllowed != headHasAllowed ||
		(anchorHasAllowed && !reflect.DeepEqual(anchorAllowed, headAllowed)) {
		return fmt.Errorf("lifecycle item %q changed %q", id, "custom_fields.allowed_files")
	}
	return nil
}

func workflowLifecycleItemRecord(
	relBacklog, id string,
	tree workflowGitTreeSnapshot,
) (string, []byte, error) {
	foundRel := ""
	var raw []byte
	for _, area := range []string{"queue", "archive"} {
		rel := path.Join(relBacklog, area, id+".md")
		entry, ok := tree.Entries[rel]
		if !ok {
			continue
		}
		if foundRel != "" {
			return "", nil, fmt.Errorf(
				"has records at both %q and %q", foundRel, rel,
			)
		}
		if entry.Type != "blob" || entry.Mode != "100644" {
			return "", nil, fmt.Errorf(
				"path %q is not a regular mode 100644 file", rel,
			)
		}
		blob, ok := tree.blob(rel)
		if !ok {
			return "", nil, fmt.Errorf("path %q has no readable Git blob", rel)
		}
		foundRel, raw = rel, blob
	}
	if foundRel == "" {
		return "", nil, fmt.Errorf("has no queue or archive record")
	}
	return foundRel, raw, nil
}

type workflowLifecycleRecordFrontmatter struct {
	ID           string         `yaml:"id"`
	ArtifactType string         `yaml:"artifact_type"`
	CustomFields map[string]any `yaml:"custom_fields"`
}

func workflowLifecycleRecordFields(
	raw []byte,
) (workflowLifecycleRecordFrontmatter, error) {
	frontmatter, err := workflowMarkdownFrontmatter(raw)
	if err != nil || frontmatter == nil {
		return workflowLifecycleRecordFrontmatter{}, fmt.Errorf("invalid frontmatter")
	}
	var fields workflowLifecycleRecordFrontmatter
	if err := yaml.Unmarshal(frontmatter, &fields); err != nil {
		return workflowLifecycleRecordFrontmatter{}, fmt.Errorf("invalid frontmatter")
	}
	return fields, nil
}

// workflowLifecycleBudgetHeadingPattern mirrors the File Budget heading rule of
// the gates package (internal/gates ShipmentOwnedPaths), the other consumer of
// task File Budgets, so the two cannot disagree about which lines are budget.
var workflowLifecycleBudgetHeadingPattern = regexp.MustCompile(`(?i)^#{1,6}\s*file budget\b`)

// workflowLifecycleBudgetSections returns the normalized text of every section
// that the gates package would treat as a File Budget, over the whole record
// (a heading is any flush-left line starting with "#", exactly as there), in order.
func workflowLifecycleBudgetSections(raw []byte) []string {
	var sections []string
	var current []string
	inSection := false
	flush := func() {
		if inSection {
			sections = append(sections, strings.TrimRight(strings.Join(current, "\n"), "\n"))
		}
		current = nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "#") {
			flush()
			inSection = workflowLifecycleBudgetHeadingPattern.MatchString(line)
			if inSection {
				current = append(current, strings.TrimRight(line, " \t"))
			}
			continue
		}
		if inSection {
			current = append(current, strings.TrimRight(line, " \t"))
		}
	}
	flush()
	return sections
}

func workflowLifecycleFileBudget(raw []byte) ([]string, bool, error) {
	body, err := workflowMarkdownBody(raw)
	if err != nil {
		return nil, false, err
	}
	hasBudget := false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.EqualFold(strings.TrimSpace(line), "## File Budget") {
			hasBudget = true
			break
		}
	}
	if !hasBudget {
		return nil, false, nil
	}
	owned, err := parseWorkflowFileBudget(body)
	return owned, true, err
}

func workflowLifecycleCheckpointCheck(
	rel string,
	headTree workflowGitTreeSnapshot,
) error {
	entry, ok := headTree.Entries[rel]
	if !ok {
		return fmt.Errorf("lifecycle checkpoint %q is absent at HEAD", rel)
	}
	if entry.Type != "blob" || entry.Mode != "100644" {
		return fmt.Errorf(
			"lifecycle checkpoint %q is not a regular mode 100644 file", rel,
		)
	}
	raw, ok := headTree.blob(rel)
	if !ok {
		return fmt.Errorf("lifecycle checkpoint %q has no readable Git blob", rel)
	}
	if len(raw) > workflowCheckpointMaxBytes {
		return fmt.Errorf(
			"lifecycle checkpoint %q exceeds %q bytes",
			rel, "1048576",
		)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return fmt.Errorf("lifecycle checkpoint %q is invalid JSON", rel)
	}
	if value == nil {
		return fmt.Errorf("lifecycle checkpoint %q must be a JSON object", rel)
	}
	if schema, ok := value["schema_version"].(float64); !ok || schema != 1 {
		return fmt.Errorf(
			"lifecycle checkpoint %q must have schema_version %q", rel, "1",
		)
	}
	if _, ok := value["agent"].(string); !ok {
		return fmt.Errorf(
			"lifecycle checkpoint %q must have string field %q", rel, "agent",
		)
	}
	if _, ok := value["status"].(string); !ok {
		return fmt.Errorf(
			"lifecycle checkpoint %q must have string field %q", rel, "status",
		)
	}
	return nil
}
