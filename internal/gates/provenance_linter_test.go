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
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: git %v: %v: %s", marker, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "state.txt"), []byte("state\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "state.txt")
	run("commit", "-qm", "state")
	oid := run("rev-parse", "HEAD")
	stamp := run("show", "-s", "--format=%cI", "HEAD")
	instant, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		t.Fatal(err)
	}
	receipt := []byte("model=mai-code-2\nstatus=pass\n")
	receiptRel := ".gsd/runtime/receipt.json"
	receiptPath := filepath.Join(root, filepath.FromSlash(receiptRel))
	if err := os.MkdirAll(filepath.Dir(receiptPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(receiptPath, receipt, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(receipt)
	summary := MilestoneSummary{
		RawBytes: []byte(fmt.Sprintf("scope=247-S\nevent=%s\n", oid)),
		Scope:    "247-S", SubjectID: "247-S",
		Events:                []CitedPhaseEvent{{EventSeq: 1, TimestampUTC: instant.UTC().Format(time.RFC3339Nano), CommitOID: oid, Phase: "build"}},
		ClaimedDistinctModels: []string{"mai-code-2"},
	}
	report, err := ValidateMilestoneProvenance(context.Background(), root, summary, []CompactReceipt{{
		Path: receiptRel, SHA256Hex: hex.EncodeToString(sum[:]), Scope: "247-S",
		SubjectID: "247-S", ReviewerModels: []string{"mai-code-2"},
	}})
	if err != nil || !report.Valid || report.EventsVerified != 1 || report.ReceiptsVerified != 1 {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
}
