package workflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const workflowLifecycleShipmentID = "260-S"

type workflowLifecycleFixture struct {
	workspace string
	anchor    string
	head      string
}

func TestCarryForwardAllowsQueueToArchiveLifecycleMove(t *testing.T) {
	f := newWorkflowLifecycleFixture(t, map[string]string{
		".backlogit/queue/260.001-T.md": workflowLifecycleRecord(
			"260.001-T", "task", "active", "",
			"internal/workflow/lineage.go",
		),
	})
	f.move(t, ".backlogit/queue/260.001-T.md", ".backlogit/archive/260.001-T.md", "done")

	err := workflowLifecycleCarryForwardCheck(
		context.Background(), f.workspace, ".backlogit", f.anchor, f.head,
		[]string{
			".backlogit/queue/260.001-T.md",
			".backlogit/archive/260.001-T.md",
		},
	)
	if err != nil {
		t.Fatalf("lifecycle queue-to-archive move was rejected: %v", err)
	}
}

func TestCarryForwardAllowsItemsWithoutFileBudget(t *testing.T) {
	for _, tc := range []struct {
		id, artifactType string
	}{
		{id: "260-F", artifactType: "feature"},
		{id: workflowLifecycleShipmentID, artifactType: "shipment"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			anchorPath := ".backlogit/queue/" + tc.id + ".md"
			headPath := ".backlogit/archive/" + tc.id + ".md"
			body := workflowLifecycleRecord(tc.id, tc.artifactType, "active", "", "")
			f := newWorkflowLifecycleFixture(t, map[string]string{anchorPath: body})
			f.move(t, anchorPath, headPath, "shipped")

			err := workflowLifecycleCarryForwardCheck(
				context.Background(), f.workspace, ".backlogit", f.anchor, f.head,
				[]string{anchorPath, headPath},
			)
			if err != nil {
				t.Fatalf("%s without a File Budget was rejected: %v", tc.artifactType, err)
			}
		})
	}
}

func TestPrecheckAcceptsRealShapedLifecycleAfterAnchor(t *testing.T) {
	workspace := t.TempDir()
	initWorkflowLifecycleRepository(t, workspace)
	writeWorkflowHarnessFile(t, workspace, "internal/workflow/lineage.go", "package workflow\n\nconst Before = true\n")
	writeWorkflowHarnessFile(
		t, workspace,
		".backlogit/queue/"+workflowLifecycleShipmentID+".md",
		workflowLifecycleShipmentRecord(
			workflowLifecycleShipmentID, "active",
			[]string{"260-F", "260.000-T"},
			"baseline",
		),
	)
	feature := workflowLifecycleRecord("260-F", "feature", "active", "", "")
	movedTask := workflowLifecycleRecord(
		"260.000-T", "task", "active", "",
		"internal/old.go",
	)
	anchorTask := workflowLifecycleRecord(
		"260.001-T", "task", "active", "",
		"internal/workflow/lineage.go",
	)
	claimsTask := workflowLifecycleRecord(
		"260.002-T", "task", "active", "",
		"internal/workflow/claims.go",
	)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/260-F.md", feature)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/260.000-T.md", movedTask)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/260.001-T.md", anchorTask)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/260.002-T.md", claimsTask)
	writeWorkflowHarnessFile(
		t, workspace,
		".backlogit/checkpoints/checkpoint-260.json",
		`{"schema_version":1,"agent":"stage","status":"pending"}`,
	)
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "fixture baseline")

	writeWorkflowHarnessFile(t, workspace, "internal/workflow/lineage.go", "package workflow\n\nconst After = true\n")
	mustWorkflowGit(t, workspace, "add", "internal/workflow/lineage.go")
	mustWorkflowGit(t, workspace, "commit", "-qm", "immutable code anchor")
	anchor := mustWorkflowGit(t, workspace, "rev-parse", "HEAD")

	writeWorkflowHarnessFile(
		t, workspace,
		".backlogit/queue/260.002-T.md",
		workflowLifecycleRecordWithFields(
			"260.002-T", "task", "active",
			[]string{"internal/workflow/claims.go"},
			map[string]any{"scheduler_baseline_claim": "stage-260"},
		),
	)
	moveWorkflowLifecycleRecord(t, workspace,
		".backlogit/queue/260.000-T.md",
		".backlogit/archive/260.000-T.md",
		workflowLifecycleRecord("260.000-T", "task", "done", "", "internal/old.go"),
	)
	moveWorkflowLifecycleRecord(t, workspace,
		".backlogit/queue/260-F.md",
		".backlogit/archive/260-F.md",
		workflowLifecycleRecord("260-F", "feature", "shipped", "", ""),
	)
	manifest := workflowLifecycleShipmentRecord(
		workflowLifecycleShipmentID, "active",
		[]string{"260-F", "260.000-T", "260.001-T", "260.002-T"},
		"claimed-by-stage",
	)
	writeWorkflowHarnessFile(t, workspace, ".backlogit/queue/"+workflowLifecycleShipmentID+".md", manifest)
	writeWorkflowHarnessFile(
		t, workspace,
		".backlogit/checkpoints/checkpoint-260.json",
		`{"schema_version":1,"agent":"stage","status":"resolved"}`,
	)
	writeWorkflowHarnessFile(
		t, workspace,
		".backlogit/archive/stash.jsonl",
		"{\"id\":\"stash-260\",\"reason\":\"lifecycle-test\"}\n",
	)
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "260-S lifecycle carry-forward")

	_, err := precheckInBranchWorkflowReviewReceipt(
		context.Background(), workspace, workflowLifecycleShipmentID, anchor,
	)
	if err != nil {
		t.Fatalf("real-shaped post-anchor lifecycle history was rejected: %v", err)
	}
}

func TestCarryForwardRejectsFileBudgetEdit(t *testing.T) {
	for _, tc := range []struct {
		name       string
		anchorBody string
		headBody   string
	}{
		{
			name:       "changed",
			anchorBody: workflowLifecycleRecord("260.003-T", "task", "active", "", "internal/a.go"),
			headBody:   workflowLifecycleRecord("260.003-T", "task", "active", "", "internal/b.go"),
		},
		{
			name:       "anchor-only",
			anchorBody: workflowLifecycleRecord("260.003-T", "task", "active", "", "internal/a.go"),
			headBody:   workflowLifecycleRecord("260.003-T", "task", "active", "", ""),
		},
		{
			name:       "head-only",
			anchorBody: workflowLifecycleRecord("260.003-T", "task", "active", "", ""),
			headBody:   workflowLifecycleRecord("260.003-T", "task", "active", "", "internal/a.go"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rel := ".backlogit/queue/260.003-T.md"
			f := newWorkflowLifecycleFixture(t, map[string]string{rel: tc.anchorBody})
			f.commit(t, map[string]string{rel: tc.headBody})
			assertWorkflowLifecycleRejected(t, f, []string{rel})
		})
	}
}

func TestCarryForwardRejectsFileBudgetSyntaxSmuggling(t *testing.T) {
	rel := ".backlogit/queue/260.006-T.md"
	base := workflowLifecycleRecord(
		"260.006-T", "task", "active", "", "internal/a.go",
	)
	for _, tc := range []struct {
		name string
		head string
	}{
		{
			name: "star-bullet-added",
			head: base + "* `internal/new.go`\n",
		},
		{
			name: "indented-heading-bullet-added",
			head: base + "   ### Notes\n* `internal/new.go`\n",
		},
		{
			name: "second-section-added",
			head: base + "\n### File Budget\n\n- `internal/extra.go`\n",
		},
		{
			name: "heading-level-variant",
			head: base + "\n# file budget\n\n- internal/other.go\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWorkflowLifecycleFixture(t, map[string]string{rel: base})
			f.commit(t, map[string]string{rel: tc.head})
			assertWorkflowLifecycleRejected(t, f, []string{rel})
		})
	}
}

func TestCarryForwardRejectsAllowedFilesEdit(t *testing.T) {
	rel := ".backlogit/queue/260.004-T.md"
	plain := workflowLifecycleRecord(
		"260.004-T", "task", "active", "",
		"internal/workflow/lineage.go",
	)
	original := workflowLifecycleRecordWithFields(
		"260.004-T", "task", "active",
		[]string{"internal/workflow/lineage.go"},
		map[string]any{"allowed_files": []any{"internal/workflow/lineage.go"}},
	)
	changed := workflowLifecycleRecordWithFields(
		"260.004-T", "task", "active",
		[]string{"internal/workflow/lineage.go"},
		map[string]any{"allowed_files": []any{"internal/workflow/other.go"}},
	)
	for _, tc := range []struct {
		name, anchor, head string
	}{
		{name: "changed", anchor: original, head: changed},
		{name: "anchor-only", anchor: original, head: plain},
		{name: "head-only", anchor: plain, head: original},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWorkflowLifecycleFixture(t, map[string]string{rel: tc.anchor})
			f.commit(t, map[string]string{rel: tc.head})
			assertWorkflowLifecycleRejected(t, f, []string{rel})
		})
	}
}

func TestCarryForwardRejectsItemAbsentAtAnchor(t *testing.T) {
	rel := ".backlogit/queue/260.005-T.md"
	f := newWorkflowLifecycleFixture(t, nil)
	f.commit(t, map[string]string{
		rel: workflowLifecycleRecord(
			"260.005-T", "task", "active", "",
			"internal/workflow/new.go",
		),
	})
	assertWorkflowLifecycleRejected(t, f, []string{rel})
}

func TestCarryForwardRejectsNonRegularOrNestedRecord(t *testing.T) {
	t.Run("symlink", func(t *testing.T) {
		rel := ".backlogit/queue/260.006-T.md"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.006-T", "task", "active", "", "internal/a.go"),
		})
		linkBlob := ".link-260.006"
		writeWorkflowHarnessFile(t, f.workspace, linkBlob, "target.md")
		oid := mustWorkflowGit(t, f.workspace, "hash-object", "-w", linkBlob)
		mustWorkflowGit(t, f.workspace, "update-index", "--add", "--cacheinfo", "120000,"+oid+","+rel)
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "replace lifecycle record with symlink")
		f.head = mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})

	t.Run("executable", func(t *testing.T) {
		rel := ".backlogit/queue/260.007-T.md"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.007-T", "task", "active", "", "internal/a.go"),
		})
		mustWorkflowGit(t, f.workspace, "update-index", "--chmod=+x", rel)
		mustWorkflowGit(t, f.workspace, "commit", "-qm", "mark lifecycle record executable")
		f.head = mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})

	t.Run("nested", func(t *testing.T) {
		rel := ".backlogit/queue/nested/260.008-T.md"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.008-T", "task", "active", "", "internal/a.go"),
		})
		f.commit(t, map[string]string{
			rel: workflowLifecycleRecord("260.008-T", "task", "done", "", "internal/a.go"),
		})
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})

	t.Run("non-markdown", func(t *testing.T) {
		rel := ".backlogit/queue/260.009-T.txt"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.009-T", "task", "active", "", "internal/a.go"),
		})
		f.commit(t, map[string]string{
			rel: workflowLifecycleRecord("260.009-T", "task", "done", "", "internal/a.go"),
		})
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})

	t.Run("id-change", func(t *testing.T) {
		rel := ".backlogit/queue/260.010-T.md"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.010-T", "task", "active", "", "internal/a.go"),
		})
		f.commit(t, map[string]string{
			rel: workflowLifecycleRecord("260.011-T", "task", "done", "", "internal/a.go"),
		})
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})

	t.Run("artifact-type-change", func(t *testing.T) {
		rel := ".backlogit/queue/260.012-T.md"
		f := newWorkflowLifecycleFixture(t, map[string]string{
			rel: workflowLifecycleRecord("260.012-T", "task", "active", "", "internal/a.go"),
		})
		f.commit(t, map[string]string{
			rel: workflowLifecycleRecord("260.012-T", "feature", "done", "", "internal/a.go"),
		})
		assertWorkflowLifecycleRejected(t, f, []string{rel})
	})
}

func TestCarryForwardRejectsOtherBacklogPaths(t *testing.T) {
	for _, rel := range []string{
		".backlogit/config.yaml",
		".backlogit/queue/note.txt",
		".backlogit/checkpoints/note.json",
		".backlogit/queue/invalid.md",
	} {
		t.Run(strings.ReplaceAll(rel, "/", "-"), func(t *testing.T) {
			f := newWorkflowLifecycleFixture(t, map[string]string{rel: "before\n"})
			f.commit(t, map[string]string{rel: "after\n"})
			assertWorkflowLifecycleRejected(t, f, []string{rel})
		})
	}
}

func TestCarryForwardKeepsProseAndStashRules(t *testing.T) {
	f := newWorkflowCloseReceiptMembershipFixture(
		t,
		[]string{"254-F", "254.000-T"},
		map[string]string{
			".backlogit/queue/254.000-T.md": workflowMembershipTask(
				"254.000-T", "active", "internal/base.go",
			),
		},
		"internal/base.go",
	)
	writeWorkflowHarnessFile(t, f.workspace, "docs/closure/254-S.md", "# Closure\n\nReady.\n")
	writeWorkflowHarnessFile(t, f.workspace, ".backlogit/stash.jsonl", "{\"id\":\"stash-254\"}\n")
	writeWorkflowHarnessFile(t, f.workspace, ".backlogit/archive/stash.jsonl", "{\"id\":\"stash-254-archive\"}\n")
	mustWorkflowGit(t, f.workspace, "add", ".")
	mustWorkflowGit(t, f.workspace, "commit", "-qm", "prose and stash carry-forward")

	_, err := precheckInBranchWorkflowReviewReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, f.anchor,
	)
	if err != nil {
		t.Fatalf("existing prose and stash exceptions changed: %v", err)
	}

	writeWorkflowHarnessFile(t, f.workspace, "internal/not-owned.go", "package lifecycle\n")
	mustWorkflowGit(t, f.workspace, "add", "internal/not-owned.go")
	mustWorkflowGit(t, f.workspace, "commit", "-qm", "non-prose carry-forward")
	_, err = precheckInBranchWorkflowReviewReceipt(
		context.Background(), f.workspace, workflowMembershipShipmentID, f.anchor,
	)
	if err == nil || !strings.Contains(err.Error(),
		"post-anchor carry-forward path internal/not-owned.go is not validated") {
		t.Fatalf("ordinary non-prose path did not keep the existing rejection: %v", err)
	}
}

func TestCarryForwardAllowsCheckpointJSON(t *testing.T) {
	rel := ".backlogit/checkpoints/checkpoint-260.json"
	f := newWorkflowLifecycleFixture(t, map[string]string{
		rel: `{"schema_version":1,"agent":"stage","status":"pending"}`,
	})
	f.commit(t, map[string]string{
		rel: `{"schema_version":1,"agent":"stage","status":"resolved"}`,
	})

	err := workflowLifecycleCarryForwardCheck(
		context.Background(), f.workspace, ".backlogit", f.anchor, f.head,
		[]string{rel},
	)
	if err != nil {
		t.Fatalf("valid checkpoint JSON was rejected: %v", err)
	}
}

func TestCarryForwardRejectsInvalidCheckpointJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		rel  string
		body string
	}{
		{
			name: "null",
			rel:  ".backlogit/checkpoints/checkpoint-null.json",
			body: "null\n",
		},
		{
			name: "array",
			rel:  ".backlogit/checkpoints/checkpoint-array.json",
			body: `[{"schema_version":1,"agent":"stage","status":"resolved"}]`,
		},
		{
			name: "missing-schema-version",
			rel:  ".backlogit/checkpoints/checkpoint-schema.json",
			body: `{"agent":"stage","status":"resolved"}`,
		},
		{
			name: "oversized",
			rel:  ".backlogit/checkpoints/checkpoint-large.json",
			body: `{"schema_version":1,"agent":"stage","status":"resolved","padding":"` +
				strings.Repeat("x", (1<<20)+1) + `"}`,
		},
		{
			name: "nested",
			rel:  ".backlogit/checkpoints/nested/checkpoint-nested.json",
			body: `{"schema_version":1,"agent":"stage","status":"resolved"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWorkflowLifecycleFixture(t, map[string]string{
				tc.rel: `{"schema_version":1,"agent":"stage","status":"pending"}`,
			})
			f.commit(t, map[string]string{tc.rel: tc.body})
			assertWorkflowLifecycleRejected(t, f, []string{tc.rel})
		})
	}
}

func newWorkflowLifecycleFixture(
	t *testing.T,
	anchorFiles map[string]string,
) *workflowLifecycleFixture {
	t.Helper()
	workspace := t.TempDir()
	initWorkflowLifecycleRepository(t, workspace)
	writeWorkflowHarnessFile(t, workspace, "fixture.txt", "anchor\n")
	for rel, content := range anchorFiles {
		writeWorkflowHarnessFile(t, workspace, rel, content)
	}
	mustWorkflowGit(t, workspace, "add", ".")
	mustWorkflowGit(t, workspace, "commit", "-qm", "lifecycle anchor")
	return &workflowLifecycleFixture{
		workspace: workspace,
		anchor:    mustWorkflowGit(t, workspace, "rev-parse", "HEAD"),
	}
}

func initWorkflowLifecycleRepository(t *testing.T, workspace string) {
	t.Helper()
	mustWorkflowGit(t, workspace, "init", "-q")
	mustWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustWorkflowGit(t, workspace, "config", "user.name", "Test")
	installWorkflowBacklogitConfig(t, workspace)
}

func (f *workflowLifecycleFixture) commit(
	t *testing.T,
	files map[string]string,
) {
	t.Helper()
	for rel, content := range files {
		writeWorkflowHarnessFile(t, f.workspace, rel, content)
	}
	mustWorkflowGit(t, f.workspace, "add", ".")
	mustWorkflowGit(t, f.workspace, "commit", "-qm", "lifecycle carry-forward")
	f.head = mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
}

func (f *workflowLifecycleFixture) move(
	t *testing.T,
	from, to, status string,
) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(f.workspace, filepath.FromSlash(from)))
	if err != nil {
		t.Fatal(err)
	}
	headBody := strings.Replace(string(body), "status: active", "status: "+status, 1)
	moveWorkflowLifecycleRecord(t, f.workspace, from, to, headBody)
	mustWorkflowGit(t, f.workspace, "add", ".")
	mustWorkflowGit(t, f.workspace, "commit", "-qm", "move lifecycle item")
	f.head = mustWorkflowGit(t, f.workspace, "rev-parse", "HEAD")
}

func moveWorkflowLifecycleRecord(
	t *testing.T,
	workspace, from, to, body string,
) {
	t.Helper()
	if err := os.Remove(filepath.Join(workspace, filepath.FromSlash(from))); err != nil {
		t.Fatal(err)
	}
	writeWorkflowHarnessFile(t, workspace, to, body)
}

func assertWorkflowLifecycleRejected(
	t *testing.T,
	f *workflowLifecycleFixture,
	paths []string,
) {
	t.Helper()
	err := workflowLifecycleCarryForwardCheck(
		context.Background(), f.workspace, ".backlogit", f.anchor, f.head, paths,
	)
	if err == nil {
		t.Fatalf("invalid lifecycle carry-forward was accepted for %q", paths)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%q", paths[0])) {
		t.Fatalf("lifecycle rejection did not identify the refused path %q: %v", paths[0], err)
	}
}

func workflowLifecycleRecord(
	id, artifactType, status, custom string,
	owned ...string,
) string {
	var body strings.Builder
	body.WriteString("---\nid: ")
	body.WriteString(id)
	body.WriteString("\nartifact_type: ")
	body.WriteString(artifactType)
	body.WriteString("\nstatus: ")
	body.WriteString(status)
	body.WriteByte('\n')
	if custom != "" {
		body.WriteString(custom)
		body.WriteByte('\n')
	}
	body.WriteString("---\n")
	if len(owned) == 0 || (len(owned) == 1 && owned[0] == "") {
		return body.String()
	}
	body.WriteString("\n## File Budget\n\n")
	for _, rel := range owned {
		body.WriteString("- ")
		body.WriteString(rel)
		body.WriteByte('\n')
	}
	return body.String()
}

func workflowLifecycleRecordWithFields(
	id, artifactType, status string,
	owned []string,
	customFields map[string]any,
) string {
	var custom strings.Builder
	if len(customFields) > 0 {
		custom.WriteString("custom_fields:\n")
		for key, value := range customFields {
			switch typed := value.(type) {
			case []any:
				custom.WriteString("  ")
				custom.WriteString(key)
				custom.WriteString(":\n")
				for _, item := range typed {
					custom.WriteString("    - ")
					fmt.Fprint(&custom, item)
					custom.WriteByte('\n')
				}
			default:
				custom.WriteString("  ")
				custom.WriteString(key)
				custom.WriteString(": ")
				fmt.Fprint(&custom, value)
				custom.WriteByte('\n')
			}
		}
	}
	return workflowLifecycleRecord(id, artifactType, status, strings.TrimSpace(custom.String()), owned...)
}

func workflowLifecycleShipmentRecord(
	id, status string,
	items []string,
	claim string,
) string {
	var custom strings.Builder
	custom.WriteString("custom_fields:\n  items:\n")
	for _, item := range items {
		custom.WriteString("    - ")
		custom.WriteString(item)
		custom.WriteByte('\n')
	}
	custom.WriteString("  scheduler_baseline_claim: ")
	custom.WriteString(claim)
	return workflowLifecycleRecord(id, "shipment", status, custom.String())
}
