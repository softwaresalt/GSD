package ops

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAcquireOSLockFileInRootHonorsContextCancellation(t *testing.T) {
	const marker = "242.001-T:TestAcquireOSLockFileInRootHonorsContextCancellation"

	dirRoot, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dirRoot.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	release, err := AcquireOSLockFileInRoot(ctx, dirRoot, ".session.lock")
	if release != nil {
		release()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("%s: err=%v, want context.Canceled", marker, err)
	}
}

func TestAcquireOSLockFileInRootContentionAndIdempotentRelease(t *testing.T) {
	const marker = "239.004-T:TestAcquireOSLockFileInRootContentionAndIdempotentRelease"

	t.Run("rooted lock contention rejection and release", func(t *testing.T) {
		rootPath := t.TempDir()
		dirRoot, err := os.OpenRoot(rootPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = dirRoot.Close() }()

		const lockLeaf = ".test-rooted.recover"
		release, err := acquireOSLockFileInRoot(dirRoot, lockLeaf)
		if err != nil {
			t.Fatalf("%s: rooted acquire: %v", marker, err)
		}
		if _, err := acquireOSLockFileInRoot(dirRoot, lockLeaf); !errors.Is(err, ErrRecordingActive) {
			t.Fatalf("%s: contention err=%v, want ErrRecordingActive", marker, err)
		}
		release()

		replacement, err := acquireOSLockFileInRoot(dirRoot, lockLeaf)
		if err != nil {
			t.Fatalf("%s: replacement acquire: %v", marker, err)
		}
		release()
		if _, err := dirRoot.Lstat(lockLeaf); err != nil {
			t.Fatalf("%s: old idempotent release removed replacement: %v", marker, err)
		}
		replacement()
	})

	t.Run("rooted lock rejects unsafe leaves", func(t *testing.T) {
		rootPath := t.TempDir()
		dirRoot, err := os.OpenRoot(rootPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = dirRoot.Close() }()

		const targetLeaf = "target"
		if err := os.WriteFile(filepath.Join(rootPath, targetLeaf), []byte("target"), 0o600); err != nil {
			t.Fatal(err)
		}
		const symlinkLeaf = "symlink.lock"
		if err := os.Symlink(filepath.Join(rootPath, targetLeaf), filepath.Join(rootPath, symlinkLeaf)); err != nil {
			t.Logf("%s: symlink setup unavailable: %v", marker, err)
		} else if _, err := acquireOSLockFileInRoot(dirRoot, symlinkLeaf); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: symlink acquire err=%v, want ErrPathEscape", marker, err)
		}

		const linkedLeaf = "linked.lock"
		const linkedTwin = "linked.lock.twin"
		if err := os.WriteFile(filepath.Join(rootPath, linkedLeaf), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(filepath.Join(rootPath, linkedLeaf), filepath.Join(rootPath, linkedTwin)); err != nil {
			t.Fatal(err)
		}
		if _, err := acquireOSLockFileInRoot(dirRoot, linkedLeaf); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: multiply-linked acquire err=%v, want ErrPathEscape", marker, err)
		}
	})

	t.Run("legacy release remains idempotent across holder replacement", func(t *testing.T) {
		lockAbs := filepath.Join(t.TempDir(), "review.lock")
		first, err := acquireOSLockFile(lockAbs)
		if err != nil {
			t.Fatalf("%s: first acquire: %v", marker, err)
		}
		first()
		second, err := acquireOSLockFile(lockAbs)
		if err != nil {
			t.Fatalf("%s: second acquire: %v", marker, err)
		}
		first()
		if _, err := os.Lstat(lockAbs); err != nil {
			t.Fatalf("%s: stale release removed replacement: %v", marker, err)
		}
		second()
	})

	t.Run("link count accepts one or two and rejects three", func(t *testing.T) {
		rootPath := t.TempDir()
		leaf := filepath.Join(rootPath, "leaf")
		if err := os.WriteFile(leaf, []byte("leaf"), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(leaf)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if n, err := isSingleOrTwinLink(f, 2); err != nil || n != 1 {
			t.Fatalf("%s: single link n=%d err=%v", marker, n, err)
		}
		if err := os.Link(leaf, filepath.Join(rootPath, "twin")); err != nil {
			t.Fatal(err)
		}
		if n, err := isSingleOrTwinLink(f, 2); err != nil || n != 2 {
			t.Fatalf("%s: twin link n=%d err=%v", marker, n, err)
		}
		if err := os.Link(leaf, filepath.Join(rootPath, "third")); err != nil {
			t.Fatal(err)
		}
		if _, err := isSingleOrTwinLink(f, 2); !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: triple link err=%v, want ErrPathEscape", marker, err)
		}
	})

	t.Run("pinned link publication and non-overwrite", func(t *testing.T) {
		rootPath, parentDir, dirRoot, dotStat, tmpLeaf, tmpStat := reviewLockLinkFixture(t)
		defer func() { _ = dirRoot.Close() }()
		const lockLeaf = "published.lock"
		if err := linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, tmpStat); err != nil {
			t.Fatalf("%s: publish: %v", marker, err)
		}
		linkedStat, err := dirRoot.Lstat(lockLeaf)
		if err != nil || !os.SameFile(tmpStat, linkedStat) {
			t.Fatalf("%s: published identity err=%v same=%t", marker, err, err == nil && os.SameFile(tmpStat, linkedStat))
		}
		_ = dirRoot.Remove(lockLeaf)
		if err := os.WriteFile(filepath.Join(parentDir, lockLeaf), []byte("existing"), 0o600); err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadFile(filepath.Join(parentDir, lockLeaf))
		if err != nil {
			t.Fatal(err)
		}
		if err := linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, tmpStat); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("%s: non-overwrite err=%v, want fs.ErrExist", marker, err)
		}
		after, err := os.ReadFile(filepath.Join(parentDir, lockLeaf))
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Fatalf("%s: existing lock changed: %q -> %q", marker, before, after)
		}
		_ = rootPath
	})

	t.Run("pre-link moved or swapped parent fails closed", func(t *testing.T) {
		for _, mode := range []string{"swapped", "moved"} {
			t.Run(mode, func(t *testing.T) {
				_, parentDir, dirRoot, dotStat, tmpLeaf, tmpStat := reviewLockLinkFixture(t)
				const lockLeaf = "race.lock"
				alternate := parentDir + "-alternate"
				_ = dirRoot.Close()
				if mode == "swapped" {
					if err := os.Rename(parentDir, alternate); err != nil {
						t.Fatal(err)
					}
					outside := t.TempDir()
					if err := os.WriteFile(filepath.Join(outside, tmpLeaf), []byte("decoy"), 0o600); err != nil {
						_ = os.Rename(alternate, parentDir)
						t.Fatal(err)
					}
					if err := os.Symlink(outside, parentDir); err != nil {
						_ = os.Rename(alternate, parentDir)
						t.Skipf("%s: directory symlink unavailable: %v", marker, err)
					}
				} else if err := os.Rename(parentDir, alternate); err != nil {
					t.Fatal(err)
				}
				dirRoot, err := os.OpenRoot(alternate)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = dirRoot.Close() }()
				err = linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, tmpStat)
				if !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: %s pre-race err=%v, want ErrPathEscape", marker, mode, err)
				}
				assertNoReviewLockLeaves(t, marker, alternate)
			})
		}
	})

	t.Run("mid-link parent race is kernel confined", func(t *testing.T) {
		for _, mode := range []string{"symlink", "moved"} {
			t.Run(mode, func(t *testing.T) {
				workspace, parentDir, dirRoot, dotStat, tmpLeaf, tmpStat := reviewLockLinkFixture(t)
				defer func() { _ = dirRoot.Close() }()
				const lockLeaf = "hook-race.lock"
				alternate := parentDir + "-alternate"
				outside := t.TempDir()
				var raceErr error
				testHookBeforeLink = func(string) {
					raceErr = os.Rename(parentDir, alternate)
					if raceErr == nil && mode == "symlink" {
						raceErr = os.Symlink(outside, parentDir)
						if raceErr == nil {
							_ = os.WriteFile(filepath.Join(outside, tmpLeaf), []byte("decoy"), 0o600)
						}
					}
				}
				t.Cleanup(func() {
					testHookBeforeLink = nil
					testHookAfterLink = nil
				})
				err := linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, tmpStat)
				if err != nil && strings.Contains(err.Error(), "unimplemented pinned link stub") {
					t.Fatalf("%s: mid-link publication: %v", marker, err)
				}
				if runtime.GOOS == "windows" {
					if raceErr == nil {
						t.Fatalf("%s: Windows rename unexpectedly succeeded", marker)
					}
					if err != nil {
						t.Fatalf("%s: Windows pinned link err=%v", marker, err)
					}
					assertNoReviewLockLeaves(t, marker, filepath.Join(workspace, "outside"))
					return
				}
				if raceErr != nil {
					t.Fatalf("%s: Unix parent race setup: %v", marker, raceErr)
				}
				if !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: Unix parent race err=%v, want ErrPathEscape", marker, err)
				}
				assertNoReviewLockLeaves(t, marker, alternate)
				if mode == "symlink" {
					assertNoReviewLockMutations(t, marker, outside, tmpLeaf, lockLeaf)
				}
			})
		}
	})

	t.Run("post-publication replacement is preserved", func(t *testing.T) {
		_, parentDir, dirRoot, dotStat, tmpLeaf, tmpStat := reviewLockLinkFixture(t)
		defer func() { _ = dirRoot.Close() }()
		const lockLeaf = "replacement.lock"
		const replacement = "replacement-writer"
		testHookAfterLink = func(string) {
			if err := os.Remove(filepath.Join(parentDir, lockLeaf)); err != nil {
				t.Errorf("%s: remove published link: %v", marker, err)
				return
			}
			if err := os.WriteFile(filepath.Join(parentDir, lockLeaf), []byte(replacement), 0o600); err != nil {
				t.Errorf("%s: install replacement: %v", marker, err)
			}
		}
		t.Cleanup(func() { testHookAfterLink = nil })
		err := linkLeafInPinnedDir(dirRoot, parentDir, dotStat, tmpLeaf, lockLeaf, tmpStat)
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: replacement mismatch err=%v, want ErrPathEscape", marker, err)
		}
		data, err := os.ReadFile(filepath.Join(parentDir, lockLeaf))
		if err != nil {
			t.Fatalf("%s: replacement disappeared: %v", marker, err)
		}
		if string(data) != replacement {
			t.Fatalf("%s: replacement changed: %q", marker, data)
		}
	})
}

func reviewLockLinkFixture(t *testing.T) (workspace, parentDir string, dirRoot *os.Root, dotStat os.FileInfo, tmpLeaf string, tmpStat os.FileInfo) {
	t.Helper()
	workspace = filepath.Join(t.TempDir(), "workspace")
	parentDir = filepath.Join(workspace, "parent")
	if err := os.MkdirAll(parentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dotStat, err := os.Lstat(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	tmpLeaf = ".candidate.tmp"
	tmpPath := filepath.Join(parentDir, tmpLeaf)
	if err := os.WriteFile(tmpPath, []byte("candidate"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmpStat, err = os.Lstat(tmpPath)
	if err != nil {
		t.Fatal(err)
	}
	dirRoot, err = os.OpenRoot(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	return workspace, parentDir, dirRoot, dotStat, tmpLeaf, tmpStat
}

func assertNoReviewLockLeaves(t *testing.T, marker, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "lock") || strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("%s: surviving lock artifact %s", marker, filepath.Join(dir, entry.Name()))
		}
	}
}

func assertNoReviewLockMutations(t *testing.T, marker, dir, tmpLeaf, lockLeaf string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, tmpLeaf))
	if err != nil || string(data) != "decoy" {
		t.Fatalf("%s: symlink target tmp changed: data=%q err=%v", marker, data, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, lockLeaf)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s: symlink target lock mutation: %v", marker, err)
	}
}
