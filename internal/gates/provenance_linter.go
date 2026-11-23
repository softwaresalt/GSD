package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/ops"
)

// ProvenanceReportSchemaVersion identifies the milestone-provenance report.
const ProvenanceReportSchemaVersion = "1.0.0"

// MaxCanonicalSummaryBytes bounds canonical milestone summary payloads.
const MaxCanonicalSummaryBytes = 20 * 1024

// CompactReceipt is the compact receipt citation used by a milestone summary.
type CompactReceipt struct {
	Path           string   `json:"path"`
	RelPath        string   `json:"rel_path,omitempty"`
	ReceiptPath    string   `json:"receipt_path,omitempty"`
	SHA256Hex      string   `json:"sha256_hex,omitempty"`
	SHA256         string   `json:"sha256,omitempty"`
	DigestSHA256   string   `json:"digest_sha256,omitempty"`
	Scope          string   `json:"scope,omitempty"`
	SubjectID      string   `json:"subject_id,omitempty"`
	RawBytes       []byte   `json:"raw_bytes,omitempty"`
	Content        []byte   `json:"content,omitempty"`
	ReviewerModels []string `json:"reviewer_models,omitempty"`
	Models         []string `json:"models,omitempty"`
}

// CitedPhaseEvent is one sequence-ordered commit citation in a milestone.
type CitedPhaseEvent struct {
	EventSeq     int    `json:"event_seq"`
	Sequence     int    `json:"sequence,omitempty"`
	TimestampUTC string `json:"timestamp_utc"`
	Timestamp    string `json:"timestamp,omitempty"`
	CommitOID    string `json:"commit_oid"`
	CommitSHA    string `json:"commit_sha,omitempty"`
	Phase        string `json:"phase,omitempty"`
	ArtifactRef  string `json:"artifact_ref,omitempty"`
}

// ModelClaim maps one claimed model to its supporting receipt.
type ModelClaim struct {
	ModelFamily string `json:"model_family"`
	Model       string `json:"model,omitempty"`
	ReceiptPath string `json:"receipt_path,omitempty"`
}

// MilestoneSummary is the bounded, evidence-bearing milestone record.
type MilestoneSummary struct {
	RawBytes              []byte            `json:"raw_bytes,omitempty"`
	Body                  []byte            `json:"body,omitempty"`
	CanonicalBody         []byte            `json:"canonical_body,omitempty"`
	Payload               []byte            `json:"payload,omitempty"`
	Events                []CitedPhaseEvent `json:"events,omitempty"`
	PhaseEvents           []CitedPhaseEvent `json:"phase_events,omitempty"`
	ClaimedDistinctModels []string          `json:"claimed_distinct_models,omitempty"`
	ModelClaims           []ModelClaim      `json:"model_claims,omitempty"`
	Scope                 string            `json:"scope,omitempty"`
	SubjectID             string            `json:"subject_id,omitempty"`
	Receipts              []string          `json:"receipts,omitempty"`
}

// ProvenanceViolation is a redacted, field-addressable provenance refusal.
type ProvenanceViolation struct {
	Code         string `json:"code"`
	ArtifactPath string `json:"artifact_path,omitempty"`
	FieldPath    string `json:"field_path,omitempty"`
	Message      string `json:"message,omitempty"`
}

// ProvenanceReport is the deterministic result of milestone validation.
type ProvenanceReport struct {
	Valid            bool                  `json:"valid"`
	Violations       []ProvenanceViolation `json:"violations,omitempty"`
	EventsVerified   int                   `json:"events_verified"`
	ReceiptsVerified int                   `json:"receipts_verified"`
	ModelsVerified   int                   `json:"models_verified"`
	SchemaVersion    string                `json:"schema_version"`
	Bytes            int                   `json:"bytes,omitempty"`
}

var (
	provenanceCommitOIDRE = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)
	provenanceSecrets     = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bgh[pousr]_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`(?i)\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`),
		regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`(?i)\bBearer[ \t]+[A-Za-z0-9._-]{20,}\b`),
	}
)

// ValidateMilestoneProvenance verifies bounded summary, confined Git commit
// citations, receipt bytes, chronology, and model claims.
func ValidateMilestoneProvenance(ctx context.Context, workspaceRoot string, summary MilestoneSummary, receipts []CompactReceipt) (ProvenanceReport, error) {
	report := ProvenanceReport{SchemaVersion: ProvenanceReportSchemaVersion}
	if ctx == nil {
		return report, errors.New("provenance: nil context")
	}
	rawSummary, summaryField, err := provenanceSummaryBytes(summary)
	if err != nil {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SUMMARY_INVALID", FieldPath: summaryField, Message: err.Error(),
		})
		return report, provenanceReportError(report)
	}
	report.Bytes = len(rawSummary)
	if len(rawSummary) > MaxCanonicalSummaryBytes {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SUMMARY_OVERSIZED", FieldPath: summaryField,
			Message: fmt.Sprintf("summary payload is %d bytes; maximum is %d", len(rawSummary), MaxCanonicalSummaryBytes),
		})
		return report, provenanceReportError(report)
	}
	if !utf8.Valid(rawSummary) {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SUMMARY_INVALID", FieldPath: summaryField, Message: "summary payload is not UTF-8",
		})
		return report, provenanceReportError(report)
	}
	if provenanceContainsSecret(rawSummary) {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SECRET_DETECTED", ArtifactPath: "milestone-summary", FieldPath: summaryField,
			Message: "secret material was detected; matched bytes are redacted",
		})
		return report, provenanceReportError(report)
	}

	resolvedRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return report, fmt.Errorf("provenance: resolve workspace: %w", err)
	}
	resolvedRoot, err = filepath.EvalSymlinks(resolvedRoot)
	if err != nil {
		return report, fmt.Errorf("provenance: canonicalize workspace: %w", err)
	}
	info, err := os.Stat(resolvedRoot)
	if err != nil || !info.IsDir() {
		return report, errors.New("provenance: workspace root is not a directory")
	}
	containedRoot, err := ops.ResolveContainedPath(resolvedRoot, ".")
	if err != nil || !samePathFile(resolvedRoot, containedRoot) {
		return report, fmt.Errorf("provenance: workspace root failed containment: %w", err)
	}
	resolvedRoot = containedRoot

	receiptModels, err := validateProvenanceReceipts(ctx, resolvedRoot, summary, receipts, &report)
	if err != nil {
		return report, err
	}
	events := summary.Events
	if len(events) == 0 {
		events = summary.PhaseEvents
	}
	if err := validateProvenanceEvents(ctx, resolvedRoot, events, &report); err != nil {
		return report, err
	}
	claims := provenanceModelClaims(summary)
	for _, model := range claims {
		if receiptModels[strings.ToLower(strings.TrimSpace(model))] {
			report.ModelsVerified++
		} else {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_UNBACKED_MODEL_CLAIM", FieldPath: "claimed_distinct_models",
				Message: fmt.Sprintf("model %q has no verified receipt", model),
			})
		}
	}
	if len(report.Violations) > 0 {
		return report, provenanceReportError(report)
	}
	report.Valid = true
	return report, nil
}

func provenanceSummaryBytes(summary MilestoneSummary) ([]byte, string, error) {
	switch {
	case len(summary.RawBytes) > 0:
		return append([]byte(nil), summary.RawBytes...), "raw_bytes", nil
	case len(summary.CanonicalBody) > 0:
		return append([]byte(nil), summary.CanonicalBody...), "canonical_body", nil
	case len(summary.Body) > 0:
		return append([]byte(nil), summary.Body...), "body", nil
	case len(summary.Payload) > 0:
		return append([]byte(nil), summary.Payload...), "payload", nil
	default:
		raw, err := json.Marshal(summary)
		return raw, "canonical_json", err
	}
}

func validateProvenanceReceipts(ctx context.Context, root string, summary MilestoneSummary, receipts []CompactReceipt, report *ProvenanceReport) (map[string]bool, error) {
	models := map[string]bool{}
	linked := provenanceStringSet(summary.Receipts)
	seen := map[string]bool{}
	for index, receipt := range receipts {
		if err := ctx.Err(); err != nil {
			return models, fmt.Errorf("provenance: context: %w", err)
		}
		rel := firstProvenanceString(receipt.Path, receipt.RelPath, receipt.ReceiptPath)
		if rel == "" {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_MISSING", FieldPath: fmt.Sprintf("receipts[%d].path", index),
				Message: "receipt path is missing",
			})
			continue
		}
		rel = strings.ReplaceAll(rel, `\`, "/")
		if seen[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_DUPLICATE", ArtifactPath: rel, Message: "receipt is cited more than once",
			})
			continue
		}
		seen[rel] = true
		if len(linked) > 0 && !linked[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt is not linked by the milestone summary",
			})
		}
		raw, _, err := ops.ReadContainedReviewFile(root, rel, 8<<20)
		if err != nil {
			code := "PROVENANCE_RECEIPT_UNREADABLE"
			if errors.Is(err, fs.ErrNotExist) {
				code = "PROVENANCE_RECEIPT_MISSING"
			}
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: code, ArtifactPath: rel, Message: "receipt could not be read inside the workspace",
			})
			continue
		}
		if !utf8.Valid(raw) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_INVALID", ArtifactPath: rel, Message: "receipt is not valid UTF-8",
			})
			continue
		}
		if provenanceContainsSecret(raw) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SECRET_DETECTED", ArtifactPath: rel, FieldPath: "content",
				Message: "secret material was detected; matched bytes are redacted",
			})
			continue
		}
		expectedDigest := strings.ToLower(firstProvenanceString(receipt.SHA256Hex, receipt.DigestSHA256, receipt.SHA256))
		actual := sha256.Sum256(raw)
		actualDigest := hex.EncodeToString(actual[:])
		if expectedDigest == "" || expectedDigest != actualDigest {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_HASH_MISMATCH", ArtifactPath: rel,
				Message: "receipt SHA-256 does not match on-disk bytes",
			})
			continue
		}
		if summary.Scope != "" && receipt.Scope != "" && summary.Scope != receipt.Scope {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt scope differs from summary scope",
			})
			continue
		}
		if summary.SubjectID != "" && receipt.SubjectID != "" && summary.SubjectID != receipt.SubjectID {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt subject differs from summary subject",
			})
			continue
		}
		if supplied := append(append([]byte(nil), receipt.RawBytes...), receipt.Content...); len(supplied) > 0 && !bytesEqualProvenance(supplied, raw) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_HASH_MISMATCH", ArtifactPath: rel,
				Message: "embedded receipt bytes differ from on-disk bytes",
			})
			continue
		}
		for _, model := range append(receipt.ReviewerModels, receipt.Models...) {
			models[strings.ToLower(strings.TrimSpace(model))] = true
		}
		report.ReceiptsVerified++
	}
	if len(linked) > 0 {
		for rel := range linked {
			if !seen[rel] {
				report.Violations = append(report.Violations, ProvenanceViolation{
					Code: "PROVENANCE_RECEIPT_MISSING", ArtifactPath: rel, Message: "linked receipt has no compact citation",
				})
			}
		}
	}
	if len(report.Violations) > 0 {
		return models, provenanceReportError(*report)
	}
	return models, nil
}

func validateProvenanceEvents(ctx context.Context, root string, events []CitedPhaseEvent, report *ProvenanceReport) error {
	var previousSeq int
	var previousTime time.Time
	for index, event := range events {
		sequence := event.EventSeq
		if sequence == 0 {
			sequence = event.Sequence
		}
		stamp := firstProvenanceString(event.TimestampUTC, event.Timestamp)
		oid := strings.TrimSpace(firstProvenanceString(event.CommitOID, event.CommitSHA))
		if sequence < previousSeq {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].event_seq", index),
				Message: "event sequence decreased",
			})
			continue
		}
		if !strings.HasSuffix(stamp, "Z") {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].timestamp_utc", index),
				Message: "event timestamp is not strict UTC Z",
			})
			continue
		}
		eventTime, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil || eventTime.UTC().Format(time.RFC3339Nano) != stamp {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].timestamp_utc", index),
				Message: "event timestamp is not canonical UTC RFC3339",
			})
			continue
		}
		if !previousTime.IsZero() && eventTime.Before(previousTime) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].timestamp_utc", index),
				Message: "event timestamp decreased",
			})
			continue
		}
		if strings.HasPrefix(oid, "-") || !provenanceCommitOIDRE.MatchString(oid) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "commit OID is not a complete hexadecimal object ID",
			})
			continue
		}
		gitEnv := provenanceGitEnv(root)
		if err := runProvenanceGit(ctx, root, gitEnv, "cat-file", "-e", oid+"^{commit}"); err != nil {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "cited commit does not exist",
			})
			continue
		}
		output, err := runProvenanceGitOutput(ctx, root, gitEnv, "show", "-s", "--format=%H|%cI", oid+"^{commit}")
		if err != nil {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "cited commit timestamp could not be read",
			})
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(output), "|", 2)
		if len(parts) != 2 {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "cited commit metadata is malformed",
			})
			continue
		}
		commitTime, parseErr := time.Parse(time.RFC3339, parts[1])
		if parseErr != nil || !strings.EqualFold(parts[0], oid) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "cited commit metadata is malformed",
			})
			continue
		}
		if eventTime.UTC().Truncate(time.Second) != commitTime.UTC().Truncate(time.Second) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code:      "PROVENANCE_COMMIT_TIMESTAMP_MISMATCH",
				FieldPath: fmt.Sprintf("events[%d].timestamp_utc", index),
				Message:   "event timestamp does not match cited commit committer time",
			})
			continue
		}
		previousSeq = sequence
		previousTime = eventTime
		report.EventsVerified++
	}
	top, err := runProvenanceGitOutput(ctx, root, provenanceGitEnv(root), "rev-parse", "--show-toplevel")
	if err != nil {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_COMMIT_NOT_FOUND", ArtifactPath: root, Message: "workspace is not a confined Git repository",
		})
		return provenanceReportError(*report)
	}
	if !samePathFile(root, strings.TrimSpace(top)) {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: root, Message: "Git top-level is outside or differs from workspace root",
		})
	}
	if len(report.Violations) > 0 {
		return provenanceReportError(*report)
	}
	return nil
}

func provenanceGitEnv(resolvedWS string) []string {
	out := make([]string, 0, len(os.Environ())+5)
	for _, entry := range SanitizedGitEnv() {
		name := entry
		if index := strings.IndexByte(entry, '='); index >= 0 {
			name = entry[:index]
		}
		upper := strings.ToUpper(name)
		if upper == "GIT_REPLACE_REF_BASE" || upper == "GIT_NO_REPLACE_OBJECTS" ||
			strings.HasPrefix(upper, "GIT_CONFIG_") ||
			upper == "TEMP" || upper == "TMP" || upper == "TMPDIR" {
			continue
		}
		out = append(out, entry)
	}
	return append(out,
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(resolvedWS),
		"TEMP="+resolvedWS,
		"TMP="+resolvedWS,
		"TMPDIR="+resolvedWS,
	)
}

func runProvenanceGit(ctx context.Context, root string, env []string, args ...string) error {
	_, err := runProvenanceGitOutput(ctx, root, env, args...)
	return err
}

func runProvenanceGitOutput(ctx context.Context, root string, env []string, args ...string) (string, error) {
	argv := append([]string{"--no-replace-objects", "--no-optional-locks"}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Dir = root
	cmd.Env = env
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(raw)))
	}
	return string(raw), nil
}

func samePathFile(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

func provenanceContainsSecret(raw []byte) bool {
	text := string(raw)
	for _, pattern := range provenanceSecrets {
		if pattern.MatchString(text) {
			return true
		}
	}
	return false
}

func provenanceModelClaims(summary MilestoneSummary) []string {
	seen := map[string]bool{}
	models := []string{}
	for _, model := range summary.ClaimedDistinctModels {
		model = strings.TrimSpace(model)
		key := strings.ToLower(model)
		if model != "" && !seen[key] {
			seen[key] = true
			models = append(models, model)
		}
	}
	for _, claim := range summary.ModelClaims {
		model := strings.TrimSpace(firstProvenanceString(claim.ModelFamily, claim.Model))
		key := strings.ToLower(model)
		if model != "" && !seen[key] {
			seen[key] = true
			models = append(models, model)
		}
	}
	sort.Strings(models)
	return models
}

func firstProvenanceString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func provenanceStringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out[value] = true
		}
	}
	return out
}

func provenanceReportError(report ProvenanceReport) error {
	codes := make([]string, 0, len(report.Violations))
	for _, violation := range report.Violations {
		codes = append(codes, violation.Code)
	}
	return errors.New(strings.Join(codes, "; "))
}

func bytesEqualProvenance(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
