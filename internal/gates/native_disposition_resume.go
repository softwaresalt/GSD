package gates

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// NativeDispositionState records the identity and lifecycle of a linked record.
type NativeDispositionState struct {
	Location               string `json:"location"`
	Status                 string `json:"status"`
	ArchivedStatus         string `json:"archived_status,omitempty"`
	ArchivedFrom           string `json:"archived_from,omitempty"`
	ContentSHA256          string `json:"content_sha256"`
	ReconcileContentSHA256 string `json:"reconcile_content_sha256"`
	RecordSHA256           string `json:"record_sha256"`
}

// PlannedRecordSHA256 returns the record digest captured when planning the disposition.
func (entry DeliberationDispositionEntry) PlannedRecordSHA256() string {
	return entry.plannedSHA256
}

// ObserveNativeDisposition reads a record and hashes its stable metadata and body.
func ObserveNativeDisposition(root, id string) (NativeDispositionState, error) {
	if !deliberationIDRe.MatchString(id) {
		return NativeDispositionState{}, fmt.Errorf("invalid deliberation ID %q", id)
	}
	location, file, metadata := LocateItemFile(root, id)
	if location != "queue" && location != "archive" {
		return NativeDispositionState{}, fmt.Errorf("deliberation %s is %s", id, location)
	}
	fields, body, err := ParseMarkdownFrontmatter(file)
	if err != nil || len(fields) == 0 {
		return NativeDispositionState{}, fmt.Errorf("cannot read deliberation %s: %v", id, err)
	}
	hashContent := func(fields map[string]any) (string, error) {
		payload, err := json.Marshal(struct {
			Fields map[string]any
			Body   string
		}{fields, body})
		return nativeDispositionSHA(payload), err
	}
	content, err := hashContent(dispositionStableFields(fields))
	if err != nil {
		return NativeDispositionState{}, err
	}
	reconcileContent, err := hashContent(dispositionReconcileFields(fields))
	if err != nil {
		return NativeDispositionState{}, err
	}
	record := sha256File(file)
	if record == "" {
		return NativeDispositionState{}, fmt.Errorf("cannot hash deliberation %s", id)
	}
	status, _ := metadata["status"].(string)
	archivedStatus, _ := metadata["archived_status"].(string)
	archivedFrom, _ := metadata["archived_from"].(string)
	return NativeDispositionState{
		Location: location, Status: status, ArchivedStatus: archivedStatus, ArchivedFrom: archivedFrom,
		ContentSHA256: content, ReconcileContentSHA256: reconcileContent, RecordSHA256: record,
	}, nil
}

// NativeDispositionStashSHA hashes both stash stores without writing to them.
func NativeDispositionStashSHA(root string) (string, error) {
	stash, err := dispositionStashBytes(root)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(stash)
	if err != nil {
		return "", err
	}
	return nativeDispositionSHA(payload), nil
}

func nativeDispositionSHA(payload []byte) string {
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

// ResumeNativeDisposition binds a pending operation to proven observed bytes.
// Only an in-flight item may be in an intermediate state.
func ResumeNativeDisposition(root string, entry DeliberationDispositionEntry, before, now NativeDispositionState, inFlight bool) (DeliberationDispositionEntry, bool, error) {
	entry.plannedSHA256 = now.RecordSHA256
	if before == now {
		return entry, false, nil
	}
	bad := func() (DeliberationDispositionEntry, bool, error) {
		return entry, false, fmt.Errorf("deliberation %s changed outside the recorded disposition", entry.DeliberationID)
	}
	sameContent := before.ContentSHA256 == now.ContentSHA256
	if entry.Action == "repair_archived_metadata" {
		sameContent = before.ReconcileContentSHA256 != "" && before.ReconcileContentSHA256 == now.ReconcileContentSHA256
	}
	if !inFlight || !sameContent {
		return bad()
	}
	target := nativeDispositionTarget(entry)
	if now.Location == "archive" && now.Status == "archived" && now.ArchivedStatus == target {
		provenance := before.ArchivedFrom
		if entry.Action == "transition_and_archive" {
			provenance = nativeDispositionQueuePath(root, entry.DeliberationID)
		}
		if normalizeNativeProvenance(now.ArchivedFrom) != normalizeNativeProvenance(provenance) {
			return bad()
		}
		entry.Location, entry.CurrentStatus, entry.ArchivedStatus = now.Location, now.Status, &target
		entry.TargetStatus, entry.Action = target, "applied_"+entry.Action
		return entry, true, nil
	}
	if entry.Action != "transition_and_archive" || now.ArchivedStatus != before.ArchivedStatus ||
		now.ArchivedFrom != before.ArchivedFrom {
		return bad()
	}
	if !(before.Status == "queued" && now.Location == "queue" && now.Status == "active") &&
		!(now.Status == target && (now.Location == "queue" || now.Location == "archive")) {
		return bad()
	}
	entry.Location, entry.CurrentStatus, entry.TargetStatus = now.Location, now.Status, target
	return entry, false, nil
}

func nativeDispositionTarget(entry DeliberationDispositionEntry) string {
	if entry.Action == "transition_and_archive" && TerminalDeliberationStatuses[entry.TargetStatus] {
		switch entry.CurrentStatus {
		case "done", "accepted", "rejected":
			return entry.CurrentStatus
		}
		return "done"
	}
	return entry.TargetStatus
}

func nativeDispositionQueuePath(root, id string) string {
	return filepath.ToSlash(filepath.Join(filepath.Base(root), "queue", id+".md"))
}

func normalizeNativeProvenance(path string) string {
	return strings.ReplaceAll(path, `\`, "/")
}
