package gates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/filebudget"
)

// TaskFileBudget is the working-tree admission result for one task.
type TaskFileBudget struct {
	ID      string   `json:"id,omitempty"`
	Status  string   `json:"status"`
	Paths   []string `json:"paths,omitempty"`
	Message string   `json:"message,omitempty"`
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
	location, _, shipment, err := locateBudgetItem(storage, shipmentID)
	if err != nil {
		return nil, err
	}
	if location != "queue" && location != "archive" {
		reason, _ := shipment["_corruption_reason"].(string)
		return nil, fmt.Errorf("shipment %s is %s %s", shipmentID, location, reason)
	}
	members := extractShipmentManifestIDs(shipment)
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
		location, file, fm, err := locateBudgetItem(storage, id)
		if err != nil {
			failures = append(failures, err)
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "fail", Message: err.Error()})
			}
			continue
		}
		if location == "archive" {
			if isTask {
				results = append(results, TaskFileBudget{ID: id, Status: "skipped", Message: "archived task"})
			}
			continue
		}
		kind, _ := fm["artifact_type"].(string)
		if location != "queue" || kind == "" {
			reason, _ := fm["_corruption_reason"].(string)
			err := fmt.Errorf("member %s is missing or unreadable (%s) %s", id, location, reason)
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
		if !isTask {
			continue
		}
		if status, _ := fm["status"].(string); completedTaskStatus(status) {
			results = append(results, TaskFileBudget{ID: id, Status: "skipped", Message: "completed task"})
			continue
		}
		paths, err := admitTaskFile(file)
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
	if location == "archive" {
		result.Status, result.Message = "skipped", "archived task"
		return result, nil
	}
	kind, _ := fm["artifact_type"].(string)
	if location != "queue" || kind == "" {
		reason, _ := fm["_corruption_reason"].(string)
		return result, fmt.Errorf("task %s is missing or unreadable (%s) %s", taskID, location, reason)
	}
	if kind != "task" {
		return result, fmt.Errorf("task %s has artifact_type %q, which does not match its ID", taskID, kind)
	}
	if status, _ := fm["status"].(string); completedTaskStatus(status) {
		result.Status, result.Message = "skipped", "completed task"
		return result, nil
	}
	result.Paths, err = admitTaskFile(file)
	if err != nil {
		return result, fmt.Errorf("%s: %w", taskID, err)
	}
	result.Status = "pass"
	return result, nil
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
