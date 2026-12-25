package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestStageVerifyAdmitsOnlyBudgetsShipCanOwn(t *testing.T) {
	root := topoFixture(t, "main", "")
	holdWriteFile(t, root, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\n"+
		"title: Nine\ncustom_fields:\n  items: [9-F, 9.001-T]\n---\n")
	holdWriteFile(t, root, ".backlogit/queue/9-F.md", "---\nid: 9-F\nartifact_type: feature\nstatus: queued\n---\n")
	for _, tc := range []struct {
		name, budget, want string
	}{
		{name: "table", budget: "| File |\n| --- |\n| `value.go` |\n", want: "fail"},
		{name: "bullet", budget: "- `value.go`\n", want: "pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Left untracked on purpose: harvest output is not committed yet at admission.
			holdWriteFile(t, root, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\n"+
				"status: queued\n---\n\n## File Budget\n\n"+tc.budget)
			var out, diagnostics bytes.Buffer
			Run([]string{"stage", "verify", "--workspace", root, "--shipment", "9-S", "--json"}, &out, &diagnostics)
			var report struct {
				Checks []struct{ Name, Status, Message string } `json:"checks"`
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("decode report: %v: %s %s", err, &out, &diagnostics)
			}
			for _, check := range report.Checks {
				if check.Name == "file_budgets" {
					if check.Status != tc.want {
						t.Fatalf("file_budgets = %q (%s), want %q", check.Status, check.Message, tc.want)
					}
					return
				}
			}
			t.Fatalf("no file_budgets check: %s", &out)
		})
	}
}
