package checkpoint

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	storeTargetPath    = "archive/checkpoints/old/session.json"
	storeAmendmentRel  = ".gsd/checkpoints/amendments/.backlogit/old/session.json.amendment.json"
	legacyAmendmentRel = ".backlogit/archive/checkpoint-amendments/old/session.json.amendment.json"
)

var storeTargetBytes = []byte("{\"schema_version\":1,\"status\":\"resolved\",\"resume_hint\":\"original\"}\n")

func amendStoreFixture(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	writeU8File(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(storeTargetPath)), storeTargetBytes)
	return ws
}

func storeAmendRequest(hint string) AmendRequest {
	return AmendRequest{
		TargetPath:   storeTargetPath,
		Overlay:      AmendmentOverlay{Status: "resolved", ResumeHint: hint},
		Actor:        "ship",
		Reason:       "recover terminal evidence",
		Assumptions:  []string{"target is authoritative"},
		Evidence:     "operator-reviewed repair",
		AppliedAtUTC: "2026-12-03T23:00:00Z",
		Apply:        true,
	}
}

func storeSupersede(hint string) AmendRequest {
	req := storeAmendRequest(hint)
	req.Reason = "supersede to " + hint
	req.Supersede = true
	return req
}

// seedLegacyAmendment writes a 1.0.0 record at the historical backlog location.
func seedLegacyAmendment(t *testing.T, ws, hint, supersedes string) []byte {
	t.Helper()
	record := AmendmentRecord{
		SchemaID: "checkpoint-amendment", SchemaVersion: "1.0.0",
		TargetPath: storeTargetPath, TargetSHA256: sha256Hex(storeTargetBytes),
		TargetRecordType: "checkpoint", SourceSchemaID: "gsd-checkpoint-v1",
		TargetCompatibilityView: "ARCHIVED_VALID",
		Overlay:                 AmendmentOverlay{Status: "resolved", ResumeHint: hint},
		Assumptions:             []string{"target is authoritative"}, Evidence: "operator-reviewed repair",
		Actor: "ship", AppliedAtUTC: "2026-12-03T23:00:00Z", Reason: "recover terminal evidence",
		SupersedesAmendmentSHA256: supersedes,
	}
	encoded, err := encodeAndValidateAmendment(ws, record)
	if err != nil {
		t.Fatal(err)
	}
	writeU8File(t, filepath.Join(ws, filepath.FromSlash(legacyAmendmentRel)), encoded)
	return encoded
}

func snapshotTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(dir, path)
		if entry.IsDir() {
			out[filepath.ToSlash(rel)+"/"] = "dir"
			return nil
		}
		out[filepath.ToSlash(rel)] = u8SHA256(readU8File(t, path))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertTreeUnchanged(t *testing.T, before map[string]string, dir string) {
	t.Helper()
	after := snapshotTree(t, dir)
	if len(before) != len(after) {
		t.Fatalf("backlog root changed: before=%v after=%v", before, after)
	}
	for name, sum := range before {
		if after[name] != sum {
			t.Fatalf("backlog root entry %q changed (before=%q after=%q)", name, sum, after[name])
		}
	}
}

// findStoredByHash locates a retained record by content hash anywhere under
// the workspace amendment store, independent of its generation file layout.
func findStoredByHash(t *testing.T, ws, sha string) string {
	t.Helper()
	var found string
	base := filepath.Join(ws, ".gsd", "checkpoints", "amendments")
	_ = filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		if u8SHA256(readU8File(t, path)) == sha {
			found = path
		}
		return nil
	})
	return found
}

func readStoreRecord(t *testing.T, ws string) (AmendmentRecord, []byte) {
	t.Helper()
	data := readU8File(t, filepath.Join(ws, filepath.FromSlash(storeAmendmentRel)))
	var record AmendmentRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	return record, data
}

func mustApply(t *testing.T, ws string, req AmendRequest) map[string]any {
	t.Helper()
	result := Amend(t.Context(), ws, req)
	if !result.OK {
		t.Fatalf("amend failed: %s", result.Message)
	}
	return result.Data
}

func TestAmendPublishesNewRecordsToWorkspaceStoreAndLeavesBacklogReadOnly(t *testing.T) {
	ws := amendStoreFixture(t)
	root := filepath.Join(ws, ".backlogit")
	before := snapshotTree(t, root)

	preview := storeAmendRequest("amended")
	preview.Apply, preview.Preview = false, true
	data := mustApply(t, ws, preview)
	if data["amendment_path"] != storeAmendmentRel {
		t.Fatalf("preview amendment_path = %v, want %s", data["amendment_path"], storeAmendmentRel)
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "checkpoints")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote the amendment store: %v", err)
	}

	data = mustApply(t, ws, storeAmendRequest("amended"))
	if data["amendment_path"] != storeAmendmentRel {
		t.Fatalf("apply amendment_path = %v, want %s", data["amendment_path"], storeAmendmentRel)
	}
	_, applied := readStoreRecord(t, ws)
	assertTreeUnchanged(t, before, root)

	if result := Amend(t.Context(), ws, storeAmendRequest("amended")); result.Outcome != OutcomeAmendNoop || result.Data["amendment_path"] != storeAmendmentRel {
		t.Fatalf("identical re-apply = %+v, want no-op at %s", result, storeAmendmentRel)
	}
	if _, again := readStoreRecord(t, ws); string(again) != string(applied) {
		t.Fatal("no-op rewrote the amendment")
	}
	assertTreeUnchanged(t, before, root)

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Records) != 1 || len(rep.Amendments) != 1 {
		t.Fatalf("scan of new store = %+v", rep)
	}
	if got := rep.Records[0]; got.AmendmentPath != storeAmendmentRel || got.CompatibilityState != CompatArchivedAmended || got.AmendmentSHA256 != sha256Hex(applied) {
		t.Fatalf("scan record projection = %+v", got)
	}
	if rep.Amendments[0].File != storeAmendmentRel || rep.Amendments[0].TargetPath != storeTargetPath {
		t.Fatalf("scan amendment result = %+v", rep.Amendments[0])
	}
}

func TestAmendHistoricalAmendmentIsReadOnlyReusedAndSupersededWithWorkspaceRelativePaths(t *testing.T) {
	ws := amendStoreFixture(t)
	root := filepath.Join(ws, ".backlogit")
	legacy := seedLegacyAmendment(t, ws, "amended", "")
	before := snapshotTree(t, root)

	preview := storeAmendRequest("amended")
	preview.Apply, preview.Preview = false, true
	data := mustApply(t, ws, preview)
	if data["amendment_path"] != legacyAmendmentRel || data["noop"] != true {
		t.Fatalf("historical preview = %+v, want no-op at %s", data, legacyAmendmentRel)
	}
	if result := Amend(t.Context(), ws, storeAmendRequest("amended")); result.Outcome != OutcomeAmendNoop || result.Data["amendment_path"] != legacyAmendmentRel {
		t.Fatalf("historical reuse = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "checkpoints")); !os.IsNotExist(err) {
		t.Fatalf("historical reuse created a workspace amendment: %v", err)
	}
	assertTreeUnchanged(t, before, root)

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Records) != 1 || len(rep.Amendments) != 1 {
		t.Fatalf("historical scan = %+v", rep)
	}
	if rep.Records[0].AmendmentPath != legacyAmendmentRel || rep.Amendments[0].File != legacyAmendmentRel || rep.Amendments[0].TargetPath != storeTargetPath {
		t.Fatalf("historical scan must report workspace-relative amendment paths and keep artifact IDs: %+v %+v", rep.Records[0], rep.Amendments[0])
	}

	if result := Amend(t.Context(), ws, storeAmendRequest("changed")); result.OK {
		t.Fatal("a different amendment replaced a historical one without --supersede")
	}
	data = mustApply(t, ws, storeSupersede("changed"))
	if data["amendment_path"] != storeAmendmentRel {
		t.Fatalf("supersession path = %v", data["amendment_path"])
	}
	record, raw := readStoreRecord(t, ws)
	if record.SchemaVersion != "1.0.0" || record.SupersedesAmendmentSHA256 != sha256Hex(legacy) || strings.Contains(string(raw), "historical_amendment_sha256") {
		t.Fatalf("supersession must stay schema 1.0.0 and name the historical hash: %s", raw)
	}
	assertTreeUnchanged(t, before, root)

	rep, err = Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Records) != 1 || rep.Records[0].AmendmentPath != storeAmendmentRel || rep.Records[0].AmendmentSHA256 != sha256Hex(raw) {
		t.Fatalf("superseded historical scan = %+v", rep)
	}
}

func TestAmendMultiGenerationRetainsImmutablePredecessorsAndFailsClosed(t *testing.T) {
	ws := amendStoreFixture(t)
	root := filepath.Join(ws, ".backlogit")
	before := snapshotTree(t, root)

	mustApply(t, ws, storeAmendRequest("one"))
	_, gen1 := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("two"))
	_, gen2 := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("three"))
	current, gen3 := readStoreRecord(t, ws)
	assertTreeUnchanged(t, before, root)

	if current.SupersedesAmendmentSHA256 != sha256Hex(gen2) {
		t.Fatalf("generation 3 supersedes %q, want %q", current.SupersedesAmendmentSHA256, sha256Hex(gen2))
	}
	gen1Path, gen2Path := findStoredByHash(t, ws, sha256Hex(gen1)), findStoredByHash(t, ws, sha256Hex(gen2))
	if gen1Path == "" || gen2Path == "" {
		t.Fatalf("superseded generations were not retained: gen1=%q gen2=%q", gen1Path, gen2Path)
	}
	for _, retained := range []string{gen1Path, gen2Path} {
		if rel, _ := filepath.Rel(ws, retained); !strings.HasPrefix(filepath.ToSlash(rel), ".gsd/checkpoints/amendments/") {
			t.Fatalf("retained generation outside the workspace store: %s", rel)
		}
	}
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() != 0 || len(rep.Records) != 1 || rep.Records[0].AmendmentSHA256 != sha256Hex(gen3) {
		t.Fatalf("intact multi-generation chain must scan clean and project the latest: %+v %v", rep, err)
	}
	if result := Amend(t.Context(), ws, storeSupersede("three")); result.Outcome != OutcomeAmendNoop {
		t.Fatalf("re-applying the current generation must be a no-op: %+v", result)
	}

	previewNext := storeSupersede("four")
	previewNext.Apply, previewNext.Preview, previewNext.Supersede = false, true, false
	matching := storeSupersede("three")
	matching.Apply, matching.Preview, matching.Supersede = false, true, false
	if result := Amend(t.Context(), ws, matching); !result.OK || result.Data["noop"] != true {
		t.Fatalf("preview of the matching current generation on an intact chain must be an OK no-op: %+v", result)
	}
	assertBroken := func(label string) {
		t.Helper()
		rep, err := Scan(ws)
		if err == nil && rep.ExitCode() == 0 {
			t.Fatalf("%s: scan accepted a broken supersession chain: %+v", label, rep)
		}
		if result := Amend(t.Context(), ws, storeSupersede("four")); result.OK {
			t.Fatalf("%s: supersede accepted a broken predecessor chain", label)
		}
		if result := Amend(t.Context(), ws, previewNext); result.OK {
			t.Fatalf("%s: preview accepted a broken predecessor chain", label)
		}
		if result := Amend(t.Context(), ws, matching); result.OK {
			t.Fatalf("%s: preview of the current generation accepted a broken predecessor chain", label)
		}
	}

	retainedBytes := map[string][]byte{gen1Path: gen1, gen2Path: gen2}
	for retained, original := range retainedBytes {
		label := filepath.Base(filepath.Dir(retained)) + "/" + filepath.Base(retained)
		if err := os.Remove(retained); err != nil {
			t.Fatal(err)
		}
		assertBroken("missing " + label)
		writeU8File(t, retained, append(append([]byte(nil), original...), ' '))
		assertBroken("changed " + label)
		writeU8File(t, retained, original)
	}
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("restored chain must scan clean again: %+v %v", rep, err)
	}

	fabricated := current
	fabricated.SupersedesAmendmentSHA256 = sha256Hex([]byte("never retained"))
	encoded, err := encodeAndValidateAmendment(ws, fabricated)
	if err != nil {
		t.Fatal(err)
	}
	writeU8File(t, filepath.Join(ws, filepath.FromSlash(storeAmendmentRel)), encoded)
	assertBroken("fabricated supersession hash")
}

func TestAmendCurrentRecordMustAnchorExistingHistoricalAmendment(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("fresh"))
	seedLegacyAmendment(t, ws, "late-historical", "")
	rep, err := Scan(ws)
	if err == nil && rep.ExitCode() == 0 {
		t.Fatalf("a current record ignoring a historical amendment must fail closed: %+v", rep)
	}
	if result := Amend(t.Context(), ws, storeSupersede("next")); result.OK {
		t.Fatal("supersede accepted a current record that does not anchor the historical amendment")
	}
}

func TestAmendLegacyOnlyRecordWithDanglingSupersessionStaysReadable(t *testing.T) {
	ws := amendStoreFixture(t)
	seedLegacyAmendment(t, ws, "amended", sha256Hex([]byte("overwritten in place by an older build")))
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() != 0 || len(rep.Records) != 1 || rep.Records[0].AmendmentPath != legacyAmendmentRel {
		t.Fatalf("legacy-only history must stay readable: %+v %v", rep, err)
	}
}

func TestAmendStoreIsolatesCustomBacklogRootAndRejectsRootDrift(t *testing.T) {
	ws := t.TempDir()
	writeU8File(t, filepath.Join(ws, ".backlog", filepath.FromSlash(storeTargetPath)), storeTargetBytes)
	data := mustApply(t, ws, storeAmendRequest("custom"))
	wantRel := ".gsd/checkpoints/amendments/.backlog/old/session.json.amendment.json"
	if data["amendment_path"] != wantRel {
		t.Fatalf("custom root amendment_path = %v, want %s", data["amendment_path"], wantRel)
	}
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 || rep.Records[0].AmendmentPath != wantRel {
		t.Fatalf("custom root scan = %+v %v", rep, err)
	}

	writeU8File(t, filepath.Join(ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: \"backlogit\"\n  directory: \".backlogit\"\n"))
	if result := Amend(t.Context(), ws, storeSupersede("drift")); result.OK {
		t.Fatal("amend accepted a backlog root that differs from the established root")
	}
	if _, err := Scan(ws); err == nil {
		t.Fatal("scan accepted a backlog root that differs from the established root")
	}
}

func TestAmendChainAnchoredOnHistoricalAcrossGenerationsFailsClosed(t *testing.T) {
	ws := amendStoreFixture(t)
	legacy := seedLegacyAmendment(t, ws, "historical", "")
	mustApply(t, ws, storeSupersede("one"))
	_, gen1 := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("two"))
	mustApply(t, ws, storeSupersede("three"))
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("legacy-anchored multi-generation chain must scan clean: %+v %v", rep, err)
	}
	assertBroken := func(label string) {
		t.Helper()
		if rep, err := Scan(ws); err == nil && rep.ExitCode() == 0 {
			t.Fatalf("%s: scan accepted a broken chain: %+v", label, rep)
		}
		if result := Amend(t.Context(), ws, storeSupersede("four")); result.OK {
			t.Fatalf("%s: supersede accepted a broken chain", label)
		}
	}

	legacyAbs := filepath.Join(ws, filepath.FromSlash(legacyAmendmentRel))
	writeU8File(t, legacyAbs, []byte(strings.Replace(string(legacy), "historical", "rewritten", 1)))
	assertBroken("changed historical record")
	writeU8File(t, legacyAbs, legacy)

	retained := findStoredByHash(t, ws, sha256Hex(gen1))
	if retained == "" {
		t.Fatal("generation 1 was not retained")
	}
	var forged AmendmentRecord
	if err := json.Unmarshal(gen1, &forged); err != nil {
		t.Fatal(err)
	}
	forged.TargetPath = "archive/checkpoints/other/session.json"
	encoded, err := encodeAndValidateAmendment(ws, forged)
	if err != nil {
		t.Fatal(err)
	}
	wrongTarget := filepath.Join(filepath.Dir(retained), sha256Hex(encoded)+".amendment.json")
	writeU8File(t, wrongTarget, encoded)
	if err := os.Remove(retained); err != nil {
		t.Fatal(err)
	}
	assertBroken("missing predecessor despite a forged stand-in for another target")
	_ = os.Remove(wrongTarget)
	writeU8File(t, retained, gen1)
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("restored chain must scan clean: %+v %v", rep, err)
	}
}

func TestAmendCurrentMustBeTheHeadOfRetainedHistory(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("A"))
	_, genA := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("B"))
	_, genB := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("C"))
	_, genC := readStoreRecord(t, ws)

	// An interrupted publication may leave a retained copy of the current bytes.
	interrupted := filepath.Join(filepath.Dir(findStoredByHash(t, ws, sha256Hex(genA))), sha256Hex(genC)+".amendment.json")
	writeU8File(t, interrupted, genC)
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("a retained copy of the current record must stay tolerated: %+v %v", rep, err)
	}
	if err := os.Remove(interrupted); err != nil {
		t.Fatal(err)
	}

	currentAbs := filepath.Join(ws, filepath.FromSlash(storeAmendmentRel))
	writeU8File(t, currentAbs, genA)
	rep, err := Scan(ws)
	if err == nil && (rep.ExitCode() == 0 || (len(rep.Records) == 1 && rep.Records[0].CompatibilityState == CompatArchivedAmended)) {
		t.Fatalf("a current record rolled back behind retained history was accepted: %+v", rep)
	}
	if result := Amend(t.Context(), ws, storeSupersede("fork")); result.OK {
		t.Fatal("supersede forked history from a rolled-back current record")
	}
	writeU8File(t, currentAbs, genB)
	// Retained generation C (the newer head) sits ahead of the rolled-back current B.
	writeU8File(t, interrupted, genC)
	if rep, err := Scan(ws); err == nil && rep.ExitCode() == 0 {
		t.Fatalf("a current record behind retained generation C was accepted: %+v", rep)
	}
}

func TestScanCorruptRetainedHistoryStillWithholdsHistoricalProjection(t *testing.T) {
	ws := amendStoreFixture(t)
	seedLegacyAmendment(t, ws, "historical", "")
	mustApply(t, ws, storeSupersede("one"))
	_, genOne := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("two"))
	if err := os.Remove(filepath.Join(ws, filepath.FromSlash(storeAmendmentRel))); err != nil {
		t.Fatal(err)
	}
	writeU8File(t, findStoredByHash(t, ws, sha256Hex(genOne)), []byte("{corrupt"))
	rep, err := Scan(ws)
	if err == nil && (rep.ExitCode() == 0 || (len(rep.Records) == 1 && (rep.Records[0].CompatibilityState == CompatArchivedAmended || rep.Records[0].AmendmentPath != ""))) {
		t.Fatalf("corrupt retained history re-enabled the historical projection: %+v", rep)
	}
}

func TestAmendCRLFRecordSupersessionRetainsExactBytes(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("lf"))
	record, lf := readStoreRecord(t, ws)
	crlf := []byte(strings.ReplaceAll(string(lf), "\n", "\r\n"))
	if _, err := decodeAndValidateAmendment(ws, storeTargetPath, crlf); err != nil {
		t.Skipf("a CRLF amendment is not a valid record, so it cannot be superseded: %v", err)
	}
	_ = record
	writeU8File(t, filepath.Join(ws, filepath.FromSlash(storeAmendmentRel)), crlf)
	mustApply(t, ws, storeSupersede("next"))
	retained := findStoredByHash(t, ws, sha256Hex(crlf))
	if retained == "" {
		t.Fatal("the CRLF predecessor was not retained under its original digest")
	}
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("CRLF predecessor chain must scan clean: %+v %v", rep, err)
	}
}

func TestAmendRetainedHeadCopyMustBeByteIdenticalToTheHead(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("A"))
	mustApply(t, ws, storeSupersede("B"))
	_, head := readStoreRecord(t, ws)
	copyPath := filepath.Join(filepath.Dir(findStoredByHash(t, ws, sha256Hex(readStoreGeneration(t, ws, "A")))), sha256Hex(head)+".amendment.json")
	writeU8File(t, copyPath, []byte("{corrupt"))

	rep, err := Scan(ws)
	if err == nil && (rep.ExitCode() == 0 || (len(rep.Records) == 1 && rep.Records[0].CompatibilityState == CompatArchivedAmended)) {
		t.Fatalf("a corrupt retained copy of the head was accepted or still projected: %+v", rep)
	}
	identical := storeSupersede("B")
	identical.Reason = "supersede to B"
	if result := Amend(t.Context(), ws, identical); result.OK {
		t.Fatal("an identical apply accepted a corrupt retained copy of the head")
	}
	preview := identical
	preview.Apply, preview.Preview, preview.Supersede = false, true, false
	if result := Amend(t.Context(), ws, preview); result.OK {
		t.Fatal("preview accepted a corrupt retained copy of the head")
	}
	writeU8File(t, copyPath, head)
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("an identical retained copy of the head must stay tolerated: %+v %v", rep, err)
	}
}

// readStoreGeneration returns the bytes of the retained generation whose overlay hint is hint.
func readStoreGeneration(t *testing.T, ws, hint string) []byte {
	t.Helper()
	var found []byte
	_ = filepath.WalkDir(filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations"), func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		data := readU8File(t, path)
		var record AmendmentRecord
		if json.Unmarshal(data, &record) == nil && record.Overlay.ResumeHint == hint {
			found = data
		}
		return nil
	})
	if found == nil {
		t.Fatalf("no retained generation with hint %q", hint)
	}
	return found
}

func TestAmendEveryRetainedFileIsVerifiedAgainstItsFilenameDigest(t *testing.T) {
	ws := amendStoreFixture(t)
	legacy := seedLegacyAmendment(t, ws, "historical", "")
	mustApply(t, ws, storeSupersede("one"))
	dir := filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations", ".backlogit", "old", "session.json")
	duplicate := filepath.Join(dir, sha256Hex(legacy)+".amendment.json")
	writeU8File(t, duplicate, []byte("{corrupt"))

	rep, err := Scan(ws)
	if err == nil && (rep.ExitCode() == 0 || (len(rep.Records) == 1 && rep.Records[0].CompatibilityState == CompatArchivedAmended)) {
		t.Fatalf("a corrupt retained duplicate of the historical record was accepted or projected: %+v", rep)
	}
	identical := storeSupersede("one")
	identical.Reason = "supersede to one"
	if result := Amend(t.Context(), ws, identical); result.OK {
		t.Fatal("identical apply accepted a corrupt retained duplicate of the historical record")
	}
	writeU8File(t, duplicate, legacy)
	if rep, err := Scan(ws); err != nil || rep.ExitCode() != 0 {
		t.Fatalf("an intact retained duplicate of the historical record must be tolerated: %+v %v", rep, err)
	}
}

func TestScanMalformedRetainedFilenameStillWithholdsHistoricalProjection(t *testing.T) {
	ws := amendStoreFixture(t)
	seedLegacyAmendment(t, ws, "historical", "")
	writeU8File(t, filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations", ".backlogit", "old", "session.json", "bad.amendment.json"), []byte("{}"))
	rep, err := Scan(ws)
	if err == nil && (rep.ExitCode() == 0 || (len(rep.Records) == 1 && (rep.Records[0].CompatibilityState == CompatArchivedAmended || rep.Records[0].AmendmentPath != ""))) {
		t.Fatalf("a malformed retained file beside a missing head re-enabled the historical projection: %+v", rep)
	}
}

func TestAmendRefusesWhenRetainedDirectoryHoldsAnyJSONFile(t *testing.T) {
	ws := amendStoreFixture(t)
	seedLegacyAmendment(t, ws, "historical", "")
	writeU8File(t, filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations", ".backlogit", "old", "session.json", "bad.json"), []byte("{}"))
	reuse := storeAmendRequest("historical")
	if result := Amend(t.Context(), ws, reuse); result.OK {
		t.Fatal("apply reused the historical amendment beside malformed retained history")
	}
	preview := reuse
	preview.Apply, preview.Preview = false, true
	if result := Amend(t.Context(), ws, preview); result.OK {
		t.Fatal("preview reused the historical amendment beside malformed retained history")
	}
	if result := Amend(t.Context(), ws, storeSupersede("fresh")); result.OK {
		t.Fatal("supersede created a fresh chain beside malformed retained history")
	}
}

func TestScanRetriesTransientAmendmentBlocks(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("A"))
	_, genA := readStoreRecord(t, ws)
	mustApply(t, ws, storeSupersede("B"))
	retained := findStoredByHash(t, ws, sha256Hex(genA))

	originalHook := testHookBeforeScanStoreOpen
	t.Cleanup(func() { testHookBeforeScanStoreOpen = originalHook })
	opened := 0
	testHookBeforeScanStoreOpen = func(dir string) {
		if !strings.Contains(filepath.ToSlash(dir), ".gsd/checkpoints/amendments") {
			return
		}
		opened++
		switch opened {
		case 1: // first attempt: a writer's predecessor is momentarily absent
			_ = os.Remove(retained)
		case 3: // retry: the writer has finished
			writeU8File(t, retained, genA)
		}
	}
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() != 0 || opened < 3 {
		t.Fatalf("a transient writer state must be retried, not reported as blocking: opened=%d %+v %v", opened, rep, err)
	}
}

func TestAmendFailedSupersessionLeavesNoRetainedGeneration(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("one"))
	_, predecessor := readStoreRecord(t, ws)
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(storeTargetPath))

	originalHook := testHookBeforeAmendPublication
	t.Cleanup(func() { testHookBeforeAmendPublication = originalHook })
	changed := false
	testHookBeforeAmendPublication = func() {
		if !changed {
			changed = true
			writeU8File(t, targetAbs, []byte("{\"schema_version\":1,\"status\":\"resolved\",\"resume_hint\":\"changed\"}\n"))
		}
	}
	if result := Amend(t.Context(), ws, storeSupersede("two")); result.OK || !changed {
		t.Fatalf("supersession succeeded after the guarded target changed: %+v", result)
	}
	if _, now := readStoreRecord(t, ws); string(now) != string(predecessor) {
		t.Fatal("failed supersession changed the current amendment")
	}
	retained := 0
	_ = filepath.WalkDir(filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations"), func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr == nil && !entry.IsDir() {
			retained++
		}
		return nil
	})
	if retained != 0 {
		t.Fatalf("a failed supersession left %d retained generation file(s) outside its transaction", retained)
	}
}

func TestScanSnapshotToleratesSupersessionsBetweenStoreReads(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("A"))
	mustApply(t, ws, storeSupersede("B"))

	originalHook := testHookBeforeScanStoreOpen
	t.Cleanup(func() { testHookBeforeScanStoreOpen = originalHook })
	opened, fired := 0, false
	testHookBeforeScanStoreOpen = func(dir string) {
		slash := filepath.ToSlash(dir)
		if !strings.Contains(slash, ".gsd/checkpoints/amendments") {
			return
		}
		opened++
		if opened == 2 && !fired {
			fired = true
			mustApply(t, ws, storeSupersede("C"))
			mustApply(t, ws, storeSupersede("D"))
		}
	}
	rep, err := Scan(ws)
	if err != nil || !fired || rep.ExitCode() != 0 {
		t.Fatalf("supersessions between the current and generation store reads must not false-block: fired=%v %+v %v", fired, rep, err)
	}
}

func TestAmendRejectsDisagreeingConfiguredRoots(t *testing.T) {
	ws := t.TempDir()
	writeU8File(t, filepath.Join(ws, ".backlog", filepath.FromSlash(storeTargetPath)), storeTargetBytes)
	mustApply(t, ws, storeAmendRequest("one"))
	// The resolved root agrees with the registry, but the config names another.
	writeU8File(t, filepath.Join(ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: \"backlogit\"\n  directory: \".backlogit\"\n"))
	writeU8File(t, filepath.Join(ws, ".gsd", "backlog-registry.yaml"), []byte("tool_name: \"backlogit\"\ndirectory: \".backlog\"\n"))
	if _, err := Scan(ws); err == nil {
		t.Fatal("scan accepted config and registry naming different backlog roots")
	}
	if result := Amend(t.Context(), ws, storeSupersede("two")); result.OK {
		t.Fatal("amend accepted config and registry naming different backlog roots")
	}
}

func TestAmendChainRequiresPredecessorTargetIdentity(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("one"))
	_, gen1Bytes := readStoreRecord(t, ws)
	var forged AmendmentRecord
	if err := json.Unmarshal(gen1Bytes, &forged); err != nil {
		t.Fatal(err)
	}
	forged.TargetSHA256 = sha256Hex([]byte("a different archived target"))
	forgedBytes, err := encodeAndValidateAmendment(ws, forged)
	if err != nil {
		t.Fatal(err)
	}
	retained := filepath.Join(ws, ".gsd", "checkpoints", "amendments", "generations", ".backlogit", "old", "session.json", sha256Hex(forgedBytes)+".amendment.json")
	writeU8File(t, retained, forgedBytes)
	current := forged
	current.TargetSHA256 = sha256Hex(storeTargetBytes)
	current.Overlay.ResumeHint = "two"
	current.SupersedesAmendmentSHA256 = sha256Hex(forgedBytes)
	currentBytes, err := encodeAndValidateAmendment(ws, current)
	if err != nil {
		t.Fatal(err)
	}
	writeU8File(t, filepath.Join(ws, filepath.FromSlash(storeAmendmentRel)), currentBytes)
	if rep, err := Scan(ws); err == nil && rep.ExitCode() == 0 {
		t.Fatalf("a predecessor bound to a different target digest was accepted: %+v", rep)
	}
	if result := Amend(t.Context(), ws, storeSupersede("three")); result.OK {
		t.Fatal("supersede accepted a predecessor bound to a different target digest")
	}
}

func TestAmendRetainedHistoryRequiresCurrentRecord(t *testing.T) {
	ws := amendStoreFixture(t)
	mustApply(t, ws, storeAmendRequest("one"))
	mustApply(t, ws, storeSupersede("two"))
	if err := os.Remove(filepath.Join(ws, filepath.FromSlash(storeAmendmentRel))); err != nil {
		t.Fatal(err)
	}
	rep, err := Scan(ws)
	if err == nil && rep.ExitCode() == 0 {
		t.Fatalf("retained history without a current record was accepted: %+v", rep)
	}
	if err == nil && len(rep.Records) == 1 && rep.Records[0].CompatibilityState == CompatArchivedAmended {
		t.Fatalf("scan projected an amendment from leftover history: %+v", rep.Records[0])
	}
	if result := Amend(t.Context(), ws, storeAmendRequest("fresh")); result.OK {
		t.Fatal("apply started a new chain beside retained history")
	}
	preview := storeAmendRequest("fresh")
	preview.Apply, preview.Preview = false, true
	if result := Amend(t.Context(), ws, preview); result.OK {
		t.Fatal("preview started a new chain beside retained history")
	}
}

func TestScanWithholdsHistoricalProjectionWhenCurrentRecordIsInvalid(t *testing.T) {
	ws := amendStoreFixture(t)
	seedLegacyAmendment(t, ws, "historical", "")
	writeU8File(t, filepath.Join(ws, filepath.FromSlash(storeAmendmentRel)), []byte("{not json"))
	rep, err := Scan(ws)
	if err == nil && rep.ExitCode() == 0 {
		t.Fatalf("an invalid current amendment was accepted: %+v", rep)
	}
	if err == nil && len(rep.Records) == 1 && (rep.Records[0].CompatibilityState == CompatArchivedAmended || rep.Records[0].AmendmentPath != "") {
		t.Fatalf("scan advertised the historical amendment although the current file is invalid: %+v", rep.Records[0])
	}
}

func TestScanReportsMisplacedHistoricalStoreFilesWorkspaceRelative(t *testing.T) {
	ws := amendStoreFixture(t)
	writeU8File(t, filepath.Join(ws, ".backlogit", "archive", "checkpoint-amendments", "bad.json"), []byte("{}"))
	const want = ".backlogit/archive/checkpoint-amendments/bad.json"
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() == 0 {
		t.Fatalf("a misplaced historical-store file must block: %+v %v", rep, err)
	}
	foundResult, foundBlocking := false, false
	for _, result := range rep.Amendments {
		foundResult = foundResult || result.File == want
	}
	for _, file := range rep.Blocking.Files {
		foundBlocking = foundBlocking || file == want
	}
	if !foundResult || !foundBlocking {
		t.Fatalf("misplaced file must be reported as %s (result=%v blocking=%v): %+v", want, foundResult, foundBlocking, rep)
	}
}
