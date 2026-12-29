package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/procexec"
	reviewdomain "github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

func TestWorkflowSharedFileReceiptLineage(t *testing.T) {
	stubWorkflowPrePRVerifyWorkspace(t)
	t.Run("HistoricalTupleAndSameShipmentSibling", func(t *testing.T) {
		f := newWorkflowReceiptLineageFixture(t)
		request := f.lineageRequest("248.001-T", f.firstHead, f.siblingHead)
		request.SkillCEvidenceHead = request.Receipt.HeadSHA
		request.SkillCEvidencePaths = append([]string(nil), request.ReceiptOwnedPaths...)
		if err := verifyWorkflowSharedFileReceiptLineage(context.Background(), request); err != nil {
			t.Fatalf("verified sibling lineage was rejected: %v", err)
		}
	})
	t.Run("CloseBundleReceiptThenPrePR", func(t *testing.T) {
		f := newWorkflowReceiptLineageFixture(t)
		installWorkflowBacklogitConfig(t, f.workspace)
		writeWorkflowHarnessFile(t, f.workspace, "internal/shared/owned.go", "package shared\n\nconst Closure = true\n")
		mustWorkflowGit(t, f.workspace, "add", "internal/shared/owned.go")
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "closure: attest committed delta")
		anchor := mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		writeWorkflowHarnessFile(
			t, f.workspace, "docs/closure/248-S-248-F.md",
			"# Closure\n\nValidated closure documentation.\n",
		)
		mustWorkflowGit(t, f.workspace, "add", "docs/closure/248-S-248-F.md")
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "docs: carry forward closure evidence")
		lease, err := session.Acquire(context.Background(), f.workspace, session.AcquireOptions{
			ShipmentID: f.shipment, SessionID: "close-bundle-receipt", Role: session.RoleShip,
			PID: os.Getpid(), PRMode: "combined", AnchorSHA: anchor, BaseSHA: f.siblingHead,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := session.RecordTaskAdmission(context.Background(), f.workspace, f.shipment, lease.SessionID, f.taskIDs, nil, false); err != nil {
			t.Fatal(err)
		}
		originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
		originalRun := runCloseBundleFunc
		originalMark := markWorkflowInBranchClosedFunc
		shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
			return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)}, nil
		}
		markWorkflowInBranchClosedFunc = func(
			ctx context.Context,
			workspace string,
			opts session.MarkInBranchClosedOptions,
		) (*session.Lease, error) {
			review, err := reviewdomain.ReadReviewCycleReceipt(ctx, workspace, opts.ShipmentID)
			if err != nil {
				t.Fatalf("MarkInBranchClosed ran before the durable review receipt: %v", err)
			}
			if !slices.Contains(review.FixCommits, anchor) {
				t.Fatalf("MarkInBranchClosed ran before receipt %s was durable: %#v", anchor, review.FixCommits)
			}
			return session.MarkInBranchClosed(ctx, workspace, opts)
		}
		runCloseBundleFunc = func(ctx context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
			for range 2 {
				if err := opts.SessionTransitionFunc(ctx); err != nil {
					return shipmentclose.CloseBundleResult{ExitCode: 5, Message: err.Error()}
				}
			}
			return shipmentclose.CloseBundleResult{ExitCode: 0, Message: "closed"}
		}
		t.Cleanup(func() {
			shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
			runCloseBundleFunc = originalRun
			markWorkflowInBranchClosedFunc = originalMark
		})
		var stdout, stderr strings.Builder
		rc := Run([]string{
			"shipment", "close-bundle", "--workspace", f.workspace,
			"--shipment", f.shipment, "--feature", "248-F",
			"--session-id", lease.SessionID,
			"--anchor-sha", anchor, "--in-branch", "--json",
		}, &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("close-bundle failed: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
		}
		closureHead := mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		review, err := reviewdomain.ReadReviewCycleReceipt(context.Background(), f.workspace, f.shipment)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(review.FixCommits, anchor) {
			t.Fatalf("immutable code anchor %s was not atomically recorded: %#v", anchor, review.FixCommits)
		}
		if count := slices.Index(review.FixCommits, anchor); count < 0 ||
			len(review.FixCommits) != 1 {
			t.Fatalf("repeated transition was not receipt-idempotent: %#v", review.FixCommits)
		}
		if slices.Contains(review.FixCommits, closureHead) {
			t.Fatalf("documentation carry-forward HEAD %s replaced the immutable code anchor", closureHead)
		}
		stdout.Reset()
		stderr.Reset()
		rc = Run([]string{
			"workflow", "pre-pr", "--workspace", f.workspace,
			"--shipment", f.shipment, "--json",
		}, &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("pre-pr rejected closure receipt lineage: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
		}
	})
	t.Run("UnattestedAndUnrelatedEditsFailClosed", func(t *testing.T) {
		f := newWorkflowReceiptLineageFixture(t)
		writeWorkflowHarnessFile(t, f.workspace, "internal/shared/owned.go", "package shared\n\nconst Unattested = true\n")
		mustWorkflowGit(t, f.workspace, "add", "internal/shared/owned.go")
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "fix: prose-only is not authority")
		head := mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		request := f.lineageRequest("248.001-T", f.firstHead, head)
		if err := verifyWorkflowSharedFileReceiptLineage(context.Background(), request); err == nil ||
			!strings.Contains(err.Error(), "neither a verified") {
			t.Fatalf("unattested shared-file edit was accepted: %v", err)
		}
		var stdout, stderr strings.Builder
		rc := Run([]string{
			"workflow", "pre-pr", "--workspace", f.workspace,
			"--shipment", f.shipment, "--json",
		}, &stdout, &stderr)
		if rc == 0 || !strings.Contains(stderr.String(), "receipt lineage") {
			t.Fatalf("pre-pr accepted unattested edit: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
		}
	})
	t.Run("UnrelatedOnlyCommitCannotBeAttested", func(t *testing.T) {
		f := newWorkflowReceiptLineageFixture(t)
		writeWorkflowHarnessFile(t, f.workspace, "unrelated.txt", "not owned\n")
		mustWorkflowGit(t, f.workspace, "add", "unrelated.txt")
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "fix: unrelated only")
		head := mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		changed, err := workflowSingleCommitChangedPaths(
			context.Background(), f.workspace, head,
		)
		if err != nil {
			t.Fatal(err)
		}
		err = writeWorkflowReviewReceipt(
			context.Background(),
			workflowReviewReceiptWriterRequest{
				Workspace: f.workspace, ShipmentID: f.shipment,
				FixCommitSHA: head, ChangedPaths: changed,
				ClosureSource: "in_branch_close_bundle",
			},
		)
		if err == nil || !strings.Contains(err.Error(), "outside the shipment File Budget") {
			t.Fatalf("unrelated-only commit was attested: %v", err)
		}
		receipt, err := reviewdomain.ReadReviewCycleReceipt(context.Background(), f.workspace, f.shipment)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(receipt.FixCommits, head) {
			t.Fatalf("unrelated-only commit was persisted in review receipt: %#v", receipt.FixCommits)
		}
	})
	t.Run("AttestedOutOfBudgetEditFailsClosed", func(t *testing.T) {
		f := newWorkflowReceiptLineageFixture(t)
		writeWorkflowHarnessFile(t, f.workspace, "internal/shared/owned.go", "package shared\n\nconst Mixed = true\n")
		writeWorkflowHarnessFile(t, f.workspace, "unrelated.txt", "not owned\n")
		mustWorkflowGit(t, f.workspace, "add", "internal/shared/owned.go", "unrelated.txt")
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "fix: mixed scope")
		head := mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		receipt, err := reviewdomain.ReadReviewCycleReceipt(context.Background(), f.workspace, f.shipment)
		if err != nil {
			t.Fatal(err)
		}
		receipt.FixCommits = append(receipt.FixCommits, head)
		if _, err := reviewdomain.WriteReviewCycleReceipt(context.Background(), f.workspace, f.shipment, receipt); err != nil {
			t.Fatal(err)
		}
		request := f.lineageRequest("248.001-T", f.firstHead, head)
		if err := verifyWorkflowSharedFileReceiptLineage(context.Background(), request); err == nil ||
			!strings.Contains(err.Error(), "outside the shipment File Budget") {
			t.Fatalf("attested out-of-budget edit was accepted: %v", err)
		}
	})
}

func TestWorkflowPrePRReusePrerequisitesUsesLazyBatchedGitLookup(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "docs/one.md", "# One\n\nClean.\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	original := workflowExecFixedArgv
	calls := make([]string, 0)
	workflowExecFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, strings.Join(spec.Argv, " "))
		return original(ctx, spec)
	}
	t.Cleanup(func() { workflowExecFixedArgv = original })

	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatal(err)
	}
	for _, call := range calls {
		if strings.Contains(call, " ls-tree ") {
			t.Fatalf("clean tree performed lazy HEAD lookup: %s", call)
		}
	}

	for i := range 12 {
		writeWorkflowHarnessFile(
			t, workspace, fmt.Sprintf("docs/dirty-%02d.md", i), "# Dirty\n\nPure prose.\n",
		)
		writeWorkflowHarnessFile(
			t, workspace, fmt.Sprintf("docs/tracked-%02d.md", i), "# Tracked\n\nPure prose.\n",
		)
	}
	mustWorkflowGit(t, workspace, "add", "docs/tracked-*.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "tracked prose")
	for i := range 12 {
		rel := fmt.Sprintf("docs/tracked-%02d.md", i)
		writeWorkflowHarnessFile(t, workspace, rel, "# Tracked\n\nChanged pure prose.\n")
		if i%2 == 0 {
			if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(rel))); err != nil {
				t.Fatal(err)
			}
		}
	}
	mustWorkflowGit(t, workspace, "add", "-A", "docs/tracked-*.md")
	calls = nil
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatal(err)
	}
	countCommand := func(needle string) int {
		count := 0
		for _, call := range calls {
			if strings.Contains(call, needle) {
				count++
			}
		}
		return count
	}
	for _, tc := range []struct {
		needle string
		want   int
	}{
		{needle: " ls-files -s -z ", want: 1},
		{needle: " ls-tree -z HEAD ", want: 1},
		{needle: " cat-file --batch", want: 1},
	} {
		if got := countCommand(tc.needle); got != tc.want {
			t.Fatalf("%q calls = %d, want %d; calls=%q", tc.needle, got, tc.want, calls)
		}
	}
}

func TestWorkflowHistoricalReceiptBatchRejectsMixedOwnedAndOutsideCommit(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	const (
		taskID    = "248.001-T"
		ownedPath = "internal/shared/owned.go"
		outside   = "unrelated.txt"
	)
	files := map[string]string{
		"go.mod":                             "module example.invalid/batch-mixed\n\ngo 1.24.0\n",
		ownedPath:                            "package shared\n",
		".backlogit/queue/" + taskID + ".md": workflowReceiptLineageTaskWithPaths(taskID, []string{ownedPath}),
		".backlogit/queue/248-S.md": `---
id: 248-S
artifact_type: shipment
status: active
custom_fields:
  items:
    - 248.001-T
---
`,
	}
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "receipt fixture")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	writeWorkflowLineageReceiptsForPaths(
		t, workspace, taskID, receiptHead, []string{ownedPath},
	)

	writeWorkflowHarnessFile(t, workspace, ownedPath, "package shared\n\nconst Owned = true\n")
	writeWorkflowHarnessFile(t, workspace, outside, "outside shipment union\n")
	mustWorkflowGit(t, workspace, "add", ownedPath, outside)
	mustWorkflowGit(t, workspace, "commit", "-qm", "fix: mixed owned and outside")
	fixHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	review := reviewdomain.ReviewCycleReceipt{
		SchemaVersion: reviewdomain.ReviewCycleReceiptSchemaVersion,
		ShipmentID:    "248-S", SubjectID: "248-F", BaseOID: receiptHead,
		Cycle1HeadOID: receiptHead, DistinctModelRoutes: reviewdomain.MinAdversarialDistinctModels,
		FixCommits: []string{fixHead},
	}
	if _, err := reviewdomain.WriteReviewCycleReceipt(
		context.Background(), workspace, review.ShipmentID, review,
	); err != nil {
		t.Fatal(err)
	}

	batch, err := newWorkflowHistoricalVerificationBatch(
		context.Background(), workspace, "248-S", fixHead, []string{taskID}, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	changed := batch.changed[fixHead]
	if !slices.Equal(changed, []string{ownedPath, outside}) {
		t.Fatalf("complete changed paths = %v, want %v", changed, []string{ownedPath, outside})
	}
	request := workflowSharedFileReceiptLineageRequest{
		Workspace: workspace, ShipmentID: "248-S", TaskID: taskID,
		CandidateHeadSHA: fixHead, Receipt: batch.taskReceipts[taskID],
		ActiveShipmentTasks: []string{taskID}, Batch: batch,
	}
	err = verifyWorkflowReceiptPathLineage(
		context.Background(), request, []string{ownedPath},
	)
	if err == nil || !strings.Contains(err.Error(), "outside the shipment File Budget") {
		t.Fatalf("mixed attested commit was accepted: %v", err)
	}
}

func TestWorkflowHistoricalReceiptBatchRejectsInvalidReceiptJSON(t *testing.T) {
	f := newWorkflowReceiptLineageFixture(t)
	const taskID = "248.001-T"
	invalidCases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "DuplicateKey",
			content: `{"schema_version":"1.0.0","schema_version":"1.0.1"}`,
			want:    "duplicate object key",
		},
		{
			name:    "OverDepth",
			content: `{"padding":` + strings.Repeat("[", 33) + `0` + strings.Repeat("]", 33) + `}`,
			want:    "too_deep",
		},
		{
			name:    "Oversize",
			content: `{"padding":"` + strings.Repeat("x", workflowReceiptMaxBytes) + `"}`,
			want:    "exceeds maximum allowed size",
		},
		{
			name:    "TrailingData",
			content: `{"schema_version":"1.0.0"} {}`,
			want:    "trailing data",
		},
		{
			name:    "Malformed",
			content: `{"schema_version":}`,
			want:    "receipt JSON quarantined (malformed)",
		},
	}
	for _, receiptKind := range []string{"Task", "RubberDuck", "Review"} {
		for _, tc := range invalidCases {
			t.Run(receiptKind+"/"+tc.name, func(t *testing.T) {
				writeWorkflowLineageReceipts(
					t, f.workspace, taskID, f.firstHead,
				)
				receiptRel := filepath.Join(
					".gsd", "runtime", "receipts", "tasks", taskID+".json",
				)
				switch receiptKind {
				case "Task":
					// The default task receipt path is already initialized above.
				case "RubberDuck":
					receiptRel = filepath.Join(
						".gsd", "runtime", "receipts", "rubber-duck", taskID+".json",
					)
				case "Review":
					receiptRel = filepath.Join(
						".gsd", "runtime", "receipts", "review", f.shipment+".json",
					)
				}
				writeWorkflowHarnessFile(t, f.workspace, receiptRel, tc.content)

				_, err := newWorkflowHistoricalVerificationBatch(
					context.Background(),
					f.workspace,
					f.shipment,
					f.firstHead,
					[]string{taskID},
					false,
				)
				if err == nil {
					t.Fatal("invalid historical receipt JSON was accepted")
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("batch error = %v, want %q", err, tc.want)
				}
			})
		}
	}
}

func TestWorkflowHistoricalReceiptBatchRejectsInvalidReviewSemantics(t *testing.T) {
	f := newWorkflowReceiptLineageFixture(t)
	receipt, err := reviewdomain.ReadReviewCycleReceipt(context.Background(), f.workspace, f.shipment)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(*reviewdomain.ReviewCycleReceipt)
		want   string
	}{
		{
			name: "schema",
			mutate: func(receipt *reviewdomain.ReviewCycleReceipt) {
				receipt.SchemaVersion = "9.9.9"
			},
			want: "schema_version",
		},
		{
			name: "shipment identity",
			mutate: func(receipt *reviewdomain.ReviewCycleReceipt) {
				receipt.ShipmentID = "999-S"
			},
			want: "shipment_id",
		},
		{
			name: "model routes",
			mutate: func(receipt *reviewdomain.ReviewCycleReceipt) {
				receipt.DistinctModelRoutes = reviewdomain.MinAdversarialDistinctModels - 1
			},
			want: "distinct model routes",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			invalid := receipt
			tc.mutate(&invalid)
			raw, err := json.Marshal(invalid)
			if err != nil {
				t.Fatal(err)
			}
			writeWorkflowHarnessFile(
				t,
				f.workspace,
				filepath.Join(".gsd", "runtime", "receipts", "review", f.shipment+".json"),
				string(raw),
			)
			_, err = newWorkflowHistoricalVerificationBatch(
				context.Background(), f.workspace, f.shipment, f.firstHead, []string{"248.001-T"}, false,
			)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid review receipt accepted: err=%v want %q", err, tc.want)
			}
		})
	}
}

func TestWorkflowHistoricalBatchSkipRubberStillCachesSiblingReceipts(t *testing.T) {
	f := newWorkflowReceiptLineageFixture(t)
	batch, err := newWorkflowHistoricalVerificationBatch(
		context.Background(), f.workspace, f.shipment, f.siblingHead, f.taskIDs, true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.duckReceipts) != len(f.taskIDs) {
		t.Fatalf("cached rubber-duck receipts = %d, want %d", len(batch.duckReceipts), len(f.taskIDs))
	}
	request := f.lineageRequest("248.001-T", f.firstHead, f.siblingHead)
	request.Batch = batch
	request.Receipt = batch.taskReceipts["248.001-T"]
	request.ReceiptOwnedPaths = batch.owned[workflowHistoricalKey(f.firstHead, "248.001-T")]
	request.ReceiptOwnedDigest = request.Receipt.OwnedPathsDigest
	if err := verifyWorkflowSharedFileReceiptLineage(context.Background(), request); err != nil {
		t.Fatalf("skip-rubber batch could not use sibling duck receipt: %v", err)
	}
}

func TestWorkflowPrePRReusePrerequisitesBoundsDirtyExistingProse(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "docs/large.md", "# Large\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	writeWorkflowHarnessFile(
		t, workspace, "docs/large.md",
		"# Large\n\n"+strings.Repeat("x", workflowReadLimit),
	)

	err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversize dirty prose read was not bounded: %v", err)
	}
}

func TestWorkflowHistoricalReceiptBatchDeduplicatesSameCommit(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	taskIDs := make([]string, 0, 8)
	files := map[string]string{
		"go.mod":                   "module example.invalid/batch\n\ngo 1.24.0\n",
		"internal/shared/owned.go": "package batch\n",
	}
	for i := range 8 {
		taskID := fmt.Sprintf("248.%03d-T", i+1)
		taskIDs = append(taskIDs, taskID)
		files[".backlogit/queue/"+taskID+".md"] = workflowReceiptLineageTask(taskID)
	}
	var manifestItems strings.Builder
	for _, taskID := range taskIDs {
		fmt.Fprintf(&manifestItems, "    - %s\n", taskID)
	}
	files[".backlogit/queue/248-S.md"] = `---
id: 248-S
artifact_type: shipment
status: active
custom_fields:
  items:
` + manifestItems.String() + "---\n"
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "same commit fixture")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	digest, err := ComputeOwnedPathsDigest(workspace, head, []string{"internal/shared/owned.go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, taskID := range taskIDs {
		writeWorkflowLineageReceipts(t, workspace, taskID, head)
	}

	original := workflowExecFixedArgv
	gitCalls := 0
	workflowExecFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		if len(spec.Argv) > 0 && spec.Argv[0] == "git" {
			gitCalls++
		}
		return original(ctx, spec)
	}
	t.Cleanup(func() { workflowExecFixedArgv = original })

	batch, err := newWorkflowHistoricalVerificationBatch(
		context.Background(), workspace, "248-S", head, taskIDs, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, taskID := range taskIDs {
		key := workflowHistoricalKey(head, taskID)
		if batch.digests[key] != digest {
			t.Fatalf("%s digest = %q, want byte-identical %q", taskID, batch.digests[key], digest)
		}
	}
	preparedCalls := gitCalls
	for _, taskID := range taskIDs {
		receipt := batch.taskReceipts[taskID]
		owned := batch.owned[workflowHistoricalKey(head, taskID)]
		err := verifyWorkflowSharedFileReceiptLineage(
			context.Background(),
			workflowSharedFileReceiptLineageRequest{
				Workspace: workspace, ShipmentID: "248-S", TaskID: taskID,
				CandidateHeadSHA: head, Receipt: receipt, ReceiptOwnedPaths: owned,
				ReceiptOwnedDigest:  receipt.OwnedPathsDigest,
				ActiveShipmentTasks: taskIDs, Batch: batch,
			},
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	if gitCalls != preparedCalls {
		t.Fatalf("receipt validators spawned %d extra Git calls after preparation", gitCalls-preparedCalls)
	}
	if preparedCalls > 8 {
		t.Fatalf("same-commit historical batch spawned %d Git calls, want <= 8", preparedCalls)
	}
}

func TestWorkflowPrePRReusePrerequisitesAcceptsTrackedEmptyProse(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "docs/empty.md", "# Was non-empty\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	writeWorkflowHarnessFile(t, workspace, "docs/empty.md", "")
	mustWorkflowGit(t, workspace, "add", "docs/empty.md")

	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("tracked zero-byte prose was rejected: %v", err)
	}
}

func TestWorkflowHistoricalReceiptBatchBatchesDistinctOwnedPaths(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")

	const taskCount = 8
	taskIDs := make([]string, 0, taskCount)
	ownedByTask := make(map[string][]string, taskCount)
	files := map[string]string{
		"go.mod": "module example.invalid/batch-distinct\n\ngo 1.24.0\n",
	}
	for i := range taskCount {
		taskID := fmt.Sprintf("248.%03d-T", i+1)
		ownedPath := fmt.Sprintf("internal/owned/task%02d.go", i+1)
		taskIDs = append(taskIDs, taskID)
		ownedByTask[taskID] = []string{ownedPath}
		files[ownedPath] = fmt.Sprintf("package owned\n\nconst Task%02d = false\n", i+1)
		files[".backlogit/queue/"+taskID+".md"] = workflowReceiptLineageTaskWithPaths(taskID, ownedByTask[taskID])
	}
	var manifestItems strings.Builder
	for _, taskID := range taskIDs {
		fmt.Fprintf(&manifestItems, "    - %s\n", taskID)
	}
	files[".backlogit/queue/248-S.md"] = `---
id: 248-S
artifact_type: shipment
status: active
custom_fields:
  items:
` + manifestItems.String() + "---\n"
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "distinct same-commit fixture")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	for _, taskID := range taskIDs {
		writeWorkflowLineageReceiptsForPaths(
			t, workspace, taskID, receiptHead, ownedByTask[taskID],
		)
	}

	fixCommits := make(map[string]string, taskCount)
	for i, taskID := range taskIDs {
		ownedPath := ownedByTask[taskID][0]
		writeWorkflowHarnessFile(
			t, workspace, ownedPath,
			fmt.Sprintf("package owned\n\nconst Task%02d = true\n", i+1),
		)
		mustWorkflowGit(t, workspace, "add", ownedPath)
		mustWorkflowGit(t, workspace, "commit", "-qm", "fix: distinct task "+taskID)
		fixCommits[ownedPath] = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	}
	candidateHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	review := reviewdomain.ReviewCycleReceipt{
		SchemaVersion: reviewdomain.ReviewCycleReceiptSchemaVersion,
		ShipmentID:    "248-S", SubjectID: "248-F", BaseOID: receiptHead,
		Cycle1HeadOID:       receiptHead,
		DistinctModelRoutes: reviewdomain.MinAdversarialDistinctModels,
		FixCommits:          make([]string, 0, len(fixCommits)),
	}
	for _, taskID := range taskIDs {
		review.FixCommits = append(review.FixCommits, fixCommits[ownedByTask[taskID][0]])
	}
	if _, err := reviewdomain.WriteReviewCycleReceipt(
		context.Background(), workspace, review.ShipmentID, review,
	); err != nil {
		t.Fatal(err)
	}

	original := workflowExecFixedArgv
	gitCalls := 0
	revListCalls := 0
	lineageLogCalls := 0
	workflowExecFixedArgv = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		if len(spec.Argv) > 0 && spec.Argv[0] == "git" {
			gitCalls++
		}
		if slices.Contains(spec.Argv, "rev-list") {
			revListCalls++
		}
		if slices.Contains(spec.Argv, "log") &&
			slices.Contains(spec.Argv, "--format=%x00GSDLINEAGE%x00%H%x00%P%x00") {
			lineageLogCalls++
		}
		return original(ctx, spec)
	}
	t.Cleanup(func() { workflowExecFixedArgv = original })

	batch, err := newWorkflowHistoricalVerificationBatch(
		context.Background(), workspace, "248-S", candidateHead, taskIDs, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if revListCalls != 0 {
		t.Fatalf("Phase C used %d per-path rev-list calls", revListCalls)
	}
	if lineageLogCalls != 1 {
		t.Fatalf("Phase C used %d batched lineage log calls, want 1", lineageLogCalls)
	}
	for _, taskID := range taskIDs {
		ownedPath := ownedByTask[taskID][0]
		key := workflowHistoricalKey(receiptHead, candidateHead, ownedPath)
		commits, ok := batch.lineages[key]
		if !ok {
			t.Fatalf("lineage cache missing %s", ownedPath)
		}
		if !slices.Equal(commits, []string{fixCommits[ownedPath]}) {
			t.Fatalf("lineage %s = %v, want %s", ownedPath, commits, fixCommits[ownedPath])
		}
		if parents := batch.parents[fixCommits[ownedPath]]; len(parents) != 2 {
			t.Fatalf("parent metadata for %s = %v", ownedPath, parents)
		}
		if changed := batch.changed[fixCommits[ownedPath]]; !slices.Equal(changed, []string{ownedPath}) {
			t.Fatalf("changed paths for %s = %v", ownedPath, changed)
		}
	}

	preparedCalls := gitCalls
	for _, taskID := range taskIDs {
		ownedPath := ownedByTask[taskID][0]
		request := workflowSharedFileReceiptLineageRequest{
			Workspace: workspace, ShipmentID: "248-S", TaskID: taskID,
			CandidateHeadSHA: candidateHead, Receipt: batch.taskReceipts[taskID],
			ActiveShipmentTasks: taskIDs, Batch: batch,
		}
		if err := verifyWorkflowReceiptPathLineage(
			context.Background(), request, []string{ownedPath},
		); err != nil {
			t.Fatal(err)
		}
	}
	if gitCalls != preparedCalls {
		t.Fatalf("batched consumers spawned %d fallback Git calls", gitCalls-preparedCalls)
	}
}

func TestWorkflowGitBlobBatchFailsClosedAndHonorsCancellation(t *testing.T) {
	const oid = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	original := workflowExecFixedArgv
	t.Cleanup(func() { workflowExecFixedArgv = original })

	t.Run("NonBlob", func(t *testing.T) {
		catCalls := 0
		workflowExecFixedArgv = func(
			_ context.Context, spec procexec.ExecSpec,
		) (procexec.ExecResult, error) {
			if slices.Contains(spec.Argv, "cat-file") {
				catCalls++
			}
			return procexec.ExecResult{
				Stdout: []byte("120000 blob " + oid + "\tlink\x00"),
			}, nil
		}
		tree, err := workflowReadGitPathsAtRevision(
			context.Background(), t.TempDir(), "HEAD", []string{"link"}, true,
		)
		if err != nil {
			t.Fatal(err)
		}
		if len(tree.Blobs) != 0 || catCalls != 0 {
			t.Fatalf("non-blob fetched as blob: blobs=%d cat=%d", len(tree.Blobs), catCalls)
		}
		workflowExecFixedArgv = func(
			context.Context, procexec.ExecSpec,
		) (procexec.ExecResult, error) {
			return procexec.ExecResult{
				Stdout: []byte("120000 blob " + oid + "\tlink\x00"),
			}, nil
		}
		if _, _, err := workflowGitBlobAt(
			context.Background(), t.TempDir(), "HEAD", "link",
		); err == nil {
			t.Fatal("non-regular blob lookup was accepted")
		}
	})

	t.Run("MalformedOID", func(t *testing.T) {
		workflowExecFixedArgv = func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
			return procexec.ExecResult{Stdout: []byte("100644 blob nope\tfile\x00")}, nil
		}
		if _, err := workflowReadGitPathsAtRevision(
			context.Background(), t.TempDir(), "HEAD", []string{"file"}, false,
		); err == nil {
			t.Fatal("malformed ls-tree OID was accepted")
		}
	})

	for _, tc := range []struct {
		name   string
		stdout string
	}{
		{name: "MalformedHeader", stdout: "malformed\n"},
		{name: "Oversize", stdout: oid + " blob " + strconv.Itoa(workflowReadLimit+1) + "\n"},
		{name: "MalformedSeparator", stdout: oid + " blob 1\nx!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflowExecFixedArgv = func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
				return procexec.ExecResult{Stdout: []byte(tc.stdout)}, nil
			}
			if _, err := workflowReadGitBlobsByOID(
				context.Background(), t.TempDir(), []string{oid},
			); err == nil {
				t.Fatalf("%s batch output was accepted", tc.name)
			}
		})
	}

	t.Run("EmptyBlob", func(t *testing.T) {
		workflowExecFixedArgv = func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
			return procexec.ExecResult{Stdout: []byte(oid + " blob 0\n\n")}, nil
		}
		blobs, err := workflowReadGitBlobsByOID(
			context.Background(), t.TempDir(), []string{oid},
		)
		if err != nil {
			t.Fatal(err)
		}
		blob, ok := blobs[oid]
		if !ok || blob == nil || len(blob) != 0 {
			t.Fatalf("zero-byte blob = %#v, present=%v; want non-nil empty slice", blob, ok)
		}
	})

	t.Run("AggregateRetainedLimit", func(t *testing.T) {
		workflowExecFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
			var stdout bytes.Buffer
			input, err := io.ReadAll(spec.Stdin)
			if err != nil {
				t.Fatal(err)
			}
			for _, rawOID := range bytes.Fields(input) {
				blob := bytes.Repeat([]byte{'x'}, 32<<10)
				fmt.Fprintf(&stdout, "%s blob %d\n", rawOID, len(blob))
				stdout.Write(blob)
				stdout.WriteByte('\n')
			}
			return procexec.ExecResult{Stdout: stdout.Bytes()}, nil
		}
		oids := make([]string, 0, 513)
		for i := range 513 {
			oids = append(oids, fmt.Sprintf("%040x", i+1))
		}
		_, err := workflowReadGitBlobsByOID(context.Background(), t.TempDir(), oids)
		if err == nil || !strings.Contains(err.Error(), "aggregate") {
			t.Fatalf("aggregate blob retention limit was not enforced: %v", err)
		}
	})

	t.Run("Cancellation", func(t *testing.T) {
		workflowExecFixedArgv = original
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := workflowReadGitBlobsByOID(ctx, t.TempDir(), []string{oid})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled batch error = %v, want context.Canceled", err)
		}
	})
}

type workflowReceiptLineageFixture struct {
	workspace   string
	shipment    string
	taskIDs     []string
	firstHead   string
	siblingHead string
}

func newWorkflowReceiptLineageFixture(t *testing.T) workflowReceiptLineageFixture {
	t.Helper()
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	files := map[string]string{
		"go.mod":                     "module example.invalid/receipt-lineage\n\ngo 1.24.0\n",
		"internal/shared/owned.go":   "package shared\n\nconst Initial = true\n",
		".gsd/backlog-registry.yaml": "tool_name: backlogit\ncli:\n  binary: .bin/test-backlogit.exe\n",
		".bin/test-backlogit.exe":    "test engine",
		".backlogit/queue/248-S.md": `---
id: 248-S
artifact_type: shipment
status: active
custom_fields:
  items:
    - 248.001-T
    - 248.002-T
---
`,
		".backlogit/queue/248.001-T.md": workflowReceiptLineageTask("248.001-T"),
		".backlogit/queue/248.002-T.md": workflowReceiptLineageTask("248.002-T"),
	}
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "lineage fixture")
	base := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	mustWorkflowGit(t, workspace, "branch", "main", base)
	review := reviewdomain.ReviewCycleReceipt{
		SchemaVersion: reviewdomain.ReviewCycleReceiptSchemaVersion,
		ShipmentID:    "248-S", SubjectID: "248-F", BaseOID: base, Cycle1HeadOID: base,
		DistinctModelRoutes: reviewdomain.MinAdversarialDistinctModels,
	}
	if _, err := reviewdomain.WriteReviewCycleReceipt(context.Background(), workspace, review.ShipmentID, review); err != nil {
		t.Fatal(err)
	}

	writeWorkflowHarnessFile(t, workspace, "internal/shared/owned.go", "package shared\n\nconst First = true\n")
	mustWorkflowGit(t, workspace, "add", "internal/shared/owned.go")
	mustWorkflowGit(t, workspace, "commit", "-qm", "feat: first task")
	first := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	writeWorkflowLineageReceipts(t, workspace, "248.001-T", first)

	writeWorkflowHarnessFile(t, workspace, "internal/shared/owned.go", "package shared\n\nconst First, Sibling = true, true\n")
	mustWorkflowGit(t, workspace, "add", "internal/shared/owned.go")
	mustWorkflowGit(t, workspace, "commit", "-qm", "feat: sibling task")
	sibling := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	writeWorkflowLineageReceipts(t, workspace, "248.002-T", sibling)
	return workflowReceiptLineageFixture{
		workspace: workspace, shipment: "248-S",
		taskIDs:   []string{"248.001-T", "248.002-T"},
		firstHead: first, siblingHead: sibling,
	}
}

func workflowReceiptLineageTask(taskID string) string {
	return workflowReceiptLineageTaskWithPaths(taskID, []string{"internal/shared/owned.go"})
}

func workflowReceiptLineageTaskWithPaths(taskID string, owned []string) string {
	var paths strings.Builder
	for _, rel := range owned {
		fmt.Fprintf(&paths, "- %s\n", rel)
	}
	return `---
id: ` + taskID + `
artifact_type: task
status: active
---

## File Budget

` + paths.String()
}

func writeWorkflowLineageReceipts(t *testing.T, workspace, taskID, head string) {
	t.Helper()
	writeWorkflowLineageReceiptsForPaths(
		t, workspace, taskID, head, []string{"internal/shared/owned.go"},
	)
}

func writeWorkflowLineageReceiptsForPaths(
	t *testing.T, workspace, taskID, head string, owned []string,
) {
	t.Helper()
	digest, err := ComputeOwnedPathsDigest(workspace, head, owned)
	if err != nil {
		t.Fatal(err)
	}
	task := workflowTaskReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "248-S", TaskID: taskID,
		HeadSHA: head, OwnedPathsDigest: digest, Passed: true, Executed: true,
	}
	duck := workflowRubberDuckReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "248-S", TaskID: taskID,
		HeadSHA: head, OwnedPathsDigest: digest, Verdict: "PASS",
	}
	if err := writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json"), task); err != nil {
		t.Fatal(err)
	}
	if err := writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", taskID+".json"), duck); err != nil {
		t.Fatal(err)
	}
}

func (f workflowReceiptLineageFixture) lineageRequest(
	taskID, receiptHead, candidateHead string,
) workflowSharedFileReceiptLineageRequest {
	receiptPath := filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json")
	var receipt workflowTaskReceipt
	if err := readWorkflowJSON(f.workspace, receiptPath, &receipt); err != nil {
		panic(err)
	}
	owned, err := TaskOwnedPaths(f.workspace, taskID, receiptHead)
	if err != nil {
		panic(err)
	}
	return workflowSharedFileReceiptLineageRequest{
		Workspace: f.workspace, ShipmentID: f.shipment, TaskID: taskID,
		CandidateHeadSHA: candidateHead, Receipt: receipt,
		ReceiptOwnedPaths: owned, ReceiptOwnedDigest: receipt.OwnedPathsDigest,
		ActiveShipmentTasks: append([]string(nil), f.taskIDs...),
	}
}

func TestWorkflowFormatEqualsAndLinuxFlags(t *testing.T) {
	opts, flags, err := parseWorkflowArgs([]string{"--format=toon", "--linux-ci"}, map[string]bool{"--linux-ci": true})
	if err != nil {
		t.Fatal(err)
	}
	if opts.format != "toon" || !flags["--linux-ci"] {
		t.Fatalf("opts=%#v flags=%#v", opts, flags)
	}
}

func TestWorkflowPrePRTimeoutParsing(t *testing.T) {
	t.Run("Default", func(t *testing.T) {
		opts, _, err := parseWorkflowArgs(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if opts.timeout != 45*time.Minute {
			t.Fatalf("default timeout=%s, want 45m", opts.timeout)
		}
	})
	for _, args := range [][]string{
		{"--timeout", "90s"},
		{"--timeout=90s"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			opts, _, err := parseWorkflowArgs(args, nil)
			if err != nil {
				t.Fatal(err)
			}
			if opts.timeout != 90*time.Second {
				t.Fatalf("timeout=%s, want 90s", opts.timeout)
			}
		})
	}
	for _, args := range [][]string{
		{"--timeout="},
		{"--timeout", "0s"},
		{"--timeout=-1s"},
		{"--timeout", "invalid"},
		{"--timeout", "30s", "--timeout=45s"},
		{"--timeout=30s", "--timeout", "45s"},
	} {
		t.Run("Reject "+strings.Join(args, " "), func(t *testing.T) {
			if _, _, err := parseWorkflowArgs(args, nil); err == nil {
				t.Fatalf("parseWorkflowArgs(%q) succeeded", args)
			}
		})
	}
}

func TestWorkflowPrePRTimeoutExpiryIsStructured(t *testing.T) {
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"workflow", "pre-pr",
		"--workspace", t.TempDir(),
		"--shipment", "250-S",
		"--timeout", "1ns",
	}, &stdout, &stderr)
	if rc == 0 {
		t.Fatal("expired pre-PR timeout unexpectedly succeeded")
	}
	diagnostic := stderr.String()
	for _, want := range []string{
		`"event":"WORKFLOW_PRE_PR_TIMEOUT"`,
		`"timeout":"1ns"`,
		`"error":"context deadline exceeded"`,
	} {
		if !strings.Contains(diagnostic, want) {
			t.Fatalf("timeout diagnostic missing %q: %q", want, diagnostic)
		}
	}
}

func TestWorkflowTimeoutRejectedOutsidePrePR(t *testing.T) {
	for _, args := range [][]string{
		{
			"workflow", "task-finish",
			"--shipment", "250-S", "--task", "250.001-T",
			"--timeout", "1ns",
		},
		{
			"workflow", "rubber-duck-receipt",
			"--shipment", "250-S", "--task", "250.001-T",
			"--head", strings.Repeat("a", 40), "--verdict", "PASS",
			"--timeout=1ns",
		},
	} {
		t.Run(args[1], func(t *testing.T) {
			var stdout, stderr strings.Builder
			rc := Run(args, &stdout, &stderr)
			if rc != 2 {
				t.Fatalf("rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "--timeout is only supported by workflow pre-pr") {
				t.Fatalf("unexpected timeout rejection: %q", stderr.String())
			}
		})
	}
}

func TestWorkflowHistoricalBatchUsesReceiptSnapshot(t *testing.T) {
	f := newWorkflowReceiptLineageFixture(t)
	batch, err := newWorkflowHistoricalVerificationBatch(
		context.Background(), f.workspace, f.shipment, f.siblingHead, f.taskIDs, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	request := f.lineageRequest("248.001-T", f.firstHead, f.siblingHead)
	request.Batch = batch
	if err := os.RemoveAll(filepath.Join(f.workspace, ".gsd", "runtime", "receipts")); err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkflowSharedFileReceiptLineage(
		context.Background(), request,
	); err != nil {
		t.Fatalf("batch reread persisted receipt evidence: %v", err)
	}
}

func TestWorkflowPrePRReusePrerequisitesRejectsStagedGateReadProse(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "docs/closure.md", "# Closure\n\nBenign.\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	writeWorkflowHarnessFile(
		t, workspace, "docs/closure.md",
		"---\nclosure_status: completed\n---\n\n# Closure\n\nStaged gate input.\n",
	)
	mustWorkflowGit(t, workspace, "add", "docs/closure.md")
	writeWorkflowHarnessFile(t, workspace, "docs/closure.md", "# Closure\n\nBenign worktree.\n")

	err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), "docs/closure.md") {
		t.Fatalf("staged gate-read prose hidden by benign worktree: %v", err)
	}
}

func TestWorkflowPrePRVerifyWorkspacePropagatesContext(t *testing.T) {
	original := runWorkflowVerifyWorkspaceFunc
	runWorkflowVerifyWorkspaceFunc = func(
		ctx context.Context,
		_ []string,
		_, _ io.Writer,
	) int {
		<-ctx.Done()
		return 2
	}
	t.Cleanup(func() { runWorkflowVerifyWorkspaceFunc = original })

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	err := runWorkflowPrePRVerifyWorkspace(ctx, t.TempDir())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("verify-workspace error = %v, want context deadline exceeded", err)
	}
}

func TestWorkflowPrePRVerifyWorkspaceRejectsCancellationAfterSuccess(t *testing.T) {
	original := runWorkflowVerifyWorkspaceFunc
	ctx, cancel := context.WithCancel(context.Background())
	runWorkflowVerifyWorkspaceFunc = func(
		_ context.Context,
		_ []string,
		_, _ io.Writer,
	) int {
		cancel()
		return 0
	}
	t.Cleanup(func() { runWorkflowVerifyWorkspaceFunc = original })

	err := runWorkflowPrePRVerifyWorkspace(ctx, t.TempDir())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("verify-workspace error = %v, want context canceled", err)
	}
}

func TestWorkflowApplyWindowsGoTestHostParallelism(t *testing.T) {
	runner := []string{"go", "test", "-count=1", "./..."}
	originalRunner := append([]string(nil), runner...)
	hostFlags, applied := workflowApplyWindowsGoTestHostParallelism(
		"windows", runner, []string{"-race"}, "",
	)
	if !applied || !slices.Equal(hostFlags, []string{"-p", "4", "-race"}) {
		t.Fatalf("Windows host flags=%q applied=%v", hostFlags, applied)
	}
	if !slices.Equal(runner, originalRunner) {
		t.Fatalf("attested runner mutated: got %q want %q", runner, originalRunner)
	}
	for _, tc := range []struct {
		name      string
		goos      string
		runner    []string
		hostFlags []string
		goflags   string
	}{
		{
			name:   "runner parallelism before args",
			goos:   "windows",
			runner: []string{"go", "test", "-p", "4", "-args", "-p=8"},
		},
		{
			name:      "host parallelism before args",
			goos:      "windows",
			runner:    runner,
			hostFlags: []string{"-p=4", "-args", "-p", "8"},
		},
		{
			name:    "GOFLAGS parallelism",
			goos:    "windows",
			runner:  runner,
			goflags: "-trimpath -p=4",
		},
		{
			name:   "runner parallelism after args does not count",
			goos:   "windows",
			runner: []string{"go", "test", "-args", "-p=4"},
		},
		{
			name:   "host parallelism after args does not count",
			goos:   "windows",
			runner: runner,
		},
		{
			name:   "non Windows",
			goos:   "linux",
			runner: runner,
		},
		{
			name:   "non Go runner",
			goos:   "windows",
			runner: []string{"python", "-m", "pytest"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := append([]string(nil), tc.hostFlags...)
			got, injected := workflowApplyWindowsGoTestHostParallelism(
				tc.goos, tc.runner, tc.hostFlags, tc.goflags,
			)
			wantInjected := tc.name == "runner parallelism after args does not count" ||
				tc.name == "host parallelism after args does not count"
			if injected != wantInjected {
				t.Fatalf("applied=%v, want %v; flags=%q", injected, wantInjected, got)
			}
			if !injected && !slices.Equal(got, original) {
				t.Fatalf("no-op mutated flags: got %q want %q", got, original)
			}
		})
	}
}

func TestWorkflowToolVersionFingerprintHonorsParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := workflowToolVersionFingerprint(ctx, executable, []string{"-test.run=^$"})
	if fingerprint == "" {
		t.Fatal("cancelled version probe produced an empty fingerprint")
	}
}

func TestWorkflowToolVersionFingerprintIncludesExitStatus(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-test.run=^TestWorkflowToolVersionFingerprintExitStatusHelper$"}

	t.Setenv("GSD_TEST_WORKFLOW_VERSION_PROBE", "success")
	success := workflowToolVersionFingerprint(context.Background(), executable, args)
	t.Setenv("GSD_TEST_WORKFLOW_VERSION_PROBE", "failure")
	failure := workflowToolVersionFingerprint(context.Background(), executable, args)

	if success == failure {
		t.Fatal("nonzero version probe fingerprint matched successful probe")
	}
}

func TestWorkflowToolVersionFingerprintExitStatusHelper(t *testing.T) {
	mode := os.Getenv("GSD_TEST_WORKFLOW_VERSION_PROBE")
	if mode == "" {
		return
	}
	_, _ = os.Stdout.WriteString("version-probe\n")
	if mode == "failure" {
		os.Exit(7)
	}
	os.Exit(0)
}

func TestWorkflowLinuxConfigAndCLIPrecedence(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := "workflow:\n  pre_pr:\n    linux_ci: true\n    require_linux_runtime: true\n    wsl_distro: Ubuntu-24.04\n    docker_image: golang:1.24-bookworm\n    adapters: [golang]\n"
	if err := os.WriteFile(filepath.Join(workspace, ".gsd", "config.yaml"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := preprci.LoadPrePRConfig(workspace)
	if err != nil {
		t.Fatal(err)
	}
	enabled, required, err := resolveWorkflowLinuxMode(workflowOptions{}, cfg)
	if err != nil || !enabled || !required {
		t.Fatalf("configured mode disabled: enabled=%v required=%v err=%v", enabled, required, err)
	}
	enabled, required, err = resolveWorkflowLinuxMode(workflowOptions{noLinuxCI: true}, cfg)
	if err == nil || enabled || required {
		t.Fatalf("contradictory mode did not fail: enabled=%v required=%v err=%v", enabled, required, err)
	}
	enabled, required, err = resolveWorkflowLinuxMode(workflowOptions{noLinuxCI: true}, preprci.PrePRConfig{})
	if err != nil || enabled || required {
		t.Fatalf("explicit disable lost precedence: enabled=%v required=%v err=%v", enabled, required, err)
	}
	if err := validateWorkflowRequiredLinuxStatus(
		true, preprci.IsolatedLinuxUnavailable,
	); err == nil {
		t.Fatal("explicit/config-enabled Linux availability downgrade was accepted")
	}
	if err := validateWorkflowRequiredLinuxStatus(
		false, preprci.IsolatedLinuxUnavailable,
	); err != nil {
		t.Fatalf("non-Linux mode rejected unavailable isolated runtime: %v", err)
	}
}

type workflowGuestRecorder struct {
	specs       []preprci.GuestExecSpec
	err         error
	goos        string
	goarch      string
	goflags     string
	goversion   string
	cgoEnabled  string
	releaseTags []string
	toolTags    []string
}

func (g *workflowGuestRecorder) Exec(_ context.Context, spec preprci.GuestExecSpec) (procexec.ExecResult, error) {
	g.specs = append(g.specs, spec)
	if len(spec.Argv) > 1 && spec.Argv[0] == "go" && spec.Argv[1] == "env" {
		environment, _ := g.LinuxGoEnvironment(context.Background(), spec.WorkspaceRoot)
		probe := map[string]string{
			"GOOS":         environment.GOOS,
			"GOARCH":       environment.GOARCH,
			"GOVERSION":    environment.GOVERSION,
			"GOFLAGS":      environment.GOFLAGS,
			"CGO_ENABLED":  environment.CGOEnabled,
			"GOEXPERIMENT": "",
		}
		switch environment.GOARCH {
		case "386":
			probe["GO386"] = "sse2"
		case "amd64":
			probe["GOAMD64"] = "v1"
		case "arm":
			probe["GOARM"] = "7,softfloat"
		case "arm64":
			probe["GOARM64"] = "v8.0"
		case "mips", "mipsle":
			probe["GOMIPS"] = "hardfloat"
		case "mips64", "mips64le":
			probe["GOMIPS64"] = "hardfloat"
		case "ppc64", "ppc64le":
			probe["GOPPC64"] = "power8"
		case "riscv64":
			probe["GORISCV64"] = "rva20u64"
		case "wasm":
			probe["GOWASM"] = ""
		}
		raw, err := json.Marshal(probe)
		return procexec.ExecResult{Stdout: raw}, err
	}
	return procexec.ExecResult{}, g.err
}

func (g *workflowGuestRecorder) LinuxGoEnvironment(
	context.Context, string,
) (preprci.GoGuestEnvironment, error) {
	goos := g.goos
	if goos == "" {
		goos = "linux"
	}
	goarch := g.goarch
	if goarch == "" {
		goarch = "amd64"
	}
	goversion := g.goversion
	if goversion == "" {
		goversion = "go1.24.0"
	}
	cgoEnabled := g.cgoEnabled
	if cgoEnabled == "" {
		cgoEnabled = "1"
	}
	releaseTags := g.releaseTags
	if len(releaseTags) == 0 {
		releaseTags = []string{"go1.24"}
	}
	toolTags := g.toolTags
	if len(toolTags) == 0 {
		toolTags = []string{goarch + ".v1"}
	}
	return preprci.GoGuestEnvironment{
		GOOS: goos, GOARCH: goarch, GOVERSION: goversion,
		GOFLAGS: g.goflags, CGOEnabled: cgoEnabled,
		ReleaseTags: releaseTags, ToolTags: toolTags,
	}, nil
}

type workflowGuestFunc func(context.Context, preprci.GuestExecSpec) (procexec.ExecResult, error)

func (f workflowGuestFunc) Exec(
	ctx context.Context,
	spec preprci.GuestExecSpec,
) (procexec.ExecResult, error) {
	return f(ctx, spec)
}

type workflowImpactCall struct {
	workspace string
	baseOID   string
	headOID   string
	paths     []string
}

type workflowImpactRecorder struct {
	impact reviewdomain.ImpactNeighborhood
	err    error
	calls  []workflowImpactCall
}

func (r *workflowImpactRecorder) ResolveImpact(
	_ context.Context,
	workspace, baseOID, headOID string,
	paths []string,
) (reviewdomain.ImpactNeighborhood, error) {
	r.calls = append(r.calls, workflowImpactCall{
		workspace: workspace,
		baseOID:   baseOID,
		headOID:   headOID,
		paths:     append([]string(nil), paths...),
	})
	return r.impact, r.err
}

func TestWorkflowLinuxCIExecutesAgainstContainedSnapshot(t *testing.T) {
	installWorkflowFakeLinter(t)
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	mustWorkflowGit(t, workspace, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(workspace, "go.mod"), []byte("module example.invalid/linux-ci\n\ngo 1.24.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "fixture.go"), []byte("package fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".golangci.yml"), []byte("version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	guest := &workflowGuestRecorder{}
	status, err := runWorkflowLinuxCIInGuest(context.Background(), workspace, head, true, true, guest)
	if err != nil || status != preprci.IsolatedLinuxExecutedPass {
		t.Fatalf("status=%q err=%v", status, err)
	}
	if len(guest.specs) != 1 {
		t.Fatalf("guest executions=%d", len(guest.specs))
	}
	spec := guest.specs[0]
	if spec.WorkspaceRoot == workspace || !strings.Contains(spec.WorkspaceRoot, filepath.Join(".gsd", "runtime", "tmp")) {
		t.Fatalf("guest did not receive contained candidate snapshot: %q", spec.WorkspaceRoot)
	}
	if strings.Join(spec.Argv, " ") != "go test -race -count=1 ./..." {
		t.Fatalf("full Linux CI argv=%q", spec.Argv)
	}
}

func TestWorkflowLinuxCIUnavailableFailsClosedWhenRequired(t *testing.T) {
	installWorkflowFakeLinter(t)
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	mustWorkflowGit(t, workspace, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(workspace, "go.mod"), []byte("module example.invalid/linux-ci\n\ngo 1.24.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "fixture.go"), []byte("package fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".golangci.yml"), []byte("version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	guest := &workflowGuestRecorder{err: os.ErrNotExist}
	status, err := runWorkflowLinuxCIInGuest(context.Background(), workspace, head, false, true, guest)
	if status != preprci.IsolatedLinuxUnavailable || err == nil {
		t.Fatalf("required unavailable runtime status=%q err=%v", status, err)
	}
	status, err = runWorkflowLinuxCIInGuest(context.Background(), workspace, head, false, false, guest)
	if status != preprci.IsolatedLinuxUnavailable || err != nil {
		t.Fatalf("optional unavailable runtime status=%q err=%v", status, err)
	}
}

func TestWorkflowLinuxCIGenericWorkspaceDoesNotRequireGoTarget(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(workspace, "README.txt"), []byte("generic fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "generic fixture")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	guest := &workflowGuestRecorder{}
	status, err := runWorkflowLinuxCIInGuest(context.Background(), workspace, head, false, false, guest)
	if err != nil || status != preprci.IsolatedLinuxUnavailable {
		t.Fatalf("generic no-target status=%q err=%v", status, err)
	}
	if len(guest.specs) != 0 {
		t.Fatalf("guest ran without a registered target: %#v", guest.specs)
	}
}

func installWorkflowFakeLinter(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	source := filepath.Join(bin, "main.go")
	if err := os.WriteFile(source, []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "golangci-lint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	output := filepath.Join(bin, name)
	cmd := exec.Command("go", "build", "-o", output, source)
	cmd.Env = os.Environ()
	build, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build fake golangci-lint: %v\n%s", err, build)
	}
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))
}

func TestWorkflowLinuxHostGatesFailBeforeGuestAcceptance(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	mustWorkflowGit(t, workspace, "config", "core.autocrlf", "false")
	for rel, content := range map[string]string{
		"go.mod":        "module example.invalid/linux-ci\n\ngo 1.24.0\n",
		"fixture.go":    "package fixture\n\nconst bad=1\n",
		".golangci.yml": "version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n",
	} {
		if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(rel)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "unformatted fixture")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	guest := &workflowGuestRecorder{}
	status, err := runWorkflowLinuxCIInGuest(context.Background(), workspace, head, false, true, guest)
	if status != preprci.IsolatedLinuxExecutedFail || err == nil {
		t.Fatalf("status=%q err=%v, want committed-format failure", status, err)
	}
	if len(guest.specs) != 0 {
		t.Fatalf("guest accepted before required host gates: %#v", guest.specs)
	}
}

func TestWorkflowCompositeOwnedPathsDigestUsesCanonicalLiveProjection(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "one"), 0o755); err != nil {
		t.Fatal(err)
	}
	ownedFile := filepath.Join(workspace, "internal", "one", "owned.go")
	if err := os.WriteFile(ownedFile, []byte("package one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture")
	owned := []string{
		"internal/one/owned.go",
		"internal/one/missing.go",
	}
	got, err := ComputeOwnedPathsDigest(workspace, "HEAD", owned)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gates.ComputeOwnedPathsDigest(context.Background(), workspace, "HEAD", owned)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("workflow digest = %q, canonical digest = %q", got, want)
	}
}

func TestWorkflowCompositeOwnedPathsDigestAllowsDeletedManifestOwnedPath(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	manifestPath := filepath.Join(workspace, ".gsd", "harness-manifest.yaml")
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version: \"1.1.0\"\nartifacts:\n  - path: deleted.md\n    sha256: aaa\nvariables_used: {}\n"
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	deletedPath := filepath.Join(workspace, "deleted.md")
	if err := os.WriteFile(deletedPath, []byte("delete me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture")
	mustWorkflowGit(t, workspace, "rm", "deleted.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "delete owned path")

	owned := []string{".gsd/harness-manifest.yaml", "deleted.md"}
	got, err := ComputeOwnedPathsDigest(workspace, "HEAD", owned)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ComputeOwnedPathsDigest(workspace, "HEAD", owned)
	if err != nil {
		t.Fatal(err)
	}
	if got != again {
		t.Fatalf("deleted manifest-owned digest unstable: %s != %s", got, again)
	}
	want, err := gates.ComputeOwnedPathsDigest(context.Background(), workspace, "HEAD", owned)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("workflow deleted digest = %q, canonical digest = %q", got, want)
	}
}

func TestWorkflowCompositeRejectsMalformedTaskBeforeMutation(t *testing.T) {
	workspace := t.TempDir()
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"workflow", "task-finish",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--task", "../242.009-T",
	}, &stdout, &stderr)
	if rc != 2 {
		t.Fatalf("rc = %d, stderr = %q", rc, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(workspace, ".gsd")); !os.IsNotExist(err) {
		t.Fatalf("malformed task mutated workspace: %v", err)
	}
}

func TestCompactContextCheckFormats(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "docs", "memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"text", "json", "toon"} {
		var stdout, stderr strings.Builder
		rc := Run([]string{
			"compact-context", "--check",
			"--workspace", workspace,
			"--target", "memory",
			"--format", format,
		}, &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("format %s: rc=%d stdout=%q stderr=%q", format, rc, stdout.String(), stderr.String())
		}
		if strings.TrimSpace(stdout.String()) == "" {
			t.Fatalf("format %s emitted no output", format)
		}
	}
}

func TestCloseBundleWiresApprovalFlags(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
	originalRun := runCloseBundleFunc
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)}, nil
	}
	t.Cleanup(func() {
		shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
		runCloseBundleFunc = originalRun
	})
	var captured shipmentclose.CloseBundleOptions
	runCloseBundleFunc = func(_ context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		captured = opts
		return shipmentclose.CloseBundleResult{ExitCode: 2, Message: "approval required"}
	}
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"shipment", "close-bundle",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--feature", "242-F",
		"--require-cascade-approval",
		"--operator-reason", "operator approved",
		"--allow-cascade",
		"--reanchor-in-branch",
		"--allow-reanchor",
		"--anchor-sha", strings.Repeat("b", 40),
		"--in-branch",
		"--json",
	}, &stdout, &stderr)
	if rc != 2 {
		t.Fatalf("rc = %d, stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if !captured.AllowCascade || !captured.RequireCascadeApproval ||
		!captured.ReanchorInBranch || !captured.AllowReanchor ||
		captured.OperatorReason != "operator approved" ||
		captured.LastCodeAffectingHead != strings.Repeat("b", 40) {
		t.Fatalf("approval flags not wired: %+v", captured)
	}
}

func TestCloseBundleWiresAuthorizedInBranchReanchorSessionTransition(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "fix.txt", "base\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/249-S.md", `---
id: 249-S
artifact_type: shipment
status: active
custom_fields:
  items:
    - 242.001-T
---
`)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/242.001-T.md", `---
id: 242.001-T
artifact_type: task
status: active
---

## File Budget

- fix.txt
`)
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "base")
	previousAnchor := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	review := reviewdomain.ReviewCycleReceipt{
		SchemaVersion: reviewdomain.ReviewCycleReceiptSchemaVersion, ShipmentID: "249-S",
		SubjectID: "242-F", BaseOID: previousAnchor, Cycle1HeadOID: previousAnchor,
		DistinctModelRoutes: reviewdomain.MinAdversarialDistinctModels,
	}
	if _, err := reviewdomain.WriteReviewCycleReceipt(context.Background(), workspace, review.ShipmentID, review); err != nil {
		t.Fatal(err)
	}
	writeWorkflowHarnessFile(t, workspace, "fix.txt", "review fix\n")
	mustWorkflowGit(t, workspace, "add", "fix.txt")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fix: close bundle")
	newAnchor := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := previousAnchor
	lease, err := session.Acquire(context.Background(), workspace, session.AcquireOptions{
		ShipmentID: "249-S", SessionID: "reanchor-cli", Role: session.RoleShip,
		PID: os.Getpid(), PRMode: "combined", AnchorSHA: previousAnchor, BaseSHA: base,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RecordTaskAdmission(context.Background(), workspace, "249-S", lease.SessionID, []string{"242.001-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	lease, err = session.MarkInBranchClosed(context.Background(), workspace, session.MarkInBranchClosedOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
	})
	if err != nil {
		t.Fatal(err)
	}
	closedAt := lease.InBranchClosedAtUTC
	evidencePath, err := shipmentclose.BuildEvidencePath(workspace, "249-S", "242-F")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(evidencePath), 0o755); err != nil {
		t.Fatal(err)
	}
	evidence := `{"shipment_id":"249-S","feature_id":"242-F","last_code_affecting_head":"` + previousAnchor + `"}`
	if err := os.WriteFile(evidencePath, []byte(evidence), 0o600); err != nil {
		t.Fatal(err)
	}

	originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
	originalRun := runCloseBundleFunc
	originalMark := markWorkflowInBranchClosedFunc
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("d", 64)}, nil
	}
	t.Cleanup(func() {
		shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
		runCloseBundleFunc = originalRun
		markWorkflowInBranchClosedFunc = originalMark
	})
	receiptObservedBeforeMark := false
	markWorkflowInBranchClosedFunc = func(
		ctx context.Context,
		workspace string,
		opts session.MarkInBranchClosedOptions,
	) (*session.Lease, error) {
		review, err := reviewdomain.ReadReviewCycleReceipt(ctx, workspace, opts.ShipmentID)
		if err != nil {
			t.Fatalf("reanchor MarkInBranchClosed ran before the durable review receipt: %v", err)
		}
		receiptObservedBeforeMark = slices.Contains(review.FixCommits, newAnchor)
		if !receiptObservedBeforeMark {
			t.Fatalf("reanchor MarkInBranchClosed ran before fix commit %s was durable: %#v", newAnchor, review.FixCommits)
		}
		return session.MarkInBranchClosed(ctx, workspace, opts)
	}
	runCloseBundleFunc = func(ctx context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		if !opts.ReanchorInBranch || !opts.AllowReanchor ||
			!opts.DeltaProofPassed || !opts.ReviewProofPassed || strings.TrimSpace(opts.OperatorReason) == "" {
			return shipmentclose.CloseBundleResult{ExitCode: 2, Message: "missing reanchor approval or proof"}
		}
		for range 2 {
			if err := opts.SessionTransitionFunc(ctx); err != nil {
				return shipmentclose.CloseBundleResult{ExitCode: 5, Message: err.Error()}
			}
		}
		return shipmentclose.CloseBundleResult{ExitCode: 0, Message: "reanchored"}
	}

	var stdout, stderr strings.Builder
	rc := Run([]string{
		"shipment", "close-bundle",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--feature", "242-F",
		"--session-id", lease.SessionID,
		"--in-branch",
		"--reanchor-in-branch",
		"--allow-reanchor",
		"--delta-proof-passed",
		"--review-proof-passed",
		"--anchor-sha", newAnchor,
		"--base-sha", base,
		"--operator-reason", "review fix",
		"--json",
	}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("rc = %d, stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	lease, err = session.Status(context.Background(), workspace, lease.ShipmentID)
	if err != nil {
		t.Fatal(err)
	}
	if lease.AnchorSHA != newAnchor || lease.BaseSHA != base || lease.InBranchClosedAtUTC != closedAt {
		t.Fatalf("CLI reanchor did not preserve session transition semantics: %+v", lease)
	}
	review, err = reviewdomain.ReadReviewCycleReceipt(context.Background(), workspace, "249-S")
	if err != nil {
		t.Fatal(err)
	}
	if !receiptObservedBeforeMark || !slices.Contains(review.FixCommits, newAnchor) {
		t.Fatalf("reanchor fix commit was not durably recorded before transition: %#v", review.FixCommits)
	}
	if len(review.FixCommits) != 1 {
		t.Fatalf("repeated reanchor transition was not receipt-idempotent: %#v", review.FixCommits)
	}
}

func TestCloseBundleRejectsReanchorWithoutMatchingVerifiedCloseEvidence(t *testing.T) {
	for _, tc := range []struct {
		name           string
		evidenceAnchor string
		wantError      string
	}{
		{name: "missing evidence", wantError: "record is missing"},
		{name: "mismatched evidence", evidenceAnchor: strings.Repeat("d", 40), wantError: "previous anchor does not match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			previousAnchor := strings.Repeat("a", 40)
			newAnchor := strings.Repeat("b", 40)
			lease, err := session.Acquire(context.Background(), workspace, session.AcquireOptions{
				ShipmentID: "249-S", SessionID: "reanchor-evidence-" + strings.ReplaceAll(tc.name, " ", "-"),
				Role: session.RoleShip, PID: os.Getpid(), PRMode: "combined", AnchorSHA: previousAnchor,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := session.RecordTaskAdmission(context.Background(), workspace, "249-S", lease.SessionID, []string{}, nil, false); err != nil {
				t.Fatal(err)
			}
			lease, err = session.MarkInBranchClosed(context.Background(), workspace, session.MarkInBranchClosedOptions{
				ShipmentID: lease.ShipmentID, SessionID: lease.SessionID,
			})
			if err != nil {
				t.Fatal(err)
			}
			closedAt := lease.InBranchClosedAtUTC
			installWorkflowBacklogitConfig(t, workspace)
			if tc.evidenceAnchor != "" {
				evidencePath, err := shipmentclose.BuildEvidencePath(workspace, "249-S", "242-F")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(evidencePath), 0o755); err != nil {
					t.Fatal(err)
				}
				evidence := `{"shipment_id":"249-S","feature_id":"242-F","last_code_affecting_head":"` + tc.evidenceAnchor + `"}`
				if err := os.WriteFile(evidencePath, []byte(evidence), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
			originalRun := runCloseBundleFunc
			shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
				return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("e", 64)}, nil
			}
			runCloseBundleFunc = func(ctx context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
				if err := opts.SessionTransitionFunc(ctx); err != nil {
					return shipmentclose.CloseBundleResult{ExitCode: 5, Message: err.Error()}
				}
				return shipmentclose.CloseBundleResult{ExitCode: 0}
			}
			t.Cleanup(func() {
				shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
				runCloseBundleFunc = originalRun
			})

			var stdout, stderr strings.Builder
			rc := Run([]string{
				"shipment", "close-bundle",
				"--workspace", workspace,
				"--shipment", "249-S",
				"--feature", "242-F",
				"--session-id", lease.SessionID,
				"--in-branch",
				"--reanchor-in-branch",
				"--allow-reanchor",
				"--delta-proof-passed",
				"--review-proof-passed",
				"--anchor-sha", newAnchor,
				"--operator-reason", "review fix",
				"--json",
			}, &stdout, &stderr)
			if rc != 5 || !strings.Contains(stdout.String(), tc.wantError) {
				t.Fatalf("rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
			}
			persisted, err := session.Status(context.Background(), workspace, "249-S")
			if err != nil {
				t.Fatal(err)
			}
			if persisted.AnchorSHA != previousAnchor || persisted.InBranchClosedAtUTC != closedAt {
				t.Fatalf("failed evidence verification mutated lease: %+v", persisted)
			}
		})
	}
}

func TestCloseBundleRejectsMissingSplitMergeProofBeforeExecution(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
	originalRun := runCloseBundleFunc
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)}, nil
	}
	called := false
	runCloseBundleFunc = func(context.Context, shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		called = true
		return shipmentclose.CloseBundleResult{ExitCode: 0}
	}
	t.Cleanup(func() {
		shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
		runCloseBundleFunc = originalRun
	})
	var stdout, stderr strings.Builder
	rc := Run([]string{
		"shipment", "close-bundle",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--feature", "242-F",
		"--pr-mode", "split",
		"--json",
	}, &stdout, &stderr)
	if rc != 2 || called || !strings.Contains(stderr.String(), "--merge-sha") {
		t.Fatalf("missing split proof rc=%d called=%v stderr=%q", rc, called, stderr.String())
	}
}

func TestCloseBundleRejectsRecordedCombinedAgainstExplicitSplitBeforePreview(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	writeWorkflowHarnessFile(t, workspace, ".gsd/config.yaml", "schema_version: '1.5.0'\nworkflow:\n  pr_mode: split\n")
	if _, err := session.Acquire(t.Context(), workspace, session.AcquireOptions{ShipmentID: "249-S", SessionID: "ship", Role: session.RoleShip, PRMode: "combined", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	originalRun := runCloseBundleFunc
	called := false
	runCloseBundleFunc = func(context.Context, shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		called = true
		return shipmentclose.CloseBundleResult{ExitCode: 0}
	}
	t.Cleanup(func() { runCloseBundleFunc = originalRun })
	var stdout, stderr strings.Builder
	rc := RunCloseBundle([]string{"--workspace", workspace, "--shipment", "249-S", "--feature", "242-F", "--in-branch", "--anchor-sha", strings.Repeat("a", 40), "--dry-run", "--json"}, &stdout, &stderr)
	if rc != 2 || called || !strings.Contains(stderr.String(), "WORKFLOW_PR_MODE_INVALID") {
		t.Fatalf("native close bypassed recorded mode conflict: %d called=%t %s %s", rc, called, &stdout, &stderr)
	}
}

func TestCloseBundleRejectsExplicitModeConflictWithRecordedLease(t *testing.T) {
	for _, tc := range []struct {
		name, recorded, override string
		args                     []string
	}{
		{"split lease combined in-branch", "split", "combined", []string{"--in-branch", "--anchor-sha", strings.Repeat("a", 40)}},
		{"combined lease split merge", "combined", "split", []string{"--merge-sha", strings.Repeat("a", 40)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			installWorkflowBacklogitConfig(t, workspace)
			if _, err := session.Acquire(t.Context(), workspace, session.AcquireOptions{ShipmentID: "249-S", SessionID: "ship", Role: session.RoleShip, PRMode: tc.recorded, PID: os.Getpid()}); err != nil {
				t.Fatal(err)
			}
			originalRun := runCloseBundleFunc
			called := false
			runCloseBundleFunc = func(context.Context, shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
				called = true
				return shipmentclose.CloseBundleResult{ExitCode: 0}
			}
			t.Cleanup(func() { runCloseBundleFunc = originalRun })
			var stdout, stderr strings.Builder
			args := []string{"--workspace", workspace, "--shipment", "249-S", "--feature", "242-F", "--pr-mode", tc.override, "--dry-run", "--json"}
			rc := RunCloseBundle(append(args, tc.args...), &stdout, &stderr)
			if rc != 2 || called || !strings.Contains(stderr.String(), "WORKFLOW_PR_MODE_INVALID") {
				t.Fatalf("native override bypassed recorded mode: %d called=%t %s %s", rc, called, &stdout, &stderr)
			}
		})
	}
}

func TestCloseBundleDryRunDoesNotCreateSessionState(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	originalRun := runCloseBundleFunc
	runCloseBundleFunc = func(context.Context, shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		return shipmentclose.CloseBundleResult{ExitCode: 0}
	}
	t.Cleanup(func() { runCloseBundleFunc = originalRun })
	var stdout, stderr strings.Builder
	rc := RunCloseBundle([]string{"--workspace", workspace, "--shipment", "249-S", "--feature", "242-F", "--dry-run", "--json"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("dry run: %d %s %s", rc, &stdout, &stderr)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".gsd", "runtime")); !os.IsNotExist(err) {
		t.Fatalf("dry run created session state: %v", err)
	}
}

func TestCloseBundleRejectsMergeProofForRecordedCombinedLease(t *testing.T) {
	workspace := t.TempDir()
	installWorkflowBacklogitConfig(t, workspace)
	if _, err := session.Acquire(t.Context(), workspace, session.AcquireOptions{ShipmentID: "249-S", SessionID: "ship", Role: session.RoleShip, PRMode: "combined", PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	originalRun := runCloseBundleFunc
	called := false
	runCloseBundleFunc = func(context.Context, shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		called = true
		return shipmentclose.CloseBundleResult{ExitCode: 0}
	}
	t.Cleanup(func() { runCloseBundleFunc = originalRun })
	var stdout, stderr strings.Builder
	rc := RunCloseBundle([]string{"--workspace", workspace, "--shipment", "249-S", "--feature", "242-F", "--merge-sha", strings.Repeat("a", 40), "--dry-run", "--json"}, &stdout, &stderr)
	if rc != 2 || called || !strings.Contains(stderr.String(), "combined mode closes in-branch") {
		t.Fatalf("native combined close accepted merge proof: %d called=%t %s %s", rc, called, &stdout, &stderr)
	}
}

func TestCloseBundleSessionVerificationAllowsMatchingClosedSplitLease(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-b", "main")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".gsd", "config.yaml"), []byte("workflow:\n  enforce_session_per_shipment: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", "base.txt")
	mustWorkflowGit(t, workspace, "commit", "-m", "base")
	mustWorkflowGit(t, workspace, "switch", "-c", "feature")
	if err := os.WriteFile(filepath.Join(workspace, "feature.txt"), []byte("feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", "feature.txt")
	mustWorkflowGit(t, workspace, "commit", "-m", "feature")
	mustWorkflowGit(t, workspace, "switch", "main")
	mustWorkflowGit(t, workspace, "merge", "--no-ff", "feature", "-m", "merge feature")
	mergeSHA := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	mustWorkflowGit(t, workspace, "remote", "add", "origin", "https://example.invalid/repo.git")
	mustWorkflowGit(t, workspace, "update-ref", "refs/remotes/origin/main", mergeSHA)
	mustWorkflowGit(t, workspace, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	lease, err := session.Acquire(context.Background(), workspace, session.AcquireOptions{
		ShipmentID: "249-S", SessionID: "closed-retry", Role: session.RoleShip,
		PID: os.Getpid(), PRMode: "split",
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err = session.Release(context.Background(), workspace, session.ReleaseOptions{
		ShipmentID: lease.ShipmentID, SessionID: lease.SessionID, MergeSHA: mergeSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyCloseBundleWorkflowSession(context.Background(), workspace, lease.ShipmentID, lease.SessionID, "", mergeSHA); err != nil {
		t.Fatalf("matching closed split lease was rejected: %v", err)
	}
	if err := verifyCloseBundleWorkflowSession(context.Background(), workspace, lease.ShipmentID, lease.SessionID, "", strings.Repeat("c", 40)); err == nil {
		t.Fatal("mismatched closed split lease passed verification")
	}
	if err := os.WriteFile(filepath.Join(workspace, ".gsd", "config.yaml"), []byte("workflow:\n  enforce_session_per_shipment: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyCloseBundleWorkflowSession(context.Background(), workspace, lease.ShipmentID, "", "", mergeSHA); err != nil {
		t.Fatalf("closed split lease blocked legacy non-enforced retry without a session ID: %v", err)
	}
	installWorkflowBacklogitConfig(t, workspace)
	originalRun := runCloseBundleFunc
	originalResolve := shipmentclose.ResolveBacklogitBinaryFunc
	called := 0
	runCloseBundleFunc = func(ctx context.Context, opts shipmentclose.CloseBundleOptions) shipmentclose.CloseBundleResult {
		called++
		if opts.MergeSHA != mergeSHA || opts.SessionTransitionFunc == nil {
			t.Fatalf("closed split retry lost merge proof or transition: %+v", opts)
		}
		if err := opts.SessionTransitionFunc(ctx); err != nil {
			t.Fatalf("closed split retry transition: %v", err)
		}
		return shipmentclose.CloseBundleResult{ExitCode: 0}
	}
	shipmentclose.ResolveBacklogitBinaryFunc = func(string) (shipmentclose.ResolvedBinary, error) {
		return shipmentclose.ResolvedBinary{Path: "backlogit", SHA256: strings.Repeat("a", 64)}, nil
	}
	t.Cleanup(func() {
		runCloseBundleFunc = originalRun
		shipmentclose.ResolveBacklogitBinaryFunc = originalResolve
	})
	for _, extra := range [][]string{{"--merge-sha", mergeSHA}, {}} {
		var stdout, stderr strings.Builder
		args := []string{"--workspace", workspace, "--shipment", lease.ShipmentID, "--feature", "242-F", "--json"}
		rc := RunCloseBundle(append(args, extra...), &stdout, &stderr)
		if rc != 0 {
			t.Fatalf("legacy retry %v: %d %s %s", extra, rc, &stdout, &stderr)
		}
	}
	if called != 2 {
		t.Fatalf("legacy retry transitions: %d", called)
	}
	var stdout, stderr strings.Builder
	rc := RunCloseBundle([]string{"--workspace", workspace, "--shipment", lease.ShipmentID, "--feature", "242-F", "--session-id", "wrong", "--merge-sha", mergeSHA, "--json"}, &stdout, &stderr)
	if rc != 2 || called != 2 || !strings.Contains(stderr.String(), "SESSION_MISMATCH") {
		t.Fatalf("explicit mismatch reached archive: %d %s %s", rc, &stdout, &stderr)
	}
	stage, err := session.Acquire(context.Background(), workspace, session.AcquireOptions{ShipmentID: "250-S", SessionID: "stage-closed", Role: session.RoleStage, PRMode: "split", PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.Release(context.Background(), workspace, session.ReleaseOptions{ShipmentID: stage.ShipmentID, SessionID: stage.SessionID, MergeSHA: mergeSHA}); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	rc = RunCloseBundle([]string{"--workspace", workspace, "--shipment", stage.ShipmentID, "--feature", "242-F", "--session-id", stage.SessionID, "--merge-sha", mergeSHA, "--json"}, &stdout, &stderr)
	if rc != 2 || called != 2 || !strings.Contains(stderr.String(), "Ship-owned") {
		t.Fatalf("closed Stage lease reached archive: %d %s %s", rc, &stdout, &stderr)
	}
}

func TestCloseBundleResolvesFeatureFromManifest(t *testing.T) {
	workspace := t.TempDir()
	shipment := filepath.Join(workspace, ".backlogit", "queue", "249-S.md")
	if err := os.MkdirAll(filepath.Dir(shipment), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "---\nid: 249-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 242-F\n    - 242.001-T\n---\n"
	if err := os.WriteFile(shipment, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ShipmentFeatureID(workspace, "249-S")
	if err != nil {
		t.Fatal(err)
	}
	if got != "242-F" {
		t.Fatalf("feature = %q, want 242-F", got)
	}
}

func TestWorkflowTOONSavingsIsProducerMeasured(t *testing.T) {
	value := map[string]any{
		"schema_version": "1.0.0", "shipment_id": "249-S", "task_id": "242.001-T",
		"owned_paths_digest": strings.Repeat("a", 64), "summary": strings.Repeat("verbose ", 20),
	}
	if got := workflowTOONSavings(value); got <= 0 {
		t.Fatalf("toon savings=%d, want positive producer measurement", got)
	}
	_, shapedSaved := shapeWorkflowOutputWithSavings(
		strings.Repeat("very verbose deterministic failure detail\n", 20000),
		"",
		t.TempDir(),
	)
	if shapedSaved <= 0 {
		t.Fatalf("shaper savings=%d, want positive producer measurement", shapedSaved)
	}
}

func TestWorkflowPrePRMergeBaseFailsClosedWhenBaseCannotResolve(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "tracked.txt", "baseline\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	for _, explicit := range []bool{false, true} {
		if got, err := workflowPrePRMergeBase(
			context.Background(), workspace, "missing-base", explicit, head,
		); err == nil || got != "" {
			t.Fatalf("explicit=%t unresolved base returned %q, err=%v", explicit, got, err)
		} else if !strings.Contains(err.Error(), "--base") {
			t.Fatalf("explicit=%t error is not actionable: %v", explicit, err)
		}
	}

	mustWorkflowGit(t, workspace, "checkout", "--orphan", "unrelated")
	mustWorkflowGit(t, workspace, "rm", "-rf", ".")
	writeWorkflowHarnessFile(t, workspace, "unrelated.txt", "unrelated\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "unrelated")
	unrelatedHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if got, err := workflowPrePRMergeBase(
		context.Background(), workspace, head, false, unrelatedHead,
	); err == nil || got != "" {
		t.Fatalf("unrelated history returned %q, err=%v", got, err)
	} else if !strings.Contains(err.Error(), "--base") {
		t.Fatalf("unrelated history error is not actionable: %v", err)
	}
}

func TestWorkflowPrePRTreeSHAReceiptReuseDigest(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	files := map[string]string{
		"internal/feature.go":                   "package feature\n",
		"docs/guide.md":                         "# Guide\n",
		".github/instructions/harness.md":       "# Harness\n",
		"templates/agent.md.tmpl":               "# Agent\n",
		"AGENTS.md":                             "# Agents\n",
		"schemas/contract.json":                 "{}\n",
		"docs/closure/evidence/result.json":     "{}\n",
		".backlogit/queue/shipment-manifest.md": "---\nid: 249-S\n---\n",
	}
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	baseline := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	original, err := computeCodeRelevantTreeDigest(context.Background(), workspace, baseline)
	if err != nil {
		t.Fatalf("%v", err)
	}
	writeWorkflowHarnessFile(t, workspace, "docs/guide.md", "# Guide\n\nLater prose.\n")
	mustWorkflowGit(t, workspace, "add", "docs/guide.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "docs-only prose")
	docsOnly, err := computeCodeRelevantTreeDigest(
		context.Background(),
		workspace,
		mustWorkflowGit(t, workspace, "rev-parse", "HEAD"),
	)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if docsOnly != original {
		t.Fatalf("pure-prose docs changed code-relevant digest: %s != %s", docsOnly, original)
	}
	writeWorkflowHarnessFile(t, workspace, "docs/requirements.txt", "dependency manifest marker\n")
	mustWorkflowGit(t, workspace, "add", "docs/requirements.txt")
	mustWorkflowGit(t, workspace, "commit", "-qm", "txt path is not assumed prose")
	textHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	textDigest, err := computeCodeRelevantTreeDigest(context.Background(), workspace, textHead)
	if err != nil {
		t.Fatal(err)
	}
	if textDigest == docsOnly {
		t.Fatal(".txt path was excluded as pure prose")
	}

	previous := textDigest
	for _, rel := range []string{
		"internal/feature.go",
		".github/instructions/harness.md",
		"templates/agent.md.tmpl",
		"AGENTS.md",
		"schemas/contract.json",
		"docs/closure/evidence/result.json",
		".backlogit/queue/shipment-manifest.md",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, files[rel]+"changed\n")
		mustWorkflowGit(t, workspace, "add", rel)
		mustWorkflowGit(t, workspace, "commit", "-qm", "code-relevant "+rel)
		current, digestErr := computeCodeRelevantTreeDigest(
			context.Background(),
			workspace,
			mustWorkflowGit(t, workspace, "rev-parse", "HEAD"),
		)
		if digestErr != nil {
			t.Fatalf("%v", digestErr)
		}
		if current == previous {
			t.Fatalf("code-relevant path %s did not change digest %s", rel, current)
		}
		previous = current
	}

	mustWorkflowGit(t, workspace, "update-index", "--chmod=+x", "docs/guide.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "prose executable mode")
	executable, err := computeCodeRelevantTreeDigest(
		context.Background(),
		workspace,
		mustWorkflowGit(t, workspace, "rev-parse", "HEAD"),
	)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if executable == previous {
		t.Fatal("executable prose mode did not change code-relevant digest")
	}
}

func TestWorkflowPrePRTreeSHAReceiptReuseFingerprint(t *testing.T) {
	toolDir := t.TempDir()
	toolName := "runner"
	linterName := "golangci-lint"
	if runtime.GOOS == "windows" {
		toolName += ".exe"
		linterName += ".exe"
	}
	runner := filepath.Join(toolDir, toolName)
	linter := filepath.Join(toolDir, linterName)
	for path, content := range map[string]string{
		runner: "runner-one", linter: "linter-one",
	} {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", toolDir)
	t.Setenv("GOFLAGS", "-trimpath")
	t.Setenv("GOENV", filepath.Join(toolDir, "go.env"))
	if err := os.WriteFile(os.Getenv("GOENV"), []byte("GOPROXY=direct\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	first := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	t.Setenv("ARBITRARY_EXECUTION_INPUT", "one")
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == first {
		t.Fatal("unlisted execution environment variable did not invalidate fingerprint")
	}
	t.Setenv("ARBITRARY_EXECUTION_INPUT", "two")
	arbitraryChanged := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	t.Setenv("SERVICE_TOKEN", "secret-one")
	secretOne := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	t.Setenv("SERVICE_TOKEN", "secret-two")
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == secretOne {
		t.Fatal("hashed secret environment value did not invalidate fingerprint")
	}
	secretDigest := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	if arbitraryChanged == secretDigest {
		t.Fatal("secret environment mutation was not represented in fingerprint")
	}
	t.Setenv("GOFLAGS", "-buildvcs=false")
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == secretDigest {
		t.Fatal("GOFLAGS did not invalidate execution fingerprint")
	}

	goenvChanged := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	if err := os.WriteFile(os.Getenv("GOENV"), []byte("GOPROXY=off---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == goenvChanged {
		t.Fatal("GOENV file bytes did not invalidate execution fingerprint")
	}

	toolInfo, err := os.Stat(runner)
	if err != nil {
		t.Fatal(err)
	}
	toolState := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	if err := os.WriteFile(runner, []byte("runner-two"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(runner, toolInfo.ModTime(), toolInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == toolState {
		t.Fatal("runner bytes did not invalidate execution fingerprint")
	}

	linterState := workflowPrePROSArchToolFingerprint([]string{runner, "test"})
	if err := os.WriteFile(linter, []byte("linter-two"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := workflowPrePROSArchToolFingerprint([]string{runner, "test"}); got == linterState {
		t.Fatal("linter bytes did not invalidate execution fingerprint")
	}
}

func TestWorkflowPrePRExecutionFingerprintIncludesLinuxGuestAndFailsClosed(t *testing.T) {
	originalResolve := resolveWorkflowLinuxGuest
	originalFingerprint := fingerprintWorkflowLinuxGuest
	t.Cleanup(func() {
		resolveWorkflowLinuxGuest = originalResolve
		fingerprintWorkflowLinuxGuest = originalFingerprint
	})

	workspace := t.TempDir()
	guest := &workflowGuestRecorder{}
	resolveCalls := 0
	guestState := strings.Repeat("a", 64)
	resolveWorkflowLinuxGuest = func(
		context.Context, string, preprci.PrePRConfig,
	) (preprci.GuestRunner, error) {
		resolveCalls++
		return guest, nil
	}
	fingerprintWorkflowLinuxGuest = func(
		context.Context, string, preprci.GuestRunner,
	) (string, error) {
		return guestState, nil
	}

	hostFingerprint, noGuest, err := workflowPrePRExecutionFingerprint(
		context.Background(), workspace, []string{"go", "test"}, false, preprci.PrePRConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if noGuest != nil || resolveCalls != 0 {
		t.Fatalf("disabled Linux mode selected guest=%T calls=%d", noGuest, resolveCalls)
	}
	if want := workflowPrePROSArchToolFingerprintForWorkspace(
		workspace, []string{"go", "test"},
	); hostFingerprint != want {
		t.Fatalf("no-Linux fingerprint=%q, want preserved host fingerprint %q", hostFingerprint, want)
	}

	first, selected, err := workflowPrePRExecutionFingerprint(
		context.Background(), workspace, []string{"go", "test"}, true, preprci.PrePRConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if selected != guest || first == hostFingerprint {
		t.Fatalf("Linux fingerprint did not bind selected guest: selected=%T equal-host=%v", selected, first == hostFingerprint)
	}
	guestState = strings.Repeat("b", 64)
	second, _, err := workflowPrePRExecutionFingerprint(
		context.Background(), workspace, []string{"go", "test"}, true, preprci.PrePRConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("selected Linux guest drift did not change combined fingerprint")
	}

	resolveWorkflowLinuxGuest = func(
		context.Context, string, preprci.PrePRConfig,
	) (preprci.GuestRunner, error) {
		return nil, os.ErrNotExist
	}
	if _, _, err := workflowPrePRExecutionFingerprint(
		context.Background(), workspace, []string{"go", "test"}, true, preprci.PrePRConfig{},
	); err == nil {
		t.Fatal("unavailable enabled Linux guest did not fail closed")
	}

	resolveWorkflowLinuxGuest = func(
		context.Context, string, preprci.PrePRConfig,
	) (preprci.GuestRunner, error) {
		return guest, nil
	}
	fingerprintWorkflowLinuxGuest = func(
		context.Context, string, preprci.GuestRunner,
	) (string, error) {
		return "malformed", nil
	}
	if _, _, err := workflowPrePRExecutionFingerprint(
		context.Background(), workspace, []string{"go", "test"}, true, preprci.PrePRConfig{},
	); err == nil {
		t.Fatal("malformed enabled Linux guest fingerprint did not fail closed")
	}
}

func TestWorkflowPrePRTreeSHAReceiptReusePrerequisites(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, true, "",
	); err == nil {
		t.Fatal("rubber-duck override without operator reason was accepted")
	}
	for _, reason := range []string{"tiny", "line\nbreak"} {
		if err := validateWorkflowPrePRReusePrerequisites(
			context.Background(), workspace, true, reason,
		); err == nil {
			t.Fatalf("rubber-duck override with invalid operator reason %q was accepted", reason)
		}
	}
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package changed\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err == nil {
		t.Fatal("dirty code-relevant tree was accepted")
	}
	mustWorkflowGit(t, workspace, "add", "internal/feature.go")
	mustWorkflowGit(t, workspace, "commit", "-qm", "clean tree")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, true, "bounded local override",
	); err != nil {
		t.Fatalf("%v", err)
	}
	writeWorkflowHarnessFile(t, workspace, ".bin/unignored-hidden.go", "package hidden\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err == nil || !strings.Contains(err.Error(), ".bin/unignored-hidden.go") {
		t.Fatalf("untracked source hidden under .bin was not detected: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, ".bin", "unignored-hidden.go")); err != nil {
		t.Fatal(err)
	}

	writeWorkflowHarnessFile(t, workspace, ".gitignore",
		"!/.copilot/\n/.copilot/*\n!/.copilot/kbdb-mcp-shim.cjs\n"+
			".github/copilot/\n.vscode/mcp.json\n.cursor/mcp.json\n.claude/mcp.json\n.worktrees/\n"+
			".gsd/runtime/\n.gsd/cache/\n.gsd/config.yaml\n.proof-scratch/\n.bin/\nbin/\nbuild/\nvendor/\ncache/\n"+
			"node_modules/\n"+
			"ignored.go\nignored.py\nignored.ts\nignored.rs\nignored-tool\nignored.polyglot\n"+
			"ignored-source/\nCargo.lock\ndocs/ignored.md\ndocs/scratch/\n"+
			"**/.*.lock\n"+
			".backlogit/.locks/\n.backlogit/checkpoints/\n.backlogit/hooks_queue.jsonl\n"+
			".backlogit/runtime/\n.backlogit/logs/\n.backlogit/*.db\n"+
			".backlogit/*.db-shm\n.backlogit/*.db-wal\n"+
			".backlogit/stash.jsonl\n.backlogit/queue/*.md\n")
	mustWorkflowGit(t, workspace, "add", ".gitignore")
	mustWorkflowGit(t, workspace, "commit", "-qm", "ignore generated and prose paths")
	const collapsedIgnoredDir = ".bin/reuse-prerequisite/001/"
	writeWorkflowHarnessFile(t, workspace, collapsedIgnoredDir+"artifact.txt", "no code\n")
	mustWorkflowGit(t, workspace, "init", "-q", filepath.FromSlash(collapsedIgnoredDir))
	ignoredOutput, err := workflowGitOutputBytes(
		context.Background(), workspace, append([]string{
			"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--",
		}, workflowIgnoredUntrackedPathspecs()...)...,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignoredOutput), collapsedIgnoredDir) {
		t.Fatalf("fixture did not produce collapsed ignored directory record %q: %q", collapsedIgnoredDir, ignoredOutput)
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("collapsed ignored directory containing no code blocked reuse: %v", err)
	}
	writeWorkflowHarnessFile(
		t,
		workspace,
		".bin/tool",
		"\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00",
	)
	if err := os.Chmod(filepath.Join(workspace, ".bin", "tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeWorkflowHarnessFile(t, workspace, ".bin/config.json", `{"kind":"data"}`+"\n")
	writeWorkflowHarnessFile(t, workspace, ".bin/operator-token", "secret-data\n")
	writeWorkflowHarnessFile(
		t,
		workspace,
		"node_modules/example/index.ts",
		"export const dependency = true\n",
	)
	for _, managedDir := range []string{"bun-cache", "mcp", "mingit", "py", "tmp"} {
		managedDir := managedDir
		t.Run("ManagedBin/"+managedDir, func(t *testing.T) {
			source := ".bin/" + managedDir + "/nested/runtime.go"
			script := ".bin/" + managedDir + "/nested/install.ps1"
			writeWorkflowHarnessFile(t, workspace, source, "package runtime\n")
			writeWorkflowHarnessFile(t, workspace, script, "Write-Output 'managed runtime'\n")
			for _, rel := range []string{".bin/" + managedDir, source, script} {
				if isWorkflowIgnoredSourceSniffPath(rel) {
					t.Fatalf("managed runtime path %s entered source-sniff traversal", rel)
				}
			}
			if err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			); err != nil {
				t.Fatalf("managed runtime directory %s blocked reuse: %v", managedDir, err)
			}
		})
	}
	for _, excluded := range []string{
		".bin/bun-cache/**",
		".bin/mcp/**",
		".bin/mingit/**",
		".bin/py/**",
		".bin/tmp/**",
	} {
		if !slices.Contains(workflowIgnoredUntrackedPathspecs(), ":(glob,exclude)"+excluded) {
			t.Fatalf("managed runtime subtree %s is not excluded from ignored-path enumeration", excluded)
		}
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("binary, package cache, secret, or data hidden under ignored .bin blocked reuse: %v", err)
	}
	for _, fixture := range []struct {
		name    string
		rel     string
		content string
	}{
		{name: "DirectBinGo", rel: ".bin/hidden.go", content: "package hidden\n"},
		{name: "DirectBinInstallScript", rel: ".bin/install.ps1", content: "Write-Output 'operator source'\n"},
		{name: "DirectBinInjectedScript", rel: ".bin/helper", content: "#!/usr/bin/env sh\nexit 0\n"},
		{name: "GenericBin", rel: "bin/hidden.py", content: "print('hidden')\n"},
		{name: "Build", rel: "build/generated.rs", content: "fn main() {}\n"},
		{name: "Vendor", rel: "vendor/hidden.ts", content: "export const hidden = true\n"},
		{name: "Cache", rel: "cache/helper", content: "#!/bin/sh\nexit 0\n"},
		{name: "GSDCache", rel: ".gsd/cache/hidden.go", content: "package hidden\n"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			writeWorkflowHarnessFile(t, workspace, fixture.rel, fixture.content)
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			if err == nil || !strings.Contains(err.Error(), filepath.ToSlash(fixture.rel)) {
				t.Fatalf("source marker hidden in ignored runtime directory was not detected: %v", err)
			}
			if err := os.Remove(filepath.Join(workspace, fixture.rel)); err != nil {
				t.Fatal(err)
			}
		})
	}
	writeWorkflowHarnessFile(t, workspace, "ignored.go", "package ignored\n")
	ignoredLeafErr := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if ignoredLeafErr == nil || !strings.Contains(ignoredLeafErr.Error(), "ignored.go") {
		t.Fatalf("ignored Go leaf beside collapsed directory was not detected: %v", ignoredLeafErr)
	}
	if err := os.Remove(filepath.Join(workspace, "ignored.go")); err != nil {
		t.Fatal(err)
	}
	const collapsedSourceDir = "ignored-source/"
	writeWorkflowHarnessFile(t, workspace, collapsedSourceDir+"feature.go", "package ignored\n")
	mustWorkflowGit(t, workspace, "init", "-q", filepath.FromSlash(collapsedSourceDir))
	ignoredOutput, err = workflowGitOutputBytes(
		context.Background(), workspace, append([]string{
			"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--",
		}, workflowIgnoredUntrackedPathspecs()...)...,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignoredOutput), collapsedSourceDir) {
		t.Fatalf("fixture did not produce collapsed ignored source directory record %q: %q", collapsedSourceDir, ignoredOutput)
	}
	collapsedSourceErr := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if collapsedSourceErr == nil || !strings.Contains(
		collapsedSourceErr.Error(), collapsedSourceDir+"feature.go",
	) {
		t.Fatalf("source under collapsed ignored directory was not detected: %v", collapsedSourceErr)
	}
	if err := os.RemoveAll(filepath.Join(workspace, filepath.FromSlash(collapsedSourceDir))); err != nil {
		t.Fatal(err)
	}
	writeWorkflowHarnessFile(t, workspace, ".gsd/runtime/state.json", "{}\n")
	writeWorkflowHarnessFile(t, workspace, "docs/ignored.md", "# Ignored prose\n")
	writeWorkflowHarnessFile(t, workspace, "docs/scratch/registry.yaml", "runtime: disposable\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/.locks/.163-S.lock", "pid=163\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/.240.001-T.md.lock", "pid=240\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/backlogit.db", "runtime\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/backlogit.db-shm", "runtime\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/backlogit.db-wal", "runtime\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/hooks_queue.jsonl", "{}\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/runtime/hooks/state.json", "{}\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/logs/hooks.log", "runtime\n")
	scratchFilePrefix := ".proof-scratch/" +
		strings.Repeat("runtime-cache-segment-with-long-name/", 20)
	const scratchFixtureFiles = 12
	const scratchExpectedFiles = 5600
	scratchExpectedRecordsBytes := 0
	for i := 0; i < scratchFixtureFiles; i++ {
		rel := fmt.Sprintf("%s%05d-%s.json", scratchFilePrefix, i, strings.Repeat("x", 32))
		writeWorkflowHarnessFile(t, workspace, rel, "{}\n")
	}
	for i := 0; i < scratchExpectedFiles; i++ {
		rel := fmt.Sprintf("%s%05d-%s.json", scratchFilePrefix, i, strings.Repeat("x", 32))
		scratchExpectedRecordsBytes += len(rel) + 1
	}
	if scratchExpectedRecordsBytes <= workflowReadLimit {
		t.Fatalf(
			"conceptual scratch records = %d bytes, want more than output limit %d",
			scratchExpectedRecordsBytes,
			workflowReadLimit,
		)
	}
	const proofScratchExclusion = ":(glob,exclude)**/.proof-scratch/**"
	if !slices.Contains(workflowIgnoredUntrackedPathspecs(), proofScratchExclusion) {
		t.Fatalf("proof scratch subtree is not excluded from ignored-path enumeration")
	}
	ignoredProofScratchOutput, err := workflowGitOutputBytes(
		context.Background(), workspace,
		"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--",
		":(glob).proof-scratch/**", proofScratchExclusion,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(ignoredProofScratchOutput) != 0 {
		t.Fatalf(
			"bounded proof scratch fixture entered ignored-path output: %q",
			ignoredProofScratchOutput,
		)
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("large ignored scratch, runtime, or pure-prose state blocked reuse: %v", err)
	}
	const ignoredDocsScratchProbe = "docs/scratch/test_probe.py"
	writeWorkflowHarnessFile(t, workspace, ignoredDocsScratchProbe, "raise RuntimeError('dirty')\n")
	ignoredDocsScratchErr := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if ignoredDocsScratchErr == nil || !strings.Contains(
		ignoredDocsScratchErr.Error(), ignoredDocsScratchProbe,
	) {
		t.Fatalf(
			"source-like ignored docs scratch file was not detected: %v",
			ignoredDocsScratchErr,
		)
	}
	if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(ignoredDocsScratchProbe))); err != nil {
		t.Fatal(err)
	}
	const ignoredDocsScratchData = "docs/scratch/operator-note"
	writeWorkflowHarnessFile(t, workspace, ignoredDocsScratchData, "plain disposable data\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("non-executable ignored docs scratch data blocked reuse: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(ignoredDocsScratchData))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		path       string
		executable bool
	}{
		{
			name:       "extensionless Unix executable",
			path:       "docs/scratch/operator-tool",
			executable: runtime.GOOS != "windows",
		},
		{name: "Windows executable", path: "docs/scratch/operator-tool.exe"},
		{name: "DOS executable", path: "docs/scratch/operator-tool.com"},
	} {
		t.Run("ignored docs scratch "+tc.name, func(t *testing.T) {
			if tc.name == "extensionless Unix executable" && runtime.GOOS == "windows" {
				t.Skip("Windows does not expose Unix executable permission bits")
			}
			writeWorkflowHarnessFile(t, workspace, tc.path, "not source and no shebang\n")
			if tc.executable {
				if err := os.Chmod(filepath.Join(workspace, filepath.FromSlash(tc.path)), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			if err == nil || !strings.Contains(err.Error(), tc.path) {
				t.Fatalf("ignored executable docs scratch file was not detected: %v", err)
			}
			if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(tc.path))); err != nil {
				t.Fatal(err)
			}
		})
	}
	const trackedDocsScratch = "docs/scratch/registry.yaml"
	mustWorkflowGit(t, workspace, "add", "-f", trackedDocsScratch)
	mustWorkflowGit(t, workspace, "commit", "-qm", "track docs scratch fixture")
	writeWorkflowHarnessFile(t, workspace, trackedDocsScratch, "runtime: tracked\n")
	trackedDocsScratchErr := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if trackedDocsScratchErr == nil || !strings.Contains(
		trackedDocsScratchErr.Error(), trackedDocsScratch,
	) {
		t.Fatalf("tracked docs scratch change was not detected: %v", trackedDocsScratchErr)
	}
	mustWorkflowGit(t, workspace, "checkout", "--", trackedDocsScratch)
	for _, rel := range []string{
		".backlogit/stash.jsonl",
		".backlogit/queue/foreign-task.md",
	} {
		writeWorkflowHarnessFile(
			t, workspace, rel,
			`{"id":"FOREIGN","text":"source change"}`+"\n",
		)
		sourceErr := validateWorkflowPrePRReusePrerequisites(
			context.Background(), workspace, false, "",
		)
		if sourceErr == nil {
			t.Fatalf("ignored untracked backlog source %s was accepted", rel)
		}
		if !strings.Contains(sourceErr.Error(), filepath.ToSlash(rel)) {
			t.Fatalf("ignored backlog source %s was not detected: %v", rel, sourceErr)
		}
		if err := os.Remove(filepath.Join(workspace, rel)); err != nil {
			t.Fatal(err)
		}
	}
	const untrackedCheckpoint = ".backlogit/checkpoints/operator.json"
	writeWorkflowHarnessFile(t, workspace, untrackedCheckpoint, "{}\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("untracked backlog checkpoint JSON blocked reuse: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(untrackedCheckpoint))); err != nil {
		t.Fatal(err)
	}
	const trackedCheckpoint = ".backlogit/checkpoints/tracked.json"
	writeWorkflowHarnessFile(t, workspace, trackedCheckpoint, "{}\n")
	mustWorkflowGit(t, workspace, "add", "-f", trackedCheckpoint)
	mustWorkflowGit(t, workspace, "commit", "-qm", "track checkpoint fixture")
	writeWorkflowHarnessFile(t, workspace, trackedCheckpoint, "{\"state\":\"foreign\"}\n")
	err = validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), trackedCheckpoint) {
		t.Fatalf("tracked checkpoint change was not detected: %v", err)
	}
	mustWorkflowGit(t, workspace, "checkout", "--", trackedCheckpoint)
	for _, tc := range []struct {
		path       string
		content    string
		executable bool
	}{
		{path: "ignored.go", content: "package ignored\n"},
		{path: "ignored.py", content: "print('ignored')\n"},
		{path: "ignored.ts", content: "export const ignored = true\n"},
		{path: "ignored.rs", content: "fn main() {}\n"},
		{path: "ignored-tool", content: "#!/bin/sh\nexit 0\n", executable: true},
		{path: "ignored.polyglot", content: "#!/bin/sh\n\"\"\":\nexit 0\n\":\"\"\"\n"},
		{path: "Cargo.lock", content: "version = 4\n"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			writeWorkflowHarnessFile(t, workspace, tc.path, tc.content)
			if tc.executable {
				if err := os.Chmod(filepath.Join(workspace, tc.path), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				if err := os.Remove(filepath.Join(workspace, tc.path)); err != nil && !os.IsNotExist(err) {
					t.Errorf("remove ignored fixture: %v", err)
				}
			})
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			if err == nil {
				t.Fatal("ignored untracked code-relevant file was accepted")
			}
			if strings.Contains(err.Error(), "exec output exceeds limit") ||
				!strings.Contains(err.Error(), tc.path) {
				t.Fatalf("ignored file was not detected without enumerating scratch: %v", err)
			}
		})
	}
	for _, tc := range []struct {
		name      string
		path      string
		content   string
		wantDirty bool
	}{
		{
			name:    "copilot command history excluded",
			path:    ".copilot/command-history-state.json",
			content: "{}\n",
		},
		{
			name:      "gsd config detected",
			path:      ".gsd/config.yaml",
			content:   "backlog:\n  directory: .backlogit\n",
			wantDirty: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeWorkflowHarnessFile(t, workspace, tc.path, tc.content)
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			switch {
			case tc.wantDirty && err == nil:
				t.Fatal("ignored untracked harness config was accepted")
			case !tc.wantDirty && err != nil:
				t.Fatalf("ignored runtime state blocked reuse: %v", err)
			case tc.wantDirty && !strings.Contains(err.Error(), tc.path):
				t.Fatalf("ignored harness config was not detected without enumerating scratch: %v", err)
			}
			if removeErr := os.Remove(filepath.Join(workspace, tc.path)); removeErr != nil {
				t.Fatal(removeErr)
			}
		})
	}
}

func TestWorkflowPrePRReusePrerequisitesConfiguredCheckpointJSON(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv(backlogroot.OverrideEnv, ".backlog")
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(
		t, workspace, ".gitignore",
		".backlog/checkpoints/\n.backlogit/checkpoints/\n",
	)
	writeWorkflowHarnessFile(t, workspace, ".backlog/queue/257-S.md", "# Shipment\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/other-S.md", "# Other\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	const allowed = ".backlog/checkpoints/checkpoint-20261211-180000.json"
	writeWorkflowHarnessFile(t, workspace, allowed, `{"schema_version":1}`+"\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("configured untracked checkpoint JSON blocked reuse: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(allowed))); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "checkpoint lookalike", path: ".backlog/checkpoints-lookalike/cp.json"},
		{name: "nested checkpoint", path: ".backlog/checkpoints/nested/cp.json"},
		{name: "other extension", path: ".backlog/checkpoints/cp.jsonl"},
		{name: "non-configured backlog root", path: ".backlogit/checkpoints/cp.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeWorkflowHarnessFile(t, workspace, tc.path, "{}\n")
			t.Cleanup(func() {
				_ = os.Remove(filepath.Join(workspace, filepath.FromSlash(tc.path)))
			})
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			if err == nil || !strings.Contains(err.Error(), tc.path) {
				t.Fatalf("checkpoint lookalike was accepted or misidentified: %v", err)
			}
			if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(tc.path))); err != nil {
				t.Fatal(err)
			}
		})
	}

	const prefix = ".backlog/checkpoints/"
	for _, traversal := range []string{
		prefix + "../escape.json",
		prefix + "nested/../escape.json",
	} {
		allowed, err := isWorkflowUntrackedBacklogCheckpointJSON(workspace, prefix, traversal)
		if err == nil || allowed {
			t.Fatalf("traversal checkpoint path %q was accepted: allowed=%t err=%v", traversal, allowed, err)
		}
	}

	const tracked = ".backlog/checkpoints/tracked.json"
	writeWorkflowHarnessFile(t, workspace, tracked, "{}\n")
	mustWorkflowGit(t, workspace, "add", "-f", tracked)
	mustWorkflowGit(t, workspace, "commit", "-qm", "track checkpoint")
	writeWorkflowHarnessFile(t, workspace, tracked, `{"state":"changed"}`+"\n")
	err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), tracked) {
		t.Fatalf("tracked checkpoint modification was accepted: %v", err)
	}
}

func TestWorkflowPrePRReusePrerequisitesRootIgnoredRuntimeArtifacts(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(
		t,
		workspace,
		".gitignore",
		"*.exe\n*.exe~\n*.dll\n*.so\n*.dylib\n*.test\n*.out\n*.zip\n",
	)
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	for _, rel := range []string{
		"gsd.exe",
		"runner.exe~",
		"helper.dll",
		"helper.so",
		"helper.dylib",
		"runner.test",
		"coverage.out",
		"gsd.zip",
	} {
		t.Run(rel, func(t *testing.T) {
			writeWorkflowHarnessFile(t, workspace, rel, "runtime artifact\n")
			t.Cleanup(func() {
				if err := os.Remove(filepath.Join(workspace, rel)); err != nil {
					t.Errorf("remove runtime artifact: %v", err)
				}
			})
			if err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			); err != nil {
				t.Fatalf("root ignored runtime artifact blocked reuse: %v", err)
			}
		})
	}

	t.Run("nested suspicious executable", func(t *testing.T) {
		const rel = "build/tool.exe"
		writeWorkflowHarnessFile(t, workspace, rel, "#!/bin/sh\nexit 0\n")
		t.Cleanup(func() {
			if err := os.RemoveAll(filepath.Join(workspace, "build")); err != nil {
				t.Errorf("remove build fixture: %v", err)
			}
		})
		err := validateWorkflowPrePRReusePrerequisites(
			context.Background(), workspace, false, "",
		)
		if err == nil || !strings.Contains(err.Error(), rel) {
			t.Fatalf("nested suspicious executable was not detected: %v", err)
		}
	})

	t.Run("Backlogit bootstrap binary", func(t *testing.T) {
		const rel = ".backlog/backlogit"
		elf := "\x7fELF\x02\x01\x01\x00"
		writeWorkflowHarnessFile(t, workspace, ".git/info/exclude", "/"+rel+"\n")
		writeWorkflowHarnessFile(t, workspace, rel, elf)
		// An ELF header proves nothing: only a trusted digest exempts the copy.
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err == nil || !strings.Contains(err.Error(), rel) {
			t.Fatalf("an ELF with unknown bytes was exempt: %v", err)
		}
		sum := sha256.Sum256([]byte(elf))
		restore := backlogexec.RegisterCertifiedBuildForTest(backlogexec.CloseCommit, hex.EncodeToString(sum[:]))
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err != nil {
			t.Fatalf("ignored certified Backlogit bootstrap binary blocked reuse: %v", err)
		}
		restore()
		writeWorkflowHarnessFile(t, workspace, rel, "#!/bin/sh\nexit 0\n")
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err == nil || !strings.Contains(err.Error(), rel) {
			t.Fatalf("source at the bootstrap binary path was not detected: %v", err)
		}
		writeWorkflowHarnessFile(t, workspace, rel, "\x7fELF\x02\x01\x01\x00")
		mustWorkflowGit(t, workspace, "add", "-f", rel)
		mustWorkflowGit(t, workspace, "commit", "-qm", "track bootstrap executable")
		writeWorkflowHarnessFile(t, workspace, rel, "\x7fELF\x02\x01\x01\x00changed")
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err == nil || !strings.Contains(err.Error(), rel) {
			t.Fatalf("tracked bootstrap binary modification was not detected: %v", err)
		}
		mustWorkflowGit(t, workspace, "checkout", "--", rel)

		windowsRel := rel + ".exe"
		writeWorkflowHarnessFile(t, workspace, ".git/info/exclude", "/"+rel+"\n/"+windowsRel+"\n")
		custom := "MZ-supported-custom-build"
		writeWorkflowHarnessFile(t, workspace, windowsRel, custom)
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err == nil || !strings.Contains(err.Error(), windowsRel) {
			t.Fatalf("unrecognized Windows bootstrap executable was not detected: %v", err)
		}
		customSum := sha256.Sum256([]byte(custom))
		restore = backlogexec.RegisterCertifiedBuildForTest(backlogexec.CustomWindowsAMD64Commit, hex.EncodeToString(customSum[:]))
		defer restore()
		if err := validateWorkflowPrePRReusePrerequisites(t.Context(), workspace, false, ""); err != nil {
			t.Fatalf("certified custom Windows bootstrap copy blocked reuse: %v", err)
		}
	})

	t.Run("tracked root executable", func(t *testing.T) {
		const rel = "tracked.exe"
		writeWorkflowHarnessFile(t, workspace, rel, "baseline\n")
		mustWorkflowGit(t, workspace, "add", "-f", rel)
		mustWorkflowGit(t, workspace, "commit", "-qm", "track root executable")
		writeWorkflowHarnessFile(t, workspace, rel, "changed\n")
		err := validateWorkflowPrePRReusePrerequisites(
			context.Background(), workspace, false, "",
		)
		if err == nil || err.Error() != "code-relevant working tree is dirty: "+rel {
			t.Fatalf("tracked root executable change was not detected: %v", err)
		}
		mustWorkflowGit(t, workspace, "checkout", "--", rel)
	})
}

func TestWorkflowPrePRReusePrerequisitesIgnoresLocalEnvSecrets(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, ".gitignore", ".env\n.env.*\n")
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	const secret = "OPERATOR_LOCAL_SECRET_MUST_NOT_BE_REPORTED"
	writeWorkflowHarnessFile(t, workspace, ".env.local", "TOKEN="+secret+"\n")
	err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err != nil {
		t.Fatalf("ignored local env secret blocked reuse: %v", err)
	}
	writeWorkflowHarnessFile(t, workspace, "internal/dirty.go", "package dirty\n")
	err = validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil {
		t.Fatal("dirty code was accepted while ignored env secret was present")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), ".env.local") {
		t.Fatalf("ignored local env state entered the error: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, "internal/dirty.go")); err != nil {
		t.Fatal(err)
	}

	writeWorkflowHarnessFile(t, workspace, ".env", "TRACKED=baseline\n")
	mustWorkflowGit(t, workspace, "add", "-f", ".env")
	mustWorkflowGit(t, workspace, "commit", "-qm", "track env fixture")
	writeWorkflowHarnessFile(t, workspace, ".env", "TRACKED=changed\n")
	err = validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || err.Error() != "code-relevant working tree is dirty: .env" {
		t.Fatalf("tracked env change was not detected: %v", err)
	}
}

func TestWorkflowPrePRReusePrerequisitesEditorLocalArtifacts(t *testing.T) {
	for _, tc := range []struct {
		name      string
		path      string
		tracked   bool
		wantDirty bool
	}{
		{
			name:      "tracked code workspace",
			path:      "project.code-workspace",
			tracked:   true,
			wantDirty: true,
		},
		{name: "ignored code workspace", path: "project.code-workspace"},
		{name: "ignored copilot project", path: "project.copilot"},
		{name: "ignored project file", path: "project.prj"},
		{name: "ignored UI project", path: "project.pui"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			mustWorkflowGit(t, workspace, "init", "-q")
			mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
			mustWorkflowGit(t, workspace, "config", "user.name", "Test")
			writeWorkflowHarnessFile(
				t,
				workspace,
				".gitignore",
				"*.code-workspace\n*.copilot\n*.prj\n*.pui\n",
			)
			writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
			if tc.tracked {
				writeWorkflowHarnessFile(t, workspace, tc.path, "baseline\n")
				mustWorkflowGit(t, workspace, "add", ".gitignore", "internal/feature.go")
				mustWorkflowGit(t, workspace, "add", "-f", tc.path)
			} else {
				mustWorkflowGit(t, workspace, "add", ".")
			}
			mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

			writeWorkflowHarnessFile(t, workspace, tc.path, "operator-local change\n")
			err := validateWorkflowPrePRReusePrerequisites(
				context.Background(), workspace, false, "",
			)
			if tc.wantDirty {
				if err == nil || !strings.Contains(err.Error(), tc.path) {
					t.Fatalf("tracked editor-local change was not detected: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ignored editor-local artifact blocked reuse: %v", err)
			}
		})
	}
}

func TestWorkflowPrePRReusePrerequisitesRejectsIgnoredSourceSymlinks(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(
		t,
		workspace,
		".gitignore",
		".proof-scratch/\ndocs/scratch/\n.bin/\nnode_modules/\n.env\n.env.*\n",
	)
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	targetRel := ".proof-scratch/operator-data"
	target := filepath.Join(workspace, filepath.FromSlash(targetRel))
	writeWorkflowHarnessFile(t, workspace, targetRel, "plain data\n")
	createSymlink := func(link string) {
		t.Helper()
		if err := os.Symlink(target, link); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatalf("symlink creation failed on %s: %v", runtime.GOOS, err)
			}
			t.Skipf("symlink creation unavailable on %s: %v", runtime.GOOS, err)
		}
	}
	for _, rel := range []string{"docs/scratch/operator-tool", ".bin/operator-tool"} {
		link := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		createSymlink(link)
		err := validateWorkflowPrePRReusePrerequisites(
			context.Background(), workspace, false, "",
		)
		if err == nil || !strings.Contains(err.Error(), rel) {
			t.Fatalf("ignored source-capable symlink %s was accepted: %v", rel, err)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}

	for _, rel := range []string{"node_modules/operator-cache", ".env.local"} {
		link := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		createSymlink(link)
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("dependency cache or local env symlink blocked reuse: %v", err)
	}
}

func TestWorkflowPrePRTreeSHAReceiptReuseBinding(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	codeTreeDigest, err := computeCodeRelevantTreeDigest(
		context.Background(), workspace, head,
	)
	if err != nil {
		t.Fatal(err)
	}
	receipt := workflowPrePRReceipt{
		SchemaVersion:         "1.0.0",
		ShipmentID:            "249-S",
		HeadSHA:               head,
		CodeTreeDigest:        codeTreeDigest,
		MergeBaseSHA:          head,
		CanonicalRunner:       "go test ./...",
		LinuxCIMode:           "linux-ci-full",
		LinuxCIStatus:         preprci.IsolatedLinuxExecutedPass,
		OSArchToolFingerprint: strings.Repeat("b", 64),
		TaskIDs:               []string{"249.001-T"},
		Passed:                true,
	}
	identity := workflowPrePRReuseIdentity{
		ShipmentID:            "249-S",
		CandidateHeadSHA:      head,
		CodeTreeDigest:        receipt.CodeTreeDigest,
		MergeBaseSHA:          head,
		CanonicalRunner:       receipt.CanonicalRunner,
		LinuxCIMode:           receipt.LinuxCIMode,
		LinuxCIStatus:         receipt.LinuxCIStatus,
		OSArchToolFingerprint: receipt.OSArchToolFingerprint,
	}

	reusable, err := workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if !reusable {
		t.Fatal("matching full execution tuple was not reusable")
	}
	receipt.ZeroEdgeRecoveries = []workflowZeroEdgeFlakeRecovery{{
		Event: "ZERO_EDGE_FLAKE_RECOVERED", Lane: "host",
		Package: "./internal/untouched", RedactedExcerpt: "recovered",
	}}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("unpersisted recovery disposition reused: reusable=%v err=%v", reusable, err)
	}
	receipt.ZeroEdgeRecoveries[0].Disposition = workflowFlakeReviewNotes
	reusable, err = workflowPrePRReceiptReusable(context.Background(), workspace, receipt, identity)
	if err != nil || !reusable {
		t.Fatalf("notes-only recovery required a stash entry: reusable=%v err=%v", reusable, err)
	}
	changedIdentity := identity
	changedIdentity.CodeTreeDigest = strings.Repeat("c", 64)
	reusable, err = workflowPrePRReceiptReusable(context.Background(), workspace, receipt, changedIdentity)
	if err != nil || reusable {
		t.Fatalf("notes-only recovery accepted a changed tree: reusable=%v err=%v", reusable, err)
	}
	receipt.ZeroEdgeRecoveries[0].Disposition = ""
	receipt.DeferredStashID = "A1B2C3D4"
	receipt.DeferredStashFeature = "249-F"
	receipt.ResidualRiskCitation = "P-021 C3 residual risk: zero-edge flake recoveries were deferred to stash A1B2C3D4 for Stage deliberation"
	receipt.DeferredStashLineSHA = ""
	receipt.ZeroEdgeRecoveries[0].StashID = receipt.DeferredStashID
	receipt.ZeroEdgeRecoveries[0].ResidualRiskCitation = receipt.ResidualRiskCitation
	receiptsOnly := receipt.ResidualRiskCitation
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("working-tree-only recovery evidence reused: reusable=%v err=%v", reusable, err)
	}
	stashText := workflowDeferredFlakeCaptureText(workflowDeferredFlakeCaptureRequest{
		ShipmentID: receipt.ShipmentID, FeatureID: "249-F",
		TaskIDs: []string{"249.001-T"}, PRNumber: "N/A", ReviewThreadID: "N/A",
		Head: receipt.HeadSHA, MergeBase: receipt.MergeBaseSHA,
		Recoveries: receipt.ZeroEdgeRecoveries,
	})
	stashLine := []byte(
		`{"id":"A1B2C3D4","text":` + strconv.Quote(stashText) + "}",
	)
	writeWorkflowHarnessFile(
		t, workspace, ".backlogit/stash.jsonl",
		string(stashLine)+"\n",
	)
	lineSum := sha256.Sum256(stashLine)
	receipt.DeferredStashLineSHA = fmt.Sprintf("%x", lineSum[:])
	committedDisposition := receipt
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, committedDisposition, identity,
	)
	if err != nil || reusable {
		t.Fatalf("uncommitted recovery disposition reused: reusable=%v err=%v", reusable, err)
	}
	mustWorkflowGit(t, workspace, "add", ".backlogit/stash.jsonl")
	mustWorkflowGit(t, workspace, "commit", "-qm", "persist flake carry-forward")
	identity.CandidateHeadSHA = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	identity.CodeTreeDigest, err = computeCodeRelevantTreeDigest(
		context.Background(), workspace, identity.CandidateHeadSHA,
	)
	if err != nil {
		t.Fatal(err)
	}
	if identity.CodeTreeDigest == receipt.CodeTreeDigest {
		t.Fatal("committed stash disposition did not change the candidate code-tree digest")
	}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || !reusable {
		t.Fatalf("committed recovery disposition was not reused: reusable=%v err=%v", reusable, err)
	}
	if receipt.ResidualRiskCitation != receiptsOnly ||
		receipt.ZeroEdgeRecoveries[0].StashID != receipt.DeferredStashID ||
		receipt.DeferredStashLineSHA == "" {
		t.Fatal("receipt reuse did not preserve recovery carry-forward fields")
	}
	validDigest := receipt.DeferredStashLineSHA
	receipt.DeferredStashLineSHA = strings.Repeat("0", 64)
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("mismatched committed stash-line digest reused: reusable=%v err=%v", reusable, err)
	}
	receipt.DeferredStashLineSHA = validDigest
	receipt.ZeroEdgeRecoveries[0].Package = "./internal/changed"
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("unparsed stash P-021 evidence reused: reusable=%v err=%v", reusable, err)
	}
	receipt.ZeroEdgeRecoveries[0].Package = "./internal/untouched"
	receipt.ZeroEdgeRecoveries = nil
	receipt.DeferredStashID = ""
	receipt.DeferredStashLineSHA = ""
	receipt.DeferredStashFeature = ""
	receipt.ResidualRiskCitation = ""
	receipt.LinuxCIStatus = preprci.IsolatedLinuxUnavailable
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("Linux-unavailable receipt reused: reusable=%v err=%v", reusable, err)
	}
	receipt = func() workflowPrePRReceipt {
		copy := receipt
		copy.LinuxCIStatus = preprci.IsolatedLinuxExecutedPass
		copy.LinuxCIMode = "linux-ci"
		return copy
	}()
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("Linux full-mode downgrade reused: reusable=%v err=%v", reusable, err)
	}
	receipt.LinuxCIMode = identity.LinuxCIMode
	receipt.SkippedRubber = true
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("rubber-duck downgrade reused: reusable=%v err=%v", reusable, err)
	}
}

func TestWorkflowPrePRReceiptReuseRejectsUnrelatedStashDelta(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	oldLine := `{"id":"OLD","text":"preserve this entry"}`
	writeWorkflowHarnessFile(t, workspace, "owned.go", "package owned\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/stash.jsonl", oldLine+"\n")
	writeWorkflowHarnessFile(
		t, workspace, "docs/obsolete-recovery-note.md",
		"# Obsolete\n\nPure prose to delete.\n",
	)
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "receipt boundary")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	receiptDigest, err := computeCodeRelevantTreeDigest(
		context.Background(), workspace, receiptHead,
	)
	if err != nil {
		t.Fatal(err)
	}
	recovery := workflowZeroEdgeFlakeRecovery{
		Event: "ZERO_EDGE_FLAKE_RECOVERED", Lane: "host",
		Package:         "example.invalid/reuse/internal/untouched",
		RedactedExcerpt: "assertion failed",
	}
	receipt := workflowPrePRReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "255-S", HeadSHA: receiptHead,
		CodeTreeDigest: receiptDigest, MergeBaseSHA: receiptHead,
		CanonicalRunner: "go test ./...", LinuxCIMode: "linux-ci-full",
		LinuxCIStatus:         preprci.IsolatedLinuxExecutedPass,
		OSArchToolFingerprint: strings.Repeat("d", 64),
		TaskIDs:               []string{"255.001-T"},
		Passed:                true,
		DeferredStashID:       "A1B2C3D4",
		DeferredStashFeature:  "247-F",
		ResidualRiskCitation: "P-021 C3 residual risk: zero-edge flake recoveries were deferred " +
			"to stash A1B2C3D4 for Stage deliberation",
		ZeroEdgeRecoveries: []workflowZeroEdgeFlakeRecovery{recovery},
	}
	receipt.ZeroEdgeRecoveries[0].StashID = receipt.DeferredStashID
	receipt.ZeroEdgeRecoveries[0].ResidualRiskCitation = receipt.ResidualRiskCitation
	stashText := workflowDeferredFlakeCaptureText(workflowDeferredFlakeCaptureRequest{
		ShipmentID: receipt.ShipmentID, FeatureID: receipt.DeferredStashFeature,
		TaskIDs: receipt.TaskIDs, PRNumber: "N/A", ReviewThreadID: "N/A",
		Head: receiptHead, MergeBase: receipt.MergeBaseSHA,
		Recoveries: receipt.ZeroEdgeRecoveries,
	})
	recoveryLine := []byte(`{"id":"A1B2C3D4","text":` + strconv.Quote(stashText) + "}")
	receipt.DeferredStashLineSHA = fmt.Sprintf("%x", sha256.Sum256(recoveryLine))
	writeWorkflowHarnessFile(
		t, workspace, ".backlogit/stash.jsonl",
		oldLine+"\n"+string(recoveryLine)+"\n",
	)
	mustWorkflowGit(t, workspace, "add", ".backlogit/stash.jsonl")
	mustWorkflowGit(t, workspace, "commit", "-qm", "add recovery disposition")
	candidateHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	candidateDigest, err := computeCodeRelevantTreeDigest(
		context.Background(), workspace, candidateHead,
	)
	if err != nil {
		t.Fatal(err)
	}
	identity := workflowPrePRReuseIdentity{
		ShipmentID: receipt.ShipmentID, CandidateHeadSHA: candidateHead,
		CodeTreeDigest: candidateDigest, MergeBaseSHA: receipt.MergeBaseSHA,
		CanonicalRunner: receipt.CanonicalRunner, LinuxCIMode: receipt.LinuxCIMode,
		LinuxCIStatus:         receipt.LinuxCIStatus,
		OSArchToolFingerprint: receipt.OSArchToolFingerprint,
	}
	reusable, err := workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || !reusable {
		t.Fatalf("exact recovery-line carry-forward was rejected: reusable=%v err=%v", reusable, err)
	}
	writeWorkflowHarnessFile(t, workspace, "docs/recovery-note.md", "# Recovery\n\nPure prose companion.\n")
	mustWorkflowGit(t, workspace, "add", "docs/recovery-note.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "add pure prose recovery companion")
	identity.CandidateHeadSHA = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	identity.CodeTreeDigest, err = computeCodeRelevantTreeDigest(
		context.Background(), workspace, identity.CandidateHeadSHA,
	)
	if err != nil {
		t.Fatal(err)
	}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || !reusable {
		t.Fatalf("exact stash delta with pure-prose companion rejected: reusable=%v err=%v", reusable, err)
	}
	mustWorkflowGit(t, workspace, "rm", "docs/obsolete-recovery-note.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "delete pure prose recovery companion")
	identity.CandidateHeadSHA = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	identity.CodeTreeDigest, err = computeCodeRelevantTreeDigest(
		context.Background(), workspace, identity.CandidateHeadSHA,
	)
	if err != nil {
		t.Fatal(err)
	}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || !reusable {
		t.Fatalf("exact stash delta with pure-prose deletion rejected: reusable=%v err=%v", reusable, err)
	}
	writeWorkflowHarnessFile(t, workspace, "docs/dependency.txt", "manifest-like code input\n")
	mustWorkflowGit(t, workspace, "add", "docs/dependency.txt")
	mustWorkflowGit(t, workspace, "commit", "-qm", "add code-relevant txt companion")
	identity.CandidateHeadSHA = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	identity.CodeTreeDigest, err = computeCodeRelevantTreeDigest(
		context.Background(), workspace, identity.CandidateHeadSHA,
	)
	if err != nil {
		t.Fatal(err)
	}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("exact stash delta with code-relevant txt companion reused: reusable=%v err=%v", reusable, err)
	}
	writeWorkflowHarnessFile(
		t, workspace, ".backlogit/stash.jsonl",
		`{"id":"OLD","text":"edited after capture"}`+"\n"+string(recoveryLine)+"\n",
	)
	mustWorkflowGit(t, workspace, "add", ".backlogit/stash.jsonl")
	mustWorkflowGit(t, workspace, "commit", "-qm", "mutate unrelated stash entry")
	identity.CandidateHeadSHA = mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	identity.CodeTreeDigest, err = computeCodeRelevantTreeDigest(
		context.Background(), workspace, identity.CandidateHeadSHA,
	)
	if err != nil {
		t.Fatal(err)
	}
	reusable, err = workflowPrePRReceiptReusable(
		context.Background(), workspace, receipt, identity,
	)
	if err != nil || reusable {
		t.Fatalf("unrelated stash mutation was reused: reusable=%v err=%v", reusable, err)
	}
}

func TestWorkflowCompanionPathRequiresPureProseOnEveryExistingSide(t *testing.T) {
	roots := reviewdomain.ReviewProseRootConfig{
		DocsRoot:            "docs",
		DocsClosureRoot:     "docs/closure",
		ClosureEvidenceRoot: "docs/closure/evidence",
	}
	const rel = "docs/recovery.md"
	pure := []byte("# Recovery\n\nPure prose.\n")
	gated := []byte("---\nclosure_status: READY\n---\n\n# Recovery\n")
	tree := func(mode string, blob []byte, exists bool) workflowGitTreeSnapshot {
		snapshot := workflowGitTreeSnapshot{
			Entries: map[string]workflowGitTreeEntry{},
			Blobs:   map[string][]byte{},
		}
		if exists {
			snapshot.Entries[rel] = workflowGitTreeEntry{Mode: mode, Type: "blob"}
			snapshot.Blobs[rel] = append([]byte(nil), blob...)
		}
		return snapshot
	}
	for _, tc := range []struct {
		name         string
		old          workflowGitTreeSnapshot
		candidate    workflowGitTreeSnapshot
		wantEligible bool
	}{
		{
			name:         "addition",
			old:          tree("100644", nil, false),
			candidate:    tree("100644", pure, true),
			wantEligible: true,
		},
		{
			name:         "removal",
			old:          tree("100644", pure, true),
			candidate:    tree("100644", nil, false),
			wantEligible: true,
		},
		{
			name:         "modification",
			old:          tree("100644", pure, true),
			candidate:    tree("100644", []byte("# Recovery\n\nUpdated.\n"), true),
			wantEligible: true,
		},
		{
			name:      "old frontmatter",
			old:       tree("100644", gated, true),
			candidate: tree("100644", pure, true),
		},
		{
			name:      "new frontmatter",
			old:       tree("100644", pure, true),
			candidate: tree("100644", gated, true),
		},
		{
			name:      "old executable mode",
			old:       tree("100755", pure, true),
			candidate: tree("100644", pure, true),
		},
		{
			name:      "new symlink mode",
			old:       tree("100644", pure, true),
			candidate: tree("120000", pure, true),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eligible := workflowCompanionPathPureProseOnExistingSides(
				roots, rel, tc.old, tc.candidate,
			)
			if eligible != tc.wantEligible {
				t.Fatalf("eligible=%v want %v", eligible, tc.wantEligible)
			}
		})
	}
}

func TestWorkflowCodeTreeDigestTracksGateReadFrontmatter(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	closure := "---\nclosure_status: READY\ncompaction_status: done\nconditions: []\n---\n\n# Closure\n\nReady.\n"
	writeWorkflowHarnessFile(t, workspace, "docs/closure/255-S.md", closure)
	writeWorkflowHarnessFile(t, workspace, "docs/notes.md", "# Notes\n\nFirst.\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	before, err := computeCodeRelevantTreeDigest(context.Background(), workspace, head)
	if err != nil {
		t.Fatal(err)
	}
	writeWorkflowHarnessFile(
		t, workspace, "docs/notes.md",
		"# Notes\n\nPure prose changed.\n",
	)
	mustWorkflowGit(t, workspace, "add", "docs/notes.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "prose-only")
	proseHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	afterProse, err := computeCodeRelevantTreeDigest(context.Background(), workspace, proseHead)
	if err != nil {
		t.Fatal(err)
	}
	if afterProse != before {
		t.Fatal("ordinary prose changed the code-tree digest")
	}
	writeWorkflowHarnessFile(
		t, workspace, "docs/closure/255-S.md",
		strings.Replace(closure, "closure_status: READY", "closure_status: BLOCKED", 1),
	)
	mustWorkflowGit(t, workspace, "add", "docs/closure/255-S.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "change closure gate input")
	gateHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	afterGate, err := computeCodeRelevantTreeDigest(context.Background(), workspace, gateHead)
	if err != nil {
		t.Fatal(err)
	}
	if afterGate == before {
		t.Fatal("closure gate-read frontmatter did not change the code-tree digest")
	}
	writeWorkflowHarnessFile(
		t, workspace, "docs/closure/255-S.md",
		strings.Replace(closure, "closure_status: READY", "closure_status: READY_WITH_CONDITIONS", 1),
	)
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err == nil || !strings.Contains(err.Error(), "docs/closure/255-S.md") {
		t.Fatalf("dirty closure gate-read frontmatter was accepted: %v", err)
	}
}

func TestWorkflowPrePRRuntimeExclusionsUseResolvedBacklogRoot(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(
		t, workspace, ".gitignore",
		".backlog/*.db\n.backlog/*.db-shm\n.backlog/*.db-wal\n.backlog/hooks_queue.jsonl\n.backlog/runtime/\n.backlog/logs/\n.backlog/.locks/\n",
	)
	writeWorkflowHarnessFile(t, workspace, ".backlog/queue/255-S.md", "# Shipment\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "backlog fixture")
	for _, rel := range []string{
		".backlog/backlogit.db",
		".backlog/backlogit.db-shm",
		".backlog/backlogit.db-wal",
		".backlog/hooks_queue.jsonl",
		".backlog/runtime/hook.json",
		".backlog/logs/hook.log",
		".backlog/.locks/255-S.lock",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, "runtime\n")
	}
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf(".backlog runtime state blocked reuse: %v", err)
	}
	writeWorkflowHarnessFile(t, workspace, ".backlog/hidden.go", "package hidden\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err == nil || !strings.Contains(err.Error(), ".backlog/hidden.go") {
		t.Fatalf("source artifact under .backlog was hidden by runtime exclusions: %v", err)
	}
}

func TestWorkflowPrePRTreeSHAReceiptReuseFastHygiene(t *testing.T) {
	workspace := t.TempDir()
	original := runWorkflowVerifyWorkspaceFunc
	verifyCalls := 0
	verifyExit := 0
	runWorkflowVerifyWorkspaceFunc = func(_ context.Context, args []string, stdout, stderr io.Writer) int {
		verifyCalls++
		want := []string{"--workspace", workspace, "--json"}
		if !slices.Equal(args, want) {
			t.Fatalf("verify-workspace args = %q, want %q", args, want)
		}
		if verifyExit != 0 {
			_, _ = io.WriteString(stderr, strings.Repeat("verify failure detail ", 2000))
		}
		return verifyExit
	}
	t.Cleanup(func() { runWorkflowVerifyWorkspaceFunc = original })

	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "README.md", "# Baseline missing EOF newline")
	writeWorkflowHarnessFile(t, workspace, "docs/deleted.txt", "delete me\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	mergeBase := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	writeWorkflowHarnessFile(t, workspace, "docs/changed.md", "# Valid change\n")
	if err := os.Remove(filepath.Join(workspace, "docs", "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "valid markdown change")
	paths, err := workflowPrePRFastHygienePaths(
		context.Background(), workspace, mergeBase, "HEAD",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"docs/changed.md"}) {
		t.Fatalf("fast hygiene paths = %q, want changed non-deleted path only", paths)
	}
	if err := runWorkflowPrePRFastHygiene(
		context.Background(), workspace, "HEAD", mergeBase,
	); err != nil {
		t.Fatalf("%v", err)
	}
	if verifyCalls != 1 {
		t.Fatalf("verify-workspace calls = %d, want 1", verifyCalls)
	}

	verifyExit = 1
	err = runWorkflowPrePRFastHygiene(
		context.Background(), workspace, "HEAD", mergeBase,
	)
	if err == nil || !strings.Contains(err.Error(), "verify-workspace failed (exit 1)") {
		t.Fatalf("verify-workspace failure did not block hygiene: %v", err)
	}
	if len(err.Error()) > workflowVerifyWorkspaceOutputLimit+256 {
		t.Fatalf("verify-workspace failure output was not bounded: %d bytes", len(err.Error()))
	}
	verifyExit = 0

	writeWorkflowHarnessFile(t, workspace, "docs/bad-eof.txt", "missing EOF newline")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "invalid line ending change")
	err = runWorkflowPrePRFastHygiene(
		context.Background(), workspace, "HEAD", mergeBase,
	)
	if err == nil || !strings.Contains(err.Error(), "missing_eof_newline=1") {
		t.Fatalf("changed missing-EOF file did not block hygiene: %v", err)
	}

	writeWorkflowHarnessFile(t, workspace, "docs/bad-eof.txt", "fixed EOF newline\n")
	writeWorkflowHarnessFile(t, workspace, "docs/changed.md", "# First\n\n# Changed markdown defect\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "invalid markdown change")
	if err := runWorkflowPrePRFastHygiene(
		context.Background(), workspace, "HEAD", mergeBase,
	); err == nil {
		t.Fatal("changed Markdown was not examined by fast hygiene")
	}
	if verifyCalls != 4 {
		t.Fatalf("verify-workspace calls = %d, want 4", verifyCalls)
	}
}

func stubWorkflowPrePRVerifyWorkspace(t *testing.T) {
	t.Helper()
	original := runWorkflowVerifyWorkspaceFunc
	runWorkflowVerifyWorkspaceFunc = func(context.Context, []string, io.Writer, io.Writer) int { return 0 }
	t.Cleanup(func() { runWorkflowVerifyWorkspaceFunc = original })
}

func writeWorkflowHarnessFile(t *testing.T, workspace, rel, content string) {
	t.Helper()
	target := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func installWorkflowBacklogitConfig(t *testing.T, workspace string) {
	t.Helper()
	writeWorkflowHarnessFile(t, workspace, ".gsd/backlog-registry.yaml", "tool_name: backlogit\ncli:\n  binary: .bin/test-backlogit.exe\n")
	writeWorkflowHarnessFile(t, workspace, ".bin/test-backlogit.exe", "test engine")
	gitDir := filepath.Join(workspace, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		exclude := filepath.Join(gitDir, "info", "exclude")
		file, err := os.OpenFile(exclude, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteString("\n.gsd/backlog-registry.yaml\n.bin/test-backlogit.exe\n"); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkflowPrePRReceiptFreshnessAcceptsAncestorWithUnchangedOwnedPaths(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "owned"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "internal", "owned", "feature.go"), []byte("package owned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "receipt head")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	digest, err := ComputeOwnedPathsDigest(workspace, receiptHead, []string{"internal/owned/feature.go"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "unrelated.txt"), []byte("later commit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "unrelated follow-up")
	candidateHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	task := workflowTaskReceipt{
		Passed: true, ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: digest,
	}
	duck := workflowRubberDuckReceipt{
		Verdict: "PASS", ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: digest,
	}
	if !workflowTaskReceiptFresh(context.Background(), workspace, task, "249-S", "242.001-T", candidateHead, digest) {
		t.Fatal("task receipt at ancestor head was rejected despite unchanged owned paths")
	}
	if !workflowRubberDuckReceiptFresh(context.Background(), workspace, duck, "249-S", "242.001-T", candidateHead, digest) {
		t.Fatal("rubber-duck receipt at ancestor head was rejected despite unchanged owned paths")
	}
}

func TestWorkflowPrePRReceiptFreshnessRejectsOwnedDriftAndNonAncestor(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(workspace, "owned.go"), []byte("package owned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "receipt head")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	receiptDigest, err := ComputeOwnedPathsDigest(workspace, receiptHead, []string{"owned.go"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "owned.go"), []byte("package changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "commit", "-am", "owned drift")
	candidateHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	candidateDigest, err := ComputeOwnedPathsDigest(workspace, candidateHead, []string{"owned.go"})
	if err != nil {
		t.Fatal(err)
	}

	task := workflowTaskReceipt{
		Passed: true, ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: receiptDigest,
	}
	duck := workflowRubberDuckReceipt{
		Verdict: "PASS", ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: receiptDigest,
	}
	if workflowTaskReceiptFresh(context.Background(), workspace, task, "249-S", "242.001-T", candidateHead, candidateDigest) {
		t.Fatal("task receipt was accepted after owned-path drift")
	}
	if workflowRubberDuckReceiptFresh(context.Background(), workspace, duck, "249-S", "242.001-T", candidateHead, candidateDigest) {
		t.Fatal("rubber-duck receipt was accepted after owned-path drift")
	}

	task.OwnedPathsDigest = candidateDigest
	duck.OwnedPathsDigest = candidateDigest
	task.HeadSHA = strings.Repeat("f", 40)
	duck.HeadSHA = strings.Repeat("f", 40)
	if workflowTaskReceiptFresh(context.Background(), workspace, task, "249-S", "242.001-T", candidateHead, candidateDigest) {
		t.Fatal("task receipt with a non-ancestor head was accepted")
	}
	if workflowRubberDuckReceiptFresh(context.Background(), workspace, duck, "249-S", "242.001-T", candidateHead, candidateDigest) {
		t.Fatal("rubber-duck receipt with a non-ancestor head was accepted")
	}
}

func TestWorkflowPrePRReusePrerequisitesAttestedRuntimeCannotMaskIgnoredSource(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(
		t,
		workspace,
		".gitignore",
		".copilot/\n.worktrees/\n.proof-scratch/\n.backlogit/runtime/\n.gsd/runtime/\nignored-source/\nbuild/\n",
	)
	writeWorkflowHarnessFile(t, workspace, "internal/feature.go", "package feature\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")

	writeWorkflowHarnessFile(t, workspace, ".copilot/agent.go", "package agent\n")
	writeWorkflowHarnessFile(t, workspace, ".worktrees/probe.go", "package probe\n")
	writeWorkflowHarnessFile(t, workspace, ".proof-scratch/proof.go", "package proof\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/runtime/cache.go", "package cache\n")
	writeWorkflowHarnessFile(t, workspace, ".gsd/runtime/cache.go", "package cache\n")
	if err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	); err != nil {
		t.Fatalf("attested disposable runtime roots blocked reuse: %v", err)
	}

	writeWorkflowHarnessFile(t, workspace, "ignored-source/feature.go", "package ignored\n")
	err := validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), "ignored-source/feature.go") {
		t.Fatalf("ordinary ignored source was masked by attested runtime roots: %v", err)
	}
	if strings.Contains(err.Error(), ".proof-scratch") {
		t.Fatalf("attested proof state entered source error: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(workspace, "ignored-source")); err != nil {
		t.Fatal(err)
	}

	writeWorkflowHarnessFile(t, workspace, "build/generated.go", "package generated\n")
	err = validateWorkflowPrePRReusePrerequisites(
		context.Background(), workspace, false, "",
	)
	if err == nil || !strings.Contains(err.Error(), "build/generated.go") {
		t.Fatalf("sniffed runtime-output source was masked by attested roots: %v", err)
	}
}

func TestWorkflowPrePRAcceptsEarlierReceiptsAndRejectsLaterOwnedDrift(t *testing.T) {
	stubWorkflowPrePRVerifyWorkspace(t)
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	for rel, content := range map[string]string{
		".gitignore": "ignored-reuse-mutation\ndocs/scratch/\n",
		"go.mod":     "module example.invalid/prepr\n\ngo 1.23\n",
		"owned.go":   "package prepr\n",
		".backlogit/queue/249-S.md": `---
id: 249-S
artifact_type: shipment
status: active
custom_fields:
  items:
    - 242.001-T
---
`,
		".backlogit/queue/242.001-T.md": `---
id: 242.001-T
artifact_type: task
status: active
---

## File Budget

- owned.go
`,
	} {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "receipt boundary")
	receiptHead := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	mustWorkflowGit(t, workspace, "branch", "main", receiptHead)
	digest, err := ComputeOwnedPathsDigest(workspace, receiptHead, []string{"owned.go"})
	if err != nil {
		t.Fatal(err)
	}
	taskReceipt := workflowTaskReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: digest, Passed: true, Executed: true,
	}
	duckReceipt := workflowRubberDuckReceipt{
		SchemaVersion: "1.0.0", ShipmentID: "249-S", TaskID: "242.001-T",
		HeadSHA: receiptHead, OwnedPathsDigest: digest, Verdict: "PASS",
	}
	if err := writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "tasks", "242.001-T.json"), taskReceipt); err != nil {
		t.Fatal(err)
	}
	if err := writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "rubber-duck", "242.001-T.json"), duckReceipt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("unrelated later commit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", "notes.txt")
	mustWorkflowGit(t, workspace, "commit", "-qm", "unrelated follow-up")

	var stdout, stderr strings.Builder
	rc := Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("multi-commit pre-pr rejected valid ancestor receipts: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}

	writeWorkflowHarnessFile(t, workspace, "docs/closure/249-S.md", "# Closure\n")
	writeWorkflowHarnessFile(t, workspace, ".backlogit/stash.jsonl", "{\"id\":\"observation\"}\n")
	mustWorkflowGit(t, workspace, "add", "docs/closure/249-S.md", ".backlogit/stash.jsonl")
	mustWorkflowGit(t, workspace, "commit", "-qm", "operational evidence")

	previousImpactProvider := newWorkflowPrePRImpactProvider
	impactCalls := 0
	newWorkflowPrePRImpactProvider = func() reviewdomain.ImpactProvider {
		impactCalls++
		return &workflowImpactRecorder{}
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	newWorkflowPrePRImpactProvider = previousImpactProvider
	if rc != 0 || !strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("matching receipt did not reuse cleanly: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if impactCalls != 0 {
		t.Fatalf("matching receipt initialized impact graph %d times", impactCalls)
	}

	previousVerify := runWorkflowVerifyWorkspaceFunc
	runWorkflowVerifyWorkspaceFunc = func(_ context.Context, args []string, stdout, stderr io.Writer) int {
		writeWorkflowHarnessFile(t, workspace, "ignored-reuse-mutation", "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(workspace, "ignored-reuse-mutation"), 0o755); err != nil {
			t.Fatal(err)
		}
		return 0
	}
	t.Cleanup(func() { runWorkflowVerifyWorkspaceFunc = previousVerify })
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "pre-PR reuse final clean-tree recheck") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("mutation after first prerequisite check emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if err := os.Remove(filepath.Join(workspace, "ignored-reuse-mutation")); err != nil {
		t.Fatal(err)
	}
	runWorkflowVerifyWorkspaceFunc = previousVerify

	previousGoFlags, hadGoFlags := os.LookupEnv("GOFLAGS")
	runWorkflowVerifyWorkspaceFunc = func(_ context.Context, args []string, stdout, stderr io.Writer) int {
		if err := os.Setenv("GOFLAGS", "-buildvcs=false -reuse-mutation=1"); err != nil {
			t.Fatal(err)
		}
		return 0
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "candidate identity changed") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("fingerprint mutation after identity resolution emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if hadGoFlags {
		if err := os.Setenv("GOFLAGS", previousGoFlags); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Unsetenv("GOFLAGS"); err != nil {
		t.Fatal(err)
	}
	runWorkflowVerifyWorkspaceFunc = previousVerify

	previousRaceHook := workflowPrePRFinalReuseRaceHook
	hookCalled := false
	workflowPrePRFinalReuseRaceHook = func() {
		hookCalled = true
		writeWorkflowHarnessFile(t, workspace, "docs/scratch/final-hook-tool.exe", "no shebang\n")
	}
	t.Cleanup(func() { workflowPrePRFinalReuseRaceHook = previousRaceHook })
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if !hookCalled {
		t.Fatalf("final reuse race hook was not reached: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if rc == 0 || !strings.Contains(stderr.String(), "pre-PR reuse final clean-tree recheck") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("final clean-tree race emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if err := os.Remove(filepath.Join(workspace, "docs", "scratch", "final-hook-tool.exe")); err != nil {
		t.Fatal(err)
	}

	workflowPrePRFinalReuseRaceHook = func() {}
	previousFingerprint := workflowExecutionFingerprint
	t.Cleanup(func() { workflowExecutionFingerprint = previousFingerprint })
	fingerprintCalls := 0
	workflowExecutionFingerprint = func(
		ctx context.Context,
		fingerprintWorkspace string,
		argv []string,
		linuxEnabled bool,
		cfg preprci.PrePRConfig,
	) (string, preprci.GuestRunner, error) {
		fingerprint, guest, err := previousFingerprint(
			ctx, fingerprintWorkspace, argv, linuxEnabled, cfg,
		)
		fingerprintCalls++
		if err == nil && fingerprintCalls == 2 {
			writeWorkflowHarnessFile(
				t, workspace, "docs/scratch/fingerprint-generated.go", "package generated\n",
			)
		}
		return fingerprint, guest, err
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	workflowExecutionFingerprint = previousFingerprint
	if rc == 0 || !strings.Contains(stderr.String(), "pre-PR reuse final clean-tree recheck") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("fingerprint-created ignored source emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if err := os.Remove(filepath.Join(workspace, "docs", "scratch", "fingerprint-generated.go")); err != nil {
		t.Fatal(err)
	}

	previousGoFlags, hadGoFlags = os.LookupEnv("GOFLAGS")
	workflowPrePRFinalReuseRaceHook = func() {
		if err := os.Setenv("GOFLAGS", "-buildvcs=false -final-reuse-mutation=1"); err != nil {
			t.Fatal(err)
		}
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "candidate identity changed") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("final fingerprint race emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if hadGoFlags {
		if err := os.Setenv("GOFLAGS", previousGoFlags); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Unsetenv("GOFLAGS"); err != nil {
		t.Fatal(err)
	}

	workflowPrePRFinalReuseRaceHook = func() {
		writeWorkflowHarnessFile(t, workspace, "race-hook.md", "# Race hook\n")
		mustWorkflowGit(t, workspace, "add", "race-hook.md")
		mustWorkflowGit(t, workspace, "commit", "-qm", "final identity race")
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "candidate identity changed") ||
		strings.Contains(stdout.String(), "PRE_PR_RECEIPT_REUSED") {
		t.Fatalf("final identity race emitted reuse: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	workflowPrePRFinalReuseRaceHook = previousRaceHook

	if err := os.WriteFile(filepath.Join(workspace, "owned.go"), []byte("package changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "commit", "-am", "owned-path drift")
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"workflow", "pre-pr", "--workspace", workspace, "--shipment", "249-S", "--json"}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "task receipt lineage") {
		t.Fatalf("pre-pr accepted owned-path drift: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
}

func TestWorkflowCompositeRejectsShellRunner(t *testing.T) {
	_, err := parseWorkflowRunner(`sh -c "go test ./..."`)
	if err == nil {
		t.Fatal("shell runner unexpectedly accepted")
	}
}

func TestWorkflowRunnerAllowsConfiguredExecutables(t *testing.T) {
	for _, command := range []string{
		"go test ./...",
		"python -m pytest",
		"pytest -q",
		"npm test -- --runInBand",
		"pnpm test",
		"yarn test",
		"bun test",
		"cargo test",
		"dotnet test",
		"mvn test",
		"gradle test",
		"gradlew test",
	} {
		argv, err := parseWorkflowRunner(command)
		if err != nil {
			t.Errorf("parseWorkflowRunner(%q): %v", command, err)
			continue
		}
		if strings.Join(argv, " ") != command {
			t.Errorf("canonical runner = %q, want %q", strings.Join(argv, " "), command)
		}
	}
}

func TestWorkflowPrePRRunnerMatchesConfiguredPythonAndNPMCommands(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
	}{
		{name: "python", command: `python -m pytest`},
		{name: "npm", command: `npm test -- --runInBand`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			profile := filepath.Join(workspace, ".gsd", "workspace-profile.yaml")
			if err := os.MkdirAll(filepath.Dir(profile), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(profile, []byte("test:\n  command: \""+tc.command+"\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			argv, err := workflowPrePRRunner(workspace, tc.command, true)
			if err != nil {
				t.Fatalf("configured runner rejected: %v", err)
			}
			if strings.Join(argv, " ") != tc.command {
				t.Fatalf("runner = %q, want %q", strings.Join(argv, " "), tc.command)
			}
			if _, err := workflowPrePRRunner(workspace, "go test ./...", true); err == nil {
				t.Fatal("runner that differs from configured argv was accepted")
			}
		})
	}
}

func TestWorkflowPrePRRunnerRejectsShellEvalNoOpAndFilteredCommands(t *testing.T) {
	for _, command := range []string{
		`sh -c "go test ./..."`,
		`python -c "import pytest; raise SystemExit(pytest.main())"`,
		`go test ./... -run ^$`,
		`python -m pytest -k impossible`,
		`npm test -- --listTests`,
		`npm test -- --runTestsByPath src/only.test.js`,
	} {
		t.Run(command, func(t *testing.T) {
			argv, err := parseWorkflowRunner(command)
			if err == nil {
				err = validateWorkflowFullSuiteRunner(argv)
			}
			if err == nil {
				t.Fatalf("unsafe runner %q was accepted as full-suite attestation", command)
			}
		})
	}
}

func TestWorkflowGoTestFailFastEnabled(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		want bool
	}{
		{arg: "-failfast", want: true},
		{arg: "-failfast=1", want: true},
		{arg: "-failfast=t", want: true},
		{arg: "-failfast=T", want: true},
		{arg: "-failfast=TRUE", want: true},
		{arg: "-failfast=true", want: true},
		{arg: "-failfast=True", want: true},
		{arg: "-test.failfast", want: true},
		{arg: "-test.failfast=true", want: true},
		{arg: "-test.failfast=false", want: false},
		{arg: "-failfast=false", want: false},
		{arg: "-failfast=invalid", want: false},
		{arg: "-run=failfast", want: false},
	} {
		t.Run(tc.arg, func(t *testing.T) {
			if got := workflowGoTestFailFastEnabled(
				[]string{"go", "test", tc.arg, "./..."},
			); got != tc.want {
				t.Fatalf("workflowGoTestFailFastEnabled(%q)=%v, want %v", tc.arg, got, tc.want)
			}
		})
	}
}

func TestWorkflowEffectiveGoTestFailFastEnabled(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		env  []string
		want bool
	}{
		{
			name: "later_command_line_true",
			argv: []string{"go", "test", "-failfast=false", "-failfast=True", "./..."},
			want: true,
		},
		{
			name: "later_command_line_false",
			argv: []string{"go", "test", "-failfast=True", "-failfast=false", "./..."},
		},
		{
			name: "environment_enables",
			argv: []string{"go", "test", "./..."},
			env:  []string{"GOFLAGS=-failfast"},
			want: true,
		},
		{
			name: "command_line_disables_environment",
			argv: []string{"go", "test", "-failfast=false", "./..."},
			env:  []string{"GOFLAGS=-failfast"},
		},
		{
			name: "command_line_test_false_disables_environment",
			argv: []string{"go", "test", "-test.failfast=false", "./..."},
			env:  []string{"GOFLAGS=-test.failfast"},
		},
		{
			name: "command_line_enables_environment",
			argv: []string{"go", "test", "-failfast", "./..."},
			env:  []string{"GOFLAGS=-failfast=false"},
			want: true,
		},
		{
			name: "test_binary_flag_does_not_override",
			argv: []string{"go", "test", "./...", "-args", "-failfast=false"},
			env:  []string{"GOFLAGS=-failfast"},
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowEffectiveGoTestFailFastEnabled(tc.argv, tc.env); got != tc.want {
				t.Fatalf("effective failfast=%v want %v", got, tc.want)
			}
		})
	}
}

func TestWorkflowGoTestRunSelectorBeforeArgs(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		want bool
	}{
		{
			name: "separate flag before args",
			argv: []string{"go", "test", "-run", "phase2", "./..."},
			want: true,
		},
		{
			name: "joined flag before args",
			argv: []string{"go", "test", "-run=phase2", "./..."},
			want: true,
		},
		{
			name: "separate test binary flag after args",
			argv: []string{"go", "test", "./...", "-args", "-run", "custom"},
		},
		{
			name: "joined test binary flag after args",
			argv: []string{"go", "test", "./...", "-args", "-run=custom"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowGoTestRunSelectorBeforeArgs(tc.argv); got != tc.want {
				t.Fatalf("workflowGoTestRunSelectorBeforeArgs(%q)=%v, want %v", tc.argv, got, tc.want)
			}
		})
	}
}

func TestWorkflowZeroEdgeFlakeRetry(t *testing.T) {
	target := preprci.AdapterTarget{
		AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod",
	}
	t.Run("NonAdmissibleFailuresReturnOriginalExecution", func(t *testing.T) {
		phase2ExecErr := fmt.Errorf("phase 2 execution unavailable")
		for _, tc := range []struct {
			name             string
			argv             []string
			failedPackages   []string
			zeroEdgePackages []string
			execErr          error
		}{
			{
				name:             "Phase2Failure",
				argv:             []string{"go", "test", "-json", "-p", "1", "-count=1", "-run", "serialized", "./..."},
				failedPackages:   []string{"example.invalid/untouched"},
				zeroEdgePackages: []string{"./internal/untouched"},
			},
			{
				name:             "Phase2ExecutionError",
				argv:             []string{"go", "test", "-json", "-run=serialized", "./..."},
				failedPackages:   []string{"example.invalid/untouched"},
				zeroEdgePackages: []string{"./internal/untouched"},
				execErr:          phase2ExecErr,
			},
			{
				name:             "MultiplePhase1Packages",
				argv:             []string{"go", "test", "-json", "-skip", "serialized", "./..."},
				failedPackages:   []string{"example.invalid/one", "example.invalid/two"},
				zeroEdgePackages: []string{"./internal/one", "./internal/two"},
			},
			{
				name:             "ImpactedPhase1Package",
				argv:             []string{"go", "test", "-json", "-skip", "serialized", "./..."},
				failedPackages:   []string{"example.invalid/changed"},
				zeroEdgePackages: []string{"./internal/untouched"},
			},
			{
				name:             "FailFastCanOmitPackages",
				argv:             []string{"go", "test", "-failfast", "-json", "-skip", "serialized", "./..."},
				failedPackages:   []string{"example.invalid/untouched"},
				zeroEdgePackages: []string{"./internal/untouched"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var stdout strings.Builder
				for _, pkg := range tc.failedPackages {
					fmt.Fprintf(
						&stdout,
						"{\"Action\":\"fail\",\"Package\":%q}\n",
						pkg,
					)
				}
				want := procexec.ExecResult{
					ExitCode: 1,
					Stdout:   []byte(stdout.String()),
					Stderr:   []byte("original phase diagnostics"),
				}
				calls := 0
				runner := workflowGuestFunc(func(
					_ context.Context,
					_ preprci.GuestExecSpec,
				) (procexec.ExecResult, error) {
					calls++
					return want, tc.execErr
				})
				recovering := &workflowZeroEdgeRecoveringGuestRunner{
					delegate:         runner,
					lane:             workflowZeroEdgeFlakeLane{Name: "host", Runner: runner, Target: target},
					zeroEdgePackages: tc.zeroEdgePackages,
					zeroDiffPackages: tc.failedPackages,
				}

				got, err := recovering.Exec(
					context.Background(),
					preprci.GuestExecSpec{Argv: tc.argv},
				)
				if err != tc.execErr {
					t.Fatalf("execution error changed: got=%v want=%v", err, tc.execErr)
				}
				if calls != 1 {
					t.Fatalf("non-admissible failure executed %d commands, want 1", calls)
				}
				if got.ExitCode != want.ExitCode ||
					!slices.Equal(got.Stdout, want.Stdout) ||
					!slices.Equal(got.Stderr, want.Stderr) {
					t.Fatalf("execution result was not preserved: got=%#v want=%#v", got, want)
				}
				if recovering.recovered {
					t.Fatal("non-admissible failure was marked recovered")
				}
			})
		}
	})

	request := func(marker, pkg, lane string, runner preprci.GuestRunner) workflowZeroEdgeFlakeRetryRequest {
		return workflowZeroEdgeFlakeRetryRequest{
			Marker:           marker,
			Workspace:        "workspace",
			MergeBase:        "base",
			Head:             "head",
			FailedPackage:    pkg,
			FailureSummary:   preprci.GoTestFailureSummary{FailedPackages: []string{pkg}},
			ZeroEdgePackages: []string{pkg},
			ZeroDiffPackages: []string{pkg},
			Lane: workflowZeroEdgeFlakeLane{
				Name: lane, Runner: runner, Target: target,
				CheckRequest: preprci.CheckRequest{WorkspaceRoot: "workspace"},
				Flags:        []string{"-race"},
			},
		}
	}

	for _, tc := range []struct {
		name string
		lane string
	}{
		{name: "HostSameLaneMatchingFlags", lane: "host"},
		{name: "WSLGuestSameLaneMatchingFlags", lane: "wsl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marker := "R11-ZERO-EDGE:" + tc.name
			runner := &workflowGuestRecorder{}
			other := &workflowGuestRecorder{}
			req := request(marker, "./internal/untouched", tc.lane, runner)
			requireWorkflowProductionStubPanic(t, marker, func() {
				result, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req)
				if err != nil {
					t.Fatal(err)
				}
				if !result.Recovered || result.Telemetry.Event != "ZERO_EDGE_FLAKE_RECOVERED" ||
					result.Telemetry.Disposition != workflowFlakeReviewNotes || result.Telemetry.StashID != "" {
					t.Fatalf("recovery result = %#v", result)
				}
				if len(runner.specs) != 1 || len(other.specs) != 0 {
					t.Fatalf("retry left its %s lane: selected=%d other=%d", tc.lane, len(runner.specs), len(other.specs))
				}
				argv := runner.specs[0].Argv
				for _, want := range []string{"-race", "-p", "1", "-count=1", "-skip", req.FailedPackage} {
					if !slices.Contains(argv, want) {
						t.Fatalf("retry argv missing %q: %#v", want, argv)
					}
				}
			})
		})
	}

	t.Run("SerializedDaemonRetryUsesRunInOriginalLane", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:SerializedDaemonRetryUsesRunInOriginalLane"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/daemon", "wsl", runner)
		req.Lane.SerializedDaemon = true
		requireWorkflowProductionStubPanic(t, marker, func() {
			result, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recovered || len(runner.specs) != 1 {
				t.Fatalf("serialized retry result=%#v specs=%d", result, len(runner.specs))
			}
			argv := runner.specs[0].Argv
			for _, want := range []string{"-race", "-p", "1", "-count=1", "-run", req.FailedPackage} {
				if !slices.Contains(argv, want) {
					t.Fatalf("serialized retry argv missing %q: %#v", want, argv)
				}
			}
			if slices.Contains(argv, "-skip") {
				t.Fatalf("serialized retry used phase-1 selection: %#v", argv)
			}
		})
	})

	t.Run("HostNoRaceCanonicalRetryAllowed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:HostNoRaceCanonicalRetryAllowed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/untouched", "host", runner)
		req.Lane.Flags = []string{"-count=3"}
		requireWorkflowProductionStubPanic(t, marker, func() {
			result, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			argv := runner.specs[0].Argv
			if slices.Contains(argv, "-race") {
				t.Fatalf("no-race retry acquired -race: %#v", argv)
			}
			if !result.Recovered || !slices.Contains(argv, "-count=3") {
				t.Fatalf("no-race retry result=%#v argv=%#v", result, argv)
			}
		})
	})

	t.Run("ImpactedPackageFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:ImpactedPackageFailsClosed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/changed", "host", runner)
		req.ZeroEdgePackages = nil
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("impacted package retry was accepted")
			}
			if len(runner.specs) != 0 {
				t.Fatal("impacted package was retried")
			}
		})
	})

	t.Run("DataRaceFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:DataRaceFailsClosed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/untouched", "host", runner)
		req.FailureSummary.HasDataRace = true
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("data-race failure was retried")
			}
			if len(runner.specs) != 0 {
				t.Fatal("data-race failure executed a retry")
			}
		})
	})

	t.Run("BuildOrTimeoutFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:BuildOrTimeoutFailsClosed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/untouched", "host", runner)
		req.FailureSummary.HasBuildOrTimeoutError = true
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("build or timeout failure was retried")
			}
			if len(runner.specs) != 0 {
				t.Fatal("build or timeout failure executed a retry")
			}
		})
	})

	t.Run("InvalidPackagePathFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:InvalidPackagePathFailsClosed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "-race", "host", runner)
		req.ZeroEdgePackages = []string{"-race"}
		req.ZeroDiffPackages = []string{"-race"}
		req.FailureSummary.FailedPackages = []string{"-race"}
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("option-like package path was retried")
			}
			if len(runner.specs) != 0 {
				t.Fatal("invalid package path executed a retry")
			}
		})
	})

	t.Run("ChangedPackageFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:ChangedPackageFailsClosed"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/untouched", "host", runner)
		req.ZeroDiffPackages = nil
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("changed package was retried")
			}
			if len(runner.specs) != 0 {
				t.Fatal("changed package executed a retry")
			}
		})
	})

	t.Run("RetryFailureFailsClosed", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:RetryFailureFailsClosed"
		runner := &workflowGuestRecorder{err: context.DeadlineExceeded}
		req := request(marker, "./internal/untouched", "host", runner)
		requireWorkflowProductionStubPanic(t, marker, func() {
			if _, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req); err == nil {
				t.Fatal("failed isolated retry did not fail closed")
			}
			if len(runner.specs) != 1 {
				t.Fatalf("retry calls=%d, want 1", len(runner.specs))
			}
		})
	})

	type retryFailureObservation struct {
		diagnostic  string
		fragment    string
		excerpt     string
		packagePath string
		retryStdout []byte
	}
	runRetryFailure := func(
		t *testing.T,
		module string,
		retryStdout func(string) []byte,
		retryStderr []byte,
	) retryFailureObservation {
		t.Helper()
		workspace := t.TempDir()
		writeWorkflowHarnessFile(
			t,
			workspace,
			"go.mod",
			"module "+module+"\n\ngo 1.24.0\n",
		)
		packagePath := module + "/internal/untouched"
		originalStdout := []byte(strings.Join([]string{
			`{"Action":"output","Package":"` + packagePath + `","Test":"TestOriginalFailure","Output":"original assertion failed\n"}`,
			`{"Action":"fail","Package":"` + packagePath + `","Test":"TestOriginalFailure"}`,
			`{"Action":"fail","Package":"` + packagePath + `"}`,
		}, "\n") + "\n")
		original := procexec.ExecResult{
			ExitCode: 1,
			Stdout:   originalStdout,
			Stderr:   []byte("original stderr diagnostic"),
		}
		retryCause := fmt.Errorf("retry guest unavailable")
		retryOutput := []byte(
			`{"Action":"fail","Package":"` + packagePath + `"}` + "\n",
		)
		if retryStdout != nil {
			retryOutput = retryStdout(packagePath)
		}
		retryResult := procexec.ExecResult{
			ExitCode: 1,
			Stdout:   retryOutput,
			Stderr:   retryStderr,
		}
		calls := 0
		runner := workflowGuestFunc(func(
			_ context.Context,
			_ preprci.GuestExecSpec,
		) (procexec.ExecResult, error) {
			calls++
			if calls == 1 {
				return original, nil
			}
			return retryResult, retryCause
		})
		recovering := &workflowZeroEdgeRecoveringGuestRunner{
			delegate:         runner,
			lane:             workflowZeroEdgeFlakeLane{Name: "host", Runner: runner, Target: target},
			zeroEdgePackages: []string{"./internal/untouched"},
			zeroDiffPackages: []string{"./internal/untouched"},
			ctx:              context.Background(),
		}
		recovering.lane.CheckRequest.WorkspaceRoot = workspace

		got, err := recovering.Exec(context.Background(), preprci.GuestExecSpec{
			Argv: []string{"go", "test", "-json", "-skip", "serialized", "./internal/untouched"},
		})
		if err == nil {
			t.Fatal("retry failure was reported as recovered")
		}
		if !errors.Is(err, retryCause) {
			t.Fatalf("retry cause was not preserved: %v", err)
		}
		diagnostic := err.Error()
		if len(diagnostic) > 6<<10 {
			t.Fatalf("retry error was not bounded: len=%d", len(diagnostic))
		}
		const stderrLabel = "retry stderr: "
		fragmentStart := strings.Index(diagnostic, "retry failure diagnostics")
		if fragmentStart < 0 {
			t.Fatalf("retry diagnostic fragment is missing: %s", diagnostic)
		}
		fragmentEndOffset := strings.Index(diagnostic[fragmentStart:], "\n")
		if fragmentEndOffset < 0 {
			t.Fatalf("retry diagnostic fragment is not terminated: %s", diagnostic)
		}
		fragment := diagnostic[fragmentStart : fragmentStart+fragmentEndOffset]
		stderrStart := strings.Index(fragment, stderrLabel)
		if stderrStart < 0 {
			t.Fatalf("retry diagnostic missing labelled stderr: %s", fragment)
		}
		excerpt := fragment[stderrStart+len(stderrLabel):]
		if !strings.HasSuffix(fragment, stderrLabel+excerpt) {
			t.Fatalf("retry diagnostic did not retain the full stderr suffix: %s", fragment)
		}
		if !utf8.ValidString(fragment) {
			t.Fatalf("retry diagnostic fragment is not valid UTF-8: %q", fragment)
		}
		if !utf8.ValidString(excerpt) {
			t.Fatalf("retry stderr is not valid UTF-8: %q", excerpt)
		}
		if len(excerpt) > 768 {
			t.Fatalf("retry stderr excerpt exceeds 768 bytes: len=%d", len(excerpt))
		}
		if len(fragment) > 1536 {
			t.Fatalf("retry diagnostic fragment exceeds 1536 bytes: len=%d", len(fragment))
		}
		if calls != 2 {
			t.Fatalf("retry calls=%d, want initial plus retry", calls)
		}
		if recovering.recovered {
			t.Fatal("retry execution error was reported as recovered")
		}
		if got.ExitCode != original.ExitCode ||
			!slices.Equal(got.Stdout, original.Stdout) ||
			!slices.Equal(got.Stderr, original.Stderr) {
			t.Fatalf("retry failure lost the original result: got=%#v want=%#v", got, original)
		}

		return retryFailureObservation{
			diagnostic:  diagnostic,
			fragment:    fragment,
			excerpt:     excerpt,
			packagePath: packagePath,
			retryStdout: retryOutput,
		}
	}

	t.Run("RetryFailurePreservesOriginalAndRetryDiagnostics", func(t *testing.T) {
		observation := runRetryFailure(
			t,
			"example.invalid/diagnostics",
			nil,
			[]byte("retry stderr diagnostic"),
		)
		for _, want := range []string{
			"retry guest unavailable",
			observation.packagePath,
			"TestOriginalFailure",
			"original assertion failed",
			"original stderr diagnostic",
			"retry stderr diagnostic",
		} {
			if !strings.Contains(observation.diagnostic, want) {
				t.Fatalf("retry error missing %q: %s", want, observation.diagnostic)
			}
		}
	})

	t.Run("RetryFailureStderrIsRedactedUTF8SafeAndBounded", func(t *testing.T) {
		straddlePrefix := strings.Repeat("a", 749) + ":"
		straddleSecret := "ghp_" + strings.Repeat("s", 40)
		straddleStderr := straddlePrefix + straddleSecret + strings.Repeat("z", 100)
		utf8Secret := "ghp_" + strings.Repeat("s", 40)
		utf8Stderr := utf8Secret + ":" + strings.Repeat("a", 756) + "界" + strings.Repeat("z", 100)
		maxStderr := strings.Repeat("m", 900)

		tests := []struct {
			name        string
			stderr      []byte
			retryStdout func(string) []byte
			precheck    func(*testing.T)
			check       func(*testing.T, retryFailureObservation)
		}{
			{
				name:   "OversizedMetadataAndMaxStderr",
				stderr: []byte(maxStderr),
				retryStdout: func(packagePath string) []byte {
					var stdout strings.Builder
					for _, output := range []string{
						strings.Repeat("a", 1024),
						strings.Repeat("b", 1024),
						strings.Repeat("c", 1024),
					} {
						fmt.Fprintf(
							&stdout,
							"{\"Action\":\"output\",\"Package\":%q,\"Output\":%q}\n",
							packagePath,
							output,
						)
					}
					fmt.Fprintf(
						&stdout,
						"{\"Action\":\"fail\",\"Package\":%q}\n",
						packagePath,
					)
					return []byte(stdout.String())
				},
				check: func(t *testing.T, observation retryFailureObservation) {
					summary, err := preprci.ParseGoTestJSON(observation.retryStdout)
					if err != nil {
						t.Fatalf("parse retry stdout fixture: %v", err)
					}
					if len(summary.FailedPackageOutput[observation.packagePath]) <= 2<<10 {
						t.Fatalf(
							"retry package output fixture is too small: len=%d",
							len(summary.FailedPackageOutput[observation.packagePath]),
						)
					}
					wantExcerpt := strings.Repeat("m", 768)
					if observation.excerpt != wantExcerpt {
						t.Fatalf(
							"retry stderr excerpt was not preserved at its maximum length: len=%d",
							len(observation.excerpt),
						)
					}
					if !strings.HasSuffix(observation.fragment, "retry stderr: "+wantExcerpt) {
						t.Fatal("retry diagnostic did not end with the full labelled stderr excerpt")
					}
				},
			},
			{
				name:   "RedactsBeforeTruncationAtSecretBoundary",
				stderr: []byte(straddleStderr),
				precheck: func(t *testing.T) {
					secretStart := len(straddlePrefix)
					secretEnd := secretStart + len(straddleSecret)
					if secretStart >= 768 || secretEnd <= 768 {
						t.Fatal("straddling secret fixture does not cross the 768-byte boundary")
					}
					redacted := preprci.RedactOutput([]byte(straddleStderr))
					if strings.Contains(redacted, straddleSecret) || !strings.Contains(redacted, "[REDACTED]") {
						t.Fatal("straddling secret is not recognized by the redactor")
					}
				},
				check: func(t *testing.T, observation retryFailureObservation) {
					if strings.Contains(observation.excerpt, "ghp_") {
						t.Fatalf("retry stderr leaked the secret prefix: %q", observation.excerpt)
					}
					if strings.Contains(observation.excerpt, "sss") {
						t.Fatalf("retry stderr leaked a partial secret body: %q", observation.excerpt)
					}
				},
			},
			{
				name:   "UTF8TruncationBoundary",
				stderr: []byte(utf8Stderr),
				precheck: func(t *testing.T) {
					redacted := preprci.RedactOutput([]byte(utf8Stderr))
					if strings.Contains(redacted, utf8Secret) {
						t.Fatal("retry stderr fixture secret is not recognized by the redactor")
					}
					if len(redacted) <= 768 {
						t.Fatalf("retry stderr fixture is too short: len=%d", len(redacted))
					}
					if utf8.ValidString(redacted[:768]) {
						t.Fatal("retry stderr fixture does not split a UTF-8 rune at the 768-byte boundary")
					}
				},
				check: func(t *testing.T, observation retryFailureObservation) {
					if strings.Contains(observation.excerpt, utf8Secret) {
						t.Fatalf("retry stderr leaked secret: %q", observation.excerpt)
					}
				},
			},
			{
				name: "NilStderrUsesEmptyMarker",
				check: func(t *testing.T, observation retryFailureObservation) {
					if observation.excerpt != "<empty>" {
						t.Fatalf("nil retry stderr excerpt=%q, want <empty>", observation.excerpt)
					}
				},
			},
			{
				name:   "EmptyStderrUsesEmptyMarker",
				stderr: []byte{},
				check: func(t *testing.T, observation retryFailureObservation) {
					if observation.excerpt != "<empty>" {
						t.Fatalf("empty retry stderr excerpt=%q, want <empty>", observation.excerpt)
					}
				},
			},
			{
				name:   "WhitespaceStderrUsesEmptyMarker",
				stderr: []byte(" \t\r\n"),
				check: func(t *testing.T, observation retryFailureObservation) {
					if observation.excerpt != "<empty>" {
						t.Fatalf("whitespace retry stderr excerpt=%q, want <empty>", observation.excerpt)
					}
				},
			},
			{
				name:   "LargeWhitespaceStderrUsesEmptyMarker",
				stderr: []byte(strings.Repeat(" \t\n", 70000)),
				check: func(t *testing.T, observation retryFailureObservation) {
					if observation.excerpt != "<empty>" {
						t.Fatalf("large whitespace retry stderr excerpt=%q, want <empty>", observation.excerpt)
					}
				},
			},
			{
				name:   "EscapesCRLF",
				stderr: []byte("a\r\nb\nc"),
				check: func(t *testing.T, observation retryFailureObservation) {
					const want = `a\r\nb\nc`
					if observation.excerpt != want {
						t.Fatalf("escaped retry stderr excerpt=%q, want %q", observation.excerpt, want)
					}
					if strings.ContainsAny(observation.fragment, "\r\n") {
						t.Fatalf("retry diagnostic fragment contains a raw newline: %q", observation.fragment)
					}
				},
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if tc.precheck != nil {
					tc.precheck(t)
				}
				observation := runRetryFailure(
					t,
					"example.invalid/bounded-diagnostics",
					tc.retryStdout,
					tc.stderr,
				)
				tc.check(t, observation)
			})
		}
	})

	t.Run("RecoveryExcerptUsesStructuredFailureDiagnostics", func(t *testing.T) {
		workspace := t.TempDir()
		writeWorkflowHarnessFile(
			t, workspace, "go.mod",
			"module example.invalid/excerpt\n\ngo 1.24.0\n",
		)
		packagePath := "example.invalid/excerpt/internal/untouched"
		var leading strings.Builder
		for i := 0; i < 200; i++ {
			fmt.Fprintf(
				&leading,
				"{\"Action\":\"output\",\"Package\":\"%s\",\"Output\":\"passing event %03d\\n\"}\n",
				packagePath,
				i,
			)
		}
		initial := leading.String() +
			`{"Action":"output","Package":"` + packagePath + `","Test":"TestFlaky","Output":"assertion failed at line 42\n"}` + "\n" +
			`{"Action":"fail","Package":"` + packagePath + `","Test":"TestFlaky"}` + "\n" +
			`{"Action":"fail","Package":"` + packagePath + `"}` + "\n"
		calls := 0
		runner := workflowGuestFunc(func(
			_ context.Context,
			_ preprci.GuestExecSpec,
		) (procexec.ExecResult, error) {
			calls++
			if calls == 1 {
				return procexec.ExecResult{ExitCode: 1, Stdout: []byte(initial)}, nil
			}
			return procexec.ExecResult{}, nil
		})
		ctx, session := workflowWithZeroEdgeFlakeSession(
			context.Background(), []string{"./internal/untouched"},
		)
		recovering := &workflowZeroEdgeRecoveringGuestRunner{
			delegate:         runner,
			lane:             workflowZeroEdgeFlakeLane{Name: "host", Runner: runner, Target: target},
			zeroEdgePackages: []string{"./internal/untouched"},
			zeroDiffPackages: []string{"./internal/untouched"},
			ctx:              ctx,
		}
		recovering.lane.CheckRequest.WorkspaceRoot = workspace
		_, err := recovering.Exec(ctx, preprci.GuestExecSpec{
			Argv: []string{"go", "test", "-json", "-skip", "serialized", "./internal/untouched"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, recoveries := session.values()
		if len(recoveries) != 1 {
			t.Fatalf("recoveries=%#v", recoveries)
		}
		excerpt := recoveries[0].RedactedExcerpt
		for _, want := range []string{packagePath, "TestFlaky", "assertion failed at line 42"} {
			if !strings.Contains(excerpt, want) {
				t.Fatalf("structured excerpt missing %q: %s", want, excerpt)
			}
		}
		if strings.Contains(excerpt, "passing event 000") {
			t.Fatalf("leading passing output displaced failure diagnostics: %s", excerpt)
		}
	})

	t.Run("PackageSetNormalizationUsesExactModulePath", func(t *testing.T) {
		workspace := t.TempDir()
		writeWorkflowHarnessFile(
			t,
			workspace,
			"go.mod",
			"module example.invalid/module\n\ngo 1.24.0\n",
		)
		for _, tc := range []struct {
			name   string
			pkg    string
			values []string
			want   bool
		}{
			{
				name:   "RelativeEntryMapsToModuleImport",
				pkg:    "example.invalid/module/internal/foo",
				values: []string{"./internal/foo"},
				want:   true,
			},
			{
				name:   "RelativePackageAndEntryAreExact",
				pkg:    "./internal/foo",
				values: []string{"./internal/foo"},
				want:   true,
			},
			{
				name:   "AbsoluteImportIsExact",
				pkg:    "example.invalid/module/internal/foo",
				values: []string{"example.invalid/module/internal/foo"},
				want:   true,
			},
			{
				name:   "RootMapsToModulePath",
				pkg:    "example.invalid/module",
				values: []string{"."},
				want:   true,
			},
			{
				name:   "SuffixCollisionRejected",
				pkg:    "attacker.invalid/other/internal/foo",
				values: []string{"./internal/foo"},
				want:   false,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := workflowPackageInSet(workspace, tc.pkg, tc.values); got != tc.want {
					t.Fatalf("workflowPackageInSet(%q, %#v)=%v, want %v", tc.pkg, tc.values, got, tc.want)
				}
			})
		}
	})

	t.Run("ModuleRootMappingAdmitsFullImportPath", func(t *testing.T) {
		workspace := t.TempDir()
		writeWorkflowHarnessFile(t, workspace, "go.mod", "module example.invalid/rooted\n\ngo 1.24.0\n")
		packagePath := "example.invalid/rooted"
		if got := workflowZeroDiffPackages(workspace, []string{"."}, []string{"internal/child.go"}); !slices.Equal(got, []string{packagePath}) {
			t.Fatalf("module-root zero-diff mapping=%#v", got)
		}
		if got := workflowZeroDiffPackages(workspace, []string{"."}, []string{"root.go"}); len(got) != 0 {
			t.Fatalf("root source diff admitted module-root retry: %#v", got)
		}
		runner := &workflowGuestRecorder{}
		req := request(
			"R11-ZERO-EDGE:ModuleRootMappingAdmitsFullImportPath",
			packagePath, "host", runner,
		)
		req.Workspace = workspace
		req.Lane.CheckRequest.WorkspaceRoot = workspace
		req.ZeroEdgePackages = []string{"."}
		req.ZeroDiffPackages = []string{packagePath}
		result, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Recovered || len(runner.specs) != 1 {
			t.Fatalf("module-root retry result=%#v specs=%d", result, len(runner.specs))
		}
	})

	t.Run("RecoveryTelemetryRedactedAndBounded", func(t *testing.T) {
		marker := "R11-ZERO-EDGE:RecoveryTelemetryRedactedAndBounded"
		runner := &workflowGuestRecorder{}
		req := request(marker, "./internal/untouched", "host", runner)
		secret := "ghp_" + strings.Repeat("a", 40)
		req.FailureExcerpt = []byte(secret + "\n" + strings.Repeat("diagnostic ", 2000))
		requireWorkflowProductionStubPanic(t, marker, func() {
			result, err := runWorkflowZeroEdgeFlakeRetry(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			text := result.Telemetry.RedactedExcerpt
			if strings.Contains(text, secret) || len(text) > 2<<10 {
				t.Fatalf("telemetry was not redacted and bounded: len=%d", len(text))
			}
			serialized, err := json.Marshal(result.Telemetry)
			if err != nil {
				t.Fatal(err)
			}
			if len(serialized) > 2<<10 {
				t.Fatalf("serialized telemetry exceeded 2KiB: len=%d", len(serialized))
			}
			if result.Telemetry.Event != "ZERO_EDGE_FLAKE_RECOVERED" {
				t.Fatalf("telemetry event=%q", result.Telemetry.Event)
			}
		})
	})

}

func TestWorkflowZeroEdgeHarnessStructure(t *testing.T) {
	markers := []string{
		"R11-ZERO-EDGE:HostSameLaneMatchingFlags",
		"R11-ZERO-EDGE:WSLGuestSameLaneMatchingFlags",
		"R11-ZERO-EDGE:HostNoRaceCanonicalRetryAllowed",
		"R11-ZERO-EDGE:SerializedDaemonRetryUsesRunInOriginalLane",
		"R11-ZERO-EDGE:ImpactedPackageFailsClosed",
		"R11-ZERO-EDGE:DataRaceFailsClosed",
		"R11-ZERO-EDGE:BuildOrTimeoutFailsClosed",
		"R11-ZERO-EDGE:InvalidPackagePathFailsClosed",
		"R11-ZERO-EDGE:ChangedPackageFailsClosed",
		"R11-ZERO-EDGE:RetryFailureFailsClosed",
		"R11-ZERO-EDGE:RecoveryTelemetryRedactedAndBounded",
	}
	seen := make(map[string]bool, len(markers))
	for _, marker := range markers {
		if seen[marker] {
			t.Fatalf("cross-test marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestWorkflowNativeGuestRejectsEscapingRuntimeTemp(t *testing.T) {
	workspace := t.TempDir()
	runtimeRoot := filepath.Join(workspace, ".gsd", "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	tmp := filepath.Join(runtimeRoot, "tmp")
	linkErr := os.Symlink(outside, tmp)
	if linkErr != nil && runtime.GOOS == "windows" {
		output, junctionErr := exec.Command("cmd", "/c", "mklink", "/J", tmp, outside).CombinedOutput()
		if junctionErr != nil {
			t.Skipf("directory symlink and junction unavailable: symlink=%v junction=%v: %s", linkErr, junctionErr, output)
		}
	} else if linkErr != nil {
		t.Skipf("directory symlink unavailable: %v", linkErr)
	}
	_, err := (workflowNativeGuestRunner{}).Exec(
		context.Background(),
		preprci.GuestExecSpec{
			WorkspaceRoot: workspace,
			Dir:           ".",
			Env:           preprci.ChildEnvironment(workspace),
			Allowlist:     []string{"go"},
			Argv:          []string{"go", "version"},
		},
	)
	if err == nil {
		t.Fatal("native guest accepted an escaping runtime temp link")
	}
	entries, readErr := os.ReadDir(outside)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("native guest wrote through escaping runtime temp: %v", entries)
	}
}

func TestWorkflowPrePRPostLaneMutationInvalidatesFreshRun(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeWorkflowHarnessFile(t, workspace, "owned.go", "package owned\n")
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	mutated := false
	runner := workflowGuestFunc(func(
		_ context.Context,
		_ preprci.GuestExecSpec,
	) (procexec.ExecResult, error) {
		if !mutated {
			writeWorkflowHarnessFile(t, workspace, "owned.go", "package mutated\n")
			mutated = true
		}
		return procexec.ExecResult{}, nil
	})
	_, err := runWorkflowPrePRVerifiedHostPartition(
		context.Background(),
		workflowPrePRSelectiveWiringOptions{
			Workspace:  workspace,
			RunnerArgv: []string{"go", "test", "./..."},
			HostRunner: runner,
			Target: preprci.AdapterTarget{
				AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod",
			},
		},
		preprci.CheckRequest{
			WorkspaceRoot: workspace,
			ImpactedTests: []string{"./..."},
		},
		false,
		"",
	)
	if err == nil || !strings.Contains(err.Error(), "post-lane clean-tree recheck") ||
		!strings.Contains(err.Error(), "owned.go") {
		t.Fatalf("post-lane mutation was accepted: %v", err)
	}
}

func TestWorkflowPrePRSelectiveAndDaemonWiring(t *testing.T) {
	const marker = "HARNESS_U3_RED:TestWorkflowPrePRSelectiveAndDaemonWiring"
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	files := map[string]string{
		"go.mod":                                  "module example.invalid/workflow-wiring\n\ngo 1.24.0\n",
		"internal/changed/changed.go":             "package changed\n",
		"internal/changed/changed_test.go":        "package changed\nimport \"testing\"\nfunc TestChanged(t *testing.T) {}\n",
		"internal/untouched/untouched.go":         "package untouched\n",
		"internal/untouched/untouched_test.go":    "package untouched\nimport \"testing\"\nfunc TestUntouched(t *testing.T) {}\n",
		"internal/verifyworkspace/verify.go":      "package verifyworkspace\n",
		"internal/verifyworkspace/verify_test.go": "package verifyworkspace\nimport \"testing\"\nfunc TestVerify(t *testing.T) {}\n",
		"internal/startupscript/startup.go":       "package startupscript\n",
		"internal/startupscript/startup_test.go":  "package startupscript\nimport \"testing\"\nfunc TestStartup(t *testing.T) {}\n",
		"templates/agent.md.tmpl":                 "# Agent\n",
		".github/instructions/harness.md":         "# Harness\n",
		"schemas/harness.json":                    "{}\n",
		"start.ps1":                               "# harness\n",
		".mcp.json":                               "{}\n",
		".gsd/config.yaml":                        "{}\n",
		".gsd/gates.yaml":                         "{}\n",
	}
	for rel, content := range files {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "harness fixture")
	oid := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	changedPaths := []string{
		"internal/changed/changed.go",
		"templates/agent.md.tmpl",
		".github/instructions/harness.md",
		"schemas/harness.json",
		"start.ps1",
		".mcp.json",
		".gsd/config.yaml",
	}
	impact := reviewdomain.ImpactNeighborhood{
		Source:        "engram",
		ChangedPaths:  append([]string(nil), changedPaths...),
		DeltaPaths:    append([]string(nil), changedPaths...),
		AffectedFiles: []string{"internal/changed/changed.go"},
	}
	originalImpactProvider := newWorkflowPrePRImpactProvider
	t.Cleanup(func() {
		newWorkflowPrePRImpactProvider = originalImpactProvider
	})
	newOptions := func(
		host, guest preprci.GuestRunner,
		runner, paths []string,
		requestOpts workflowOptions,
		cfg preprci.PrePRConfig,
	) workflowPrePRSelectiveWiringOptions {
		requestOpts.workspace = workspace
		return workflowPrePRSelectiveWiringOptions{
			Workspace:    workspace,
			MergeBase:    oid,
			Head:         oid,
			ChangedPaths: append([]string(nil), paths...),
			RunnerArgv:   append([]string(nil), runner...),
			HostRunner:   host,
			GuestRunner:  guest,
			Target:       preprci.AdapterTarget{AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod"},
			Request:      buildWorkflowPrePRCheckRequest(requestOpts, cfg, oid),
			GuestFlags:   []string{"-race"},
		}
	}

	requireWorkflowProductionStubPanic(t, marker, func() {
		provider := &workflowImpactRecorder{impact: impact}
		factoryCalls := 0
		newWorkflowPrePRImpactProvider = func() reviewdomain.ImpactProvider {
			factoryCalls++
			return provider
		}
		host := &workflowGuestRecorder{}
		guest := &workflowGuestRecorder{}
		result, err := runWorkflowPrePRSelectiveAndDaemonWiring(
			context.Background(),
			newOptions(
				host, guest, []string{"go", "test", "./..."}, changedPaths,
				workflowOptions{}, preprci.PrePRConfig{},
			),
		)
		if err != nil {
			t.Fatal(err)
		}
		if factoryCalls != 1 {
			t.Fatalf("impact provider factory calls=%d, want 1", factoryCalls)
		}
		requireWorkflowSingleImpactResolution(t, provider, workspace, oid, oid, changedPaths)
		for _, want := range []string{
			"./internal/changed",
			"./internal/verifyworkspace",
			"./internal/startupscript",
		} {
			if !slices.Contains(result.Partition.ImpactedTests, want) {
				t.Fatalf("impacted partition missing %q: %#v", want, result.Partition.ImpactedTests)
			}
		}
		if result.Partition.FullSuiteFallback {
			t.Fatal("non-Go harness paths unexpectedly forced the full suite")
		}
		requireWorkflowEquivalentGoPartitions(t, host.specs, guest.specs)

		t.Run("RecoveredZeroEdgeFailureContinuesSerializedDaemonPhase", func(t *testing.T) {
			zeroEdge := "./internal/untouched"
			fullPackage := "example.invalid/workflow-wiring/internal/untouched"
			var specs []preprci.GuestExecSpec
			runner := workflowGuestFunc(func(
				_ context.Context,
				spec preprci.GuestExecSpec,
			) (procexec.ExecResult, error) {
				specs = append(specs, spec)
				serialized := slices.Contains(spec.Argv, "-run")
				isRetry := slices.Contains(spec.Argv, "-p") && slices.Contains(spec.Argv, "-count=1")
				if serialized || isRetry {
					return procexec.ExecResult{}, nil
				}
				return procexec.ExecResult{
					ExitCode: 1,
					Stdout: []byte(
						`{"Action":"fail","Package":"` + fullPackage + `"}` + "\n",
					),
				}, nil
			})
			ctx, session := workflowWithZeroEdgeFlakeSession(context.Background(), []string{zeroEdge})
			summary, recovered, err := runWorkflowTwoPhaseGoTestsRecovering(
				ctx,
				workflowZeroEdgeFlakeLane{
					Name: "host", Runner: runner,
					Target: preprci.AdapterTarget{AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod"},
					CheckRequest: preprci.CheckRequest{
						WorkspaceRoot: workspace, DeltaWorkspace: workspace,
						ZeroEdgeTests: []string{zeroEdge},
					},
				},
				[]string{zeroEdge}, nil,
			)
			if err != nil || !recovered {
				t.Fatalf("recovery did not complete remaining phase: recovered=%v err=%v summary=%#v", recovered, err, summary)
			}
			if len(specs) != 3 {
				t.Fatalf("two-phase executions after recovery=%d, want initial retry and daemon", len(specs))
			}
			if !slices.Contains(specs[len(specs)-1].Argv, "-run") {
				t.Fatalf("serialized daemon phase did not run after recovery: %#v", specs)
			}
			_, recoveries := session.values()
			if len(recoveries) != 1 || recoveries[0].Package != fullPackage {
				t.Fatalf("recovery telemetry=%#v", recoveries)
			}
		})

		for _, tc := range []struct {
			name string
			opts workflowOptions
			cfg  preprci.PrePRConfig
		}{
			{name: "CLI full mode", opts: workflowOptions{linuxCIFull: true}},
			{name: "config full mode", cfg: preprci.PrePRConfig{Full: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fullProvider := &workflowImpactRecorder{impact: impact}
				newWorkflowPrePRImpactProvider = func() reviewdomain.ImpactProvider {
					return fullProvider
				}
				fullHost := &workflowGuestRecorder{}
				fullGuest := &workflowGuestRecorder{}
				options := newOptions(
					fullHost, fullGuest, []string{"go", "test", "./..."}, changedPaths,
					tc.opts, tc.cfg,
				)
				fullResult, fullErr := runWorkflowPrePRSelectiveAndDaemonWiring(
					context.Background(), options,
				)
				if fullErr != nil {
					t.Fatal(fullErr)
				}
				if !fullResult.Partition.Full {
					t.Fatal("full mode was not retained in the host partition")
				}
				requireWorkflowEquivalentGoPartitions(t, fullHost.specs, fullGuest.specs)
				if got := workflowGoNonDaemonPackages(fullHost.specs); !slices.Equal(got, []string{"./..."}) {
					t.Fatalf("full host partition=%#v, want ./...", got)
				}
			})
		}

		fallbackProvider := &workflowImpactRecorder{impact: reviewdomain.ImpactNeighborhood{
			Source:        "engram",
			ChangedPaths:  []string{".gsd/gates.yaml"},
			DeltaPaths:    []string{".gsd/gates.yaml"},
			AffectedFiles: []string{".gsd/gates.yaml"},
		}}
		fallbackFactoryCalls := 0
		newWorkflowPrePRImpactProvider = func() reviewdomain.ImpactProvider {
			fallbackFactoryCalls++
			return fallbackProvider
		}
		fallbackHost := &workflowGuestRecorder{}
		fallbackGuest := &workflowGuestRecorder{}
		fallback, err := runWorkflowPrePRSelectiveAndDaemonWiring(
			context.Background(),
			newOptions(
				fallbackHost, fallbackGuest, []string{"go", "test", "./..."}, []string{".gsd/gates.yaml"},
				workflowOptions{}, preprci.PrePRConfig{},
			),
		)
		if err != nil {
			t.Fatal(err)
		}
		if fallbackFactoryCalls != 1 {
			t.Fatalf("fallback impact provider factory calls=%d, want 1", fallbackFactoryCalls)
		}
		requireWorkflowSingleImpactResolution(
			t, fallbackProvider, workspace, oid, oid, []string{".gsd/gates.yaml"},
		)
		if !fallback.Partition.FullSuiteFallback {
			t.Fatal(".gsd/gates.yaml did not select FullSuiteFallback")
		}
		requireWorkflowEquivalentGoPartitions(t, fallbackHost.specs, fallbackGuest.specs)
		if got := workflowGoNonDaemonPackages(fallbackHost.specs); !slices.Equal(got, []string{"./..."}) {
			t.Fatalf("fallback host partition=%#v, want ./...", got)
		}

		nonGoProvider := &workflowImpactRecorder{impact: impact}
		nonGoFactoryCalls := 0
		newWorkflowPrePRImpactProvider = func() reviewdomain.ImpactProvider {
			nonGoFactoryCalls++
			return nonGoProvider
		}
		nonGoHost := &workflowGuestRecorder{}
		nonGoGuest := &workflowGuestRecorder{}
		nonGoRunner := []string{"python", "-m", "pytest"}
		_, err = runWorkflowPrePRSelectiveAndDaemonWiring(
			context.Background(),
			newOptions(
				nonGoHost, nonGoGuest, nonGoRunner, changedPaths,
				workflowOptions{}, preprci.PrePRConfig{},
			),
		)
		if err != nil {
			t.Fatal(err)
		}
		if nonGoFactoryCalls != 1 {
			t.Fatalf("non-Go impact provider factory calls=%d, want 1", nonGoFactoryCalls)
		}
		requireWorkflowSingleImpactResolution(t, nonGoProvider, workspace, oid, oid, changedPaths)
		if len(nonGoHost.specs) == 0 || !slices.Equal(nonGoHost.specs[0].Argv, nonGoRunner) {
			t.Fatalf("non-Go runner was not preserved verbatim: %#v", nonGoHost.specs)
		}
		if len(nonGoGuest.specs) == 0 {
			t.Fatal("WSL guest did not consume the selective Go partition for a non-Go host runner")
		}
	})
}

func TestWorkflowLinuxNestedModuleUsesFullSuiteWithoutRootRecovery(t *testing.T) {
	workspace := t.TempDir()
	for rel, content := range map[string]string{
		"go.mod":                "module example.invalid/root\n\ngo 1.24.0\n",
		"root.go":               "package root\n",
		"nested/go.mod":         "module example.invalid/nested\n\ngo 1.24.0\n",
		"nested/nested.go":      "package nested\n",
		"nested/nested_test.go": "package nested\n\nimport \"testing\"\n\nfunc TestNested(t *testing.T) {}\n",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	guest := &workflowGuestRecorder{}
	partition := preprci.CheckRequest{
		ImpactedTests: []string{"./internal/root-only"},
		ZeroEdgeTests: []string{"./internal/root-zero-edge"},
	}
	status, err := runWorkflowLinuxCIPreparedGuestWithConfig(
		context.Background(), workspace, workspace, "HEAD", false,
		preprci.PrePRConfig{RequireLinuxRuntime: true},
		guest, partition,
	)
	if err != nil || status != preprci.IsolatedLinuxExecutedPass {
		t.Fatalf("nested Linux execution: status=%q err=%v specs=%#v", status, err, guest.specs)
	}
	var nested []preprci.GuestExecSpec
	for _, spec := range guest.specs {
		if spec.Dir == "nested" {
			nested = append(nested, spec)
		}
	}
	if len(nested) != 2 {
		t.Fatalf("nested module executions=%d want full phase and daemon phase: %#v", len(nested), nested)
	}
	for _, arg := range append([]string(nil), nested[0].Argv...) {
		if arg == "./internal/root-only" || arg == "./internal/root-zero-edge" {
			t.Fatalf("nested module inherited root package partition: %#v", nested[0].Argv)
		}
	}
	if !slices.Contains(nested[0].Argv, "./...") {
		t.Fatalf("nested module did not fall back to full suite: %#v", nested[0].Argv)
	}
}

func TestWorkflowExplicitWSLKeepsRunnerFailureCause(t *testing.T) {
	workspace := t.TempDir()
	writeWorkflowHarnessFile(t, workspace, "go.mod", "module example.invalid/wslfail\n\ngo 1.24.0\n")
	guest := workflowGuestFunc(func(context.Context, preprci.GuestExecSpec) (procexec.ExecResult, error) {
		return procexec.ExecResult{}, errors.New("clean up WSL run: guest processes survived")
	})
	for _, partitions := range [][]preprci.CheckRequest{nil, {{}}} {
		status, err := runWorkflowLinuxCIPreparedGuestWithConfig(
			context.Background(), workspace, workspace, "HEAD", false,
			preprci.PrePRConfig{WSLDistro: "Ubuntu-26.04"}, guest, partitions...,
		)
		if status != preprci.IsolatedLinuxUnavailable || err == nil || !strings.Contains(err.Error(), "survived") {
			t.Fatalf("partitions=%d status=%q err=%v", len(partitions), status, err)
		}
	}
}

func TestWorkflowLinuxGuestUsesResolvedGoEnvironmentForFilteringAndExecution(t *testing.T) {
	workspace := t.TempDir()
	for rel, content := range map[string]string{
		"go.mod":                  "module example.invalid/guestenv\n\ngo 1.24.0\n",
		"armonly/armonly_test.go": "//go:build linux && arm64\n\npackage armonly\n",
		"race/race_test.go":       "//go:build race\n\npackage race\n",
		"old/old_test.go":         "//go:build go1.24\n\npackage old\n",
		"new/new_test.go":         "//go:build go1.25\n\npackage newpkg\n",
		"cgo/cgo_test.go":         "//go:build cgo\n\npackage cgopkg\n",
		"nocgo/nocgo_test.go":     "//go:build !cgo\n\npackage nocgo\n",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	guest := &workflowGuestRecorder{
		goos: "linux", goarch: "arm64", goflags: "-tags=guesttag",
		goversion: "go1.24.6", cgoEnabled: "0",
		releaseTags: []string{"go1.24"}, toolTags: []string{"arm64.v8.0"},
	}
	partition := preprci.CheckRequest{
		ImpactedTests: []string{"./armonly", "./race", "./old", "./new", "./cgo", "./nocgo"},
	}
	status, err := runWorkflowLinuxCIPreparedGuestWithConfig(
		context.Background(), workspace, workspace, "HEAD", false,
		preprci.PrePRConfig{RequireLinuxRuntime: true},
		guest, partition,
	)
	if err != nil || status != preprci.IsolatedLinuxExecutedPass {
		t.Fatalf("guest environment execution: status=%q err=%v specs=%#v", status, err, guest.specs)
	}
	if len(guest.specs) < 2 {
		t.Fatalf("guest executions=%d, want phase and daemon lanes", len(guest.specs))
	}
	phase := guest.specs[0]
	if !slices.Contains(phase.Argv, "./armonly") || !slices.Contains(phase.Argv, "./race") {
		t.Fatalf("ARM64/race filtering dropped buildable packages: %#v", phase.Argv)
	}
	for _, want := range []string{"./old", "./nocgo"} {
		if !slices.Contains(phase.Argv, want) {
			t.Fatalf("guest context filtering dropped %s: %#v", want, phase.Argv)
		}
	}
	for _, unwanted := range []string{"./new", "./cgo"} {
		if slices.Contains(phase.Argv, unwanted) {
			t.Fatalf("guest context filtering retained %s: %#v", unwanted, phase.Argv)
		}
	}
	if !slices.Contains(phase.Env, "GOOS=linux") ||
		!slices.Contains(phase.Env, "GOARCH=arm64") ||
		!slices.Contains(phase.Env, "GOFLAGS=-tags=guesttag") ||
		!slices.Contains(phase.Env, "CGO_ENABLED=0") {
		t.Fatalf("execution environment did not preserve resolved guest context: %#v", phase.Env)
	}
}

func TestWorkflowHostUsesResolvedGoEnvironmentForFilteringAndExecution(t *testing.T) {
	workspace := t.TempDir()
	for rel, content := range map[string]string{
		"go.mod":                  "module example.invalid/hostenv\n\ngo 1.24.0\n",
		"armonly/armonly_test.go": "//go:build linux && arm64 && goexperiment.arenas\n\npackage armonly\n",
		"old/old_test.go":         "//go:build go1.24\n\npackage old\n",
		"new/new_test.go":         "//go:build go1.25\n\npackage newpkg\n",
		"cgo/cgo_test.go":         "//go:build cgo\n\npackage cgopkg\n",
		"nocgo/nocgo_test.go":     "//go:build !cgo\n\npackage nocgo\n",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	options := workflowPrePRSelectiveWiringOptions{
		Workspace:  workspace,
		RunnerArgv: []string{"go", "test", "./..."},
		Target: preprci.AdapterTarget{
			AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod",
		},
		HostFlags: []string{"-race"},
	}
	partition := preprci.CheckRequest{
		WorkspaceRoot:  workspace,
		DeltaWorkspace: workspace,
		ImpactedTests: []string{
			"./armonly", "./old", "./new", "./cgo", "./nocgo",
		},
	}

	t.Run("ResolvedContext", func(t *testing.T) {
		var tests []preprci.GuestExecSpec
		probes := 0
		host := workflowGuestFunc(func(
			_ context.Context,
			spec preprci.GuestExecSpec,
		) (procexec.ExecResult, error) {
			if len(spec.Argv) > 1 && spec.Argv[1] == "env" {
				probes++
				return procexec.ExecResult{Stdout: []byte(`{
					"GOOS":"linux",
					"GOARCH":"arm64",
					"GOVERSION":"go1.24.6",
					"GOFLAGS":"-tags=hosttag",
					"CGO_ENABLED":"0",
					"GOEXPERIMENT":"arenas",
					"GOARM64":"v8.1"
				}`)}, nil
			}
			tests = append(tests, spec)
			return procexec.ExecResult{}, nil
		})
		options.HostRunner = host
		result, err := runWorkflowPrePRHostPartition(
			context.Background(), options, partition,
		)
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("host execution: result=%#v err=%v", result, err)
		}
		if probes != 1 {
			t.Fatalf("host Go environment probes=%d, want 1", probes)
		}
		if len(tests) < 2 {
			t.Fatalf("host test executions=%d, want phase and daemon lanes", len(tests))
		}
		phase := tests[0]
		for _, want := range []string{"./armonly", "./old", "./nocgo"} {
			if !slices.Contains(phase.Argv, want) {
				t.Fatalf("resolved host context dropped %s: %#v", want, phase.Argv)
			}
		}
		for _, unwanted := range []string{"./new", "./cgo"} {
			if slices.Contains(phase.Argv, unwanted) {
				t.Fatalf("resolved host context retained %s: %#v", unwanted, phase.Argv)
			}
		}
		for _, assignment := range []string{
			"GOOS=linux", "GOARCH=arm64", "GOFLAGS=-tags=hosttag",
			"CGO_ENABLED=0", "GOEXPERIMENT=arenas",
		} {
			if !slices.Contains(phase.Env, assignment) {
				t.Fatalf("resolved host environment missing %s: %#v", assignment, phase.Env)
			}
		}
	})

	t.Run("UnknownContextUsesUnfilteredSuiteWithoutRecovery", func(t *testing.T) {
		testRuns := 0
		host := workflowGuestFunc(func(
			_ context.Context,
			spec preprci.GuestExecSpec,
		) (procexec.ExecResult, error) {
			if len(spec.Argv) > 1 && spec.Argv[1] == "env" {
				return procexec.ExecResult{ExitCode: 1}, nil
			}
			testRuns++
			return procexec.ExecResult{
				ExitCode: 1,
				Stdout: []byte(
					`{"Action":"fail","Package":"example.invalid/hostenv/internal/untouched"}` +
						"\n",
				),
			}, nil
		})
		options.HostRunner = host
		_, err := runWorkflowPrePRHostPartition(
			context.Background(), options, preprci.CheckRequest{
				WorkspaceRoot:  workspace,
				DeltaWorkspace: workspace,
				ImpactedTests:  []string{"./internal/changed"},
				ZeroEdgeTests:  []string{"./internal/untouched"},
			},
		)
		if err == nil {
			t.Fatal("unknown-context host failure unexpectedly passed")
		}
		if testRuns != 1 {
			t.Fatalf("unknown-context failure runs=%d, want one unfiltered run without recovery or phase two", testRuns)
		}
	})
}

func TestWorkflowHostNestedModuleUsesFullSuiteWithoutRecovery(t *testing.T) {
	workspace := t.TempDir()
	for rel, content := range map[string]string{
		"go.mod":                "module example.invalid/root\n\ngo 1.24.0\n",
		"root.go":               "package root\n",
		"nested/go.mod":         "module example.invalid/nested\n\ngo 1.24.0\n",
		"nested/nested.go":      "package nested\n",
		"nested/nested_test.go": "package nested\n\nimport \"testing\"\n\nfunc TestNested(t *testing.T) {}\n",
	} {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	options := workflowPrePRSelectiveWiringOptions{
		Workspace:  workspace,
		RunnerArgv: []string{"go", "test", "./..."},
		Target: preprci.AdapterTarget{
			AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod",
		},
	}
	partition := preprci.CheckRequest{
		WorkspaceRoot:  workspace,
		DeltaWorkspace: workspace,
		ImpactedTests:  []string{"./internal/root-only"},
		ZeroEdgeTests:  []string{"./internal/root-zero-edge"},
	}

	t.Run("ExecutesFullSuite", func(t *testing.T) {
		host := &workflowGuestRecorder{}
		options.HostRunner = host
		result, err := runWorkflowPrePRHostPartition(
			context.Background(), options, partition,
		)
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("host nested execution: result=%#v err=%v specs=%#v", result, err, host.specs)
		}
		var nested []preprci.GuestExecSpec
		for _, spec := range host.specs {
			if spec.Dir == "nested" {
				nested = append(nested, spec)
			}
		}
		if len(nested) != 2 {
			t.Fatalf("nested module executions=%d, want full and daemon phases: %#v", len(nested), nested)
		}
		for _, spec := range nested {
			if !slices.Contains(spec.Argv, "./...") {
				t.Fatalf("nested module did not execute full suite: %#v", spec.Argv)
			}
			if slices.Contains(spec.Argv, "./internal/root-only") ||
				slices.Contains(spec.Argv, "./internal/root-zero-edge") {
				t.Fatalf("nested module inherited root partition: %#v", spec.Argv)
			}
		}
	})

	t.Run("DoesNotRetryNestedFailure", func(t *testing.T) {
		var nestedCalls int
		host := workflowGuestFunc(func(
			_ context.Context,
			spec preprci.GuestExecSpec,
		) (procexec.ExecResult, error) {
			if spec.Dir != "nested" {
				return procexec.ExecResult{}, nil
			}
			nestedCalls++
			return procexec.ExecResult{
				ExitCode: 1,
				Stdout: []byte(
					`{"Action":"fail","Package":"example.invalid/nested"}` + "\n",
				),
			}, nil
		})
		options.HostRunner = host
		result, err := runWorkflowPrePRHostPartition(
			context.Background(), options, partition,
		)
		if err == nil || result.ExitCode == 0 {
			t.Fatalf("nested failure did not propagate: result=%#v err=%v", result, err)
		}
		if nestedCalls != 1 {
			t.Fatalf("nested module failure retried: calls=%d, want 1", nestedCalls)
		}
	})
}

func requireWorkflowProductionStubPanic(t *testing.T, marker string, call func()) {
	t.Helper()
	defer func() {
		got := recover()
		if got == nil {
			return
		}
		recovered, ok := got.(string)
		if !ok || recovered != marker {
			t.Fatalf("%s: wrong production stub marker: %v", marker, got)
		}
		t.Fatalf("%s", marker)
	}()
	call()
}

func requireWorkflowSingleImpactResolution(
	t *testing.T,
	provider *workflowImpactRecorder,
	workspace, baseOID, headOID string,
	paths []string,
) {
	t.Helper()
	if len(provider.calls) != 1 {
		t.Fatalf("impact provider calls=%d, want 1", len(provider.calls))
	}
	call := provider.calls[0]
	if call.workspace != workspace || call.baseOID != baseOID || call.headOID != headOID ||
		!slices.Equal(call.paths, paths) {
		t.Fatalf("impact resolution inputs=%#v", call)
	}
}

func requireWorkflowEquivalentGoPartitions(t *testing.T, host, guest []preprci.GuestExecSpec) {
	t.Helper()
	hostPackages := workflowGoNonDaemonPackages(host)
	guestPackages := workflowGoNonDaemonPackages(guest)
	if len(hostPackages) == 0 || !slices.Equal(hostPackages, guestPackages) {
		t.Fatalf("host and guest Go partitions differ: host=%#v guest=%#v", hostPackages, guestPackages)
	}
	if !workflowHasSerializedDaemonInvocation(host) || !workflowHasSerializedDaemonInvocation(guest) {
		t.Fatalf("serialized daemon lane missing: host=%#v guest=%#v", host, guest)
	}
}

func workflowGoNonDaemonPackages(specs []preprci.GuestExecSpec) []string {
	seen := map[string]bool{}
	for _, spec := range specs {
		if len(spec.Argv) == 0 || spec.Argv[0] != "go" {
			continue
		}
		pattern := slices.Index(spec.Argv, "-skip")
		if pattern < 0 || pattern+2 >= len(spec.Argv) {
			continue
		}
		for _, pkg := range spec.Argv[pattern+2:] {
			seen[pkg] = true
		}
	}
	out := make([]string, 0, len(seen))
	for pkg := range seen {
		out = append(out, pkg)
	}
	sort.Strings(out)
	return out
}

func workflowHasSerializedDaemonInvocation(specs []preprci.GuestExecSpec) bool {
	for _, spec := range specs {
		if len(spec.Argv) >= 2 && spec.Argv[0] == "go" &&
			slices.Contains(spec.Argv, "-p") && slices.Contains(spec.Argv, "-run") {
			return true
		}
	}
	return false
}

func TestWorkflowTaskFinishAcceptsCommittedHeadLeafSnapshot(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	files := map[string]string{
		"go.mod":   "module example.invalid/taskfinish\n\ngo 1.23\n",
		"owned.go": "package taskfinish\n",
		".backlogit/queue/249-S.md": `---
id: 249-S
artifact_type: shipment
status: active
custom_fields:
  items:
    - 242.001-T
---
`,
		".backlogit/queue/242.001-T.md": `---
id: 242.001-T
artifact_type: task
status: active
---

## File Budget

- owned.go
`,
	}
	for rel, content := range files {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "baseline")
	baseline := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	var stdout, stderr strings.Builder
	snapshot := ".gsd/runtime/leaf.json"
	rc := Run([]string{"gate", "leaf-diff", "--workspace", workspace, "--capture", snapshot, "--json"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("capture: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if err := os.WriteFile(filepath.Join(workspace, "owned.go"), []byte("package taskfinish\n\nconst Value = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{"gate", "leaf-diff", "--workspace", workspace, "--verify", snapshot, "--allowed-paths", "owned.go", "--json"}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("strict pre-commit verify: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	mustWorkflowGit(t, workspace, "add", "owned.go")
	mustWorkflowGit(t, workspace, "commit", "-qm", "task result")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	stdout.Reset()
	stderr.Reset()
	rc = Run([]string{
		"workflow", "task-finish",
		"--workspace", workspace,
		"--shipment", "249-S",
		"--task", "242.001-T",
		"--head", head,
		"--baseline", snapshot,
		"--owned", "owned.go",
		"--base", baseline,
		"--since", baseline,
		"--runner", "go test ./...",
		"--json",
	}, &stdout, &stderr)
	if rc != 0 {
		t.Fatalf("post-commit task-finish: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".gsd", "runtime", "receipts", "tasks", "242.001-T.json"))
	if err != nil {
		t.Fatal(err)
	}
	var receipt workflowTaskReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.HeadSHA != head || !receipt.Passed || receipt.CodeTreeOID == "" {
		t.Fatalf("receipt = %+v, want committed head %s", receipt, head)
	}
	writeWorkflowHarnessFile(t, workspace, "docs/closure/249-S.md", "# Closure\n")
	mustWorkflowGit(t, workspace, "add", "docs/closure/249-S.md")
	mustWorkflowGit(t, workspace, "commit", "-qm", "closure evidence")
	stdout.Reset()
	stderr.Reset()
	rc = RunTaskFinish([]string{"--workspace", workspace, "--shipment", "249-S", "--task", "242.001-T", "--json"}, &stdout, &stderr)
	var reused struct {
		Status   string `json:"status"`
		Executed bool   `json:"tests_executed"`
	}
	if rc != 0 || json.Unmarshal([]byte(stdout.String()), &reused) != nil ||
		reused.Status != "TASK_FINISH_RECEIPT_REUSED" || reused.Executed {
		t.Fatalf("closure-only commit did not reuse task receipt: rc=%d stdout=%s stderr=%s", rc, stdout.String(), stderr.String())
	}
	t.Setenv("GOFLAGS", "-tags=review_fix")
	stdout.Reset()
	stderr.Reset()
	rc = RunTaskFinish([]string{"--workspace", workspace, "--shipment", "249-S", "--task", "242.001-T", "--json"}, &stdout, &stderr)
	if rc == 0 || strings.Contains(stdout.String(), "TASK_FINISH_RECEIPT_REUSED") {
		t.Fatalf("runner environment change reused the old receipt: rc=%d stdout=%s stderr=%s", rc, stdout.String(), stderr.String())
	}
}

func TestWorkflowTaskFinishRejectsCommitThatExpandsItsOwnFileBudget(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	task := `---
id: 242.001-T
artifact_type: task
status: active
---

## File Budget

- owned.go
`
	for rel, content := range map[string]string{
		"go.mod":                        "module example.invalid/budget\n\ngo 1.23\n",
		"owned.go":                      "package budget\n",
		"unrelated.go":                  "package budget\n",
		".backlogit/queue/242.001-T.md": task,
	} {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "budget baseline")
	baseline := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	snapshot := ".gsd/runtime/leaf.json"
	var stdout, stderr strings.Builder
	if rc := Run([]string{"gate", "leaf-diff", "--workspace", workspace, "--capture", snapshot, "--json"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("capture: rc=%d stderr=%q", rc, stderr.String())
	}
	expanded := strings.Replace(task, "- owned.go", "- owned.go\n- unrelated.go", 1)
	if err := os.WriteFile(filepath.Join(workspace, ".backlogit", "queue", "242.001-T.md"), []byte(expanded), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "owned.go"), []byte("package budget\n\nconst Value = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "expand own budget")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	stdout.Reset()
	stderr.Reset()
	rc := Run([]string{
		"workflow", "task-finish", "--workspace", workspace, "--shipment", "249-S",
		"--task", "242.001-T", "--head", head, "--baseline", snapshot,
		"--owned", "owned.go,unrelated.go", "--since", baseline, "--runner", "go test ./...", "--json",
	}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "self-expanding") {
		t.Fatalf("budget expansion accepted: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
}

func TestWorkflowTaskFinishDocsOnlyCannotHideUnrelatedProductionChanges(t *testing.T) {
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	for rel, content := range map[string]string{
		"go.mod":        "module example.invalid/docs\n\ngo 1.23\n",
		"docs/owned.md": "# Owned\n",
		"unrelated.go":  "package docs\n",
		".backlogit/queue/242.001-T.md": `---
id: 242.001-T
artifact_type: task
status: active
---

## File Budget

- docs/owned.md
`,
	} {
		path := filepath.Join(workspace, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "docs baseline")
	baseline := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "docs", "owned.md"), []byte("# Owned\n\nUpdated.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "unrelated.go"), []byte("package docs\n\nconst Value = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "mixed docs and production")
	head := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	var stdout, stderr strings.Builder
	rc := Run([]string{
		"workflow", "task-finish", "--workspace", workspace, "--shipment", "249-S",
		"--task", "242.001-T", "--head", head, "--owned", "docs/owned.md",
		"--since", baseline, "--runner", "go test ./...", "--json",
	}, &stdout, &stderr)
	if rc == 0 || !strings.Contains(stderr.String(), "outside the authoritative File Budget") {
		t.Fatalf("docs-only task hid production change: rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
}

func mustWorkflowGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
