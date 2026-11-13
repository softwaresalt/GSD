// Package art implements ART-* artifact hygiene drift detectors, starting with ART-01 (section markers).
package art

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/detectors"
)

// DetectorID and Version for ART-01.
const (
	DetectorID  = "ART-01"
	Domain      = "artifact_hygiene"
	Version     = "1.0.0"
	Category    = "artifact_hygiene"
	Description = "Detects missing, unclosed, mismatched, duplicate, or empty <!-- BEGIN:section --> / <!-- END:section --> marker pairs in structured Markdown artifacts."
)

var (
	beginMarkerRe      = regexp.MustCompile(`^<!--\s*BEGIN:([a-zA-Z0-9_-]+)\s*-->\s*$`)
	endMarkerRe        = regexp.MustCompile(`^<!--\s*END:([a-zA-Z0-9_-]+)\s*-->\s*$`)
	anyCommentMarkerRe = regexp.MustCompile(`<!--\s*(BEGIN|END):([a-zA-Z0-9_-]+)\s*-->`)
	fenceLineRe        = regexp.MustCompile("^(\\s*)(`{3,}|~{3,})")

	defaultArtifactDirs = []string{
		".github",
		"docs",
		".backlog",
		".backlogit",
	}
)

// Detect executes ART-01 against ctx.
func Detect(ctx detectors.DetectorContext) []detectors.DetectorFinding {
	root := ctx.WorkspaceRoot
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	files := resolveTargetFiles(ctx)
	requiredMap := extractRequiredSections(ctx)

	var findings []detectors.DetectorFinding
	for _, fpath := range files {
		relPath := safeRelPath(fpath, root)
		req := requiredMap[relPath]
		findings = append(findings, scanSingleFile(fpath, relPath, req)...)
	}
	return findings
}

// Entry returns the DetectorEntry for ART-01.
func Entry() detectors.DetectorEntry {
	return detectors.DetectorEntry{
		DetectorID:  DetectorID,
		Domain:      Domain,
		Version:     Version,
		Description: Description,
		Category:    Category,
		TargetGlobs: []string{"**/*.md"},
		Fn:          Detect,
	}
}

// Register registers ART-01 and ART-02 in reg.
func Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error) {
	if reg == nil {
		reg = detectors.NewDetectorRegistry()
	}
	if _, ok := reg.Get(DetectorID); !ok {
		if err := reg.Register(Entry()); err != nil {
			return nil, err
		}
	}
	return RegisterART02(reg)
}

func resolveTargetFiles(ctx detectors.DetectorContext) []string {
	root := ctx.WorkspaceRoot
	if len(ctx.TargetFiles) > 0 {
		var resolved []string
		for _, tf := range ctx.TargetFiles {
			p := tf
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, filepath.FromSlash(tf))
			}
			if info, err := os.Stat(p); err == nil && !info.IsDir() && strings.EqualFold(filepath.Ext(p), ".md") {
				resolved = append(resolved, p)
			}
		}
		sort.Strings(resolved)
		return resolved
	}

	seen := make(map[string]bool)
	var discovered []string
	for _, relDir := range defaultArtifactDirs {
		dirPath := filepath.Join(root, filepath.FromSlash(relDir))
		if info, err := os.Stat(dirPath); err == nil && info.IsDir() {
			_ = filepath.WalkDir(dirPath, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if strings.EqualFold(filepath.Ext(p), ".md") && !seen[p] {
					seen[p] = true
					discovered = append(discovered, p)
				}
				return nil
			})
		}
	}
	entries, _ := os.ReadDir(root)
	for _, d := range entries {
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			p := filepath.Join(root, d.Name())
			if !seen[p] {
				seen[p] = true
				discovered = append(discovered, p)
			}
		}
	}
	sort.Strings(discovered)
	return discovered
}

func extractRequiredSections(ctx detectors.DetectorContext) map[string][]string {
	req := make(map[string][]string)
	toStrSlice := func(v any) []string {
		switch arr := v.(type) {
		case []string:
			return arr
		case []any:
			var out []string
			for _, item := range arr {
				if s, ok := item.(string); ok {
					out = append(out, s)
				}
			}
			return out
		default:
			return nil
		}
	}

	if ctx.DetectorMetadata != nil {
		if rawReq, ok := ctx.DetectorMetadata["required_sections"].(map[string]any); ok {
			for rel, secs := range rawReq {
				norm := strings.ReplaceAll(rel, "\\", "/")
				if list := toStrSlice(secs); len(list) > 0 {
					req[norm] = list
				}
			}
		} else if rawReqStr, ok := ctx.DetectorMetadata["required_sections"].(map[string][]string); ok {
			for rel, list := range rawReqStr {
				norm := strings.ReplaceAll(rel, "\\", "/")
				if len(list) > 0 {
					req[norm] = list
				}
			}
		}
	}
	if ctx.Manifest != nil {
		if arts, ok := ctx.Manifest["artifacts"].([]any); ok {
			for _, item := range arts {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				rel, _ := m["path"].(string)
				list := toStrSlice(m["required_sections"])
				if rel != "" && len(list) > 0 {
					norm := strings.ReplaceAll(rel, "\\", "/")
					if _, exists := req[norm]; !exists {
						req[norm] = list
					}
				}
			}
		}
	}
	return req
}

func safeRelPath(path, root string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

type openSection struct {
	name    string
	lineNum int
}

type completedSection struct {
	name      string
	beginLine int
	endLine   int
}

func intPtr(v int) *int { return &v }

func scanSingleFile(filePath, relPath string, requiredSections []string) []detectors.DetectorFinding {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	var findings []detectors.DetectorFinding
	var openStack []openSection
	seenSections := make(map[string]int)
	var completed []completedSection

	inFence := false
	fenceChar := ""
	fenceLen := 0

	for idx, rawLine := range lines {
		lineNum := idx + 1
		stripped := strings.TrimRight(rawLine, "\r\n")

		if fm := fenceLineRe.FindStringSubmatch(stripped); fm != nil {
			markerRun := fm[2]
			ch := string(markerRun[0])
			rLen := len(markerRun)
			if !inFence {
				inFence = true
				fenceChar = ch
				fenceLen = rLen
				continue
			} else if ch == fenceChar && rLen >= fenceLen && strings.TrimSpace(stripped[len(fm[0]):]) == "" {
				inFence = false
				fenceChar = ""
				fenceLen = 0
				continue
			}
		}
		if inFence {
			continue
		}

		beginMatch := beginMarkerRe.FindStringSubmatch(stripped)
		endMatch := endMarkerRe.FindStringSubmatch(stripped)
		inlineMatches := anyCommentMarkerRe.FindAllStringSubmatch(stripped, -1)

		if len(inlineMatches) > 0 && beginMatch == nil && endMatch == nil {
			for _, im := range inlineMatches {
				kind, secName := im[1], im[2]
				findings = append(findings, detectors.DetectorFinding{
					DetectorID:        DetectorID,
					Category:          Category,
					Severity:          "medium",
					Summary:           fmt.Sprintf("Malformed or inline %s:%s marker on line %d in %s", kind, secName, lineNum, relPath),
					AffectedArtifacts: []string{relPath},
					Recommendation:    fmt.Sprintf("Place `<!-- %s:%s -->` on its own dedicated unindented line.", kind, secName),
					RemediationType:   "auto",
					Confidence:        0.92,
					BlastRadius:       "low",
					LineNumber:        intPtr(lineNum),
					RawDetail:         strings.TrimSpace(stripped),
				})
			}
			continue
		}

		if beginMatch != nil {
			secName := beginMatch[1]
			if prevLine, dup := seenSections[secName]; dup {
				findings = append(findings, detectors.DetectorFinding{
					DetectorID:        DetectorID,
					Category:          Category,
					Severity:          "high",
					Summary:           fmt.Sprintf("Duplicate section marker BEGIN:%s on line %d (first seen on line %d) in %s", secName, lineNum, prevLine, relPath),
					AffectedArtifacts: []string{relPath},
					Recommendation:    fmt.Sprintf("Consolidate or rename duplicate `%s` section markers.", secName),
					RemediationType:   "manual",
					Confidence:        0.98,
					BlastRadius:       "medium",
					LineNumber:        intPtr(lineNum),
				})
			} else {
				seenSections[secName] = lineNum
			}
			openStack = append(openStack, openSection{name: secName, lineNum: lineNum})
			continue
		}

		if endMatch != nil {
			secName := endMatch[1]
			if len(openStack) == 0 {
				findings = append(findings, detectors.DetectorFinding{
					DetectorID:        DetectorID,
					Category:          Category,
					Severity:          "high",
					Summary:           fmt.Sprintf("Orphan END:%s marker on line %d without a matching BEGIN:%s in %s", secName, lineNum, secName, relPath),
					AffectedArtifacts: []string{relPath},
					Recommendation:    fmt.Sprintf("Add a matching `<!-- BEGIN:%s -->` before line %d or remove the orphan END marker.", secName, lineNum),
					RemediationType:   "manual",
					Confidence:        0.99,
					BlastRadius:       "medium",
					LineNumber:        intPtr(lineNum),
				})
			} else if openStack[len(openStack)-1].name == secName {
				top := openStack[len(openStack)-1]
				openStack = openStack[:len(openStack)-1]
				completed = append(completed, completedSection{name: secName, beginLine: top.lineNum, endLine: lineNum})
			} else {
				matchIdx := -1
				for i := len(openStack) - 1; i >= 0; i-- {
					if openStack[i].name == secName {
						matchIdx = i
						break
					}
				}
				if matchIdx >= 0 {
					for len(openStack)-1 > matchIdx {
						unclosed := openStack[len(openStack)-1]
						openStack = openStack[:len(openStack)-1]
						findings = append(findings, detectors.DetectorFinding{
							DetectorID:        DetectorID,
							Category:          Category,
							Severity:          "high",
							Summary:           fmt.Sprintf("Unclosed BEGIN:%s marker (opened on line %d) before END:%s on line %d in %s", unclosed.name, unclosed.lineNum, secName, lineNum, relPath),
							AffectedArtifacts: []string{relPath},
							Recommendation:    fmt.Sprintf("Close `<!-- END:%s -->` before `<!-- END:%s -->` on line %d.", unclosed.name, secName, lineNum),
							RemediationType:   "auto",
							Confidence:        0.97,
							BlastRadius:       "medium",
							LineNumber:        intPtr(unclosed.lineNum),
						})
					}
					top := openStack[len(openStack)-1]
					openStack = openStack[:len(openStack)-1]
					completed = append(completed, completedSection{name: secName, beginLine: top.lineNum, endLine: lineNum})
				} else {
					top := openStack[len(openStack)-1]
					findings = append(findings, detectors.DetectorFinding{
						DetectorID:        DetectorID,
						Category:          Category,
						Severity:          "high",
						Summary:           fmt.Sprintf("Mismatched END:%s marker on line %d while BEGIN:%s (line %d) is still open in %s", secName, lineNum, top.name, top.lineNum, relPath),
						AffectedArtifacts: []string{relPath},
						Recommendation:    fmt.Sprintf("Replace `<!-- END:%s -->` with `<!-- END:%s -->` or add `<!-- BEGIN:%s -->`.", secName, top.name, secName),
						RemediationType:   "manual",
						Confidence:        0.98,
						BlastRadius:       "medium",
						LineNumber:        intPtr(lineNum),
					})
				}
			}
		}
	}

	for _, unclosed := range openStack {
		findings = append(findings, detectors.DetectorFinding{
			DetectorID:        DetectorID,
			Category:          Category,
			Severity:          "high",
			Summary:           fmt.Sprintf("Unclosed BEGIN:%s marker on line %d in %s", unclosed.name, unclosed.lineNum, relPath),
			AffectedArtifacts: []string{relPath},
			Recommendation:    fmt.Sprintf("Add `<!-- END:%s -->` after the `%s` section body.", unclosed.name, unclosed.name),
			RemediationType:   "auto",
			Confidence:        0.99,
			BlastRadius:       "medium",
			LineNumber:        intPtr(unclosed.lineNum),
		})
	}

	for _, c := range completed {
		bodyLines := lines[c.beginLine : c.endLine-1]
		bodyText := strings.TrimSpace(strings.Join(bodyLines, "\n"))
		if bodyText == "" {
			findings = append(findings, detectors.DetectorFinding{
				DetectorID:        DetectorID,
				Category:          Category,
				Severity:          "low",
				Summary:           fmt.Sprintf("Empty section `%s` (lines %d-%d) in %s", c.name, c.beginLine, c.endLine, relPath),
				AffectedArtifacts: []string{relPath},
				Recommendation:    fmt.Sprintf("Populate the `%s` section or remove the empty marker pair if unused.", c.name),
				RemediationType:   "manual",
				Confidence:        0.90,
				BlastRadius:       "low",
				LineNumber:        intPtr(c.beginLine),
			})
		}
	}

	for _, reqName := range requiredSections {
		if _, ok := seenSections[reqName]; !ok {
			findings = append(findings, detectors.DetectorFinding{
				DetectorID:        DetectorID,
				Category:          Category,
				Severity:          "high",
				Summary:           fmt.Sprintf("Missing required section `%s` in %s", reqName, relPath),
				AffectedArtifacts: []string{relPath},
				Recommendation:    fmt.Sprintf("Add `<!-- BEGIN:%s -->` ... `<!-- END:%s -->` section to `%s`.", reqName, reqName, relPath),
				RemediationType:   "auto",
				Confidence:        0.99,
				BlastRadius:       "medium",
			})
		}
	}
	return findings
}
