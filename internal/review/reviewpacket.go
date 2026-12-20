package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// ReviewPacketSchemaVersion identifies the packet and roster contract.
const ReviewPacketSchemaVersion = "1.0.0"

// ImpactProvider resolves the dependency neighborhood for a committed review
// delta without coupling ops to a particular graph implementation.
type ImpactProvider interface {
	ResolveImpact(ctx context.Context, workspace, baseOID, headOID string, deltaPaths []string) (ImpactNeighborhood, error)
}

// ImpactNeighborhood describes the bounded callers and importers affected by a
// committed review delta.
type ImpactNeighborhood struct {
	Source            string       `json:"source,omitempty"`
	SymbolLevelProven bool         `json:"symbol_level_proven,omitempty"`
	ChangedPaths      []string     `json:"changed_paths,omitempty"`
	DeltaPaths        []string     `json:"delta_paths,omitempty"`
	DirectCallers     []string     `json:"direct_callers,omitempty"`
	Importers         []string     `json:"importers,omitempty"`
	AffectedFiles     []string     `json:"affected_files,omitempty"`
	Edges             []ImpactEdge `json:"edges,omitempty"`
}

// ImpactEdge records one dependency relationship returned by an ImpactProvider.
type ImpactEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind,omitempty"`
}

// ReviewPacketOptions identifies the committed refs and review scope to export.
type ReviewPacketOptions struct {
	BaseRef               string
	HeadRef               string
	Base                  string
	Head                  string
	LastReviewedHead      string
	LastReviewedHeadRef   string
	ReviewPass            int
	FixCyclesCompleted    int
	Phase                 string
	Cycle1PackagePaths    []string
	DocsOnlyTierB         *bool
	Cycle2Attestations    []ReviewCycleAttestation
	AllowNoImpactProvider bool
}

// ReviewPathChange describes one changed path in a committed review scope.
type ReviewPathChange struct {
	Path   string `json:"path"`
	Status string `json:"status,omitempty"`
	Mode   string `json:"mode,omitempty"`
}

// ReviewRosterRequest supplies the committed diff evidence used to select
// review specialists deterministically.
type ReviewRosterRequest struct {
	Workspace          string
	BaseOID            string
	HeadOID            string
	ReviewPass         int
	Phase              string
	Changes            []ReviewPathChange
	BranchDiff         []byte
	DeltaDiff          []byte
	ScopeDiff          []byte
	Cycle1PackagePaths []string
	BasePackagePaths   []string
}

// RequiredReviewRoster is the exact persona list required for one review pass.
type RequiredReviewRoster struct {
	SchemaVersion string   `json:"schema_version"`
	ReviewPass    int      `json:"review_pass"`
	Phase         string   `json:"phase,omitempty"`
	Personas      []string `json:"personas"`
	DocsOnlyTierB bool     `json:"docs_only_tier_b,omitempty"`
}

// ReviewPacketResult reports the immutable committed objects exported by
// PrepareReviewPacket.
type ReviewPacketResult struct {
	SchemaVersion       string               `json:"schema_version"`
	PacketDir           string               `json:"packet_dir"`
	BaseOID             string               `json:"base_oid"`
	HeadOID             string               `json:"head_oid"`
	LastReviewedHeadOID string               `json:"last_reviewed_head_oid,omitempty"`
	ReviewPass          int                  `json:"review_pass"`
	BranchPaths         []string             `json:"branch_paths"`
	DeltaPaths          []string             `json:"delta_paths,omitempty"`
	ImpactNeighborhood  ImpactNeighborhood   `json:"impact_neighborhood"`
	RequiredRoster      RequiredReviewRoster `json:"required_roster"`
	ExportedFiles       int                  `json:"exported_files"`
	PayloadBytes        int64                `json:"payload_bytes"`
}

// ReviewPacket is an alias for the result of PrepareReviewPacket.
type ReviewPacket = ReviewPacketResult

type reviewPacketFileEntry struct {
	Path     string `json:"path"`
	Status   string `json:"status,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Exported bool   `json:"exported"`
	Skipped  string `json:"skipped,omitempty"`
	Target   string `json:"target,omitempty"`
}

var reviewPacketRename = os.Rename
var concreteWindowsErrnoEnabled = runtime.GOOS == "windows"
var windowsRenameBackoffs = safefs.WindowsFileRetryDelays()

func isReviewPacketTransientWindowsRenameError(err error) bool {
	var errno syscall.Errno
	return concreteWindowsErrnoEnabled && errors.As(err, &errno) &&
		(errno == syscall.Errno(5) || errno == syscall.Errno(32))
}

func renameReviewPacketDirectory(src, dst string) error {
	for attempt := 0; ; attempt++ {
		err := reviewPacketRename(src, dst)
		if err == nil || attempt >= len(windowsRenameBackoffs) || !isReviewPacketTransientWindowsRenameError(err) {
			return err
		}
		time.Sleep(windowsRenameBackoffs[attempt])
	}
}

type reviewPacketFileBudget struct {
	MaxFiles        int   `json:"max_files"`
	MaxBytes        int64 `json:"max_bytes"`
	Files           int   `json:"files"`
	Bytes           int64 `json:"bytes"`
	WithinFileLimit bool  `json:"within_file_limit"`
	WithinByteLimit bool  `json:"within_byte_limit"`
}

type reviewPacketEscapeChecks struct {
	SchemaVersion           string                 `json:"schema_version"`
	RawShellEscapes         []string               `json:"raw_shell_escapes"`
	LineEndingAnomalies     []string               `json:"line_ending_anomalies"`
	FileBudget              reviewPacketFileBudget `json:"file_budget"`
	UntrackedForeignOverlap []string               `json:"untracked_or_foreign_overlap"`
}

// PrepareReviewPacket resolves immutable Git objects, exports a bounded
// LF-normalized packet, and computes the exact required review roster.
func PrepareReviewPacket(
	ctx context.Context,
	workspace string,
	provider ImpactProvider,
	opts ReviewPacketOptions,
) (ReviewPacketResult, error) {
	root, err := reviewPacketWorkspaceRoot(workspace)
	if err != nil {
		return ReviewPacketResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ReviewPacketResult{}, err
	}
	if opts.ReviewPass < 1 {
		opts.ReviewPass = 1
	}
	if strings.TrimSpace(opts.Phase) == "" {
		opts.Phase = "ship"
	}
	baseRef := reviewPacketFirst(opts.BaseRef, opts.Base)
	headRef := reviewPacketFirst(opts.HeadRef, opts.Head)
	lastReviewedRef := reviewPacketFirst(opts.LastReviewedHead, opts.LastReviewedHeadRef)
	if baseRef == "" {
		return ReviewPacketResult{}, errors.New("review packet: base ref is required")
	}
	if headRef == "" {
		headRef = "HEAD"
	}
	if opts.ReviewPass >= 2 && lastReviewedRef == "" {
		return ReviewPacketResult{}, errors.New("review packet: last reviewed head is required for review pass 2+")
	}

	refs := []string{baseRef, headRef}
	if lastReviewedRef != "" {
		refs = append(refs, lastReviewedRef)
	}
	resolvedRefs, err := reviewPacketResolveCommits(ctx, root, refs...)
	if err != nil {
		return ReviewPacketResult{}, err
	}
	baseOID, headOID := resolvedRefs[0], resolvedRefs[1]
	mergeBaseOID, err := reviewPacketMergeBase(ctx, root, baseOID, headOID)
	if err != nil {
		return ReviewPacketResult{}, err
	}
	lastReviewedOID := ""
	impactBaseOID := mergeBaseOID
	if lastReviewedRef != "" {
		lastReviewedOID = resolvedRefs[2]
		impactBaseOID = lastReviewedOID
		if err := reviewPacketRequireAncestor(ctx, root, lastReviewedOID, headOID); err != nil {
			return ReviewPacketResult{}, err
		}
	}

	branchChanges, branchDiff, err := reviewPacketDiffAndChanges(ctx, root, mergeBaseOID, headOID)
	if err != nil {
		return ReviewPacketResult{}, err
	}
	branchPaths := reviewPacketChangePaths(branchChanges)
	basePackagePaths, err := reviewPacketExistingPackagePaths(ctx, root, mergeBaseOID, branchChanges)
	if err != nil {
		return ReviewPacketResult{}, err
	}

	scopeChanges, scopePaths, scopeDiff := branchChanges, branchPaths, branchDiff
	deltaChanges := []ReviewPathChange(nil)
	deltaPaths := []string(nil)
	deltaDiff := []byte(nil)
	if opts.ReviewPass >= 2 {
		deltaChanges, deltaDiff, err = reviewPacketDiffAndChanges(ctx, root, lastReviewedOID, headOID)
		if err != nil {
			return ReviewPacketResult{}, err
		}
		deltaPaths = reviewPacketChangePaths(deltaChanges)
		scopeChanges, scopePaths, scopeDiff = deltaChanges, deltaPaths, deltaDiff
	}

	if provider == nil && !opts.AllowNoImpactProvider {
		return ReviewPacketResult{}, errors.New("review packet: impact provider is required")
	}
	impact := ImpactNeighborhood{Source: "not_requested", ChangedPaths: append([]string(nil), scopePaths...)}
	if provider != nil {
		impact, err = provider.ResolveImpact(ctx, root, impactBaseOID, headOID, append([]string(nil), scopePaths...))
		if err != nil {
			return ReviewPacketResult{}, fmt.Errorf("review packet: resolve impact: %w", err)
		}
		impact.ChangedPaths = append([]string(nil), scopePaths...)
		impact.DeltaPaths = append([]string(nil), scopePaths...)
		impact = normalizeImpactNeighborhood(impact)
	}
	roster, err := BuildDynamicReviewRoster(ReviewRosterRequest{
		Workspace:          root,
		BaseOID:            mergeBaseOID,
		HeadOID:            headOID,
		ReviewPass:         opts.ReviewPass,
		Phase:              opts.Phase,
		Changes:            scopeChanges,
		BranchDiff:         branchDiff,
		DeltaDiff:          deltaDiff,
		ScopeDiff:          scopeDiff,
		Cycle1PackagePaths: opts.Cycle1PackagePaths,
		BasePackagePaths:   basePackagePaths,
	})
	if err != nil {
		return ReviewPacketResult{}, fmt.Errorf("review packet: build roster: %w", err)
	}
	if opts.DocsOnlyTierB != nil && roster.DocsOnlyTierB != *opts.DocsOnlyTierB {
		return ReviewPacketResult{}, fmt.Errorf(
			"review packet: caller docs-only Tier B authority %t disagrees with committed roster authority %t",
			*opts.DocsOnlyTierB,
			roster.DocsOnlyTierB,
		)
	}
	roster.DocsOnlyTierB = roster.DocsOnlyTierB || opts.DocsOnlyTierB != nil && *opts.DocsOnlyTierB
	if opts.ReviewPass >= 2 && len(opts.Cycle2Attestations) != 0 {
		roster.Personas = reviewPacketCycle2Dispatch(roster.Personas, deltaDiff, opts.Cycle2Attestations, opts.ReviewPass)
	}

	payloads := make(map[string][]byte)
	payloads["branch.diff"] = normalizeReviewPacketLF(branchDiff)
	if opts.ReviewPass >= 2 {
		payloads["delta.diff"] = normalizeReviewPacketLF(deltaDiff)
	}
	payloadBudget := reviewPacketPayloadBytes(payloads)
	exportedPathCount := 0
	for _, change := range scopeChanges {
		if change.Mode == "100644" || change.Mode == "100755" || change.Mode == "120000" {
			exportedPathCount++
		}
	}
	artifactCount := 5 // branch diff, impact, roster, manifest, escape checks.
	if opts.ReviewPass >= 2 {
		artifactCount++
	}
	if exportedPathCount+artifactCount > maxReviewPayloadFiles {
		return ReviewPacketResult{}, fmt.Errorf(
			"review packet: projected file count %d exceeds %d",
			exportedPathCount+artifactCount,
			maxReviewPayloadFiles,
		)
	}
	lineAnomalies := []string{}
	entries := make([]reviewPacketFileEntry, 0, len(scopeChanges))
	for _, change := range scopeChanges {
		entry := reviewPacketFileEntry{Path: change.Path, Status: change.Status, Mode: change.Mode}
		switch change.Mode {
		case "100644", "100755":
			raw, readErr := reviewPacketShowBlobBounded(
				ctx,
				root,
				headOID,
				change.Path,
				maxReviewPayloadBytes-payloadBudget,
			)
			if readErr != nil {
				return ReviewPacketResult{}, readErr
			}
			if bytes.Contains(raw, []byte{'\r'}) {
				lineAnomalies = append(lineAnomalies, change.Path)
			}
			entry.Exported = true
			normalized := normalizeReviewPacketLF(raw)
			payloads[path.Join("files", change.Path)] = normalized
			payloadBudget += int64(len(normalized))
		case "120000":
			target, readErr := reviewPacketShowBlobBounded(
				ctx,
				root,
				headOID,
				change.Path,
				maxReviewPayloadBytes-payloadBudget,
			)
			if readErr != nil {
				return ReviewPacketResult{}, readErr
			}
			if bytes.IndexByte(target, 0) >= 0 || !utf8.Valid(target) {
				return ReviewPacketResult{}, fmt.Errorf("review packet: symlink %q target is not safe text", change.Path)
			}
			entry.Exported = true
			entry.Target = strings.TrimRight(string(target), "\n")
			metadata, marshalErr := reviewPacketJSON(map[string]string{
				"mode":   "120000",
				"path":   change.Path,
				"target": entry.Target,
			})
			if marshalErr != nil {
				return ReviewPacketResult{}, marshalErr
			}
			payloads[path.Join("files", change.Path)] = metadata
			payloadBudget += int64(len(metadata))
		case "160000":
			entry.Skipped = "gitlink"
		case "000000", "":
			entry.Skipped = "deleted"
		default:
			entry.Skipped = "non_regular"
		}
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	sort.Strings(lineAnomalies)

	impactJSON, err := reviewPacketJSON(impact)
	if err != nil {
		return ReviewPacketResult{}, fmt.Errorf("review packet: encode impact neighborhood: %w", err)
	}
	rosterJSON, err := reviewPacketJSON(roster)
	if err != nil {
		return ReviewPacketResult{}, fmt.Errorf("review packet: encode roster: %w", err)
	}
	manifestJSON, err := reviewPacketJSON(entries)
	if err != nil {
		return ReviewPacketResult{}, fmt.Errorf("review packet: encode file manifest: %w", err)
	}
	payloads["impact_neighborhood.json"] = impactJSON
	payloads["required_roster.json"] = rosterJSON
	payloads["file_manifest.json"] = manifestJSON

	worktreeOverlap, err := reviewPacketWorktreeOverlap(ctx, root, append(branchPaths, deltaPaths...))
	if err != nil {
		return ReviewPacketResult{}, err
	}
	escape := reviewPacketEscapeChecks{
		SchemaVersion:           ReviewPacketSchemaVersion,
		RawShellEscapes:         []string{},
		LineEndingAnomalies:     lineAnomalies,
		UntrackedForeignOverlap: reviewPacketSortedUnique(worktreeOverlap),
		FileBudget: reviewPacketFileBudget{
			MaxFiles:        maxReviewPayloadFiles,
			MaxBytes:        maxReviewPayloadBytes,
			Files:           len(payloads) + 1,
			WithinFileLimit: len(payloads)+1 <= maxReviewPayloadFiles,
		},
	}
	escapeJSON, err := reviewPacketEscapeChecksJSON(escape, reviewPacketPayloadBytes(payloads))
	if err != nil {
		return ReviewPacketResult{}, fmt.Errorf("review packet: encode escape checks: %w", err)
	}
	payloads["escape_checks.json"] = escapeJSON
	totalBytes := reviewPacketPayloadBytes(payloads)
	if len(payloads) > maxReviewPayloadFiles {
		return ReviewPacketResult{}, fmt.Errorf(
			"review packet: file count %d exceeds %d",
			len(payloads),
			maxReviewPayloadFiles,
		)
	}
	if totalBytes > maxReviewPayloadBytes {
		return ReviewPacketResult{}, fmt.Errorf(
			"review packet: payload bytes %d exceed %d",
			totalBytes,
			maxReviewPayloadBytes,
		)
	}

	names := make([]string, 0, len(payloads))
	for name := range payloads {
		names = append(names, name)
	}
	sort.Strings(names)
	packetRel := path.Join(".gsd", "runtime", "tmp", "review-packet", headOID)
	packetDir, err := publishReviewPacket(root, packetRel, names, payloads)
	if err != nil {
		return ReviewPacketResult{}, err
	}
	return ReviewPacketResult{
		SchemaVersion:       ReviewPacketSchemaVersion,
		PacketDir:           packetDir,
		BaseOID:             baseOID,
		HeadOID:             headOID,
		LastReviewedHeadOID: lastReviewedOID,
		ReviewPass:          opts.ReviewPass,
		BranchPaths:         branchPaths,
		DeltaPaths:          deltaPaths,
		ImpactNeighborhood:  impact,
		RequiredRoster:      roster,
		ExportedFiles:       len(payloads),
		PayloadBytes:        totalBytes,
	}, nil
}

// BuildDynamicReviewRoster selects the deterministic review persona roster
// from committed changed-path, mode, and diff-hunk evidence.
func BuildDynamicReviewRoster(req ReviewRosterRequest) (RequiredReviewRoster, error) {
	if req.ReviewPass < 1 {
		req.ReviewPass = 1
	}
	phase := strings.ToLower(strings.TrimSpace(req.Phase))
	if phase == "" {
		phase = "ship"
	}
	if req.Workspace == "" {
		return RequiredReviewRoster{}, errors.New("review roster: workspace is required")
	}
	roots, err := ResolveReviewProseRoots(req.Workspace)
	if err != nil {
		return RequiredReviewRoster{}, err
	}
	changes := normalizeReviewPathChanges(req.Changes)
	roster := RequiredReviewRoster{
		SchemaVersion: ReviewPacketSchemaVersion,
		ReviewPass:    req.ReviewPass,
		Phase:         phase,
		Personas:      []string{},
	}
	if reviewPacketChangesArePureDocs(roots, changes) {
		roster.Personas = []string{"Evidence Consistency Reviewer", "rubber-duck"}
		roster.DocsOnlyTierB = true
		return roster, nil
	}

	add := func(persona string) {
		for _, existing := range roster.Personas {
			if existing == persona {
				return
			}
		}
		roster.Personas = append(roster.Personas, persona)
	}
	add("Correctness Reviewer")
	add("Security Reviewer")
	add("rubber-duck")

	installedLanguages := reviewPacketInstalledLanguageReviewers(req.Workspace)
	languageOrder := []string{"Go Reviewer", "Python Reviewer", "TypeScript Reviewer", "Rust Reviewer"}
	extensions := map[string]string{
		".go":  "Go Reviewer",
		".py":  "Python Reviewer",
		".ts":  "TypeScript Reviewer",
		".tsx": "TypeScript Reviewer",
		".js":  "TypeScript Reviewer",
		".rs":  "Rust Reviewer",
	}
	neededLanguages := map[string]bool{}
	for _, change := range changes {
		if persona := extensions[strings.ToLower(path.Ext(change.Path))]; persona != "" {
			neededLanguages[persona] = true
		}
	}
	for _, persona := range languageOrder {
		if neededLanguages[persona] && installedLanguages[persona] {
			add(persona)
		}
	}

	scopeDiff := req.ScopeDiff
	if len(scopeDiff) == 0 {
		scopeDiff = req.DeltaDiff
	}
	if len(scopeDiff) == 0 {
		scopeDiff = req.BranchDiff
	}
	additions := reviewPacketAddedLines(scopeDiff)
	packagePaths := reviewPacketPackagePaths(changes)
	if reviewPacketConcurrencyEvidence(changes, additions) {
		add("Concurrency Reviewer")
	}
	stagePlanReview := phase == "plan-review" || phase == "stage-plan-review"
	architecture := false
	if stagePlanReview {
		architecture = true
	} else if req.ReviewPass == 1 {
		architecture = len(packagePaths) > 3 ||
			reviewPacketIntroducesPackageOrModule(changes, req.BasePackagePaths) ||
			reviewPacketPublicContractChanges(changes, additions)
	} else {
		architecture = reviewPacketIntroducesNewPackage(req.Cycle1PackagePaths, changes, packagePaths)
	}
	if architecture {
		add("Architecture Strategist")
	}
	if reviewPacketHasPrefix(changes, "templates/", ".github/", "schemas/") {
		add("Template Integrity Reviewer")
	}
	if reviewPacketSchemaCLIDocsCoupling(changes) {
		add("Schema-CLI-Docs Coupling Reviewer")
	}
	if reviewPacketAgentNativeParity(changes) {
		add("Agent-Native Parity Reviewer")
	}
	scopeBoundary := stagePlanReview
	if req.ReviewPass == 1 && (len(packagePaths) > 3 || len(changes) > 5 ||
		reviewPacketNewCLIConfigOrSchema(changes, additions)) {
		scopeBoundary = true
	}
	if scopeBoundary {
		add("Scope Boundary Auditor")
	}
	if reviewPacketConstitutionScenario(changes) {
		add("Constitution Reviewer")
	}
	if stagePlanReview || phase == "closure" || phase == "closure-readiness" ||
		reviewPacketHasPrefix(changes, "docs/closure/", "docs/reviews/") {
		add("Evidence Consistency Reviewer")
	}
	return roster, nil
}

func reviewPacketWorkspaceRoot(workspace string) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		return "", errors.New("review packet: workspace is required")
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("review packet: resolve workspace: %w", err)
	}
	resolved, err := safefs.ResolveContainedPath(abs, ".")
	if err != nil {
		return "", fmt.Errorf("review packet: workspace is not contained: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("review packet: workspace is not a directory")
	}
	return resolved, nil
}

func reviewPacketFirst(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func isOptionLikeRef(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), "-")
}

func reviewPacketValidateRef(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("empty Git ref")
	}
	if isOptionLikeRef(value) || len(value) > 512 ||
		strings.Contains(value, `\`) || strings.Contains(value, ":") ||
		strings.Contains(value, "@{") || strings.Contains(value, "..") {
		return fmt.Errorf("unsafe Git ref %q", value)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("unsafe control byte in Git ref %q", value)
		}
	}
	return nil
}

func reviewPacketValidateLexicalPOSIXPath(value string) error {
	if value == "" || value != strings.TrimSpace(value) || strings.Contains(value, `\`) ||
		path.IsAbs(value) || filepath.IsAbs(value) || strings.Contains(value, ":") ||
		strings.ContainsRune(value, 0) {
		return fmt.Errorf("unsafe repository path %q", value)
	}
	clean := path.Clean(value)
	if clean == "." || clean != value || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("repository path %q is not clean and relative", value)
	}
	components := strings.Split(clean, "/")
	for _, component := range components {
		if component == "" || component == "." || component == ".." ||
			(strings.EqualFold(component, ".git") && component == components[0]) {
			return fmt.Errorf("unsafe repository path component in %q", value)
		}
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("unsafe control byte in repository path %q", value)
		}
	}
	if err := safefs.RejectUnsafePathNames(value); err != nil {
		return fmt.Errorf("unsafe repository path %q: %w", value, err)
	}
	return nil
}

func reviewPacketGitEnv() []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_COMMON_DIR": true,
		"GIT_NAMESPACE": true, "GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_CEILING_DIRECTORIES": true, "GIT_DISCOVERY_ACROSS_FILESYSTEM": true, "GIT_PREFIX": true,
		"GIT_REPLACE_REF_BASE": true, "GIT_NO_REPLACE_OBJECTS": true,
	}
	out := make([]string, 0, len(os.Environ())+3)
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "GIT_CONFIG") || drop[upper] {
			continue
		}
		out = append(out, item)
	}
	return append(out,
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
	)
}

func reviewPacketRunGit(ctx context.Context, root string, maxBytes int64, args ...string) (procexec.ExecResult, error) {
	argv := append([]string{"git", "--no-optional-locks"}, args...)
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           argv,
		Dir:            root,
		Env:            reviewPacketGitEnv(),
		MaxOutputBytes: maxBytes,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return result, fmt.Errorf("review packet: git %s: %w", args[0], err)
	}
	if result.ExitCode != 0 {
		return result, fmt.Errorf(
			"review packet: git %s exited %d: %s",
			args[0],
			result.ExitCode,
			strings.TrimSpace(string(result.Stderr)),
		)
	}
	return result, nil
}

func reviewPacketResolveCommits(ctx context.Context, root string, refs ...string) ([]string, error) {
	argv := []string{"rev-parse", "--revs-only"}
	for _, ref := range refs {
		if err := reviewPacketValidateRef(ref); err != nil {
			return nil, fmt.Errorf("review packet: %w", err)
		}
		argv = append(argv, ref+"^{commit}")
	}
	result, err := reviewPacketRunGit(ctx, root, 64<<10, argv...)
	if err != nil {
		return nil, err
	}
	lines := bytes.Fields(result.Stdout)
	if len(lines) != len(refs) {
		return nil, fmt.Errorf("review packet: Git resolved %d refs, expected %d", len(lines), len(refs))
	}
	oids := make([]string, len(refs))
	for index, line := range lines {
		oid, oidErr := reviewPacketSingleOID(line)
		if oidErr != nil {
			return nil, fmt.Errorf("review packet: resolve %q: %w", refs[index], oidErr)
		}
		oids[index] = oid
	}
	return oids, nil
}

func reviewPacketSingleOID(raw []byte) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) != 40 || bytes.ContainsAny(raw, "\r\n") {
		return "", errors.New("git did not return one canonical 40-hex commit OID")
	}
	for _, b := range raw {
		if (b < '0' || b > '9') && (b < 'a' || b > 'f') {
			return "", errors.New("git returned a non-canonical commit OID")
		}
	}
	return string(raw), nil
}

func reviewPacketMergeBase(ctx context.Context, root, baseOID, headOID string) (string, error) {
	result, err := reviewPacketRunGit(ctx, root, 64<<10, "merge-base", baseOID, headOID)
	if err != nil {
		return "", err
	}
	return reviewPacketSingleOID(result.Stdout)
}

func reviewPacketRequireAncestor(ctx context.Context, root, ancestorOID, descendantOID string) error {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-optional-locks", "merge-base", "--is-ancestor", ancestorOID, descendantOID},
		Dir:            root,
		Env:            reviewPacketGitEnv(),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return fmt.Errorf("review packet: verify review ancestry: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("review packet: last reviewed head %s is not an ancestor of %s", ancestorOID, descendantOID)
	}
	return nil
}

func reviewPacketDiffAndChanges(
	ctx context.Context,
	root, baseOID, headOID string,
) ([]ReviewPathChange, []byte, error) {
	result, err := reviewPacketRunGit(
		ctx,
		root,
		maxReviewPayloadBytes+1,
		"diff",
		"--no-ext-diff",
		"--no-textconv",
		"--no-color",
		"--no-renames",
		"--raw",
		"-z",
		"-p",
		baseOID+".."+headOID,
		"--",
	)
	if err != nil {
		return nil, nil, err
	}
	if len(result.Stdout) > maxReviewPayloadBytes {
		return nil, nil, fmt.Errorf("review packet: diff exceeds %d bytes", maxReviewPayloadBytes)
	}
	raw, patch, found := bytes.Cut(result.Stdout, []byte{0, 0})
	if !found {
		trimmed := bytes.TrimSpace(result.Stdout)
		if len(trimmed) == 0 {
			return []ReviewPathChange{}, []byte{}, nil
		}
		return nil, nil, errors.New("review packet: malformed combined Git raw/patch output")
	}
	changes, err := reviewPacketParseRawChanges(raw)
	if err != nil {
		return nil, nil, err
	}
	return changes, append([]byte(nil), patch...), nil
}

func reviewPacketParseRawChanges(raw []byte) ([]ReviewPathChange, error) {
	raw = bytes.TrimSuffix(raw, []byte{0})
	parts := bytes.Split(raw, []byte{0})
	changes := make([]ReviewPathChange, 0, len(parts)/2)
	for index := 0; index+1 < len(parts); index += 2 {
		metadata := bytes.Fields(parts[index])
		repoPath := string(parts[index+1])
		if len(metadata) == 0 && repoPath == "" {
			continue
		}
		if len(metadata) != 5 || len(metadata[0]) < 2 || len(metadata[4]) < 1 || !utf8.ValidString(repoPath) {
			return nil, errors.New("review packet: malformed Git changed-path output")
		}
		if err := reviewPacketValidateLexicalPOSIXPath(repoPath); err != nil {
			return nil, fmt.Errorf("review packet: changed path: %w", err)
		}
		changes = append(changes, ReviewPathChange{
			Path:   repoPath,
			Status: string(metadata[4][:1]),
			Mode:   string(metadata[1]),
		})
	}
	if len(changes) > maxReviewPayloadFiles {
		return nil, fmt.Errorf("review packet: changed-path count %d exceeds %d", len(changes), maxReviewPayloadFiles)
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, nil
}

func reviewPacketChangePaths(changes []ReviewPathChange) []string {
	paths := make([]string, 0, len(changes))
	for _, change := range changes {
		paths = append(paths, change.Path)
	}
	sort.Strings(paths)
	return paths
}

func reviewPacketShowBlobBounded(
	ctx context.Context,
	root, headOID, repoPath string,
	remainingBytes int64,
) ([]byte, error) {
	if err := reviewPacketValidateLexicalPOSIXPath(repoPath); err != nil {
		return nil, err
	}
	if remainingBytes < 0 {
		remainingBytes = 0
	}
	if remainingBytes == 0 {
		return nil, fmt.Errorf("review packet: no payload budget remains before blob %q", repoPath)
	}
	result, err := reviewPacketRunGit(
		ctx,
		root,
		remainingBytes+1,
		"show",
		"--no-ext-diff",
		"--no-textconv",
		"--no-color",
		headOID+":"+repoPath,
	)
	if err != nil {
		return nil, err
	}
	if int64(len(result.Stdout)) > remainingBytes {
		return nil, fmt.Errorf(
			"review packet: blob %q would exceed cumulative %d-byte limit",
			repoPath,
			maxReviewPayloadBytes,
		)
	}
	return append([]byte(nil), result.Stdout...), nil
}

func normalizeReviewPacketLF(raw []byte) []byte {
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(raw, []byte("\r"), []byte("\n"))
}

func normalizeImpactNeighborhood(neighborhood ImpactNeighborhood) ImpactNeighborhood {
	neighborhood.ChangedPaths = reviewPacketSortedUnique(neighborhood.ChangedPaths)
	neighborhood.DeltaPaths = reviewPacketSortedUnique(neighborhood.DeltaPaths)
	neighborhood.DirectCallers = reviewPacketSortedUnique(neighborhood.DirectCallers)
	neighborhood.Importers = reviewPacketSortedUnique(neighborhood.Importers)
	neighborhood.AffectedFiles = reviewPacketSortedUnique(neighborhood.AffectedFiles)
	sort.Slice(neighborhood.Edges, func(i, j int) bool {
		left := neighborhood.Edges[i].From + "\x00" + neighborhood.Edges[i].To + "\x00" + neighborhood.Edges[i].Kind
		right := neighborhood.Edges[j].From + "\x00" + neighborhood.Edges[j].To + "\x00" + neighborhood.Edges[j].Kind
		return left < right
	})
	return neighborhood
}

func reviewPacketSortedUnique(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func reviewPacketCycle2Dispatch(
	roster []string,
	deltaDiff []byte,
	attestations []ReviewCycleAttestation,
	reviewPass int,
) []string {
	selected := map[string]bool{"rubber-duck": true}
	for _, attestation := range attestations {
		if reviewPass > 2 && attestation.ReviewPass == reviewPass-1 && attestation.Verdict == "FAIL" {
			selected[attestation.Persona] = true
		}
	}
	rosterSet := reviewGovStringSet(roster)
	lowerDelta := strings.ToLower(string(deltaDiff))
	if rosterSet["Security Reviewer"] && reviewPacketDeltaHasSecurityToken(lowerDelta) {
		selected["Security Reviewer"] = true
	}
	if rosterSet["Concurrency Reviewer"] {
		selected["Concurrency Reviewer"] = true
	}
	preferred := []string{
		"Correctness Reviewer", "Security Reviewer", "rubber-duck", "Go Reviewer",
		"Python Reviewer", "TypeScript Reviewer", "Rust Reviewer", "Concurrency Reviewer",
		"Architecture Strategist", "Template Integrity Reviewer",
		"Schema-CLI-Docs Coupling Reviewer", "Agent-Native Parity Reviewer",
		"Scope Boundary Auditor", "Constitution Reviewer", "Evidence Consistency Reviewer",
	}
	out := make([]string, 0, len(selected))
	for _, persona := range preferred {
		if selected[persona] {
			out = append(out, persona)
			delete(selected, persona)
		}
	}
	remaining := make([]string, 0, len(selected))
	for persona := range selected {
		remaining = append(remaining, persona)
	}
	sort.Strings(remaining)
	return append(out, remaining...)
}

func reviewPacketDeltaHasSecurityToken(delta string) bool {
	for _, token := range []string{
		"auth", "credential", "crypto", "permission", "secret", "signature",
		"symlink", "token", "traversal", "injection", "tls", "ssh",
	} {
		if strings.Contains(delta, token) {
			return true
		}
	}
	return false
}

func normalizeReviewPathChanges(changes []ReviewPathChange) []ReviewPathChange {
	out := append([]ReviewPathChange(nil), changes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func reviewPacketChangesArePureDocs(roots ReviewProseRootConfig, changes []ReviewPathChange) bool {
	if len(changes) == 0 {
		return false
	}
	for _, change := range changes {
		ext := strings.ToLower(path.Ext(change.Path))
		base := strings.ToLower(path.Base(change.Path))
		prose := ext == ".md" || ext == ".txt" || base == "readme" || base == "changelog"
		tier := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: change.Path})
		if change.Mode != "100644" || !prose || tier != ReviewTierSemantic {
			return false
		}
	}
	return true
}

func reviewPacketInstalledLanguageReviewers(workspace string) map[string]bool {
	installed := map[string]bool{}
	candidates := []struct {
		persona string
		files   []string
	}{
		{"Go Reviewer", []string{"go-reviewer.agent.md"}},
		{"Python Reviewer", []string{"python-reviewer.agent.md"}},
		{"TypeScript Reviewer", []string{"typescript-reviewer.agent.md", "javascript-reviewer.agent.md"}},
		{"Rust Reviewer", []string{"rust-reviewer.agent.md"}},
	}
	for _, candidate := range candidates {
		for _, name := range candidate.files {
			rel := filepath.Join(".github", "agents", "subagents", name)
			resolved, err := safefs.ResolveContainedPath(workspace, rel)
			if err != nil {
				continue
			}
			info, statErr := os.Lstat(resolved)
			if statErr == nil && info.Mode().IsRegular() {
				installed[candidate.persona] = true
				break
			}
		}
	}
	return installed
}

func reviewPacketAddedLines(diff []byte) string {
	var additions []string
	for _, line := range strings.Split(string(diff), "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			additions = append(additions, line[1:])
		}
	}
	return strings.Join(additions, "\n")
}

func reviewPacketPackagePaths(changes []ReviewPathChange) []string {
	seen := map[string]bool{}
	for _, change := range changes {
		ext := strings.ToLower(path.Ext(change.Path))
		switch ext {
		case ".go", ".py", ".ts", ".tsx", ".js", ".rs":
			packagePath := path.Dir(change.Path)
			seen[packagePath] = true
		}
	}
	out := make([]string, 0, len(seen))
	for packagePath := range seen {
		out = append(out, packagePath)
	}
	sort.Strings(out)
	return out
}

func reviewPacketConcurrencyEvidence(changes []ReviewPathChange, additions string) bool {
	lower := strings.ToLower(additions)
	indicators := []string{
		"\ngo ", "go ", "sync.", "chan ", "<-chan", "atomic.", "errgroup",
		"exec.command", "flock", "lockfileex", "createprocess", "thread",
		"async ", "await ", "waitgroup", "mutex",
	}
	for _, indicator := range indicators {
		if strings.Contains(lower, indicator) {
			return true
		}
	}
	for _, change := range changes {
		lowerPath := strings.ToLower(change.Path)
		if strings.Contains(lowerPath, "lock") || strings.Contains(lowerPath, "session-lease") {
			return true
		}
	}
	return false
}

func reviewPacketIntroducesPackageOrModule(changes []ReviewPathChange, basePackages []string) bool {
	baseSet := make(map[string]bool, len(basePackages))
	for _, packagePath := range basePackages {
		baseSet[packagePath] = true
	}
	for _, change := range changes {
		for _, packagePath := range reviewPacketPackagePaths([]ReviewPathChange{change}) {
			if change.Status == "A" && (basePackages == nil || !baseSet[packagePath]) {
				return true
			}
		}
		base := strings.ToLower(path.Base(change.Path))
		if base == "go.mod" || base == "package.json" || base == "cargo.toml" || base == "pyproject.toml" {
			return true
		}
	}
	return false
}

func reviewPacketIntroducesNewPackage(prior []string, changes []ReviewPathChange, currentPackages []string) bool {
	priorSet := make(map[string]bool, len(prior))
	for _, packagePath := range prior {
		priorSet[packagePath] = true
	}
	addedPackages := map[string]bool{}
	for _, change := range changes {
		if change.Status != "A" {
			continue
		}
		for _, packagePath := range reviewPacketPackagePaths([]ReviewPathChange{change}) {
			addedPackages[packagePath] = true
		}
	}
	if len(prior) == 0 {
		return len(addedPackages) > 0
	}
	for packagePath := range addedPackages {
		if !priorSet[packagePath] {
			return true
		}
	}
	_ = currentPackages
	return false
}

func reviewPacketPublicContractChanges(changes []ReviewPathChange, additions string) bool {
	cliContract := reviewPacketHasPrefix(changes, "cmd/", "internal/cli/") &&
		(strings.Contains(additions, "--") || strings.Contains(strings.ToLower(additions), "paramstring") ||
			strings.Contains(strings.ToLower(additions), "flag."))
	return cliContract || reviewPacketHasPrefix(changes, "schemas/") ||
		reviewPacketHasPath(changes, ".mcp.json") ||
		reviewPacketHasPath(changes, "internal/ops/mcp.go")
}

func reviewPacketHasPrefix(changes []ReviewPathChange, prefixes ...string) bool {
	for _, change := range changes {
		for _, prefix := range prefixes {
			if strings.HasPrefix(change.Path, prefix) {
				return true
			}
		}
	}
	return false
}

func reviewPacketHasPath(changes []ReviewPathChange, wanted ...string) bool {
	for _, change := range changes {
		for _, want := range wanted {
			if change.Path == want {
				return true
			}
		}
	}
	return false
}

func reviewPacketSchemaCLIDocsCoupling(changes []ReviewPathChange) bool {
	hasSchema := reviewPacketHasPrefix(changes, "schemas/")
	hasCLI := reviewPacketHasPrefix(changes, "internal/cli/")
	hasDocs := reviewPacketHasPrefix(changes, "docs/")
	hasInstallSkill := reviewPacketHasPrefix(
		changes,
		".github/skills/install-harness/",
		".github/skills/tune-harness/",
		"templates/skills/install-harness/",
		"templates/skills/tune-harness/",
	)
	return (hasSchema && (hasCLI || hasDocs)) || hasInstallSkill
}

func reviewPacketAgentNativeParity(changes []ReviewPathChange) bool {
	return reviewPacketHasPath(changes, ".mcp.json") ||
		reviewPacketHasPrefix(changes, "internal/ops/mcp", ".github/agents/", ".github/skills/")
}

func reviewPacketNewCLIConfigOrSchema(changes []ReviewPathChange, additions string) bool {
	if reviewPacketHasPrefix(changes, "schemas/") ||
		reviewPacketHasPath(changes, ".gsd/config.yaml", ".gsd/workspace-profile.yaml") {
		return true
	}
	lower := strings.ToLower(additions)
	return strings.Contains(lower, "flag.") ||
		strings.Contains(lower, "paramstring") ||
		strings.Contains(lower, "paramint") ||
		strings.Contains(lower, "parambool") ||
		strings.Contains(additions, "--")
}

func reviewPacketConstitutionScenario(changes []ReviewPathChange) bool {
	if reviewPacketHasPrefix(changes,
		".github/policies/",
		".github/instructions/",
		"templates/policies/",
		"templates/instructions/",
	) {
		return true
	}
	for _, change := range changes {
		lower := strings.ToLower(change.Path)
		if strings.HasPrefix(lower, "internal/ops/") {
			base := path.Base(lower)
			if strings.Contains(base, "governance") || strings.Contains(base, "policy") ||
				strings.Contains(base, "reviewmanifest") || strings.Contains(base, "reviewvalidate") {
				return true
			}
		}
		switch strings.ToLower(path.Base(change.Path)) {
		case "go.mod", "go.sum", "package.json", "package-lock.json", "cargo.toml", "cargo.lock",
			"pyproject.toml", "requirements.txt":
			return true
		}
	}
	return false
}

func reviewPacketJSON(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func reviewPacketPayloadBytes(payloads map[string][]byte) int64 {
	var total int64
	for _, data := range payloads {
		total += int64(len(data))
	}
	return total
}

func reviewPacketEscapeChecksJSON(
	escape reviewPacketEscapeChecks,
	otherPayloadBytes int64,
) ([]byte, error) {
	encoded, err := reviewPacketJSON(escape)
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 4; attempt++ {
		escape.FileBudget.Bytes = otherPayloadBytes + int64(len(encoded))
		escape.FileBudget.WithinByteLimit = escape.FileBudget.Bytes <= escape.FileBudget.MaxBytes
		next, marshalErr := reviewPacketJSON(escape)
		if marshalErr != nil {
			return nil, marshalErr
		}
		if bytes.Equal(next, encoded) {
			return next, nil
		}
		encoded = next
	}
	return nil, errors.New("review packet escape checks byte budget did not stabilize")
}

func reviewPacketExistingPackagePaths(
	ctx context.Context,
	root, baseOID string,
	changes []ReviewPathChange,
) ([]string, error) {
	packages := reviewPacketPackagePaths(changes)
	if len(packages) == 0 {
		return []string{}, nil
	}
	argv := []string{"ls-tree", "-d", "-z", "--name-only", "--full-tree", baseOID, "--"}
	for _, packagePath := range packages {
		argv = append(argv, ":(literal)"+packagePath)
	}
	result, err := reviewPacketRunGit(ctx, root, maxReviewPayloadBytes+1, argv...)
	if err != nil {
		return nil, err
	}
	existing := []string{}
	for _, raw := range bytes.Split(result.Stdout, []byte{0}) {
		if len(raw) != 0 {
			existing = append(existing, string(raw))
		}
	}
	return reviewPacketSortedUnique(existing), nil
}

func reviewPacketWorktreeOverlap(ctx context.Context, root string, reviewPaths []string) ([]string, error) {
	result, err := reviewPacketRunGit(
		ctx,
		root,
		maxReviewPayloadBytes+1,
		"status",
		"--porcelain=v1",
		"-z",
		"--untracked-files=all",
		"--ignore-submodules=none",
	)
	if err != nil {
		return nil, err
	}
	reviewPathSet := make(map[string]struct{}, len(reviewPaths))
	for _, reviewPath := range reviewPaths {
		reviewPathSet[reviewPath] = struct{}{}
	}
	overlap := []string{}
	records := bytes.Split(result.Stdout, []byte{0})
	for index := 0; index < len(records); index++ {
		record := records[index]
		if len(record) < 4 {
			continue
		}
		dirtyPaths := []string{string(record[3:])}
		if record[0] == 'R' || record[0] == 'C' || record[1] == 'R' || record[1] == 'C' {
			index++
			if index < len(records) {
				dirtyPaths = append(dirtyPaths, string(records[index]))
			}
		}
		for _, dirtyPath := range dirtyPaths {
			if !utf8.ValidString(dirtyPath) {
				continue
			}
			if _, reviewed := reviewPathSet[dirtyPath]; !reviewed {
				overlap = append(overlap, dirtyPath)
			}
		}
	}
	return reviewPacketSortedUnique(overlap), nil
}

func openReviewPacketDirectory(workspace, relative string) (*os.Root, error) {
	if err := reviewPacketValidateLexicalPOSIXPath(relative); err != nil {
		return nil, fmt.Errorf("review packet: invalid packet path: %w", err)
	}
	current, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, fmt.Errorf("review packet: open workspace root: %w", err)
	}
	relativeParts := strings.Split(relative, "/")
	relativeSoFar := ""
	for _, component := range relativeParts {
		relativeSoFar = path.Join(relativeSoFar, component)
		contained, resolveErr := safefs.ResolveContainedPath(workspace, filepath.FromSlash(relativeSoFar))
		if resolveErr != nil {
			_ = current.Close()
			return nil, fmt.Errorf("review packet: packet component %q is not contained: %w", relativeSoFar, resolveErr)
		}
		_ = contained
		if err := current.Mkdir(component, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			_ = current.Close()
			return nil, fmt.Errorf("review packet: create packet component %q: %w", relativeSoFar, err)
		}
		info, statErr := current.Lstat(component)
		if statErr != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			_ = current.Close()
			return nil, fmt.Errorf("review packet: packet component %q is not a regular directory", relativeSoFar)
		}
		next, openErr := current.OpenRoot(component)
		if openErr != nil {
			_ = current.Close()
			return nil, fmt.Errorf("review packet: open packet component %q: %w", relativeSoFar, openErr)
		}
		_ = current.Close()
		current = next
	}
	return current, nil
}

func publishReviewPacket(
	workspace, packetRel string,
	names []string,
	payloads map[string][]byte,
) (string, error) {
	packetRel = path.Clean(packetRel)
	if err := reviewPacketValidateLexicalPOSIXPath(packetRel); err != nil {
		return "", fmt.Errorf("review packet: invalid packet path: %w", err)
	}
	parentRel := path.Dir(packetRel)
	leaf := path.Base(packetRel)
	parentRoot, err := openReviewPacketDirectory(workspace, parentRel)
	if err != nil {
		return "", err
	}
	defer func() { _ = parentRoot.Close() }()
	parentPath, err := safefs.ResolveContainedPath(workspace, filepath.FromSlash(parentRel))
	if err != nil {
		return "", fmt.Errorf("review packet: resolve packet parent: %w", err)
	}
	stagePath, err := os.MkdirTemp(parentPath, "."+leaf+".stage-")
	if err != nil {
		return "", fmt.Errorf("review packet: create staging directory: %w", err)
	}
	stageLeaf := filepath.Base(stagePath)
	stageRoot, err := os.OpenRoot(stagePath)
	if err != nil {
		_ = os.Remove(stagePath)
		return "", fmt.Errorf("review packet: open staging directory: %w", err)
	}
	stageOK := false
	stageClosed := false
	defer func() {
		if !stageClosed {
			_ = stageRoot.Close()
		}
		if !stageOK {
			_ = removeReviewPacketEntry(parentRoot, stageLeaf, true)
		}
	}()
	for _, name := range names {
		if err := writeReviewPacketFile(stageRoot, name, payloads[name]); err != nil {
			return "", fmt.Errorf("review packet: stage %q: %w", name, err)
		}
	}
	if err := reviewPacketVerifyTree(stagePath, names, payloads); err != nil {
		return "", fmt.Errorf("review packet: staged seal: %w", err)
	}
	if err := stageRoot.Close(); err != nil {
		return "", fmt.Errorf("review packet: close staged directory: %w", err)
	}
	stageClosed = true
	lockLeaf := ".review-packet-" + sha256ReviewFix(strings.ToLower(packetRel))[:16] + ".lock"
	release, err := safefs.AcquireRootedFileLock(parentRoot, lockLeaf)
	if err != nil {
		return "", fmt.Errorf("review packet: acquire publication lock: %w", err)
	}
	defer release()

	finalPath, err := safefs.ResolveContainedPath(workspace, filepath.FromSlash(packetRel))
	if err != nil {
		return "", fmt.Errorf("review packet: resolve destination: %w", err)
	}
	if info, statErr := parentRoot.Lstat(leaf); statErr == nil {
		if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return "", fmt.Errorf("review packet: destination %q is not a regular directory", packetRel)
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return "", fmt.Errorf("review packet: inspect destination: %w", statErr)
	}

	backupLeaf := "." + leaf + ".backup-" + strings.TrimPrefix(stageLeaf, "."+leaf+".stage-")
	hadOld := false
	if _, err := parentRoot.Lstat(leaf); err == nil {
		if err := renameReviewPacketDirectory(finalPath, filepath.Join(parentPath, backupLeaf)); err != nil {
			return "", fmt.Errorf("review packet: preserve previous publication: %w", err)
		}
		hadOld = true
	}
	if err := renameReviewPacketDirectory(stagePath, finalPath); err != nil {
		if hadOld {
			if rollbackErr := renameReviewPacketDirectory(filepath.Join(parentPath, backupLeaf), finalPath); rollbackErr != nil {
				return "", errors.Join(
					fmt.Errorf("review packet: publish staged directory: %w", err),
					fmt.Errorf("review packet: restore previous publication: %w", rollbackErr),
				)
			}
		}
		return "", fmt.Errorf("review packet: publish staged directory: %w", err)
	}
	stageOK = true
	if err := reviewPacketVerifyTree(finalPath, names, payloads); err != nil {
		publishErr := fmt.Errorf("review packet: published seal changed: %w", err)
		if moveErr := renameReviewPacketDirectory(finalPath, stagePath); moveErr != nil {
			return "", errors.Join(publishErr, fmt.Errorf("review packet: quarantine changed publication: %w", moveErr))
		}
		stageOK = false
		if hadOld {
			if rollbackErr := renameReviewPacketDirectory(filepath.Join(parentPath, backupLeaf), finalPath); rollbackErr != nil {
				return "", errors.Join(publishErr, fmt.Errorf("review packet: restore previous publication: %w", rollbackErr))
			}
		}
		return "", publishErr
	}
	if hadOld {
		if err := removeReviewPacketEntry(parentRoot, backupLeaf, true); err != nil {
			return "", fmt.Errorf("review packet: remove previous publication: %w", err)
		}
	}
	return finalPath, nil
}

func reviewPacketVerifyTree(root string, names []string, payloads map[string][]byte) error {
	seen := map[string]bool{}
	returnPath := func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("%q is a symlink or irregular file", relative)
		}
		if entry.IsDir() {
			return nil
		}
		want, ok := payloads[relative]
		if !ok {
			return fmt.Errorf("unexpected file %q", relative)
		}
		raw, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		if !bytes.Equal(raw, want) {
			return fmt.Errorf("file %q differs from sealed bytes", relative)
		}
		seen[relative] = true
		return nil
	}
	if err := filepath.WalkDir(root, returnPath); err != nil {
		return err
	}
	for _, name := range names {
		if !seen[name] {
			return fmt.Errorf("sealed file %q is missing", name)
		}
	}
	return nil
}

func removeReviewPacketEntry(root *os.Root, name string, directory bool) error {
	if !directory {
		return root.Remove(name)
	}
	child, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	dir, openErr := child.Open(".")
	if openErr != nil {
		_ = child.Close()
		return openErr
	}
	entries, readErr := dir.ReadDir(-1)
	closeErr := dir.Close()
	if readErr != nil {
		_ = child.Close()
		return readErr
	}
	if closeErr != nil {
		_ = child.Close()
		return closeErr
	}
	for _, entry := range entries {
		info, statErr := child.Lstat(entry.Name())
		if statErr != nil {
			_ = child.Close()
			return statErr
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			_ = child.Close()
			return fmt.Errorf("%q is a symlink or irregular file", entry.Name())
		}
		if err := removeReviewPacketEntry(child, entry.Name(), info.IsDir()); err != nil {
			_ = child.Close()
			return err
		}
	}
	if err := child.Close(); err != nil {
		return err
	}
	return root.Remove(name)
}

func ensureReviewPacketParent(root *os.Root, relative string) (*os.Root, error) {
	parts := strings.Split(relative, "/")
	current := root
	owned := false
	for _, component := range parts[:len(parts)-1] {
		if component == "" || component == "." || component == ".." {
			if owned {
				_ = current.Close()
			}
			return nil, fmt.Errorf("review packet: invalid parent component %q", component)
		}
		if err := current.Mkdir(component, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			if owned {
				_ = current.Close()
			}
			return nil, fmt.Errorf("review packet: create parent %q: %w", component, err)
		}
		info, err := current.Lstat(component)
		if err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			if owned {
				_ = current.Close()
			}
			return nil, fmt.Errorf("review packet: parent %q is not a regular directory", component)
		}
		next, err := current.OpenRoot(component)
		if err != nil {
			if owned {
				_ = current.Close()
			}
			return nil, fmt.Errorf("review packet: open parent %q: %w", component, err)
		}
		if owned {
			_ = current.Close()
		}
		current = next
		owned = true
	}
	return current, nil
}

func writeReviewPacketFile(root *os.Root, relative string, data []byte) error {
	if err := reviewPacketValidateLexicalPOSIXPath(relative); err != nil {
		return fmt.Errorf("review packet: invalid output path: %w", err)
	}
	parent, err := ensureReviewPacketParent(root, relative)
	if err != nil {
		return err
	}
	if parent != root {
		defer func() { _ = parent.Close() }()
	}
	parts := strings.Split(relative, "/")
	leaf := parts[len(parts)-1]
	info, statErr := parent.Lstat(leaf)
	exists := statErr == nil
	switch {
	case statErr != nil && !errors.Is(statErr, fs.ErrNotExist):
		return fmt.Errorf("review packet: inspect output %q: %w", relative, statErr)
	case exists && (!info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0):
		return fmt.Errorf("review packet: output %q is not a regular file", relative)
	}
	flags := os.O_WRONLY
	if !exists {
		flags |= os.O_CREATE | os.O_EXCL
	}
	file, openErr := parent.OpenFile(leaf, flags, 0o600)
	if openErr != nil {
		return fmt.Errorf("review packet: open output %q: %w", relative, openErr)
	}
	openedInfo, openedErr := file.Stat()
	if openedErr != nil || !openedInfo.Mode().IsRegular() || (exists && !os.SameFile(info, openedInfo)) {
		_ = file.Close()
		return fmt.Errorf("review packet: output %q changed while opening", relative)
	}
	afterInfo, afterErr := parent.Lstat(leaf)
	if afterErr != nil || !afterInfo.Mode().IsRegular() ||
		afterInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		!os.SameFile(openedInfo, afterInfo) {
		_ = file.Close()
		return fmt.Errorf("review packet: output %q changed after opening", relative)
	}
	if err := file.Truncate(0); err != nil {
		_ = file.Close()
		return fmt.Errorf("review packet: truncate output %q: %w", relative, err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("review packet: write output %q: %w", relative, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("review packet: sync output %q: %w", relative, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("review packet: close output %q: %w", relative, err)
	}
	return nil
}
