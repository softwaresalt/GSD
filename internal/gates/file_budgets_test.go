package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
		{name: "missing member", items: "9.001-T", want: "missing or unreadable"},
		{name: "no task members", items: "9-F", want: "no task members", files: map[string]string{"queue/9-F": task("9-F", "feature", "")}},
		{name: "task ID with another type", items: "9.001-T", want: "artifact_type", files: map[string]string{"queue/9.001-T": task("9.001-T", "Task", good)}},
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
