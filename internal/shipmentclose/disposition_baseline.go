package shipmentclose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
)

// Keep the total post-child window bounded by the documented wrapper allowance.
const maxNativeDispositionSeconds = 300

// Supported backlog size for the baseline that is captured and verified around the irreversible shipment call.
//
// Cost model (measured by TestBaselineCaptureCostFitsTheSupportedBacklogMaximum on Windows with real-time
// antivirus scanning, the slowest platform seen): reading and hashing a protected file costs 0.65-0.8 ms and a
// byte about 2 ns, and the cost is linear in both. A close with n linked dispositions makes at most
// nativeBaselineCaptures(n) captures inside the nativeDispositionBudget window of 30+15n seconds, so the window
// allows 4s per capture at the supported 18 dispositions, where the window saturates. The maximum is sized so
// that one capture takes about half of that: 2500 files is about 2s and the 64 MiB byte bound adds about 0.1s.
// A backlog above either bound, or more dispositions than the window supports, is refused before any mutation
// with BACKLOG_SIZE_UNSUPPORTED; no timeout is raised and no verification is skipped. Archive or prune old
// protected records, or reduce the linked dispositions, to close.
const (
	MaxBaselineFiles = 2500
	MaxBaselineBytes = 64 << 20

	maxNativeDispositionCandidates = (maxNativeDispositionSeconds - 30) / 15

	// maxNativeAuditEntries bounds the audit, which records every linked deliberation whether or not it is
	// dispositioned. The audit reads the backlog once (itself bounded by MaxBaselineFiles/MaxBaselineBytes), so its
	// cost does not grow with the entry count; the cap keeps the persisted evidence proportionate.
	maxNativeAuditEntries = 64
)

// Tests lower these variables to exercise the refusal without building a backlog of the supported size.
var (
	maxBaselineFiles       = MaxBaselineFiles
	maxBaselineBytes int64 = MaxBaselineBytes
)

// nativeBaselineCaptures is the most baseline captures one close makes: the initialization capture, one more
// when the session finalization re-verifies the final state, and one after each of the four Backlogit runs per
// disposition (the stash-link query and up to three commands). Verifications between runs reuse a capture.
func nativeBaselineCaptures(candidates int) int { return 2 + 4*candidates + 1 }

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

func preflightNativeDispositions(ctx context.Context, root string, plan gates.DispositionPlanResult, members []string, pinnedSHA string) (nativePreflight, error) {
	// Reserve room for the durable progress and final disposition result.
	// The artifact set contributes only a fixed-size digest to the evidence.
	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return nativePreflight{}, err
	}
	reserve := 4*len(encoded) + 4096*len(plan.Entries)
	if reserve > MaxEvidenceJSONBytes/2 {
		return nativePreflight{}, backlogSizeUnsupported(
			"projected linked-disposition evidence budget is %d bytes; allowed maximum is %d bytes",
			reserve, MaxEvidenceJSONBytes/2,
		)
	}
	candidates := 0
	for _, entry := range plan.Entries {
		if nativeDispositionCandidate(entry) {
			candidates++
		}
	}
	if candidates > maxNativeDispositionCandidates {
		return nativePreflight{}, backlogSizeUnsupported("%d linked deliberations need a disposition; the supported maximum is %d", candidates, maxNativeDispositionCandidates)
	}
	// The post-close audit records every entry, retained ones included, so all of them are bounded.
	if len(plan.Entries) > maxNativeAuditEntries {
		return nativePreflight{}, backlogSizeUnsupported("%d linked deliberations need an audit entry; the supported maximum is %d", len(plan.Entries), maxNativeAuditEntries)
	}
	auditReserve, err := projectNativeDispositionAuditSize(ctx, root, plan)
	if err != nil {
		return nativePreflight{}, err
	}
	reserve += auditReserve
	if reserve > MaxEvidenceJSONBytes {
		return nativePreflight{}, backlogSizeUnsupported(
			"projected linked-disposition evidence budget is %d bytes; allowed maximum is %d bytes",
			reserve, MaxEvidenceJSONBytes,
		)
	}
	effects := nativeEffectIDs(plan, members)
	files, err := captureDispositionBaseline(ctx, root, effects, pinnedSHA)
	if err != nil {
		return nativePreflight{}, err
	}
	stash, err := gates.ObserveNativeStash(root, effects)
	if err != nil {
		return nativePreflight{}, err
	}
	return nativePreflight{
		OutsideSHA: dispositionOutsideShipmentSHA(files, plan.ShipmentID, members), Reserve: reserve, Stash: stash,
	}, nil
}

// nativePreflight is the pre-cascade observation that the post-cascade state is verified against.
type nativePreflight struct {
	OutsideSHA string
	Reserve    int
	Stash      gates.NativeStashObservation
}

// nativeEffectIDs lists the records whose state legitimately changes during the close: the shipment, its
// manifest members, and the linked deliberations.
func nativeEffectIDs(plan gates.DispositionPlanResult, members []string) []string {
	seen := map[string]bool{}
	ids := []string{}
	for _, id := range append(append([]string{plan.ShipmentID}, members...), plan.DeliberationIDs()...) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// Backlogit runtime state that the certified close build rewrites outside the protected records, observed by
// running move, archive and shipment ship against an isolated workspace: its SQLite cache with the WAL and
// shared-memory sidecars, the hook queue, and its lock directory. The per-item history logs/<id>.jsonl of the
// shipment, its members and the linked deliberations are also engine-written, so they are skipped for those
// IDs only. Every other file under the backlog root is a protected record and is bound by the baseline; the
// stash stores are bound by the stash observation instead. The bootstrap engine copy at the root is skipped by
// isEngineBootstrapBinary.
var (
	backlogEngineRuntimeFiles = map[string]bool{
		"backlogit.db": true, "backlogit.db-wal": true, "backlogit.db-shm": true, "hooks_queue.jsonl": true,
	}
	backlogEngineLockDir  = ".locks"
	backlogStashStoreFile = map[string]bool{"stash.jsonl": true, "archive/stash.jsonl": true}
)

const maxBaselineFileBytes = 16 << 20

// backlogSizeUnsupported is returned before any mutation when verifying the backlog would exceed the time
// budgets of the close.
func backlogSizeUnsupported(format string, args ...any) error {
	return fmt.Errorf("BACKLOG_SIZE_UNSUPPORTED: "+format, args...)
}

// captureDispositionBaseline binds every protected file under the backlog root to its digest.
func captureDispositionBaseline(ctx context.Context, root string, effects []string, pinnedSHA string) (map[string]string, error) {
	type pending struct {
		rel  string
		size int64
	}
	effectLogs := make(map[string]bool, len(effects))
	for _, id := range effects {
		effectLogs["logs/"+id+".jsonl"] = true
	}
	var found []pending
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if entry.IsDir() && rel == backlogEngineLockDir {
			return filepath.SkipDir
		}
		if backlogroot.IsSymlinkOrReparsePoint(path) {
			return fmt.Errorf("linked path in disposition baseline: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		if backlogEngineRuntimeFiles[rel] || backlogStashStoreFile[rel] || effectLogs[rel] {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			bootstrap, err := isEngineBootstrapBinary(path, rel, pinnedSHA)
			if err != nil {
				return err
			}
			if bootstrap {
				return nil
			}
		}
		if info.Size() > maxBaselineFileBytes {
			return backlogSizeUnsupported("%s holds %d bytes; the supported maximum for one protected file is %d", rel, info.Size(), maxBaselineFileBytes)
		}
		found = append(found, pending{rel, info.Size()})
		total += info.Size()
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read disposition baseline: %w", err)
	}
	if len(found) > maxBaselineFiles || total > maxBaselineBytes {
		return nil, backlogSizeUnsupported("the backlog has %d files and %d bytes to verify; the supported maximum is %d files and %d bytes",
			len(found), total, maxBaselineFiles, maxBaselineBytes)
	}
	contained, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open disposition baseline root: %w", err)
	}
	defer contained.Close()
	files := make(map[string]string, len(found))
	for _, file := range found {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		digest, err := hashContainedFile(contained, file.rel)
		if err != nil {
			return nil, fmt.Errorf("read disposition baseline %s: %w", file.rel, err)
		}
		files[file.rel] = digest
	}
	return files, nil
}

// isEngineBootstrapBinary recognizes the copy of the engine that Backlogit installs beside its data at init,
// by digest only: a certified close build or the workspace-pinned executable. It is an executable, not a
// protected record, and exceeds the per-record size bound; any other file named like it stays protected.
func isEngineBootstrapBinary(path, rel, pinnedSHA string) (bool, error) {
	if rel != "backlogit" && rel != "backlogit.exe" {
		return false, nil
	}
	return backlogexec.IsEngineBootstrapCopy(path, pinnedSHA)
}

func hashContainedFile(root *os.Root, rel string) (string, error) {
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxBaselineFileBytes+1))
	if err != nil {
		return "", err
	}
	if n > maxBaselineFileBytes {
		return "", backlogSizeUnsupported("%s grew beyond %d bytes while it was read", rel, maxBaselineFileBytes)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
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

// baselineCache reuses one capture while no Backlogit command has run since it was taken. The pair lock is
// held and nothing but this process reads in between, so a repeated capture of the same state is redundant.
type baselineCache struct {
	files map[string]string
	// pinnedSHA is the SHA-256 of the workspace-pinned certified executable the close runs.
	pinnedSHA string
}

func (c *baselineCache) store(files map[string]string) {
	if c != nil {
		c.files = maps.Clone(files)
	}
}

// invalidate must be called immediately before a Backlogit command runs.
func (c *baselineCache) invalidate() {
	if c != nil {
		c.files = nil
	}
}

func (c *baselineCache) capture(ctx context.Context, root string, effects []string) (map[string]string, error) {
	pinned := ""
	if c != nil {
		pinned = c.pinnedSHA
		if c.files != nil {
			return maps.Clone(c.files), nil
		}
	}
	files, err := captureDispositionBaseline(ctx, root, effects, pinned)
	if err == nil {
		c.store(files)
	}
	return files, err
}

func verifyDispositionBaseline(ctx context.Context, root string, effects []string, before, allowedID string, original gates.NativeDispositionState, cache *baselineCache) (string, error) {
	if before == "" {
		return "", fmt.Errorf("missing original disposition baseline")
	}
	after, err := cache.capture(ctx, root, effects)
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
