package gates

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/filebudget"
)

// The worktree gate must see exactly what Ship will own for an admitted budget.
func TestShipmentOwnedPathsMatchAdmission(t *testing.T) {
	const body = "```gsd stage verify``` must pass.\n\n## File Budget  \n- `b/two file.go`  \n- `a/[one].go`\n" +
		"<!-- note -->\n\n## Notes\n- `x/y.go`\n"
	owned, err := filebudget.Admit(body)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	queue := filepath.Join(root, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"9-S":     "---\nid: 9-S\nartifact_type: shipment\ncustom_fields:\n  items: [9.001-T]\n---\n",
		"9.001-T": "---\nid: 9.001-T\nartifact_type: task\n---\n\n" + body,
	} {
		if err := os.WriteFile(filepath.Join(queue, name+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ShipmentOwnedPaths(root, "9-S")
	if err != nil || !slices.Equal(got, owned) {
		t.Fatalf("ShipmentOwnedPaths = %v, %v; Admit = %v", got, err, owned)
	}
}

func TestCheckShipmentFileBudgets(t *testing.T) {
	const good = "## File Budget\n\n- `value.go`\n"
	task := func(id, kind, body string) string {
		return "---\nid: " + id + "\nartifact_type: " + kind + "\nstatus: queued\n---\n\n" + body
	}
	cases := []struct {
		name, items, want string
		files             map[string]string
	}{
		{name: "admitted", items: "9.001-T", files: map[string]string{"queue/9.001-T": task("9.001-T", "task", good)}},
		{name: "archived member skipped", items: "9.001-T", files: map[string]string{"archive/9.001-T": task("9.001-T", "task", "")}},
		{name: "archived feature with task ID rejected", items: "9.001-T", want: "artifact_type", files: map[string]string{"archive/9.001-T": task("9.001-T", "feature", good)}},
		{name: "archived task without type rejected", items: "9.001-T", want: "missing or unreadable", files: map[string]string{"archive/9.001-T": "---\nid: 9.001-T\n---\n"}},
		{name: "done queue member skipped", items: "9.001-T", files: map[string]string{"queue/9.001-T": strings.Replace(task("9.001-T", "task", ""), "queued", "done", 1)}},
		{name: "completed queue member skipped", items: "9.001-T", files: map[string]string{"queue/9.001-T": strings.Replace(task("9.001-T", "task", ""), "queued", "completed", 1)}},
		{name: "missing member", items: "9.001-T", want: "missing or unreadable"},
		{name: "no task members", items: "9-F", want: "no task members", files: map[string]string{"queue/9-F": task("9-F", "feature", "")}},
		{name: "task ID with another type", items: "9.001-T", want: "artifact_type", files: map[string]string{"queue/9.001-T": task("9.001-T", "Task", good)}},
		{name: "active table", items: "9.001-T", want: "9.001-T", files: map[string]string{"queue/9.001-T": strings.Replace(task("9.001-T", "task", "## File Budget\n| File |\n| --- |\n| `value.go` |\n"), "queued", "active", 1)}},
		{name: "hidden budget", items: "9.001-T", want: "code fence", files: map[string]string{"queue/9.001-T": task("9.001-T", "task", "```md\n## File Budget\n- `value.go`\n```\n")}},
		{
			name: "every failure reported", items: "9.001-T, 9.002-T", want: "9.002-T",
			files: map[string]string{"queue/9.001-T": task("9.001-T", "task", ""), "queue/9.002-T": task("9.002-T", "task", "")},
		},
		{
			// Ship ends frontmatter only at an exact "---" line, so the gate must too.
			name: "frontmatter split as Ship splits it", items: "9.001-T", want: ".github/workflows/release.yml",
			files: map[string]string{"queue/9.001-T": "---\nid: 9.001-T\nartifact_type: task\n--- \n" + good +
				"\n## Notes\n```\n---\n## File Budget\n- .github/workflows/release.yml\n```\n"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(rel, content string) {
				path := filepath.Join(root, ".backlogit", filepath.FromSlash(rel)+".md")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("queue/9-S", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ncustom_fields:\n  items: ["+tc.items+"]\n---\n")
			for rel, content := range tc.files {
				write(rel, content)
			}
			err := CheckShipmentFileBudgets(root, "9-S")
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("CheckShipmentFileBudgets = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCheckTaskFileBudgetRejectsArchivedNonTask(t *testing.T) {
	for _, tc := range []struct{ name, kind, want string }{
		{"archived task", "task", ""},
		{"archived feature", "feature", "artifact_type"},
		{"archived missing type", "", "missing or unreadable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
			archive := filepath.Join(root, ".backlogit", "archive")
			if err := os.MkdirAll(archive, 0o755); err != nil {
				t.Fatal(err)
			}
			raw := "---\nid: 9.001-T\n"
			if tc.kind != "" {
				raw += "artifact_type: " + tc.kind + "\n"
			}
			raw += "---\n\n## File Budget\n- `value.go`\n"
			if err := os.WriteFile(filepath.Join(archive, "9.001-T.md"), []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := CheckTaskFileBudget(root, "9.001-T")
			if tc.want == "" {
				if err != nil || result.Status != "skipped" || !slices.Equal(result.Paths, []string{"value.go"}) {
					t.Fatalf("archived task: %+v %v", result, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("archived non-task: %+v %v, want %q", result, err, tc.want)
			}
		})
	}
}

func TestBudgetAdmissionRefusesUnreadableQueueBeforeArchive(t *testing.T) {
	for _, name := range []string{"queue parent is file", "queue task is directory"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("BACKLOGIT_WORKSPACE_DIR", ".backlogit")
			storage := filepath.Join(root, ".backlogit")
			archive := filepath.Join(storage, "archive")
			if err := os.MkdirAll(archive, 0o755); err != nil {
				t.Fatal(err)
			}
			for id, raw := range map[string]string{
				"9-S":     "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ncustom_fields:\n  items: [9.001-T]\n---\n",
				"9.001-T": "---\nid: 9.001-T\nartifact_type: task\nstatus: done\n---\n",
			} {
				if err := os.WriteFile(filepath.Join(archive, id+".md"), []byte(raw), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			queue := filepath.Join(storage, "queue")
			if name == "queue parent is file" {
				if err := os.WriteFile(queue, []byte("unreadable"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if err := os.MkdirAll(filepath.Join(queue, "9.001-T.md"), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := CheckTaskFileBudget(root, "9.001-T"); err == nil || !strings.Contains(err.Error(), "unreadable") {
				t.Fatalf("task admission: %v", err)
			}
			if err := CheckShipmentFileBudgets(root, "9-S"); err == nil || !strings.Contains(err.Error(), "unreadable") {
				t.Fatalf("shipment admission: %v", err)
			}
		})
	}
}
