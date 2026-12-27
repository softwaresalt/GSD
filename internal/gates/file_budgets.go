package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/filebudget"
	"github.com/softwaresalt/GSD/internal/procexec"
)

// TaskFileBudget is the working-tree admission result for one task.
type TaskFileBudget struct {
	ID      string   `json:"id,omitempty"`
	Status  string   `json:"status"`
	Paths   []string `json:"paths,omitempty"`
	Message string   `json:"message,omitempty"`
}

type budgetItem struct {
	location string
	file     string
	fm       map[string]any
	raw      []byte
	rawSet   bool
}

// CheckShipmentFileBudgets admits the File Budget of every live executable task
// member of shipmentID. It reads the working tree, including uncommitted tasks.
func CheckShipmentFileBudgets(workspace, shipmentID string) error {
	_, err := ShipmentFileBudgets(workspace, shipmentID)
	return err
}

// ShipmentFileBudgets returns the per-task admission results and all failures.
// Archived and completed members are historical and are not re-admitted.
func ShipmentFileBudgets(workspace, shipmentID string) ([]TaskFileBudget, error) {
	if !safeBacklogID(shipmentID) {
		return nil, fmt.Errorf("shipment id %q is not a valid backlog id", shipmentID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	return shipmentFileBudgets(shipmentID, func(id string) (budgetItem, error) {
		return workingBudgetItem(storage, id)
	})
}

// ShipmentFileBudgetsAtRevision applies the same admission to committed backlog
// records at revision, without switching branches or changing the working tree.
func ShipmentFileBudgetsAtRevision(workspace, shipmentID, revision string) ([]TaskFileBudget, error) {
	if !safeBacklogID(shipmentID) {
		return nil, fmt.Errorf("shipment id %q is not a valid backlog id", shipmentID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	rel, err := filepath.Rel(workspace, storage)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog prefix: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commit, err := resolveSkillCCommit(ctx, workspace, revision)
	if err != nil {
		return nil, fmt.Errorf("resolve File Budget revision %q: %w", revision, err)
	}
	for _, dir := range []string{"queue", "archive"} {
		relDir := filepath.ToSlash(filepath.Join(rel, dir))
		if _, _, err := budgetGitEntry(ctx, workspace, commit, relDir, true); err != nil {
			return nil, fmt.Errorf("revision %s: %s is unreadable: %w", revision, relDir, err)
		}
	}
	return shipmentFileBudgets(shipmentID, func(id string) (budgetItem, error) {
		return revisionBudgetItem(ctx, workspace, filepath.ToSlash(rel), commit, id)
	})
}

func shipmentFileBudgets(shipmentID string, read func(string) (budgetItem, error)) ([]TaskFileBudget, error) {
	item, err := read(shipmentID)
	if err != nil {
		return nil, err
	}
	if item.location != "queue" && item.location != "archive" {
		reason, _ := item.fm["_corruption_reason"].(string)
		return nil, fmt.Errorf("shipment %s is %s %s", shipmentID, item.location, reason)
	}
	members := extractShipmentManifestIDs(item.fm)
	if len(members) == 0 {
		return nil, fmt.Errorf("shipment %s has no readable members", shipmentID)
	}
	var failures []error
	var results []TaskFileBudget
	tasks := 0
	for _, id := range members {
		if !safeBacklogID(id) {
			failures = append(failures, fmt.Errorf("member id %q is not a valid backlog id", id))
			continue
		}
		isTask := strings.HasSuffix(id, "-T") // Ship picks tasks by this suffix.
		if isTask {
			tasks++
		}
		item, err := read(id)
		if err != nil {
			failures = append(failures, err)
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "fail", Message: err.Error()})
			}
			continue
		}
		if item.location == "archive" && !isTask {
			continue
		}
		kind, _ := item.fm["artifact_type"].(string)
		if (item.location != "queue" && item.location != "archive") || kind == "" {
			reason, _ := item.fm["_corruption_reason"].(string)
			err := fmt.Errorf("member %s is missing or unreadable (%s) %s", id, item.location, reason)
			failures = append(failures, err)
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "fail", Message: err.Error()})
			}
			continue
		}
		if isTask != (kind == "task") {
			err := fmt.Errorf("member %s has artifact_type %q, which does not match its ID", id, kind)
			failures = append(failures, err)
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "fail", Message: err.Error()})
			}
			continue
		}
		if item.location == "archive" {
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "skipped", Message: "archived task"})
			}
			continue
		}
		if !isTask {
			continue
		}
		if status, _ := item.fm["status"].(string); completedTaskStatus(status) {
			results = append(results, TaskFileBudget{ID: id, Status: "skipped", Message: "completed task"})
			continue
		}
		paths, err := admitBudgetItem(item)
		result := TaskFileBudget{ID: id, Status: "pass", Paths: paths}
		if err != nil {
			result.Status, result.Message = "fail", err.Error()
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
		}
		results = append(results, result)
	}
	if tasks == 0 {
		failures = append(failures, fmt.Errorf("shipment %s has no task members", shipmentID))
	}
	return results, errors.Join(failures...)
}

func workingBudgetItem(storage, id string) (budgetItem, error) {
	location, file, fm, err := locateBudgetItem(storage, id)
	item := budgetItem{location: location, file: file, fm: fm}
	if err == nil && location == "queue" && strings.HasSuffix(id, "-T") && fm["artifact_type"] == "task" {
		item.raw, err = os.ReadFile(file)
		item.rawSet = err == nil
		if err != nil {
			err = fmt.Errorf("member %s is unreadable: %w", id, err)
		}
	}
	return item, err
}

func revisionBudgetItem(ctx context.Context, workspace, prefix, commit, id string) (budgetItem, error) {
	var selected budgetItem
	for _, location := range []string{"queue", "archive"} {
		rel := filepath.ToSlash(filepath.Join(prefix, location, id+".md"))
		oid, exists, err := budgetGitEntry(ctx, workspace, commit, rel, false)
		if err != nil {
			return budgetItem{}, fmt.Errorf("item %s at %s is unreadable: %w", id, commit, err)
		}
		if !exists {
			continue
		}
		if selected.location != "" {
			return budgetItem{}, fmt.Errorf("item %s exists in both queue/ and archive/ at %s (dual-homed state)", id, commit)
		}
		raw, err := budgetGitBlob(ctx, workspace, oid)
		if err != nil {
			return budgetItem{}, fmt.Errorf("item %s at %s is unreadable: %w", id, commit, err)
		}
		if !utf8.Valid(raw) || ExtractFrontmatterRawYAML(string(raw)) == nil {
			return budgetItem{}, fmt.Errorf("item %s at %s is unreadable: missing valid frontmatter or UTF-8", id, commit)
		}
		fm, _, err := parseMarkdownFrontmatterText(string(raw))
		if err != nil || len(fm) == 0 || fm["id"] != id {
			return budgetItem{}, fmt.Errorf("item %s at %s is unreadable: malformed frontmatter or mismatched ID", id, commit)
		}
		selected = budgetItem{location: location, file: rel, fm: fm, raw: raw, rawSet: true}
	}
	if selected.location == "" {
		return budgetItem{location: "missing", fm: map[string]any{}}, nil
	}
	return selected, nil
}

func budgetGitEntry(ctx context.Context, workspace, commit, rel string, directory bool) (string, bool, error) {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "--no-optional-locks", "--literal-pathspecs", "ls-tree", "-z", "--full-tree", commit, "--", rel},
		Dir: workspace, Env: SanitizedGitEnv(), WorkspaceRoot: workspace, MaxOutputBytes: 64 << 10,
	})
	if err != nil {
		return "", false, err
	}
	if result.ExitCode != 0 {
		return "", false, fmt.Errorf("git ls-tree: %s", strings.TrimSpace(string(result.Stderr)))
	}
	records := bytes.Split(bytes.TrimSuffix(result.Stdout, []byte{0}), []byte{0})
	if len(result.Stdout) == 0 {
		return "", false, nil
	}
	if len(records) != 1 {
		return "", false, errors.New("unexpected git ls-tree records")
	}
	metadata, name, ok := bytes.Cut(records[0], []byte{'\t'})
	fields := strings.Fields(string(metadata))
	if !ok || string(name) != rel || len(fields) != 3 {
		return "", false, errors.New("unexpected git ls-tree entry")
	}
	if directory && (fields[1] != "tree" || fields[0] != "040000") {
		return "", false, fmt.Errorf("%s is not a directory (%s %s)", rel, fields[0], fields[1])
	}
	if !directory && (fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755")) {
		return "", false, fmt.Errorf("%s is not a regular file (%s %s)", rel, fields[0], fields[1])
	}
	return fields[2], true, nil
}

func budgetGitBlob(ctx context.Context, workspace, oid string) ([]byte, error) {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "cat-file", "blob", oid},
		Dir: workspace, Env: SanitizedGitEnv(), WorkspaceRoot: workspace, MaxOutputBytes: 4 << 20,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git cat-file: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return result.Stdout, nil
}

// CheckTaskFileBudget admits a live task's working-tree record without requiring
// a shipment. Archived and completed tasks are reported as skipped.
func CheckTaskFileBudget(workspace, taskID string) (TaskFileBudget, error) {
	result := TaskFileBudget{ID: taskID}
	if !safeBacklogID(taskID) || !strings.HasSuffix(taskID, "-T") {
		return result, fmt.Errorf("task id %q is not a valid backlog task id", taskID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return result, fmt.Errorf("resolve backlog root: %w", err)
	}
	location, file, fm, err := locateBudgetItem(storage, taskID)
	if err != nil {
		return result, err
	}
	kind, _ := fm["artifact_type"].(string)
	if (location != "queue" && location != "archive") || kind == "" {
		reason, _ := fm["_corruption_reason"].(string)
		return result, fmt.Errorf("task %s is missing or unreadable (%s) %s", taskID, location, reason)
	}
	if kind != "task" {
		return result, fmt.Errorf("task %s has artifact_type %q, which does not match its ID", taskID, kind)
	}
	if location == "archive" {
		result.Status, result.Message = "skipped", "archived task"
		result.Paths = historicalTaskBudgetPaths(file)
		return result, nil
	}
	if status, _ := fm["status"].(string); completedTaskStatus(status) {
		result.Status, result.Message = "skipped", "completed task"
		result.Paths = historicalTaskBudgetPaths(file)
		return result, nil
	}
	result.Paths, err = admitTaskFile(file)
	if err != nil {
		return result, fmt.Errorf("%s: %w", taskID, err)
	}
	result.Status = "pass"
	return result, nil
}

// AdmitTaskFileBudget strictly admits a live task even when its status is historical.
func AdmitTaskFileBudget(workspace, taskID string) (TaskFileBudget, error) {
	result := TaskFileBudget{ID: taskID}
	if !safeBacklogID(taskID) || !strings.HasSuffix(taskID, "-T") {
		return result, fmt.Errorf("task id %q is not a valid backlog task id", taskID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return result, fmt.Errorf("resolve backlog root: %w", err)
	}
	item, err := workingBudgetItem(storage, taskID)
	if err != nil {
		return result, err
	}
	if item.location == "missing" || item.fm["artifact_type"] != "task" {
		return result, fmt.Errorf("task %s is missing or unreadable (%s)", taskID, item.location)
	}
	result.Paths, err = admitBudgetItem(item)
	if err != nil {
		return result, fmt.Errorf("%s: %w", taskID, err)
	}
	result.Status = "pass"
	return result, nil
}

// TaskRecordDigest fingerprints the live task record, including historical records.
func TaskRecordDigest(workspace, taskID string) (string, error) {
	if !safeBacklogID(taskID) || !strings.HasSuffix(taskID, "-T") {
		return "", fmt.Errorf("task id %q is not a valid backlog task id", taskID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return "", fmt.Errorf("resolve backlog root: %w", err)
	}
	item, err := workingBudgetItem(storage, taskID)
	if err != nil {
		return "", err
	}
	if item.location == "missing" || item.fm["artifact_type"] != "task" {
		return "", fmt.Errorf("task %s is missing or unreadable (%s)", taskID, item.location)
	}
	raw := item.raw
	if !item.rawSet {
		raw, err = os.ReadFile(item.file)
		if err != nil {
			return "", err
		}
	}
	return filebudget.RecordDigest(raw), nil
}

func historicalTaskBudgetPaths(file string) []string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	body, err := filebudget.Body(raw)
	if err != nil {
		return nil
	}
	paths, err := filebudget.Admit(body)
	if err == nil {
		return paths
	}
	paths, _ = filebudget.Parse(body)
	return paths
}

func completedTaskStatus(status string) bool {
	return status == "done" || status == "completed"
}

func locateBudgetItem(storage, id string) (string, string, map[string]any, error) {
	var selectedLocation, selectedFile string
	for _, location := range []string{"queue", "archive"} {
		dir := filepath.Join(storage, location)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", "", nil, fmt.Errorf("item %s: %s is unreadable: %w", id, dir, err)
		}
		if !info.IsDir() {
			return "", "", nil, fmt.Errorf("item %s: %s is unreadable: not a directory", id, dir)
		}
		candidate := filepath.Join(dir, id+".md")
		info, err = os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", "", nil, fmt.Errorf("item %s: %s is unreadable: %w", id, candidate, err)
		}
		if !info.Mode().IsRegular() && !backlogroot.IsSymlinkOrReparsePoint(candidate) {
			return "", "", nil, fmt.Errorf("item %s: %s is unreadable: not a regular file", id, candidate)
		}
		if selectedLocation != "" {
			return "", "", nil, fmt.Errorf("item %s exists in both queue/ and archive/ simultaneously (dual-homed state)", id)
		}
		selectedLocation, selectedFile = location, candidate
	}
	if selectedLocation == "" {
		return "missing", "", map[string]any{}, nil
	}
	location, file, fm := locateItemAt(selectedLocation, selectedFile, id)
	return location, file, fm, nil
}

// admitTaskFile reads the record the way Ship does, so both see the same budget.
func admitTaskFile(file string) ([]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read task record: %w", err)
	}
	body, err := filebudget.Body(raw)
	if err != nil {
		return nil, fmt.Errorf("read task body: %w", err)
	}
	return filebudget.Admit(body)
}

func admitBudgetItem(item budgetItem) ([]string, error) {
	if !item.rawSet {
		return admitTaskFile(item.file)
	}
	body, err := filebudget.Body(item.raw)
	if err != nil {
		return nil, fmt.Errorf("read task body: %w", err)
	}
	return filebudget.Admit(body)
}
