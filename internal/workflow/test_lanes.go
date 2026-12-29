package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

type workflowPrePRSelectiveWiringOptions struct {
	Workspace    string
	MergeBase    string
	Head         string
	ChangedPaths []string
	RunnerArgv   []string
	HostRunner   preprci.GuestRunner
	GuestRunner  preprci.GuestRunner
	Target       preprci.AdapterTarget
	Request      preprci.CheckRequest
	HostFlags    []string
	GuestFlags   []string
}

type workflowPrePRSelectiveWiringResult struct {
	Partition preprci.CheckRequest
	Impact    review.ImpactNeighborhood
}

type workflowZeroEdgeFlakeLane struct {
	Name             string
	Runner           preprci.GuestRunner
	Target           preprci.AdapterTarget
	CheckRequest     preprci.CheckRequest
	Flags            []string
	SerializedDaemon bool
}

type workflowZeroEdgeFlakeRetryRequest struct {
	Marker           string
	Workspace        string
	MergeBase        string
	Head             string
	FailedPackage    string
	FailureSummary   preprci.GoTestFailureSummary
	FailureExcerpt   []byte
	ZeroEdgePackages []string
	ZeroDiffPackages []string
	Lane             workflowZeroEdgeFlakeLane
}

type workflowZeroEdgeFlakeRecovery struct {
	Event                string `json:"event"`
	Lane                 string `json:"lane"`
	Package              string `json:"package"`
	RedactedExcerpt      string `json:"redacted_excerpt,omitempty"`
	StashID              string `json:"stash_id,omitempty"`
	ResidualRiskCitation string `json:"residual_risk_citation,omitempty"`
	Disposition          string `json:"disposition,omitempty"`
}

const workflowFlakeReviewNotes = "review_notes"

type workflowZeroEdgeFlakeRetryResult struct {
	Recovered bool
	Telemetry workflowZeroEdgeFlakeRecovery
}

type workflowBoundedCauseError struct {
	message string
	cause   error
}

func (e *workflowBoundedCauseError) Error() string {
	return e.message
}

func (e *workflowBoundedCauseError) Unwrap() error {
	return e.cause
}

func runWorkflowZeroEdgeFlakeRetry(
	ctx context.Context,
	request workflowZeroEdgeFlakeRetryRequest,
) (workflowZeroEdgeFlakeRetryResult, error) {
	request.FailedPackage = strings.TrimSpace(request.FailedPackage)
	if err := validateWorkflowZeroEdgeFlakeRetry(request); err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, err
	}
	retryRunner := &workflowCapturingGuestRunner{delegate: request.Lane.Runner}
	retrySummary, err := preprci.RunIsolatedPackageRetry(
		ctx,
		retryRunner,
		request.Lane.Target,
		request.Lane.CheckRequest,
		request.FailedPackage,
		request.Lane.Flags,
		request.Lane.SerializedDaemon,
	)
	if err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, errors.Join(
			workflowBoundedWrappedError("isolated zero-edge retry failed", err),
			workflowRetryFailureSummaryError(
				"retry failure diagnostics",
				retrySummary,
				retryRunner.Result().Stderr,
			),
		)
	}
	if retrySummary.HasDataRace || retrySummary.HasBuildOrTimeoutError || len(retrySummary.FailedPackages) != 0 {
		return workflowZeroEdgeFlakeRetryResult{}, workflowGoTestSummaryError(
			"isolated zero-edge retry remained unhealthy",
			retrySummary,
		)
	}
	telemetry, err := workflowBoundRecoveryTelemetry(workflowZeroEdgeFlakeRecovery{
		Event:           "ZERO_EDGE_FLAKE_RECOVERED",
		Lane:            request.Lane.Name,
		Package:         request.FailedPackage,
		RedactedExcerpt: workflowBoundedRecoveryExcerpt(request.FailureExcerpt),
		Disposition:     workflowFlakeReviewNotes,
	})
	if err != nil {
		return workflowZeroEdgeFlakeRetryResult{}, err
	}
	return workflowZeroEdgeFlakeRetryResult{
		Recovered: true,
		Telemetry: telemetry,
	}, nil
}

func validateWorkflowZeroEdgeFlakeRetry(request workflowZeroEdgeFlakeRetryRequest) error {
	if request.Lane.Runner == nil {
		return errors.New("zero-edge flake retry requires a runner")
	}
	if request.FailureSummary.HasDataRace {
		return errors.New("data-race failure is not retryable")
	}
	if request.FailureSummary.HasBuildOrTimeoutError {
		return errors.New("build or timeout failure is not retryable")
	}
	failed := workflowUniquePathsPreservingOrder(request.FailureSummary.FailedPackages)
	if len(failed) != 1 {
		return fmt.Errorf(
			"isolated zero-edge retry requires exactly one failed package, got %d",
			len(failed),
		)
	}
	request.FailedPackage = strings.TrimSpace(request.FailedPackage)
	if request.FailedPackage == "" || request.FailedPackage != failed[0] {
		return errors.New("structured failed package does not match the retry package")
	}
	if !workflowGoPackagePath.MatchString(request.FailedPackage) {
		return fmt.Errorf(
			"invalid Go package path %q",
			request.FailedPackage,
		)
	}
	if !workflowPackageInSet(request.Workspace, request.FailedPackage, request.ZeroEdgePackages) {
		return errors.New("failed package is not zero-edge")
	}
	if !workflowPackageInSet(request.Workspace, request.FailedPackage, request.ZeroDiffPackages) {
		return errors.New("failed package has a source diff")
	}
	return nil
}

type workflowDeferredFlakeCaptureRequest struct {
	ShipmentID     string
	FeatureID      string
	TaskIDs        []string
	PRNumber       string
	ReviewThreadID string
	Head           string
	MergeBase      string
	Recoveries     []workflowZeroEdgeFlakeRecovery
}

type workflowZeroEdgeFlakeSession struct {
	mu         sync.Mutex
	zeroDiff   []string
	recoveries []workflowZeroEdgeFlakeRecovery
}

type workflowZeroEdgeFlakeSessionKey struct{}

func workflowWithZeroEdgeFlakeSession(
	ctx context.Context,
	zeroDiff []string,
) (context.Context, *workflowZeroEdgeFlakeSession) {
	session := &workflowZeroEdgeFlakeSession{
		zeroDiff: append([]string(nil), zeroDiff...),
	}
	return context.WithValue(ctx, workflowZeroEdgeFlakeSessionKey{}, session), session
}

func workflowZeroEdgeFlakeSessionFromContext(ctx context.Context) *workflowZeroEdgeFlakeSession {
	session, _ := ctx.Value(workflowZeroEdgeFlakeSessionKey{}).(*workflowZeroEdgeFlakeSession)
	return session
}

func (s *workflowZeroEdgeFlakeSession) record(recovery workflowZeroEdgeFlakeRecovery) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recoveries = append(s.recoveries, recovery)
}

func (s *workflowZeroEdgeFlakeSession) values() ([]string, []workflowZeroEdgeFlakeRecovery) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.zeroDiff...), append([]workflowZeroEdgeFlakeRecovery(nil), s.recoveries...)
}

func workflowPackageInSet(workspace, pkg string, values []string) bool {
	modulePath := workflowGoModulePath(workspace)
	pkg = strings.TrimSpace(pkg)
	pkg = workflowCanonicalGoPackage(modulePath, pkg)
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == pkg || workflowCanonicalGoPackage(modulePath, value) == pkg {
			return true
		}
	}
	return false
}

func workflowBoundedWrappedError(context string, err error) error {
	detail := workflowBoundedRecoveryExcerpt([]byte(err.Error()))
	return &workflowBoundedCauseError{
		message: workflowBoundedRecoveryExcerpt([]byte(context + ": " + detail)),
		cause:   err,
	}
}

func workflowGoTestSummaryError(
	context string,
	summary preprci.GoTestFailureSummary,
) error {
	packages := strings.Join(summary.FailedPackages, ", ")
	tests := strings.Join(summary.FailedTests, ", ")
	if packages == "" {
		packages = "<none>"
	}
	if tests == "" {
		tests = "<none>"
	}
	outputPackages := make([]string, 0, len(summary.FailedPackageOutput))
	for pkg := range summary.FailedPackageOutput {
		outputPackages = append(outputPackages, pkg)
	}
	sort.Strings(outputPackages)
	var output strings.Builder
	for _, pkg := range outputPackages {
		if output.Len() > 0 {
			output.WriteByte('\n')
		}
		output.WriteString(pkg)
		output.WriteString(": ")
		output.WriteString(summary.FailedPackageOutput[pkg])
	}
	return errors.New(workflowBoundedRecoveryExcerpt([]byte(fmt.Sprintf(
		"%s; failed packages: %s; failed tests: %s; failed package output: %s",
		context,
		packages,
		tests,
		output.String(),
	))))
}

func workflowRetryFailureSummaryError(
	context string,
	summary preprci.GoTestFailureSummary,
	stderr []byte,
) error {
	const (
		maxFragmentBytes = 1536
		maxStderrBytes   = 768
	)
	packages := strings.Join(summary.FailedPackages, ", ")
	tests := strings.Join(summary.FailedTests, ", ")
	if packages == "" {
		packages = "<none>"
	}
	if tests == "" {
		tests = "<none>"
	}
	outputPackages := make([]string, 0, len(summary.FailedPackageOutput))
	for pkg := range summary.FailedPackageOutput {
		outputPackages = append(outputPackages, pkg)
	}
	sort.Strings(outputPackages)
	var output strings.Builder
	for _, pkg := range outputPackages {
		if output.Len() > 0 {
			output.WriteByte('\n')
		}
		output.WriteString(pkg)
		output.WriteString(": ")
		output.WriteString(summary.FailedPackageOutput[pkg])
	}
	metadata := strings.ToValidUTF8(preprci.RedactOutput([]byte(fmt.Sprintf(
		"%s; failed packages: %s; failed tests: %s; failed package output: %s",
		context,
		packages,
		tests,
		output.String(),
	))), "\uFFFD")
	var stderrExcerpt string
	if len(bytes.TrimSpace(stderr)) == 0 {
		stderrExcerpt = "<empty>"
	} else {
		stderrExcerpt = strings.TrimSpace(strings.ToValidUTF8(
			preprci.RedactOutput(stderr),
			"\uFFFD",
		))
		if stderrExcerpt == "" {
			stderrExcerpt = "<empty>"
		} else {
			stderrExcerpt = strings.ReplaceAll(stderrExcerpt, "\r", `\r`)
			stderrExcerpt = strings.ReplaceAll(stderrExcerpt, "\n", `\n`)
			stderrExcerpt = truncateWorkflowUTF8(stderrExcerpt, maxStderrBytes)
		}
	}
	suffix := "; retry stderr: " + stderrExcerpt
	metadata = truncateWorkflowUTF8(metadata, maxFragmentBytes-len(suffix))
	return errors.New(metadata + suffix)
}

func workflowBoundedRecoveryExcerpt(raw []byte) string {
	const maxBytes = 1536
	redacted := strings.ToValidUTF8(preprci.RedactOutput(raw), "\uFFFD")
	return truncateWorkflowUTF8(redacted, maxBytes)
}

func workflowBoundRecoveryTelemetry(
	recovery workflowZeroEdgeFlakeRecovery,
) (workflowZeroEdgeFlakeRecovery, error) {
	const maxBytes = 2 << 10
	recovery.RedactedExcerpt = strings.ToValidUTF8(
		preprci.RedactOutput([]byte(recovery.RedactedExcerpt)),
		"\uFFFD",
	)
	for {
		serialized, err := json.Marshal(recovery)
		if err != nil {
			return workflowZeroEdgeFlakeRecovery{}, fmt.Errorf("serialize zero-edge recovery telemetry: %w", err)
		}
		if len(serialized) <= maxBytes {
			return recovery, nil
		}
		overflow := len(serialized) - maxBytes
		if recovery.RedactedExcerpt == "" {
			return workflowZeroEdgeFlakeRecovery{}, fmt.Errorf(
				"zero-edge recovery telemetry exceeds %d bytes without an excerpt",
				maxBytes,
			)
		}
		next := len(recovery.RedactedExcerpt) - overflow - 1
		if next < 0 {
			next = 0
		}
		recovery.RedactedExcerpt = truncateWorkflowUTF8(recovery.RedactedExcerpt, next)
	}
}

func workflowDeferredFlakeCaptureText(request workflowDeferredFlakeCaptureRequest) string {
	var packages []string
	var excerpts []string
	for _, recovery := range request.Recoveries {
		location := fmt.Sprintf("%s:%s", recovery.Lane, recovery.Package)
		packages = append(packages, location)
		excerpts = append(excerpts, fmt.Sprintf(
			"%s=%s",
			location,
			truncateWorkflowUTF8(
				strings.ToValidUTF8(preprci.RedactOutput([]byte(recovery.RedactedExcerpt)), "\uFFFD"),
				512,
			),
		))
	}
	prNumber := strings.TrimSpace(request.PRNumber)
	if prNumber == "" {
		prNumber = "N/A"
	}
	reviewThreadID := strings.TrimSpace(request.ReviewThreadID)
	if reviewThreadID == "" {
		reviewThreadID = "N/A"
	}
	failureExcerpt := truncateWorkflowUTF8(strings.Join(excerpts, " | "), 1536)
	return fmt.Sprintf(
		"DEFERRED SCOPE EXPANSION. expansion statement: zero-edge package flakes required one isolated recovery during pre-PR verification (%s). P-021 C1 rationale: recurring flake remediation is outside the authorized zero-edge recovery behavior. source refs: shipment %s, feature %s, task %s, PR %s, review-thread %s, head %s, merge-base %s, packages %s. requires deliberation: true. kind: bug. provisional priority: high. bounded redacted failure excerpt: %s.",
		strings.Join(packages, ", "),
		request.ShipmentID,
		request.FeatureID,
		strings.Join(request.TaskIDs, ","),
		prNumber,
		reviewThreadID,
		request.Head,
		request.MergeBase,
		strings.Join(packages, ", "),
		failureExcerpt,
	)
}

type workflowDeferredFlakeCaptureEvidence struct {
	ExpansionStatement   string
	C1Rationale          string
	ShipmentID           string
	FeatureID            string
	TaskIDs              []string
	PRNumber             string
	ReviewThreadID       string
	Head                 string
	MergeBase            string
	Packages             []string
	RequiresDeliberation bool
	Kind                 string
	ProvisionalPriority  string
	FailureExcerpt       string
}

func parseWorkflowDeferredFlakeCaptureText(text string) (workflowDeferredFlakeCaptureEvidence, bool) {
	const (
		prefix          = "DEFERRED SCOPE EXPANSION. expansion statement: "
		rationaleMarker = ". P-021 C1 rationale: "
		sourceMarker    = ". source refs: "
		requiresMarker  = ". requires deliberation: "
		kindMarker      = ". kind: "
		priorityMarker  = ". provisional priority: "
		excerptMarker   = ". bounded redacted failure excerpt: "
	)
	rest, ok := strings.CutPrefix(text, prefix)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	expansion, rest, ok := strings.Cut(rest, rationaleMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	rationale, rest, ok := strings.Cut(rest, sourceMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	sourceRefs, rest, ok := strings.Cut(rest, requiresMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	requires, rest, ok := strings.Cut(rest, kindMarker)
	if !ok || requires != "true" {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	kind, rest, ok := strings.Cut(rest, priorityMarker)
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	priority, rest, ok := strings.Cut(rest, excerptMarker)
	if !ok || !strings.HasSuffix(rest, ".") {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	excerpt := strings.TrimSuffix(rest, ".")
	source, ok := strings.CutPrefix(sourceRefs, "shipment ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	shipment, source, ok := strings.Cut(source, ", feature ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	feature, source, ok := strings.Cut(source, ", task ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	tasks, source, ok := strings.Cut(source, ", PR ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	pr, source, ok := strings.Cut(source, ", review-thread ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	thread, source, ok := strings.Cut(source, ", head ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	head, source, ok := strings.Cut(source, ", merge-base ")
	if !ok {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	mergeBase, source, ok := strings.Cut(source, ", packages ")
	if !ok || strings.TrimSpace(source) == "" ||
		strings.TrimSpace(expansion) == "" ||
		strings.TrimSpace(rationale) == "" ||
		kind != "bug" || priority != "high" {
		return workflowDeferredFlakeCaptureEvidence{}, false
	}
	return workflowDeferredFlakeCaptureEvidence{
		ExpansionStatement:   expansion,
		C1Rationale:          rationale,
		ShipmentID:           shipment,
		FeatureID:            feature,
		TaskIDs:              strings.Split(tasks, ","),
		PRNumber:             pr,
		ReviewThreadID:       thread,
		Head:                 head,
		MergeBase:            mergeBase,
		Packages:             strings.Split(source, ", "),
		RequiresDeliberation: true,
		Kind:                 kind,
		ProvisionalPriority:  priority,
		FailureExcerpt:       excerpt,
	}, true
}

func runWorkflowTwoPhaseGoTestsRecovering(
	ctx context.Context,
	lane workflowZeroEdgeFlakeLane,
	zeroEdgePackages, changedPaths []string,
) (preprci.GoTestFailureSummary, bool, error) {
	zeroDiff := workflowZeroDiffPackages(
		lane.CheckRequest.DeltaWorkspace,
		zeroEdgePackages,
		changedPaths,
	)
	if session := workflowZeroEdgeFlakeSessionFromContext(ctx); session != nil {
		zeroDiff, _ = session.values()
	}
	recovering := &workflowZeroEdgeRecoveringGuestRunner{
		delegate:         lane.Runner,
		lane:             lane,
		zeroEdgePackages: append([]string(nil), zeroEdgePackages...),
		zeroDiffPackages: append([]string(nil), zeroDiff...),
		ctx:              ctx,
	}
	summary, err := preprci.RunTwoPhaseGoTests(
		ctx, recovering, lane.Target, lane.CheckRequest, lane.Flags,
	)
	if err != nil {
		return summary, recovering.recovered, err
	}
	return summary, recovering.recovered, nil
}

type workflowZeroEdgeRecoveringGuestRunner struct {
	delegate         preprci.GuestRunner
	lane             workflowZeroEdgeFlakeLane
	zeroEdgePackages []string
	zeroDiffPackages []string
	ctx              context.Context
	recovered        bool
}

func (r *workflowZeroEdgeRecoveringGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (procexec.ExecResult, error) {
	result, execErr := r.delegate.Exec(ctx, spec)
	phase2 := workflowGoTestRunSelectorBeforeArgs(spec.Argv)
	if execErr != nil || result.ExitCode == 0 || phase2 {
		return result, execErr
	}
	summary, err := preprci.ParseGoTestJSON(result.Stdout)
	if err != nil {
		return result, nil
	}
	failedPackage := ""
	if len(summary.FailedPackages) == 1 {
		failedPackage = summary.FailedPackages[0]
	}
	retryLane := r.lane
	request := workflowZeroEdgeFlakeRetryRequest{
		Workspace:        r.lane.CheckRequest.WorkspaceRoot,
		MergeBase:        r.lane.CheckRequest.MergeBase,
		FailedPackage:    failedPackage,
		FailureSummary:   summary,
		FailureExcerpt:   workflowStructuredFailureExcerpt(summary),
		ZeroEdgePackages: r.zeroEdgePackages,
		ZeroDiffPackages: r.zeroDiffPackages,
		Lane:             retryLane,
	}
	if err := validateWorkflowZeroEdgeFlakeRetry(request); err != nil {
		return result, execErr
	}
	if workflowEffectiveGoTestFailFastEnabled(spec.Argv, spec.Env) {
		return result, execErr
	}
	retry, retryErr := runWorkflowZeroEdgeFlakeRetry(r.ctx, request)
	if retryErr != nil {
		originalResult := append(append([]byte(nil), result.Stdout...), result.Stderr...)
		return result, errors.Join(
			retryErr,
			workflowGoTestSummaryError("original phase-1 failure diagnostics", summary),
			errors.New(workflowBoundedRecoveryExcerpt(originalResult)),
		)
	}
	workflowZeroEdgeFlakeSessionFromContext(r.ctx).record(retry.Telemetry)
	r.recovered = true
	return procexec.ExecResult{}, nil
}

func workflowGoTestRunSelectorBeforeArgs(argv []string) bool {
	for _, arg := range argv {
		switch {
		case arg == "-args":
			return false
		case arg == "-run", strings.HasPrefix(arg, "-run="):
			return true
		}
	}
	return false
}

func workflowZeroDiffPackages(workspace string, zeroEdge, changedPaths []string) []string {
	modulePath := workflowGoModulePath(workspace)
	out := make([]string, 0, len(zeroEdge))
	for _, pkg := range zeroEdge {
		dir := pkg
		moduleRoot := pkg == "."
		switch {
		case pkg == ".":
			dir = ""
		case modulePath != "" && pkg == modulePath:
			dir = ""
			moduleRoot = true
		case modulePath != "":
			dir = strings.TrimPrefix(pkg, modulePath+"/")
			dir = strings.TrimPrefix(dir, "./")
		default:
			dir = strings.TrimPrefix(dir, "./")
		}
		prefix := strings.TrimSuffix(filepath.ToSlash(dir), "/") + "/"
		changed := false
		for _, changedPath := range changedPaths {
			normalized := filepath.ToSlash(changedPath)
			if moduleRoot {
				changed = !strings.Contains(normalized, "/")
			} else if normalized == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(normalized, prefix) {
				changed = true
			}
			if changed {
				break
			}
		}
		if !changed {
			out = append(out, workflowCanonicalGoPackage(modulePath, pkg))
		}
	}
	return out
}

func workflowGoModulePath(workspace string) string {
	raw, err := os.ReadFile(filepath.Join(workspace, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

func workflowCanonicalGoPackage(modulePath, pkg string) string {
	pkg = strings.TrimSpace(pkg)
	if pkg == "." && modulePath != "" {
		return modulePath
	}
	if modulePath != "" && strings.HasPrefix(pkg, "./") {
		relative := strings.TrimPrefix(pkg, "./")
		if relative != "" {
			return strings.TrimSuffix(modulePath, "/") + "/" + relative
		}
	}
	return pkg
}

func runWorkflowPrePRSelectiveAndDaemonWiring(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
) (workflowPrePRSelectiveWiringResult, error) {
	result, err := resolveWorkflowPrePRSelectivePartition(ctx, opts)
	if err != nil {
		return result, err
	}
	if workflowZeroEdgeFlakeSessionFromContext(ctx) == nil {
		zeroDiff := workflowZeroDiffPackages(opts.Workspace, result.Partition.ZeroEdgeTests, opts.ChangedPaths)
		ctx, _ = workflowWithZeroEdgeFlakeSession(ctx, zeroDiff)
	}
	if _, err := runWorkflowPrePRHostPartition(ctx, opts, result.Partition); err != nil {
		return result, err
	}
	if opts.GuestRunner == nil {
		return result, errors.New("pre-PR selective wiring requires a guest runner")
	}
	guestPartition := result.Partition
	guestPartition.GOOS = "linux"
	guestPartition.GOARCH = "amd64"
	_, _, err = runWorkflowTwoPhaseGoTestsRecovering(
		ctx,
		workflowZeroEdgeFlakeLane{
			Name:         workflowLinuxLaneName(opts.GuestRunner),
			Runner:       opts.GuestRunner,
			Target:       opts.Target,
			CheckRequest: guestPartition,
			Flags:        opts.GuestFlags,
		},
		result.Partition.ZeroEdgeTests,
		opts.ChangedPaths,
	)
	if err != nil {
		return result, err
	}
	return result, nil
}

func resolveWorkflowPrePRSelectivePartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
) (workflowPrePRSelectiveWiringResult, error) {
	changedPaths := workflowUniquePathsPreservingOrder(opts.ChangedPaths)
	impact, err := newWorkflowPrePRImpactProvider().ResolveImpact(
		ctx, opts.Workspace, opts.MergeBase, opts.Head, changedPaths,
	)
	if err != nil {
		return workflowPrePRSelectiveWiringResult{}, fmt.Errorf("resolve impact: %w", err)
	}
	graph, err := testgraph.Build(opts.Workspace, "workflow-pre-pr", opts.MergeBase)
	if err != nil {
		return workflowPrePRSelectiveWiringResult{
			Impact: impact,
		}, fmt.Errorf("build test graph for impact partition: %w", err)
	}
	impactPaths := append(append([]string(nil), changedPaths...), impact.AffectedFiles...)
	selection := testgraph.SelectImpacted(graph, impactPaths, false, "")
	impacted := append([]string(nil), selection.SelectedTests...)
	zeroEdge := append([]string(nil), selection.SkippedTests...)
	allTests := UniqueStrings(append(
		append([]string(nil), selection.SelectedTests...),
		selection.SkippedTests...,
	))
	if !selection.FullSuiteFallback && workflowHasHarnessNonGoTrigger(changedPaths) {
		allSet := workflowStringSet(allTests)
		for _, target := range []string{
			"./internal/verifyworkspace",
			"./internal/startupscript",
		} {
			if allSet[target] {
				impacted = append(impacted, target)
			}
		}
		impacted = UniqueStrings(impacted)
		impactedSet := workflowStringSet(impacted)
		zeroEdge = zeroEdge[:0]
		for _, target := range allTests {
			if !impactedSet[target] {
				zeroEdge = append(zeroEdge, target)
			}
		}
	}
	partition := opts.Request
	partition.ImpactedTests = UniqueStrings(impacted)
	partition.ZeroEdgeTests = UniqueStrings(zeroEdge)
	partition.FullSuiteFallback = selection.FullSuiteFallback
	if selection.FullSuiteFallback {
		partition.ImpactedTests = []string{"./..."}
		partition.ZeroEdgeTests = nil
	}
	return workflowPrePRSelectiveWiringResult{
		Partition: partition,
		Impact:    impact,
	}, nil
}

func runWorkflowPrePRHostPartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
	partition preprci.CheckRequest,
) (procexec.ExecResult, error) {
	if opts.HostRunner == nil {
		return procexec.ExecResult{}, errors.New("pre-PR selective wiring requires a host runner")
	}
	if workflowIsGoTestRunner(opts.RunnerArgv) {
		environment, goExperiment, known := resolveWorkflowHostGoEnvironment(
			ctx, opts.Workspace, opts.HostRunner,
		)
		delegate := opts.HostRunner
		if known {
			partition.GOOS = environment.GOOS
			partition.GOARCH = environment.GOARCH
			partition.GOVERSION = environment.GOVERSION
			partition.GOFLAGS = environment.GOFLAGS
			partition.CGOEnabled = environment.CGOEnabled
			partition.GoReleaseTags = environment.ReleaseTags
			partition.GoToolTags = environment.ToolTags
			partition.GoEnvironmentResolved = true
			delegate = workflowGoEnvironmentRunner{
				delegate: opts.HostRunner,
				overrides: map[string]string{
					"GOOS":         environment.GOOS,
					"GOARCH":       environment.GOARCH,
					"GOFLAGS":      environment.GOFLAGS,
					"CGO_ENABLED":  environment.CGOEnabled,
					"GOEXPERIMENT": goExperiment,
				},
			}
		} else {
			partition.UnfilteredGoSuite = true
			partition.ZeroEdgeTests = nil
		}
		runner := &workflowCapturingGuestRunner{delegate: delegate}
		var err error
		recovered := false
		if known {
			_, recovered, err = runWorkflowTwoPhaseGoTestsRecovering(
				ctx,
				workflowZeroEdgeFlakeLane{
					Name:         "host",
					Runner:       runner,
					Target:       opts.Target,
					CheckRequest: partition,
					Flags:        opts.HostFlags,
				},
				partition.ZeroEdgeTests,
				nil,
			)
		} else {
			_, err = preprci.RunTwoPhaseGoTests(
				ctx, runner, opts.Target, partition, opts.HostFlags,
			)
		}
		result := runner.Result()
		if recovered {
			result.ExitCode = 0
		}
		if err != nil && result.ExitCode == 0 {
			result.ExitCode = 1
		}
		if err != nil || result.ExitCode != 0 {
			return result, err
		}
		targets, err := preprci.DiscoverAdapterTargets(
			opts.Workspace, []preprci.Adapter{preprci.GolangAdapter{}},
		)
		if err != nil {
			return result, fmt.Errorf("discover host adapter targets: %w", err)
		}
		for _, target := range targets {
			if target.AdapterID != "golang" || target.ModuleRootRel == "." {
				continue
			}
			nestedRequest := partition
			nestedRequest.FullSuiteFallback = true
			nestedRequest.ImpactedTests = []string{"./..."}
			nestedRequest.ZeroEdgeTests = nil
			nestedRequest.SelectedTests = nil
			nestedRunner := &workflowCapturingGuestRunner{delegate: delegate}
			_, nestedErr := preprci.RunTwoPhaseGoTests(
				ctx, nestedRunner, target, nestedRequest, opts.HostFlags,
			)
			nestedResult := nestedRunner.Result()
			result.Stdout = append(result.Stdout, nestedResult.Stdout...)
			result.Stderr = append(result.Stderr, nestedResult.Stderr...)
			if nestedResult.ExitCode != 0 {
				result.ExitCode = nestedResult.ExitCode
			}
			if nestedErr != nil {
				if result.ExitCode == 0 {
					result.ExitCode = 1
				}
				return result, nestedErr
			}
			if result.ExitCode != 0 {
				return result, nil
			}
		}
		return result, nil
	}
	return opts.HostRunner.Exec(ctx, preprci.GuestExecSpec{
		Allowlist:      workflowRunnerNames,
		Argv:           append([]string(nil), opts.RunnerArgv...),
		Dir:            opts.Workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 16 << 20,
		WorkspaceRoot:  opts.Workspace,
	})
}

type workflowHostGoEnvironmentProbe struct {
	GOOS         string `json:"GOOS"`
	GOARCH       string `json:"GOARCH"`
	GOVERSION    string `json:"GOVERSION"`
	GOFLAGS      string `json:"GOFLAGS"`
	CGOEnabled   string `json:"CGO_ENABLED"`
	GOEXPERIMENT string `json:"GOEXPERIMENT"`
	GO386        string `json:"GO386"`
	GOAMD64      string `json:"GOAMD64"`
	GOARM        string `json:"GOARM"`
	GOARM64      string `json:"GOARM64"`
	GOMIPS       string `json:"GOMIPS"`
	GOMIPS64     string `json:"GOMIPS64"`
	GOPPC64      string `json:"GOPPC64"`
	GORISCV64    string `json:"GORISCV64"`
	GOWASM       string `json:"GOWASM"`
}

func resolveWorkflowHostGoEnvironment(
	ctx context.Context,
	workspace string,
	runner preprci.GuestRunner,
) (preprci.GoGuestEnvironment, string, bool) {
	result, err := runner.Exec(ctx, preprci.GuestExecSpec{
		Allowlist: []string{"go"},
		Argv: []string{
			"go", "env", "-json", "GOOS", "GOARCH", "GOVERSION", "GOFLAGS",
			"CGO_ENABLED", "GOEXPERIMENT", "GO386", "GOAMD64", "GOARM", "GOARM64",
			"GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
		},
		Dir:            ".",
		Env:            preprci.ChildEnvironment(workspace),
		MaxOutputBytes: 1 << 20,
		WorkspaceRoot:  workspace,
	})
	if err != nil || result.ExitCode != 0 {
		return preprci.GoGuestEnvironment{}, "", false
	}
	var probe workflowHostGoEnvironmentProbe
	if err := json.Unmarshal(result.Stdout, &probe); err != nil {
		return preprci.GoGuestEnvironment{}, "", false
	}
	releaseTags, err := workflowGoReleaseTags(probe.GOVERSION)
	if err != nil || probe.GOOS == "" || probe.GOARCH == "" ||
		(probe.CGOEnabled != "0" && probe.CGOEnabled != "1") {
		return preprci.GoGuestEnvironment{}, "", false
	}
	toolTags, complete := workflowGoToolTags(probe)
	if !complete {
		return preprci.GoGuestEnvironment{}, "", false
	}
	return preprci.GoGuestEnvironment{
		GOOS: probe.GOOS, GOARCH: probe.GOARCH, GOVERSION: probe.GOVERSION,
		GOFLAGS: probe.GOFLAGS, CGOEnabled: probe.CGOEnabled,
		ReleaseTags: releaseTags, ToolTags: toolTags,
		ToolTagsComplete: true,
	}, probe.GOEXPERIMENT, true
}

func workflowGoReleaseTags(goVersion string) ([]string, error) {
	value := strings.TrimPrefix(goVersion, "devel ")
	if !strings.HasPrefix(value, "go1.") {
		return nil, fmt.Errorf("unexpected GOVERSION %q", goVersion)
	}
	value = strings.TrimPrefix(value, "go1.")
	minorEnd := 0
	for minorEnd < len(value) && value[minorEnd] >= '0' && value[minorEnd] <= '9' {
		minorEnd++
	}
	minor, err := strconv.Atoi(value[:minorEnd])
	if err != nil || minorEnd == 0 {
		return nil, fmt.Errorf("unexpected GOVERSION %q", goVersion)
	}
	tags := make([]string, minor)
	for i := 1; i <= minor; i++ {
		tags[i-1] = "go1." + strconv.Itoa(i)
	}
	return tags, nil
}

func workflowGoToolTags(probe workflowHostGoEnvironmentProbe) ([]string, bool) {
	tags := make([]string, 0)
	for _, experiment := range strings.Split(probe.GOEXPERIMENT, ",") {
		experiment = strings.TrimSpace(experiment)
		if experiment != "" && experiment != "none" {
			tags = append(tags, "goexperiment."+experiment)
		}
	}
	switch probe.GOARCH {
	case "386":
		if probe.GO386 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GO386)
	case "amd64":
		level, err := strconv.Atoi(strings.TrimPrefix(probe.GOAMD64, "v"))
		if err != nil || level < 1 || level > 4 {
			return nil, false
		}
		for i := 1; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.v%d", probe.GOARCH, i))
		}
	case "arm":
		arm, _, _ := strings.Cut(probe.GOARM, ",")
		level, err := strconv.Atoi(arm)
		if err != nil || level < 5 || level > 7 {
			return nil, false
		}
		for i := 5; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.%d", probe.GOARCH, i))
		}
	case "arm64":
		majorText, minorText, ok := strings.Cut(
			strings.TrimPrefix(probe.GOARM64, "v"), ".",
		)
		major, majorErr := strconv.Atoi(majorText)
		minor, minorErr := strconv.Atoi(minorText)
		if !ok || majorErr != nil || minorErr != nil {
			return nil, false
		}
		appendLevel := func(levelMajor, levelMinor int) {
			for i := 0; i <= levelMinor; i++ {
				tags = append(tags, fmt.Sprintf("%s.v%d.%d", probe.GOARCH, levelMajor, i))
			}
		}
		appendLevel(major, minor)
		if major == 9 {
			appendLevel(8, min(minor+5, 9))
		}
	case "mips", "mipsle":
		if probe.GOMIPS == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS)
	case "mips64", "mips64le":
		if probe.GOMIPS64 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS64)
	case "ppc64", "ppc64le":
		level, err := strconv.Atoi(strings.TrimPrefix(probe.GOPPC64, "power"))
		if err != nil || level < 8 || level > 10 {
			return nil, false
		}
		for i := 8; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.power%d", probe.GOARCH, i))
		}
	case "riscv64":
		level, err := strconv.Atoi(strings.TrimSuffix(
			strings.TrimPrefix(probe.GORISCV64, "rva"), "u64",
		))
		if err != nil || level < 20 {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+".rva20u64")
		if level >= 22 {
			tags = append(tags, probe.GOARCH+".rva22u64")
		}
		if level >= 23 {
			tags = append(tags, probe.GOARCH+".rva23u64")
		}
	case "wasm":
		for _, feature := range strings.Split(probe.GOWASM, ",") {
			feature = strings.TrimSpace(feature)
			switch feature {
			case "satconv", "signext":
				tags = append(tags, probe.GOARCH+"."+feature)
			case "":
			default:
				return nil, false
			}
		}
	case "loong64", "s390x":
	default:
		return nil, false
	}
	return tags, true
}

type workflowGoEnvironmentRunner struct {
	delegate  preprci.GuestRunner
	overrides map[string]string
}

func (r workflowGoEnvironmentRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (procexec.ExecResult, error) {
	environment := append([]string(nil), spec.Env...)
	for name, value := range r.overrides {
		environment = workflowReplaceEnvironmentValue(environment, name, value)
	}
	spec.Env = environment
	return r.delegate.Exec(ctx, spec)
}

func workflowReplaceEnvironmentValue(environment []string, name, value string) []string {
	assignment := name + "=" + value
	for i, existing := range environment {
		existingName, _, _ := strings.Cut(existing, "=")
		if strings.EqualFold(existingName, name) {
			environment[i] = assignment
			return environment
		}
	}
	return append(environment, assignment)
}

func runWorkflowPrePRVerifiedHostPartition(
	ctx context.Context,
	opts workflowPrePRSelectiveWiringOptions,
	partition preprci.CheckRequest,
	skippedRubber bool,
	operatorReason string,
) (procexec.ExecResult, error) {
	result, err := runWorkflowPrePRHostPartition(ctx, opts, partition)
	if err != nil || result.ExitCode != 0 {
		return result, err
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		ctx, opts.Workspace, skippedRubber, operatorReason,
	); err != nil {
		return result, fmt.Errorf("post-lane clean-tree recheck: %w", err)
	}
	return result, nil
}

type workflowNativeGuestRunner struct{}

func (workflowNativeGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (procexec.ExecResult, error) {
	tmpRel := filepath.Join(".gsd", "runtime", "tmp")
	tmpDir, err := safefs.ResolveContainedPath(spec.WorkspaceRoot, tmpRel)
	if err != nil {
		return procexec.ExecResult{}, fmt.Errorf("contain Go test temp directory: %w", err)
	}
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return procexec.ExecResult{}, fmt.Errorf("prepare Go test temp directory: %w", err)
	}
	tmpDir, err = safefs.ResolveContainedPath(spec.WorkspaceRoot, tmpRel)
	if err != nil {
		return procexec.ExecResult{}, fmt.Errorf("revalidate Go test temp directory: %w", err)
	}
	for i, assignment := range spec.Env {
		name, _, _ := strings.Cut(assignment, "=")
		switch name {
		case "TEMP", "TMP", "TMPDIR", "GOTMPDIR":
			spec.Env[i] = name + "=" + tmpDir
		}
	}
	return procexec.ExecFixedArgv(ctx, spec)
}

func workflowStructuredFailureExcerpt(summary preprci.GoTestFailureSummary) []byte {
	var excerpt strings.Builder
	if len(summary.FailedPackages) > 0 {
		fmt.Fprintf(&excerpt, "failed packages: %s\n", strings.Join(summary.FailedPackages, ", "))
	}
	if len(summary.FailedTests) > 0 {
		fmt.Fprintf(&excerpt, "failed tests: %s\n", strings.Join(summary.FailedTests, ", "))
	}
	for _, pkg := range summary.FailedPackages {
		if output := strings.TrimSpace(summary.FailedPackageOutput[pkg]); output != "" {
			fmt.Fprintf(
				&excerpt,
				"%s:\n%s\n",
				pkg,
				workflowUTF8Tail(output, 768),
			)
		}
	}
	return []byte(excerpt.String())
}

func workflowUTF8Tail(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	start := len(value) - limit
	for start < len(value) && !utf8.RuneStart(value[start]) {
		start++
	}
	return strings.ToValidUTF8(value[start:], "\uFFFD")
}

func workflowGoTestFailFastEnabled(argv []string) bool {
	enabled, _ := workflowApplyGoTestFailFastFlags(false, argv)
	return enabled
}

func workflowEffectiveGoTestFailFastEnabled(argv, env []string) bool {
	enabled := false
	for _, assignment := range env {
		name, value, ok := strings.Cut(assignment, "=")
		if ok && name == "GOFLAGS" {
			enabled, _ = workflowApplyGoTestFailFastFlags(enabled, strings.Fields(value))
		}
	}
	enabled, _ = workflowApplyGoTestFailFastFlags(enabled, argv)
	return enabled
}

func workflowApplyGoTestFailFastFlags(enabled bool, argv []string) (bool, bool) {
	seen := false
	for _, arg := range argv {
		switch {
		case arg == "-args":
			return enabled, seen
		case arg == "-failfast", arg == "--failfast", arg == "-test.failfast":
			enabled = true
			seen = true
		case strings.HasPrefix(arg, "-failfast="),
			strings.HasPrefix(arg, "-test.failfast="):
			_, valueText, _ := strings.Cut(arg, "=")
			value, err := strconv.ParseBool(valueText)
			if err == nil {
				enabled = value
				seen = true
			}
		case strings.HasPrefix(arg, "--failfast="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "--failfast="))
			if err == nil {
				enabled = value
				seen = true
			}
		}
	}
	return enabled, seen
}

type workflowCapturingGuestRunner struct {
	delegate    preprci.GuestRunner
	results     []procexec.ExecResult
	resultsSpec []preprci.GuestExecSpec
}

func (r *workflowCapturingGuestRunner) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (procexec.ExecResult, error) {
	result, err := r.delegate.Exec(ctx, spec)
	r.results = append(r.results, result)
	r.resultsSpec = append(r.resultsSpec, spec)
	return result, err
}

func (r *workflowCapturingGuestRunner) Result() procexec.ExecResult {
	var result procexec.ExecResult
	for _, current := range r.results {
		result.Stdout = append(result.Stdout, current.Stdout...)
		result.Stderr = append(result.Stderr, current.Stderr...)
		if current.ExitCode != 0 {
			result.ExitCode = current.ExitCode
		}
	}
	return result
}

func workflowIsGoTestRunner(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "go" && argv[1] == "test"
}

func workflowApplyWindowsGoTestHostParallelism(
	goos string,
	runnerArgv, hostFlags []string,
	goflagsEnv string,
) ([]string, bool) {
	flags := append([]string(nil), hostFlags...)
	if goos != "windows" || !workflowIsGoTestRunner(runnerArgv) ||
		workflowDeclaresGoTestParallelism(runnerArgv[2:]) ||
		workflowDeclaresGoTestParallelism(flags) ||
		workflowDeclaresGoTestParallelism(strings.Fields(goflagsEnv)) {
		return flags, false
	}
	return append([]string{"-p", "4"}, flags...), true
}

func workflowDeclaresGoTestParallelism(args []string) bool {
	for _, arg := range args {
		if arg == "-args" {
			return false
		}
		if arg == "-p" || strings.HasPrefix(arg, "-p=") {
			return true
		}
	}
	return false
}

func workflowGoRunnerFlags(argv []string) []string {
	if !workflowIsGoTestRunner(argv) {
		return nil
	}
	flags := make([]string, 0, len(argv)-3)
	for _, arg := range argv[2:] {
		if arg == "./..." {
			continue
		}
		flags = append(flags, arg)
	}
	return flags
}

func workflowHasHarnessNonGoTrigger(paths []string) bool {
	for _, raw := range paths {
		name := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
		switch {
		case strings.HasPrefix(name, "templates/"),
			strings.HasPrefix(name, ".github/"),
			strings.HasPrefix(name, "schemas/"),
			strings.HasPrefix(name, ".gsd/"),
			name == ".mcp.json",
			strings.HasPrefix(path.Base(name), "start."):
			return true
		}
	}
	return false
}

func workflowStringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func workflowUniquePathsPreservingOrder(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// workflowLinuxUnavailableIsFatal keeps the runner's own error. An explicit WSL
// selection must report why it could not run.
func workflowLinuxUnavailableIsFatal(cfg preprci.PrePRConfig) bool {
	return cfg.RequireLinuxRuntime || cfg.WSLDistro != ""
}

// workflowLinuxLaneName attributes lane evidence to the backend that ran it.
func workflowLinuxLaneName(guest preprci.GuestRunner) string {
	if name, _, _ := strings.Cut(preprci.LinuxGuestBackend(guest), ":"); name != "" {
		return name
	}
	return "linux"
}

func validateWorkflowRequiredLinuxStatus(enabled bool, status string) error {
	if enabled && status == preprci.IsolatedLinuxUnavailable {
		return errors.New("enabled isolated Linux runtime returned ISOLATED_LINUX_UNAVAILABLE")
	}
	return nil
}

func resolveWorkflowLinuxMode(opts workflowOptions, cfg preprci.PrePRConfig) (bool, bool, error) {
	requireRuntime := opts.requireLinux || cfg.RequireLinuxRuntime
	enabled := cfg.LinuxCI
	if opts.linuxCI || opts.linuxCIFull {
		enabled = true
	} else if opts.noLinuxCI {
		enabled = false
	}
	if requireRuntime && opts.noLinuxCI {
		return false, false, errors.New("runtime is required by CLI or workflow.pre_pr, so --no-linux-ci is contradictory")
	}
	return enabled || requireRuntime, requireRuntime, nil
}

func resolveWorkflowPrePRFullMode(opts workflowOptions, cfg preprci.PrePRConfig) bool {
	return opts.linuxCIFull || cfg.Full
}

func buildWorkflowPrePRCheckRequest(
	opts workflowOptions,
	cfg preprci.PrePRConfig,
	mergeBase string,
) preprci.CheckRequest {
	return preprci.CheckRequest{
		WorkspaceRoot:  opts.workspace,
		DeltaWorkspace: opts.workspace,
		MergeBase:      mergeBase,
		Full:           resolveWorkflowPrePRFullMode(opts, cfg),
	}
}

func runWorkflowLinuxCIWithSelectedGuest(
	ctx context.Context,
	workspace, head, baseRef string,
	full bool,
	cfg preprci.PrePRConfig,
	guest preprci.GuestRunner,
	partitions ...preprci.CheckRequest,
) (string, error) {
	if guest == nil {
		return preprci.IsolatedLinuxUnavailable, errors.New("selected Linux guest is nil")
	}
	full = full || cfg.Full
	cfg.Full = full
	snapshot, err := preprci.CreateContainedSnapshot(ctx, workspace, head, cfg)
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	defer func() { _ = preprci.RemoveContainedSnapshot(workspace, snapshot) }()
	if err := runWorkflowLinuxHostCI(ctx, workspace, snapshot, baseRef, full, cfg); err != nil {
		return preprci.IsolatedLinuxExecutedFail, err
	}
	return runWorkflowLinuxCIPreparedGuestWithConfig(
		ctx, workspace, snapshot, baseRef, full, cfg, guest, partitions...,
	)
}

func runWorkflowLinuxCIInGuest(ctx context.Context, workspace, head string, full, requireRuntime bool, guest preprci.GuestRunner) (string, error) {
	cfg := preprci.PrePRConfig{RequireLinuxRuntime: requireRuntime, Full: full}
	snapshot, err := preprci.CreateContainedSnapshot(ctx, workspace, head, cfg)
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	defer func() { _ = preprci.RemoveContainedSnapshot(workspace, snapshot) }()
	if err := runWorkflowLinuxHostCI(ctx, workspace, snapshot, "HEAD", full, cfg); err != nil {
		return preprci.IsolatedLinuxExecutedFail, err
	}
	return runWorkflowLinuxCIPreparedGuestWithConfig(ctx, workspace, snapshot, "HEAD", full, cfg, guest)
}

func runWorkflowLinuxHostCI(ctx context.Context, workspace, snapshot, baseRef string, full bool, cfg preprci.PrePRConfig) error {
	generic, err := preprci.RunGenericCIGates(ctx, workspace, baseRef)
	if err != nil {
		return err
	}
	if !generic.Pass {
		return fmt.Errorf("generic CI gates failed: %s", strings.Join(generic.Errors, "; "))
	}
	targets, err := preprci.DiscoverAdapterTargets(snapshot, []preprci.Adapter{preprci.GolangAdapter{}})
	if err != nil {
		return err
	}
	for _, target := range targets {
		if target.AdapterID != "golang" || !preprci.AdapterEnabled(cfg, "golang") {
			continue
		}
		adapter := preprci.GolangAdapter{}
		req := preprci.CheckRequest{WorkspaceRoot: snapshot, DeltaWorkspace: workspace, MergeBase: baseRef, Full: full}
		host, err := adapter.RunHostChecks(ctx, target, req)
		if err != nil {
			return err
		}
		if !host.HostPass {
			return errors.New("go host CI checks failed")
		}
	}
	return nil
}

func runWorkflowLinuxCIPreparedGuestWithConfig(
	ctx context.Context,
	workspace, snapshot, baseRef string,
	full bool,
	cfg preprci.PrePRConfig,
	guest preprci.GuestRunner,
	partitions ...preprci.CheckRequest,
) (string, error) {
	targets, err := preprci.DiscoverAdapterTargets(snapshot, []preprci.Adapter{preprci.GolangAdapter{}})
	if err != nil {
		return preprci.IsolatedLinuxUnavailable, err
	}
	ran := false
	for _, target := range targets {
		if target.AdapterID != "golang" || !preprci.AdapterEnabled(cfg, "golang") {
			continue
		}
		ran = true
		if len(partitions) == 0 {
			argv := []string{"go", "test", "-race", "-count=1", "./..."}
			result, execErr := guest.Exec(ctx, preprci.GuestExecSpec{
				Allowlist:     []string{"go"},
				Argv:          argv,
				Dir:           target.ModuleRootRel,
				Env:           preprci.ChildEnvironment(snapshot),
				WorkspaceRoot: snapshot,
			})
			if execErr != nil {
				status := preprci.IsolatedLinuxUnavailable
				if !workflowLinuxUnavailableIsFatal(cfg) {
					return status, nil
				}
				return status, execErr
			}
			if result.ExitCode != 0 {
				return preprci.IsolatedLinuxExecutedFail, fmt.Errorf("isolated Linux Go tests exited %d", result.ExitCode)
			}
			continue
		}
		req := partitions[0]
		req.WorkspaceRoot = snapshot
		req.DeltaWorkspace = workspace
		req.MergeBase = baseRef
		req.Full = full
		environment, known, err := preprci.ResolveLinuxGuestGoEnvironment(
			ctx, snapshot, guest,
		)
		if err != nil {
			return preprci.IsolatedLinuxUnavailable, fmt.Errorf(
				"resolve selected Linux guest Go environment: %w", err,
			)
		}
		if known {
			req.GOOS = environment.GOOS
			req.GOARCH = environment.GOARCH
			req.GOVERSION = environment.GOVERSION
			req.GOFLAGS = environment.GOFLAGS
			req.CGOEnabled = environment.CGOEnabled
			req.GoReleaseTags = environment.ReleaseTags
			req.GoToolTags = environment.ToolTags
			req.GoEnvironmentResolved = true
		} else {
			req.UnfilteredGoSuite = true
		}
		if target.ModuleRootRel != "." {
			req.FullSuiteFallback = true
			req.ImpactedTests = []string{"./..."}
			req.ZeroEdgeTests = nil
			req.SelectedTests = nil
		}
		failureSummary, _, err := runWorkflowTwoPhaseGoTestsRecovering(
			ctx,
			workflowZeroEdgeFlakeLane{
				Name:         workflowLinuxLaneName(guest),
				Runner:       guest,
				Target:       target,
				CheckRequest: req,
				Flags:        []string{"-race"},
			},
			req.ZeroEdgeTests,
			nil,
		)
		if err != nil {
			status := preprci.IsolatedLinuxExecutedFail
			if len(failureSummary.FailedPackages) == 0 &&
				!failureSummary.HasDataRace &&
				!failureSummary.HasBuildOrTimeoutError &&
				!strings.Contains(err.Error(), ": exit ") {
				status = preprci.IsolatedLinuxUnavailable
			}
			if status == preprci.IsolatedLinuxUnavailable && !workflowLinuxUnavailableIsFatal(cfg) {
				return status, nil
			}
			return status, err
		}
	}
	if !ran {
		if cfg.RequireLinuxRuntime {
			return preprci.IsolatedLinuxUnavailable, errors.New("no isolated Linux adapter target found")
		}
		return preprci.IsolatedLinuxUnavailable, nil
	}
	return preprci.IsolatedLinuxExecutedPass, nil
}
