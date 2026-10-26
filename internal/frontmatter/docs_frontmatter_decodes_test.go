package frontmatter

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var keyValueLine = regexp.MustCompile(`^(\s*(?:-\s+)*)([A-Za-z0-9_.\-]+):(?:\s+(.*))?$`)

// extractFrontmatter returns the lines between the leading and closing "---".
func extractFrontmatter(text string) ([]string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return nil, false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" {
			return lines[1:i], true
		}
	}
	return nil, false
}

func leadingSpaces(s string) int {
	return len(s) - len(strings.TrimLeft(s, " "))
}

// findSpaceHashTruncations returns raw frontmatter lines whose unquoted plain
// scalar contains " #", which YAML silently truncates at the "#" while the
// document still parses. Quoted values, block scalars, flow collections,
// and comment-only lines are not flagged.
func findSpaceHashTruncations(lines []string) []string {
	var flagged []string
	blockIndent := -1
	plainIndent := -1
	for _, line := range lines {
		if blockIndent >= 0 {
			if strings.TrimSpace(line) == "" || leadingSpaces(line) > blockIndent {
				continue
			}
			blockIndent = -1
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		var value string
		var indent int
		if m := keyValueLine.FindStringSubmatch(line); m != nil {
			value = strings.TrimSpace(m[3])
			indent = len(m[1]) // key column, including any leading "- " sequence marker
		} else if strings.HasPrefix(trimmed, "- ") {
			value = strings.TrimSpace(trimmed[2:])
			indent = leadingSpaces(line)
		} else if plainIndent >= 0 && leadingSpaces(line) > plainIndent {
			// Continuation of a multi-line plain scalar: YAML truncates it at " #" too.
			if strings.Contains(trimmed, " #") || strings.Contains(trimmed, "\t#") {
				flagged = append(flagged, line)
			}
			continue
		} else {
			plainIndent = -1
			continue
		}
		plainIndent = -1
		if value == "" {
			continue
		}
		switch value[0] {
		case '|', '>':
			blockIndent = indent
			continue
		case '"', '\'', '[', '{', '&', '*', '!':
			continue
		case '#':
			continue
		}
		plainIndent = indent
		if strings.Contains(value, " #") || strings.Contains(value, "\t#") {
			flagged = append(flagged, line)
		}
	}
	return flagged
}

func TestFindSpaceHashTruncations(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want int
	}{
		{"truncated plain scalar", []string{"title: Fix issue #12 now"}, 1},
		{"truncated list item", []string{"tags:", "  - note #1"}, 1},
		{"quoted double", []string{`title: "Fix issue #12 now"`}, 0},
		{"quoted single", []string{`title: 'Fix issue #12 now'`}, 0},
		{"hash without space", []string{"title: C#sharp and a#b"}, 0},
		{"block scalar", []string{"description: |", "  text with #hash", "  more # here", "next: ok"}, 0},
		{"folded scalar", []string{"description: >-", "  text # here", "next: ok"}, 0},
		{"comment only", []string{"# a # comment", "  # indented # comment", "key: value"}, 0},
		{"block ends then flagged", []string{"d: |", "  a # b", "x: y #z"}, 1},
		{"flow list", []string{"tags: [a, b # c]"}, 0},
		{"plain continuation truncated", []string{"title: Fix", "  issue #12 now"}, 1},
		{"sequence mapping block then sibling", []string{"items:", "  - description: |", "      text # ok", "    title: Fix issue #12"}, 1},
		{"plain continuation clean", []string{"title: Fix", "  issue now", "next: ok #c"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := findSpaceHashTruncations(tc.in); len(got) != tc.want {
				t.Fatalf("flagged %d lines %q, want %d", len(got), got, tc.want)
			}
		})
	}
}

func TestDocsFrontmatterDecodesWithoutTruncation(t *testing.T) {
	root := filepath.Join("..", "..", "docs")
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs: %v", err)
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no docs/*.md files found: guard would pass vacuously")
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: read: %v", path, err)
			continue
		}
		lines, ok := extractFrontmatter(string(data))
		if !ok {
			continue
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, filepath.Join("..", "..")+string(filepath.Separator)))
		var decoded map[string]any
		if err := yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &decoded); err != nil {
			t.Errorf("%s: frontmatter does not decode: %v", rel, err)
			continue
		}
		for _, line := range findSpaceHashTruncations(lines) {
			t.Errorf("%s: %s", rel, fmt.Sprintf("silent space-hash truncation: unquoted scalar contains ' #': %q", strings.TrimSpace(line)))
		}
	}
}
