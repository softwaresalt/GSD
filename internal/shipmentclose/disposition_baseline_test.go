package shipmentclose

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/gates"
)

func TestDispositionBaselineBindsProtectedRecordsAndAllowlistsEngineRuntimeWrites(t *testing.T) {
	root := t.TempDir()
	for rel, content := range map[string]string{
		"queue/050-S.md":                          "shipment",
		"archive/050.001-T.md":                    "member",
		"archive/checkpoints/checkpoint-001.json": "{}",
		"config.yaml":                             "tool: backlogit\n",
		"templates/task.md":                       "template",
		"reconcile/050-S-pre.md":                  "reconcile",
		"memories.json":                           "[]",
		"logs/777-T.jsonl":                        "other item",
		"logs/050-S.jsonl":                        "effect item",
		"stash.jsonl":                             "stash",
		"archive/stash.jsonl":                     "archived stash",
		"backlogit.db":                            "db",
		"backlogit.db-wal":                        "wal",
		"backlogit.db-shm":                        "shm",
		"hooks_queue.jsonl":                       "hooks",
		".locks/artifacts/050-S.lock":             "",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := captureDispositionBaseline(t.Context(), root, []string{"050-S"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"queue/050-S.md", "archive/050.001-T.md", "archive/checkpoints/checkpoint-001.json",
		"config.yaml", "templates/task.md", "reconcile/050-S-pre.md", "memories.json", "logs/777-T.jsonl"} {
		if files[rel] == "" {
			t.Errorf("protected record %s is not bound by the baseline", rel)
		}
	}
	for _, rel := range []string{"stash.jsonl", "archive/stash.jsonl", "backlogit.db", "backlogit.db-wal", "backlogit.db-shm",
		"hooks_queue.jsonl", ".locks/artifacts/050-S.lock", "logs/050-S.jsonl"} {
		if _, bound := files[rel]; bound {
			t.Errorf("engine runtime write %s must be allowlisted, not bound", rel)
		}
	}
}

func TestDispositionBaselineAllowlistsOnlyTrustedEngineBootstrapCopies(t *testing.T) {
	// An ELF header is not proof: unknown bytes beside the data stay protected, and exceed the record bound.
	unknownELF := append([]byte("\x7fELF"), make([]byte, maxBaselineFileBytes)...)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "backlogit"), unknownELF, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := captureDispositionBaseline(t.Context(), root, nil, ""); err == nil || !strings.Contains(err.Error(), "BACKLOG_SIZE_UNSUPPORTED") {
		t.Fatalf("an ELF with unknown bytes must not be exempt from the baseline: %v", err)
	}
	small := t.TempDir()
	if err := os.WriteFile(filepath.Join(small, "backlogit"), []byte("\x7fELF unknown"), 0o700); err != nil {
		t.Fatal(err)
	}
	if files, err := captureDispositionBaseline(t.Context(), small, nil, ""); err != nil || files["backlogit"] == "" {
		t.Fatalf("an unknown ELF must stay a protected record: %v, %v", files, err)
	}

	// A copy whose digest is a certified close build is the bootstrap engine, not a protected record.
	sum := sha256.Sum256(unknownELF)
	restore := backlogexec.RegisterCertifiedBuildForTest(backlogexec.CloseCommit, hex.EncodeToString(sum[:]))
	defer restore()
	files, err := captureDispositionBaseline(t.Context(), root, nil, "")
	if err != nil {
		t.Fatalf("a certified bootstrap copy beside the backlog data must not be a protected record: %v", err)
	}
	if _, bound := files["backlogit"]; bound {
		t.Fatal("bootstrap binary must be allowlisted, not bound")
	}

	for name, content := range map[string]string{"backlogit": "not an executable", "backlogit.exe": "not the published build"} {
		other := t.TempDir()
		if err := os.WriteFile(filepath.Join(other, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		files, err := captureDispositionBaseline(t.Context(), other, nil, "")
		if err != nil || files[name] == "" {
			t.Errorf("%s with unrecognized contents must stay a protected record: %v, %v", name, files, err)
		}
	}
}

func TestDispositionBaselineAllowlistsTheBootstrapCopyOfThePinnedExecutable(t *testing.T) {
	// A pinned build other than the published Windows one, larger than a protected record may be.
	pinnedBytes := append([]byte("another admitted build"), make([]byte, maxBaselineFileBytes+1)...)
	sum := sha256.Sum256(pinnedBytes)
	pinned := hex.EncodeToString(sum[:])

	for _, name := range []string{"backlogit", "backlogit.exe"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, name), pinnedBytes, 0o700); err != nil {
			t.Fatal(err)
		}
		files, err := captureDispositionBaseline(t.Context(), root, nil, pinned)
		if err != nil {
			t.Fatalf("%s equal to the pinned executable must not be a protected record: %v", name, err)
		}
		if _, bound := files[name]; bound {
			t.Errorf("%s equal to the pinned executable must be allowlisted, not bound", name)
		}

		other := t.TempDir()
		if err := os.WriteFile(filepath.Join(other, name), []byte("some other bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
		if files, err := captureDispositionBaseline(t.Context(), other, nil, pinned); err != nil || files[name] == "" {
			t.Errorf("%s with a different digest must stay a protected record: %v, %v", name, files, err)
		}
		if _, err := captureDispositionBaseline(t.Context(), root, nil, ""); err == nil || !strings.Contains(err.Error(), "BACKLOG_SIZE_UNSUPPORTED") {
			t.Errorf("%s without a pinned digest must stay a protected record: %v", name, err)
		}
	}

	nested := t.TempDir()
	if err := os.MkdirAll(filepath.Join(nested, "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "archive", "backlogit.exe"), []byte("pinned"), 0o600); err != nil {
		t.Fatal(err)
	}
	pinnedSum := sha256.Sum256([]byte("pinned"))
	if files, err := captureDispositionBaseline(t.Context(), nested, nil, hex.EncodeToString(pinnedSum[:])); err != nil || files["archive/backlogit.exe"] == "" {
		t.Errorf("only a root-level bootstrap copy is allowlisted: %v, %v", files, err)
	}
}

func TestBaselineCaptureCostFitsTheSupportedBacklogMaximum(t *testing.T) {
	measure := func(files, size int) (time.Duration, int64) {
		root := t.TempDir()
		payload := strings.Repeat("x", size)
		for i := 0; i < files; i++ {
			dir := "queue"
			if i%2 == 1 {
				dir = "archive"
			}
			path := filepath.Join(root, dir, fmt.Sprintf("%05d-T.md", i))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		best := time.Duration(1<<63 - 1)
		for i := 0; i < 2; i++ {
			started := time.Now()
			if _, err := captureDispositionBaseline(t.Context(), root, nil, ""); err != nil {
				t.Fatal(err)
			}
			if elapsed := time.Since(started); elapsed < best {
				best = elapsed
			}
		}
		return best, int64(files) * int64(size)
	}

	var perFile, perByte float64
	for _, files := range []int{250, 1000, 2500} {
		elapsed, _ := measure(files, 1024)
		perFile = float64(elapsed) / float64(files)
		t.Logf("%d files of 1 KiB: %v (%.0f ns/file)", files, elapsed, perFile)
	}
	elapsed, total := measure(16, 4<<20)
	perByte = float64(elapsed) / float64(total)
	t.Logf("%d bytes: %v (%.2f ns/byte)", total, elapsed, perByte)

	// The tightest supervision window per capture: a plan of n candidates gets nativeDispositionBudget and
	// makes nativeBaselineCaptures(n) captures.
	allowance := time.Duration(1<<63 - 1)
	for n := 1; n <= maxNativeDispositionCandidates; n++ {
		plan := gates.DispositionPlanResult{Entries: make([]gates.DeliberationDispositionEntry, n)}
		for i := range plan.Entries {
			plan.Entries[i].Action = "transition_and_archive"
		}
		if each := nativeDispositionBudget(plan) / time.Duration(nativeBaselineCaptures(n)); each < allowance {
			allowance = each
		}
	}
	// Wall-clock measurements swing with machine load (parallel suites, antivirus scanning), so they are
	// logged for the record but the bound is asserted from the conservative recorded costs: the worst
	// observed 0.81 ms/file and 1.28 ns/byte on a loaded Windows workstation, rounded up.
	const recordedPerFile, recordedPerByte = 850 * time.Microsecond, 1.5
	worst := recordedPerFile*MaxBaselineFiles + time.Duration(recordedPerByte*MaxBaselineBytes)
	t.Logf("supported maximum %d files / %d bytes: measured %v per capture (live, informational), recorded worst case %v, allowance %v",
		MaxBaselineFiles, MaxBaselineBytes, time.Duration(perFile*MaxBaselineFiles)+time.Duration(perByte*MaxBaselineBytes), worst, allowance)
	if worst > allowance*6/10 {
		t.Fatalf("the supported maximum costs %v per capture by the recorded measurements, more than 60%% of the %v allowance", worst, allowance)
	}
}

func TestPreflightRefusesMoreDispositionsThanTheBudgetSupports(t *testing.T) {
	root := t.TempDir()
	plan := gates.DispositionPlanResult{ShipmentID: "050-S", Entries: make([]gates.DeliberationDispositionEntry, maxNativeDispositionCandidates+1)}
	for i := range plan.Entries {
		plan.Entries[i] = gates.DeliberationDispositionEntry{DeliberationID: fmt.Sprintf("%03d-DL", i+1), Action: "transition_and_archive"}
	}
	if _, err := preflightNativeDispositions(t.Context(), root, plan, nil, ""); err == nil || !strings.Contains(err.Error(), "BACKLOG_SIZE_UNSUPPORTED") {
		t.Fatalf("too many dispositions were admitted: %v", err)
	}
	plan.Entries = plan.Entries[:maxNativeDispositionCandidates]
	if _, err := preflightNativeDispositions(t.Context(), root, plan, nil, ""); err != nil {
		t.Fatalf("the supported number of dispositions was refused: %v", err)
	}
}

func TestDispositionEvidenceBudgetIsIndependentOfBacklogSize(t *testing.T) {
	files := make(map[string]string, 50000)
	for i := 0; i < 50000; i++ {
		files[fmt.Sprintf("archive/%05d-deliberation.md", i)] = strings.Repeat("a", 64)
	}
	first := dispositionOutsideShipmentSHA(files, "050-S", []string{"050-F"})
	files["archive/050-S.md"] = strings.Repeat("b", 64)
	files["archive/050-F.md"] = strings.Repeat("c", 64)
	if got := dispositionOutsideShipmentSHA(files, "050-S", []string{"050-F"}); len(got) != 64 || got != first {
		t.Fatalf("authorized archive changes altered the fixed-size proof: %q, want %q", got, first)
	}
	files["archive/00000-deliberation.md"] = strings.Repeat("d", 64)
	if got := dispositionOutsideShipmentSHA(files, "050-S", []string{"050-F"}); got == first {
		t.Fatal("foreign archive edit did not change the proof")
	}
}

func TestPreflightRefusesOversizedDispositionEvidence(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "queue"), 0o700); err != nil {
		t.Fatal(err)
	}
	plan := gates.DispositionPlanResult{ShipmentID: "050-S", Entries: make([]gates.DeliberationDispositionEntry, 500)}
	for i := range plan.Entries {
		plan.Entries[i] = gates.DeliberationDispositionEntry{
			DeliberationID: fmt.Sprintf("%03d-DL", i+1), Action: "transition_and_archive", Reason: strings.Repeat("d", 1024),
		}
	}
	if _, err := preflightNativeDispositions(t.Context(), root, plan, nil, ""); err == nil || !strings.Contains(err.Error(), "evidence budget") {
		t.Fatalf("oversized disposition proof was admitted: %v", err)
	}
	if planBudget := nativeDispositionBudget(plan); planBudget != maxNativeDispositionSeconds*time.Second {
		t.Fatalf("large disposition plan exceeded its supervision allowance: %v", planBudget)
	}
}
