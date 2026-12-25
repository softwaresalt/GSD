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
	// One path per unindented bullet. A path may hold spaces and brackets, but
	// not padding, a backslash, a list separator or a glob.
	bulletRe     = regexp.MustCompile("^- +`[^`,;*?\\\\\\s](?:[^`,;*?\\\\]*[^`,;*?\\\\\\s])?`[ \t]*$")
	commentRe    = regexp.MustCompile(`^<!--[^<>]*-->$`)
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
// returns Parse's result only for the one layout that cannot be misread: an
// unindented "## File Budget" heading followed, up to the next "#" or "##"
// heading, by nothing but unindented "- `path`" bullets, blank lines and
// one-line comments.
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
			if !strings.HasPrefix(raw, "#") {
				report("the %q heading must be unindented", line)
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
	// No line allowed here can open a fence or a multi-line comment.
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			break
		}
		if text := strings.TrimSpace(line); text == "" || commentRe.MatchString(text) || bulletRe.MatchString(line) {
			continue
		}
		report("write one path per bullet, - `path`, with only blank lines and one-line comments besides; found %q", line)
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
