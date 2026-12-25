// Package filebudget is the one parser for a task's File Budget, the exclusive
// list of files Ship may change for that task.
package filebudget

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	headingRe = regexp.MustCompile(`(?i)^#{1,6}\s*file budget\b`)
	fenceRe   = regexp.MustCompile("^(`{3,}|~{3,})")
	// A path may hold spaces and brackets, but not a list separator or glob.
	bulletRe     = regexp.MustCompile("^-[ \t]+`[^`,;*?]+`$")
	listRe       = regexp.MustCompile(`^(?:>\s*)*(?:[-*+]|\d+[.)])(?:\s|$)`)
	tableRe      = regexp.MustCompile(`^\||^:?-{3,}:?\s*\|`)
	codeSpanRe   = regexp.MustCompile("`[^`]*`")
	shipsHeading = "## File Budget"
)

// NormalizePath validates value as a workspace-relative path and returns it with forward slashes.
func NormalizePath(value string) (string, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
	if value == "" || path.IsAbs(value) || filepath.IsAbs(value) || value != path.Clean(value) ||
		value == "." || value == ".." || strings.HasPrefix(value, "../") || strings.Contains(value, ":") {
		return "", fmt.Errorf("invalid owned path %q", value)
	}
	return value, nil
}

// Parse returns the paths Ship owns for a task body. It reads the "-" bullets
// under the first "## File Budget" heading, up to the next line starting with "#".
func Parse(body string) ([]string, error) {
	found := false
	var owned []string
	for _, raw := range splitLines(body) {
		line := strings.TrimSpace(raw)
		if strings.EqualFold(line, shipsHeading) {
			found = true
			continue
		}
		if found && strings.HasPrefix(line, "#") {
			break
		}
		if !found || !strings.HasPrefix(line, "-") {
			continue
		}
		item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "-")), "`")
		if item == "" {
			continue
		}
		normalized, err := NormalizePath(item)
		if err != nil {
			return nil, err
		}
		if normalized = strings.TrimSpace(normalized); normalized != "" {
			owned = append(owned, normalized)
		}
	}
	slices.Sort(owned)
	owned = slices.Compact(owned)
	if !found || len(owned) == 0 {
		return nil, errors.New("task has no readable ## File Budget")
	}
	return owned, nil
}

// Admit is the gate for declaring a task ready. It is stricter than Parse and
// returns Parse's result only when the section cannot be misread: every line
// Ship owns is a visible "- `path`" bullet, and nothing else in the section is
// laid out as a list, table or sub-section.
func Admit(body string) ([]string, error) {
	owned, err := Parse(body)
	if err != nil {
		return nil, err
	}
	var problems []string
	report := func(format, line string) { problems = append(problems, fmt.Sprintf(format, line)) }
	lines := splitLines(body)
	fenced := fencedLines(lines)
	commented := commentedLines(lines, fenced)
	start, headings := -1, 0
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if start < 0 && strings.EqualFold(line, shipsHeading) {
			start = i
			if fenced[i] || commented[i] {
				report("%q first appears inside a code fence or comment", line)
			}
		}
		// Parse keeps reading at a second exact heading, even a hidden one.
		if strings.EqualFold(line, shipsHeading) || !fenced[i] && !commented[i] && headingRe.MatchString(line) {
			headings++
		}
	}
	if headings > 1 {
		report("there is more than one %s heading, counting any \"## File Budget\" line in a code fence or comment", "File Budget")
	}
	shipReading := true
	for i := start + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		hidden := fenced[i] || commented[i]
		if !hidden && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")) {
			break
		}
		switch {
		case strings.HasPrefix(line, "#"):
			shipReading = false
			if !hidden {
				report("Ship stops reading at the sub-heading %q", line)
			}
		case shipReading && strings.HasPrefix(line, "-"):
			if hidden {
				report("Ship owns %q although it is hidden in a code fence or comment", line)
			} else if !bulletRe.MatchString(line) {
				report("write one path per bullet, - `path`, not %q", line)
			}
		case !hidden && (listRe.MatchString(line) || tableRe.MatchString(line)):
			report("Ship ignores %q; list each file as - `path` before any heading", line)
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("the File Budget does not match what Ship will own: %s", strings.Join(problems, "; "))
	}
	return owned, nil
}

// Body returns a task record's Markdown body, split from its frontmatter the
// way Ship does it: only an exact "---" line opens or closes frontmatter.
func Body(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", errors.New("file is not valid UTF-8")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	rest, found := strings.CutPrefix(text, "---\n")
	if !found {
		return text, nil
	}
	_, body, closed := strings.Cut(rest, "\n---\n")
	if !closed {
		return "", errors.New("unterminated frontmatter")
	}
	return body, nil
}

func splitLines(body string) []string {
	return strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
}

// fencedLines reports which lines sit inside a Markdown code fence.
func fencedLines(lines []string) []bool {
	fenced := make([]bool, len(lines))
	open := ""
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		marker := fenceRe.FindString(line)
		rest := line[len(marker):]
		switch {
		// A backtick run followed by another backtick is inline code, not a fence.
		case open == "" && marker != "" && (marker[0] != '`' || !strings.Contains(rest, "`")):
			open = marker
		// Only a bare run closes a fence.
		case open != "" && marker != "" && rest == "" && marker[0] == open[0] && len(marker) >= len(open):
			open = ""
		default:
			fenced[i] = open != ""
		}
	}
	return fenced
}

// commentedLines reports which lines begin inside an HTML comment. A "<!--"
// written as code does not open one.
func commentedLines(lines []string, fenced []bool) []bool {
	commented := make([]bool, len(lines))
	open := false
	for i, line := range lines {
		commented[i] = open
		for {
			marker := "-->"
			if !open {
				if fenced[i] {
					break
				}
				marker, line = "<!--", codeSpanRe.ReplaceAllString(line, "")
			}
			_, rest, found := strings.Cut(line, marker)
			if !found {
				break
			}
			line, open = rest, !open
		}
	}
	return commented
}
