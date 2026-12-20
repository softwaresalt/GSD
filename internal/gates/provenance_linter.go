package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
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
	if len(bytes.TrimSpace(rawSummary)) == 0 {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SUMMARY_INVALID", FieldPath: summaryField,
			Message: "summary payload is empty",
		})
		return report, provenanceReportError(report)
	}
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
	containedRoot, err := safefs.ResolveContainedPath(resolvedRoot, ".")
	if err != nil || !samePathFile(resolvedRoot, containedRoot) {
		return report, fmt.Errorf("provenance: workspace root failed containment: %w", err)
	}
	resolvedRoot = containedRoot

	receiptModels, err := validateProvenanceReceipts(ctx, resolvedRoot, summary, receipts, &report)
	if err != nil {
		return report, err
	}
	if len(summary.Events) > 0 && len(summary.PhaseEvents) > 0 {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_SUMMARY_INVALID", FieldPath: "events",
			Message: "events and phase_events aliases cannot both be populated",
		})
		return report, provenanceReportError(report)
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
		if len(receiptModels[strings.ToLower(strings.TrimSpace(model))]) > 0 {
			report.ModelsVerified++
		} else {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_UNBACKED_MODEL_CLAIM", FieldPath: "claimed_distinct_models",
				Message: fmt.Sprintf("model %q has no verified receipt", model),
			})
		}
	}
	for index, claim := range summary.ModelClaims {
		model := strings.ToLower(strings.TrimSpace(firstProvenanceString(claim.ModelFamily, claim.Model)))
		rel, relErr := normalizeProvenanceReceiptPath(claim.ReceiptPath)
		if model == "" || relErr != nil || !receiptModels[model][rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code:      "PROVENANCE_UNBACKED_MODEL_CLAIM",
				FieldPath: fmt.Sprintf("model_claims[%d].receipt_path", index),
				Message:   fmt.Sprintf("model %q is not linked to a verified receipt", model),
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
	for _, candidate := range []struct {
		name string
		raw  []byte
	}{
		{name: "raw_bytes", raw: summary.RawBytes},
		{name: "canonical_body", raw: summary.CanonicalBody},
		{name: "body", raw: summary.Body},
		{name: "payload", raw: summary.Payload},
	} {
		if len(candidate.raw) == 0 {
			continue
		}
		for _, other := range [][]byte{summary.RawBytes, summary.CanonicalBody, summary.Body, summary.Payload} {
			if len(other) > 0 && !bytes.Equal(candidate.raw, other) {
				return nil, candidate.name, errors.New("summary byte aliases disagree")
			}
		}
		return append([]byte(nil), candidate.raw...), candidate.name, nil
	}
	raw, err := json.Marshal(summary)
	return raw, "canonical_json", err
}

func validateProvenanceReceipts(ctx context.Context, root string, summary MilestoneSummary, receipts []CompactReceipt, report *ProvenanceReport) (map[string]map[string]bool, error) {
	models := map[string]map[string]bool{}
	linked := map[string]bool{}
	for _, rawRel := range summary.Receipts {
		rel, err := normalizeProvenanceReceiptPath(rawRel)
		if err != nil {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_MISSING", ArtifactPath: rawRel, Message: "linked receipt path is invalid",
			})
			continue
		}
		if linked[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_DUPLICATE", ArtifactPath: rel, Message: "summary links the receipt more than once",
			})
			continue
		}
		linked[rel] = true
	}
	if len(linked) == 0 || len(receipts) == 0 {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_RECEIPT_MISSING", FieldPath: "receipts",
			Message: "at least one linked, verified receipt is required",
		})
	}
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
		normalizedRel, err := normalizeProvenanceReceiptPath(rel)
		if err != nil {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_MISSING", ArtifactPath: rel, Message: "receipt path is invalid",
			})
			continue
		}
		rel = normalizedRel
		if seen[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_DUPLICATE", ArtifactPath: rel, Message: "receipt is cited more than once",
			})
			continue
		}
		seen[rel] = true
		if !linked[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt is not linked by the milestone summary",
			})
		}
		raw, _, err := safefs.ReadContainedReviewFile(root, rel, 8<<20)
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
		if len(bytes.TrimSpace(raw)) == 0 {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_INVALID", ArtifactPath: rel, Message: "receipt bytes are empty",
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
		digestBytes, digestErr := hex.DecodeString(expectedDigest)
		if digestErr != nil || len(digestBytes) != sha256.Size || expectedDigest != actualDigest {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_HASH_MISMATCH", ArtifactPath: rel,
				Message: "receipt SHA-256 does not match on-disk bytes",
			})
			continue
		}
		metadata, metadataErr := parseProvenanceReceiptMetadata(raw)
		if metadataErr != nil {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_METADATA_MISSING", ArtifactPath: rel,
				Message: metadataErr.Error(),
			})
			continue
		}
		outerModels := provenanceStringSet(append(receipt.ReviewerModels, receipt.Models...))
		receiptModels := provenanceStringSet(metadata.Models)
		if strings.TrimSpace(receipt.Scope) != "" && !strings.EqualFold(strings.TrimSpace(receipt.Scope), metadata.Scope) ||
			strings.TrimSpace(receipt.SubjectID) != "" && !strings.EqualFold(strings.TrimSpace(receipt.SubjectID), metadata.SubjectID) ||
			len(outerModels) > 0 && !equalProvenanceStringSets(outerModels, receiptModels) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_METADATA_MISMATCH", ArtifactPath: rel,
				Message: "compact receipt metadata differs from verified receipt bytes",
			})
			continue
		}
		if summary.Scope != "" && metadata.Scope != summary.Scope {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt scope differs from summary scope",
			})
			continue
		}
		if summary.SubjectID != "" && metadata.SubjectID != summary.SubjectID {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_SCOPE_MISMATCH", ArtifactPath: rel, Message: "receipt subject differs from summary subject",
			})
			continue
		}
		supplied, ambiguous := firstProvenanceBytes(receipt.RawBytes, receipt.Content)
		if ambiguous || len(supplied) > 0 && !bytesEqualProvenance(supplied, raw) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_HASH_MISMATCH", ArtifactPath: rel,
				Message: "embedded receipt bytes differ from on-disk bytes",
			})
			continue
		}
		for key := range receiptModels {
			if models[key] == nil {
				models[key] = map[string]bool{}
			}
			models[key][rel] = true
		}
		report.ReceiptsVerified++
	}
	for rel := range linked {
		if !seen[rel] {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_RECEIPT_MISSING", ArtifactPath: rel, Message: "linked receipt has no compact citation",
			})
		}
	}
	if len(report.Violations) > 0 {
		return models, provenanceReportError(*report)
	}
	return models, nil
}

type provenanceReceiptMetadata struct {
	Scope     string
	SubjectID string
	Models    []string
}

type provenanceReceiptDocument struct {
	Scope          string   `yaml:"scope"`
	SubjectID      string   `yaml:"subject_id"`
	Subject        string   `yaml:"subject"`
	ReviewerModels []string `yaml:"reviewer_models"`
	Reviewers      []string `yaml:"reviewers"`
	Models         []string `yaml:"models"`
	ReviewerModel  string   `yaml:"reviewer_model"`
	ModelFamily    string   `yaml:"model_family"`
	Model          string   `yaml:"model"`
}

func parseProvenanceReceiptMetadata(raw []byte) (provenanceReceiptMetadata, error) {
	metadata := provenanceReceiptMetadata{}
	documentBytes := raw
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\uFEFF"), "\r\n", "\n")
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			documentBytes = []byte(text[4 : 4+end])
		}
	}
	var document provenanceReceiptDocument
	if err := yaml.Unmarshal(documentBytes, &document); err == nil {
		metadata.Scope = strings.TrimSpace(document.Scope)
		metadata.SubjectID = strings.TrimSpace(firstProvenanceString(document.SubjectID, document.Subject))
		metadata.Models = append(metadata.Models, document.ReviewerModels...)
		metadata.Models = append(metadata.Models, document.Reviewers...)
		metadata.Models = append(metadata.Models, document.Models...)
		metadata.Models = append(metadata.Models, document.ReviewerModel, document.ModelFamily, document.Model)
	}

	structuredComplete := strings.TrimSpace(metadata.Scope) != "" &&
		strings.TrimSpace(metadata.SubjectID) != "" &&
		len(provenanceStringSet(metadata.Models)) > 0
	if !structuredComplete {
		for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
			line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*"))
			key, value, found := strings.Cut(line, "=")
			if !found {
				key, value, found = strings.Cut(line, ":")
			}
			if !found {
				continue
			}
			key = strings.ToLower(strings.Trim(strings.TrimSpace(key), "`\"'"))
			value = strings.TrimSpace(strings.Trim(value, "`\"' "))
			switch key {
			case "scope":
				if metadata.Scope != "" && !strings.EqualFold(metadata.Scope, value) {
					return provenanceReceiptMetadata{}, errors.New("receipt scope fields disagree")
				}
				metadata.Scope = value
			case "subject_id", "subject":
				if metadata.SubjectID != "" && !strings.EqualFold(metadata.SubjectID, value) {
					return provenanceReceiptMetadata{}, errors.New("receipt subject fields disagree")
				}
				metadata.SubjectID = value
			case "reviewer_models", "reviewers", "models":
				metadata.Models = append(metadata.Models, parseProvenanceReceiptList(value)...)
			case "reviewer_model", "model_family", "model":
				metadata.Models = append(metadata.Models, value)
			}
		}
	}
	metadata.Scope = strings.TrimSpace(metadata.Scope)
	metadata.SubjectID = strings.TrimSpace(metadata.SubjectID)
	models := provenanceStringSet(metadata.Models)
	metadata.Models = metadata.Models[:0]
	for model := range models {
		metadata.Models = append(metadata.Models, model)
	}
	sort.Strings(metadata.Models)
	switch {
	case metadata.Scope == "":
		return provenanceReceiptMetadata{}, errors.New("receipt bytes do not declare scope")
	case metadata.SubjectID == "":
		return provenanceReceiptMetadata{}, errors.New("receipt bytes do not declare subject_id")
	case len(metadata.Models) == 0:
		return provenanceReceiptMetadata{}, errors.New("receipt bytes do not declare a reviewer model")
	}
	return metadata, nil
}

func parseProvenanceReceiptList(raw string) []string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	return strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
}

func provenanceStringSet(values []string) map[string]bool {
	set := map[string]bool{}
	for _, value := range values {
		value = strings.ToLower(strings.Trim(strings.TrimSpace(value), "\"'` "))
		if value != "" {
			set[value] = true
		}
	}
	return set
}

func equalProvenanceStringSets(left, right map[string]bool) bool {
	if len(left) != len(right) {
		return false
	}
	for value := range left {
		if !right[value] {
			return false
		}
	}
	return true
}

func validateProvenanceEvents(ctx context.Context, root string, events []CitedPhaseEvent, report *ProvenanceReport) error {
	if len(events) == 0 {
		report.Violations = append(report.Violations, ProvenanceViolation{
			Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: "events",
			Message: "at least one verified event is required",
		})
		return provenanceReportError(*report)
	}
	var previousSeq int
	var previousTime time.Time
	for index, event := range events {
		sequence := event.EventSeq
		if event.EventSeq != 0 && event.Sequence != 0 && event.EventSeq != event.Sequence {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d]", index),
				Message: "event sequence aliases disagree",
			})
			continue
		}
		if sequence == 0 {
			sequence = event.Sequence
		}
		stamp := firstProvenanceString(event.TimestampUTC, event.Timestamp)
		if event.TimestampUTC != "" && event.Timestamp != "" && event.TimestampUTC != event.Timestamp {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].timestamp_utc", index),
				Message: "event timestamp aliases disagree",
			})
			continue
		}
		oid := strings.TrimSpace(firstProvenanceString(event.CommitOID, event.CommitSHA))
		if event.CommitOID != "" && event.CommitSHA != "" && !strings.EqualFold(event.CommitOID, event.CommitSHA) {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_COMMIT_NOT_FOUND", FieldPath: fmt.Sprintf("events[%d].commit_oid", index),
				Message: "event commit aliases disagree",
			})
			continue
		}
		if sequence != index+1 || sequence <= previousSeq {
			report.Violations = append(report.Violations, ProvenanceViolation{
				Code: "PROVENANCE_EVENT_SEQUENCE_INVALID", FieldPath: fmt.Sprintf("events[%d].event_seq", index),
				Message: "event sequence must be a contiguous positive 1..N series",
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

func normalizeProvenanceReceiptPath(value string) (string, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" || path.IsAbs(value) || strings.ContainsRune(value, 0) {
		return "", errors.New("receipt path is not workspace-relative")
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || clean != value {
		return "", errors.New("receipt path is not a clean workspace-relative path")
	}
	return clean, nil
}

func firstProvenanceBytes(values ...[]byte) ([]byte, bool) {
	var selected []byte
	ambiguous := false
	for _, value := range values {
		if len(value) == 0 {
			continue
		}
		if len(selected) == 0 {
			selected = append([]byte(nil), value...)
			continue
		}
		if !bytes.Equal(selected, value) {
			ambiguous = true
		}
	}
	return selected, ambiguous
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
