package gates

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/filebudget"
)

// CheckShipmentFileBudgets admits the File Budget of every queued task member of
// shipmentID. It reads the working tree, so tasks not yet committed are included.
func CheckShipmentFileBudgets(workspace, shipmentID string) error {
	if !safeBacklogID(shipmentID) {
		return fmt.Errorf("shipment id %q is not a valid backlog id", shipmentID)
	}
	storage, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return fmt.Errorf("resolve backlog root: %w", err)
	}
	location, _, shipment := LocateItemFile(storage, shipmentID)
	if location != "queue" && location != "archive" {
		reason, _ := shipment["_corruption_reason"].(string)
		return fmt.Errorf("shipment %s is %s %s", shipmentID, location, reason)
	}
	members := extractShipmentManifestIDs(shipment)
	if len(members) == 0 {
		return fmt.Errorf("shipment %s has no readable members", shipmentID)
	}
	var failures []error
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
		location, file, fm := LocateItemFile(storage, id)
		if location == "archive" {
			continue
		}
		kind, _ := fm["artifact_type"].(string)
		if location != "queue" || kind == "" {
			reason, _ := fm["_corruption_reason"].(string)
			failures = append(failures, fmt.Errorf("member %s is missing or unreadable (%s) %s", id, location, reason))
			continue
		}
		if isTask != (kind == "task") {
			failures = append(failures, fmt.Errorf("member %s has artifact_type %q, which does not match its ID", id, kind))
			continue
		}
		if !isTask {
			continue
		}
		if err := admitTaskFile(file); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
		}
	}
	if tasks == 0 {
		failures = append(failures, fmt.Errorf("shipment %s has no task members", shipmentID))
	}
	return errors.Join(failures...)
}

// admitTaskFile reads the record the way Ship does, so both see the same budget.
func admitTaskFile(file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	body, err := filebudget.Body(raw)
	if err != nil {
		return err
	}
	_, err = filebudget.Admit(body)
	return err
}
