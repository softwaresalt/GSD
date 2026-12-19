package checkpoint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewFixArchiveDefaultOnlyExemptsHistoricalContent(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit", "archive", "checkpoints")
	writeAt(t, filepath.Join(root, "malformed.json"), `{"schema_version":1,"status":`)
	writeAt(t, filepath.Join(root, "oversized.json"), strings.Repeat("x", int(scanLimits.MaxBytes)+1))

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	find := func(path string) RecordResult {
		for _, result := range rep.Records {
			if result.File == path {
				return result
			}
		}
		t.Fatalf("missing %s in %+v", path, rep.Records)
		return RecordResult{}
	}
	if find("archive/checkpoints/malformed.json").Blocking {
		t.Fatal("historical content malformation blocked in default archive mode")
	}
	if !find("archive/checkpoints/oversized.json").Blocking {
		t.Fatal("oversized archive record was silently downgraded")
	}
	if rep.ExitCode() != ScanExitBlocking {
		t.Fatalf("forced archive read failure must remain blocking: %+v", rep)
	}
}

func TestReviewFixStoreIdentityCannotChangeDuringEnumeration(t *testing.T) {
	ws := t.TempDir()
	store := filepath.Join(ws, ".backlogit", "checkpoints")
	writeAt(t, filepath.Join(store, "old.json"), `{"schema_version":1,"status":"resolved","resume_hint":"h"}`)
	checkedIdentity, err := directoryIdentityFromPath(store)
	if err != nil {
		t.Fatal(err)
	}
	originalHook := testHookBeforeScanStoreOpen
	t.Cleanup(func() { testHookBeforeScanStoreOpen = originalHook })
	replaced := false
	testHookBeforeScanStoreOpen = func(path string) {
		if replaced || path != store {
			return
		}
		replaced = true
		relocated := store + ".relocated"
		if err := os.Rename(store, relocated); err != nil {
			return
		}
		if err := os.MkdirAll(store, 0o700); err != nil {
			t.Fatal(err)
		}
		replacementIdentity, err := directoryIdentityFromPath(store)
		if err != nil || sameDirectoryIdentity(checkedIdentity, replacementIdentity) {
			t.Fatalf("test did not replace store identity: info=%v err=%v", replacementIdentity, err)
		}
	}
	_, err = Scan(ws)
	if !replaced {
		t.Fatal("store identity hook did not run")
	}
	if _, statErr := os.Stat(store + ".relocated"); statErr != nil {
		t.Fatalf("platform did not replace the inspected store: %v", statErr)
	}
	if err == nil {
		t.Fatal("scanner silently accepted a replacement store directory")
	}
}

func TestReviewFixSupportedHistoricalV1PreservesSchema(t *testing.T) {
	out := ClassifyBytes([]byte(`{"schema_version":1,"resume_hint":"h"}`), OriginHistorical)
	if out.SchemaID != SchemaGSDCheckpointV1 || out.CompatibilityState != CompatUnknownSchema || !out.Blocking {
		t.Fatalf("supported V1 missing status lost schema identity: %+v", out)
	}

	ws := t.TempDir()
	writeAt(t, filepath.Join(ws, ".backlogit", "archive", "checkpoints", "missing.json"),
		`{"schema_version":1,"resume_hint":"h"}`)
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Records[0].CompatibilityState != CompatArchivedUnresolved ||
		rep.Records[0].SchemaID != SchemaGSDCheckpointV1 || rep.Records[0].Blocking {
		t.Fatalf("archive projection did not retain supported V1 schema: %+v", rep.Records[0])
	}
	for _, doc := range []string{
		`{"schema_version":1,"status":"resolved","agent":5}`,
		`{"schema_version":1,"status":"resolved","resume_hint":5}`,
	} {
		if invalid := ClassifyBytes([]byte(doc), OriginHistorical); invalid.SchemaID != SchemaGSDCheckpointV1 {
			t.Fatalf("supported V1 content invalidity changed schema identity: %s -> %+v", doc, invalid)
		}
	}
}

func TestReviewFixV1ClosedNamespaceUsesHistoricalCatalog(t *testing.T) {
	out := ClassifyBytes([]byte(`{"schema_version":1,"status":"resolved","surprise":true}`), OriginHistorical)
	if !out.Blocking || out.SchemaID != SchemaGSDCheckpointV1 {
		t.Fatalf("closed historical V1 accepted an unknown key: %+v", out)
	}
}

func TestReviewFixSidecarPairsBothHistoricalFilenameForms(t *testing.T) {
	for _, name := range []string{"old.disposition.json", "old.json.disposition.json"} {
		t.Run(name, func(t *testing.T) {
			ws := t.TempDir()
			root := filepath.Join(ws, ".backlogit")
			targetPath := "archive/checkpoints/old.json"
			target := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"h"}`)
			writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(target))
			writeAt(t, filepath.Join(root, "archive", "checkpoints", name),
				`{"target_path":"`+targetPath+`","disposition":"resolve","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":"`+sha256Hex(target)+`"}`)
			rep, err := Scan(ws)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Sidecars) != 1 || rep.Sidecars[0].Blocking ||
				rep.Sidecars[0].TargetPath != targetPath || rep.ExitCode() != 0 {
				t.Fatalf("sidecar %s did not pair with old.json: %+v", name, rep)
			}
		})
	}
}

func TestReviewFixSidecarMatchingIsFoldedAndCannotTargetSidecar(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	targetPath := "archive/checkpoints/old.json"
	target := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"h"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(target))
	sidecarPath := filepath.Join(root, "archive", "checkpoints", "OLD.JSON.DISPOSITION.JSON")
	writeAt(t, sidecarPath,
		`{"target_path":"ARCHIVE/CHECKPOINTS/OLD.JSON","disposition":"RESOLVE","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":"`+sha256Hex(target)+`"}`)
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sidecars) != 1 || rep.Sidecars[0].Blocking || rep.Sidecars[0].TargetPath != targetPath {
		t.Fatalf("folded sidecar did not bind to the distinct checkpoint: %+v", rep.Sidecars)
	}

	writeAt(t, sidecarPath,
		`{"target_path":"archive/checkpoints/OLD.JSON.DISPOSITION.JSON","disposition":"resolve","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":"`+sha256Hex(target)+`"}`)
	rep, err = Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sidecars) != 1 || !rep.Sidecars[0].Blocking {
		t.Fatalf("sidecar self-target was accepted: %+v", rep.Sidecars)
	}
}

func TestReviewFixDispositionAndRepairRequireRuntimeDiscriminators(t *testing.T) {
	if out := ValidateDispositionSidecar([]byte(`{"reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z"}`)); !out.Blocking {
		t.Fatalf("sidecar without disposition was accepted: %+v", out)
	}
	ws := t.TempDir()
	schemaPath := filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-repair-attestation", "1.0.0.schema.json")
	writeAt(t, schemaPath, `{"type":"object"}`)
	data := []byte(`{"schema_id":"checkpoint-repair-attestation","schema_version":"1.0.0","target_path":"archive/checkpoints/old.json","target_record_type":"checkpoint","hops":[]}`)
	if _, err := DecodeRepairAttestationRecord(ws, "archive/checkpoint-repairs/old.json.repair.json", data); err == nil {
		t.Fatal("permissive workspace pin allowed a zero-hop repair attestation")
	}
}

func TestReviewFixSchemaLessKnownShapeMissingStatusIsArchivedUnresolved(t *testing.T) {
	ws := t.TempDir()
	relative := "archive/checkpoints/known.json"
	writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(relative)), `{"agent":"ship","phase":"close"}`)
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Records) != 1 || rep.Records[0].SchemaID != SchemaAutoHarnessLegacy ||
		rep.Records[0].CompatibilityState != CompatArchivedUnresolved || rep.Records[0].Blocking ||
		rep.ExitCode() != 0 {
		t.Fatalf("known schema-less missing status lost ARCHIVED_UNRESOLVED projection: %+v", rep)
	}
}

func TestReviewFixLegacyClassificationHonorsWorkspacePin(t *testing.T) {
	ws := t.TempDir()
	writeAt(t, filepath.Join(ws, ".gsd", "schemas", "checkpoints", "autoharness-checkpoint-legacy", "1.0.0.schema.json"),
		`{"type":"object","required":["never_present"]}`)
	out := ClassifyBytesForWorkspace(ws, []byte(`{"status":"resolved"}`), OriginHistorical)
	if !out.Blocking || out.SchemaID != SchemaAutoHarnessLegacy {
		t.Fatalf("schema-less legacy classification ignored the workspace pin: %+v", out)
	}
}

func TestReviewFixWorkspaceCatalogAndOptionalNulls(t *testing.T) {
	ws := t.TempDir()
	pinned := `{"type":"object","required":["disposition"],"properties":{"disposition":{"const":"retain"}},"additionalProperties":true}`
	pinPath := filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-disposition", "1.0.0.schema.json")
	writeAt(t, pinPath, pinned)
	candidate := `{"target_path":null,"checkpoint_file":"old.json","disposition":"resolve","reason":"r","actor":null,"operator":"ops","timestamp":null,"disposed_at_utc":"2026-12-03T00:00:00Z"}`
	if out := ValidateDispositionSidecarForWorkspace(ws, []byte(candidate)); !out.Blocking {
		t.Fatalf("embedded catalog used despite workspace pin: %+v", out)
	}
	if out := ValidateDispositionSidecar([]byte(candidate)); out.Blocking {
		t.Fatalf("historical optional null fields were not treated as absent: %+v", out)
	}
}

func TestReviewFixAmendPublicationRollsBackWhenTargetChanges(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/race.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"before"}`)
	changed := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"after"}`)
	writeAt(t, targetAbs, string(original))
	originalHook := testHookBeforeAmendPublication
	t.Cleanup(func() { testHookBeforeAmendPublication = originalHook })
	changedTarget := false
	testHookBeforeAmendPublication = func() {
		if changedTarget {
			return
		}
		changedTarget = true
		writeAt(t, targetAbs, string(changed))
	}
	result := Amend(t.Context(), ws, AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "amended"},
		Actor: "ship", Reason: "race", Assumptions: []string{"checked"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	})
	if result.OK || !changedTarget {
		t.Fatalf("target change at publication was accepted: %+v", result)
	}
	amendmentPath := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "race.json.amendment.json")
	if _, err := os.Stat(amendmentPath); !os.IsNotExist(err) {
		t.Fatalf("stale amendment survived failed publication: %v", err)
	}
}

func TestReviewFixFailedSupersessionRestoresPredecessorAmendment(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/rollback.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"before"}`)
	writeAt(t, targetAbs, string(original))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "first"},
		Actor: "ship", Reason: "first", Assumptions: []string{"reviewed"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("seed amendment failed: %s", result.Message)
	}
	amendmentPath := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "rollback.json.amendment.json")
	predecessor := readU8File(t, amendmentPath)

	originalHook := testHookBeforeAmendPublication
	t.Cleanup(func() { testHookBeforeAmendPublication = originalHook })
	changed := false
	testHookBeforeAmendPublication = func() {
		if changed {
			return
		}
		changed = true
		writeAt(t, targetAbs, `{"schema_version":1,"status":"resolved","resume_hint":"changed"}`)
	}
	req.Overlay.ResumeHint = "second"
	req.Reason = "second"
	req.Supersede = true
	if result := Amend(t.Context(), ws, req); result.OK {
		t.Fatal("supersession succeeded after the guarded target changed")
	}
	if got := readU8File(t, amendmentPath); !bytes.Equal(got, predecessor) {
		t.Fatal("failed supersession left a stale amendment")
	}
}

func TestReviewFixAmendSupersessionPreservesOriginalAcrossRepair(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	targetPath := "archive/checkpoints/supersede.json"
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"cut`)
	repaired := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"fixed"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(original))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "first"},
		Actor: "ship", Reason: "first", Assumptions: []string{"reviewed"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("initial amendment: %s", result.Message)
	}
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(repaired))
	repair := u8RepairRecord("archive/checkpoint-repairs/supersede.json.repair.json", RepairHop{
		HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: sha256Hex(original), PostRepairSHA256: sha256Hex(repaired),
		RepairKind: "truncated_json_recovery", RepairReason: "recover", RepairedAtUTC: "2026-12-03T23:01:00Z",
	})
	repair.TargetPath = targetPath
	encoded, err := json.Marshal(repair)
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(root, "archive", "checkpoint-repairs", "supersede.json.repair.json"), string(encoded))

	unchanged := req
	unchanged.Apply, unchanged.Preview = false, true
	if result := Amend(t.Context(), ws, unchanged); !result.OK {
		t.Fatalf("repair-continuous identical preview failed: %s", result.Message)
	} else if noop, _ := result.Data["noop"].(bool); !noop {
		t.Fatalf("repair-continuous direct-hash preview was not a no-op: %+v", result.Data)
	}

	req.Overlay.ResumeHint = "second"
	req.Reason = "second"
	req.Apply, req.Preview = false, true
	if result := Amend(t.Context(), ws, req); result.OK {
		t.Fatal("changed preview bypassed the explicit supersede requirement")
	}
	req.Preview, req.Apply, req.Supersede = false, true, true
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("repair-continuous supersede failed: %s", result.Message)
	}
	amendmentPath := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "supersede.json.amendment.json")
	var record AmendmentRecord
	if err := json.Unmarshal(readU8File(t, amendmentPath), &record); err != nil {
		t.Fatal(err)
	}
	if record.TargetSHA256 != sha256Hex(original) || record.SupersedesAmendmentSHA256 == "" {
		t.Fatalf("supersession lost predecessor continuity: %+v", record)
	}
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Records) != 1 || rep.Records[0].OriginalSHA256 != sha256Hex(original) {
		t.Fatalf("superseded amendment did not retain scan continuity: %+v", rep)
	}
}

func TestReviewFixOnlyValidNonResolveSidecarMayBeAmended(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	checkpointPath := "archive/checkpoints/base.json"
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)), `{"schema_version":1,"status":"resolved","resume_hint":"h"}`)
	sidecarPath := "archive/checkpoints/base.json.disposition.json"
	writeAt(t, filepath.Join(root, filepath.FromSlash(sidecarPath)),
		`{"target_path":"`+checkpointPath+`","disposition":"retain","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z"}`)
	req := AmendRequest{
		TargetPath: sidecarPath, Overlay: AmendmentOverlay{Status: "resolved"},
		Actor: "ship", Reason: "sidecar review", Assumptions: []string{"retain is supported"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("valid non-resolve sidecar amendment rejected: %s", result.Message)
	}
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Amendments) != 1 || rep.Amendments[0].Blocking {
		t.Fatalf("sidecar amendment scan projection is inconsistent: %+v", rep)
	}

	for _, disposition := range []string{"resolve", "missing"} {
		path := "archive/checkpoints/" + disposition + ".json.disposition.json"
		body := `{"target_path":"` + checkpointPath + `","disposition":"resolve","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z"}`
		if disposition == "missing" {
			body = `{"target_path":"` + checkpointPath + `","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z"}`
		}
		writeAt(t, filepath.Join(root, filepath.FromSlash(path)), body)
		invalid := req
		invalid.TargetPath = path
		if result := Amend(t.Context(), ws, invalid); result.OK {
			t.Fatalf("%s sidecar amendment was accepted: %+v", disposition, result)
		}
	}
}

func TestReviewFixAmendmentSurvivesBoundRepairContinuity(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	targetPath := "archive/checkpoints/repaired.json"
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"cut`)
	repaired := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"fixed"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(original))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "amended"},
		Actor: "ship", Reason: "review", Assumptions: []string{"reviewed"}, Evidence: "review",
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("amend original: %s", result.Message)
	}
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(repaired))
	repair := u8RepairRecord("archive/checkpoint-repairs/repaired.json.repair.json", RepairHop{
		HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: sha256Hex(original), PostRepairSHA256: sha256Hex(repaired),
		RepairKind: "truncated_json_recovery", RepairReason: "recover", RepairedAtUTC: "2026-12-03T23:01:00Z",
	})
	repair.TargetPath = targetPath
	encoded, err := json.Marshal(repair)
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(root, "archive", "checkpoint-repairs", "repaired.json.repair.json"), string(encoded))

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Records) != 1 {
		t.Fatalf("valid amendment-bound repair blocked: %+v", rep)
	}
	record := rep.Records[0]
	if record.OriginalSHA256 != sha256Hex(original) || record.CurrentSHA256 != sha256Hex(repaired) {
		t.Fatalf("audit digests did not distinguish original/current bytes: %+v", record)
	}
	if record.RepairHops != 1 {
		t.Fatalf("repair hop count = %d, want 1", record.RepairHops)
	}
}

func TestReviewFixContinuityCountsOnlyNeededHops(t *testing.T) {
	before := strings.Repeat("a", 64)
	middle := strings.Repeat("b", 64)
	actual := strings.Repeat("c", 64)
	repair := u8RepairRecord("archive/checkpoint-repairs/torn.json.repair.json", RepairHop{
		HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: before, PostRepairSHA256: middle,
		RepairKind: "newline_normalization", RepairReason: "normalize",
		RepairedAtUTC: "2026-12-03T23:00:00Z",
	}, RepairHop{
		HopIndex: 1, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: middle, PostRepairSHA256: actual,
		RepairKind: "structural_format_repair", RepairReason: "finish",
		RepairedAtUTC: "2026-12-03T23:01:00Z",
	})
	result, err := ResolveHashContinuity(actual, actual, []*RepairAttestationRecord{repair})
	if err != nil || result.RepairHops != 0 {
		t.Fatalf("direct actual digest reported repair work: result=%+v err=%v", result, err)
	}
	result, err = ResolveHashContinuity(middle, actual, []*RepairAttestationRecord{repair})
	if err != nil || result.RepairHops != 1 {
		t.Fatalf("intermediate digest did not count only the repair suffix: result=%+v err=%v", result, err)
	}
}

func TestReviewFixCheckpointRegistrationHasOneInitializationSite(t *testing.T) {
	amendSource, err := os.ReadFile(filepath.Join(repoRoot, "internal", "checkpoint", "amend.go"))
	if err != nil {
		t.Fatal(err)
	}
	registerSource, err := os.ReadFile(filepath.Join(repoRoot, "internal", "checkpoint", "register.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(amendSource), "func init()") {
		t.Fatal("checkpoint amendment registration is split across initialization sites")
	}
	if strings.Count(string(registerSource), "func init()") != 1 {
		t.Fatal("checkpoint registration must have one initialization owner")
	}
}

func TestReviewFixV1SchemaContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "schemas", "checkpoints", "gsd-checkpoint", "1.0.0.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required             []string                  `json:"required"`
		AdditionalProperties bool                      `json:"additionalProperties"`
		Properties           map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	statusValues, _ := schema.Properties["status"]["enum"].([]any)
	if schema.AdditionalProperties || len(schema.Required) != 2 ||
		!containsString(schema.Required, "schema_version") || !containsString(schema.Required, "status") ||
		len(statusValues) != 5 {
		t.Fatalf("historical V1 schema contract drifted: required=%v additional=%v statuses=%v",
			schema.Required, schema.AdditionalProperties, statusValues)
	}
}

func TestReviewFixTrustAnchorPropertiesAreOptionalButClosed(t *testing.T) {
	base := `{"schema_id":"checkpoint-repair-attestation","schema_version":"1.0.0","target_path":"archive/checkpoints/t.json","target_record_type":"checkpoint","hops":[{"hop_index":0,"producer":"backlogit","producer_version":"1","pre_repair_sha256":"` +
		strings.Repeat("a", 64) + `","post_repair_sha256":"` + strings.Repeat("b", 64) + `","repair_kind":"newline_normalization","repair_reason":"r","repaired_at_utc":"2026-12-03T00:00:00Z","trust_anchor":%s}]}`
	for _, anchor := range []string{`{}`, `{"scheme":"future"}`, `{"key_id":"k","signature":"s"}`} {
		record, err := DecodeRepairAttestationRecord("", "archive/checkpoint-repairs/t.json.repair.json", []byte(fmt.Sprintf(base, anchor)))
		if err != nil || record == nil {
			t.Fatalf("valid partial trust_anchor %s was rejected: %v", anchor, err)
		}
	}
	for _, anchor := range []string{`{"unknown":true}`, `{"signature":5}`, `{"scheme":" "}`} {
		if _, err := DecodeRepairAttestationRecord("", "archive/checkpoint-repairs/t.json.repair.json", []byte(fmt.Sprintf(base, anchor))); err == nil {
			t.Fatalf("malformed trust_anchor %s was accepted", anchor)
		}
	}
}

func TestCycle3CASNoopRevalidatesDecisionEvidenceUnderLock(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/noop-lock.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	writeAt(t, targetAbs, `{"schema_version":1,"status":"resolved","resume_hint":"before"}`)
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "same"},
		Actor: "ship", Reason: "cycle 3", Assumptions: []string{"locked"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("seed amendment: %s", result.Message)
	}
	amendmentAbs := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "noop-lock.json.amendment.json")
	predecessor := readU8File(t, amendmentAbs)

	oldHook := testHookBeforeAmendPublication
	t.Cleanup(func() { testHookBeforeAmendPublication = oldHook })
	changed := false
	testHookBeforeAmendPublication = func() {
		if changed {
			return
		}
		changed = true
		writeAt(t, targetAbs, `{"schema_version":1,"status":"resolved","resume_hint":"after"}`)
	}
	result := Amend(t.Context(), ws, req)
	if result.OK || !changed {
		t.Fatalf("stale no-op was published: %+v", result)
	}
	if got := readU8File(t, amendmentAbs); !bytes.Equal(got, predecessor) {
		t.Fatal("failed no-op changed the predecessor amendment")
	}
}

func TestCycle3ScanHoldsOneArchiveGenerationAcrossParentReplacement(t *testing.T) {
	ws := t.TempDir()
	archive := filepath.Join(ws, ".backlogit", "archive")
	writeAt(t, filepath.Join(archive, "checkpoints", "generation.json"),
		`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(archive, "checkpoint-amendments", "placeholder.json"), `{}`)
	oldHook := testHookBeforeScanStoreOpen
	t.Cleanup(func() { testHookBeforeScanStoreOpen = oldHook })
	replaced := false
	testHookBeforeScanStoreOpen = func(path string) {
		if replaced || !strings.HasSuffix(filepath.Clean(path), filepath.Join("archive", "checkpoints")) {
			return
		}
		replaced = true
		moved := archive + ".old"
		if err := os.Rename(archive, moved); err != nil {
			replaced = false
			return
		}
		if err := os.MkdirAll(filepath.Join(archive, "checkpoints"), 0o700); err != nil {
			_ = os.Rename(moved, archive)
			replaced = false
		}
	}
	_, err := Scan(ws)
	if !replaced {
		t.Skip("archive parent replacement unavailable on this platform")
	}
	if err == nil {
		t.Fatal("scan accepted a replacement archive generation")
	}
}

func TestCycle3CASRevalidatesExpectedRepairAbsence(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/repair-absence.json"
	target := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath)), string(target))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved"},
		Actor: "ship", Reason: "absence", Assumptions: []string{"no repair"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	oldHook := testHookBeforeAmendPublication
	t.Cleanup(func() { testHookBeforeAmendPublication = oldHook })
	injected := false
	testHookBeforeAmendPublication = func() {
		if injected {
			return
		}
		injected = true
		writeAt(t, filepath.Join(ws, ".backlogit", "archive", "checkpoint-repairs", "repair-absence.json.repair.json"),
			`{"schema_id":"checkpoint-repair-attestation","schema_version":"1.0.0"}`)
	}
	result := Amend(t.Context(), ws, req)
	if result.OK || !injected {
		t.Fatalf("expected-absent repair attestation was not revalidated: %+v", result)
	}
	amendment := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "repair-absence.json.amendment.json")
	if _, err := os.Stat(amendment); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stale amendment was published: %v", err)
	}
}

func TestCycle3SharedSidecarPairingRejectsMultiplicityAndProjectsAmendment(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	checkpointPath := "archive/checkpoints/pair.json"
	checkpoint := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)), string(checkpoint))
	sidecarBody := fmt.Sprintf(
		`{"target_path":%q,"disposition":"retain","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":%q}`,
		checkpointPath, sha256Hex(checkpoint),
	)
	for _, name := range []string{"pair.disposition.json", "pair.json.disposition.json"} {
		writeAt(t, filepath.Join(root, "archive", "checkpoints", name), sidecarBody)
	}
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sidecars) != 2 || rep.ExitCode() == 0 {
		t.Fatalf("multiple sidecars did not block: %+v", rep.Sidecars)
	}
	for _, result := range rep.Sidecars {
		if !result.Blocking || !strings.Contains(result.Reason, "multiple") {
			t.Fatalf("duplicate pair was not rejected: %+v", result)
		}
	}
	duplicateApply := Amend(t.Context(), ws, AmendRequest{
		TargetPath: "archive/checkpoints/pair.disposition.json",
		Overlay:    AmendmentOverlay{Status: "resolved"},
		Actor:      "ship", Reason: "duplicate pair", Assumptions: []string{"must fail closed"},
		AppliedAtUTC: "2026-12-03T23:00:30Z", Apply: true,
	})
	if duplicateApply.OK || !strings.Contains(duplicateApply.Message, "multiple disposition sidecars") {
		t.Fatalf("amend accepted duplicate sibling sidecars: %+v", duplicateApply)
	}

	duplicate := filepath.Join(root, "archive", "checkpoints", "pair.json.disposition.json")
	if err := os.Remove(duplicate); err != nil {
		t.Fatal(err)
	}
	sidecarPath := "archive/checkpoints/pair.disposition.json"
	result := Amend(t.Context(), ws, AmendRequest{
		TargetPath: sidecarPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "effective"},
		Actor: "ship", Reason: "project sidecar", Assumptions: []string{"paired"},
		AppliedAtUTC: "2026-12-03T23:01:00Z", Apply: true,
	})
	if !result.OK {
		t.Fatalf("sidecar amendment: %s", result.Message)
	}
	rep, err = Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Sidecars) != 1 || rep.Sidecars[0].EffectiveDisposition != "resolved" ||
		rep.Sidecars[0].EffectiveAmendment == nil || rep.Sidecars[0].EffectiveAmendment.Actor != "ship" {
		t.Fatalf("sidecar amendment projection or provenance missing: %+v", rep.Sidecars)
	}
}

func TestCycle6DuplicateSidecarGroupingIncludesSchemaInvalidSibling(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	checkpointPath := "archive/checkpoints/Folded.json"
	checkpoint := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)), string(checkpoint))
	valid := fmt.Sprintf(
		`{"target_path":%q,"disposition":"retain","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":%q}`,
		strings.ToLower(checkpointPath), sha256Hex(checkpoint),
	)
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "Folded.disposition.json"), valid)
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "Folded.json.disposition.json"),
		strings.Replace(valid, `"disposition":"retain"`, `"disposition":"not-a-disposition"`, 1))

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sidecars) != 2 || rep.ExitCode() == 0 {
		t.Fatalf("schema-invalid sibling was not grouped: %+v", rep.Sidecars)
	}
	for _, sidecar := range rep.Sidecars {
		if !sidecar.Blocking || !strings.Contains(sidecar.Reason, "multiple disposition sidecars") ||
			sidecar.EffectiveAmendment != nil || sidecar.EffectiveDisposition != sidecar.Disposition {
			t.Fatalf("duplicate sidecar projection is inconsistent: %+v", sidecar)
		}
	}

	result := Amend(t.Context(), ws, AmendRequest{
		TargetPath: "archive/checkpoints/Folded.disposition.json",
		Overlay:    AmendmentOverlay{Status: "resolved"},
		Actor:      "ship", Reason: "duplicate invalid sibling", Assumptions: []string{"must fail closed"},
		AppliedAtUTC: "2026-12-03T23:00:30Z", Apply: true,
	})
	if result.OK || !strings.Contains(result.Message, "multiple disposition sidecars") {
		t.Fatalf("amend disagreed with scan duplicate grouping: %+v", result)
	}
}

func TestCycle7BlockingSidecarOverlayIncludesMalformedSibling(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	checkpointPath := "archive/checkpoints/Folded.json"
	checkpoint := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)), string(checkpoint))
	validPath := "archive/checkpoints/Folded.disposition.json"
	valid := fmt.Sprintf(
		`{"target_path":%q,"disposition":"retain","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":%q}`,
		strings.ToLower(checkpointPath), sha256Hex(checkpoint),
	)
	writeAt(t, filepath.Join(root, filepath.FromSlash(validPath)), valid)
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "Folded.json.disposition.json"), "{")
	writeAt(t, filepath.Join(root, "archive", "checkpoint-amendments", "Folded.disposition.json.amendment.json"),
		`{"schema_id":"checkpoint-amendment","schema_version":"1.0.0","target_path":"`+validPath+`","target_sha256":"`+sha256Hex([]byte(valid))+`","target_record_type":"disposition_sidecar","source_schema_id":"checkpoint-disposition-v1","target_compatibility_view":"ARCHIVED_UNRESOLVED","overlay":{"status":"resolved"},"assumptions":["reviewed"],"evidence":"test","actor":"ship","applied_at_utc":"2026-12-03T23:00:00Z","reason":"project"}`)

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Sidecars) != 2 || rep.ExitCode() == 0 {
		t.Fatalf("malformed same-target sibling was not blocking: %+v", rep.Sidecars)
	}
	for _, sidecar := range rep.Sidecars {
		if sidecar.EffectiveAmendment != nil || sidecar.EffectiveDisposition != sidecar.Disposition {
			t.Fatalf("blocking sibling retained an effective overlay: %+v", sidecar)
		}
	}

	result := Amend(t.Context(), ws, AmendRequest{
		TargetPath: validPath, Overlay: AmendmentOverlay{Status: "resolved"},
		Actor: "ship", Reason: "malformed sibling", Assumptions: []string{"must fail closed"},
		AppliedAtUTC: "2026-12-03T23:00:30Z", Apply: true,
	})
	if result.OK || !strings.Contains(result.Message, "sidecar projection cannot be amended") {
		t.Fatalf("amend disagreed with scan blocking set: %+v", result)
	}
}

func TestCycle4BlockingSidecarIntegrityWithholdsEffectiveAmendment(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	checkpointPath := "archive/checkpoints/blocking.json"
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"original"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)), string(original))
	sidecarPath := "archive/checkpoints/blocking.disposition.json"
	writeAt(t, filepath.Join(root, filepath.FromSlash(sidecarPath)), fmt.Sprintf(
		`{"target_path":%q,"disposition":"retain","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z","original_sha256":%q}`,
		checkpointPath, sha256Hex(original),
	))
	amend := Amend(t.Context(), ws, AmendRequest{
		TargetPath: sidecarPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "effective"},
		Actor: "ship", Reason: "project", Assumptions: []string{"valid"},
		AppliedAtUTC: "2026-12-03T23:02:00Z", Apply: true,
	})
	if !amend.OK {
		t.Fatalf("seed sidecar amendment: %s", amend.Message)
	}
	writeAt(t, filepath.Join(root, filepath.FromSlash(checkpointPath)),
		`{"schema_version":1,"status":"resolved","resume_hint":"unattested change"}`)

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() == 0 || len(rep.Sidecars) != 1 {
		t.Fatalf("blocking hash continuity was not projected: %+v", rep)
	}
	sidecar := rep.Sidecars[0]
	if !sidecar.Blocking || sidecar.EffectiveAmendment != nil || sidecar.EffectiveDisposition != sidecar.Disposition {
		t.Fatalf("blocking sidecar retained effective amendment: %+v", sidecar)
	}
}

func TestCycle4EmbeddedSchemaFloorWinsDuringAmendmentEncodingAndDecision(t *testing.T) {
	ws := t.TempDir()
	writeAt(t, filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-amendment", "1.0.0.schema.json"),
		`{"type":"object"}`)
	invalid := AmendmentRecord{
		SchemaID: "checkpoint-amendment", SchemaVersion: "1.0.0",
		TargetPath:   "archive/checkpoints/floor.json",
		TargetSHA256: strings.Repeat("a", 64), TargetRecordType: string(RecordTypeCheckpoint),
		SourceSchemaID: "gsd-checkpoint-v1", TargetCompatibilityView: "PERMISSIVE_PIN_ONLY",
		Overlay: AmendmentOverlay{Status: "resolved"}, Assumptions: []string{"checked"},
		Actor: "ship", AppliedAtUTC: "2026-12-03T23:03:00Z", Reason: "schema floor",
	}
	if _, err := encodeAndValidateAmendment(ws, invalid); err == nil {
		t.Fatal("permissive workspace pin weakened embedded amendment schema")
	}

	writeAt(t, filepath.Join(ws, ".gsd", "schemas", "checkpoints", "gsd-checkpoint", "1.0.0.schema.json"),
		`{"type":"object"}`)
	out := ClassifyBytesForWorkspace(ws,
		[]byte(`{"schema_version":1,"status":"resolved","resume_hint":"h","surprise":true}`),
		OriginHistorical,
	)
	if !out.Blocking {
		t.Fatalf("permissive workspace pin weakened embedded decision schema: %+v", out)
	}
}

func TestCycle3CanonicalAmendmentAndRepairWinOverPermissivePins(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/canonical.json"
	writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath)),
		`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-amendment", "1.0.0.schema.json"),
		`{"type":"object"}`)

	rawAmendment := []byte(`{"schema_id":"checkpoint-amendment","schema_version":"1.0.0","target_path":"archive/checkpoints/canonical.json","target_sha256":"` +
		sha256Hex([]byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)) +
		`","target_record_type":"checkpoint","source_schema_id":"gsd-checkpoint-v1","target_compatibility_view":"ARCHIVED_VALID","overlay":{"status":"resolved"},"assumptions":["x"],"evidence":"","actor":"ship","applied_at_utc":"2026-12-03T23:00:00Z","reason":"r","unknown":true}`)
	if _, err := decodeAndValidateAmendment(ws, targetPath, rawAmendment); err == nil {
		t.Fatal("permissive amendment pin accepted an unknown raw field")
	}
	amendmentAbs := filepath.Join(ws, ".backlogit", "archive", "checkpoint-amendments", "canonical.json.amendment.json")
	writeAt(t, amendmentAbs, string(rawAmendment))
	preview := Amend(t.Context(), ws, AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved"},
		Actor: "ship", Reason: "preview", Assumptions: []string{"canonical"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Preview: true,
	})
	if preview.OK {
		t.Fatal("preview accepted a permissive-pin amendment with an unknown field")
	}
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() == 0 {
		t.Fatalf("scan did not block the permissive-pin amendment: exit=%d err=%v report=%+v", rep.ExitCode(), err, rep)
	}

	repair := u8RepairRecord("archive/checkpoint-repairs/canonical.json.repair.json", RepairHop{
		HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: strings.Repeat("a", 64), PostRepairSHA256: strings.Repeat("b", 64),
		RepairKind: "newline_normalization", RepairReason: "repair",
		RepairedAtUTC: "2026-12-03T23:00:00Z",
	})
	repair.TargetPath = targetPath
	repairJSON, err := json.Marshal(repair)
	if err != nil {
		t.Fatal(err)
	}
	repairJSON = bytes.Replace(repairJSON, []byte(`"repair_reason":"repair"`),
		[]byte(`"repair_reason":"repair","trust_anchor":{"scheme":"ed25519","unknown":true}`), 1)
	writeAt(t, filepath.Join(ws, ".gsd", "schemas", "checkpoints", "checkpoint-repair-attestation", "1.0.0.schema.json"),
		`{"type":"object"}`)
	if _, err := DecodeRepairAttestationRecord(ws, "archive/checkpoint-repairs/canonical.json.repair.json", repairJSON); err == nil {
		t.Fatal("permissive repair pin discarded an unknown trust_anchor field")
	}
	writeAt(t, filepath.Join(ws, ".backlogit", "archive", "checkpoint-repairs", "canonical.json.repair.json"), string(repairJSON))
	rep, err = Scan(ws)
	if err != nil || len(rep.Repairs) != 1 || !rep.Repairs[0].Blocking {
		t.Fatalf("scan accepted an unknown trust_anchor field under a permissive pin: err=%v repairs=%+v", err, rep.Repairs)
	}
}

func TestCycle3SupersessionUsesScanEquivalentPredecessorValidation(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/predecessor.json"
	target := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"done"}`)
	writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath)), string(target))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved", ResumeHint: "first"},
		Actor: "ship", Reason: "first", Assumptions: []string{"reviewed"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Apply: true,
	}
	if result := Amend(t.Context(), ws, req); !result.OK {
		t.Fatalf("seed amendment: %s", result.Message)
	}
	amendmentAbs := filepath.Join(ws, ".gsd", "checkpoints", "amendments", ".backlogit", "predecessor.json.amendment.json")
	var predecessor AmendmentRecord
	if err := json.Unmarshal(readU8File(t, amendmentAbs), &predecessor); err != nil {
		t.Fatal(err)
	}
	predecessor.SourceSchemaID = "checkpoint-source-tampered"
	encoded, err := encodeAndValidateAmendment(ws, predecessor)
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, amendmentAbs, string(encoded))

	req.Overlay.ResumeHint = "second"
	req.Reason = "second"
	req.Supersede = true
	if result := Amend(t.Context(), ws, req); result.OK {
		t.Fatal("supersession accepted a predecessor scan would reject")
	}
}
