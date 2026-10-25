package shipmentclose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedactEventLogAndProbe(t *testing.T) {
	raw := `Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9 api_key="secret12345" ghp_1234567890abcdefghijklmnopqrstuv`
	redacted := Redact(raw)
	if strings.Contains(redacted, "eyJhbGci") || strings.Contains(redacted, "secret12345") || strings.Contains(redacted, "ghp_") {
		t.Fatalf("expected all secrets redacted, got %q", redacted)
	}

	tmp := t.TempDir()
	logPath := filepath.Join(tmp, "events.jsonl")
	el, err := OpenEventLog(logPath, "100-S", "run123")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = el.Append("pre_close", map[string]any{"step": 1})
	_, _ = el.Append("post_close", map[string]any{"step": 2})

	records, err := ReadEventLog(logPath)
	if err != nil || len(records) != 2 {
		t.Fatalf("ReadEventLog failed: %v, %v", records, err)
	}
	if ok, reason := VerifyEventLogChain(records); !ok {
		t.Fatalf("VerifyEventLogChain failed: %s", reason)
	}

	probe := ProbeEngineActivity(tmp)
	if probe.EngineActive {
		t.Fatalf("expected idle engine in empty dir, got %+v", probe)
	}
}

func TestClassifyOnlyMutatingPollAndRecover(t *testing.T) {
	tmp := t.TempDir()
	qDir := filepath.Join(tmp, ".backlogit", "queue")
	aDir := filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)

	shipMD := "---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
	memMD := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "050-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(memMD), 0o644)

	sha := strings.Repeat("b", 40)
	resolved := ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("c", 64)}

	// 1. Classify-only selects CASCADE (exit 0)
	cOut := RunClassifyOnly(tmp, "050-S", "050-F", sha, resolved, false)
	if cOut.ExitCode != ExitOK || cOut.SelectedClosePath == nil || *cOut.SelectedClosePath != "cascade" {
		t.Fatalf("expected classify-only exit 0 cascade, got %+v", cOut)
	}

	// 2. Mutating run with mocked subprocess that moves 050-S to archive/
	origExec := ExecuteShipSubprocessFunc
	defer func() { ExecuteShipSubprocessFunc = origExec }()
	ExecuteShipSubprocessFunc = func(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
		archivedShip := "---\nid: 050-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
		_ = os.WriteFile(filepath.Join(aDir, "050-S.md"), []byte(archivedShip), 0o644)
		_ = os.Remove(filepath.Join(qDir, "050-S.md"))
		return 0, `{"status":"shipped"}`, "", false
	}

	mOut := RunCascadeClose(RunCascadeCloseOptions{
		Workspace:  tmp,
		ShipmentID: "050-S",
		FeatureID:  "050-F",
		MergeSHA:   sha,
		Message:    "Ship 050-S",
		Author:     "ship",
		Resolved:   resolved,
		Timeout:    60,
	})
	if mOut.ExitCode != ExitOK || mOut.PostconditionVerdict == nil || *mOut.PostconditionVerdict != "pass" {
		t.Fatalf("expected mutating cascade-close exit 0 pass, got %+v", mOut)
	}

	// 3. Poll completed run returns exit 0 from journal_outcome
	pOut := PollCascadeClose(tmp, "050-S", "050-F", 0)
	if pOut.ExitCode != ExitOK || pOut.OutcomeSource == nil || *pOut.OutcomeSource != "journal_outcome" {
		t.Fatalf("expected poll exit 0 journal_outcome, got %+v", pOut)
	}
}
