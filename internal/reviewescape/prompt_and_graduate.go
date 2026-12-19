package reviewescape

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
)

type EscapePromptSlice struct {
	Checks []string `json:"checks"`
	Text   string   `json:"text"`
}

var promptTemplates = map[string]string{
	"RC-01/role-boundary-drift": "Check role boundaries and reject mutations outside the declaring agent's Allowed column.",
	"RC-01/p014-authority-leak": "Check that review or escalation data grants no merge, claim, or policy authority.",
}

type GraduationProposal struct {
	RuleID      string `json:"rule_id"`
	RCClass     string `json:"rc_class"`
	RuleSlug    string `json:"rule_slug"`
	Occurrences int    `json:"occurrences"`
}

func ReadEscapeIndex(workspace string) (EscapeIndex, error) {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.FromSlash(".gsd/continuous-learning/pr-escapes.json"), 8<<20)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return EscapeIndex{SchemaVersion: EscapeSchemaVersion}, nil
		}
		return EscapeIndex{}, err
	}
	parsed := safefs.ParseBoundedJSON(raw, "pr-escapes.json", safefs.BoundedLimits{MaxBytes: 8 << 20, MaxDepth: 32})
	if parsed.Quarantine != nil {
		return EscapeIndex{}, fmt.Errorf("escape index quarantined: %s", parsed.Quarantine.Reason)
	}
	data, err := json.Marshal(parsed.Value)
	if err != nil {
		return EscapeIndex{}, err
	}
	var index EscapeIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return EscapeIndex{}, err
	}
	if index.SchemaVersion != EscapeSchemaVersion {
		return EscapeIndex{}, fmt.Errorf("unsupported escape schema %q", index.SchemaVersion)
	}
	for _, obs := range index.Observations {
		if _, ok := promptTemplates[obs.RCClass+"/"+obs.RuleSlug]; !ok {
			return EscapeIndex{}, fmt.Errorf("unknown rule key %s/%s", obs.RCClass, obs.RuleSlug)
		}
	}
	return index, nil
}

func SelectEscapePrompt(index EscapeIndex, changedFiles []string, maxTokens int) (EscapePromptSlice, error) {
	if maxTokens < 1 || maxTokens > 150 {
		return EscapePromptSlice{}, fmt.Errorf("maxTokens must be 1..150")
	}
	seen := map[string]bool{}
	ordered := append([]EscapeObservation(nil), index.Observations...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Occurrences > ordered[j].Occurrences })
	if len(ordered) == 0 {
		keys := make([]string, 0, len(promptTemplates))
		for key := range promptTemplates {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			seen[promptTemplates[key]] = true
		}
	}
	for _, obs := range ordered {
		key := obs.RCClass + "/" + obs.RuleSlug
		template, ok := promptTemplates[key]
		if !ok {
			return EscapePromptSlice{}, fmt.Errorf("unknown prompt key %s", key)
		}
		if len(changedFiles) > 0 && len(obs.PathGlobs) > 0 && !matchesAny(changedFiles, obs.PathGlobs) {
			continue
		}
		seen[template] = true
		if len(seen) == 5 {
			break
		}
	}
	checks := make([]string, 0, len(seen))
	if len(ordered) == 0 {
		for template := range seen {
			checks = append(checks, template)
		}
		sort.Strings(checks)
	} else {
		for _, obs := range ordered {
			template := promptTemplates[obs.RCClass+"/"+obs.RuleSlug]
			if seen[template] {
				checks = append(checks, template)
				delete(seen, template)
			}
		}
	}
	text := strings.Join(checks, "\n")
	if outputshape.EstimateTokens(text) > maxTokens {
		for len(checks) > 0 && outputshape.EstimateTokens(strings.Join(checks, "\n")) > maxTokens {
			checks = checks[:len(checks)-1]
		}
		text = strings.Join(checks, "\n")
	}
	if text == "" {
		return EscapePromptSlice{}, fmt.Errorf("no escape checks fit %d-token budget", maxTokens)
	}
	return EscapePromptSlice{Checks: checks, Text: text}, nil
}

func matchesAny(files, globs []string) bool {
	for _, file := range files {
		for _, glob := range globs {
			g := strings.TrimSpace(glob)
			if g == file || (strings.HasSuffix(g, "/**") && strings.HasPrefix(file, strings.TrimSuffix(g, "**"))) {
				return true
			}
		}
	}
	return false
}

func EvaluateGraduations(index EscapeIndex, threshold int) []GraduationProposal {
	if threshold <= 0 {
		threshold = 3
	}
	ids := map[string]bool{}
	for _, rule := range index.GraduatedDetectors {
		ids[rule] = true
	}
	type ruleCount struct {
		rcClass     string
		ruleSlug    string
		occurrences int
	}
	counts := map[string]ruleCount{}
	for _, obs := range index.Observations {
		id := ""
		switch obs.RuleSlug {
		case "role-boundary-drift":
			id = "RC01_ROLE_BOUNDARY_DRIFT"
		case "p014-authority-leak":
			id = "RC01_P014_AUTHORITY_LEAK"
		}
		if id == "" {
			continue
		}
		count := counts[id]
		count.rcClass = obs.RCClass
		count.ruleSlug = obs.RuleSlug
		count.occurrences += max(obs.Occurrences, 1)
		counts[id] = count
	}
	var proposals []GraduationProposal
	for ruleID, count := range counts {
		if count.occurrences >= threshold && !ids[ruleID] {
			proposals = append(proposals, GraduationProposal{
				RuleID: ruleID, RCClass: count.rcClass,
				RuleSlug:    count.ruleSlug,
				Occurrences: count.occurrences,
			})
		}
	}
	sort.Slice(proposals, func(i, j int) bool { return proposals[i].RuleID < proposals[j].RuleID })
	return proposals
}

func ApplyGraduations(ctx context.Context, workspace string, threshold int) ([]GraduationProposal, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	index, err := ReadEscapeIndex(workspace)
	if err != nil {
		return nil, err
	}
	proposals := EvaluateGraduations(index, threshold)
	for _, proposal := range proposals {
		index.GraduatedDetectors = append(index.GraduatedDetectors, proposal.RuleID)
	}
	sort.Strings(index.GraduatedDetectors)
	path, err := indexPath(workspace)
	if err != nil {
		return nil, err
	}
	return proposals, writeIndex(path, index)
}

func writeIndex(path string, index EscapeIndex) error {
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return safefs.AtomicWriteFile(path, data, 0o600)
}
