package checkpoint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	pathpkg "path"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/schemas"
)

const repairAttestationSchemaRel = "checkpoint-repair-attestation/1.0.0.schema.json"

var errContinuityIntegrity = errors.New("checkpoint repair continuity integrity failure")

// ContinuityIntegrityError identifies a typed R15 continuity failure.
type ContinuityIntegrityError struct {
	Reason string
}

func (e *ContinuityIntegrityError) Error() string {
	return errContinuityIntegrity.Error() + ": " + e.Reason
}

func (e *ContinuityIntegrityError) Unwrap() error { return errContinuityIntegrity }

// RepairTrustAnchor describes an optional signature attached to one repair hop.
type RepairTrustAnchor struct {
	Scheme    string `json:"scheme,omitempty"`
	KeyID     string `json:"key_id,omitempty"`
	Signature string `json:"signature,omitempty"`
}

// RepairHop attests one producer-controlled raw-byte checkpoint repair.
type RepairHop struct {
	HopIndex         int                `json:"hop_index"`
	Producer         string             `json:"producer"`
	ProducerVersion  string             `json:"producer_version"`
	PreRepairSHA256  string             `json:"pre_repair_sha256"`
	PostRepairSHA256 string             `json:"post_repair_sha256"`
	RepairKind       string             `json:"repair_kind"`
	RepairReason     string             `json:"repair_reason"`
	RepairedAtUTC    string             `json:"repaired_at_utc"`
	Notes            string             `json:"notes,omitempty"`
	TrustAnchor      *RepairTrustAnchor `json:"trust_anchor,omitempty"`
}

// RepairAttestationRecord is the pure-Go projection of one .repair.json record.
type RepairAttestationRecord struct {
	SchemaID          string      `json:"schema_id"`
	SchemaVersion     string      `json:"schema_version"`
	TargetPath        string      `json:"target_path"`
	TargetRecordType  string      `json:"target_record_type"`
	Hops              []RepairHop `json:"hops"`
	AttestationPath   string      `json:"-"`
	AttestationSHA256 string      `json:"-"`
}

// ContinuityResult reports the verified repair chain and its audit properties.
type ContinuityResult struct {
	RepairHops          int    `json:"repair_hops"`
	TrustAnchorVerified bool   `json:"trust_anchor_verified"`
	AttestationPath     string `json:"attestation_path,omitempty"`
	AttestationSHA256   string `json:"attestation_sha256,omitempty"`
}

// DecodeRepairAttestationRecord strictly validates pinned-or-embedded catalog
// data and binds the on-disk attestation path to one archived checkpoint target.
func DecodeRepairAttestationRecord(workspace, attestationPath string, data []byte) (*RepairAttestationRecord, error) {
	if _, duplicate := firstDuplicateKey(data); duplicate {
		return nil, continuityError("repair attestation contains a duplicate key")
	}
	// The embedded catalog is the immutable contract. Validate the raw record
	// before decoding so a permissive workspace pin cannot discard unknown
	// trust_anchor or record properties during struct unmarshalling.
	if err := validateEmbeddedCatalogRecord(repairAttestationSchemaRel, data); err != nil {
		return nil, continuityError(err.Error())
	}
	if err := validateCatalogRecord(workspace, repairAttestationSchemaRel, data); err != nil {
		return nil, continuityError(err.Error())
	}
	var record RepairAttestationRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return nil, continuityError("repair attestation cannot be decoded")
	}
	record.AttestationPath = filepathToSlash(attestationPath)
	record.AttestationSHA256 = sha256Hex(data)
	if err := validateRepairRecordShape(&record); err != nil {
		return nil, err
	}
	derived, err := repairAttestationTarget(record.AttestationPath)
	if err != nil {
		return nil, err
	}
	if derived != record.TargetPath {
		return nil, continuityError("repair attestation path and target_path are not 1:1 bound")
	}
	return &record, nil
}

// ResolveHashContinuity verifies that attested backlogit repairs connect an
// expected archived digest to the digest of the bytes currently on disk.
func ResolveHashContinuity(expectedSHA, actualSHA string, attestations []*RepairAttestationRecord) (ContinuityResult, error) {
	if !validSHA256(expectedSHA) || !validSHA256(actualSHA) {
		return ContinuityResult{}, continuityError("expected and actual hashes must be canonical SHA-256 values")
	}
	if len(attestations) == 0 {
		if expectedSHA != actualSHA {
			return ContinuityResult{}, continuityError("byte digest changed without a repair attestation")
		}
		return ContinuityResult{}, nil
	}
	if len(attestations) != 1 {
		return ContinuityResult{}, continuityError("conflicting repair attestations exist for one target")
	}
	record := attestations[0]
	if record == nil {
		return ContinuityResult{}, continuityError("repair attestation is nil")
	}
	if err := validateRepairRecordShape(record); err != nil {
		return ContinuityResult{}, err
	}
	if derived, err := repairAttestationTarget(record.AttestationPath); err != nil {
		return ContinuityResult{}, err
	} else if derived != record.TargetPath {
		return ContinuityResult{}, continuityError("repair attestation path and target_path are not 1:1 bound")
	}
	if len(record.Hops) == 0 {
		return ContinuityResult{}, continuityError("repair attestation contains no hops")
	}

	visited := map[string]bool{}
	expectedSeen := false
	repairHops := len(record.Hops)
	var previousPost string
	for index, hop := range record.Hops {
		if hop.HopIndex != index {
			return ContinuityResult{}, continuityError("repair hop_index is not sequential")
		}
		if hop.Producer != "backlogit" {
			return ContinuityResult{}, continuityError("repair producer is not backlogit")
		}
		if strings.TrimSpace(hop.ProducerVersion) == "" || strings.TrimSpace(hop.RepairReason) == "" {
			return ContinuityResult{}, continuityError("repair producer metadata is incomplete")
		}
		if _, err := time.Parse(time.RFC3339, hop.RepairedAtUTC); err != nil || !strings.HasSuffix(hop.RepairedAtUTC, "Z") {
			return ContinuityResult{}, continuityError("repair timestamp is not canonical UTC")
		}
		if !validSHA256(hop.PreRepairSHA256) || !validSHA256(hop.PostRepairSHA256) {
			return ContinuityResult{}, continuityError("repair hop contains a non-canonical SHA-256 value")
		}
		if hop.PreRepairSHA256 == hop.PostRepairSHA256 {
			return ContinuityResult{}, continuityError("repair hop does not change the digest")
		}
		if index > 0 && previousPost != hop.PreRepairSHA256 {
			return ContinuityResult{}, continuityError("repair hop chain is not contiguous")
		}
		visited[hop.PreRepairSHA256] = true
		if visited[hop.PostRepairSHA256] {
			return ContinuityResult{}, continuityError("repair hop chain contains a cycle")
		}
		visited[hop.PostRepairSHA256] = true
		if expectedSHA == hop.PreRepairSHA256 {
			expectedSeen = true
			repairHops = len(record.Hops) - index
		}
		if hop.TrustAnchor != nil {
			anchor := hop.TrustAnchor
			validateOptional := func(value, label string) error {
				if value != "" && strings.TrimSpace(value) == "" {
					return continuityError(fmt.Sprintf("repair trust_anchor %s is malformed", label))
				}
				return nil
			}
			if err := validateOptional(anchor.Scheme, "scheme"); err != nil {
				return ContinuityResult{}, err
			}
			if err := validateOptional(anchor.KeyID, "key_id"); err != nil {
				return ContinuityResult{}, err
			}
			if err := validateOptional(anchor.Signature, "signature"); err != nil {
				return ContinuityResult{}, err
			}
		}
		previousPost = hop.PostRepairSHA256
	}
	if previousPost != actualSHA {
		return ContinuityResult{}, continuityError("terminal repair digest does not match the current target bytes")
	}
	if expectedSHA != actualSHA && !expectedSeen {
		return ContinuityResult{}, continuityError("expected digest is not present in the attested repair chain")
	}
	if expectedSHA == actualSHA {
		repairHops = 0
	}
	return ContinuityResult{
		RepairHops:          repairHops,
		TrustAnchorVerified: false,
		AttestationPath:     record.AttestationPath,
		AttestationSHA256:   record.AttestationSHA256,
	}, nil
}

func validateRepairRecordShape(record *RepairAttestationRecord) error {
	if record == nil {
		return continuityError("repair attestation is nil")
	}
	if len(record.Hops) == 0 {
		return continuityError("repair attestation contains no hops")
	}
	data, err := json.Marshal(record)
	if err != nil {
		return continuityError("repair attestation cannot be encoded")
	}
	// A nil workspace deliberately selects the embedded catalog, preserving the
	// pure resolver while still enforcing the same schema as pinned consumers.
	if err := validateEmbeddedCatalogRecord(repairAttestationSchemaRel, data); err != nil {
		return continuityError(err.Error())
	}
	if record.TargetRecordType != string(RecordTypeCheckpoint) && record.TargetRecordType != string(RecordTypeDispositionSidecar) {
		return continuityError("repair target_record_type is invalid")
	}
	if record.AttestationPath == "" {
		return continuityError("repair attestation path is missing")
	}
	if record.AttestationSHA256 != "" && !validSHA256(record.AttestationSHA256) {
		return continuityError("repair attestation SHA-256 is invalid")
	}
	return nil
}

func validateEmbeddedCatalogRecord(relSchemaPath string, data []byte) error {
	rel := strings.TrimPrefix(filepathToSlash(relSchemaPath), "checkpoints/")
	schemaData, err := loadEmbeddedCatalogSchema(rel)
	if err != nil {
		return err
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaData, &schema); err != nil {
		return err
	}
	var instance any
	if err := json.Unmarshal(data, &instance); err != nil {
		return err
	}
	return firstSchemaValidationError(schema, instance, relSchemaPath)
}

func loadEmbeddedCatalogSchema(rel string) ([]byte, error) {
	// Kept as a tiny indirection so the schema origin remains visible in this
	// pure resolver without consulting workspace state.
	return fs.ReadFile(schemas.CheckpointSchemasFS, pathpkg.Join("checkpoints", rel))
}

func firstSchemaValidationError(schema map[string]any, instance any, rel string) error {
	validation := jsonschema.Validate(schema, instance)
	if len(validation) == 0 {
		return nil
	}
	return fmt.Errorf("record does not satisfy %s", rel)
}

func repairAttestationTarget(attestationPath string) (string, error) {
	slash := filepathToSlash(attestationPath)
	if slash == "" || slash != pathpkg.Clean(slash) || strings.HasPrefix(slash, "/") || strings.Contains(attestationPath, `\`) {
		return "", continuityError("repair attestation path is not canonical")
	}
	var rel string
	for _, prefix := range []string{
		"archive/checkpoint-repairs/",
		".backlog/archive/checkpoint-repairs/",
		".backlogit/archive/checkpoint-repairs/",
	} {
		if strings.HasPrefix(slash, prefix) {
			rel = strings.TrimPrefix(slash, prefix)
			break
		}
	}
	if rel == "" {
		return "", continuityError("repair attestation path is outside archive/checkpoint-repairs")
	}
	if !strings.HasSuffix(rel, ".repair.json") {
		return "", continuityError("repair attestation suffix is invalid")
	}
	rel = strings.TrimSuffix(rel, ".repair.json")
	target, errTarget := canonicalRepairTarget(pathpkg.Join("archive", "checkpoints", rel))
	if errTarget != nil {
		return "", errTarget
	}
	return target, nil
}

func canonicalRepairTarget(target string) (string, error) {
	_, rel, err := canonicalAmendmentTarget(target)
	if err != nil {
		return "", continuityError("repair target_path is invalid")
	}
	return rel, nil
}

func continuityError(reason string) error {
	return &ContinuityIntegrityError{Reason: reason}
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func filepathToSlash(value string) string {
	return strings.ReplaceAll(value, "\\", "/")
}
