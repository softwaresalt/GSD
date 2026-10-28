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
	TokenResumeHintMissing      Token = "CHECKPOINT_RESUME_HINT_MISSING"
	TokenResumeHintEmpty        Token = "CHECKPOINT_RESUME_HINT_EMPTY"
	TokenLegacyHintlessResolved Token = "CHECKPOINT_LEGACY_HINTLESS_RESOLVED"
	TokenActiveHintless         Token = "CHECKPOINT_ACTIVE_HINTLESS"
	TokenRecordMalformed        Token = "CHECKPOINT_RECORD_MALFORMED"
	TokenNone                   Token = ""
)

// Outcome is DATA, never an exception: the scan reports it while the adapter
// halts on it.
type Outcome struct {
	Class    Class  `json:"class"`
	Token    Token  `json:"token,omitempty"`
	Blocking bool   `json:"blocking"`
	Reason   string `json:"reason,omitempty"`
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
