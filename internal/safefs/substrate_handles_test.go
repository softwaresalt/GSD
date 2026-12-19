package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpsCaptureFilePreStateAndDriveRelativeContainment(t *testing.T) {
	const marker = "234.013-T:TestOpsCaptureFilePreStateAndDriveRelativeContainment"

	ws := t.TempDir()
	target := filepath.Join(ws, "sample.txt")
	if err := os.WriteFile(target, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	pre, err := CaptureFilePreState(ws, "sample.txt")
	if err != nil || !pre.Exists || pre.SHA256Hex == "" {
		t.Fatalf("%s: CaptureFilePreState = %+v, %v", marker, pre, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatalf("%s: os.Remove(target) failed (handle leaked): %v", marker, err)
	}

	for _, tc := range []struct {
		cand      string
		wantDrive bool
		wantAmbig bool
	}{
		{"C:foo", true, true},
		{"Z:", true, true},
		{`\\server\share`, false, true},
		{`C:\foo`, false, false},
		{"C:/foo", false, false},
	} {
		if got := ClassifyDriveRelativeCandidate(tc.cand); got != tc.wantDrive {
			t.Fatalf("%s: ClassifyDriveRelativeCandidate(%q) = %t, want %t", marker, tc.cand, got, tc.wantDrive)
		}
		if got := isWindowsNonLocalOrAmbiguous(tc.cand); got != tc.wantAmbig {
			t.Fatalf("%s: isWindowsNonLocalOrAmbiguous(%q) = %t, want %t", marker, tc.cand, got, tc.wantAmbig)
		}
	}
}

func TestReadBoundedJSONAndVerifyClosedReportsCloseFailure(t *testing.T) {
	const marker = "234.012-T:TestOpsBoundedReaderAndExecReleaseFileHandles"
	tmp := t.TempDir()
	validJSON := filepath.Join(tmp, "valid.json")

	origClose := closeBoundedJSONFile
	t.Cleanup(func() { closeBoundedJSONFile = origClose })
	wantCloseErr := errors.New("injected close failure")
	closeBoundedJSONFile = func(f *os.File) error {
		_ = f.Close()
		return wantCloseErr
	}
	if err := os.WriteFile(validJSON, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, cerr := ReadBoundedJSONAndVerifyClosed(validJSON, BoundedLimits{MaxBytes: 1024, MaxDepth: 16})
	if !errors.Is(cerr, wantCloseErr) {
		t.Fatalf("%s: ReadBoundedJSONAndVerifyClosed close error = %v, want %v", marker, cerr, wantCloseErr)
	}
}

func TestBoundedReaderReleasesFileHandles(t *testing.T) {
	const marker = "234.012-T:TestOpsBoundedReaderAndExecReleaseFileHandles"
	tmp := t.TempDir()

	validJSON := filepath.Join(tmp, "valid.json")
	if err := os.WriteFile(validJSON, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ReadBoundedJSONAndVerifyClosed(validJSON, BoundedLimits{MaxBytes: 1024, MaxDepth: 16})
	if err != nil || res.Quarantine != nil {
		t.Fatalf("%s: ReadBoundedJSONAndVerifyClosed = %+v, %v", marker, res, err)
	}
	if err := os.Remove(validJSON); err != nil {
		t.Fatalf("%s: os.Remove(validJSON) failed: %v", marker, err)
	}

	oversizedJSON := filepath.Join(tmp, "oversized.json")
	if err := os.WriteFile(oversizedJSON, []byte(`{"data":"`+strings.Repeat("x", 2048)+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	overRes := ReadBoundedJSON(oversizedJSON, BoundedLimits{MaxBytes: 128, MaxDepth: 16})
	if overRes.Quarantine == nil || overRes.Quarantine.Reason != QuarantineOversized {
		t.Fatalf("%s: expected QuarantineOversized, got %+v", marker, overRes)
	}
	if err := os.Remove(oversizedJSON); err != nil {
		t.Fatalf("%s: os.Remove(oversizedJSON) failed (handle leaked): %v", marker, err)
	}
}
