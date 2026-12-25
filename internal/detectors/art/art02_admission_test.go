package art

import (
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

func TestART02CountsEveryPathShipOwns(t *testing.T) {
	root := newArt02Workspace(t)
	rel := art02QueueDir + "/200.001-T.md"
	writeArt02File(t, root, rel, "---\nartifact_type: task\nid: 200.001-T\nlabels:\n    - harness-surface:none\n"+
		"parent_id: 200-F\nstatus: queued\ntitle: \"Nested\"\n---\n\nImplement the unit.\n\n"+
		"## File Budget\n- `a/1.go`\n  - `a/2.go`\n  - `a/3.go`\n  - `a/4.go`\n\n## Acceptance Criteria\n1. Works.\n")
	requireArt02Finding(t, findingsTouching(DetectART02(detectors.NewDetectorContext(root)), rel), "width", rel)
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
