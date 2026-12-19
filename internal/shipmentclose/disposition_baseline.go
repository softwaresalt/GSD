package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

// Keep the total post-child window bounded by the documented wrapper allowance.
const maxNativeDispositionSeconds = 300

func nativeDispositionBudget(plan gates.DispositionPlanResult) time.Duration {
	seconds := 30
	for _, entry := range plan.Entries {
		if nativeDispositionCandidate(entry) {
			seconds += 15
			if seconds >= maxNativeDispositionSeconds {
				return maxNativeDispositionSeconds * time.Second
			}
		}
	}
	return time.Duration(seconds) * time.Second
}

func preflightNativeDispositions(ctx context.Context, root string, plan gates.DispositionPlanResult, members []string) (string, int, error) {
	files, err := captureDispositionBaseline(ctx, root)
	if err != nil {
		return "", 0, err
	}
	if _, err := gates.NativeDispositionStashSHA(root); err != nil {
		return "", 0, err
	}
	// Reserve room for the durable progress and final disposition result.
	// The artifact set contributes only a fixed-size digest to the evidence.
	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "", 0, err
	}
	reserve := 4*len(encoded) + 4096*len(plan.Entries)
	if reserve > MaxEvidenceJSONBytes/2 {
		return "", 0, fmt.Errorf("linked-disposition evidence budget exceeds %d bytes before archival", MaxEvidenceJSONBytes/2)
	}
	return dispositionOutsideShipmentSHA(files, plan.ShipmentID, members), reserve, nil
}

// The baseline covers Backlogit artifacts, not the engine's DB, logs, or locks.
// Stash JSONL is covered separately by the stash digest.
func captureDispositionBaseline(ctx context.Context, root string) (map[string]string, error) {
	files := make(map[string]string)
	for _, area := range []string{"queue", "archive"} {
		dir := filepath.Join(root, area)
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if path == dir && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if backlogroot.IsSymlinkOrReparsePoint(path) {
				return fmt.Errorf("linked path in disposition baseline: %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if filepath.ToSlash(rel) == "archive/stash.jsonl" {
				return nil
			}
			raw, _, err := ops.ReadContainedReviewFile(root, rel, 16<<20)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("read %s disposition baseline: %w", area, err)
		}
	}
	return files, nil
}

func dispositionBaselineSHA(files map[string]string) string {
	// encoding/json sorts string map keys and frames paths independently of
	// their contents, so this digest is independent of enumeration order.
	h := sha256.New()
	_ = json.NewEncoder(h).Encode(files)
	return hex.EncodeToString(h.Sum(nil))
}

func dispositionOutsideShipmentSHA(files map[string]string, shipment string, members []string) string {
	protected := make(map[string]string, len(files))
	for path, digest := range files {
		protected[path] = digest
	}
	for _, id := range append([]string{shipment}, members...) {
		delete(protected, "queue/"+id+".md")
		delete(protected, "archive/"+id+".md")
	}
	return dispositionBaselineSHA(protected)
}

func verifyDispositionBaseline(ctx context.Context, root, before, allowedID string, original gates.NativeDispositionState) (string, error) {
	if before == "" {
		return "", fmt.Errorf("missing original disposition baseline")
	}
	after, err := captureDispositionBaseline(ctx, root)
	if err != nil {
		return "", err
	}
	actual := dispositionBaselineSHA(after)
	if allowedID != "" {
		if original.RecordSHA256 == "" || (original.Location != "queue" && original.Location != "archive") {
			return "", fmt.Errorf("missing original disposition state for %s", allowedID)
		}
		delete(after, "queue/"+allowedID+".md")
		delete(after, "archive/"+allowedID+".md")
		after[original.Location+"/"+allowedID+".md"] = original.RecordSHA256
	}
	if dispositionBaselineSHA(after) != before {
		return "", fmt.Errorf("unexpected backlog artifact change during disposition")
	}
	return actual, nil
}
