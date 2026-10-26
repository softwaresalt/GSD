package verifyworkspace

import (
	"regexp"
	"strconv"
	"strings"
)

// omitMarker is the single opt-in construct for omitting an unconfigured quality
// gate (SHIP-6 D00CB293). A template line that begins with this marker is
// dropped whole when any {{VAR}} on the line is unconfigured (absent from the
// variable map, empty, or a "#" sentinel comment). Otherwise only the marker is
// stripped. Lines without the marker are never touched, so unmarked templates
// render byte-identically (H3).
const omitMarker = "{{OMIT_IF_UNCONFIGURED}}"

var (
	placeholderNameRe = regexp.MustCompile(`\{\{([A-Z0-9_]+)\}\}`)
	orderedItemRe     = regexp.MustCompile(`^(\s*)(\d+)\. `)
	// gateNameRe names the variables whose absence means "no gate configured".
	// An absent variable outside this shape is an authoring error and is left in
	// place so the unresolved-placeholder scan reports it, never silently dropped.
	gateNameRe = regexp.MustCompile(`^(QUALITY_GATE_[0-9]+|[A-Z0-9]+(_[A-Z0-9]+)*_COMMAND)$`)
)

// isUnconfiguredValue reports whether a variable means "no gate is configured":
// a gate-shaped name that is absent, or a value that is blank or a sentinel
// comment such as "# no gate".
func isUnconfiguredValue(name, v string, present bool) bool {
	if !present {
		return gateNameRe.MatchString(name)
	}
	t := strings.TrimSpace(v)
	return t == "" || strings.HasPrefix(t, "#")
}

// omitUnconfiguredGateLines applies the omission construct and renumbers any
// ordered list that lost an item so no numbering gap is left behind.
func omitUnconfiguredGateLines(source string, variables map[string]string) string {
	if !strings.Contains(source, omitMarker) {
		return source
	}
	lines := strings.Split(source, "\n")
	drop := make([]bool, len(lines))
	for i, line := range lines {
		if !strings.HasPrefix(line, omitMarker) {
			continue
		}
		body := strings.TrimPrefix(line, omitMarker)
		lines[i] = body
		for _, m := range placeholderNameRe.FindAllStringSubmatch(body, -1) {
			v, ok := variables[m[1]]
			if isUnconfiguredValue(m[1], v, ok) {
				drop[i] = true
				break
			}
		}
	}
	return renumberAfterOmission(lines, drop)
}

// renumberAfterOmission joins the kept lines, renumbering every run of
// consecutive ordered-list items (same indent) that contained a dropped item.
func renumberAfterOmission(lines []string, drop []bool) string {
	var out []string
	i := 0
	for i < len(lines) {
		m := orderedItemRe.FindStringSubmatch(lines[i])
		if m == nil {
			if !drop[i] {
				out = append(out, lines[i])
			}
			i++
			continue
		}
		indent := m[1]
		j := i
		anyDrop := false
		for j < len(lines) {
			mj := orderedItemRe.FindStringSubmatch(lines[j])
			isItem := mj != nil && mj[1] == indent
			isDeeper := mj == nil && strings.TrimSpace(lines[j]) != "" && strings.HasPrefix(lines[j], indent+" ")
			if !isItem && !isDeeper {
				break
			}
			if drop[j] {
				anyDrop = true
			}
			j++
		}
		n := 0
		for k := i; k < j; k++ {
			if drop[k] {
				continue
			}
			mk := orderedItemRe.FindStringSubmatch(lines[k])
			if !anyDrop || mk == nil || mk[1] != indent {
				out = append(out, lines[k])
				continue
			}
			n++
			out = append(out, orderedItemRe.ReplaceAllString(lines[k], indent+strconv.Itoa(n)+". "))
		}
		i = j
	}
	return strings.Join(out, "\n")
}
