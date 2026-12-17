package review

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	rosterCoreMarker       = "246.001-T:TestDynamicRosterCoreTriad"
	rosterDocsMarker       = "246.001-T:TestDynamicRosterPureDocsOverride"
	rosterLanguageMarker   = "246.001-T:TestDynamicRosterInstalledLanguages"
	rosterSpecialistMarker = "246.001-T:TestDynamicRosterActivitySpecialists"
	rosterCycleTwoMarker   = "246.001-T:TestDynamicRosterCycleTwoStaysLean"
	rosterClosureMarker    = "246.001-T:TestDynamicRosterClosureEvidence"
)

var reviewPacketRosterMarkers = []string{
	rosterCoreMarker,
	rosterDocsMarker,
	rosterLanguageMarker,
	rosterSpecialistMarker,
	rosterCycleTwoMarker,
	rosterClosureMarker,
}

func TestDynamicRosterMarkersAreUnique(t *testing.T) {
	seen := make(map[string]bool, len(reviewPacketRosterMarkers))
	for _, marker := range reviewPacketRosterMarkers {
		if seen[marker] {
			t.Fatalf("246.001-T:TestDynamicRosterMarkersAreUnique: duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestDynamicRosterCoreTriad(t *testing.T) {
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  t.TempDir(),
		ReviewPass: 1,
		Phase:      "ship",
		Changes:    []ReviewPathChange{{Path: "internal/ops/example.go", Mode: "100644"}},
		ScopeDiff:  []byte("diff --git a/internal/ops/example.go b/internal/ops/example.go\n+func f() {}\n"),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterCoreMarker, err)
	}
	assertRosterEqual(t, rosterCoreMarker, roster.Personas, []string{
		"Correctness Reviewer",
		"Security Reviewer",
		"rubber-duck",
	})
	if roster.DocsOnlyTierB {
		t.Fatalf("%s: code change classified docs-only", rosterCoreMarker)
	}
}

func TestDynamicRosterPureDocsOverride(t *testing.T) {
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  t.TempDir(),
		ReviewPass: 1,
		Phase:      "ship",
		Changes:    []ReviewPathChange{{Path: "docs/guide.md", Mode: "100644"}},
		ScopeDiff:  []byte("diff --git a/docs/guide.md b/docs/guide.md\n+- prose\n"),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterDocsMarker, err)
	}
	assertRosterEqual(t, rosterDocsMarker, roster.Personas, []string{
		"Evidence Consistency Reviewer",
		"rubber-duck",
	})
	if !roster.DocsOnlyTierB {
		t.Fatalf("%s: docs_only_tier_b is false", rosterDocsMarker)
	}
}

func TestDynamicRosterInstalledLanguages(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"go", "python", "typescript", "rust"} {
		agent := filepath.Join(root, ".github", "agents", "subagents", name+"-reviewer.agent.md")
		if err := os.MkdirAll(filepath.Dir(agent), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(agent, []byte("# test\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  root,
		ReviewPass: 1,
		Phase:      "ship",
		Changes: []ReviewPathChange{
			{Path: "one/a.go", Mode: "100644"},
			{Path: "two/b.py", Mode: "100644"},
			{Path: "three/c.ts", Mode: "100644"},
			{Path: "four/d.tsx", Mode: "100644"},
			{Path: "five/e.js", Mode: "100644"},
			{Path: "six/f.rs", Mode: "100644"},
		},
		ScopeDiff: []byte("+package review\n+def review(): pass\n+const review = true\n+fn review() {}\n"),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterLanguageMarker, err)
	}
	for _, want := range []string{"Go Reviewer", "Python Reviewer", "TypeScript Reviewer", "Rust Reviewer"} {
		if !containsRoster(roster.Personas, want) {
			t.Fatalf("%s: missing %q in %v", rosterLanguageMarker, want, roster.Personas)
		}
	}
}

func TestDynamicRosterActivitySpecialists(t *testing.T) {
	root := t.TempDir()
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  root,
		ReviewPass: 1,
		Phase:      "ship",
		Changes: []ReviewPathChange{
			{Path: "internal/ops/mcp.go", Mode: "100644"},
			{Path: "internal/cli/review.go", Mode: "100644"},
			{Path: "schemas/review.schema.json", Mode: "100644"},
			{Path: "docs/review.md", Mode: "100644"},
			{Path: "templates/agent.md.tmpl", Mode: "100644"},
			{Path: ".github/instructions/review.instructions.md", Mode: "100644"},
			{Path: "go.mod", Mode: "100644"},
		},
		ScopeDiff: []byte(strings.Join([]string{
			"+++ b/internal/ops/mcp.go",
			"+var mu sync.Mutex",
			"+go worker()",
			"+--review-strict",
		}, "\n")),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterSpecialistMarker, err)
	}
	for _, want := range []string{
		"Concurrency Reviewer",
		"Architecture Strategist",
		"Template Integrity Reviewer",
		"Schema-CLI-Docs Coupling Reviewer",
		"Agent-Native Parity Reviewer",
		"Scope Boundary Auditor",
		"Constitution Reviewer",
	} {
		if !containsRoster(roster.Personas, want) {
			t.Fatalf("%s: missing %q in %v", rosterSpecialistMarker, want, roster.Personas)
		}
	}
}

func TestDynamicRosterCycleTwoStaysLean(t *testing.T) {
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  t.TempDir(),
		ReviewPass: 2,
		Phase:      "ship",
		Changes: []ReviewPathChange{
			{Path: "internal/ops/one.go", Mode: "100644"},
			{Path: "internal/ops/two.go", Mode: "100644"},
		},
		ScopeDiff: []byte("+++ b/internal/ops/one.go\n+return 1\n"),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterCycleTwoMarker, err)
	}
	for _, forbidden := range []string{"Architecture Strategist", "Scope Boundary Auditor"} {
		if containsRoster(roster.Personas, forbidden) {
			t.Fatalf("%s: %q selected for a small cycle-2 fix in %v", rosterCycleTwoMarker, forbidden, roster.Personas)
		}
	}
}

func TestDynamicRosterClosureEvidence(t *testing.T) {
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:  t.TempDir(),
		ReviewPass: 1,
		Phase:      "closure",
		Changes:    []ReviewPathChange{{Path: "docs/closure/evidence/state.json", Mode: "100644"}},
		ScopeDiff:  []byte("+{\"status\":\"ready\"}\n"),
	})
	if err != nil {
		t.Fatalf("%s: %v", rosterClosureMarker, err)
	}
	if !containsRoster(roster.Personas, "Evidence Consistency Reviewer") {
		t.Fatalf("%s: closure evidence omitted reviewer: %v", rosterClosureMarker, roster.Personas)
	}
}

type fixedImpactProvider struct {
	neighborhood ImpactNeighborhood
	err          error
}

func (p fixedImpactProvider) ResolveImpact(ctx context.Context, workspace, baseOID, headOID string, paths []string) (ImpactNeighborhood, error) {
	return p.neighborhood, p.err
}

func TestPrepareReviewPacketExportsLFAndSafeObjectModes(t *testing.T) {
	const marker = "246.001-T:TestPrepareReviewPacketExportsLFAndSafeObjectModes"
	repo := newReviewPacketRepo(t)
	base := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "docs/guide.md", "alpha\r\nbeta\r\n")
	writePacketFile(t, repo, "plain.txt", "normal\rline")
	packetGit(t, repo, "add", "docs/guide.md", "plain.txt")
	packetGit(t, repo, "commit", "-q", "-m", "review packet files")

	linkPath := filepath.Join(repo, "link.md")
	if err := os.Symlink("docs/guide.md", linkPath); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	if _, err := os.Lstat(linkPath); err == nil {
		packetGit(t, repo, "add", "link.md")
		packetGit(t, repo, "commit", "-q", "-m", "add symlink")
	}
	packetGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+base+",vendor/reference")
	packetGit(t, repo, "commit", "-q", "-m", "add gitlink")
	head := packetGit(t, repo, "rev-parse", "HEAD")

	poison := t.TempDir()
	t.Setenv("GIT_DIR", filepath.Join(poison, "repo.git"))
	t.Setenv("GIT_WORK_TREE", poison)
	result, err := PrepareReviewPacket(context.Background(), repo, fixedImpactProvider{
		neighborhood: ImpactNeighborhood{Source: "fixture", DirectCallers: []string{"caller.go"}},
	}, ReviewPacketOptions{BaseRef: base, HeadRef: head, ReviewPass: 1, Phase: "ship"})
	if err != nil {
		t.Fatalf("%s: %v", marker, err)
	}
	if result.BaseOID != base || result.HeadOID != head {
		t.Fatalf("%s: resolved OIDs = %s..%s, want %s..%s", marker, result.BaseOID, result.HeadOID, base, head)
	}
	normalized, err := os.ReadFile(filepath.Join(result.PacketDir, "files", "docs", "guide.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(normalized) != "alpha\nbeta\n" {
		t.Fatalf("%s: normalized blob = %q", marker, normalized)
	}
	metadataPath := filepath.Join(result.PacketDir, "files", "link.md")
	linkInfo, err := os.Lstat(metadataPath)
	if err == nil {
		if !linkInfo.Mode().IsRegular() {
			t.Fatalf("%s: symlink materialized as mode %s", marker, linkInfo.Mode())
		}
		var metadata map[string]any
		if err := json.Unmarshal(mustRead(t, metadataPath), &metadata); err != nil || metadata["mode"] != "120000" {
			t.Fatalf("%s: symlink metadata = %v, %v", marker, metadata, err)
		}
	}
	gitlink := filepath.Join(result.PacketDir, "files", "vendor", "reference")
	if _, err := os.Lstat(gitlink); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s: gitlink was materialized: %v", marker, err)
	}
	for _, name := range []string{"branch.diff", "impact_neighborhood.json", "required_roster.json", "escape_checks.json"} {
		if _, err := os.Stat(filepath.Join(result.PacketDir, name)); err != nil {
			t.Fatalf("%s: missing %s: %v", marker, name, err)
		}
	}
	var checks reviewPacketEscapeChecks
	if err := json.Unmarshal(mustRead(t, filepath.Join(result.PacketDir, "escape_checks.json")), &checks); err != nil {
		t.Fatalf("%s: decode escape checks: %v", marker, err)
	}
	if checks.FileBudget.Bytes != result.PayloadBytes {
		t.Fatalf(
			"%s: escape budget bytes = %d, final payload bytes = %d",
			marker,
			checks.FileBudget.Bytes,
			result.PayloadBytes,
		)
	}
	if !checks.FileBudget.WithinByteLimit {
		t.Fatalf("%s: final packet unexpectedly exceeds byte limit", marker)
	}
}

func TestPrepareReviewPacketBuildsRepresentativePacketPromptly(t *testing.T) {
	const marker = "246.001-T:TestPrepareReviewPacketBuildsRepresentativePacketPromptly"
	repo := newReviewPacketRepo(t)
	base := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "internal/feature/review.go", "package feature\n\nconst Value = 1\n")
	packetGit(t, repo, "add", "internal/feature/review.go")
	packetGit(t, repo, "commit", "-q", "-m", "feature")
	head := packetGit(t, repo, "rev-parse", "HEAD")

	start := time.Now()
	_, err := PrepareReviewPacket(context.Background(), repo, fixedImpactProvider{
		neighborhood: ImpactNeighborhood{Source: "fixture"},
	}, ReviewPacketOptions{BaseRef: base, HeadRef: head, ReviewPass: 1, Phase: "ship"})
	if err != nil {
		t.Fatalf("%s: %v", marker, err)
	}
	elapsed := time.Since(start)
	t.Logf("%s: representative packet preparation took %s", marker, elapsed)
	if elapsed >= 5*time.Second {
		t.Fatalf("%s: representative packet preparation took %s", marker, elapsed)
	}
}

func TestPrepareReviewPacketCycleTwoDeltaAndValidation(t *testing.T) {
	const marker = "246.001-T:TestPrepareReviewPacketCycleTwoDeltaAndValidation"
	repo := newReviewPacketRepo(t)
	base := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "first.go", "package review\n")
	packetGit(t, repo, "add", "first.go")
	packetGit(t, repo, "commit", "-q", "-m", "first")
	last := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "second.go", "package review\n\nconst Second = 2\n")
	packetGit(t, repo, "add", "second.go")
	packetGit(t, repo, "commit", "-q", "-m", "second")
	head := packetGit(t, repo, "rev-parse", "HEAD")

	result, err := PrepareReviewPacket(context.Background(), repo, nil, ReviewPacketOptions{
		BaseRef: base, HeadRef: head, LastReviewedHead: last, ReviewPass: 2, Phase: "ship",
		AllowNoImpactProvider: true,
	})
	if err != nil {
		t.Fatalf("%s: %v", marker, err)
	}
	if !reflect.DeepEqual(result.DeltaPaths, []string{"second.go"}) {
		t.Fatalf("%s: delta paths = %v", marker, result.DeltaPaths)
	}
	delta, err := os.ReadFile(filepath.Join(result.PacketDir, "delta.diff"))
	if err != nil || !strings.Contains(string(delta), "second.go") {
		t.Fatalf("%s: delta.diff = %q, %v", marker, delta, err)
	}
	for _, bad := range []string{"--evil", "HEAD:bad", "one..two", "@{bad}", "bad:name"} {
		_, err := PrepareReviewPacket(context.Background(), repo, nil, ReviewPacketOptions{
			BaseRef: bad, HeadRef: head, ReviewPass: 1, Phase: "ship",
		})
		if err == nil {
			t.Fatalf("%s: unsafe base ref %q accepted", marker, bad)
		}
	}
}

func TestPrepareReviewPacketPersistsAuthoritativeRoster(t *testing.T) {
	repo := newReviewPacketRepo(t)
	base := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "internal/feature/review.go", "package feature\n")
	packetGit(t, repo, "add", "internal/feature/review.go")
	packetGit(t, repo, "commit", "-q", "-m", "feature")
	last := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "internal/feature/review.go", "package feature\n\nconst token = true\n")
	packetGit(t, repo, "add", "internal/feature/review.go")
	packetGit(t, repo, "commit", "-q", "-m", "fix")
	head := packetGit(t, repo, "rev-parse", "HEAD")

	docsOnly := false
	attestations := []ReviewCycleAttestation{
		{Persona: "Correctness Reviewer", ReviewPass: 1, Verdict: "FAIL", HeadOID: last},
		{Persona: "Go Reviewer", ReviewPass: 2, Verdict: "FAIL", HeadOID: head},
	}
	options := ReviewPacketOptions{
		BaseRef: base, HeadRef: head, LastReviewedHead: last, ReviewPass: 3,
		Phase: "ship", AllowNoImpactProvider: true, DocsOnlyTierB: &docsOnly,
		Cycle2Attestations: attestations,
	}
	result, err := PrepareReviewPacket(context.Background(), repo, nil, options)
	if err != nil {
		t.Fatal(err)
	}
	var persisted RequiredReviewRoster
	if err := json.Unmarshal(mustRead(t, filepath.Join(result.PacketDir, "required_roster.json")), &persisted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(persisted, result.RequiredRoster) {
		t.Fatalf("persisted roster %#v disagrees with result %#v", persisted, result.RequiredRoster)
	}
	for _, persona := range []string{"Go Reviewer", "rubber-duck"} {
		if !containsRoster(persisted.Personas, persona) {
			t.Fatalf("prior/latest failure persona %q omitted from %#v", persona, persisted.Personas)
		}
	}
	if containsRoster(persisted.Personas, "Correctness Reviewer") {
		t.Fatalf("FAILED cycle-1 persona was redispatched in cycle 3: %#v", persisted.Personas)
	}
	if _, err := PrepareReviewPacket(context.Background(), repo, nil, options); err != nil {
		t.Fatalf("sealed packet replacement failed: %v", err)
	}
}

func TestPrepareReviewPacketRetriesTransientDirectoryReplacement(t *testing.T) {
	tests := []struct {
		name       string
		errno      syscall.Errno
		failRename func(src, dst, finalPath string) bool
	}{
		{
			name:  "access denied preserving old publication",
			errno: syscall.Errno(5),
			failRename: func(src, _, finalPath string) bool {
				return filepath.Clean(src) == filepath.Clean(finalPath)
			},
		},
		{
			name:  "sharing violation installing staged publication",
			errno: syscall.Errno(32),
			failRename: func(src, dst, finalPath string) bool {
				return filepath.Clean(dst) == filepath.Clean(finalPath) &&
					strings.Contains(filepath.Base(src), ".stage-")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enableConcreteWindowsErrnoForTest(t)
			repo, options, finalPath := sealedReviewPacketFixture(t)
			originalRename := reviewPacketRename
			originalBackoffs := windowsRenameBackoffs
			attempts := 0
			reviewPacketRename = func(src, dst string) error {
				if tt.failRename(src, dst, finalPath) && attempts == 0 {
					attempts++
					return &os.LinkError{Op: "rename", Old: src, New: dst, Err: tt.errno}
				}
				return os.Rename(src, dst)
			}
			windowsRenameBackoffs = make([]time.Duration, len(originalBackoffs))
			t.Cleanup(func() {
				reviewPacketRename = originalRename
				windowsRenameBackoffs = originalBackoffs
			})

			if _, err := PrepareReviewPacket(context.Background(), repo, nil, options); err != nil {
				t.Fatalf("250.014-T:%s: sealed packet replacement did not retry %v: %v", t.Name(), tt.errno, err)
			}
			if attempts != 1 {
				t.Fatalf("injected transient errors = %d, want 1", attempts)
			}
		})
	}
}

func TestPrepareReviewPacketDoesNotRetryNonTransientDirectoryRename(t *testing.T) {
	originalEnabled := concreteWindowsErrnoEnabled
	originalRename := reviewPacketRename
	t.Cleanup(func() {
		concreteWindowsErrnoEnabled = originalEnabled
		reviewPacketRename = originalRename
	})
	tests := []struct {
		name                   string
		err                    error
		windowsErrnoClassified bool
	}{
		{name: "invalid argument", err: syscall.EINVAL, windowsErrnoClassified: true},
		{name: "permission", err: fs.ErrPermission, windowsErrnoClassified: true},
		{name: "windows errno without windows classification", err: syscall.Errno(5)},
		{name: "lock violation outside packet retry contract", err: syscall.Errno(33), windowsErrnoClassified: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			concreteWindowsErrnoEnabled = tt.windowsErrnoClassified
			attempts := 0
			reviewPacketRename = func(src, dst string) error {
				attempts++
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: tt.err}
			}

			err := renameReviewPacketDirectory("stage", "final")
			if err == nil {
				t.Fatal("non-transient rename unexpectedly succeeded")
			}
			if attempts != 1 {
				t.Fatalf("rename attempts = %d, want 1", attempts)
			}
		})
	}
}

func TestPrepareReviewPacketRetriesRollbackDirectoryRename(t *testing.T) {
	enableConcreteWindowsErrnoForTest(t)
	repo, options, finalPath := sealedReviewPacketFixture(t)
	originalTree := snapshotReviewPacketTree(t, finalPath)
	originalRename := reviewPacketRename
	originalBackoffs := windowsRenameBackoffs
	rollbackAttempts := 0
	reviewPacketRename = func(src, dst string) error {
		srcBase := filepath.Base(src)
		if filepath.Clean(dst) == filepath.Clean(finalPath) &&
			strings.Contains(srcBase, ".backup-") {
			rollbackAttempts++
			if rollbackAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
			}
		}
		if strings.Contains(filepath.Base(src), ".stage-") {
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.EINVAL}
		}
		return os.Rename(src, dst)
	}
	windowsRenameBackoffs = make([]time.Duration, len(originalBackoffs))
	t.Cleanup(func() {
		reviewPacketRename = originalRename
		windowsRenameBackoffs = originalBackoffs
	})

	_, err := PrepareReviewPacket(context.Background(), repo, nil, options)
	if err == nil {
		t.Fatal("failed staged install unexpectedly succeeded")
	}
	if strings.Contains(err.Error(), "restore previous publication") {
		t.Fatalf("250.014-T:%s: rollback did not recover from transient failure: %v", t.Name(), err)
	}
	if rollbackAttempts < 2 {
		t.Fatalf("250.014-T:%s: rollback attempts = %d, want at least 2", t.Name(), rollbackAttempts)
	}
	if got := snapshotReviewPacketTree(t, finalPath); !reflect.DeepEqual(got, originalTree) {
		t.Fatalf("250.014-T:%s: rollback changed previous sealed packet", t.Name())
	}
}

func TestPrepareReviewPacketRetriesQuarantineDirectoryRename(t *testing.T) {
	enableConcreteWindowsErrnoForTest(t)
	repo, options, finalPath := sealedReviewPacketFixture(t)
	originalTree := snapshotReviewPacketTree(t, finalPath)
	originalRename := reviewPacketRename
	originalBackoffs := windowsRenameBackoffs
	quarantineAttempts := 0
	rollbackAttempts := 0
	tampered := false
	reviewPacketRename = func(src, dst string) error {
		if strings.Contains(filepath.Base(src), ".stage-") &&
			filepath.Clean(dst) == filepath.Clean(finalPath) && !tampered {
			if err := os.Rename(src, dst); err != nil {
				return err
			}
			tampered = true
			return os.WriteFile(filepath.Join(dst, "unexpected.txt"), []byte("changed"), 0o600)
		}
		if filepath.Clean(src) == filepath.Clean(finalPath) &&
			strings.Contains(filepath.Base(dst), ".stage-") {
			quarantineAttempts++
			if quarantineAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(32)}
			}
		}
		if filepath.Clean(dst) == filepath.Clean(finalPath) &&
			strings.Contains(filepath.Base(src), ".backup-") {
			rollbackAttempts++
			if rollbackAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
			}
		}
		return os.Rename(src, dst)
	}
	windowsRenameBackoffs = make([]time.Duration, len(originalBackoffs))
	t.Cleanup(func() {
		reviewPacketRename = originalRename
		windowsRenameBackoffs = originalBackoffs
	})

	_, err := PrepareReviewPacket(context.Background(), repo, nil, options)
	if err == nil || !strings.Contains(err.Error(), "published seal changed") {
		t.Fatalf("tampered publication error = %v", err)
	}
	if strings.Contains(err.Error(), "quarantine changed publication") {
		t.Fatalf("250.014-T:%s: quarantine did not recover from transient failure: %v", t.Name(), err)
	}
	if strings.Contains(err.Error(), "restore previous publication") {
		t.Fatalf("250.014-T:%s: quarantine rollback did not recover: %v", t.Name(), err)
	}
	if quarantineAttempts < 2 {
		t.Fatalf("250.014-T:%s: quarantine attempts = %d, want at least 2", t.Name(), quarantineAttempts)
	}
	if rollbackAttempts < 2 {
		t.Fatalf("250.014-T:%s: quarantine rollback attempts = %d, want at least 2", t.Name(), rollbackAttempts)
	}
	if got := snapshotReviewPacketTree(t, finalPath); !reflect.DeepEqual(got, originalTree) {
		t.Fatalf("250.014-T:%s: quarantine rollback changed previous sealed packet", t.Name())
	}
}

func TestPrepareReviewPacketExhaustsTransientDirectoryRenameRetries(t *testing.T) {
	enableConcreteWindowsErrnoForTest(t)
	repo, options, _ := sealedReviewPacketFixture(t)
	originalRename := reviewPacketRename
	originalBackoffs := windowsRenameBackoffs
	attempts := 0
	reviewPacketRename = func(src, dst string) error {
		attempts++
		return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
	}
	windowsRenameBackoffs = make([]time.Duration, len(originalBackoffs))
	t.Cleanup(func() {
		reviewPacketRename = originalRename
		windowsRenameBackoffs = originalBackoffs
	})

	_, err := PrepareReviewPacket(context.Background(), repo, nil, options)
	if err == nil {
		t.Fatal("persistent transient rename unexpectedly succeeded")
	}
	if attempts != len(originalBackoffs)+1 {
		t.Fatalf("rename attempts = %d, want %d", attempts, len(originalBackoffs)+1)
	}
}

func sealedReviewPacketFixture(t *testing.T) (string, ReviewPacketOptions, string) {
	t.Helper()
	repo := newReviewPacketRepo(t)
	base := packetGit(t, repo, "rev-parse", "HEAD")
	writePacketFile(t, repo, "internal/feature/review.go", "package feature\n")
	packetGit(t, repo, "add", "internal/feature/review.go")
	packetGit(t, repo, "commit", "-q", "-m", "feature")
	head := packetGit(t, repo, "rev-parse", "HEAD")
	options := ReviewPacketOptions{
		BaseRef: base, HeadRef: head, ReviewPass: 1, Phase: "ship",
		AllowNoImpactProvider: true,
	}
	result, err := PrepareReviewPacket(context.Background(), repo, nil, options)
	if err != nil {
		t.Fatalf("seed sealed review packet: %v", err)
	}
	return repo, options, result.PacketDir
}

func snapshotReviewPacketTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	snapshot := make(map[string][]byte)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		snapshot[filepath.ToSlash(relative)] = raw
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot sealed review packet: %v", err)
	}
	return snapshot
}

func TestReviewPacketCycleTwoDoesNotRedispatchCycleOneFailure(t *testing.T) {
	roster := reviewPacketCycle2Dispatch(
		[]string{"Correctness Reviewer", "Security Reviewer", "rubber-duck", "Go Reviewer"},
		nil,
		[]ReviewCycleAttestation{{
			Persona: "Correctness Reviewer", ReviewPass: 1, Verdict: "FAIL",
		}},
		2,
	)
	if containsRoster(roster, "Correctness Reviewer") {
		t.Fatalf("cycle-1 FAILED persona redispatched: %v", roster)
	}
	if !reflect.DeepEqual(roster, []string{"rubber-duck"}) {
		t.Fatalf("lean cycle-2 roster=%v, want rubber-duck only", roster)
	}
}

func TestReviewPacketWorktreeOverlapExcludesReviewPaths(t *testing.T) {
	const marker = "246.001-T:TestReviewPacketWorktreeOverlapExcludesReviewPaths"
	repo := newReviewPacketRepo(t)
	writePacketFile(t, repo, "owned.go", "package owned\n")
	packetGit(t, repo, "add", "owned.go")
	packetGit(t, repo, "commit", "-q", "-m", "owned")
	writePacketFile(t, repo, "owned.go", "package owned\n\nconst changed = true\n")
	writePacketFile(t, repo, "foreign.go", "package foreign\n")

	overlap, err := reviewPacketWorktreeOverlap(
		context.Background(),
		repo,
		[]string{"owned.go"},
	)
	if err != nil {
		t.Fatalf("%s: %v", marker, err)
	}
	if !reflect.DeepEqual(overlap, []string{"foreign.go"}) {
		t.Fatalf("%s: overlap = %v, want only foreign.go", marker, overlap)
	}
}

func newReviewPacketRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	packetGit(t, root, "init", "-q")
	packetGit(t, root, "config", "user.email", "reviewpacket@example.invalid")
	packetGit(t, root, "config", "user.name", "Review Packet")
	writePacketFile(t, root, "README.md", "base\n")
	packetGit(t, root, "add", "README.md")
	packetGit(t, root, "commit", "-q", "-m", "base")
	return root
}

func packetGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writePacketFile(t *testing.T, root, rel, content string) {
	t.Helper()
	name := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertRosterEqual(t *testing.T, marker string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: roster = %v, want %v", marker, got, want)
	}
}

func containsRoster(roster []string, want string) bool {
	for _, item := range roster {
		if item == want {
			return true
		}
	}
	return false
}
