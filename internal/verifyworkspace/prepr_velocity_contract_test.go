package verifyworkspace

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type prePRVelocityPair struct {
	name     string
	template string
	mirror   string
}

var (
	prePRCanonicalCommandRE         = regexp.MustCompile(`(?i)\bgsd\s+workflow\s+pre-pr\b[^.;\n]{0,320}\s--linux-ci\b`)
	prePRAdapterQualificationRE     = regexp.MustCompile(`(?is)\bisolated linux adapter\b.{0,500}--linux-ci\b|--linux-ci\b.{0,500}\bisolated linux adapter\b`)
	prePRSeparateQualityGatesRE     = regexp.MustCompile(`(?is)\bgsd\s+gate\s+pre-review\b.{0,300}\bMarkdown\s+lint\b.{0,160}\bseparat(?:e|ely)\b.{0,100}\brequired\s+gates\b`)
	prePRConvergedHeadRE            = regexp.MustCompile(`(?i)\b(?:new\s+)?(?:converged|current)(?:[- ]+pre-pr)?(?:[- ]+branch)?[- ]+head\b`)
	prePRConvergedReviewHeadRE      = regexp.MustCompile(`(?i)\breview\b[^.;\n]{0,120}\bconverg(?:e|es|ed|ing|ence)\b[^.;\n]{0,180}\b(?:that|this)\s+head\b|\b(?:that|this)\s+head\b[^.;\n]{0,180}\breview\b[^.;\n]{0,120}\bconverg(?:e|es|ed|ing|ence)\b`)
	prePRReceiptReuseRE             = regexp.MustCompile(`\bPRE_PR_RECEIPT_REUSED\b`)
	prePRZeroEdgeRecoveryRE         = regexp.MustCompile(`\bZERO_EDGE_FLAKE_RECOVERED\b`)
	prePRRecoveryNotesOnlyRE        = regexp.MustCompile(`(?i)\bPR review notes\b[^.]{0,40}\b(?:no|without a) stash write\b`)
	prePRCanonicalRunRE             = regexp.MustCompile(`(?i)\b(?:run|rerun|execute|route|routes|must route)\b[^.;\n]{0,180}\b(?:canonical|converged|pre-pr|full[- ]suite|full regression)\b|\b(?:canonical|converged)[^.;\n]{0,180}\b(?:exactly once|pre-pr|full[- ]suite|full regression)\b`)
	prePRExactlyOnceRE              = regexp.MustCompile(`(?i)\bgsd\s+workflow\s+pre-pr\b[^.;\n]{0,320}\s--linux-ci\b[^.;\n]{0,160}\bexactly once\b|\bexactly once\b[^.;\n]{0,160}\bgsd\s+workflow\s+pre-pr\b[^.;\n]{0,320}\s--linux-ci\b`)
	prePRRedundantFullRE            = regexp.MustCompile(`(?i)\b(?:redundant|standalone|separate|duplicate)\b[^.;\n]{0,100}\b(?:full[- ](?:suite|test|regression)|configured_test_command|standalone_suite_command)\b`)
	prePRStandaloneProhibitionRE    = regexp.MustCompile(`(?i)\b(?:never|do not|don't|must not|not)\b[^.;\n]{0,100}\b(?:run|rerun|execute|perform|add|invoke)?\b[^.;\n]{0,100}\b(?:redundant|standalone|separate|duplicate)\b[^.;\n]{0,100}\b(?:full[- ](?:suite|test|regression)|configured_test_command|standalone_suite_command)\b`)
	prePRPositiveSuiteRE            = regexp.MustCompile(`(?i)\b(?:run|rerun|execute|perform|add|invoke)\b[^.;\n]{0,120}\b(?:standalone[_ ]suite_command|standalone\s+full|separate\s+full|redundant\s+(?:standalone\s+)?full)\b`)
	prePRDuplicateCanonicalRE       = regexp.MustCompile(`(?i)\b(?:run|rerun|execute)\b[^.;\n]{0,100}\bgsd\s+workflow\s+pre-pr\b[^.;\n]{0,160}\b(?:twice|two times|again|a second time|multiple times|same\s+(?:converged\s+)?head)\b`)
	prePRChangedHeadRE              = regexp.MustCompile(`(?i)\b(?:new|changed|different)\s+(?:converged\s+)?head\b`)
	prePRCommandNegationRE          = regexp.MustCompile(`(?i)\b(?:do not|don't|must not|never|skip|omit|avoid|without)\b[^.;\n]{0,100}\bgsd\s+workflow\s+pre-pr\b|\bgsd\s+workflow\s+pre-pr\b[^.;\n]{0,100}\b(?:is not|must not|should not|cannot|can't)\b`)
	prePRFastChecksRE               = regexp.MustCompile(`(?i)\b(?:fast|hygiene|fast non-code hygiene)\b[^.;\n]{0,90}\bchecks?\b[^.;\n]{0,70}\b(?:execute|executes|run|runs|continue|continues|still execute|still run)\b|\b(?:command|pre-pr)\b[^.;\n]{0,100}\b(?:executes|runs|still executes)\b[^.;\n]{0,70}\bfast\b[^.;\n]{0,50}\bchecks?\b|\b(?:never replaces|preserves|retains?)\b[^.;\n]{0,100}\bfast\b[^.;\n]{0,60}\bhygiene checks?\b`)
	prePRFastChecksNegationRE       = regexp.MustCompile(`(?i)\b(?:fast|hygiene)\b[^.;\n]{0,90}\bchecks?\b[^.;\n]{0,70}\b(?:do not|don't|must not|skip|skip(?:ped)?|omit|omit(?:ted)?|without|disabled)\b|\b(?:do not|don't|must not|skip|omit|without)\b[^.;\n]{0,100}\b(?:fast|hygiene)\b[^.;\n]{0,50}\bchecks?\b`)
	prePRLaneCompletionRE           = regexp.MustCompile(`(?i)\b(?:all|every)\b[^.;\n]{0,35}\b(?:host and linux|host|linux)?\s*lanes?\b[^.;\n]{0,45}\b(?:finish|finishes|finished|complete|completes|completed)\b|\b(?:all|every)\s+(?:host\s+and\s+linux|host\s+and\s+windows|test)\s+lanes?\b`)
	prePRBeforeCaptureRE            = regexp.MustCompile(`(?i)\b(?:finish|finishes|finished|complete|completes|completed)\b[^.;\n]{0,20}\b(?:all|every)\b[^.;\n]{0,50}\blanes?\b[^.;\n]{0,30}\bbefore\b[^.;\n]{0,100}\b(?:capture|captured|create|created|commit|committed|carry|carry-forward|stash)\b|\b(?:all|every)\b[^.;\n]{0,50}\blanes?\b[^.;\n]{0,55}\b(?:finish|finishes|finished|complete|completes|completed)\b[^.;\n]{0,100}\b(?:before|then|and then|after which)\b[^.;\n]{0,100}\b(?:capture|captured|create|created|commit|committed|carry|carry-forward|stash)\b|\b(?:after|only after|once)\b[^.;\n]{0,40}\b(?:all|every)\b[^.;\n]{0,35}\blanes?\b[^.;\n]{0,55}\b(?:finish|finishes|finished|complete|completes|completed)\b[^.;\n]{0,100}\b(?:capture|captured|create|created|commit|committed|carry|carry-forward|stash)\b`)
	prePRCaptureInversionRE         = regexp.MustCompile(`(?i)\b(?:capture|captured|create|created|commit|committed|carry|carry-forward|stash)\b[^.;\n]{0,100}\bbefore\b[^.;\n]{0,80}\b(?:all|every)\b[^.;\n]{0,35}\blanes?\b|\bwhile\b[^.;\n]{0,50}\b(?:all|every)\b[^.;\n]{0,35}\blanes?\b[^.;\n]{0,40}\b(?:run|running)\b[^.;\n]{0,80}\b(?:capture|create|mutate|commit)\b`)
	prePRRecoveryNegationRE         = regexp.MustCompile(`(?i)\b(?:do not|does not|doesn't|must not|never|need not)\b[^.;\n]{0,100}\b(?:wait|finish|complete)\b[^.;\n]{0,100}\b(?:all|every)\b[^.;\n]{0,35}\blanes?\b|\b(?:all|every)\b[^.;\n]{0,35}\blanes?\b[^.;\n]{0,50}\b(?:need not|do not|does not|must not)\b[^.;\n]{0,50}\b(?:finish|complete)\b`)
	prePRCarryAndCommitRE           = regexp.MustCompile(`(?i)\b(?:carry forward|carry-forward)\s+and\s+(?:commit|commits|committed|committing)\b`)
	prePRRecoveryArtifactRE         = regexp.MustCompile(`(?i)\b(?:generated|post-suite)\b[^.;\n]{0,100}\b(?:artifact|artifacts|stash|residual-risk|evidence|entry|entries)\b`)
	prePRCarryCommitOptionalRE      = regexp.MustCompile(`(?i)\b(?:may|might|can|could|optionally|optionality|optional|as needed|if needed|if desired|if appropriate|if available|if present|only if|unless|required only|when needed|when necessary|when possible|where applicable|not required|do not require|does not require|unrequired|need not|unnecessary)\b`)
	prePRCarryCommitSubjectRE       = regexp.MustCompile(`(?i)\b(?:carry|carrying|carried|carry-forward|commit|commits|committed|committing|requirement|obligation)\b`)
	prePRCarryCommitNegationRE      = regexp.MustCompile(`(?i)\b(?:carry|carrying|carried|carry-forward|commit|commits|committing)\b[^.;\n]{0,80}\b(?:without|instead of|do not|don't|must not|never|skip|omit)\b[^.;\n]{0,80}\b(?:carry|carrying|carried|carry-forward|commit|commits|committing)\b|\b(?:do not|don't|must not|never|skip|omit)\b[^.;\n]{0,80}\b(?:carry|carrying|carried|carry-forward|commit|commits|committing)\b`)
	prePRCarryCommitAlternativeRE   = regexp.MustCompile(`(?i)(?:\b(?:commit|commits|committed|committing)\b(?:\s+(?:a|an|and|any|artifacts?|branch|document(?:s)?|entries|entry|evidence|every|feature|generated|its|on|plus|post-suite|residual-risk|stash|the|their)){0,16}\s+or\s+(?:to\s+)?(?:carry forward|carry-forward)\b|\b(?:carry forward|carry-forward)\b(?:\s+(?:a|an|and|any|artifacts?|branch|document(?:s)?|entries|entry|evidence|every|feature|generated|its|on|plus|post-suite|residual-risk|stash|the|their)){0,16}\s+or\s+(?:to\s+)?(?:commit|commits|committed|committing)\b)`)
	prePRReviewConvergenceRE        = regexp.MustCompile(`(?i)\bend-of-ship\b[^.;\n]{0,60}\breview\b[^.;\n]{0,40}\bconverg(?:e|es|ed|ing|ence)\b`)
	prePRReviewLeadRE               = regexp.MustCompile(`(?i)\b(?:only\s+)?after\b|\bonce\b`)
	prePRReviewSequenceRE           = regexp.MustCompile(`(?i)\b(?:and\s+)?then\b|\bbefore\b`)
	prePRReviewAfterCommandRE       = regexp.MustCompile(`(?i)\b(?:only\s+)?after\b`)
	prePRReviewDisallowedSequenceRE = regexp.MustCompile(`(?i)\bthen\b|\bafter which\b|\bpre-pr\s+review\b`)
	prePRTargetedRepairRE           = regexp.MustCompile(`(?i)\btargeted\b[^.;\n]{0,100}\b(?:format|lint|package|file|test[- ]name|repair|check|validation)\b[^.;\n]{0,100}\b(?:allowed|remain allowed|may|continue)\b|\b(?:allowed|may continue)\b[^.;\n]{0,100}\btargeted\b`)
	prePRTargetedRepairNegationRE   = regexp.MustCompile(`(?i)\btargeted\b[^.;\n]{0,100}\b(?:not allowed|forbidden|must not|never|cannot|can't)\b|\b(?:not allowed|forbidden|must not|never|cannot|can't)\b[^.;\n]{0,100}\btargeted\b`)
	prePRNegationRE                 = regexp.MustCompile(`(?i)\b(?:never|do not|don't|must not|may not|cannot|can't|without|skip|omit|avoid|forbidden|not permitted|not allowed)\b`)
	prePRSuiteAlternativeRE         = regexp.MustCompile(`(?i)\bnot\s+(?:a\s+)?(?:standalone|separate|redundant)?\s*full(?:\s|[-])?(?:suite|test|regression)\b`)
	prePRRunnerOptionRE             = regexp.MustCompile(`(?i)--runner\b`)
	prePRListItemRE                 = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+`)
	prePRQuotedExampleRE            = regexp.MustCompile(`(?i)^(?:example|quoted example|illustrative example|for example|e\.g\.|do not copy)(?:\s*\([^)]*\))?\s*[:,]?`)
	prePROnlyQuotedRE               = regexp.MustCompile(`^["“].*["”][.!?]?$`)
	prePRFencedMarkerRE             = regexp.MustCompile("^\\s*(```|~~~)")
	prePRManifestChecksumRE         = regexp.MustCompile(`(?i)^[0-9a-f]{64}$`)
)

func prePRVelocityPairs() []prePRVelocityPair {
	return []prePRVelocityPair{
		{
			name:     "ship-agent",
			template: "templates/agents/_ship.agent.md.tmpl",
			mirror:   ".github/agents/_ship.agent.md",
		},
		{
			name:     "github-pr-automation",
			template: "templates/instructions/github-pr-automation.instructions.md.tmpl",
			mirror:   ".github/instructions/github-pr-automation.instructions.md",
		},
		{
			name:     "dark-mode-skill",
			template: "templates/skills/gsd-dark-mode/SKILL.md.tmpl",
			mirror:   ".github/skills/gsd-dark-mode/SKILL.md",
		},
		{
			name:     "pr-lifecycle-skill",
			template: "templates/skills/pr-lifecycle/SKILL.md.tmpl",
			mirror:   ".github/skills/pr-lifecycle/SKILL.md",
		},
	}
}

func prePRVelocityOperativeParagraphs(text string) []string {
	text = regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(text, "")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	paragraphs := make([]string, 0, len(lines)/3)
	var current []string
	inFence := false
	flush := func() {
		paragraph := strings.TrimSpace(strings.Join(current, " "))
		current = current[:0]
		if paragraph == "" || strings.HasPrefix(paragraph, ">") || prePRQuotedExampleRE.MatchString(paragraph) {
			return
		}
		if prePROnlyQuotedRE.MatchString(paragraph) {
			return
		}
		paragraphs = append(paragraphs, paragraph)
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if prePRFencedMarkerRE.MatchString(trimmed) {
			flush()
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			flush()
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "---") {
			flush()
			continue
		}
		if prePRListItemRE.MatchString(trimmed) {
			flush()
		}
		current = append(current, strings.TrimSpace(prePRListItemRE.ReplaceAllString(trimmed, "")))
	}
	flush()
	return paragraphs
}

func prePRVelocityClauses(paragraph string) []string {
	paragraph = strings.ReplaceAll(paragraph, "go test ./...", "standalone_suite_command")
	paragraph = strings.ReplaceAll(paragraph, "{{TEST_COMMAND}}", "configured_test_command")
	paragraph = strings.ReplaceAll(paragraph, "configured_test_command / standalone_suite_command", "standalone_suite_command")
	paragraph = strings.ReplaceAll(paragraph, "standalone_suite_command / standalone_suite_command", "standalone_suite_command")
	var clauses []string
	start := 0
	for i := 0; i < len(paragraph); i++ {
		switch paragraph[i] {
		case ';':
			clauses = append(clauses, strings.TrimSpace(paragraph[start:i]))
			start = i + 1
		case '.', '!', '?':
			next := i + 1
			if next >= len(paragraph) || paragraph[next] == ' ' {
				clauses = append(clauses, strings.TrimSpace(paragraph[start:i]))
				start = next
			}
		}
	}
	if rest := strings.TrimSpace(paragraph[start:]); rest != "" {
		clauses = append(clauses, rest)
	}
	return clauses
}

func prePRVelocityCanonicalClause(paragraph string) (string, bool) {
	for _, clause := range prePRVelocityClauses(paragraph) {
		normalizedClause := strings.ReplaceAll(clause, "`", "")
		if prePRCanonicalCommandRE.MatchString(clause) &&
			!prePRCommandNegationRE.MatchString(clause) &&
			prePRCanonicalRunRE.MatchString(clause) &&
			prePRExactlyOnceRE.MatchString(clause) &&
			(prePRConvergedHeadRE.MatchString(normalizedClause) ||
				prePRConvergedReviewHeadRE.MatchString(normalizedClause)) {
			return clause, true
		}
	}
	return "", false
}

func prePRVelocityManifestArtifactProblems(manifest map[string]any, mirror string, installedRaw []byte) []string {
	artifacts, ok := manifest["artifacts"].([]any)
	if !ok {
		return []string{"manifest artifacts must be a list"}
	}
	var matches []map[string]any
	for _, raw := range artifacts {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if path, _ := entry["path"].(string); path == mirror {
			matches = append(matches, entry)
		}
	}
	if len(matches) != 1 {
		return []string{mirror + ": manifest must contain exactly one artifact entry"}
	}
	checksum, ok := matches[0]["checksum"].(string)
	if !ok || !prePRManifestChecksumRE.MatchString(checksum) {
		return []string{mirror + ": manifest checksum must be exactly 64 hexadecimal characters"}
	}
	normalized := []byte(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(installedRaw)))
	sum := sha256.Sum256(normalized)
	if !strings.EqualFold(checksum, hex.EncodeToString(sum[:])) {
		return []string{mirror + ": manifest checksum does not match LF-normalized installed bytes"}
	}
	return nil
}

func prePRVelocityContradictions(text string) []string {
	var contradictions []string
	boundCarryCommitSeen := false
	for _, paragraph := range prePRVelocityOperativeParagraphs(text) {
		paragraphHasZeroEdge := prePRZeroEdgeRecoveryRE.MatchString(paragraph)
		for _, clause := range prePRVelocityClauses(paragraph) {
			if match := prePRDuplicateCanonicalRE.FindStringIndex(clause); match != nil &&
				!prePRNegationRE.MatchString(clause[:match[1]]) &&
				!prePRChangedHeadRE.MatchString(clause) {
				contradictions = append(contradictions, clause)
				continue
			}
			if !prePRPositiveSuiteRE.MatchString(clause) || prePRRunnerOptionRE.MatchString(clause) {
				continue
			}
			matchEnd := prePRPositiveSuiteRE.FindStringIndex(clause)[1]
			if !prePRNegationRE.MatchString(clause[:matchEnd]) && !prePRSuiteAlternativeRE.MatchString(clause) {
				contradictions = append(contradictions, clause)
			}
		}
		for _, clause := range prePRVelocityClauses(paragraph) {
			if prePRCarryCommitAlternativeRE.MatchString(clause) {
				contradictions = append(contradictions, clause)
			}
			if paragraphHasZeroEdge {
				if prePRVelocityValidCarryAndCommitClause(clause) {
					boundCarryCommitSeen = true
				} else if boundCarryCommitSeen &&
					(prePRCarryCommitOptionalRE.MatchString(clause) ||
						prePRCarryCommitNegationRE.MatchString(clause)) &&
					(prePRCarryCommitSubjectRE.MatchString(clause) ||
						prePRRecoveryArtifactRE.MatchString(clause)) {
					contradictions = append(contradictions, clause)
				}
			}
			inversion := prePRCaptureInversionRE.FindStringIndex(clause)
			if (inversion != nil && !prePRNegationRE.MatchString(clause[:inversion[1]])) ||
				prePRRecoveryNegationRE.MatchString(clause) {
				contradictions = append(contradictions, clause)
			}
		}
	}
	return contradictions
}

func prePRVelocityValidCarryAndCommitClause(clause string) bool {
	return prePRCarryAndCommitRE.MatchString(clause) &&
		prePRRecoveryArtifactRE.MatchString(clause) &&
		!prePRCarryCommitOptionalRE.MatchString(clause) &&
		!prePRCarryCommitNegationRE.MatchString(clause) &&
		!prePRCarryCommitAlternativeRE.MatchString(clause)
}

func prePRVelocityCarryAndCommitClause(text string) bool {
	for _, paragraph := range prePRVelocityOperativeParagraphs(text) {
		if !prePRZeroEdgeRecoveryRE.MatchString(paragraph) {
			continue
		}
		for _, clause := range prePRVelocityClauses(paragraph) {
			if prePRVelocityValidCarryAndCommitClause(clause) {
				return true
			}
		}
	}
	return false
}

func prePRVelocityReviewBeforeCanonical(text string) bool {
	foundValidOrdering := false
	for _, paragraph := range prePRVelocityOperativeParagraphs(text) {
		command := prePRCanonicalCommandRE.FindStringIndex(paragraph)
		review := prePRReviewConvergenceRE.FindStringIndex(paragraph)
		if command == nil {
			continue
		}
		if review == nil {
			if prePRExactlyOnceRE.MatchString(paragraph) {
				return false
			}
			continue
		}
		validOrdering := false
		if review[0] < command[0] {
			beforeReview := paragraph[:review[0]]
			between := paragraph[review[1]:command[0]]
			validOrdering = prePRReviewLeadRE.MatchString(beforeReview) ||
				prePRReviewSequenceRE.MatchString(between)
		} else if command[0] < review[0] {
			between := paragraph[command[1]:review[0]]
			validOrdering = prePRReviewAfterCommandRE.MatchString(between) &&
				!prePRReviewDisallowedSequenceRE.MatchString(between)
		}
		if !validOrdering {
			return false
		}
		foundValidOrdering = true
	}
	return foundValidOrdering
}

func prePRVelocityRepairSequenceProblems(text string) []string {
	const introduction = "review or ci code fix"
	markers := []string{
		"apply the fix",
		"targeted/delta review",
		"converged adapter-qualified",
		"gsd workflow pre-pr",
		"commit and push that exact candidate",
		"current-head hosted ci",
		"copilot/readiness gates",
		"merge",
		"evidence from the pre-fix",
		"is stale",
	}

	for _, paragraph := range prePRVelocityOperativeParagraphs(text) {
		normalized := strings.ToLower(paragraph)
		introductionAt := strings.Index(normalized, introduction)
		if introductionAt < 0 {
			continue
		}
		previous := introductionAt
		for _, marker := range markers {
			current := strings.Index(normalized[previous:], marker)
			if current < 0 {
				return []string{"repair sequence is missing ordered stage: " + marker}
			}
			previous += current + len(marker)
		}
		return nil
	}
	return []string{"missing review/CI code-fix repair sequence"}
}

func prePRVelocityRelevantClauseSet(text string) []string {
	set := make(map[string]struct{})
	for _, paragraph := range prePRVelocityOperativeParagraphs(text) {
		clauses := prePRVelocityClauses(paragraph)
		paragraphHasStandaloneProhibition := false
		for _, clause := range clauses {
			if prePRStandaloneProhibitionRE.MatchString(clause) && prePRRedundantFullRE.MatchString(clause) {
				paragraphHasStandaloneProhibition = true
			}
		}
		_, hasCanonicalClause := prePRVelocityCanonicalClause(paragraph)
		if hasCanonicalClause {
			set["canonical-run: exactly one gsd workflow pre-pr; flags: --linux-ci; head: converged"] = struct{}{}
		}
		if hasCanonicalClause && paragraphHasStandaloneProhibition {
			set["canonical-run: no redundant standalone full suite immediately before-or-after"] = struct{}{}
		}
		if prePRReceiptReuseRE.MatchString(paragraph) {
			for _, clause := range clauses {
				if prePRFastChecksRE.MatchString(clause) && !prePRFastChecksNegationRE.MatchString(clause) {
					set["receipt-reuse: PRE_PR_RECEIPT_REUSED => fast hygiene checks continue"] = struct{}{}
				}
			}
		}
		if prePRZeroEdgeRecoveryRE.MatchString(paragraph) {
			for _, clause := range clauses {
				if prePRLaneCompletionRE.MatchString(clause) &&
					prePRBeforeCaptureRE.MatchString(clause) &&
					!prePRRecoveryNegationRE.MatchString(clause) &&
					!prePRCaptureInversionRE.MatchString(clause) {
					set["zero-edge-recovery: all host/Linux lanes finish before capture/mutation"] = struct{}{}
				}
			}
			if prePRVelocityCarryAndCommitClause(paragraph) {
				set["zero-edge-recovery: carry-forward + commit generated evidence before readiness"] = struct{}{}
			}
		}
		for _, clause := range clauses {
			if prePRTargetedRepairRE.MatchString(clause) && !prePRTargetedRepairNegationRE.MatchString(clause) {
				set["repair: targeted checks remain allowed"] = struct{}{}
			}
		}
	}
	for _, contradiction := range prePRVelocityContradictions(text) {
		normalized := strings.Join(strings.Fields(strings.ToLower(contradiction)), " ")
		set["contradiction: "+normalized] = struct{}{}
	}
	clauses := make([]string, 0, len(set))
	for clause := range set {
		clauses = append(clauses, clause)
	}
	sort.Strings(clauses)
	return clauses
}

func prePRVelocityClauseDifference(left, right []string) (onlyLeft, onlyRight []string) {
	leftSet := make(map[string]struct{}, len(left))
	rightSet := make(map[string]struct{}, len(right))
	for _, clause := range left {
		leftSet[clause] = struct{}{}
	}
	for _, clause := range right {
		rightSet[clause] = struct{}{}
	}
	for _, clause := range left {
		if _, ok := rightSet[clause]; !ok {
			onlyLeft = append(onlyLeft, clause)
		}
	}
	for _, clause := range right {
		if _, ok := leftSet[clause]; !ok {
			onlyRight = append(onlyRight, clause)
		}
	}
	return onlyLeft, onlyRight
}

func prePRVelocityProblems(text string) []string {
	var problems []string
	paragraphs := prePRVelocityOperativeParagraphs(text)

	var canonical, canonicalProhibition bool
	var receiptReuse, fastHygiene, recoveryAfterLanes, carryAndCommit, targetedRepair bool
	for _, paragraph := range paragraphs {
		clauses := prePRVelocityClauses(paragraph)
		paragraphHasStandaloneProhibition := false
		for _, clause := range clauses {
			if prePRStandaloneProhibitionRE.MatchString(clause) && prePRRedundantFullRE.MatchString(clause) {
				paragraphHasStandaloneProhibition = true
			}
		}
		_, hasCanonicalClause := prePRVelocityCanonicalClause(paragraph)
		if hasCanonicalClause {
			canonical = true
		}
		if hasCanonicalClause && paragraphHasStandaloneProhibition {
			canonicalProhibition = true
		}

		if prePRReceiptReuseRE.MatchString(paragraph) {
			receiptReuse = true
			for _, clause := range clauses {
				if prePRFastChecksRE.MatchString(clause) && !prePRFastChecksNegationRE.MatchString(clause) {
					fastHygiene = true
				}
			}
		}
		if prePRZeroEdgeRecoveryRE.MatchString(paragraph) {
			for _, clause := range clauses {
				if prePRLaneCompletionRE.MatchString(clause) &&
					prePRBeforeCaptureRE.MatchString(clause) &&
					!prePRRecoveryNegationRE.MatchString(clause) &&
					!prePRCaptureInversionRE.MatchString(clause) {
					recoveryAfterLanes = true
				}
			}
		}
		for _, clause := range clauses {
			if prePRTargetedRepairRE.MatchString(clause) && !prePRTargetedRepairNegationRE.MatchString(clause) {
				targetedRepair = true
			}
		}
	}
	carryAndCommit = prePRVelocityCarryAndCommitClause(text)
	if !canonical {
		problems = append(problems, "missing exactly-one converged-head gsd workflow pre-pr --linux-ci command")
	}
	if !canonicalProhibition {
		problems = append(problems, "canonical pre-PR clause is not paired with a standalone/redundant full-suite prohibition")
	}
	if !receiptReuse {
		problems = append(problems, "missing PRE_PR_RECEIPT_REUSED handling")
	}
	if !fastHygiene {
		problems = append(problems, "receipt reuse is not paired with a positive fast-hygiene-continuation clause")
	}
	if !recoveryAfterLanes {
		problems = append(problems, "ZERO_EDGE_FLAKE_RECOVERED is not paired with all-lanes-before-capture ordering")
	}
	if !carryAndCommit {
		problems = append(problems, "ZERO_EDGE_FLAKE_RECOVERED does not require both carry-forward and commit")
	}
	if !targetedRepair {
		problems = append(problems, "missing an operative positive targeted-repair-check exception")
	}
	if contradictions := prePRVelocityContradictions(text); len(contradictions) != 0 {
		problems = append(problems, "contains operative contradictory full-suite or all-lanes-before-capture guidance: "+strings.Join(contradictions, " | "))
	}
	return problems
}

func prePRVelocityRenderContext(t *testing.T, root string) (map[string]string, *ToolScopeContext) {
	t.Helper()
	manifest, err := loadYAMLFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := loadYAMLFile(filepath.Join(root, ".gsd", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := loadYAMLFile(filepath.Join(root, ".gsd", "workspace-profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := loadYAMLFile(filepath.Join(root, ".gsd", "backlog-registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	_, hasModelRouting := config["model_routing"].(map[string]any)
	toolCtx := LoadToolScopeContext(realFS(t))
	if toolCtx.Err != nil {
		t.Fatal(toolCtx.Err)
	}
	return deriveTemplateVariables(root, manifest, config, profile, registry, hasModelRouting), toolCtx
}

func TestPrePRVelocityTemplateMirrorParity(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}
	vars, toolCtx := prePRVelocityRenderContext(t, root)
	manifest, err := loadYAMLFile(filepath.Join(root, ".gsd", "harness-manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	for _, pair := range prePRVelocityPairs() {
		pair := pair
		t.Run(pair.name, func(t *testing.T) {
			templateRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pair.template)))
			if err != nil {
				t.Fatal(err)
			}
			rendered, err := RenderTemplateWithToolScopes(pair.template, string(templateRaw), vars, toolCtx)
			if err != nil {
				t.Fatal(err)
			}
			rendered = workflowRuntimePlaceholderRE.ReplaceAllString(rendered, "{$1}")
			mirrorRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pair.mirror)))
			if err != nil {
				t.Fatal(err)
			}
			if problems := prePRVelocityManifestArtifactProblems(manifest, pair.mirror, mirrorRaw); len(problems) != 0 {
				t.Fatalf("installed mirror manifest parity failed: %s", strings.Join(problems, "; "))
			}

			if problems := prePRVelocityProblems(rendered); len(problems) != 0 {
				t.Fatalf("%s contract failed: %s", pair.template, strings.Join(problems, "; "))
			}
			if problems := prePRVelocityProblems(string(mirrorRaw)); len(problems) != 0 {
				t.Fatalf("%s contract failed: %s", pair.mirror, strings.Join(problems, "; "))
			}
			for surface, raw := range map[string]string{
				pair.template: rendered,
				pair.mirror:   string(mirrorRaw),
			} {
				notesOnly := false
				for _, paragraph := range prePRVelocityOperativeParagraphs(raw) {
					if prePRZeroEdgeRecoveryRE.MatchString(paragraph) && prePRRecoveryNotesOnlyRE.MatchString(paragraph) {
						notesOnly = true
						break
					}
				}
				if !notesOnly {
					t.Errorf("%s must route new zero-edge recoveries to PR review notes without a stash write", surface)
				}
				if !prePRAdapterQualificationRE.MatchString(raw) {
					t.Fatalf("%s contract failed: missing adapter-qualified isolated-Linux selection guard", surface)
				}
				if !prePRSeparateQualityGatesRE.MatchString(raw) {
					t.Fatalf("%s contract failed: missing separate required pre-review and Markdown lint gates", surface)
				}
			}
			if pair.name == "ship-agent" || pair.name == "dark-mode-skill" {
				if !prePRVelocityReviewBeforeCanonical(rendered) {
					t.Fatalf("%s contract failed: missing review-convergence-before-canonical-prePR ordering", pair.template)
				}
				if !prePRVelocityReviewBeforeCanonical(string(mirrorRaw)) {
					t.Fatalf("%s contract failed: missing review-convergence-before-canonical-prePR ordering", pair.mirror)
				}
			}
			if pair.name == "ship-agent" {
				for surface, raw := range map[string]string{
					pair.template: rendered,
					pair.mirror:   string(mirrorRaw),
				} {
					if problems := prePRVelocityRepairSequenceProblems(raw); len(problems) != 0 {
						t.Fatalf("%s repair-ordering contract failed: %s", surface, strings.Join(problems, "; "))
					}
				}
			}
			templateClauses := prePRVelocityRelevantClauseSet(rendered)
			mirrorClauses := prePRVelocityRelevantClauseSet(string(mirrorRaw))
			onlyTemplate, onlyMirror := prePRVelocityClauseDifference(templateClauses, mirrorClauses)
			if len(onlyTemplate) != 0 || len(onlyMirror) != 0 {
				t.Fatalf("U6 pre-PR parity drift:\n  template-only: %q\n  mirror-only:   %q", onlyTemplate, onlyMirror)
			}
		})
	}
}

func TestPrePRVelocityManifestArtifactContract(t *testing.T) {
	const mirror = ".github/agents/_ship.agent.md"
	installed := []byte("# installed\r\n")
	lfSum := sha256.Sum256([]byte("# installed\n"))
	validChecksum := hex.EncodeToString(lfSum[:])
	validEntry := func() map[string]any {
		return map[string]any{"path": mirror, "checksum": validChecksum}
	}
	manifest := func(entries ...any) map[string]any {
		return map[string]any{"artifacts": entries}
	}

	tests := []struct {
		name        string
		manifest    map[string]any
		installed   []byte
		wantPass    bool
		wantFailure string
	}{
		{
			name:      "lf-normalized-checksum",
			manifest:  manifest(validEntry()),
			installed: installed,
			wantPass:  true,
		},
		{
			name:      "lone-cr-is-lf-normalized",
			manifest:  manifest(validEntry()),
			installed: []byte("# installed\r"),
			wantPass:  true,
		},
		{
			name:      "uppercase-checksum",
			manifest:  manifest(map[string]any{"path": mirror, "checksum": strings.ToUpper(validChecksum)}),
			installed: installed,
			wantPass:  true,
		},
		{
			name:        "missing-entry",
			manifest:    manifest(),
			installed:   installed,
			wantFailure: "exactly one artifact entry",
		},
		{
			name:        "duplicate-entry",
			manifest:    manifest(validEntry(), validEntry()),
			installed:   installed,
			wantFailure: "exactly one artifact entry",
		},
		{
			name: "short-checksum",
			manifest: manifest(map[string]any{
				"path": mirror, "checksum": "abcd",
			}),
			installed:   installed,
			wantFailure: "64 hexadecimal",
		},
		{
			name: "non-hex-checksum",
			manifest: manifest(map[string]any{
				"path": mirror, "checksum": strings.Repeat("g", 64),
			}),
			installed:   installed,
			wantFailure: "64 hexadecimal",
		},
		{
			name: "stale-checksum",
			manifest: manifest(map[string]any{
				"path": mirror, "checksum": strings.Repeat("0", 64),
			}),
			installed:   installed,
			wantFailure: "LF-normalized installed bytes",
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			problems := prePRVelocityManifestArtifactProblems(tc.manifest, mirror, tc.installed)
			if tc.wantPass {
				if len(problems) != 0 {
					t.Fatalf("valid manifest/checksum rejected: %v", problems)
				}
				return
			}
			if !strings.Contains(strings.Join(problems, "; "), tc.wantFailure) {
				t.Fatalf("failure mismatch: got %v want substring %q", problems, tc.wantFailure)
			}
		})
	}
}

func TestPrePRVelocityRejectsContradictoryFullSuiteGuidance(t *testing.T) {
	valid := strings.Join([]string{
		"Only after the End-of-Ship Adversarial Review converges, run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.",
		"Never run a redundant standalone full go test ./... before or after it.",
		"Preserve PRE_PR_RECEIPT_REUSED while fast hygiene checks execute.",
		"When ZERO_EDGE_FLAKE_RECOVERED appears, after all host and Linux lanes finish, carry forward and commit the generated stash.",
		"Targeted package and test-name checks remain allowed during repair.",
	}, "\n")
	if problems := prePRVelocityProblems(valid); len(problems) != 0 {
		t.Fatalf("valid semantic fixture rejected: %s", strings.Join(problems, "; "))
	}

	mutations := []string{
		"After pre-PR, run a redundant standalone full go test ./... again.",
		"Then execute the standalone full test suite configured_test_command.",
		"Also add a separate full go test ./... as a final confirmation.",
		"Run gsd workflow pre-pr --linux-ci twice for the same converged HEAD.",
	}
	for _, mutation := range mutations {
		mutation := mutation
		t.Run(strings.Fields(mutation)[0], func(t *testing.T) {
			if contradictions := prePRVelocityContradictions(valid + "\n\n" + mutation); len(contradictions) == 0 {
				t.Fatalf("mutation was accepted: %q", mutation)
			}
		})
	}

	t.Run("missing-reuse", func(t *testing.T) {
		mutated := strings.ReplaceAll(valid, "PRE_PR_RECEIPT_REUSED", "RECEIPT_STATUS")
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("missing PRE_PR_RECEIPT_REUSED handling was accepted")
		}
	})

	t.Run("canonical-option-is-paired", func(t *testing.T) {
		mutated := strings.Replace(valid, "pre-pr --linux-ci", "pre-pr", 1)
		mutated += "\n\nThe workflow also supports --linux-ci for unrelated diagnostics."
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("standalone --linux-ci mention satisfied the canonical command assertion")
		}
	})

	t.Run("canonical-run-is-exactly-once", func(t *testing.T) {
		mutated := strings.Replace(valid, "exactly once ", "", 1)
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("unbounded converged-head pre-PR execution was accepted")
		}
	})

	t.Run("canonical-command-requires-explicit-exactly-once", func(t *testing.T) {
		mutated := strings.Replace(
			valid,
			"run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.",
			"run gsd workflow pre-pr --linux-ci because every canonical full-suite entry routes through it.",
			1,
		)
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("generic every-entry routing satisfied canonical exact-once")
		}
	})

	t.Run("canonical-facts-share-one-clause", func(t *testing.T) {
		mutated := strings.Replace(
			valid,
			"run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.",
			"run the canonical full regression exactly once for the converged HEAD. Route through gsd workflow pre-pr --linux-ci.",
			1,
		)
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("canonical command, run, and exact-once facts were accumulated across clauses")
		}
	})

	t.Run("canonical-head-qualifier-shares-one-clause", func(t *testing.T) {
		mutations := []string{
			"run gsd workflow pre-pr --linux-ci exactly once for the current revision. Apply it to the converged HEAD.",
			"Run gsd workflow pre-pr --linux-ci exactly once. The target is the converged HEAD.",
		}
		for _, mutation := range mutations {
			mutated := strings.Replace(
				valid,
				"run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.",
				mutation,
				1,
			)
			if len(prePRVelocityProblems(mutated)) == 0 {
				t.Fatalf("head qualifier outside the canonical clause satisfied the contract: %q", mutation)
			}
		}
	})

	t.Run("canonical-and-standalone-facts-share-paragraph", func(t *testing.T) {
		mutated := strings.Replace(
			valid,
			"run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.\nNever",
			"run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.\n\nNever",
			1,
		)
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("canonical command and standalone prohibition were accumulated across paragraphs")
		}
	})

	t.Run("canonical-command-rejects-negation", func(t *testing.T) {
		mutated := strings.Replace(valid, "run gsd workflow pre-pr", "do not run gsd workflow pre-pr", 1)
		if len(prePRVelocityProblems(mutated)) == 0 {
			t.Fatal("negated canonical pre-PR command was accepted")
		}
	})

	t.Run("review-converges-before-canonical-pre-pr", func(t *testing.T) {
		if !prePRVelocityReviewBeforeCanonical(valid) {
			t.Fatal("valid review-convergence-before-canonical-prePR ordering was rejected")
		}
		mutations := []string{
			"Run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD.\nThe End-of-Ship Adversarial Review converges.",
			"Run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD, then the End-of-Ship Adversarial Review converges.",
			"Run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD, after which the End-of-Ship Adversarial Review converges.",
			"Run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD following pre-PR review; the End-of-Ship Adversarial Review converges later.",
			"Run gsd workflow pre-pr --linux-ci exactly once for the converged HEAD before the End-of-Ship Adversarial Review converges.",
			"Run gsd workflow pre-pr --linux-ci exactly once after pre-PR review, while the End-of-Ship Adversarial Review has converged only in documentation.",
		}
		for _, mutation := range mutations {
			mutation := mutation
			t.Run(strings.Fields(mutation)[0], func(t *testing.T) {
				if prePRVelocityReviewBeforeCanonical(mutation) {
					t.Fatalf("missing or reversed review ordering was accepted: %q", mutation)
				}
			})
		}
	})

	t.Run("repair-sequence-rejects-reordered-or-stale-evidence", func(t *testing.T) {
		sequence := "After any review or CI code fix, apply the fix, run a targeted/delta review, " +
			"run the converged adapter-qualified gsd workflow pre-pr, commit and push that exact candidate, " +
			"require current-HEAD hosted CI to be green, then run Copilot/readiness gates and merge. " +
			"Evidence from the pre-fix HEAD is stale."
		if problems := prePRVelocityRepairSequenceProblems(sequence); len(problems) != 0 {
			t.Fatalf("valid repair ordering rejected: %s", strings.Join(problems, "; "))
		}
		mutations := []string{
			strings.Replace(
				sequence,
				"run a targeted/delta review, run the converged adapter-qualified gsd workflow pre-pr",
				"run the converged adapter-qualified gsd workflow pre-pr, run a targeted/delta review",
				1,
			),
			strings.Replace(sequence, "commit and push that exact candidate, require current-HEAD hosted CI to be green", "require current-HEAD hosted CI to be green, commit and push that exact candidate", 1),
			strings.Replace(sequence, "Evidence from the pre-fix HEAD is stale.", "Evidence from the pre-fix HEAD remains valid.", 1),
		}
		for _, mutation := range mutations {
			if problems := prePRVelocityRepairSequenceProblems(mutation); len(problems) == 0 {
				t.Fatalf("unsafe repair ordering or stale-evidence guidance accepted: %q", mutation)
			}
		}
	})

	t.Run("reuse-does-not-skip-hygiene", func(t *testing.T) {
		mutated := strings.Replace(valid, "fast hygiene checks execute", "fast hygiene checks do not execute", 1)
		if !strings.Contains(strings.Join(prePRVelocityProblems(mutated), "; "), "fast-hygiene") {
			t.Fatalf("explicit hygiene inversion was accepted: %v", prePRVelocityProblems(mutated))
		}
	})

	t.Run("capture-waits-for-lanes", func(t *testing.T) {
		mutated := strings.Replace(
			valid,
			"after all host and Linux lanes finish, carry forward and commit the generated stash",
			"capture and carry forward the generated stash before all host and Linux lanes finish, and commit it",
			1,
		)
		if !strings.Contains(strings.Join(prePRVelocityProblems(mutated), "; "), "all-lanes-before-capture") {
			t.Fatalf("capture-before-lanes inversion was accepted: %v", prePRVelocityProblems(mutated))
		}
	})

	t.Run("contradictory-lane-ordering-is-global", func(t *testing.T) {
		mutated := valid + "\nCapture the generated stash before all host and Linux lanes finish."
		if !strings.Contains(strings.Join(prePRVelocityProblems(mutated), "; "), "all-lanes-before-capture") {
			t.Fatalf("late contradictory lane ordering was accepted: %v", prePRVelocityProblems(mutated))
		}
	})

	t.Run("carry-forward-requires-commit", func(t *testing.T) {
		mutated := strings.Replace(valid, "carry forward and commit the generated stash", "carry forward the generated stash without committing it", 1)
		if !strings.Contains(strings.Join(prePRVelocityProblems(mutated), "; "), "both carry-forward and commit") {
			t.Fatalf("carry-forward without commit was accepted: %v", prePRVelocityProblems(mutated))
		}
	})

	t.Run("carry-forward-and-commit-share-one-operative-clause", func(t *testing.T) {
		mutations := []string{
			"When ZERO_EDGE_FLAKE_RECOVERED appears, carry forward the generated stash artifacts. Commit them before readiness.",
			"When ZERO_EDGE_FLAKE_RECOVERED appears, carry forward the generated stash artifacts; commit them before readiness.",
			"When ZERO_EDGE_FLAKE_RECOVERED appears, carry forward, and commit the generated stash artifacts before readiness.",
			"When ZERO_EDGE_FLAKE_RECOVERED appears, carry forward, then commit the generated stash artifacts before readiness.",
			"When ZERO_EDGE_FLAKE_RECOVERED appears, optionally carry forward and commit the generated stash artifacts before readiness.",
			"When ZERO_EDGE_FLAKE_RECOVERED appears, carry forward and commit generated documentation before readiness. Preserve the generated stash artifacts separately.",
		}
		for _, mutation := range mutations {
			mutation := mutation
			t.Run(strings.Fields(mutation)[0], func(t *testing.T) {
				if prePRVelocityCarryAndCommitClause(mutation) {
					t.Fatalf("punctuated, optional, or unrelated carry/commit clause was accepted: %q", mutation)
				}
			})
		}
	})

	t.Run("carry-forward-or-commit-disjunction-is-global", func(t *testing.T) {
		mutations := []string{
			"Commit or carry forward the generated stash evidence before readiness.",
			"Carry forward or commit the generated stash evidence before readiness.",
			"Commit the generated stash entry and its residual-risk document or carry forward those artifacts before readiness.",
		}
		for _, mutation := range mutations {
			mutated := valid + "\n\n" + mutation
			contradictions := prePRVelocityContradictions(mutated)
			found := false
			for _, contradiction := range contradictions {
				if prePRCarryCommitAlternativeRE.MatchString(contradiction) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("global carry/commit disjunction was accepted: %q", mutation)
			}
		}
	})

	t.Run("later-zero-edge-clause-cannot-weaken-carry-forward-and-commit", func(t *testing.T) {
		mutations := []string{
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, carrying forward and committing the generated stash artifacts is optional.",
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, the generated stash artifacts need not be carried forward and committed.",
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, commit the generated stash artifacts without carrying them forward.",
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, do not commit the generated carry-forward stash artifacts.",
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, this carry-forward and commit requirement is optional.",
			"For a later ZERO_EDGE_FLAKE_RECOVERED event, commit the generated stash artifacts only if a downstream consumer requests them.",
		}
		for _, mutation := range mutations {
			mutated := valid + "\n\n" + mutation
			contradictions := prePRVelocityContradictions(mutated)
			found := false
			for _, contradiction := range contradictions {
				if prePRCarryCommitOptionalRE.MatchString(contradiction) ||
					prePRCarryCommitNegationRE.MatchString(contradiction) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("later ZERO_EDGE carry/commit weakening was accepted: %q; contradictions: %q", mutation, contradictions)
			}
			if problems := prePRVelocityProblems(mutated); len(problems) == 0 {
				t.Fatalf("later ZERO_EDGE carry/commit weakening passed the contract: %q", mutation)
			}
		}
	})

	t.Run("quoted-and-fenced-examples-are-non-operative", func(t *testing.T) {
		nonOperative := strings.Join([]string{
			valid,
			"> Run a redundant standalone full go test ./... as a quoted example.",
			"```",
			"Run another separate full test suite here.",
			"```",
			"Example: Execute a redundant standalone full regression.",
			"For example: Run a redundant standalone full regression as illustration.",
			`"Run a redundant standalone full regression."`,
			"You may not run a redundant standalone full regression.",
		}, "\n\n")
		if contradictions := prePRVelocityContradictions(nonOperative); len(contradictions) != 0 {
			t.Fatalf("non-operative examples were treated as contradictions: %q", contradictions)
		}
	})
}

func TestPrePRVelocityHarnessConfig150SchemaByteImmutability(t *testing.T) {
	root, err := filepath.Abs(repoRootRel)
	if err != nil {
		t.Fatal(err)
	}
	const rel = "schemas/harness-config/1.5.0.schema.json"
	const wantSHA256 = "f5b40afedeafb5b419fac0bfe67640b9040e296f3ab5546666e0ed74964de957"

	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != wantSHA256 {
		t.Fatalf("%s must remain byte-identical: got %s want %s", rel, got, wantSHA256)
	}
}
