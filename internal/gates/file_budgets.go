package gates

import (
	"errors"
	"fmt"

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
		return fmt.Errorf("shipment %s is %s", shipmentID, location)
	}
	members := extractShipmentManifestIDs(shipment)
	if len(members) == 0 {
		return fmt.Errorf("shipment %s has no readable members", shipmentID)
	}
	var failures []error
	for _, id := range members {
		if !safeBacklogID(id) {
			failures = append(failures, fmt.Errorf("member id %q is not a valid backlog id", id))
			continue
		}
		location, file, fm := LocateItemFile(storage, id)
		if location == "archive" {
			continue
		}
		kind, _ := fm["artifact_type"].(string)
		if location != "queue" || kind == "" {
			failures = append(failures, fmt.Errorf("member %s is missing or unreadable (%s)", id, location))
			continue
		}
		if kind != "task" {
			continue
		}
		_, body, err := ParseMarkdownFrontmatter(file)
		if err == nil {
			_, err = filebudget.Admit(body)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(failures...)
}
