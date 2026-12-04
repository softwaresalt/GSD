// Package checkpoint implements the guarded checkpoint operations: the single
// total decision procedure for checkpoint payloads, the hardened
// `gsd checkpoint create` adapter, the historical corpus scanner, and the typed
// producer inventory verifier.
package checkpoint

// Origin partitions the decision procedure. It is deliberately NOT reachable
// from any CLI option or MCP parameter: the create path binds OriginHarness and
// only the internal scanner binds OriginHistorical.
type Origin string

// Origins.
const (
	OriginHarness    Origin = "harness"
	OriginHistorical Origin = "historical"
)

// RecordType identifies the checkpoint record family before schema validation.
type RecordType string

// Record types.
const (
	RecordTypeCheckpoint         RecordType = "checkpoint"
	RecordTypeDispositionSidecar RecordType = "disposition_sidecar"
	RecordTypeAmendment          RecordType = "amendment"
	RecordTypeRepairAttestation  RecordType = "repair_attestation"
	RecordTypeUnknownJSON        RecordType = "unknown_json"
)

// CompatibilityState describes how a record participates in startup and
// historical recovery.
type CompatibilityState string

// Compatibility states.
const (
	CompatLiveActive         CompatibilityState = "LIVE_ACTIVE"
	CompatLiveTerminal       CompatibilityState = "LIVE_TERMINAL"
	CompatArchivedValid      CompatibilityState = "ARCHIVED_VALID"
	CompatArchivedAmended    CompatibilityState = "ARCHIVED_AMENDED"
	CompatArchivedUnresolved CompatibilityState = "ARCHIVED_UNRESOLVED"
	CompatUnknownSchema      CompatibilityState = "UNKNOWN_SCHEMA"
)

// SchemaID identifies the selected checkpoint catalog schema.
type SchemaID string

// Schema IDs.
const (
	SchemaGSDCheckpointV1         SchemaID = "gsd-checkpoint-v1"
	SchemaGSDCheckpointV0         SchemaID = "gsd-checkpoint-v0"
	SchemaAutoHarnessLegacy       SchemaID = "autoharness-checkpoint-legacy"
	SchemaCheckpointDispositionV1 SchemaID = "checkpoint-disposition-v1"
	SchemaCheckpointAmendmentV1   SchemaID = "checkpoint-amendment-v1"
	SchemaCheckpointRepairV1      SchemaID = "checkpoint-repair-attestation-v1"
	SchemaUnknown                 SchemaID = "unknown"
)

// Class is the bucket a record resolves to. Classification is total: every
// record resolves to exactly one Class.
type Class string

// Classes.
const (
	// ClassValid is a record whose schema and resume_hint are acceptable.
	ClassValid Class = "VALID"
	// ClassLegacyNoSchemaVersion is the reported, non-blocking legacy bucket: a
	// TERMINAL record that predates the contract (no schema_version and/or no
	// usable resume_hint). It is excluded from the recovery candidate set.
	ClassLegacyNoSchemaVersion Class = "LEGACY_NO_SCHEMA_VERSION"
	// ClassQuarantined is the blocking bucket.
	ClassQuarantined Class = "QUARANTINED"
)

// Token is the structured outcome token.
type Token string

// The five tokens. The two harness tokens are reachable only from OriginHarness
// and the two historical tokens only from OriginHistorical; malformed is
// reachable from both.
const (
	TokenResumeHintMissing        Token = "CHECKPOINT_RESUME_HINT_MISSING"
	TokenResumeHintEmpty          Token = "CHECKPOINT_RESUME_HINT_EMPTY"
	TokenLegacyHintlessResolved   Token = "CHECKPOINT_LEGACY_HINTLESS_RESOLVED"
	TokenActiveHintless           Token = "CHECKPOINT_ACTIVE_HINTLESS"
	TokenRecordMalformed          Token = "CHECKPOINT_RECORD_MALFORMED"
	TokenAmendmentIntegrityFailed Token = "CHECKPOINT_AMENDMENT_INTEGRITY_FAILED"
	TokenNone                     Token = ""
)

// Outcome is DATA, never an exception: the scan reports it while the adapter
// halts on it.
type Outcome struct {
	Class              Class              `json:"class"`
	Token              Token              `json:"token,omitempty"`
	Blocking           bool               `json:"blocking"`
	Reason             string             `json:"reason,omitempty"`
	SchemaID           SchemaID           `json:"schema_id,omitempty"`
	CompatibilityState CompatibilityState `json:"compatibility_state,omitempty"`
	NormalizedStatus   string             `json:"normalized_status,omitempty"`
}

// ScanOptions controls optional tightening of checkpoint archive policy.
type ScanOptions struct {
	StrictArchive bool `json:"strict_archive,omitempty"`
}

// SidecarResult summarizes a validated disposition sidecar.
type SidecarResult struct {
	File                 string                   `json:"file"`
	TargetPath           string                   `json:"target_path,omitempty"`
	Disposition          string                   `json:"disposition,omitempty"`
	OriginalSHA256       string                   `json:"original_sha256,omitempty"`
	SHA256               string                   `json:"sha256,omitempty"`
	EffectiveDisposition string                   `json:"effective_disposition,omitempty"`
	EffectiveAmendment   *SidecarAmendmentSummary `json:"effective_amendment,omitempty"`
	Blocking             bool                     `json:"blocking"`
	Reason               string                   `json:"reason,omitempty"`
	SchemaID             SchemaID                 `json:"schema_id,omitempty"`
}

// SidecarAmendmentSummary reports the provenance of a projected sidecar amendment.
type SidecarAmendmentSummary struct {
	Path          string   `json:"path"`
	SHA256        string   `json:"sha256"`
	Actor         string   `json:"actor"`
	AppliedAtUTC  string   `json:"applied_at_utc"`
	Assumptions   []string `json:"assumptions,omitempty"`
	OverlayStatus string   `json:"overlay_status"`
}

// AmendmentResult summarizes an amendment applied to an archived checkpoint.
type AmendmentResult struct {
	File            string   `json:"file"`
	TargetPath      string   `json:"target_path,omitempty"`
	AmendmentSHA256 string   `json:"amendment_sha256,omitempty"`
	Blocking        bool     `json:"blocking"`
	Reason          string   `json:"reason,omitempty"`
	SchemaID        SchemaID `json:"schema_id,omitempty"`
}

// RepairResult summarizes a repair attestation chain.
type RepairResult struct {
	File                string   `json:"file"`
	TargetPath          string   `json:"target_path,omitempty"`
	AttestationSHA256   string   `json:"attestation_sha256,omitempty"`
	RepairHops          int      `json:"repair_hops,omitempty"`
	TrustAnchorVerified bool     `json:"trust_anchor_verified"`
	Blocking            bool     `json:"blocking"`
	Reason              string   `json:"reason,omitempty"`
	SchemaID            SchemaID `json:"schema_id,omitempty"`
}

// Status partition.
var (
	nonTerminalStatuses = map[string]bool{"active": true, "queued": true}
	terminalStatuses    = map[string]bool{"shipped": true, "abandoned": true, "resolved": true}
)

// IsTerminalStatus reports whether s is a terminal status.
func IsTerminalStatus(s string) bool { return terminalStatuses[s] }

// IsNonTerminalStatus reports whether s is a non-terminal status.
func IsNonTerminalStatus(s string) bool { return nonTerminalStatuses[s] }
