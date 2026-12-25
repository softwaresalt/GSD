package art

import (
	"slices"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/filebudget"
)

func TestART02CountsEveryPathShipOwns(t *testing.T) {
	root := newArt02Workspace(t)
	rel := art02QueueDir + "/200.001-T.md"
	writeArt02File(t, root, rel, "---\nartifact_type: task\nid: 200.001-T\nlabels:\n    - harness-surface:none\n"+
		"parent_id: 200-F\nstatus: queued\ntitle: \"Nested\"\n---\n\nImplement the unit.\n\n"+
		"## File Budget\n- `a/1.go`\n  - `a/2.go`\n  - `a/3.go`\n  - `a/4.go`\n\n## Acceptance Criteria\n1. Works.\n")
	findings := findingsTouching(DetectART02(detectors.NewDetectorContext(root)), rel)
	requireArt02Finding(t, findings, "file budget", rel)
}

// The completeness check must see exactly what Ship will own for an admitted budget.
func TestART02BudgetPathsMatchAdmission(t *testing.T) {
	const budget = "## File Budget\n- `b/two file.go`\n- `a/[one].go`\n<!-- note -->\n\n## Notes\n- `x/y.go`\n"
	for name, body := range map[string]string{
		"plain":                   budget,
		"inline triple backticks": "```gsd stage verify``` must pass.\n\n" + budget,
		"mismatched fences":       "```md\n```go\n```\n\n" + budget,
	} {
		t.Run(name, func(t *testing.T) {
			owned, err := filebudget.Admit(body)
			if err != nil {
				t.Fatal(err)
			}
			if got := art02ItemBudgetPaths(art02Item{Body: body}); !slices.Equal(got, owned) {
				t.Fatalf("art02ItemBudgetPaths = %v, Admit = %v", got, owned)
			}
		})
	}
}

func TestART02RejectsFileBudgetsShipCannotOwn(t *testing.T) {
	cases := map[string]string{
		"table":      "## File Budget\n\n| File |\n| --- |\n| `internal/a/a.go` |\n",
		"annotated":  "## File Budget\n- `internal/a/a.go` (new)\n",
		"star":       "## File Budget\n- `internal/a/a.go`\n* `internal/a/a_test.go`\n",
		"no section": "",
	}
	for name, budget := range cases {
		t.Run(name, func(t *testing.T) {
			root := newArt02Workspace(t)
			rel := art02QueueDir + "/200.001-T.md"
			writeArt02File(t, root, rel, "---\nartifact_type: task\nid: 200.001-T\nlabels:\n    - harness-surface:none\n"+
				"parent_id: 200-F\nstatus: queued\ntitle: \"Budget\"\n---\n\nImplement the unit.\n\n"+budget+"\n## Acceptance Criteria\n1. Works.\n")
			findings := findingsTouching(DetectART02(detectors.NewDetectorContext(root)), rel)
			requireArt02Finding(t, findings, "file budget", rel)
		})
	}
}
