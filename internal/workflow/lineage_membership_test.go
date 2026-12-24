package workflow

import (
	"context"
	"strings"
	"testing"

	reviewdomain "github.com/softwaresalt/GSD/internal/review"
)

const workflowMembershipShipmentID = "254-S"

type workflowCloseReceiptMembershipFixture struct {
	workspace string
	anchor    string
	head      string
}

func TestCloseReceiptMembershipResolvesAtPrecheckHead(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
			".backlogit/queue/254.001-T.md": workflowMembershipTask(
				"254.001-T", "active", "internal/member.go",
			),
		},
		"internal/member.go",
	)
	f.commitHead(
		t,
		[]string{"254-F", "254.000-T", "254.001-T"},
		nil,
	)

	_, err := precheckInBranchWorkflowReviewReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, f.anchor,
	)
	if err != nil && !strings.Contains(err.Error(), "post-anchor carry-forward path") {
		t.Fatalf("precheck did not resolve membership at HEAD for anchor-owned path: %v", err)
	}
	// The membership decision itself, isolated from post-anchor carry-forward
	// (the manifest edit is a .backlogit lifecycle change owned by 254.002-T).
	if err := f.validate(t, f.head); err != nil {
		t.Fatalf("membership at HEAD did not resolve the anchor-owned path: %v", err)
	}
}

func TestCloseReceiptMembershipOutOfBudgetStillRejected(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
			".backlogit/queue/254.001-T.md": workflowMembershipTask(
				"254.001-T", "active", "internal/member.go",
			),
		},
		"internal/outside.go",
	)
	f.commitHead(t, []string{"254-F", "254.000-T", "254.001-T"}, nil)

	err := f.validate(t, f.head)
	assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
}

func TestCloseReceiptMembershipExcludesTasksAbsentAtAnchor(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
		},
		"internal/late.go",
	)
	f.commitHead(
		t,
		[]string{"254-F", "254.000-T", "254.002-T"},
		map[string]string{
			".backlogit/queue/254.002-T.md": workflowMembershipTask(
				"254.002-T", "active", "internal/late.go",
			),
		},
	)

	err := f.validate(t, f.head)
	assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
}

func TestCloseReceiptMembershipExcludesArchivedOrTerminalTaskAddedAfterAnchor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rel    string
		status string
	}{
		{
			name:   "archive-resident",
			rel:    ".backlogit/archive/254.003-T.md",
			status: "active",
		},
		{
			name:   "terminal",
			rel:    ".backlogit/queue/254.003-T.md",
			status: "done",
		},
		{
			name:   "unknown-status",
			rel:    ".backlogit/queue/254.003-T.md",
			status: "frozen",
		},
		{
			name:   "missing-status",
			rel:    ".backlogit/queue/254.003-T.md",
			status: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWorkflowCloseReceiptMembershipFixture(
				t,
				[]string{"254-F", "254.000-T"},
				map[string]string{
					".backlogit/queue/254.000-T.md": workflowMembershipTask(
						"254.000-T", "active", "internal/base.go",
					),
					tc.rel: workflowMembershipTask(
						"254.003-T", tc.status, "internal/excluded.go",
					),
				},
				"internal/excluded.go",
			)
			f.commitHead(t, []string{"254-F", "254.000-T", "254.003-T"}, nil)

			err := f.validate(t, f.head)
			assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
		})
	}
}

func TestCloseReceiptMembershipKeepsAnchorBudget(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.004-T"},
		map[string]string{
			".backlogit/queue/254.004-T.md": workflowMembershipTask(
				"254.004-T", "active", "internal/original.go",
			),
		},
		"internal/widened.go",
	)
	f.commitHead(
		t,
		[]string{"254-F", "254.004-T"},
		map[string]string{
			".backlogit/queue/254.004-T.md": workflowMembershipTask(
				"254.004-T", "active", "internal/original.go", "internal/widened.go",
			),
		},
	)

	err := f.validate(t, f.head)
	assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
}

func TestCloseReceiptMembershipEmptyRefKeepsLegacyBehavior(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
			".backlogit/queue/254.005-T.md": workflowMembershipTask(
				"254.005-T", "active", "internal/legacy.go",
			),
		},
		"internal/legacy.go",
	)
	f.commitHead(t, []string{"254-F", "254.000-T", "254.005-T"}, nil)

	err := f.validate(t, "")
	assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
}

func TestCloseReceiptMembershipRejectsTaskRecordAuthoredByAnchor(t *testing.T) {
	// A HEAD-only member whose record the anchor commit itself created or
	// changed must not contribute its File Budget: the anchor would
	// authorize its own delta.
	for _, tc := range []struct {
		name     string
		baseline map[string]string
		writes   map[string]string
	}{
		{
			name:     "created-by-anchor",
			baseline: map[string]string{},
			writes: map[string]string{
				".backlogit/queue/254.009-T.md": workflowMembershipTask(
					"254.009-T", "queued", "internal/self_authorized.go", ".backlogit/queue/254.009-T.md",
				),
			},
		},
		{
			name: "budget-widened-by-anchor",
			baseline: map[string]string{
				".backlogit/queue/254.009-T.md": workflowMembershipTask(
					"254.009-T", "queued", "internal/planned.go", ".backlogit/queue/254.009-T.md",
				),
			},
			writes: map[string]string{
				".backlogit/queue/254.009-T.md": workflowMembershipTask(
					"254.009-T", "queued", "internal/planned.go", ".backlogit/queue/254.009-T.md", "internal/self_authorized.go",
				),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseline := map[string]string{
				".backlogit/queue/254.000-T.md": workflowMembershipTask(
					"254.000-T", "active", "internal/base.go",
				),
			}
			for rel, content := range tc.baseline {
				baseline[rel] = content
			}
			f := newWorkflowCloseReceiptMembershipFixtureWithAnchorWrites(
				t,
				[]string{"254-F", "254.000-T"},
				baseline,
				tc.writes,
				"internal/self_authorized.go",
			)
			f.commitHead(t, []string{"254-F", "254.000-T", "254.009-T"}, nil)

			err := f.validate(t, f.head)
			assertWorkflowMembershipError(t, err, "outside the shipment File Budget")
		})
	}
}

func TestCloseReceiptMembershipRequiresTaskMember(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F"},
		map[string]string{
			".backlogit/queue/254.006-T.md": workflowMembershipTask(
				"254.006-T", "done", "internal/terminal.go",
			),
		},
		"internal/terminal.go",
	)
	f.commitHead(t, []string{"254-F", "254.006-T"}, nil)

	err := f.validate(t, f.head)
	assertWorkflowMembershipError(t, err, "shipment manifest has no task members")
}

func TestCloseReceiptMembershipRecordMatchesPrecheck(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
			".backlogit/queue/254.007-T.md": workflowMembershipTask(
				"254.007-T", "active", "internal/agreement.go",
			),
		},
		"internal/agreement.go",
	)
	f.commitHead(t, []string{"254-F", "254.000-T", "254.007-T"}, nil)
	f.installReviewReceipt(t)

	_, precheckErr := precheckInBranchWorkflowReviewReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, f.anchor,
	)
	recordErr := recordInBranchWorkflowReviewReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, f.anchor,
	)
	if recordErr != nil ||
		(precheckErr != nil && !strings.Contains(precheckErr.Error(), "post-anchor carry-forward path")) {
		t.Fatalf(
			"precheck and record did not agree on accepting shared HEAD membership: precheck=%v record=%v",
			precheckErr,
			recordErr,
		)
	}
}

func newWorkflowCloseReceiptMembershipFixture(
	t *testing.T,
	anchorMembers []string,
	anchorRecords map[string]string,
	changedPath string,
) *workflowCloseReceiptMembershipFixture {
	t.Helper()
	return newWorkflowCloseReceiptMembershipFixtureWithAnchorWrites(
		t, anchorMembers, anchorRecords, nil, changedPath,
	)
}

// newWorkflowCloseReceiptMembershipFixtureWithAnchorWrites is the fixture
// builder where the anchor commit itself may also write backlog records
// (anchorWrites), modelling an anchor that authors or edits a task record.
func newWorkflowCloseReceiptMembershipFixtureWithAnchorWrites(
	t *testing.T,
	anchorMembers []string,
	anchorRecords map[string]string,
	anchorWrites map[string]string,
	changedPath string,
) *workflowCloseReceiptMembershipFixture {
	t.Helper()
	workspace := t.TempDir()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	installWorkflowBacklogitConfig(t, workspace)
	writeWorkflowHarnessFile(t, workspace, changedPath, "package membership\n\nconst Before = true\n")
	writeWorkflowMembershipManifest(t, workspace, anchorMembers)
	for rel, content := range anchorRecords {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture baseline")

	writeWorkflowHarnessFile(t, workspace, changedPath, "package membership\n\nconst After = true\n")
	mustWorkflowGit(t, workspace, "add", changedPath)
	for rel, content := range anchorWrites {
		writeWorkflowHarnessFile(t, workspace, rel, content)
		mustWorkflowGit(t, workspace, "add", rel)
	}
	mustWorkflowGit(t, workspace, "commit", "-qm", "immutable code anchor")
	anchor := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")
	return &workflowCloseReceiptMembershipFixture{
		workspace: workspace,
		anchor:    anchor,
	}
}

func (f *workflowCloseReceiptMembershipFixture) commitHead(
	t *testing.T,
	members []string,
	records map[string]string,
) {
	t.Helper()
	writeWorkflowMembershipManifest(t, f.workspace, members)
	for rel, content := range records {
		writeWorkflowHarnessFile(t, f.workspace, rel, content)
	}
	mustWorkflowGit(t, f.workspace, "add", ".")
	mustWorkflowGit(t, f.workspace, "commit", "-qm", "membership at HEAD")
	f.head = mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
}

func (f *workflowCloseReceiptMembershipFixture) validate(
	t *testing.T,
	membershipRef string,
) error {
	t.Helper()
	changed, err := workflowSingleCommitChangedPaths(
		context.Background(), f.workspace, f.anchor,
	)
	if err != nil {
		t.Fatal(err)
	}
	return validateWorkflowReviewReceiptRequest(
		context.Background(),
		workflowReviewReceiptWriterRequest{
			Workspace:     f.workspace,
			ShipmentID:    workflowMembershipShipmentID,
			FixCommitSHA:  f.anchor,
			MembershipRef: membershipRef,
			ChangedPaths:  changed,
			ClosureSource: "in_branch_close_bundle",
		},
	)
}

func (f *workflowCloseReceiptMembershipFixture) installReviewReceipt(t *testing.T) {
	t.Helper()
	receipt := reviewdomain.ReviewCycleReceipt{
		SchemaVersion:       reviewdomain.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          workflowMembershipShipmentID,
		SubjectID:           "254-F",
		BaseOID:             f.anchor,
		Cycle1HeadOID:       f.anchor,
		DistinctModelRoutes: reviewdomain.MinAdversarialDistinctModels,
	}
	if _, err := reviewdomain.WriteReviewCycleReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, receipt,
	); err != nil {
		t.Fatal(err)
	}
}

func writeWorkflowMembershipManifest(
	t *testing.T,
	workspace string,
	members []string,
) {
	t.Helper()
	var items strings.Builder
	for _, member := range members {
		items.WriteString("    - ")
		items.WriteString(member)
		items.WriteByte('\n')
	}
	writeWorkflowHarnessFile(
		t,
		workspace,
		".backlogit/queue/254-S.md",
		"---\nid: 254-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n"+items.String()+"---\n",
	)
}

func workflowMembershipTask(taskID, status string, owned ...string) string {
	var budget strings.Builder
	for _, rel := range owned {
		budget.WriteString("- ")
		budget.WriteString(rel)
		budget.WriteByte('\n')
	}
	return "---\nid: " + taskID +
		"\nartifact_type: task\nstatus: " + status +
		"\n---\n\n## File Budget\n\n" + budget.String()
}

func assertWorkflowMembershipError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("membership validation accepted a delta that should be rejected; want error containing %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("membership validation error = %q, want substring %q", err, want)
	}
}
