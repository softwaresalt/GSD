package shipmentclose

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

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
	if _, _, err := preflightNativeDispositions(t.Context(), root, plan, nil); err == nil || !strings.Contains(err.Error(), "evidence budget") {
		t.Fatalf("oversized disposition proof was admitted: %v", err)
	}
	if planBudget := nativeDispositionBudget(plan); planBudget != maxNativeDispositionSeconds*time.Second {
		t.Fatalf("large disposition plan exceeded its supervision allowance: %v", planBudget)
	}
}
