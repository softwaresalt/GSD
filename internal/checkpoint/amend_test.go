package checkpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckpointAmendLifecycleAndIntegrity(t *testing.T) {
	ws := t.TempDir()
	targetRel := filepath.FromSlash("old/session.json")
	targetPath := "archive/checkpoints/old/session.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	targetBytes := []byte("{\"schema_version\":1,\"status\":\"resolved\",\"resume_hint\":\"original\"}\n")
	writeU8File(t, targetAbs, targetBytes)

	req := AmendRequest{
		TargetPath:   targetPath,
		Overlay:      AmendmentOverlay{Status: "resolved", ResumeHint: "amended"},
		Actor:        "ship",
		Reason:       "recover terminal evidence",
		Assumptions:  []string{"target is authoritative"},
		Evidence:     "operator-reviewed repair",
		AppliedAtUTC: "2026-12-03T23:00:00Z",
		Preview:      true,
	}

	preview := Amend(t.Context(), ws, req)
	if !preview.OK {
		t.Fatalf("U8:CheckpointAmend:preview: %s", preview.Message)
	}
	amendmentAbs := filepath.Join(ws, rootAmendmentDir(".backlogit"), targetRel+".amendment.json")
	if _, err := os.Stat(amendmentAbs); !os.IsNotExist(err) {
		t.Fatalf("preview wrote amendment: %v", err)
	}
	assertU8Bytes(t, targetAbs, targetBytes)

	req.Preview, req.Apply = false, true
	applied := Amend(t.Context(), ws, req)
	if !applied.OK {
		t.Fatalf("U8:CheckpointAmend:apply: %s", applied.Message)
	}
	amendmentBytes := readU8File(t, amendmentAbs)
	if _, err := os.Stat(filepath.Join(ws, ".backlogit", "archive", "checkpoint-amendments")); !os.IsNotExist(err) {
		t.Fatalf("amend touched historical backlog amendment namespace: %v", err)
	}
	report, err := Scan(ws)
	if err != nil || report.ExitCode() != 0 || len(report.Records) != 1 ||
		report.Records[0].AmendmentPath != ".gsd/checkpoints/amendments/.backlogit/old/session.json.amendment.json" {
		t.Fatalf("scan did not apply workspace amendment: %+v, %v", report, err)
	}
	assertU8Bytes(t, targetAbs, targetBytes)

	idempotent := Amend(t.Context(), ws, req)
	if !idempotent.OK {
		t.Fatalf("idempotent re-apply refused: %s", idempotent.Message)
	}
	if got := readU8File(t, amendmentAbs); string(got) != string(amendmentBytes) {
		t.Fatal("idempotent re-apply rewrote or changed amendment")
	}
	assertU8Bytes(t, targetAbs, targetBytes)

	conflict := req
	conflict.Reason = "different interpretation"
	conflicted := Amend(t.Context(), ws, conflict)
	if conflicted.OK {
		t.Fatal("conflicting amendment succeeded without supersede")
	}
	firstSHA := u8SHA256(amendmentBytes)

	conflict.Supersede = true
	superseded := Amend(t.Context(), ws, conflict)
	if !superseded.OK {
		t.Fatalf("supersede refused: %s", superseded.Message)
	}
	var replacement AmendmentRecord
	if err := json.Unmarshal(readU8File(t, amendmentAbs), &replacement); err != nil {
		t.Fatal(err)
	}
	if replacement.SupersedesAmendmentSHA256 != firstSHA {
		t.Fatalf("supersedes hash = %q, want %q", replacement.SupersedesAmendmentSHA256, firstSHA)
	}
	assertU8Bytes(t, targetAbs, targetBytes)

	livePath := filepath.Join(ws, ".backlogit", "checkpoints", "live.json")
	writeU8File(t, livePath, targetBytes)
	live := req
	live.TargetPath = "checkpoints/live.json"
	if got := Amend(t.Context(), ws, live); got.OK {
		t.Fatal("live checkpoint amendment was accepted")
	}

	activePath := filepath.Join(ws, ".backlogit", "archive", "checkpoints", "active.json")
	writeU8File(t, activePath, []byte("{\"schema_version\":1,\"status\":\"active\",\"resume_hint\":\"still live\"}\n"))
	nonTerminal := req
	nonTerminal.TargetPath = "archive/checkpoints/active.json"
	if got := Amend(t.Context(), ws, nonTerminal); !got.OK {
		t.Fatalf("archived original with a live status was refused: %s", got.Message)
	}

	t.Run("symlinked output directory", func(t *testing.T) {
		linkedWS := t.TempDir()
		linkedTarget := filepath.Join(linkedWS, ".backlogit", "archive", "checkpoints", "linked.json")
		writeU8File(t, linkedTarget, targetBytes)
		parent := filepath.Join(linkedWS, ".gsd", "checkpoints")
		if err := os.MkdirAll(parent, 0o755); err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(parent, "amendments")); err != nil {
			t.Skipf("directory symlinks unavailable: %v", err)
		}
		linked := req
		linked.TargetPath = "archive/checkpoints/linked.json"
		if got := Amend(t.Context(), linkedWS, linked); got.OK {
			t.Fatal("symlinked amendment output directory was accepted")
		}
		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatal("symlinked amendment output directory was written")
		}
	})

	if AmendSpec().MCP {
		t.Fatal("checkpoint amend must remain CLI-only")
	}
}

func TestCheckpointAmendSupersedesLegacyReadOnly(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/legacy.json"
	writeU8File(t, filepath.Join(ws, ".backlogit", targetPath), []byte(`{"schema_version":1,"status":"active","resume_hint":"old"}`))
	req := AmendRequest{
		TargetPath: targetPath, Overlay: AmendmentOverlay{Status: "resolved"},
		Actor: "ship", Reason: "historical amendment", Assumptions: []string{"reviewed"},
		AppliedAtUTC: "2026-12-03T23:00:00Z", Preview: true,
	}
	preview := Amend(t.Context(), ws, req)
	if !preview.OK {
		t.Fatal(preview.Message)
	}
	target := filepath.Join(ws, ".backlogit", targetPath)
	record := AmendmentRecord{
		SchemaID: "checkpoint-amendment", SchemaVersion: "1.0.0",
		TargetPath: targetPath, TargetSHA256: u8SHA256(readU8File(t, target)),
		TargetRecordType: "checkpoint", SourceSchemaID: "gsd-checkpoint-v1",
		TargetCompatibilityView: string(CompatArchivedUnresolved), Overlay: req.Overlay,
		Assumptions: req.Assumptions, Actor: req.Actor, AppliedAtUTC: req.AppliedAtUTC, Reason: req.Reason,
	}
	legacyBytes, err := encodeAndValidateAmendment(ws, record)
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(ws, ".backlogit", legacyAmendmentDir, "legacy.json.amendment.json")
	writeU8File(t, legacy, legacyBytes)
	req.Preview, req.Apply = false, true
	if outcome := Amend(t.Context(), ws, req); outcome.Outcome != OutcomeAmendNoop {
		t.Fatalf("identical historical amendment should not be copied: %+v", outcome)
	}
	req.Overlay.Status, req.Supersede = "abandoned", true
	if outcome := Amend(t.Context(), ws, req); !outcome.OK {
		t.Fatalf("supersede historical amendment: %+v", outcome)
	}
	assertU8Bytes(t, legacy, legacyBytes)
	rep, err := Scan(ws)
	if err != nil || rep.ExitCode() != 0 || len(rep.Records) != 1 ||
		rep.Records[0].NormalizedStatus != "abandoned" || rep.Records[0].AmendmentPath != rootAmendmentDir(".backlogit")+"/legacy.json.amendment.json" {
		t.Fatalf("superseding amendment not selected: %+v, %v", rep, err)
	}
	previous := readU8File(t, filepath.Join(ws, rep.Records[0].AmendmentPath))
	req.Overlay.Status, req.Reason = "resolved", "second supersession"
	if outcome := Amend(t.Context(), ws, req); !outcome.OK {
		t.Fatalf("second supersession failed: %+v", outcome)
	}
	rep, err = Scan(ws)
	if err != nil || rep.ExitCode() != 0 || rep.Records[0].NormalizedStatus != "resolved" {
		t.Fatalf("could not scan a second supersession: %+v, %v", rep, err)
	}
	var latest AmendmentRecord
	if err := json.Unmarshal(readU8File(t, filepath.Join(ws, rep.Records[0].AmendmentPath)), &latest); err != nil ||
		latest.SupersedesAmendmentSHA256 != u8SHA256(previous) {
		t.Fatalf("second supersession did not retain the immediate predecessor: %+v, %v", latest, err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	rep, err = Scan(ws)
	if err != nil || rep.ExitCode() != ScanExitBlocking || rep.Records[0].AmendmentPath != "" {
		t.Fatalf("missing declared historical anchor did not block projection: %+v, %v", rep, err)
	}
	for _, preview := range []bool{true, false} {
		attempt := req
		attempt.Preview, attempt.Apply, attempt.Supersede = preview, !preview, !preview
		for _, reason := range []string{req.Reason, "new supersession"} {
			attempt.Reason = reason
			if outcome := Amend(t.Context(), ws, attempt); outcome.OK || !strings.Contains(outcome.Message, "historical amendment") {
				t.Fatalf("missing historical anchor accepted (preview=%v): %+v", preview, outcome)
			}
		}
	}
	writeU8File(t, legacy, append(append([]byte(nil), legacyBytes...), '\n'))
	rep, err = Scan(ws)
	if err != nil || rep.ExitCode() != ScanExitBlocking {
		t.Fatalf("divergent historical predecessor did not block: %+v, %v", rep, err)
	}
	if outcome := Amend(t.Context(), ws, req); outcome.OK {
		t.Fatal("apply accepted conflicting historical predecessor")
	}

	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlog")
	writeU8File(t, filepath.Join(ws, ".backlog", targetPath), readU8File(t, target))
	rep, err = Scan(ws)
	if err != nil || rep.ExitCode() != 0 || len(rep.Amendments) != 0 ||
		len(rep.Records) != 1 || rep.Records[0].AmendmentPath != "" {
		t.Fatalf("amendments from another root leaked into scan: %+v, %v", rep, err)
	}
	writeU8File(t, filepath.Join(ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: backlogit\n  directory: .backlogit\n"))
	if _, err = Scan(ws); err == nil {
		t.Fatal("environment override switched away from the established root")
	}
	if outcome := Amend(t.Context(), ws, req); outcome.OK {
		t.Fatal("amend accepted an override of the established root")
	}
	writeU8File(t, filepath.Join(ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: backlogit\n  directory: .backlog\n"))
	writeU8File(t, filepath.Join(ws, ".gsd", "backlog-registry.yaml"), []byte("tool_name: backlogit\ndirectory: .backlogit\n"))
	if _, err = Scan(ws); err == nil {
		t.Fatal("override switched away from the registry's established root")
	}
	t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
	if _, err = Scan(ws); err != nil {
		t.Fatalf("config fallback overrode the established registry root: %v", err)
	}
}

func TestTornArchiveAndProducerRepairAttestationChain(t *testing.T) {
	torn := []byte("{\"schema_version\":1,\"status\":\"resolved\",\"resume_hint\":\"cut off")
	tornSHA := u8SHA256(torn)
	res, err := ResolveHashContinuity(tornSHA, tornSHA, nil)
	if err != nil || res.RepairHops != 0 {
		t.Fatalf("raw-byte digest identity failed: result=%+v err=%v", res, err)
	}

	repairedSHA := u8SHA256([]byte("{\"schema_version\":1,\"status\":\"resolved\"}\n"))
	one := u8RepairRecord("archive/checkpoint-repairs/torn.json.repair.json",
		RepairHop{
			HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
			PreRepairSHA256: tornSHA, PostRepairSHA256: repairedSHA,
			RepairKind: "truncated_json_recovery", RepairReason: "close terminal document",
			RepairedAtUTC: "2026-12-03T23:00:00Z",
		})
	res, err = ResolveHashContinuity(tornSHA, repairedSHA, []*RepairAttestationRecord{one})
	if err != nil || res.RepairHops != 1 || res.TrustAnchorVerified {
		t.Fatalf("one-hop continuity failed: result=%+v err=%v", res, err)
	}

	secondSHA := u8SHA256([]byte("{\"schema_version\": 1, \"status\": \"resolved\"}\n"))
	one.Hops = append(one.Hops, RepairHop{
		HopIndex: 1, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: repairedSHA, PostRepairSHA256: secondSHA,
		RepairKind: "structural_format_repair", RepairReason: "canonicalize recovered object",
		RepairedAtUTC: "2026-12-03T23:01:00Z",
	})
	res, err = ResolveHashContinuity(tornSHA, secondSHA, []*RepairAttestationRecord{one})
	if err != nil || res.RepairHops != 2 || res.AttestationPath != one.AttestationPath {
		t.Fatalf("two-hop continuity failed: result=%+v err=%v", res, err)
	}

	assertU8ContinuityRejected(t, tornSHA, secondSHA, nil, "unattested change")

	foreign := u8CloneRepair(one)
	foreign.Hops[0].Producer = "operator"
	assertU8ContinuityRejected(t, tornSHA, secondSHA, []*RepairAttestationRecord{foreign}, "non-backlogit producer")

	cycle := u8RepairRecord("archive/checkpoint-repairs/torn.json.repair.json",
		RepairHop{
			HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
			PreRepairSHA256: tornSHA, PostRepairSHA256: repairedSHA,
			RepairKind: "truncated_json_recovery", RepairReason: "recover",
			RepairedAtUTC: "2026-12-03T23:00:00Z",
		},
		RepairHop{
			HopIndex: 1, Producer: "backlogit", ProducerVersion: "1.12.0",
			PreRepairSHA256: repairedSHA, PostRepairSHA256: tornSHA,
			RepairKind: "structural_format_repair", RepairReason: "restore",
			RepairedAtUTC: "2026-12-03T23:01:00Z",
		})
	assertU8ContinuityRejected(t, tornSHA, tornSHA, []*RepairAttestationRecord{cycle}, "cycle")

	mismatch := u8CloneRepair(one)
	mismatch.TargetPath = "archive/checkpoints/other.json"
	assertU8ContinuityRejected(t, tornSHA, secondSHA, []*RepairAttestationRecord{mismatch}, "target path mismatch")

	partialAnchor := u8CloneRepair(one)
	partialAnchor.Hops[0].TrustAnchor = &RepairTrustAnchor{Scheme: "ed25519"}
	if _, err := ResolveHashContinuity(tornSHA, secondSHA, []*RepairAttestationRecord{partialAnchor}); err != nil {
		t.Fatalf("optional partial trust anchor was rejected: %v", err)
	}
	malformedAnchor := u8CloneRepair(one)
	malformedAnchor.Hops[0].TrustAnchor = &RepairTrustAnchor{Scheme: " "}
	assertU8ContinuityRejected(t, tornSHA, secondSHA, []*RepairAttestationRecord{malformedAnchor}, "malformed trust anchor")
}

func u8RepairRecord(path string, hops ...RepairHop) *RepairAttestationRecord {
	return &RepairAttestationRecord{
		SchemaID:          "checkpoint-repair-attestation",
		SchemaVersion:     "1.0.0",
		TargetPath:        "archive/checkpoints/torn.json",
		TargetRecordType:  "checkpoint",
		Hops:              hops,
		AttestationPath:   path,
		AttestationSHA256: u8SHA256([]byte(path)),
	}
}

func u8CloneRepair(in *RepairAttestationRecord) *RepairAttestationRecord {
	out := *in
	out.Hops = append([]RepairHop(nil), in.Hops...)
	return &out
}

func assertU8ContinuityRejected(t *testing.T, expected, actual string, records []*RepairAttestationRecord, marker string) {
	t.Helper()
	if _, err := ResolveHashContinuity(expected, actual, records); err == nil {
		t.Fatalf("%s continuity was accepted", marker)
	}
}

func writeU8File(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readU8File(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertU8Bytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got := readU8File(t, path)
	if string(got) != string(want) {
		t.Fatalf("target bytes changed at %s", path)
	}
}

func u8SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
