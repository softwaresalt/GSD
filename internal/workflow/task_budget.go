package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/session"
)

// AdmitTaskBudget applies live admission and intake provenance for a Ship task.
func AdmitTaskBudget(ctx context.Context, workspace, shipment, sessionID, task string) (gates.TaskFileBudget, error) {
	live, err := gates.CheckTaskFileBudget(workspace, task)
	if err != nil || live.Status != "skipped" {
		return live, err
	}
	lease, err := session.VerifyShip(ctx, workspace, shipment, sessionID)
	if err != nil {
		return live, fmt.Errorf("recorded intake base/admission unavailable for task %s: %w", task, err)
	}
	if lease.BaseSHA == "" {
		return live, fmt.Errorf("recorded intake base unavailable for task %s: Ship lease has no base SHA", task)
	}
	snapshot, err := session.ReadTaskAdmission(ctx, workspace, shipment, sessionID)
	if err != nil {
		return live, err
	}
	if snapshot == nil {
		return live, fmt.Errorf("recorded intake admission unavailable for task %s: snapshot missing", task)
	}
	strict := slices.Contains(snapshot.AdmittedTaskIDs, task)
	if digest, exists := snapshot.HistoricalTaskDigests[task]; !strict && exists {
		liveDigest, liveErr := gates.TaskRecordDigest(workspace, task)
		headDigest, headErr := TaskRecordDigest(workspace, task, "HEAD")
		if err := errors.Join(liveErr, headErr); err != nil {
			return live, err
		}
		strict = liveDigest != digest || headDigest != digest
	} else if !strict {
		strict = true
	}
	if strict {
		live, err = gates.AdmitTaskFileBudget(workspace, task)
		if err != nil {
			return live, fmt.Errorf("task %s working tree File Budget: %w", task, err)
		}
	}
	return live, nil
}

// TaskBudgetPaths compares admitted live paths with the committed ownership paths.
func TaskBudgetPaths(workspace, task string, live gates.TaskFileBudget) ([]string, error) {
	var owned []string
	var err error
	if live.Status == "pass" {
		owned, err = TaskAdmittedPaths(workspace, task, "HEAD")
	} else {
		owned, err = TaskOwnedPaths(workspace, task, "HEAD")
	}
	if err == nil && !slices.Equal(live.Paths, owned) {
		err = fmt.Errorf("task %s File Budget differs between working tree (%s) and HEAD (%s); commit the intended budget before selective verification",
			task, strings.Join(live.Paths, ", "), strings.Join(owned, ", "))
	}
	return owned, err
}

// TaskAdmissionPaths applies live and committed File Budget admission for Ship execution.
func TaskAdmissionPaths(ctx context.Context, workspace, shipment, sessionID, task string) ([]string, error) {
	live, err := AdmitTaskBudget(ctx, workspace, shipment, sessionID, task)
	if err != nil {
		return nil, err
	}
	return TaskBudgetPaths(workspace, task, live)
}
