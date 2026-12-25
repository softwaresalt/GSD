package filebudget

import (
	"slices"
	"strings"
	"testing"
)

func TestParseKeepsBulletContract(t *testing.T) {
	got, err := Parse("## File Budget\n\n- `b/two.go`\n- a/one.go\n- `b/two.go`\n\nNote text.\n\n## Acceptance Criteria\n- `not/owned.go`\n")
	if err != nil || !slices.Equal(got, []string{"a/one.go", "b/two.go"}) {
		t.Fatalf("Parse = %v, %v", got, err)
	}
}

func TestAdmit(t *testing.T) {
	const clean = "## File Budget\n\n- `internal/a/a.go`\n- `internal/a/a_test.go`\n"
	cases := []struct {
		name, body, want string
	}{
		{name: "clean bullets", body: clean},
		{name: "prose after bullets", body: clean + "\nTwo files only; `go test ./...` covers them.\n\n## Acceptance Criteria\n- `x/y.go`\n"},
		{name: "path with a space in backticks", body: "## File Budget\n- `docs/my file.md`\n"},
		{name: "table only", body: "## File Budget\n\n| File | Role |\n| --- | --- |\n| `internal/a/a.go` | source |\n", want: "no readable"},
		{name: "annotated bullet", body: "## File Budget\n- `internal/a/a.go` (new)\n", want: "one path per bullet"},
		{name: "prose bullet", body: clean + "- Two passengers, no luggage.\n", want: "one path per bullet"},
		{name: "star bullet", body: clean + "* `internal/a/b.go`\n", want: "ignores"},
		{name: "extra table row", body: clean + "\n| `internal/a/b.go` | source |\n", want: "internal/a/b.go"},
		{name: "numbered item", body: clean + "1. `internal/a/b.go`\n", want: "internal/a/b.go"},
		{name: "sub-heading entries", body: clean + "\n### Tests\n\n- `internal/a/b_test.go`\n", want: "internal/a/b_test.go"},
		{name: "fenced first heading", body: "```md\n## File Budget\n- `example/x.go`\n```\n\n" + clean, want: "code fence"},
		{name: "second budget section", body: clean + "\n## Notes\n\n## File Budget\n- `internal/a/b.go`\n", want: "more than one"},
		{name: "suffixed budget heading", body: clean + "\n## File Budget (tests)\n- `internal/a/b.go`\n", want: "more than one"},
		{name: "bare bullet after sub-heading", body: clean + "### Tests\n- a_test.go (new)\n", want: "a_test.go"},
		{name: "bare table cell", body: clean + "\n| internal/a/b_test.go | test |\n", want: "internal/a/b_test.go"},
		{name: "bare numbered item", body: clean + "1. b_test.go\n", want: "b_test.go"},
		{name: "inline triple backticks", body: "```gsd stage verify``` must pass.\n\n" + clean},
		{name: "fence with info string inside a fence", body: "```md\n```go\n## File Budget\n```\n\n" + clean, want: "code fence"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owned, err := Admit(tc.body)
			if tc.want == "" {
				parsed, parseErr := Parse(tc.body)
				if err != nil || parseErr != nil || !slices.Equal(owned, parsed) {
					t.Fatalf("Admit = %v, %v; Parse = %v, %v", owned, err, parsed, parseErr)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Admit = %v, %v; want error containing %q", owned, err, tc.want)
			}
		})
	}
}
