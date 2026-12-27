// Package filebudget is the one parser for a task's File Budget, the exclusive
// list of files Ship may change for that task.
package filebudget

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// RecordDigest fingerprints a task record in the LF content domain.
func RecordDigest(raw []byte) string {
	normalized := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	if bytes.HasPrefix(normalized, []byte("---\n")) {
		rest := bytes.TrimPrefix(normalized, []byte("---\n"))
		if end := bytes.Index(rest, []byte("\n---\n")); end >= 0 {
			var metadata map[string]any
			if yaml.Unmarshal(rest[:end], &metadata) == nil && metadata != nil {
				if status, _ := metadata["status"].(string); status == "archived" {
					if prior, _ := metadata["archived_status"].(string); prior == "done" || prior == "completed" {
						metadata["status"] = prior
					}
				}
				for _, key := range []string{"archived_status", "archived_from", "archived_at", "updated_at"} {
					delete(metadata, key)
				}
				if canonical, err := yaml.Marshal(metadata); err == nil {
					normalized = append(append(canonical, []byte("---\n")...), rest[end+len("\n---\n"):]...)
				}
			}
		}
	}
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}

var (
	headingRe = regexp.MustCompile(`(?i)^#{1,6}\s*file budget\b`)
	fenceRe   = regexp.MustCompile("^(`{3,}|~{3,})")
	// A raw HTML block starts a line (comments are judged separately, and links
	// like <https://...> are not tags). <details> collapses wherever it is.
	htmlRe = regexp.MustCompile(`(?i)^<(![^-]|\?|/?[a-z][a-z0-9-]*(\s|/|>|$))|<details\b`)
	// One path per unindented bullet. A path may hold spaces and brackets, but
	// not padding, a backslash, a list separator or a glob.
	bulletRe     = regexp.MustCompile("^- +`[^`,;*?\\\\\\s](?:[^`,;*?\\\\]*[^`,;*?\\\\\\s])?`[ \t]*$")
	commentRe    = regexp.MustCompile(`^<!--[^<>]*-->$`)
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
// returns Parse's result only for the one layout that cannot be misread:
// nothing above the "## File Budget" heading that could hide it, the heading
// unindented, and then, up to the next "##" heading, nothing but unindented
// "- `path`" bullets, blank lines and one-line comments.
func Admit(body string) ([]string, error) {
	owned, err := Parse(body)
	if err != nil {
		return nil, err
	}
	var problems []string
	report := func(format, line string) { problems = append(problems, fmt.Sprintf(format, line)) }
	lines := splitLines(body)
	start, headings := -1, 0
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case start >= 0:
		case strings.EqualFold(line, shipsHeading):
			start = i
			if !strings.HasPrefix(raw, "#") {
				report("the %q heading must be unindented", line)
			}
		case couldHide(line):
			report("no code fence, HTML tag or unclosed comment may come before the budget heading; found %q", line)
		}
		// Counted even inside a code example: Parse and the worktree gate read them there.
		if headingRe.MatchString(line) {
			headings++
		}
	}
	if headings > 1 {
		report("there is more than one %s heading, counting those in code examples and comments", "File Budget")
	}
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if text := strings.TrimSpace(line); text == "" || commentRe.MatchString(text) || bulletRe.MatchString(line) {
			continue
		}
		report("write one path per bullet, - `path`, with only blank lines and one-line comments besides (notes go under a ## heading); found %q", line)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("the File Budget does not match what Ship will own: %s", strings.Join(problems, "; "))
	}
	return owned, nil
}

// couldHide reports whether a trimmed line can swallow or collapse a heading
// below it: it opens a code fence or a raw HTML block, holds a <details> tag,
// or leaves a comment open.
func couldHide(line string) bool {
	marker := fenceRe.FindString(line)
	// A backtick run followed by another backtick is inline code, not a fence.
	fence := marker != "" && (marker[0] != '`' || !strings.Contains(line[len(marker):], "`"))
	opened := strings.LastIndex(line, "<!--")
	return fence || htmlRe.MatchString(line) || opened >= 0 && !strings.Contains(line[opened+len("<!--"):], "-->")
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
