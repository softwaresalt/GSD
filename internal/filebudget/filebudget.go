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
)

var (
	headingRe    = regexp.MustCompile(`(?i)^#{1,6}\s*file budget\b`)
	fenceRe      = regexp.MustCompile("^(`{3,}|~{3,})")
	numberedRe   = regexp.MustCompile(`^\d+[.)]\s`)
	backtickRe   = regexp.MustCompile("`([^`]+)`")
	extensionRe  = regexp.MustCompile(`\.[A-Za-z0-9]+$`)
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

// Admit is the gate for declaring a task ready. It returns Parse's result only
// when the budget lists nothing that Ship would misread or silently leave out.
// It is stricter than Parse and never owns a path that Parse does not.
func Admit(body string) ([]string, error) {
	owned, err := Parse(body)
	if err != nil {
		return nil, err
	}
	var problems []string
	lines := splitLines(body)
	fenced := fencedLines(lines)
	start, headings := -1, 0
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if start < 0 && strings.EqualFold(line, shipsHeading) {
			start = i
			if fenced[i] {
				problems = append(problems, "the first ## File Budget heading is inside a code fence")
			}
		}
		if !fenced[i] && headingRe.MatchString(line) {
			headings++
		}
	}
	if headings > 1 {
		problems = append(problems, "there is more than one File Budget heading")
	}
	shipReading := true
	for i := start + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !fenced[i] && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")) {
			break
		}
		switch {
		case strings.HasPrefix(line, "#"):
			shipReading = false
		case shipReading && strings.HasPrefix(line, "-"):
			if entry := strings.TrimSpace(line[1:]); entry != "" && !exactEntry(entry) {
				problems = append(problems, fmt.Sprintf("write one path per bullet, not %q", entry))
			}
		case strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ "):
			problems = append(problems, fmt.Sprintf("Ship ignores %q; use a - bullet", line))
		case strings.HasPrefix(line, "|") || strings.HasPrefix(line, "- ") || numberedRe.MatchString(line):
			for _, name := range namedPaths(line) {
				if !slices.Contains(owned, strings.ReplaceAll(name, `\`, "/")) {
					problems = append(problems, fmt.Sprintf("%q is listed but Ship will not own it", name))
				}
			}
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("the File Budget does not match what Ship will own: %s", strings.Join(problems, "; "))
	}
	return owned, nil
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

// namedPaths returns the file names a list item or table row puts forward:
// every backticked path, and the leading word of the item or of each cell.
func namedPaths(line string) []string {
	var names []string
	for _, span := range backtickRe.FindAllStringSubmatch(line, -1) {
		names = append(names, span[1])
	}
	var parts []string
	if strings.HasPrefix(line, "|") {
		parts = strings.Split(line, "|")
	} else if _, item, found := strings.Cut(line, " "); found {
		parts = []string{item}
	}
	for _, part := range parts {
		if words := strings.Fields(part); len(words) > 0 && !strings.Contains(words[0], "`") {
			names = append(names, strings.TrimRight(words[0], ",:;."))
		}
	}
	names = slices.DeleteFunc(names, func(name string) bool { return !looksLikePath(name) })
	slices.Sort(names)
	return slices.Compact(names)
}

// exactEntry reports whether a bullet holds one path and nothing else.
func exactEntry(entry string) bool {
	if len(entry) > 2 && strings.HasPrefix(entry, "`") && strings.HasSuffix(entry, "`") {
		return !strings.Contains(entry[1:len(entry)-1], "`")
	}
	return !strings.ContainsAny(entry, "` \t")
}

func looksLikePath(value string) bool {
	return !strings.ContainsAny(value, " \t") && (strings.Contains(value, "/") || extensionRe.MatchString(value))
}
