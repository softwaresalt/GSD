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
		{name: "notes under another heading", body: clean + "<!-- note -->\n\n## Notes\nTwo files only; `go test ./...` covers them.\n- `x/y.go`\n"},
		{name: "trailing spaces", body: "## File Budget  \n- `a.go`  \n"},
		{name: "path with a space in backticks", body: "## File Budget\n- `docs/my file.md`\n"},
		{name: "prose after bullets", body: clean + "\nAdditional files: `b.go`, `c.go`\n", want: "one path per bullet"},
		{name: "indented heading", body: "  ## File Budget\n- `a.go`\n", want: "unindented"},
		{name: "nested bullet", body: clean + "  - `internal/a/b.go`\n", want: "one path per bullet"},
		{name: "indented code bullet", body: "## File Budget\n\n    - `examples/x.go`\n\n- `a.go`\n", want: "one path per bullet"},
		{name: "setext heading", body: clean + "\nAcceptance Criteria\n===\n- `tests/b.go`\n", want: "one path per bullet"},
		{name: "backslash path", body: "## File Budget\n- `src\\file.go`\n", want: "one path per bullet"},
		{name: "padded path", body: "## File Budget\n- ` a.go `\n", want: "one path per bullet"},
		{name: "tab bullet", body: "## File Budget\n-\t`a.go`\n", want: "one path per bullet"},
		{name: "mixed code span hides a comment", body: clean + "\n`` ` `` <!-- `word`\n- `hidden.go`\nend -->\n", want: "one path per bullet"},
		{name: "table only", body: "## File Budget\n\n| File | Role |\n| --- | --- |\n| `internal/a/a.go` | source |\n", want: "no readable"},
		{name: "annotated bullet", body: "## File Budget\n- `internal/a/a.go` (new)\n", want: "one path per bullet"},
		{name: "prose bullet", body: clean + "- Two passengers, no luggage.\n", want: "one path per bullet"},
		{name: "star bullet", body: clean + "* `internal/a/b.go`\n", want: "one path per bullet"},
		{name: "extra table row", body: clean + "\n| `internal/a/b.go` | source |\n", want: "internal/a/b.go"},
		{name: "numbered item", body: clean + "1. `internal/a/b.go`\n", want: "internal/a/b.go"},
		{name: "sub-heading entries", body: clean + "\n### Tests\n\n- `internal/a/b_test.go`\n", want: "### Tests"},
		{name: "fenced first heading", body: "```md\n## File Budget\n- `example/x.go`\n```\n\n" + clean, want: "code fence"},
		{name: "second budget section", body: clean + "\n## Notes\n\n## File Budget\n- `internal/a/b.go`\n", want: "more than one"},
		{name: "suffixed budget heading", body: clean + "\n## File Budget (tests)\n- `internal/a/b.go`\n", want: "more than one"},
		{name: "bare bullet after sub-heading", body: clean + "### Tests\n- a_test.go (new)\n", want: "a_test.go"},
		{name: "bare table cell", body: clean + "\n| internal/a/b_test.go | test |\n", want: "internal/a/b_test.go"},
		{name: "bare numbered item", body: clean + "1. b_test.go\n", want: "b_test.go"},
		{name: "inline triple backticks", body: "```gsd stage verify``` must pass.\n\n" + clean},
		{name: "fence with info string inside a fence", body: "```md\n```go\n## File Budget\n```\n\n" + clean, want: "code fence"},
		{name: "backlogit section marker", body: "<!-- BEGIN:description -->\n" + clean + "<!-- END:description -->\n"},
		{name: "extensionless file under sub-heading", body: clean + "### Build\n- `Makefile`\n", want: "### Build"},
		{name: "fenced bullet", body: clean + "\n```md\n- `internal/other/x.go`\n```\n", want: "one path per bullet"},
		{name: "commented bullet", body: clean + "<!--\n- `.github/workflows/release.yml`\n-->\n", want: "one path per bullet"},
		{name: "bare bullet", body: clean + "- internal/a/b.go\n", want: "one path per bullet"},
		{name: "comma joined", body: "## File Budget\n- `a.go,b.go`\n", want: "one path per bullet"},
		{name: "markdown link", body: "## File Budget\n- [a.go](a.go)\n", want: "one path per bullet"},
		{name: "glob", body: "## File Budget\n- `internal/a/*.go`\n", want: "one path per bullet"},
		{name: "thematic break", body: clean + "\n---\n", want: "one path per bullet"},
		{name: "pipe-less table", body: clean + "\nFile | Role\n:--- | ---\n`internal/a/b.go` | source\n", want: "one path per bullet"},
		{name: "tabbed star bullet", body: clean + "*\t`internal/a/b.go`\n", want: "one path per bullet"},
		{name: "quoted bullet", body: clean + "> - `internal/a/b.go`\n", want: "one path per bullet"},
		{name: "comment opener above the heading", body: "Strip the `<!--` marker.\n\n" + clean, want: "unclosed comment"},
		{name: "mixed code span above the heading", body: "`` ` `` <!-- `word`\n" + clean, want: "unclosed comment"},
		{name: "comment-wrapped fence marker", body: "<!--\n```\n-->\n```\n## File Budget\n- `hidden.go`\n## Notes\n```\n", want: "code fence"},
		{name: "HTML block above the heading", body: "<pre>\n## File Budget\n- `hidden.go`\n## Notes\n</pre>\n", want: "HTML tag"},
		{name: "details tag mid-line", body: "Render long logs inside <details>\n\n" + clean, want: "HTML tag"},
		{name: "details tag after a comment", body: "<!-- note --><details>\n\n" + clean, want: "HTML tag"},
		{name: "link and comparison above the heading", body: "<https://example.com/1>\n<5ms per call.\n<pr_number> is set.\n\n" + clean},
		{name: "code block above the heading", body: "```sh\ngo test ./...\n```\n\n" + clean, want: "code fence"},
		{name: "code block after the section", body: clean + "\n## Notes\n```sh\ngo test ./...\n```\n"},
		{name: "top-level heading after the budget", body: clean + "\n# Notes\n- Explanation only.\n", want: "# Notes"},
		{name: "budget-like heading in a later fence", body: clean + "\n## Notes\n```md\n### File Budget (old)\n```\n", want: "more than one"},
		{name: "fenced second heading", body: clean + "\n```md\n## File Budget\n- `hidden.go`\n```\n", want: "more than one"},
		{name: "commented second heading", body: clean + "\n<!--\n## File Budget\n- `hidden.go`\n-->\n", want: "more than one"},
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
