package safefs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

func mustOpenRoot(t *testing.T, path string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	return root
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

func TestCASReadOnlyGuardsAndAbsentNoop(t *testing.T) {
	root := t.TempDir()
	guardDir := filepath.Join(root, "foreign")
	if err := os.Mkdir(guardDir, 0o700); err != nil {
		t.Fatal(err)
	}
	guard := filepath.Join("foreign", "guard")
	writeCASFixture(t, root, guard, []byte("untouched"))
	result, err := CASWriteWithBackoff(t.Context(), root, "target", CASBackoffConfig{
		ReadOnlyGuards: true, AdditionalGuards: []string{guard, "foreign/missing"},
		AdditionalGuardSHA256: map[string]string{guard: func() string {
			sum := sha256.Sum256([]byte("untouched"))
			return hex.EncodeToString(sum[:])
		}()},
		AdditionalGuardAbsent: map[string]bool{"foreign/missing": true},
	}, func(pre FilePreState) ([]byte, error) {
		if pre.Exists {
			t.Fatal("unexpected target")
		}
		return nil, ErrCASNoop
	})
	if err != nil || result.RawBytes != nil || result.SHA256Hex != "" {
		t.Fatalf("absent no-op = %+v, %v", result, err)
	}
	entries, err := os.ReadDir(guardDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "guard" {
		t.Fatalf("read-only guards changed their directory: %v, %v", entries, err)
	}
}

func TestCASReadOnlyGuardsObserveDriftWithoutWritingBacklogLocks(t *testing.T) {
	root := t.TempDir()
	guard := ".backlog/archive/checkpoints/session.json"
	target := ".gsd/amendment.json"
	for _, rel := range []string{guard, target} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeCASFixture(t, root, guard, []byte("old guard"))
	expected := sha256.Sum256([]byte("old guard"))
	var retried bool
	cfg := CASBackoffConfig{
		ReadOnlyGuards:        true,
		AdditionalGuards:      []string{guard},
		AdditionalGuardSHA256: map[string]string{guard: hex.EncodeToString(expected[:])},
		Sleep: func(context.Context, time.Duration) error {
			retried = true
			return nil
		},
		BeforeCheck2: func() {
			entries, err := os.ReadDir(filepath.Dir(filepath.Join(root, guard)))
			if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(guard) {
				t.Fatalf("unexpected files beside read-only guard: %v, %v", entries, err)
			}
			if _, err := os.Stat(filepath.Join(root, ".gsd", ".amendment.json.lock")); err != nil {
				t.Fatalf("publication target was not locked: %v", err)
			}
			writeCASFixture(t, root, guard, []byte("new guard"))
		},
	}
	_, err := CASWriteWithBackoff(t.Context(), root, target, cfg, func(FilePreState) ([]byte, error) {
		return []byte("would publish"), nil
	})
	if err == nil || !retried || !strings.Contains(err.Error(), "does not match the expected bytes") {
		t.Fatalf("stale guard was not refused: retried=%v, err=%v", retried, err)
	}
	if _, err := os.Stat(filepath.Join(root, target)); !os.IsNotExist(err) {
		t.Fatalf("stale publication target was created: %v", err)
	}
	cfg.BeforeCheck2 = nil
	cfg.AdditionalGuardSHA256 = nil
	_, err = CASWriteWithBackoff(t.Context(), root, target, cfg, func(pre FilePreState) ([]byte, error) {
		if pre.Exists {
			t.Fatal("expected absent publication target")
		}
		return nil, ErrCASNoop
	})
	if err != nil {
		t.Fatalf("an absent target cannot be left unchanged: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, target)); !os.IsNotExist(err) {
		t.Fatalf("no-op created the absent publication target: %v", err)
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

func TestCASBatchPublishOrderControlsWritesNotLocksAndRollsBack(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"a", "z"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeCASFixture(t, root, "z/first.md", []byte("first"))
	writeCASFixture(t, root, "a/second.md", []byte("second"))
	targets := []string{"a/second.md", "z/first.md"}
	candidates := func(map[string]FilePreState) (map[string][]byte, error) {
		return map[string][]byte{"z/first.md": []byte("new first"), "a/second.md": []byte("new second")}, nil
	}

	var locks, syncs []string
	oldLock, oldSync := testHookOnSharedLockPublished, syncParentDir
	t.Cleanup(func() { testHookOnSharedLockPublished, syncParentDir = oldLock, oldSync })
	testHookOnSharedLockPublished = func(lockPath string) { locks = append(locks, filepath.Base(filepath.Dir(lockPath))) }
	syncParentDir = func(dir string) error {
		if base := filepath.Base(dir); len(syncs) == 0 || syncs[len(syncs)-1] != base {
			syncs = append(syncs, base)
		}
		return nil
	}

	cfg := CASBackoffConfig{PublishOrder: []string{"z/first.md", "a/second.md"}}
	if err := CASBatchWriteWithBackoff(context.Background(), root, targets, cfg, candidates); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(locks, ","); got != "a,z" {
		t.Fatalf("lock order must stay sorted: %s", got)
	}
	if got := strings.Join(syncs, ","); got != "z,a" {
		t.Fatalf("writes must follow the publish order: %s", got)
	}

	writeCASFixture(t, root, "z/first.md", []byte("first"))
	writeCASFixture(t, root, "a/second.md", []byte("second"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := false
	syncParentDir = func(string) error {
		if !cancelled && string(readCASFixture(t, root, "z/first.md")) == "new first" {
			cancelled = true
			cancel()
		}
		return nil
	}
	err := CASBatchWriteWithBackoff(ctx, root, targets, cfg, candidates)
	if !cancelled || !errors.Is(err, context.Canceled) {
		t.Fatalf("failure after the first write: cancelled=%v err=%v", cancelled, err)
	}
	if string(readCASFixture(t, root, "z/first.md")) != "first" || string(readCASFixture(t, root, "a/second.md")) != "second" {
		t.Fatal("first published target was not rolled back")
	}

	cfg.PublishOrder = []string{"z/first.md"}
	if err := CASBatchWriteWithBackoff(context.Background(), root, targets, cfg, candidates); err == nil {
		t.Fatal("publish order that omits a target must be rejected")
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

func TestCASWriteResultUsesPostRenameValidatedBytes(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	writeCASFixture(t, root, rel, []byte("before\r\n"))
	result, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("after\n"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("after\n")
	wantSum := sha256.Sum256(want)
	if !bytes.Equal(result.RawBytes, want) || result.SHA256Hex != hex.EncodeToString(wantSum[:]) {
		t.Fatalf("CAS publication evidence diverged: result=%+v want=%q", result, want)
	}
	result.RawBytes[0] = 'X'
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, want) {
		t.Fatalf("returned bytes alias committed storage: %q", got)
	}
}

func TestCASWriteSingleTargetRollbackPreservesBytesAndSyncClassification(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	original := []byte("original\r\n")
	writeCASFixture(t, root, rel, original)
	oldSync := syncParentDir
	t.Cleanup(func() { syncParentDir = oldSync })
	syncParentDir = func(string) error { return errors.New("injected durable sync failure") }

	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("replacement\n"), nil
	})
	if !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Fatalf("post-rename rollback lost sync classification: %v", err)
	}
	if !strings.Contains(err.Error(), "CAS rollback failed") {
		t.Fatalf("rollback sync failure was not classified: %v", err)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, original) {
		t.Fatalf("post-rename rollback corrupted existing bytes: %q", got)
	}
}

func TestCASWriteSingleTargetRollsBackPostRenameCheckFailure(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	original := []byte("original")
	writeCASFixture(t, root, rel, original)
	oldAfter := testHookAfterCASRename
	t.Cleanup(func() { testHookAfterCASRename = oldAfter })
	checkErr := errors.New("injected post-rename check failure")
	testHookAfterCASRename = func(path string) error {
		if filepath.ToSlash(path) == rel {
			return checkErr
		}
		return nil
	}

	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("replacement"), nil
	})
	if !errors.Is(err, checkErr) {
		t.Fatalf("post-rename check failure lost classification: %v", err)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, original) {
		t.Fatalf("post-rename check failure retained candidate bytes: %q", got)
	}
}

func TestCASWriteSingleTargetRollsBackTransientPostRenameCaptureFailure(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	original := []byte("original")
	writeCASFixture(t, root, rel, original)
	oldAfter := testHookAfterCASRename
	oldCapture := testHookCaptureFilePreState
	t.Cleanup(func() {
		testHookAfterCASRename = oldAfter
		testHookCaptureFilePreState = oldCapture
	})
	failCapture := false
	testHookAfterCASRename = func(path string) error {
		if filepath.ToSlash(path) == rel {
			failCapture = true
		}
		return nil
	}
	captureErr := errors.New("injected post-rename capture failure")
	testHookCaptureFilePreState = func(path string) error {
		if failCapture && path == rel {
			failCapture = false
			return captureErr
		}
		return nil
	}

	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("replacement"), nil
	})
	if !errors.Is(err, captureErr) {
		t.Fatalf("post-rename capture failure lost classification: %v", err)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, original) {
		t.Fatalf("capture failure retained candidate bytes: %q", got)
	}
}

func TestCASWritePostRenameCaptureFailurePreservesCommittedWriteClassification(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	original := []byte("original")
	writeCASFixture(t, root, rel, original)
	oldAfter := testHookAfterCASRename
	oldCapture := testHookCaptureFilePreState
	oldSync := syncParentDir
	t.Cleanup(func() {
		testHookAfterCASRename = oldAfter
		testHookCaptureFilePreState = oldCapture
		syncParentDir = oldSync
	})
	failCapture := false
	syncCalls := 0
	syncParentDir = func(string) error {
		syncCalls++
		if syncCalls == 1 {
			return ErrAtomicWriteParentSync
		}
		return nil
	}
	testHookAfterCASRename = func(path string) error {
		if filepath.ToSlash(path) == rel {
			failCapture = true
		}
		return nil
	}
	captureErr := errors.New("injected post-rename capture failure")
	testHookCaptureFilePreState = func(path string) error {
		if failCapture && path == rel {
			failCapture = false
			return captureErr
		}
		return nil
	}

	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("replacement"), nil
	})
	if !errors.Is(err, ErrAtomicWriteParentSync) || !errors.Is(err, captureErr) {
		t.Fatalf("post-rename capture obscured joined classifications: %v", err)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, original) {
		t.Fatalf("post-rename rollback did not restore original bytes: %q", got)
	}
	if errors.Is(err, ErrCASRollbackTerminal) {
		t.Fatalf("successful rollback was misclassified as terminal: %v", err)
	}
}

func TestCASWriteSingleTargetDigestMismatchRefusesForeignBytes(t *testing.T) {
	root, rel := t.TempDir(), "doc.md"
	original := []byte("original")
	foreign := []byte("foreign-uncooperative-write")
	writeCASFixture(t, root, rel, original)
	oldAfter := testHookAfterCASRename
	t.Cleanup(func() { testHookAfterCASRename = oldAfter })
	testHookAfterCASRename = func(path string) error {
		if filepath.ToSlash(path) == rel {
			writeCASFixture(t, root, rel, foreign)
		}
		return nil
	}
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("replacement"), nil
	})
	if err == nil || !strings.Contains(err.Error(), "validated candidate") {
		t.Fatalf("digest mismatch was not fail-closed: %v", err)
	}
	if !errors.Is(err, ErrCASRollbackTerminal) {
		t.Fatalf("refused rollback was not terminal: %v", err)
	}
	if got := readCASFixture(t, root, rel); !bytes.Equal(got, foreign) {
		t.Fatalf("rollback overwrote foreign post-rename bytes: %q", got)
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

func TestCASWriteAmendmentStoreIsByteExact(t *testing.T) {
	root, rel := t.TempDir(), ".gsd/checkpoints/amendments/.backlogit/x.amendment.json"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(rel))), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("\xef\xbb\xbf{\r\n\"a\": 1\r\n}\r\n")
	if _, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return want, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := readCASFixture(t, root, filepath.FromSlash(rel)); !bytes.Equal(got, want) {
		t.Fatalf("amendment store bytes were rewritten: %q, want %q", got, want)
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

func TestCASWritePinsOutputParentThroughManagedReplacement(t *testing.T) {
	root := t.TempDir()
	rel := filepath.Join("archive", "checkpoint-amendments", "x.json")
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o700); err != nil {
		t.Fatal(err)
	}
	writeCASFixture(t, root, rel, []byte("old"))
	parent := filepath.Join(root, "archive", "checkpoint-amendments")
	moved := parent + ".old"
	oldHook := managedWriteCommitHook
	t.Cleanup(func() { managedWriteCommitHook = oldHook })
	replaced := false
	managedWriteCommitHook = func(string) {
		if replaced {
			return
		}
		if err := os.Rename(parent, moved); err != nil {
			return
		}
		if err := os.MkdirAll(parent, 0o700); err != nil {
			_ = os.Rename(moved, parent)
			return
		}
		replaced = true
	}
	_, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{}, func(FilePreState) ([]byte, error) {
		return []byte("new"), nil
	})
	if !replaced {
		t.Skip("output-parent replacement unavailable on this platform")
	}
	if !errors.Is(err, ErrPathEscape) {
		t.Fatalf("detached output parent was accepted: %v", err)
	}
	entries, readErr := os.ReadDir(parent)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("replacement parent observed stale publication: entries=%v err=%v", entries, readErr)
	}
	if got := readCASFixture(t, filepath.Dir(moved), filepath.Join("checkpoint-amendments.old", "x.json")); string(got) != "old" {
		t.Fatalf("old rooted output was not preserved: %q", got)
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

func spawnDeadHelperPID(t *testing.T) int {
	t.Helper()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", "/C", "exit 0")
	} else {
		cmd = exec.Command("true")
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait helper process: %v", err)
	}
	return pid
}

func TestCASWriteWithBackoff_RecoversDeadPIDStaleLockAndVerifiesReleaseToken(t *testing.T) {
	const marker = "237.001-T:TestCASWriteWithBackoff_RecoversDeadPIDStaleLockAndVerifiesReleaseToken"

	t.Run("recovers dead-PID stale lock with zero retries even when leftover recover guard exists", func(t *testing.T) {
		root, rel := t.TempDir(), "doc.md"
		writeCASFixture(t, root, rel, []byte("before\n"))
		deadPID := spawnDeadHelperPID(t)
		host, _ := os.Hostname()
		lockPath := filepath.Join(root, "."+rel+".lock")
		meta, err := json.Marshal(map[string]any{
			"owner_digest": "dead-owner-token",
			"pid":          deadPID,
			"host":         host,
			"agent":        "gsd",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(lockPath, append(meta, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		// Simulate a leftover .lock.recover file from a previously crashed recoverer.
		recoverPath := lockPath + ".recover"
		if err := os.WriteFile(recoverPath, []byte(`{"pid":999999}`), 0o600); err != nil {
			t.Fatal(err)
		}

		res, err := CASWriteWithBackoff(context.Background(), root, rel, CASBackoffConfig{
			RandBytes: func(p []byte) error { clear(p); return nil },
			Sleep: func(context.Context, time.Duration) error {
				t.Fatalf("%s: unexpected sleep backoff on dead-PID stale lock", marker)
				return nil
			},
		}, func(pre FilePreState) ([]byte, error) {
			return []byte("after\n"), nil
		})
		if err != nil || res.Retries != 0 {
			t.Fatalf("%s: CASWriteWithBackoff result=%+v err=%v, want retries=0 err=nil", marker, res, err)
		}
		if got := string(readCASFixture(t, root, rel)); got != "after\n" {
			t.Fatalf("%s: got %q, want after\\n", marker, got)
		}
		if _, err := os.Lstat(recoverPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: leftover recover file not cleaned up: %v", marker, err)
		}
	})

	t.Run("CASBatchWriteWithBackoff recovers dead-PID stale lock", func(t *testing.T) {
		root := t.TempDir()
		writeCASFixture(t, root, "a.md", []byte("a\n"))
		writeCASFixture(t, root, "b.md", []byte("b\n"))
		deadPID := spawnDeadHelperPID(t)
		host, _ := os.Hostname()
		lockPath := filepath.Join(root, ".b.md.lock")
		meta, _ := json.Marshal(map[string]any{
			"owner_digest": "dead-batch-token",
			"pid":          deadPID,
			"host":         host,
		})
		if err := os.WriteFile(lockPath, append(meta, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		err := CASBatchWriteWithBackoff(context.Background(), root, []string{"a.md", "b.md"}, CASBackoffConfig{
			Sleep: func(context.Context, time.Duration) error {
				t.Fatalf("%s: unexpected backoff on dead-PID batch lock", marker)
				return nil
			},
		}, func(pre map[string]FilePreState) (map[string][]byte, error) {
			return map[string][]byte{"a.md": []byte("A\n"), "b.md": []byte("B\n")}, nil
		})
		if err != nil {
			t.Fatalf("%s: batch err=%v", marker, err)
		}
		if string(readCASFixture(t, root, "a.md")) != "A\n" || string(readCASFixture(t, root, "b.md")) != "B\n" {
			t.Fatalf("%s: batch did not write", marker)
		}
	})

	t.Run("refuses live PID, script pid=0, foreign host, and symlinked lock leaves", func(t *testing.T) {
		root := t.TempDir()
		host, _ := os.Hostname()

		liveLock := filepath.Join(root, ".live.md.lock")
		liveMeta, _ := json.Marshal(map[string]any{"owner_digest": "live", "pid": os.Getpid(), "host": host})
		if err := os.WriteFile(liveLock, liveMeta, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := AcquireSharedFileLock(filepath.Join(root, "live.md")); !errors.Is(err, ErrRecordingActive) {
			t.Fatalf("%s: live PID lock err=%v, want ErrRecordingActive", marker, err)
		}

		scriptLock := filepath.Join(root, ".script.md.lock")
		if err := os.WriteFile(scriptLock, []byte(`{"owner_digest":"script-owned"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := AcquireSharedFileLock(filepath.Join(root, "script.md")); !errors.Is(err, ErrRecordingActive) {
			t.Fatalf("%s: script lock err=%v, want ErrRecordingActive", marker, err)
		}

		foreignLock := filepath.Join(root, ".foreign.md.lock")
		deadPID := spawnDeadHelperPID(t)
		foreignMeta, _ := json.Marshal(map[string]any{"owner_digest": "foreign", "pid": deadPID, "host": "definitely-other-host.invalid"})
		if err := os.WriteFile(foreignLock, foreignMeta, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := AcquireSharedFileLock(filepath.Join(root, "foreign.md")); !errors.Is(err, ErrRecordingActive) {
			t.Fatalf("%s: foreign host lock err=%v, want ErrRecordingActive", marker, err)
		}

		unknownAliveLock := filepath.Join(root, ".unknown.md.lock")
		unknownMeta, _ := json.Marshal(map[string]any{"owner_digest": "unknown", "pid": deadPID, "host": host})
		if err := os.WriteFile(unknownAliveLock, unknownMeta, 0o600); err != nil {
			t.Fatal(err)
		}
		prevAlive := isProcessAliveFunc
		isProcessAliveFunc = func(int) bool { return true }
		_, unknownErr := AcquireSharedFileLock(filepath.Join(root, "unknown.md"))
		isProcessAliveFunc = prevAlive
		if !errors.Is(unknownErr, ErrRecordingActive) {
			t.Fatalf("%s: unknown/access-denied PID lock err=%v, want ErrRecordingActive", marker, unknownErr)
		}
		t.Cleanup(func() { isProcessAliveFunc = prevAlive })

		target := filepath.Join(root, "real.lock")
		if err := os.WriteFile(target, []byte(`{"owner_digest":"sym","pid":999999}`), 0o600); err != nil {
			t.Fatal(err)
		}
		symLock := filepath.Join(root, ".sym.md.lock")
		if err := os.Symlink(target, symLock); err == nil {
			if _, err := AcquireSharedFileLock(filepath.Join(root, "sym.md")); !errors.Is(err, ErrPathEscape) {
				t.Fatalf("%s: symlinked lock err=%v, want ErrPathEscape", marker, err)
			}
			// Also test symlinked .lock.recover leaf.
			recTarget := filepath.Join(root, "real.recover")
			if err := os.WriteFile(recTarget, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			recDocLock := filepath.Join(root, ".symrec.md.lock")
			recMeta, _ := json.Marshal(map[string]any{"owner_digest": "symrec", "pid": deadPID, "host": host})
			if err := os.WriteFile(recDocLock, recMeta, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(recTarget, recDocLock+".recover"); err == nil {
				if _, err := AcquireSharedFileLock(filepath.Join(root, "symrec.md")); !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: symlinked recover lock err=%v, want ErrPathEscape", marker, err)
				}
			}
		}
	})

	t.Run("release refuses tampered owner_digest and multiply linked lock leaf", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "tamper.md")
		lock, err := AcquireSharedFileLock(target)
		if err != nil {
			t.Fatal(err)
		}
		// Tamper with owner_digest.
		if err := os.WriteFile(lock.path, []byte(`{"owner_digest":"tampered","pid":1}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := lock.Release(); err == nil {
			t.Fatalf("%s: release succeeded despite tampered owner_digest", marker)
		}
		if _, err := os.Lstat(lock.path); err != nil {
			t.Fatalf("%s: tampered lock was removed: %v", marker, err)
		}

		target2 := filepath.Join(root, "hardlink.md")
		lock2, err := AcquireSharedFileLock(target2)
		if err != nil {
			t.Fatal(err)
		}
		hardLink := filepath.Join(root, "hardlink.alias")
		if err := os.Link(lock2.path, hardLink); err == nil {
			if err := lock2.Release(); err == nil {
				t.Fatalf("%s: release succeeded despite nlink > 1", marker)
			}
			if _, err := os.Lstat(lock2.path); err != nil {
				t.Fatalf("%s: multiply-linked lock was removed: %v", marker, err)
			}
		}
	})
}

func TestCaptureFilePreStateSingleLinkAndWindowsLockSharingRetry(t *testing.T) {
	const marker = "238.004-T:TestCaptureFilePreStateSingleLinkAndWindowsLockSharingRetry"

	t.Run("rejects hard-linked target file with ErrPathEscape", func(t *testing.T) {
		root := t.TempDir()
		orig := filepath.Join(root, "orig.md")
		if err := os.WriteFile(orig, []byte("hello\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join(root, "alias.md")
		if err := os.Link(orig, alias); err != nil {
			t.Skipf("hard link unavailable: %v", err)
		}
		if _, err := CaptureFilePreState(root, "orig.md"); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on nlink>1 file, got %v", marker, err)
		}
	})

	t.Run("rejects intermediate in-repo directory symlink and symlink leaf", func(t *testing.T) {
		root := t.TempDir()
		realDir := filepath.Join(root, "real")
		if err := os.MkdirAll(realDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(realDir, "note.md"), []byte("hi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		symDir := filepath.Join(root, "linkdir")
		if err := os.Symlink(realDir, symDir); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := CaptureFilePreState(root, "linkdir/note.md"); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on intermediate dir symlink, got %v", marker, err)
		}
		symLeaf := filepath.Join(root, "leaf.md")
		if err := os.Symlink(filepath.Join(realDir, "note.md"), symLeaf); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := CaptureFilePreState(root, "leaf.md"); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on symlink leaf, got %v", marker, err)
		}
	})

	t.Run("rejects ancestor directory swapped to external symlink before leaf stat", func(t *testing.T) {
		root := t.TempDir()
		extDir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "sub", "doc.md"), []byte("safe\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(extDir, "doc.md"), []byte("external\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		subDir := filepath.Join(root, "sub")
		origSub := filepath.Join(root, "sub-orig")
		swapped := false
		prev := testHookBeforeCaptureLeafLstat
		t.Cleanup(func() {
			testHookBeforeCaptureLeafLstat = prev
			if swapped {
				_ = os.Remove(subDir)
				_ = os.Rename(origSub, subDir)
			}
		})
		testHookBeforeCaptureLeafLstat = func(relPath string) {
			if swapped || relPath != "sub/doc.md" {
				return
			}
			if err := os.Rename(subDir, origSub); err != nil {
				return
			}
			if err := os.Symlink(extDir, subDir); err != nil {
				_ = os.Rename(origSub, subDir)
				return
			}
			swapped = true
		}
		_, err := CaptureFilePreState(root, "sub/doc.md")
		if !swapped {
			t.Skipf("directory symlink unavailable for swap regression")
		}
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on ancestor swap, got %v", marker, err)
		}
	})

	t.Run("acquireOSLockFile retries transient contention and returns ErrRecordingActive when exhausted", func(t *testing.T) {
		root := t.TempDir()
		lockPath := filepath.Join(root, "review.lock")

		if runtime.GOOS == "windows" {
			release1, err := AcquireFileLock(lockPath)
			if err != nil {
				t.Fatalf("%s: initial acquireOSLockFile failed: %v", marker, err)
			}
			go func() {
				time.Sleep(15 * time.Millisecond)
				release1()
			}()
			release2, err := AcquireFileLock(lockPath)
			if err != nil {
				t.Fatalf("%s: expected transient contention retry to succeed, got %v", marker, err)
			}
			release2()
		}

		// Hold past the retry budget and confirm ErrRecordingActive is returned.
		release3, err := AcquireFileLock(lockPath)
		if err != nil {
			t.Fatalf("%s: acquireOSLockFile failed: %v", marker, err)
		}
		defer release3()
		if _, err := AcquireFileLock(lockPath); !errors.Is(err, ErrRecordingActive) {
			t.Fatalf("%s: expected ErrRecordingActive when lock remains held, got %v", marker, err)
		}
	})
}

func TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically(t *testing.T) {
	const marker = "239.005-T:TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically"

	originalRemove := removeLeafInRootFunc
	originalAfterOpen := testHookAfterLockDirOpenRoot
	originalPublished := testHookOnSharedLockPublished
	originalBeforeLink := testHookBeforeLink
	originalAfterLink := testHookAfterLink
	t.Cleanup(func() {
		removeLeafInRootFunc = originalRemove
		testHookAfterLockDirOpenRoot = originalAfterOpen
		testHookOnSharedLockPublished = originalPublished
		testHookBeforeLink = originalBeforeLink
		testHookAfterLink = originalAfterLink
		abandonedSameProcessLocksMu.Lock()
		abandonedSameProcessLocks = make(map[string]abandonedLockRecord)
		abandonedSameProcessLocksMu.Unlock()
	})

	assertNoTempLeaves := func(t *testing.T, dir string) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".tmp.") || strings.HasSuffix(entry.Name(), ".writing") {
				t.Fatalf("%s: unexpected temporary leaf %q", marker, entry.Name())
			}
		}
	}

	t.Run("publishes complete single-link metadata and supports 220-byte targets", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, strings.Repeat("x", 220))
		published := false
		testHookOnSharedLockPublished = func(lockPath string) {
			data, err := os.ReadFile(lockPath)
			if err != nil || len(data) == 0 || data[len(data)-1] != '\n' {
				t.Fatalf("%s: incomplete published metadata data=%q err=%v", marker, data, err)
			}
			var meta map[string]any
			if err := json.Unmarshal(data, &meta); err != nil {
				t.Fatalf("%s: invalid published metadata: %v", marker, err)
			}
			f, err := os.Open(lockPath)
			if err != nil {
				t.Fatalf("%s: open published lock in hook: %v", marker, err)
			}
			inspectErr := InspectRegularSingleLinkFile(f)
			_ = f.Close()
			if inspectErr != nil {
				t.Fatalf("%s: publication hook observed non-single link: %v", marker, inspectErr)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatalf("%s: enumerate parent in hook: %v", marker, err)
			}
			for _, entry := range entries {
				if strings.Contains(entry.Name(), ".tmp.") {
					t.Fatalf("%s: publication hook observed temp %q", marker, entry.Name())
				}
			}
			published = true
		}
		lock, err := AcquireSharedFileLock(target)
		testHookOnSharedLockPublished = nil
		if err != nil {
			t.Fatalf("%s: acquire long-name lock: %v", marker, err)
		}
		if !published {
			t.Fatalf("%s: publication hook did not run", marker)
		}
		rootHandle := mustOpenRoot(t, root)
		defer func() { _ = rootHandle.Close() }()
		f, err := openContainedLeafReadOnly(rootHandle, filepath.Base(lock.path))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if err := InspectRegularSingleLinkFile(f); err != nil {
			t.Fatalf("%s: published lock link count is not one: %v", marker, err)
		}
		assertNoTempLeaves(t, root)
		if err := lock.Release(); err != nil {
			t.Fatalf("%s: release: %v", marker, err)
		}
	})

	t.Run("rolls back temporary unlink failure and recovers double-failure abandonment", func(t *testing.T) {
		singleRoot := t.TempDir()
		errTmpOnly := errors.New("injected single temporary unlink failure")
		removeLeafInRootFunc = func(r *os.Root, name string) error {
			if strings.Contains(name, ".tmp.") {
				return errTmpOnly
			}
			return r.Remove(name)
		}
		lock, err := AcquireSharedFileLock(filepath.Join(singleRoot, "single.md"))
		removeLeafInRootFunc = originalRemove
		if lock != nil || !errors.Is(err, errTmpOnly) {
			t.Fatalf("%s: single temp failure lock=%+v err=%v", marker, lock, err)
		}
		assertNoTempLeaves(t, singleRoot)
		if _, err := os.Lstat(filepath.Join(singleRoot, ".single.md.lock")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: single failure retained published lock: %v", marker, err)
		}

		root := t.TempDir()
		target := filepath.Join(root, "double.md")
		lockLeaf := filepath.Base(filepath.Join(root, ".double.md.lock"))
		errTmp := errors.New("injected temporary unlink failure")
		errRollback := errors.New("injected rollback unlink failure")
		removeLeafInRootFunc = func(r *os.Root, name string) error {
			switch name {
			case lockLeaf:
				return errRollback
			default:
				if strings.Contains(name, ".tmp.") {
					return errTmp
				}
				return r.Remove(name)
			}
		}
		lock, err = AcquireSharedFileLock(target)
		removeLeafInRootFunc = originalRemove
		if lock != nil || !errors.Is(err, errTmp) || !errors.Is(err, errRollback) {
			t.Fatalf("%s: double failure lock=%+v err=%v, want nil with both injected errors", marker, lock, err)
		}
		assertNoTempLeaves(t, root)
		abandonedSameProcessLocksMu.Lock()
		abandonedCount := len(abandonedSameProcessLocks)
		abandonedSameProcessLocksMu.Unlock()
		if abandonedCount != 1 {
			t.Fatalf("%s: abandoned registry count=%d, want 1", marker, abandonedCount)
		}

		recovered, err := AcquireSharedFileLock(target)
		if err != nil {
			t.Fatalf("%s: same-process recovery acquire: %v", marker, err)
		}
		abandonedSameProcessLocksMu.Lock()
		abandonedCount = len(abandonedSameProcessLocks)
		abandonedSameProcessLocksMu.Unlock()
		if abandonedCount != 0 {
			t.Fatalf("%s: abandoned registry retained %d entries", marker, abandonedCount)
		}
		if err := recovered.Release(); err != nil {
			t.Fatalf("%s: recovered release: %v", marker, err)
		}
	})

	t.Run("release and ownership checks do not wait on recover lock", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "release.md")
		lock, err := AcquireSharedFileLock(target)
		if err != nil {
			t.Fatal(err)
		}
		dirRoot := mustOpenRoot(t, root)
		defer func() { _ = dirRoot.Close() }()
		releaseRecover, err := AcquireRootedFileLock(dirRoot, filepath.Base(lock.path)+".recover")
		if err != nil {
			t.Fatalf("%s: hold recover lock: %v", marker, err)
		}
		defer releaseRecover()
		if err := lock.CheckOwnership(); err != nil {
			t.Fatalf("%s: ownership check contended on recover: %v", marker, err)
		}
		if err := lock.Release(); err != nil {
			t.Fatalf("%s: release contended on recover: %v", marker, err)
		}
	})

	t.Run("fails closed on parent swap without mutating symlink target", func(t *testing.T) {
		for _, hookPoint := range []string{"after-open", "before-link"} {
			t.Run(hookPoint, func(t *testing.T) {
				base := t.TempDir()
				parent := filepath.Join(base, "parent")
				outside := filepath.Join(base, "outside")
				original := filepath.Join(base, "original")
				if err := os.MkdirAll(parent, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(outside, 0o755); err != nil {
					t.Fatal(err)
				}
				swapped := false
				swap := func(string) {
					if swapped {
						return
					}
					if err := os.Rename(parent, original); err != nil {
						return
					}
					if err := os.Symlink(outside, parent); err != nil {
						_ = os.Rename(original, parent)
						return
					}
					swapped = true
				}
				defer func() {
					testHookAfterLockDirOpenRoot = nil
					testHookBeforeLink = nil
					if swapped {
						_ = os.Remove(parent)
						_ = os.Rename(original, parent)
					}
				}()
				switch hookPoint {
				case "after-open":
					testHookAfterLockDirOpenRoot = swap
				case "before-link":
					testHookBeforeLink = swap
				}
				_, err := AcquireSharedFileLock(filepath.Join(parent, "swap.md"))
				if !swapped {
					t.Skipf("directory symlink swap unavailable")
				}
				if !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: %s error=%v, want ErrPathEscape", marker, hookPoint, err)
				}
				entries, err := os.ReadDir(outside)
				if err != nil || len(entries) != 0 {
					t.Fatalf("%s: outside target mutated: %v %v", marker, entries, err)
				}
			})
		}
	})

	t.Run("moved parent rollback removes rooted artifacts on Unix", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Unix-only parent relocation regression")
		}
		base := t.TempDir()
		parent := filepath.Join(base, "parent")
		moved := filepath.Join(base, "moved")
		if err := os.MkdirAll(parent, 0o755); err != nil {
			t.Fatal(err)
		}
		movedParent := false
		testHookBeforeLink = func(string) {
			if !movedParent && os.Rename(parent, moved) == nil {
				movedParent = true
			}
		}
		_, err := AcquireSharedFileLock(filepath.Join(parent, "moved.md"))
		testHookBeforeLink = nil
		if !movedParent {
			t.Skipf("parent relocation unavailable")
		}
		defer func() { _ = os.Rename(moved, parent) }()
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: moved parent error=%v, want ErrPathEscape", marker, err)
		}
		entries, err := os.ReadDir(moved)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".tmp.") || strings.HasSuffix(entry.Name(), ".recover") || strings.HasSuffix(entry.Name(), ".lock") {
				t.Fatalf("%s: moved parent retained %q", marker, entry.Name())
			}
		}
	})

	t.Run("recovers dead orphan and twin while preserving invalid live locks", func(t *testing.T) {
		root := t.TempDir()
		deadPID := spawnDeadHelperPID(t)
		host, _ := os.Hostname()
		lockPath := filepath.Join(root, ".recover.md.lock")
		lockLeaf := filepath.Base(lockPath)
		nonce := strings.Repeat("a", 32)
		tmpLeaf := sharedLockTempLeaf(lockLeaf, deadPID, nonce)
		tmpPath := filepath.Join(root, tmpLeaf)
		if err := os.WriteFile(tmpPath, []byte("orphan\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		zeroLock := filepath.Join(root, ".shell.md.lock")
		zeroLockBytes := []byte{}
		if err := os.WriteFile(zeroLock, zeroLockBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		ok, err := TryRecoverStaleSharedFileLock(lockPath)
		if err != nil || !ok {
			t.Fatalf("%s: orphan recovery ok=%v err=%v", marker, ok, err)
		}
		if _, err := os.Lstat(tmpPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: dead orphan remains: %v", marker, err)
		}
		if data, err := os.ReadFile(zeroLock); err != nil || len(data) != 0 {
			t.Fatalf("%s: zero-byte shell lock changed: %q %v", marker, data, err)
		}

		meta, _ := json.Marshal(map[string]any{"owner_digest": "dead-crash", "pid": deadPID, "host": host})
		if err := os.WriteFile(tmpPath, append(meta, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(tmpPath, lockPath); err != nil {
			t.Skipf("hard-link recovery regression unavailable: %v", err)
		}
		ok, err = TryRecoverStaleSharedFileLock(lockPath)
		if err != nil || !ok {
			t.Fatalf("%s: twin recovery ok=%v err=%v", marker, ok, err)
		}
		if _, err := os.Lstat(tmpPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: twin temp remains: %v", marker, err)
		}
		if _, err := os.Lstat(lockPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: dead twin lock remains: %v", marker, err)
		}
	})

	t.Run("rejects multiply linked and symlinked temporary leaves", func(t *testing.T) {
		for _, mode := range []string{"symlink", "hardlink"} {
			t.Run(mode, func(t *testing.T) {
				root := t.TempDir()
				lockPath := filepath.Join(root, ".unsafe.md.lock")
				tmpLeaf := sharedLockTempLeaf(filepath.Base(lockPath), spawnDeadHelperPID(t), strings.Repeat("b", 32))
				tmpPath := filepath.Join(root, tmpLeaf)
				switch mode {
				case "symlink":
					external := filepath.Join(root, "external")
					if err := os.WriteFile(external, []byte("external\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(external, tmpPath); err != nil {
						t.Skipf("symlink unavailable: %v", err)
					}
				case "hardlink":
					if err := os.WriteFile(tmpPath, []byte("unsafe\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := os.Link(tmpPath, filepath.Join(root, "alias")); err != nil {
						t.Skipf("hard link unavailable: %v", err)
					}
				}
				_, err := TryRecoverStaleSharedFileLock(lockPath)
				if !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: %s temp error=%v, want ErrPathEscape", marker, mode, err)
				}
			})
		}
	})
}
