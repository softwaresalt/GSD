package ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const casMarkerPrefix = "229.003-T:"

func reportCASStub(t *testing.T) {
	t.Helper()
	if p := recover(); p != nil {
		want := casMarkerPrefix + t.Name()
		if p != want {
			t.Fatalf("unexpected panic: %v; want %s", p, want)
		}
		t.Fatalf("%s", p)
	}
}

func writeCASFixture(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, rel), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readCASFixture(t *testing.T, root, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCASWriteWithBackoff_UncontendedSuccess(t *testing.T) {
	defer reportCASStub(t)
	root, rel := t.TempDir(), t.Name()+".md"
	writeCASFixture(t, root, rel, []byte("before\n"))
	result, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(pre FilePreState) ([]byte, error) {
		if string(pre.RawBytes) != "before\n" {
			t.Fatalf("pre-state = %q", pre.RawBytes)
		}
		return []byte("\xef\xbb\xbfafter\r\n"), nil
	})
	if err != nil || result.Retries != 0 {
		t.Fatalf("result = %+v, err = %v; want attempt 0 success", result, err)
	}
	got := readCASFixture(t, root, rel)
	if string(got) != "after\n" {
		t.Fatalf("content = %q, want normalized LF", got)
	}
	digest := sha256.Sum256(got)
	if result.SHA256Hex != hex.EncodeToString(digest[:]) {
		t.Fatalf("post-write digest = %q", result.SHA256Hex)
	}
	if _, err := os.Lstat(filepath.Join(root, "."+rel+".lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock remains: %v", err)
	}
}

func TestCASWriteWithBackoff_ContentionSucceedsWithinThreeRetries(t *testing.T) {
	defer reportCASStub(t)
	root, rel := t.TempDir(), t.Name()+".md"
	writeCASFixture(t, root, rel, []byte("initial"))
	lock := filepath.Join(root, "."+rel+".lock")
	lockBytes := []byte("{\"owner_digest\":\"script-owned\"}\n")
	if err := os.WriteFile(lock, lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	var delays []time.Duration
	var snapshots []string
	checks := 0
	cfg := CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			if len(delays) == 1 {
				if got, err := os.ReadFile(lock); err != nil || !bytes.Equal(got, lockBytes) {
					t.Fatalf("script lock changed: %q, %v", got, err)
				}
				if err := os.Remove(lock); err != nil {
					t.Fatal(err)
				}
			}
			return nil
		},
		BeforeCheck2: func() {
			checks++
			if checks == 1 {
				writeCASFixture(t, root, rel, []byte("external"))
			}
		},
	}
	result, err := CASWriteWithBackoff(context.Background(), root, rel, cfg, func(pre FilePreState) ([]byte, error) {
		snapshots = append(snapshots, string(pre.RawBytes))
		return append(append([]byte(nil), pre.RawBytes...), []byte("+ours")...), nil
	})
	if err != nil || result.Retries != 2 {
		t.Fatalf("result = %+v, err = %v; want 2 retries", result, err)
	}
	if len(delays) != 2 || delays[0] != 100*time.Millisecond || delays[1] != 400*time.Millisecond {
		t.Fatalf("delays = %v", delays)
	}
	if len(snapshots) != 3 || snapshots[0] != "initial" || snapshots[1] != "initial" || snapshots[2] != "external" {
		t.Fatalf("snapshots = %v", snapshots)
	}
	if got := string(readCASFixture(t, root, rel)); got != "external+ours" {
		t.Fatalf("lost external update: %q", got)
	}
}

func TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed(t *testing.T) {
	defer reportCASStub(t)
	root, rel := t.TempDir(), t.Name()+".md"
	original := []byte("unchanged")
	writeCASFixture(t, root, rel, original)
	lock := filepath.Join(root, "."+rel+".lock")
	lockBytes := []byte("{\"owner_digest\":\"other\"}\n")
	if err := os.WriteFile(lock, lockBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	var delays []time.Duration
	attempts := 0
	cfg := CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep: func(_ context.Context, d time.Duration) error {
			delays = append(delays, d)
			return nil
		},
	}
	result, err := CASWriteWithBackoff(context.Background(), root, rel, cfg, func(pre FilePreState) ([]byte, error) {
		attempts++
		return []byte("must not be written"), nil
	})
	if !errors.Is(err, ErrCASContentionExhausted) || result.Retries != 3 || attempts != 4 {
		t.Fatalf("result = %+v, err = %v, attempts = %d", result, err, attempts)
	}
	if len(delays) != 3 || delays[0] != 100*time.Millisecond || delays[1] != 400*time.Millisecond || delays[2] != 1600*time.Millisecond {
		t.Fatalf("delays = %v", delays)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, original) {
		t.Fatalf("target changed: %q", got)
	}
	if got, err := os.ReadFile(lock); err != nil || !bytes.Equal(got, lockBytes) {
		t.Fatalf("foreign lock changed: %q, %v", got, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected worktree entries: %v, %v", entries, err)
	}
}

func TestNormalizeManagedTextBytes(t *testing.T) {
	defer reportCASStub(t)
	input := []byte("\xef\xbb\xbfline\r\nnext\r\n")
	for _, tc := range []struct {
		path string
		want []byte
	}{
		{"doc.md", []byte("line\nnext\n")},
		{"script.bat", []byte("line\r\nnext\r\n")},
		{"script.cmd", []byte("line\r\nnext\r\n")},
		{"image.png", input},
		{"data.bin", input},
		{"changes.patch", input},
	} {
		if got := NormalizeManagedTextBytes(tc.path, input); !bytes.Equal(got, tc.want) {
			t.Errorf("%s = %q, want %q", tc.path, got, tc.want)
		}
	}
	root := t.TempDir()
	path := filepath.Join(root, "doc.md")
	if err := AtomicWriteNormalizedText(path, []byte("a\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readCASFixture(t, root, "doc.md"); string(got) != "a\n" {
		t.Fatalf("atomic normalized write = %q", got)
	}
}

func TestCaptureFilePreState(t *testing.T) {
	defer reportCASStub(t)
	root := t.TempDir()
	content := []byte("original\r\n")
	writeCASFixture(t, root, "input.md", content)
	pre, err := CaptureFilePreState(root, "input.md")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	info, err := os.Stat(filepath.Join(root, "input.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !pre.Exists || pre.Size != int64(len(content)) || pre.Mode != info.Mode() || pre.ModTimeUnixNano != info.ModTime().UnixNano() || pre.SHA256Hex != hex.EncodeToString(digest[:]) || !bytes.Equal(pre.RawBytes, content) {
		t.Fatalf("incorrect pre-state: %+v", pre)
	}
	if _, err := CaptureFilePreState(root, filepath.Join("..", "outside")); err == nil {
		t.Fatal("accepted traversal")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "input.md"), link); err == nil {
		if _, err := CaptureFilePreState(root, "link"); err == nil {
			t.Fatal("accepted symlink")
		}
	}
}

func TestComputeBackoffDelay(t *testing.T) {
	defer reportCASStub(t)
	for i, base := range []time.Duration{100 * time.Millisecond, 400 * time.Millisecond, 1600 * time.Millisecond} {
		zero := computeBackoffDelay(i+1, func(p []byte) error { clear(p); return nil })
		if zero != base {
			t.Errorf("retry %d = %v, want %v", i+1, zero, base)
		}
		jittered := computeBackoffDelay(i+1, func(p []byte) error {
			for j := range p {
				p[j] = 0xff
			}
			return nil
		})
		if jittered < base || jittered >= base+50*time.Millisecond {
			t.Errorf("retry %d out of bounds: %v", i+1, jittered)
		}
	}
}

func TestCASBatchWriteWithBackoff(t *testing.T) {
	defer reportCASStub(t)
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("a"))
	writeCASFixture(t, root, "b.md", []byte("b"))
	err := CASBatchWriteWithBackoff(context.Background(), root, []string{"b.md", "a.md"}, CASBackoffConfig{}, func(pre map[string]FilePreState) (map[string][]byte, error) {
		if string(pre["a.md"].RawBytes) != "a" || string(pre["b.md"].RawBytes) != "b" {
			t.Fatalf("wrong batch snapshots: %+v", pre)
		}
		return map[string][]byte{"a.md": []byte("A\r\n"), "b.md": []byte("B\r\n")}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(readCASFixture(t, root, "a.md")) != "A\n" || string(readCASFixture(t, root, "b.md")) != "B\n" {
		t.Fatal("batch did not write normalized values")
	}
}

func TestCASBatchPersistentLockPreservesAllTargets(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("a"))
	writeCASFixture(t, root, "b.md", []byte("b"))
	lock := filepath.Join(root, ".b.md.lock")
	foreign := []byte("{\"owner_digest\":\"foreign\"}\n")
	if err := os.WriteFile(lock, foreign, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	err := CASBatchWriteWithBackoff(context.Background(), root, []string{"b.md", "a.md"}, CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	}, func(pre map[string]FilePreState) (map[string][]byte, error) {
		calls++
		return map[string][]byte{"a.md": []byte("changed"), "b.md": []byte("changed")}, nil
	})
	if !errors.Is(err, ErrCASContentionExhausted) || calls != 4 {
		t.Fatalf("batch contention: calls=%d err=%v", calls, err)
	}
	if string(readCASFixture(t, root, "a.md")) != "a" || string(readCASFixture(t, root, "b.md")) != "b" {
		t.Fatal("contended batch modified target")
	}
	if got, err := os.ReadFile(lock); err != nil || !bytes.Equal(got, foreign) {
		t.Fatalf("foreign lock modified: %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".a.md.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned lock remains: %v", err)
	}
}

func TestCASCooperatingWritersRecomputeAfterLockContention(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	writeCASFixture(t, root, rel, []byte("base"))
	locked, secondSnapshot, firstDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	firstErr := make(chan error, 1)
	go func() {
		_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{
			BeforeCheck2: func() { close(locked); <-secondSnapshot },
		}, func(pre FilePreState) ([]byte, error) {
			return append(pre.RawBytes, '1'), nil
		})
		firstErr <- err
		close(firstDone)
	}()
	<-locked
	calls := 0
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep:     func(context.Context, time.Duration) error { <-firstDone; return nil },
	}, func(pre FilePreState) ([]byte, error) {
		calls++
		if calls == 1 {
			close(secondSnapshot)
		}
		return append(pre.RawBytes, '2'), nil
	})
	if first := <-firstErr; first != nil || err != nil || string(readCASFixture(t, root, rel)) != "base12" {
		t.Fatalf("writers lost update: first=%v second=%v", first, err)
	}
	if calls < 2 {
		t.Fatalf("mutation was not recomputed: %d calls", calls)
	}
}

func TestCASBatchRollbackUsesUnmodifiedSnapshot(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("original"))
	writeCASFixture(t, root, "b.md", []byte("second"))
	oldSync := syncParentDir
	t.Cleanup(func() { syncParentDir = oldSync })
	calls := 0
	syncParentDir = func(string) error {
		calls++
		if calls == 2 {
			return errors.New("injected sync failure")
		}
		return nil
	}
	err := CASBatchWriteWithBackoff(context.Background(), root, []string{"a.md", "b.md"}, CASBackoffConfig{}, func(pre map[string]FilePreState) (map[string][]byte, error) {
		pre["a.md"].RawBytes[0] = 'X'
		delete(pre, "b.md")
		return map[string][]byte{"a.md": []byte("new"), "b.md": []byte("new")}, nil
	})
	if !errors.Is(err, ErrAtomicWriteParentSync) || string(readCASFixture(t, root, "a.md")) != "original" {
		t.Fatalf("snapshot was changed by mutator: %v", err)
	}
}

func TestCASCheck1RetriesAfterSnapshotBecomesStale(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	writeCASFixture(t, root, rel, []byte("before"))
	calls := 0
	result, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	}, func(pre FilePreState) ([]byte, error) {
		calls++
		if calls == 1 {
			writeCASFixture(t, root, rel, []byte("external"))
		}
		return append(pre.RawBytes, '!'), nil
	})
	if err != nil || result.Retries != 1 || calls != 2 || string(readCASFixture(t, root, rel)) != "external!" {
		t.Fatalf("check 1 retry: result=%+v calls=%d err=%v", result, calls, err)
	}
}

func TestCASRejectsSymlinkTargetsAndEscapingParents(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "file.md"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "file.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "dir")); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	for _, path := range []string{"link.md", filepath.Join("dir", "file.md"), filepath.Join("dir", "new.md")} {
		_, err := CASWriteWithBackoff(context.Background(), root, path, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
			t.Fatal("mutation invoked for unsafe path")
			return nil, nil
		})
		if err == nil {
			t.Fatalf("accepted unsafe path %q", path)
		}
	}
	if got, err := os.ReadFile(filepath.Join(outside, "file.md")); err != nil || string(got) != "outside" {
		t.Fatalf("outside target changed: %q, %v", got, err)
	}
}

func TestCASRedMarkersAreDistinct(t *testing.T) {
	names := []string{
		"TestCASWriteWithBackoff_UncontendedSuccess",
		"TestCASWriteWithBackoff_ContentionSucceedsWithinThreeRetries",
		"TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed",
		"TestNormalizeManagedTextBytes",
		"TestCaptureFilePreState",
		"TestComputeBackoffDelay",
		"TestCASBatchWriteWithBackoff",
	}
	seen := map[string]bool{}
	for _, name := range names {
		marker := casMarkerPrefix + name
		if seen[marker] || !strings.HasPrefix(marker, casMarkerPrefix) {
			t.Fatalf("duplicate or invalid marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestCASBatchRejectsInvalidCandidatesBeforeWriting(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("a"))
	writeCASFixture(t, root, "b.md", []byte("b"))
	for _, targets := range [][]string{{"a.md", "a.md"}, {"a.md", "../outside"}} {
		err := CASBatchWriteWithBackoff(context.Background(), root, targets, CASBackoffConfig{}, func(pre map[string]FilePreState) (map[string][]byte, error) {
			return map[string][]byte{"a.md": []byte("changed")}, nil
		})
		if err == nil {
			t.Fatalf("accepted invalid targets %v", targets)
		}
		if got := string(readCASFixture(t, root, "a.md")); got != "a" {
			t.Fatalf("invalid batch modified target: %q", got)
		}
	}
	err := CASBatchWriteWithBackoff(context.Background(), root, []string{"a.md", "b.md"}, CASBackoffConfig{}, func(pre map[string]FilePreState) (map[string][]byte, error) {
		return map[string][]byte{"a.md": []byte("changed")}, nil
	})
	if err == nil || string(readCASFixture(t, root, "a.md")) != "a" {
		t.Fatalf("incomplete batch was not rejected before writing: %v", err)
	}
}

func TestCASBatchRetriesConflictBeforeAnyRename(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("a"))
	writeCASFixture(t, root, "b.md", []byte("b"))
	checks, calls := 0, 0
	cfg := CASBackoffConfig{
		RandBytes: func(p []byte) error { clear(p); return nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
		BeforeCheck2: func() {
			checks++
			if checks == 1 {
				writeCASFixture(t, root, "b.md", []byte("external"))
			}
		},
	}
	err := CASBatchWriteWithBackoff(context.Background(), root, []string{"a.md", "b.md"}, cfg, func(pre map[string]FilePreState) (map[string][]byte, error) {
		calls++
		return map[string][]byte{"a.md": append(pre["a.md"].RawBytes, '!'), "b.md": append(pre["b.md"].RawBytes, '!')}, nil
	})
	if err != nil || calls != 2 || string(readCASFixture(t, root, "a.md")) != "a!" || string(readCASFixture(t, root, "b.md")) != "external!" {
		t.Fatalf("batch retry: calls=%d err=%v", calls, err)
	}
}

func TestCASWriteBatchAndContainmentSafety(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "script.bat", []byte("old"))
	_, err := CASWriteWithBackoff(context.Background(), root, "script.bat", CASBackoffConfig{}, func(pre FilePreState) ([]byte, error) {
		return []byte("\xef\xbb\xbfnew\r\n"), nil
	})
	if err != nil || string(readCASFixture(t, root, "script.bat")) != "new\r\n" {
		t.Fatalf("batch script normalization: %v", err)
	}
	_, err = CASWriteWithBackoff(context.Background(), root, "../outside.md", CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		t.Fatal("mutation called for escaping path")
		return nil, nil
	})
	if err == nil {
		t.Fatal("accepted escaping path")
	}
}

func TestCASBatchRestoresEarlierWriteOnCommittedSyncFailure(t *testing.T) {
	root := t.TempDir()
	writeCASFixture(t, root, "a.md", []byte("a\r\n"))
	writeCASFixture(t, root, "b.md", []byte("b"))
	original, err := os.Stat(filepath.Join(root, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	oldSync := syncParentDir
	t.Cleanup(func() { syncParentDir = oldSync })
	calls := 0
	syncParentDir = func(string) error {
		calls++
		if calls == 2 {
			return errors.New("injected sync failure")
		}
		return nil
	}
	err = CASBatchWriteWithBackoff(context.Background(), root, []string{"a.md", "b.md"}, CASBackoffConfig{}, func(pre map[string]FilePreState) (map[string][]byte, error) {
		return map[string][]byte{"a.md": []byte("A"), "b.md": []byte("B")}, nil
	})
	if !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Fatalf("expected committed sync failure, got %v", err)
	}
	info, err := os.Stat(filepath.Join(root, "a.md"))
	if err != nil || !info.ModTime().Equal(original.ModTime()) || string(readCASFixture(t, root, "a.md")) != "a\r\n" || string(readCASFixture(t, root, "b.md")) != "b" {
		t.Fatalf("batch rollback did not restore original files: %v", err)
	}
}

func TestCASRefusesChangedLockOwnership(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	writeCASFixture(t, root, rel, []byte("old"))
	lock := filepath.Join(root, "."+rel+".lock")
	replacement := []byte("{\"owner_digest\":\"foreign\"}\n")
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{
		BeforeCheck2: func() {
			if err := os.Remove(lock); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(lock, replacement, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}, func(FilePreState) ([]byte, error) { return []byte("new"), nil })
	if err == nil {
		t.Fatal("accepted replaced lock")
	}
	if got := string(readCASFixture(t, root, rel)); got != "old" {
		t.Fatalf("wrote after losing lock: %q", got)
	}
	if got, err := os.ReadFile(lock); err != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("foreign replacement lock modified: %q, %v", got, err)
	}
}
