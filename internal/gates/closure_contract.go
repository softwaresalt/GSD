package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"gopkg.in/yaml.v3"
)

// Constants for task and shipment closure evidence contracts.
const (
	ClosureContractSchemaVersion = "1.0.0"
	MaxCheckCount                = 32
	MaxSummaryLength             = 512
	MaxCheckKeyLength            = 64
)

var (
	// ClosureGateReasonCodes is the closed set of machine-parseable reason codes.
	ClosureGateReasonCodes = map[string]bool{
		"CLOSURE_EVIDENCE_VALID":                   true,
		"BOOTSTRAP_BYPASS_AUTHORIZED":              true,
		"BOOTSTRAP_GRANT_INVALID":                  true,
		"MISSING_CLOSURE_EVIDENCE":                 true,
		"MALFORMED_CLOSURE_EVIDENCE":               true,
		"UNSUPPORTED_CLOSURE_SCHEMA_VERSION":       true,
		"INVALID_CLOSURE_COMMIT_SHA":               true,
		"STALE_EVIDENCE_COMMIT_MISMATCH":           true,
		"INVALID_VERIFICATION_TIMESTAMP":           true,
		"CHECKS_NOT_VERIFIED":                      true,
		"UNSAFE_CHECK_SUMMARY":                     true,
		"MISSING_MEMBER_CLOSURE_EVIDENCE":          true,
		"STALE_MEMBER_EVIDENCE":                    true,
		"MISSING_SHIPMENT_CLOSURE_EVIDENCE":        true,
		"MALFORMED_SHIPMENT_CLOSURE_EVIDENCE":      true,
		"SHIPMENT_MANAGED_SURFACES_DIRTY":          true,
		"SHIPMENT_RUNTIME_VERIFICATION_INCOMPLETE": true,
	}
	TerminalDoneTaskStatuses       = map[string]bool{"done": true, "shipped": true}
	VerifiedCheckStates            = map[string]bool{"pass": true, "skip": true}
	AcceptableRuntimeVerifications = map[string]bool{"pass": true, "not_applicable": true}

	gitSHA40Re           = regexp.MustCompile(`^[0-9a-f]{40}$`)
	iso8601UTCRe         = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,6})?(?:Z|[+-]\d{2}:\d{2})$`)
	safeCheckKeyRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	safeSummaryControlRe = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)
)

// ClosureGateVerdict is a structured, fail-closed verdict emitted by task/shipment closure gates.
type ClosureGateVerdict struct {
	TargetID            string           `json:"target_id"`
	TargetType          string           `json:"target_type"`
	Passed              bool             `json:"passed"`
	ReasonCode          string           `json:"reason_code"`
	Summary             string           `json:"summary"`
	Violations          []string         `json:"violations"`
	Remediation         []string         `json:"remediation"`
	BootstrapBypassUsed bool             `json:"bootstrap_bypass_used"`
	CheckedCommitSHA    string           `json:"checked_commit_sha"`
	MemberVerdicts      []map[string]any `json:"member_verdicts"`
}

// ToMap serializes ClosureGateVerdict to a map.
func (v ClosureGateVerdict) ToMap() map[string]any {
	status := "FAIL"
	if v.Passed {
		status = "PASS"
	}
	viols := v.Violations
	if viols == nil {
		viols = []string{}
	}
	rems := v.Remediation
	if rems == nil {
		rems = []string{}
	}
	mvs := v.MemberVerdicts
	if mvs == nil {
		mvs = []map[string]any{}
	}
	return map[string]any{
		"status":                status,
		"target_id":             v.TargetID,
		"target_type":           v.TargetType,
		"passed":                v.Passed,
		"reason_code":           v.ReasonCode,
		"summary":               v.Summary,
		"violations":            viols,
		"remediation":           rems,
		"bootstrap_bypass_used": v.BootstrapBypassUsed,
		"checked_commit_sha":    v.CheckedCommitSHA,
		"member_verdicts":       mvs,
	}
}

func isStrictBool(v any) (bool, bool) {
	b, ok := v.(bool)
	return b, ok
}

func isSafeSummaryString(val any, maxLen int) bool {
	s, ok := val.(string)
	if !ok {
		return false
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || len(s) > maxLen {
		return false
	}
	if safeSummaryControlRe.MatchString(s) {
		return false
	}
	return true
}

func validateChecksMapping(checksObj any) (bool, string, []string) {
	m, ok := checksObj.(map[string]any)
	if !ok || len(m) == 0 {
		return false, "MALFORMED_CLOSURE_EVIDENCE", []string{"`closure_evidence.checks` must be a non-empty mapping of check names to check results."}
	}
	if len(m) > MaxCheckCount {
		return false, "MALFORMED_CLOSURE_EVIDENCE", []string{fmt.Sprintf("`closure_evidence.checks` exceeds maximum allowed check entries (%d > %d).", len(m), MaxCheckCount)}
	}
	var violations []string
	hasUnverified := false
	hasUnsafeSummary := false

	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, rawKey := range keys {
		rawEntry := m[rawKey]
		if !safeCheckKeyRe.MatchString(rawKey) || len(rawKey) > MaxCheckKeyLength {
			violations = append(violations, fmt.Sprintf("Check key %q does not match safe identifier contract `^[a-z0-9][a-z0-9_-]{0,63}$`.", rawKey))
			continue
		}
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			violations = append(violations, fmt.Sprintf("Check `%s` value must be an object with `status` and `summary`.", rawKey))
			continue
		}
		for ek := range entry {
			if ek != "status" && ek != "summary" {
				violations = append(violations, fmt.Sprintf("Check `%s` contains unexpected property %v; only `status` and `summary` are permitted.", rawKey, []string{ek}))
			}
		}
		st, _ := entry["status"].(string)
		summary := entry["summary"]
		if st != "pass" && st != "skip" && st != "fail" {
			violations = append(violations, fmt.Sprintf("Check `%s.status` must be one of ('pass', 'skip', 'fail'); got %v.", rawKey, entry["status"]))
		} else if !VerifiedCheckStates[st] {
			hasUnverified = true
			violations = append(violations, fmt.Sprintf("Check `%s` reported non-verified status `%s` (must be `pass` or `skip` for closure).", rawKey, st))
		}
		if !isSafeSummaryString(summary, MaxSummaryLength) {
			hasUnsafeSummary = true
			violations = append(violations, fmt.Sprintf("Check `%s.summary` must be a non-empty printable string <= %d chars without control characters.", rawKey, MaxSummaryLength))
		}
	}

	if len(violations) == 0 {
		return true, "CLOSURE_EVIDENCE_VALID", nil
	}
	if hasUnverified {
		return false, "CHECKS_NOT_VERIFIED", violations
	}
	if hasUnsafeSummary {
		return false, "UNSAFE_CHECK_SUMMARY", violations
	}
	return false, "MALFORMED_CLOSURE_EVIDENCE", violations
}

// EvaluateTaskClosureEvidence validates a task's custom_fields.closure_evidence against the fail-closed contract.
func EvaluateTaskClosureEvidence(taskID string, customFields map[string]any, expectedCommitSHA string, allowBootstrapBypass bool, bootstrapGrant *GrantResolution) ClosureGateVerdict {
	normExpected := strings.ToLower(strings.TrimSpace(expectedCommitSHA))
	if normExpected != "" && !gitSHA40Re.MatchString(normExpected) {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "INVALID_CLOSURE_COMMIT_SHA",
			Summary:          fmt.Sprintf("Task %s: expected_commit_sha %q is not a valid 40-char lowercase hex git SHA.", taskID, expectedCommitSHA),
			Violations:       []string{fmt.Sprintf("Caller supplied malformed expected_commit_sha: %q.", expectedCommitSHA)},
			Remediation:      []string{"Pass a full 40-character lowercase git commit SHA (`git rev-parse HEAD`)."},
			CheckedCommitSHA: expectedCommitSHA,
		}
	}

	if customFields == nil {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: custom_fields must be a mapping.", taskID),
			Violations:       []string{"Task frontmatter `custom_fields` is not a mapping."},
			Remediation:      []string{"Record structured `custom_fields.closure_evidence` before marking task done."},
			CheckedCommitSHA: normExpected,
		}
	}

	rawEvidence, hasEv := customFields["closure_evidence"]
	if !hasEv || rawEvidence == nil {
		if allowBootstrapBypass {
			var rej *BootstrapRejection
			var grantOK bool
			if bootstrapGrant != nil {
				if bootstrapGrant.Rejection != nil {
					rej = bootstrapGrant.Rejection
				} else if bootstrapGrant.Token == "" {
					rej = &BootstrapRejection{
						Field:  BootstrapGrantEnvVar,
						Reason: fmt.Sprintf("%s is not set; bootstrap bypass requires both field and grant", BootstrapGrantEnvVar),
					}
				} else {
					grantOK = true
				}
			}
			reasonRej := ValidateBootstrapReason(taskID, customFields)
			if grantOK && reasonRej == nil {
				reasonStr := strings.TrimSpace(fmt.Sprintf("%v", customFields["closure_bootstrap_reason"]))
				return ClosureGateVerdict{
					TargetID:            taskID,
					TargetType:          "task",
					Passed:              true,
					ReasonCode:          "BOOTSTRAP_BYPASS_AUTHORIZED",
					Summary:             fmt.Sprintf("Task %s: authorized via explicit bootstrap exception (%s).", taskID, reasonStr),
					BootstrapBypassUsed: true,
					CheckedCommitSHA:    normExpected,
				}
			}
			if bootstrapGrant != nil {
				var activeRej BootstrapRejection
				if rej != nil {
					activeRej = *rej
				} else if reasonRej != nil {
					activeRej = *reasonRej
				}
				return ClosureGateVerdict{
					TargetID:         taskID,
					TargetType:       "task",
					Passed:           false,
					ReasonCode:       "BOOTSTRAP_GRANT_INVALID",
					Summary:          fmt.Sprintf("Task %s: bootstrap bypass rejected (%s: %s).", taskID, activeRej.Field, activeRej.Reason),
					Violations:       []string{fmt.Sprintf("Bootstrap bypass rejected on `%s`: %s", activeRej.Field, activeRej.Reason)},
					Remediation:      []string{"Record structured `custom_fields.closure_evidence`, or satisfy both the bootstrap reason field and a matching `GSD_BOOTSTRAP_GRANT` token for a 212-F task."},
					CheckedCommitSHA: normExpected,
				}
			}
			if _, hasReason := customFields["closure_bootstrap_reason"]; hasReason && reasonRej == nil {
				reasonStr := strings.TrimSpace(fmt.Sprintf("%v", customFields["closure_bootstrap_reason"]))
				return ClosureGateVerdict{
					TargetID:            taskID,
					TargetType:          "task",
					Passed:              true,
					ReasonCode:          "BOOTSTRAP_BYPASS_AUTHORIZED",
					Summary:             fmt.Sprintf("Task %s: authorized via explicit bootstrap exception (%s).", taskID, reasonStr),
					BootstrapBypassUsed: true,
					CheckedCommitSHA:    normExpected,
				}
			}
		}
		return ClosureGateVerdict{
			TargetID:   taskID,
			TargetType: "task",
			Passed:     false,
			ReasonCode: "MISSING_CLOSURE_EVIDENCE",
			Summary:    fmt.Sprintf("Task %s: missing required `custom_fields.closure_evidence`.", taskID),
			Violations: []string{"`custom_fields.closure_evidence` is absent or null."},
			Remediation: []string{
				"Run `gsd gate closure-evidence --task-id <ID> --commit-sha $(git rev-parse HEAD)` and persist `custom_fields.closure_evidence` before marking the task `done`.",
			},
			CheckedCommitSHA: normExpected,
		}
	}

	ev, ok := rawEvidence.(map[string]any)
	if !ok {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: `custom_fields.closure_evidence` must be a mapping.", taskID),
			Violations:       []string{"`custom_fields.closure_evidence` is not a JSON/YAML object."},
			Remediation:      []string{"Provide a structured `closure_evidence` object conforming to `schemas/task-closure-evidence.schema.json`."},
			CheckedCommitSHA: normExpected,
		}
	}

	allowedKeys := map[string]bool{
		"schema_version":  true,
		"task_id":         true,
		"commit_sha":      true,
		"verified_at_utc": true,
		"checks":          true,
		"all_verified":    true,
	}
	var unexpected []string
	for k := range ev {
		if !allowedKeys[k] {
			unexpected = append(unexpected, k)
		}
	}
	sort.Strings(unexpected)
	if len(unexpected) > 0 {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence` contains unexpected fields %v.", taskID, unexpected),
			Violations:       []string{fmt.Sprintf("Unexpected properties in `closure_evidence`: %v.", unexpected)},
			Remediation:      []string{"Remove unknown fields so `closure_evidence` matches `schemas/task-closure-evidence.schema.json`."},
			CheckedCommitSHA: normExpected,
		}
	}

	sv, ok := ev["schema_version"].(string)
	if !ok {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.schema_version` is missing or not a string.", taskID),
			Violations:       []string{"`closure_evidence.schema_version` must be a string."},
			Remediation:      []string{fmt.Sprintf("Set `closure_evidence.schema_version` to %q.", ClosureContractSchemaVersion)},
			CheckedCommitSHA: normExpected,
		}
	}
	if sv != ClosureContractSchemaVersion {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "UNSUPPORTED_CLOSURE_SCHEMA_VERSION",
			Summary:          fmt.Sprintf("Task %s: unsupported `closure_evidence.schema_version` %q (expected %q).", taskID, sv, ClosureContractSchemaVersion),
			Violations:       []string{fmt.Sprintf("Unsupported schema_version %q.", sv)},
			Remediation:      []string{fmt.Sprintf("Migrate `closure_evidence` to schema_version %q.", ClosureContractSchemaVersion)},
			CheckedCommitSHA: normExpected,
		}
	}

	evTaskID, ok := ev["task_id"].(string)
	if !ok || strings.TrimSpace(evTaskID) != taskID {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.task_id` (%v) does not match task ID %q.", taskID, ev["task_id"], taskID),
			Violations:       []string{fmt.Sprintf("Evidence `task_id` mismatch: expected %q, got %v.", taskID, ev["task_id"])},
			Remediation:      []string{"Ensure `closure_evidence.task_id` matches the backlog item `id`."},
			CheckedCommitSHA: normExpected,
		}
	}

	commitSHA, ok := ev["commit_sha"].(string)
	if !ok || !gitSHA40Re.MatchString(commitSHA) {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "INVALID_CLOSURE_COMMIT_SHA",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.commit_sha` (%v) is not a 40-char lowercase hex git SHA.", taskID, ev["commit_sha"]),
			Violations:       []string{fmt.Sprintf("Invalid `commit_sha`: %v.", ev["commit_sha"])},
			Remediation:      []string{"Record the full 40-character lowercase git commit SHA from `git rev-parse HEAD`."},
			CheckedCommitSHA: normExpected,
		}
	}

	if normExpected != "" && commitSHA != normExpected {
		return ClosureGateVerdict{
			TargetID:   taskID,
			TargetType: "task",
			Passed:     false,
			ReasonCode: "STALE_EVIDENCE_COMMIT_MISMATCH",
			Summary:    fmt.Sprintf("Task %s: stale closure evidence (`commit_sha` %s != expected %s).", taskID, commitSHA[:12], normExpected[:12]),
			Violations: []string{
				fmt.Sprintf("Evidence commit_sha %q does not match expected commit %q.", commitSHA, normExpected),
			},
			Remediation: []string{
				"Re-run validation gates on the latest commit and update `closure_evidence.commit_sha` and `verified_at_utc`.",
			},
			CheckedCommitSHA: normExpected,
		}
	}

	verifiedAt, ok := ev["verified_at_utc"].(string)
	if !ok || !iso8601UTCRe.MatchString(verifiedAt) {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "INVALID_VERIFICATION_TIMESTAMP",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.verified_at_utc` (%v) is not a valid ISO-8601 UTC timestamp.", taskID, ev["verified_at_utc"]),
			Violations:       []string{fmt.Sprintf("Invalid `verified_at_utc`: %v.", ev["verified_at_utc"])},
			Remediation:      []string{"Set `verified_at_utc` to an ISO-8601 UTC timestamp such as `2026-04-12T15:04:05Z`."},
			CheckedCommitSHA: commitSHA,
		}
	}

	allVerified, isBool := isStrictBool(ev["all_verified"])
	if !isBool {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "MALFORMED_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.all_verified` must be a boolean.", taskID),
			Violations:       []string{fmt.Sprintf("`all_verified` must be boolean true, got %v.", ev["all_verified"])},
			Remediation:      []string{"Set `all_verified: true` only when all recorded checks have `pass` or `skip` status."},
			CheckedCommitSHA: commitSHA,
		}
	}
	if !allVerified {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       "CHECKS_NOT_VERIFIED",
			Summary:          fmt.Sprintf("Task %s: `closure_evidence.all_verified` is `false`.", taskID),
			Violations:       []string{"`closure_evidence.all_verified` is false."},
			Remediation:      []string{"Resolve failing checks and set `all_verified: true` after verification passes."},
			CheckedCommitSHA: commitSHA,
		}
	}

	checksOK, checksReason, checkViols := validateChecksMapping(ev["checks"])
	if !checksOK {
		return ClosureGateVerdict{
			TargetID:         taskID,
			TargetType:       "task",
			Passed:           false,
			ReasonCode:       checksReason,
			Summary:          fmt.Sprintf("Task %s: closure evidence check validation failed (%s).", taskID, checksReason),
			Violations:       checkViols,
			Remediation:      []string{"Ensure every check entry in `closure_evidence.checks` has `status` in (`pass`, `skip`) and a clean printable `summary`."},
			CheckedCommitSHA: commitSHA,
		}
	}

	checksMap := ev["checks"].(map[string]any)
	return ClosureGateVerdict{
		TargetID:         taskID,
		TargetType:       "task",
		Passed:           true,
		ReasonCode:       "CLOSURE_EVIDENCE_VALID",
		Summary:          fmt.Sprintf("Task %s: closure evidence verified (%d check(s) at commit %s).", taskID, len(checksMap), commitSHA[:12]),
		CheckedCommitSHA: commitSHA,
	}
}

// EvaluateShipmentClosureEvidence validates shipment-level closure readiness across all member tasks and shipment metadata.
func EvaluateShipmentClosureEvidence(shipmentID string, shipmentCustomFields map[string]any, memberCustomFieldsByID map[string]map[string]any, expectedCommitSHA string, requiredMemberCommitByID map[string]string, allowBootstrapBypass bool, bootstrapGrant *GrantResolution) ClosureGateVerdict {
	normExpected := strings.ToLower(strings.TrimSpace(expectedCommitSHA))
	if normExpected != "" && !gitSHA40Re.MatchString(normExpected) {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "INVALID_CLOSURE_COMMIT_SHA",
			Summary:          fmt.Sprintf("Shipment %s: expected_commit_sha %q is not a valid 40-char lowercase hex git SHA.", shipmentID, expectedCommitSHA),
			Violations:       []string{fmt.Sprintf("Caller supplied malformed expected_commit_sha: %q.", expectedCommitSHA)},
			Remediation:      []string{"Pass a full 40-character lowercase git commit SHA (`git rev-parse HEAD`)."},
			CheckedCommitSHA: expectedCommitSHA,
		}
	}
	if len(memberCustomFieldsByID) == 0 {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MISSING_MEMBER_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: no member tasks provided for closure verification.", shipmentID),
			Violations:       []string{"Shipment has zero member task records for closure verification."},
			Remediation:      []string{"Supply all shipment member task IDs and their `custom_fields` mappings."},
			CheckedCommitSHA: normExpected,
		}
	}

	var memberIDs []string
	for id := range memberCustomFieldsByID {
		memberIDs = append(memberIDs, id)
	}
	sort.Strings(memberIDs)

	var memberVerdicts []map[string]any
	var memberViolations []string
	hasMissingMember := false
	hasStaleMember := false

	for _, mID := range memberIDs {
		mFields := memberCustomFieldsByID[mID]
		mExpectedCommit := ""
		if requiredMemberCommitByID != nil {
			mExpectedCommit = requiredMemberCommitByID[mID]
		}
		mv := EvaluateTaskClosureEvidence(mID, mFields, mExpectedCommit, allowBootstrapBypass, bootstrapGrant)
		memberVerdicts = append(memberVerdicts, mv.ToMap())
		if !mv.Passed {
			if mv.ReasonCode == "STALE_EVIDENCE_COMMIT_MISMATCH" {
				hasStaleMember = true
			} else {
				hasMissingMember = true
			}
			memberViolations = append(memberViolations, fmt.Sprintf("Member `%s` failed closure check (`%s`): %s", mID, mv.ReasonCode, mv.Summary))
		}
	}

	if len(memberViolations) > 0 {
		rc := "MISSING_MEMBER_CLOSURE_EVIDENCE"
		if hasStaleMember && !hasMissingMember {
			rc = "STALE_MEMBER_EVIDENCE"
		}
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       rc,
			Summary:          fmt.Sprintf("Shipment %s: %d/%d member task(s) failed closure evidence verification.", shipmentID, len(memberViolations), len(memberVerdicts)),
			Violations:       memberViolations,
			Remediation:      []string{"Ensure every member task in the shipment has valid, fresh `custom_fields.closure_evidence` before shipping."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	if shipmentCustomFields == nil {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `shipment_custom_fields` must be a mapping.", shipmentID),
			Violations:       []string{"Shipment `custom_fields` is not a mapping."},
			Remediation:      []string{"Record `custom_fields.closure_evidence` on the shipment artifact before closing."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	rawShipEv, hasShipEv := shipmentCustomFields["closure_evidence"]
	if !hasShipEv || rawShipEv == nil {
		return ClosureGateVerdict{
			TargetID:   shipmentID,
			TargetType: "shipment",
			Passed:     false,
			ReasonCode: "MISSING_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:    fmt.Sprintf("Shipment %s: missing required `custom_fields.closure_evidence` on shipment artifact.", shipmentID),
			Violations: []string{"Shipment `custom_fields.closure_evidence` is absent or null."},
			Remediation: []string{
				"Run `gsd gate closure-evidence --shipment-id <ID> --commit-sha $(git rev-parse HEAD)` and record shipment `custom_fields.closure_evidence` before closing.",
			},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	shipEv, ok := rawShipEv.(map[string]any)
	if !ok {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `custom_fields.closure_evidence` must be a mapping.", shipmentID),
			Violations:       []string{"Shipment `custom_fields.closure_evidence` is not a JSON/YAML object."},
			Remediation:      []string{"Provide a structured shipment `closure_evidence` object conforming to `schemas/shipment-closure-evidence.schema.json`."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	allowedKeys := map[string]bool{
		"schema_version":         true,
		"shipment_id":            true,
		"commit_sha":             true,
		"verified_at_utc":        true,
		"member_task_ids":        true,
		"managed_surfaces_clean": true,
		"runtime_verification":   true,
		"checks":                 true,
		"all_verified":           true,
	}
	var unexpected []string
	for k := range shipEv {
		if !allowedKeys[k] {
			unexpected = append(unexpected, k)
		}
	}
	sort.Strings(unexpected)
	if len(unexpected) > 0 {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence` contains unexpected fields %v.", shipmentID, unexpected),
			Violations:       []string{fmt.Sprintf("Unexpected properties in shipment `closure_evidence`: %v.", unexpected)},
			Remediation:      []string{"Remove unknown fields so shipment `closure_evidence` matches `schemas/shipment-closure-evidence.schema.json`."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	sv, ok := shipEv["schema_version"].(string)
	if !ok {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.schema_version` is missing or not a string.", shipmentID),
			Violations:       []string{"`closure_evidence.schema_version` must be a string."},
			Remediation:      []string{fmt.Sprintf("Set `closure_evidence.schema_version` to %q.", ClosureContractSchemaVersion)},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}
	if sv != ClosureContractSchemaVersion {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "UNSUPPORTED_CLOSURE_SCHEMA_VERSION",
			Summary:          fmt.Sprintf("Shipment %s: unsupported `closure_evidence.schema_version` %q.", shipmentID, sv),
			Violations:       []string{fmt.Sprintf("Unsupported schema_version %q.", sv)},
			Remediation:      []string{fmt.Sprintf("Migrate shipment `closure_evidence` to schema_version %q.", ClosureContractSchemaVersion)},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	evShipID, ok := shipEv["shipment_id"].(string)
	if !ok || strings.TrimSpace(evShipID) != shipmentID {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.shipment_id` (%v) does not match %q.", shipmentID, shipEv["shipment_id"], shipmentID),
			Violations:       []string{fmt.Sprintf("Evidence `shipment_id` mismatch: expected %q, got %v.", shipmentID, shipEv["shipment_id"])},
			Remediation:      []string{"Ensure `closure_evidence.shipment_id` matches the shipment artifact `id`."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	commitSHA, ok := shipEv["commit_sha"].(string)
	if !ok || !gitSHA40Re.MatchString(commitSHA) {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "INVALID_CLOSURE_COMMIT_SHA",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.commit_sha` (%v) is not a 40-char lowercase hex git SHA.", shipmentID, shipEv["commit_sha"]),
			Violations:       []string{fmt.Sprintf("Invalid shipment `commit_sha`: %v.", shipEv["commit_sha"])},
			Remediation:      []string{"Record the full 40-character lowercase git commit SHA from `git rev-parse HEAD`."},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	if normExpected != "" && commitSHA != normExpected {
		return ClosureGateVerdict{
			TargetID:   shipmentID,
			TargetType: "shipment",
			Passed:     false,
			ReasonCode: "STALE_EVIDENCE_COMMIT_MISMATCH",
			Summary:    fmt.Sprintf("Shipment %s: stale closure evidence (`commit_sha` %s != expected %s).", shipmentID, commitSHA[:12], normExpected[:12]),
			Violations: []string{
				fmt.Sprintf("Shipment evidence commit_sha %q does not match expected commit %q.", commitSHA, normExpected),
			},
			Remediation: []string{
				"Re-run shipment verification on the current HEAD commit and update shipment `closure_evidence`.",
			},
			CheckedCommitSHA: normExpected,
			MemberVerdicts:   memberVerdicts,
		}
	}

	verifiedAt, ok := shipEv["verified_at_utc"].(string)
	if !ok || !iso8601UTCRe.MatchString(verifiedAt) {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "INVALID_VERIFICATION_TIMESTAMP",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.verified_at_utc` (%v) is not a valid ISO-8601 UTC timestamp.", shipmentID, shipEv["verified_at_utc"]),
			Violations:       []string{fmt.Sprintf("Invalid shipment `verified_at_utc`: %v.", shipEv["verified_at_utc"])},
			Remediation:      []string{"Set `verified_at_utc` to an ISO-8601 UTC timestamp."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	var recordedSet map[string]bool
	var listOK bool
	switch mt := shipEv["member_task_ids"].(type) {
	case []any:
		if len(mt) > 0 {
			recordedSet = make(map[string]bool, len(mt))
			listOK = true
			for _, x := range mt {
				s, ok := x.(string)
				if !ok || strings.TrimSpace(s) == "" {
					listOK = false
					break
				}
				recordedSet[strings.TrimSpace(s)] = true
			}
		}
	case []string:
		if len(mt) > 0 {
			recordedSet = make(map[string]bool, len(mt))
			listOK = true
			for _, s := range mt {
				if strings.TrimSpace(s) == "" {
					listOK = false
					break
				}
				recordedSet[strings.TrimSpace(s)] = true
			}
		}
	}
	if !listOK {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.member_task_ids` must be a non-empty list of task IDs.", shipmentID),
			Violations:       []string{"`member_task_ids` must be a non-empty list of non-empty strings."},
			Remediation:      []string{"List all shipment member task IDs in `closure_evidence.member_task_ids`."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}
	sameMembers := len(recordedSet) == len(memberIDs)
	if sameMembers {
		for _, id := range memberIDs {
			if !recordedSet[id] {
				sameMembers = false
				break
			}
		}
	}
	if !sameMembers {
		var recSorted []string
		for k := range recordedSet {
			recSorted = append(recSorted, k)
		}
		sort.Strings(recSorted)
		return ClosureGateVerdict{
			TargetID:   shipmentID,
			TargetType: "shipment",
			Passed:     false,
			ReasonCode: "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:    fmt.Sprintf("Shipment %s: `closure_evidence.member_task_ids` does not match shipment manifest members.", shipmentID),
			Violations: []string{
				fmt.Sprintf("Evidence `member_task_ids` %v != manifest members %v.", recSorted, memberIDs),
			},
			Remediation:      []string{"Synchronize `closure_evidence.member_task_ids` with the shipment's manifest items."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	managedClean, isBool := isStrictBool(shipEv["managed_surfaces_clean"])
	if !isBool {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE",
			Summary:          fmt.Sprintf("Shipment %s: `managed_surfaces_clean` must be a boolean.", shipmentID),
			Violations:       []string{fmt.Sprintf("`managed_surfaces_clean` must be boolean, got %v.", shipEv["managed_surfaces_clean"])},
			Remediation:      []string{"Run `verify-workspace` and set `managed_surfaces_clean: true` when clean."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}
	if !managedClean {
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       "SHIPMENT_MANAGED_SURFACES_DIRTY",
			Summary:          fmt.Sprintf("Shipment %s: `managed_surfaces_clean` is `false` — workspace drift or checksum mismatch remains.", shipmentID),
			Violations:       []string{"`closure_evidence.managed_surfaces_clean` is false."},
			Remediation:      []string{"Resolve all `verify-workspace` drift/checksum findings before closing the shipment."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	rv, ok := shipEv["runtime_verification"].(string)
	if !ok || !AcceptableRuntimeVerifications[rv] {
		reasonCode := "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE"
		if rv == "fail" {
			reasonCode = "SHIPMENT_RUNTIME_VERIFICATION_INCOMPLETE"
		}
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       reasonCode,
			Summary:          fmt.Sprintf("Shipment %s: `runtime_verification` is %v (must be `pass` or `not_applicable`).", shipmentID, shipEv["runtime_verification"]),
			Violations:       []string{fmt.Sprintf("`runtime_verification` is %v.", shipEv["runtime_verification"])},
			Remediation:      []string{"Complete runtime verification (`pass`) or document why no runtime surface was affected (`not_applicable`)."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	allVerified, isBool := isStrictBool(shipEv["all_verified"])
	if !isBool || !allVerified {
		rc := "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE"
		if isBool && !allVerified {
			rc = "CHECKS_NOT_VERIFIED"
		}
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       rc,
			Summary:          fmt.Sprintf("Shipment %s: `closure_evidence.all_verified` must be boolean `true`.", shipmentID),
			Violations:       []string{fmt.Sprintf("`closure_evidence.all_verified` is %v.", shipEv["all_verified"])},
			Remediation:      []string{"Verify all shipment closure checks pass and set `all_verified: true`."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	checksOK, checksReason, checkViols := validateChecksMapping(shipEv["checks"])
	if !checksOK {
		rc := checksReason
		if checksReason == "MALFORMED_CLOSURE_EVIDENCE" {
			rc = "MALFORMED_SHIPMENT_CLOSURE_EVIDENCE"
		}
		return ClosureGateVerdict{
			TargetID:         shipmentID,
			TargetType:       "shipment",
			Passed:           false,
			ReasonCode:       rc,
			Summary:          fmt.Sprintf("Shipment %s: shipment check validation failed (%s).", shipmentID, rc),
			Violations:       checkViols,
			Remediation:      []string{"Ensure every check entry in shipment `closure_evidence.checks` has `status` in (`pass`, `skip`) and a clean printable `summary`."},
			CheckedCommitSHA: commitSHA,
			MemberVerdicts:   memberVerdicts,
		}
	}

	return ClosureGateVerdict{
		TargetID:         shipmentID,
		TargetType:       "shipment",
		Passed:           true,
		ReasonCode:       "CLOSURE_EVIDENCE_VALID",
		Summary:          fmt.Sprintf("Shipment %s: closure evidence verified across %d member task(s) at commit %s.", shipmentID, len(memberVerdicts), commitSHA[:12]),
		CheckedCommitSHA: commitSHA,
		MemberVerdicts:   memberVerdicts,
	}
}

// DiscoverBacklogDirs returns the active queue/ and archive/ directories under workspace.
func DiscoverBacklogDirs(workspace string) []string {
	var dirs []string
	root, err := backlogroot.Resolve(workspace, nil)
	if err == nil && root != "" {
		for _, sub := range []string{"queue", "archive"} {
			cand := filepath.Join(root, sub)
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				dirs = append(dirs, cand)
			}
		}
	}
	return dirs
}

var frontmatterRegex = regexp.MustCompile(`(?s)\A---\r?\n(.*?)\r?\n---`)

// LoadBacklogItemCustomFields loads frontmatter custom_fields for itemID from workspace's backlog directories.
func LoadBacklogItemCustomFields(workspace, itemID string) (map[string]any, error) {
	for _, d := range DiscoverBacklogDirs(workspace) {
		cand := filepath.Join(d, itemID+".md")
		if info, err := os.Stat(cand); err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(cand)
		if err != nil {
			continue
		}
		m := frontmatterRegex.FindSubmatch(raw)
		if m == nil {
			return map[string]any{}, nil
		}
		var parsed map[string]any
		if err := yaml.Unmarshal(m[1], &parsed); err != nil || parsed == nil {
			return map[string]any{}, nil
		}
		if cf, ok := parsed["custom_fields"].(map[string]any); ok {
			return cf, nil
		}
		return map[string]any{}, nil
	}
	return nil, fmt.Errorf("backlog item %q not found in workspace %s", itemID, workspace)
}

// LoadShipmentMemberCustomFields loads shipment custom_fields and member task custom_fields.
func LoadShipmentMemberCustomFields(workspace, shipmentID string) (map[string]any, map[string]map[string]any, error) {
	shipCF, err := LoadBacklogItemCustomFields(workspace, shipmentID)
	if err != nil {
		return nil, nil, err
	}
	rawItems := shipCF["items"]
	if rawItems == nil {
		rawItems = shipCF["member_ids"]
	}
	var memberIDs []string
	if arr, ok := rawItems.([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				memberIDs = append(memberIDs, strings.TrimSpace(s))
			}
		}
	} else if arrStr, ok := rawItems.([]string); ok {
		for _, s := range arrStr {
			if strings.TrimSpace(s) != "" {
				memberIDs = append(memberIDs, strings.TrimSpace(s))
			}
		}
	}

	memberMap := make(map[string]map[string]any, len(memberIDs))
	for _, mID := range memberIDs {
		mCF, err := LoadBacklogItemCustomFields(workspace, mID)
		if err != nil {
			memberMap[mID] = map[string]any{}
		} else {
			memberMap[mID] = mCF
		}
	}
	return shipCF, memberMap, nil
}

// FormatClosureReport formats a ClosureGateVerdict as Markdown.
func FormatClosureReport(verdict ClosureGateVerdict) string {
	statusLabel := "FAIL"
	if verdict.Passed {
		statusLabel = "PASS"
	}
	lines := []string{
		fmt.Sprintf("# Closure Evidence Gate — `%s` (%s)", verdict.TargetID, verdict.TargetType),
		"",
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
		fmt.Sprintf("- **Reason Code**: `%s`", verdict.ReasonCode),
		fmt.Sprintf("- **Checked Commit SHA**: `%s`", nonEmptyOr(verdict.CheckedCommitSHA, "(none)")),
		fmt.Sprintf("- **Bootstrap Bypass Used**: `%v`", verdict.BootstrapBypassUsed),
		fmt.Sprintf("- **Summary**: %s", verdict.Summary),
	}
	if len(verdict.Violations) > 0 {
		lines = append(lines, "", "## Violations")
		for _, v := range verdict.Violations {
			lines = append(lines, fmt.Sprintf("- %s", v))
		}
	}
	if len(verdict.Remediation) > 0 {
		lines = append(lines, "", "## Remediation")
		for _, r := range verdict.Remediation {
			lines = append(lines, fmt.Sprintf("- %s", r))
		}
	}
	if len(verdict.MemberVerdicts) > 0 {
		lines = append(lines,
			"",
			"## Shipment Member Verdicts",
			"",
			"| Member ID | Status | Reason Code | Commit SHA | Summary |",
			"|-----------|--------|-------------|------------|---------|",
		)
		for _, mv := range verdict.MemberVerdicts {
			shaStr, _ := mv["checked_commit_sha"].(string)
			shaShort := "(none)"
			if len(shaStr) >= 12 {
				shaShort = shaStr[:12]
			} else if shaStr != "" {
				shaShort = shaStr
			}
			lines = append(lines, fmt.Sprintf(
				"| `%v` | `%v` | `%v` | `%s` | %v |",
				mv["target_id"], mv["status"], mv["reason_code"], shaShort, mv["summary"],
			))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatClosureReportJSON formats a ClosureGateVerdict as JSON.
func FormatClosureReportJSON(verdict ClosureGateVerdict) string {
	b, _ := json.MarshalIndent(verdict.ToMap(), "", "  ")
	return string(b) + "\n"
}

func nonEmptyOr(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}

// --- 167-F Closure-Evidence Naming Contract ---

// Naming contract constants (167-F).
const (
	CanonicalClosureFilenameTemplate         = "{shipment_id}-{feature_id}-post-merge-closure.md"
	CanonicalInBranchClosureFilenameTemplate = "{shipment_id}-{feature_id}-closure.md"
	ClosureDirPlaceholder                    = "{{DOCS_CLOSURE}}"
	CanonicalClosurePatternDoc               = "{{DOCS_CLOSURE}}/{shipment_id}-{feature_id}-post-merge-closure.md"
	CanonicalInBranchClosurePatternDoc       = "{{DOCS_CLOSURE}}/{shipment_id}-{feature_id}-closure.md"
	DefaultClosureDir                        = "docs/closure"
	ClosurePredicateRequirementDoc           = "a closure artifact is accepted only when its frontmatter carries a compaction_status (or legacy compaction) of done or degraded AND a closure_status of READY (with no open or malformed conditions if conditions is present), or of READY_WITH_CONDITIONS with a non-empty conditions list in which every entry is a mapping with a non-empty condition string (or legacy description), satisfied: true (the literal boolean), a non-empty evidence reference, and, if due_utc is present, a quoted UTC ISO-8601 timestamp ending in Z"
)

var (
	ClosureShipmentIDPattern = regexp.MustCompile(`\A([A-Za-z0-9]+)-(S)\z`)
	ClosureFeatureIDPattern  = regexp.MustCompile(`\A([A-Za-z0-9]+)-(F)\z`)
	canonicalClosureFileRe   = regexp.MustCompile(`\A(?P<shipment_id>[A-Za-z0-9]+-S)-(?P<feature_id>[A-Za-z0-9]+-F)-post-merge-closure\.md\z`)
	inBranchClosureFileRe    = regexp.MustCompile(`\A(?P<shipment_id>[A-Za-z0-9]+-S)-(?P<feature_id>[A-Za-z0-9]+-F)-closure\.md\z`)
	legacyClosureFileRe      = regexp.MustCompile(`\A(?P<date>\d{4}-\d{2}-\d{2})-(?P<shipment_id>[A-Za-z0-9]+-[Ss])-(?P<suffix>.+)-closure\.md\z`)
	legacyShipmentPosRe      = regexp.MustCompile(`\A\d{4}-\d{2}-\d{2}-([A-Za-z0-9]+-[Ss])(?:-|\z)`)
	canonicalShipmentPosRe   = regexp.MustCompile(`\A([A-Za-z0-9]+-[Ss])(?:-|\z)`)
	driveDesignatorRe        = regexp.MustCompile(`\A[A-Za-z]:`)
	// strictUTCTimestampZRe enforces P7 UTC `Z` timestamps on closure-condition due_utc values.
	strictUTCTimestampZRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z$`)
)

// IsStrictUTCTimestampZ reports whether s is a strict UTC Z timestamp and parses as RFC 3339.
func IsStrictUTCTimestampZ(s string) bool {
	if !strictUTCTimestampZRe.MatchString(s) {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, s)
	return err == nil
}

// ClosureContractError is returned when an identifier or path violates the 167-F naming contract.
type ClosureContractError struct {
	Message string
}

func (e *ClosureContractError) Error() string { return e.Message }

// ClosureDiscovery holds name-level classification of closure candidates for one shipment.
type ClosureDiscovery struct {
	ShipmentID             string
	ClosureDir             string
	CanonicalMatches       []string
	LegacyMatches          []string
	UnrecognizedCandidates []string
	Outcome                string // "absent", "unrecognized", "recognized"
}

// EvaluationOrder returns CanonicalMatches if non-empty, otherwise LegacyMatches.
func (d ClosureDiscovery) EvaluationOrder() []string {
	if len(d.CanonicalMatches) > 0 {
		return d.CanonicalMatches
	}
	return d.LegacyMatches
}

// MatchCanonicalClosureFilename recognizes either canonical closure filename.
// The historical post-merge form is checked first to keep its compatibility
// behavior unambiguous before considering the in-branch suffix.
func MatchCanonicalClosureFilename(name string) (shipmentID, featureID string, isInBranch, ok bool) {
	if m := canonicalClosureFileRe.FindStringSubmatch(name); m != nil {
		return m[1], m[2], false, true
	}
	if m := inBranchClosureFileRe.FindStringSubmatch(name); m != nil {
		return m[1], m[2], true, true
	}
	return "", "", false, false
}

// AttributeClosureCandidate reports whether filename is a closure candidate for shipmentID (C3).
func AttributeClosureCandidate(filename, shipmentID string) bool {
	if m := legacyShipmentPosRe.FindStringSubmatch(filename); m != nil {
		return strings.EqualFold(m[1], shipmentID)
	}
	if m := canonicalShipmentPosRe.FindStringSubmatch(filename); m != nil {
		return m[1] == shipmentID
	}
	return false
}

// ClassifyClosureCandidates classifies entries of closureDir attributed to shipmentID (C2/C3).
func ClassifyClosureCandidates(closureDir, shipmentID string) (ClosureDiscovery, error) {
	entries, err := os.ReadDir(closureDir)
	if err != nil {
		if os.IsNotExist(err) {
			entries = nil
		} else {
			return ClosureDiscovery{}, err
		}
	}
	var names []string
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var canonical, legacy, unrecognized []string
	for _, name := range names {
		if !AttributeClosureCandidate(name, shipmentID) {
			continue
		}
		full := filepath.Join(closureDir, name)
		if matchedShipment, _, _, matched := MatchCanonicalClosureFilename(name); matched && matchedShipment == shipmentID {
			canonical = append(canonical, full)
		} else if m := legacyClosureFileRe.FindStringSubmatch(name); m != nil && strings.EqualFold(m[2], shipmentID) {
			legacy = append(legacy, full)
		} else {
			unrecognized = append(unrecognized, full)
		}
	}
	sort.SliceStable(canonical, func(i, j int) bool {
		_, _, iInBranch, _ := MatchCanonicalClosureFilename(filepath.Base(canonical[i]))
		_, _, jInBranch, _ := MatchCanonicalClosureFilename(filepath.Base(canonical[j]))
		if iInBranch != jInBranch {
			return !iInBranch
		}
		return canonical[i] < canonical[j]
	})
	outcome := "absent"
	if len(canonical) > 0 || len(legacy) > 0 {
		outcome = "recognized"
	} else if len(unrecognized) > 0 {
		outcome = "unrecognized"
	}
	return ClosureDiscovery{
		ShipmentID:             shipmentID,
		ClosureDir:             closureDir,
		CanonicalMatches:       canonical,
		LegacyMatches:          legacy,
		UnrecognizedCandidates: unrecognized,
		Outcome:                outcome,
	}, nil
}

func idRejectionReason(val string) string {
	if strings.TrimSpace(val) == "" {
		return "value is empty or whitespace"
	}
	for i := 0; i < len(val); i++ {
		if val[i] < 0x20 || val[i] == 0x7f {
			return "value contains a null byte or control character"
		}
	}
	if strings.HasPrefix(val, "\\\\") || strings.HasPrefix(val, "//") {
		return "value is a UNC path"
	}
	if strings.HasPrefix(val, "/") || strings.HasPrefix(val, "\\") {
		return "value is an absolute path"
	}
	if driveDesignatorRe.MatchString(val) {
		return "value carries a drive designator"
	}
	if val == "." || val == ".." || strings.HasPrefix(val, "../") || strings.HasPrefix(val, "..\\") {
		return "value is a traversal segment"
	}
	if strings.ContainsAny(val, "/\\") {
		return "value contains a path separator"
	}
	return "value does not match the identifier grammar"
}

// ValidateClosureID validates value against the C1 grammar for field ("shipment_id" or "feature_id").
func ValidateClosureID(value, field string) (string, error) {
	var grammar *regexp.Regexp
	switch field {
	case "shipment_id":
		grammar = ClosureShipmentIDPattern
	case "feature_id":
		grammar = ClosureFeatureIDPattern
	default:
		return "", &ClosureContractError{
			Message: fmt.Sprintf("unknown closure identifier field %q; expected one of ['feature_id', 'shipment_id']", field),
		}
	}
	if !grammar.MatchString(value) {
		return "", &ClosureContractError{
			Message: fmt.Sprintf("invalid %s %q: %s (expected %s)", field, value, idRejectionReason(value), grammar.String()),
		}
	}
	return value, nil
}

func resolveDeepestExisting(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	head := abs
	var tail []string
	for {
		parent := filepath.Dir(head)
		name := filepath.Base(head)
		if name == "" || parent == head {
			return abs, nil
		}
		tail = append(tail, name)
		head = parent
		if resolvedHead, err := filepath.EvalSymlinks(head); err == nil {
			parts := []string{resolvedHead}
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...), nil
		}
	}
}

// AssertPathWithinWorkspace resolves path and asserts it lies within resolved workspaceRoot (C4).
func AssertPathWithinWorkspace(path, workspaceRoot string) (string, error) {
	root, err := resolveDeepestExisting(workspaceRoot)
	if err != nil {
		return "", err
	}
	anchored := path
	if !filepath.IsAbs(path) {
		anchored = filepath.Join(root, filepath.FromSlash(path))
	}
	resolved, err := resolveDeepestExisting(anchored)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(resolved)) {
		return "", &ClosureContractError{
			Message: fmt.Sprintf("path '%s' resolves to '%s', which escapes the workspace root '%s'", path, resolved, root),
		}
	}
	return resolved, nil
}

// closureDirConfig mirrors the docs layout keys read from .gsd/config.yaml. Values
// stay untyped so a non-string value is rejected rather than coerced.
type closureDirConfig struct {
	Docs struct {
		Root           any `yaml:"root"`
		Subdirectories struct {
			Closure any `yaml:"closure"`
		} `yaml:"subdirectories"`
	} `yaml:"docs"`
}

// ResolveClosureDir returns the absolute closure directory for workspace: the
// configured {docs.root}/{docs.subdirectories.closure} from .gsd/config.yaml
// (DOCS_CLOSURE), defaulting to docs/closure when the file or the keys are absent.
// An unreadable or invalid configuration, or a value that is not a clean relative
// slash path that stays inside the workspace, fails closed with an error.
func ResolveClosureDir(workspace string) (string, error) {
	docsRoot, closure := "docs", "closure"
	cfgPath := filepath.Join(workspace, ".gsd", "config.yaml")
	if info, err := os.Lstat(cfgPath); err == nil {
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf(".gsd/config.yaml is not a regular file")
		}
		raw, err := os.ReadFile(cfgPath)
		if err != nil {
			return "", fmt.Errorf("read .gsd/config.yaml: %w", err)
		}
		var cfg closureDirConfig
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return "", fmt.Errorf("parse .gsd/config.yaml: %w", err)
		}
		for _, f := range []struct {
			name string
			val  any
			dst  *string
		}{
			{"docs.root", cfg.Docs.Root, &docsRoot},
			{"docs.subdirectories.closure", cfg.Docs.Subdirectories.Closure, &closure},
		} {
			if f.val == nil {
				continue
			}
			s, ok := f.val.(string)
			if !ok || s == "" || strings.ContainsAny(s, "\\\x00:") || pathpkg.Clean(s) != s || strings.HasPrefix(s, "/") {
				return "", fmt.Errorf(".gsd/config.yaml %s must be a clean relative slash path", f.name)
			}
			for _, comp := range strings.Split(s, "/") {
				if comp == "" || comp == ".." {
					return "", fmt.Errorf(".gsd/config.yaml %s has an empty or traversal component", f.name)
				}
			}
			*f.dst = s
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("stat .gsd/config.yaml: %w", err)
	}
	// Pass only the docs-relative path: AssertPathWithinWorkspace anchors a relative
	// path under the resolved workspace root, so a workspace-prefixed path would be
	// doubled for a relative workspace such as `--workspace project`.
	resolved, err := AssertPathWithinWorkspace(docsRoot+"/"+closure, workspace)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

// BuildClosurePath builds the canonical closure-evidence path for (shipmentID, featureID) (C4).
func BuildClosurePath(closureDir, shipmentID, featureID, workspaceRoot string) (string, error) {
	vShip, err := ValidateClosureID(shipmentID, "shipment_id")
	if err != nil {
		return "", err
	}
	vFeat, err := ValidateClosureID(featureID, "feature_id")
	if err != nil {
		return "", err
	}
	resolvedDir, err := AssertPathWithinWorkspace(closureDir, workspaceRoot)
	if err != nil {
		return "", err
	}
	filename := fmt.Sprintf("%s-%s-post-merge-closure.md", vShip, vFeat)
	output, err := AssertPathWithinWorkspace(filepath.Join(resolvedDir, filename), workspaceRoot)
	if err != nil {
		return "", err
	}
	if filepath.Dir(output) != resolvedDir {
		return "", &ClosureContractError{
			Message: fmt.Sprintf("closure path '%s' does not lie directly in the resolved closure directory '%s'", output, resolvedDir),
		}
	}
	return output, nil
}

// BuildInBranchClosurePath builds the canonical in-branch closure-evidence path.
func BuildInBranchClosurePath(closureDir, shipmentID, featureID, workspaceRoot string) (string, error) {
	vShip, err := ValidateClosureID(shipmentID, "shipment_id")
	if err != nil {
		return "", err
	}
	vFeat, err := ValidateClosureID(featureID, "feature_id")
	if err != nil {
		return "", err
	}
	resolvedDir, err := AssertPathWithinWorkspace(closureDir, workspaceRoot)
	if err != nil {
		return "", err
	}
	output, err := AssertPathWithinWorkspace(filepath.Join(resolvedDir,
		fmt.Sprintf("%s-%s-closure.md", vShip, vFeat)), workspaceRoot)
	if err != nil {
		return "", err
	}
	if filepath.Dir(output) != resolvedDir {
		return "", &ClosureContractError{
			Message: fmt.Sprintf("closure path '%s' does not lie directly in the resolved closure directory '%s'", output, resolvedDir),
		}
	}
	return output, nil
}

// ClosureBundleValidationResult is the mode-aware result of validating a closure bundle.
type ClosureBundleValidationResult struct {
	Passed                bool
	Valid                 bool
	ShipmentID            string
	FeatureID             string
	IsInBranch            bool
	LastCodeAffectingHead string
	Violations            []string
}

func parseLeadingYAMLFrontmatter(raw []byte) (map[string]any, error) {
	m := frontmatterRegex.FindSubmatch(raw)
	if m == nil {
		return nil, errors.New("missing YAML frontmatter")
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(m[1], &parsed); err != nil {
		return nil, fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return parsed, nil
}

var closureCommitSHARe = regexp.MustCompile(`\A[0-9a-f]{40}\z`)

// ValidateClosureBundleBytes validates a closure Markdown record, close evidence,
// and optional archived shipment without consulting the working tree.
func ValidateClosureBundleBytes(closureFilename string, closureRaw, evidenceRaw, archivedShipmentRaw []byte, expectedShipmentID string) ClosureBundleValidationResult {
	shipmentID, featureID, isInBranch, ok := MatchCanonicalClosureFilename(filepath.Base(closureFilename))
	result := ClosureBundleValidationResult{
		ShipmentID: shipmentID, FeatureID: featureID, IsInBranch: isInBranch,
	}
	fail := func(format string, args ...any) {
		result.Violations = append(result.Violations, fmt.Sprintf(format, args...))
	}
	if !ok {
		fail("closure filename %q is not canonical", closureFilename)
		return result
	}
	if expectedShipmentID != "" && shipmentID != expectedShipmentID {
		fail("closure shipment_id %q does not match expected shipment %q", shipmentID, expectedShipmentID)
	}
	fm, err := parseLeadingYAMLFrontmatter(closureRaw)
	if err != nil {
		fail("closure artifact: %v", err)
		return result
	}
	for field, expected := range map[string]string{"shipment_id": shipmentID, "feature_id": featureID} {
		if got, present := fm[field]; present {
			if value, valid := got.(string); !valid || value != expected {
				fail("%s must equal %q", field, expected)
			}
		}
	}
	if !ClosureArtifactComplete(fm) {
		fail("closure artifact is not complete")
	}
	if conditions := ValidateClosureConditions(fm, false); !conditions.Passed {
		fail("closure conditions are invalid: %s", strings.Join(conditions.Violations, "; "))
	}

	_, declaresEvidence := fm["close_evidence"]
	if declaresEvidence || isInBranch {
		if len(evidenceRaw) == 0 {
			fail("close_evidence JSON is missing")
		} else {
			var evidence map[string]any
			if err := json.Unmarshal(evidenceRaw, &evidence); err != nil {
				fail("close_evidence JSON is invalid: %v", err)
			} else {
				for field, expected := range map[string]string{"shipment_id": shipmentID, "feature_id": featureID, "phase": "post_close"} {
					if got, valid := evidence[field].(string); !valid || got != expected {
						fail("close_evidence %s must equal %q", field, expected)
					}
				}
				postClose, valid := evidence["post_close"].(map[string]any)
				if !valid || postClose["postcondition_verdict"] != "pass" {
					fail("close_evidence post_close.postcondition_verdict must equal \"pass\"")
				}
				closePath, _ := fm["close_path"].(string)
				if isInBranch && strings.TrimSpace(closePath) == "" {
					fail("in-branch closure close_path is required")
				}
				if closePath != "" {
					if got, _ := evidence["selected_close_path"].(string); got != closePath {
						fail("close_evidence selected_close_path %q does not match closure close_path %q", got, closePath)
					}
				}
				if isInBranch {
					for source, values := range map[string]map[string]any{"closure": fm, "close_evidence": evidence} {
						if mode, present := values["closure_mode"]; !present || mode != "in_branch" {
							fail("%s closure_mode must be \"in_branch\"", source)
						}
					}
					closureSHA, closureOK := fm["last_code_affecting_head"].(string)
					evidenceSHA, evidenceOK := evidence["last_code_affecting_head"].(string)
					if !closureOK || !closureCommitSHARe.MatchString(closureSHA) {
						fail("closure last_code_affecting_head must be 40 lowercase hex characters")
					}
					if !evidenceOK || !closureCommitSHARe.MatchString(evidenceSHA) {
						fail("close_evidence last_code_affecting_head must be 40 lowercase hex characters")
					}
					if closureOK && evidenceOK && closureSHA != evidenceSHA {
						fail("closure and close_evidence last_code_affecting_head differ")
					}
					result.LastCodeAffectingHead = closureSHA
					if value, present := fm["merge_commit_sha"]; !present || value != nil {
						fail("in-branch closure merge_commit_sha must be null")
					}
					if value, present := evidence["merge_commit_sha"]; !present || value != nil {
						fail("in-branch close_evidence merge_commit_sha must be null")
					}
				} else {
					closureSHA, closureOK := fm["merge_commit_sha"].(string)
					evidenceSHA, evidenceOK := evidence["merge_commit_sha"].(string)
					if !closureOK || !closureCommitSHARe.MatchString(closureSHA) {
						fail("legacy closure merge_commit_sha must be 40 lowercase hex characters")
					}
					if !evidenceOK || !closureCommitSHARe.MatchString(evidenceSHA) {
						fail("legacy close_evidence merge_commit_sha must be 40 lowercase hex characters")
					}
					if closureOK && evidenceOK && closureSHA != evidenceSHA {
						fail("legacy closure and close_evidence merge_commit_sha differ")
					}
				}
			}
		}
	}
	if isInBranch && len(archivedShipmentRaw) > 0 {
		archivedFM, err := parseLeadingYAMLFrontmatter(archivedShipmentRaw)
		if err != nil {
			fail("archived shipment: %v", err)
		} else {
			status, _ := archivedFM["status"].(string)
			archivedStatus, _ := archivedFM["archived_status"].(string)
			if status != "shipped" && !(status == "archived" && archivedStatus == "shipped") {
				fail("archived shipment is not shipped")
			}
		}
	}
	result.Passed = len(result.Violations) == 0
	result.Valid = result.Passed
	return result
}

// ValidateClosureArtifactOnDisk validates a closure bundle read through regular,
// workspace-contained files. Accepted argument order is workspace root,
// closure path, evidence path, archived shipment path, expected shipment ID.
func ValidateClosureArtifactOnDisk(paths ...string) ClosureBundleValidationResult {
	result := ClosureBundleValidationResult{}
	if len(paths) != 5 {
		result.Violations = []string{"expected workspace root, closure path, evidence path, archived shipment path, and shipment ID"}
		return result
	}
	workspace, closurePath, evidencePath, archivedPath, shipmentID := paths[0], paths[1], paths[2], paths[3], paths[4]
	read := func(path string, optional bool) ([]byte, error) {
		if path == "" && optional {
			return nil, nil
		}
		resolved, err := AssertPathWithinWorkspace(path, workspace)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(resolved)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", path)
		}
		return os.ReadFile(resolved)
	}
	closureRaw, err := read(closurePath, false)
	if err != nil {
		result.Violations = []string{fmt.Sprintf("read closure: %v", err)}
		return result
	}
	evidenceRaw, err := read(evidencePath, true)
	if err != nil {
		result.Violations = []string{fmt.Sprintf("read close evidence: %v", err)}
		return result
	}
	archivedRaw, err := read(archivedPath, true)
	if err != nil {
		result.Violations = []string{fmt.Sprintf("read archived shipment: %v", err)}
		return result
	}
	return ValidateClosureBundleBytes(filepath.Base(closurePath), closureRaw, evidenceRaw, archivedRaw, shipmentID)
}

// ClosureArtifactComplete implements topology._closure_artifact_complete (C5 acceptance predicate).
func ClosureArtifactComplete(frontmatter map[string]any) bool {
	if frontmatter == nil {
		return false
	}
	comp, ok := frontmatter["compaction_status"].(string)
	if !ok || comp == "" {
		comp, _ = frontmatter["compaction"].(string)
	}
	if comp != "done" && comp != "degraded" {
		return false
	}
	closureStatus, _ := frontmatter["closure_status"].(string)
	if closureStatus == "READY" {
		// A READY closure carries no open obligation: any condition entry that is
		// not strictly satisfied: true (an open or malformed entry) makes it incomplete.
		if raw, present := frontmatter["conditions"]; present && raw != nil {
			conds, isList := raw.([]any)
			if !isList {
				return false
			}
			for _, rawC := range conds {
				cm, isMap := rawC.(map[string]any)
				if !isMap {
					return false
				}
				if sat, isBool := cm["satisfied"].(bool); !isBool || !sat {
					return false
				}
			}
		}
		return true
	}
	if closureStatus == "READY_WITH_CONDITIONS" {
		conds, ok := frontmatter["conditions"].([]any)
		if !ok || len(conds) == 0 {
			return false
		}
		for _, rawC := range conds {
			cm, ok := rawC.(map[string]any)
			if !ok {
				return false
			}
			if closureConditionText(cm, true) == "" {
				return false
			}
			sat, isBool := cm["satisfied"].(bool)
			if !isBool || !sat {
				return false
			}
			ev, _ := cm["evidence"].(string)
			if strings.TrimSpace(ev) == "" {
				return false
			}
			if _, present, valid := closureDueUTC(cm["due_utc"]); present && !valid {
				return false
			}
		}
		return true
	}
	return false
}
