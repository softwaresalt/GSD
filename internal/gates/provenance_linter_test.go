package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateMilestoneProvenance(t *testing.T) {
	const marker = "240.005-T:TestValidateMilestoneProvenance"
	root := t.TempDir()
	runGit := func(extraEnv []string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		cmd.Env = append(cmd.Env, extraEnv...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: git %v: %v: %s", marker, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit(nil, "init", "-q")
	if err := os.WriteFile(filepath.Join(root, "state.txt"), []byte("state\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	originalDate := "2026-11-22T12:00:00+00:00"
	runGit(nil, "add", "state.txt")
	runGit([]string{"GIT_AUTHOR_DATE=" + originalDate, "GIT_COMMITTER_DATE=" + originalDate}, "commit", "-qm", "state")
	oid := runGit(nil, "rev-parse", "HEAD")
	stamp := runGit(nil, "show", "-s", "--format=%cI", "HEAD")
	instant, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		t.Fatal(err)
	}

	receiptRel := ".gsd/runtime/receipt.json"
	receiptPath := filepath.Join(root, filepath.FromSlash(receiptRel))
	receipt := []byte("scope=247-S\nsubject_id=247-S\nmodel=mai-code-2\nstatus=pass\n")
	if err := os.MkdirAll(filepath.Dir(receiptPath), 0o700); err != nil {
		t.Fatal(err)
	}
	writeReceipt := func(raw []byte) {
		t.Helper()
		if err := os.WriteFile(receiptPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeReceipt(receipt)
	receiptDigest := sha256.Sum256(receipt)

	validSummary := func() MilestoneSummary {
		return MilestoneSummary{
			RawBytes:  []byte(fmt.Sprintf("scope=247-S\nevent=%s\n", oid)),
			Scope:     "247-S",
			SubjectID: "247-S",
			Events: []CitedPhaseEvent{{
				EventSeq: 1, TimestampUTC: instant.UTC().Format(time.RFC3339Nano),
				CommitOID: oid, Phase: "build",
			}},
			ClaimedDistinctModels: []string{"mai-code-2"},
			ModelClaims: []ModelClaim{{
				ModelFamily: "mai-code-2", ReceiptPath: receiptRel,
			}},
			Receipts: []string{receiptRel},
		}
	}
	validReceipt := func() CompactReceipt {
		return CompactReceipt{
			Path: receiptRel, SHA256Hex: hex.EncodeToString(receiptDigest[:]),
			Scope: "247-S", SubjectID: "247-S", ReviewerModels: []string{"mai-code-2"},
		}
	}

	t.Run("valid", func(t *testing.T) {
		report, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{validReceipt()})
		if err != nil || !report.Valid || report.EventsVerified != 1 || report.ReceiptsVerified != 1 || report.ModelsVerified != 1 {
			t.Fatalf("%s: report=%#v err=%v", marker, report, err)
		}
	})

	t.Run("strict receipt linkage and evidence", func(t *testing.T) {
		withoutOuterMetadata := validReceipt()
		withoutOuterMetadata.Scope = ""
		withoutOuterMetadata.SubjectID = ""
		withoutOuterMetadata.ReviewerModels = nil
		withoutOuterMetadata.Models = nil
		if report, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{withoutOuterMetadata}); err != nil ||
			!report.Valid {
			t.Fatalf("%s: receipt bytes did not establish metadata: %#v %v", marker, report, err)
		}
		withoutLink := validSummary()
		withoutLink.Receipts = nil
		if report, err := ValidateMilestoneProvenance(context.Background(), root, withoutLink, []CompactReceipt{validReceipt()}); err == nil || report.Valid {
			t.Fatalf("%s: unlinked receipt accepted: %#v %v", marker, report, err)
		}
		unbackedClaim := validSummary()
		unbackedClaim.ModelClaims[0].ModelFamily = "forged-model"
		unbackedClaim.ClaimedDistinctModels = []string{"forged-model"}
		if _, err := ValidateMilestoneProvenance(context.Background(), root, unbackedClaim, []CompactReceipt{validReceipt()}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_UNBACKED_MODEL_CLAIM") {
			t.Fatalf("%s: forged model accepted: %v", marker, err)
		}
		badPath := validSummary()
		badPath.ModelClaims[0].ReceiptPath = "../outside"
		if _, err := ValidateMilestoneProvenance(context.Background(), root, badPath, []CompactReceipt{validReceipt()}); err == nil {
			t.Fatalf("%s: escaping model receipt accepted", marker)
		}
		emptyReceipt := append([]byte(nil), receipt...)
		writeReceipt(nil)
		if _, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{validReceipt()}); err == nil {
			t.Fatalf("%s: empty receipt accepted", marker)
		}
		writeReceipt(emptyReceipt)
	})

	t.Run("receipt bytes govern scope subject and models", func(t *testing.T) {
		jsonReceipt := []byte("{\n  \"scope\": \"247-S\",\n  \"subject_id\": \"247-S\",\n  \"reviewer_models\": [\"mai-code-2\"],\n  \"status\": \"pass\"\n}\n")
		writeReceipt(jsonReceipt)
		jsonDigest := sha256.Sum256(jsonReceipt)
		jsonCitation := validReceipt()
		jsonCitation.SHA256Hex = hex.EncodeToString(jsonDigest[:])
		if report, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{jsonCitation}); err != nil ||
			!report.Valid {
			t.Fatalf("%s: structured receipt metadata was not verified: %#v %v", marker, report, err)
		}
		writeReceipt(receipt)

		fabricated := validReceipt()
		fabricated.ReviewerModels = []string{"forged-model"}
		fabricated.Models = nil
		if _, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{fabricated}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_RECEIPT_METADATA_MISMATCH") {
			t.Fatalf("%s: outer-only model fabrication accepted: %v", marker, err)
		}

		unbound := []byte("model=mai-code-2\nstatus=pass\n")
		writeReceipt(unbound)
		unboundDigest := sha256.Sum256(unbound)
		unboundReceipt := validReceipt()
		unboundReceipt.SHA256Hex = hex.EncodeToString(unboundDigest[:])
		if _, err := ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{unboundReceipt}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_RECEIPT_METADATA_MISSING") {
			t.Fatalf("%s: receipt without byte-bound scope/subject accepted: %v", marker, err)
		}
		writeReceipt(receipt)
	})

	t.Run("bounded and strict event sequence", func(t *testing.T) {
		empty := validSummary()
		empty.RawBytes = nil
		empty.CanonicalBody = []byte{}
		empty.Body = []byte{}
		empty.Payload = []byte{}
		empty.Events = nil
		empty.ClaimedDistinctModels = nil
		empty.ModelClaims = nil
		empty.Receipts = nil
		if _, err := ValidateMilestoneProvenance(context.Background(), root, empty, nil); err == nil {
			t.Fatalf("%s: empty provenance accepted", marker)
		}
		oversized := validSummary()
		oversized.RawBytes = []byte(strings.Repeat("x", MaxCanonicalSummaryBytes+1))
		if _, err := ValidateMilestoneProvenance(context.Background(), root, oversized, []CompactReceipt{validReceipt()}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_SUMMARY_OVERSIZED") {
			t.Fatalf("%s: oversized summary accepted: %v", marker, err)
		}
		invalidSequence := validSummary()
		invalidSequence.Events[0].EventSeq = 2
		if _, err := ValidateMilestoneProvenance(context.Background(), root, invalidSequence, []CompactReceipt{validReceipt()}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_EVENT_SEQUENCE_INVALID") {
			t.Fatalf("%s: non-contiguous event accepted: %v", marker, err)
		}
		invalidTimestamp := validSummary()
		invalidTimestamp.Events[0].TimestampUTC = "2026-11-22 12:00:00"
		if _, err := ValidateMilestoneProvenance(context.Background(), root, invalidTimestamp, []CompactReceipt{validReceipt()}); err == nil {
			t.Fatalf("%s: unparseable timestamp accepted", marker)
		}
	})

	t.Run("replacement commit cannot forge timestamp", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(root, "replacement.txt"), []byte("replacement\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(nil, "add", "replacement.txt")
		replacementDate := "2026-11-22T13:00:00+00:00"
		runGit([]string{"GIT_AUTHOR_DATE=" + replacementDate, "GIT_COMMITTER_DATE=" + replacementDate}, "commit", "-qm", "replacement")
		replacement := runGit(nil, "rev-parse", "HEAD")
		runGit(nil, "replace", oid, replacement)
		t.Setenv("GIT_REPLACE_REF_BASE", filepath.Join(root, ".git", "refs", "replace"))
		invalid := validSummary()
		invalid.Events[0].TimestampUTC = "2026-11-22T13:00:00Z"
		if _, err := ValidateMilestoneProvenance(context.Background(), root, invalid, []CompactReceipt{validReceipt()}); err == nil ||
			!strings.Contains(err.Error(), "PROVENANCE_COMMIT_TIMESTAMP_MISMATCH") {
			t.Fatalf("%s: replacement timestamp forged success: %v", marker, err)
		}
	})

	t.Run("secret diagnostics are redacted", func(t *testing.T) {
		secret := "ghp_" + strings.Repeat("A", 24)
		secretSummary := validSummary()
		secretSummary.RawBytes = append(secretSummary.RawBytes, []byte(secret)...)
		_, err := ValidateMilestoneProvenance(context.Background(), root, secretSummary, []CompactReceipt{validReceipt()})
		if err == nil || !strings.Contains(err.Error(), "PROVENANCE_SECRET_DETECTED") || strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: secret diagnostic was not redacted: %v", marker, err)
		}

		secretReceipt := append([]byte("receipt\n"), []byte(secret)...)
		writeReceipt(secretReceipt)
		secretHash := sha256.Sum256(secretReceipt)
		receiptCitation := validReceipt()
		receiptCitation.SHA256Hex = hex.EncodeToString(secretHash[:])
		_, err = ValidateMilestoneProvenance(context.Background(), root, validSummary(), []CompactReceipt{receiptCitation})
		if err == nil || !strings.Contains(err.Error(), "PROVENANCE_SECRET_DETECTED") || strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: receipt secret diagnostic was not redacted: %v", marker, err)
		}
	})
}
