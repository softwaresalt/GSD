package checkpoint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/schemas"
)

// supportedSchemaVersion is the only schema_version this implementation understands.
const supportedSchemaVersion = 1

var (
	agentValues         = map[string]bool{"ship": true, "stage": true}
	harnessStatuses     = map[string]bool{"active": true, "resolved": true}
	harnessTopLevelKeys = map[string]bool{
		"schema_version": true, "agent": true, "session_id": true, "phase": true, "status": true,
		"created_at": true, "updated_at": true, "context": true, "progress": true, "resume_hint": true,
	}
	progressKeys = map[string]bool{"tasks_completed": true, "tasks_remaining": true, "files_modified": true, "decisions": true}

	historicalOptionalKeys = map[string]bool{
		"agent": true, "session_id": true, "phase": true, "created_at": true, "updated_at": true,
		"context": true, "progress": true, "resume_hint": true,
	}
	historicalCheckpointKeys = map[string]bool{
		"schema_version": true, "agent": true, "session_id": true, "phase": true, "status": true,
		"created_at": true, "updated_at": true, "context": true, "progress": true, "resume_hint": true,
		"target_path": true, "checkpoint_file": true, "disposition": true, "reason": true,
		"actor": true, "operator": true, "timestamp": true, "disposed_at_utc": true,
		"original_sha256": true, "sha256": true, "shipment_id": true, "notes": true,
	}
)

// ClassifyRecordType identifies the record family from its workspace-relative path.
func ClassifyRecordType(relPath string) RecordType {
	name := strings.ToLower(filepath.ToSlash(filepath.Clean(relPath)))
	switch {
	case strings.HasSuffix(name, ".disposition.json"):
		return RecordTypeDispositionSidecar
	case strings.HasSuffix(name, ".amendment.json"):
		return RecordTypeAmendment
	case strings.HasSuffix(name, ".repair.json"):
		return RecordTypeRepairAttestation
	case strings.HasSuffix(name, ".json"):
		return RecordTypeCheckpoint
	default:
		return RecordTypeUnknownJSON
	}
}

// ValidateDispositionSidecar validates a historical checkpoint disposition sidecar.
func ValidateDispositionSidecar(data []byte) Outcome {
	res := ops.ParseBoundedJSON(data, "", ops.BoundedLimits{})
	if res.Quarantine != nil {
		return historicalMalformed("disposition sidecar is unparseable")
	}
	if _, dup := firstDuplicateKey(data); dup {
		return historicalMalformed("disposition sidecar contains a duplicate key")
	}
	obj, ok := res.Value.(map[string]any)
	if !ok {
		return historicalMalformed("disposition sidecar root is not an object")
	}
	normalized := make(map[string]any, len(obj))
	for key, value := range obj {
		normalized[key] = value
	}
	if disposition, ok := normalized["disposition"].(string); ok {
		normalized["disposition"] = foldASCIIEnum(disposition)
	}
	schemaRaw, err := fs.ReadFile(schemas.CheckpointSchemasFS, "checkpoints/checkpoint-disposition/1.0.0.schema.json")
	if err != nil {
		return historicalMalformed("disposition sidecar schema is unavailable")
	}
	var schemaDoc any
	if err := json.Unmarshal(schemaRaw, &schemaDoc); err != nil {
		return historicalMalformed("disposition sidecar schema is invalid")
	}
	schema, ok := schemaDoc.(map[string]any)
	if !ok || len(jsonschema.Validate(schema, normalized)) != 0 {
		return historicalMalformed("disposition sidecar does not satisfy its catalog schema")
	}
	return Outcome{
		Class:              ClassValid,
		SchemaID:           SchemaCheckpointDispositionV1,
		CompatibilityState: CompatArchivedValid,
		NormalizedStatus:   normalized["disposition"].(string),
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func malformed(format string, a ...any) Outcome {
	return Outcome{Class: ClassQuarantined, Token: TokenRecordMalformed, Blocking: true, Reason: fmt.Sprintf(format, a...)}
}

func historicalMalformed(reason string) Outcome {
	return Outcome{Class: ClassQuarantined, Token: TokenRecordMalformed, Blocking: true, Reason: reason}
}

// ClassifyBytes parses raw bytes, treating an unparseable or duplicate-key
// document as CHECKPOINT_RECORD_MALFORMED, then applies the single decision
// procedure. It never panics.
func ClassifyBytes(data []byte, origin Origin) Outcome {
	res := ops.ParseBoundedJSON(data, "", ops.BoundedLimits{})
	if q := res.Quarantine; q != nil {
		if origin == OriginHistorical {
			return historicalMalformed("historical record is unparseable")
		}
		return malformed("unparseable document (%s): %s", q.Reason, q.Detail)
	}
	if key, dup := firstDuplicateKey(data); dup {
		if origin == OriginHistorical {
			return historicalMalformed("historical record contains a duplicate key")
		}
		return malformed("duplicate key %q", key)
	}
	return ValidateCheckpointPayload(res.Value, origin)
}

// ValidateCheckpointPayload is THE single decision procedure over a decoded
// payload. It is TOTAL: every input returns an Outcome (never a panic, never an
// unclassified result), and the outcome is data, not an exception.
func ValidateCheckpointPayload(payload any, origin Origin) (out Outcome) {
	defer func() {
		if r := recover(); r != nil {
			if origin == OriginHistorical {
				out = historicalMalformed("historical record classification failed")
				return
			}
			out = malformed("internal classification failure: %v", r)
		}
	}()
	switch origin {
	case OriginHarness:
		return validateHarness(payload)
	case OriginHistorical:
		return validateHistorical(payload)
	default:
		return malformed("unknown origin %q", string(origin))
	}
}

// schemaVersion reports (version, present, ok). ok is false when the field is
// present but not an integer number.
func schemaVersion(obj map[string]any) (int, bool, bool) {
	v, present := obj["schema_version"]
	if !present {
		return 0, false, true
	}
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil || i < math.MinInt32 || i > math.MaxInt32 {
			return 0, true, false
		}
		return int(i), true, true
	case float64:
		if n != math.Trunc(n) || math.Abs(n) > math.MaxInt32 {
			return 0, true, false
		}
		return int(n), true, true
	case int:
		return n, true, true
	case int64:
		return int(n), true, true
	}
	return 0, true, false
}

func optString(obj map[string]any, key string) (string, bool, bool) {
	v, present := obj[key]
	if !present {
		return "", false, true
	}
	s, ok := v.(string)
	return s, true, ok
}

func optObject(obj map[string]any, key string) (map[string]any, bool) {
	v, present := obj[key]
	if !present {
		return nil, true
	}
	m, ok := v.(map[string]any)
	return m, ok
}

// hintState reports whether resume_hint is present, usable, and well-typed.
func hintState(obj map[string]any) (present, usable, typed bool) {
	h, present, typed := optString(obj, "resume_hint")
	return present, typed && strings.TrimSpace(h) != "", typed
}

func foldASCIIEnum(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func normalizedHistoricalPayload(payload map[string]any) map[string]any {
	normalized := make(map[string]any, len(payload))
	for key, value := range payload {
		normalized[key] = value
	}
	for _, key := range []string{"status", "agent"} {
		if value, ok := normalized[key].(string); ok {
			normalized[key] = foldASCIIEnum(value)
		}
	}
	return normalized
}

func validateHistorical(payload any) Outcome {
	root, ok := payload.(map[string]any)
	if !ok {
		return historicalMalformed("historical record root is not a JSON object")
	}
	// A JSON null in an optional field is absent, not a wrong type (policy).
	obj := make(map[string]any, len(root))
	for k, v := range root {
		if v == nil && historicalOptionalKeys[k] {
			continue
		}
		obj[k] = v
	}
	obj = normalizedHistoricalPayload(obj)
	ver, verPresent, verOK := schemaVersion(obj)
	if !verOK {
		return historicalMalformed("historical record schema_version has the wrong type")
	}
	if verPresent && ver != supportedSchemaVersion && ver != 0 {
		return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, stringValue(obj, "status"), "historical record schema_version is unknown")
	}
	status, present, typed := optString(obj, "status")
	switch {
	case !present:
		if !verPresent {
			return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, "", "schema-less historical record is missing status")
		}
		return historicalMalformed("historical record is missing status")
	case !typed:
		if !verPresent {
			return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, "", "schema-less historical record status has the wrong type")
		}
		return historicalMalformed("historical record status has the wrong type")
	case !terminalStatuses[status] && !nonTerminalStatuses[status]:
		if !verPresent {
			return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, status, "schema-less historical record status is not recognized")
		}
		return historicalMalformed("historical record status is not recognized")
	}
	terminal := terminalStatuses[status]

	if verPresent && ver == 0 && !terminal {
		return historicalOutcomeMalformed(SchemaGSDCheckpointV0, CompatLiveActive, status, "historical v0 record is non-terminal")
	}
	for _, k := range []string{"agent", "session_id", "phase", "created_at", "updated_at"} {
		if _, _, ok := optString(obj, k); !ok {
			return historicalMalformed("historical record has a wrong-typed metadata field")
		}
	}
	for _, k := range []string{"context", "progress"} {
		if _, ok := optObject(obj, k); !ok {
			return historicalMalformed("historical record has a wrong-typed object field")
		}
	}
	_, usable, hintTyped := hintState(obj)
	if !hintTyped {
		return historicalMalformed("historical record resume_hint has the wrong type")
	}
	switch {
	case verPresent && ver == 0:
		out := Outcome{
			Class:              ClassLegacyNoSchemaVersion,
			SchemaID:           SchemaGSDCheckpointV0,
			CompatibilityState: CompatLiveTerminal,
			NormalizedStatus:   status,
		}
		if !usable {
			out.Token = TokenLegacyHintlessResolved
			out.Reason = "historical terminal v0 record carries no usable resume_hint"
		} else {
			out.Reason = "historical terminal v0 record predates the active checkpoint contract"
		}
		return out
	case !verPresent:
		for key := range obj {
			if !historicalCheckpointKeys[key] {
				return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, status, "schema-less historical record contains an unknown field")
			}
		}
		if !terminal {
			return historicalOutcomeMalformed(SchemaUnknown, CompatUnknownSchema, status, "schema-less historical record is not terminal")
		}
		out := Outcome{
			Class:              ClassLegacyNoSchemaVersion,
			SchemaID:           SchemaAutoHarnessLegacy,
			CompatibilityState: CompatLiveTerminal,
			NormalizedStatus:   status,
		}
		if !usable {
			out.Token = TokenLegacyHintlessResolved
			out.Reason = "historical terminal legacy record carries no usable resume_hint"
		} else {
			out.Reason = "historical terminal record predates schema_version"
		}
		return out
	}
	state := CompatLiveActive
	if terminal {
		state = CompatLiveTerminal
	}
	switch {
	case usable:
		return Outcome{Class: ClassValid, SchemaID: SchemaGSDCheckpointV1, CompatibilityState: state, NormalizedStatus: status}
	case terminal:
		return Outcome{
			Class: ClassLegacyNoSchemaVersion, Token: TokenLegacyHintlessResolved,
			Reason:   "historical terminal record carries no usable resume_hint",
			SchemaID: SchemaGSDCheckpointV1, CompatibilityState: state, NormalizedStatus: status,
		}
	default:
		return Outcome{
			Class: ClassQuarantined, Token: TokenActiveHintless, Blocking: true,
			Reason:   "historical non-terminal record has no usable resume_hint",
			SchemaID: SchemaGSDCheckpointV1, CompatibilityState: state, NormalizedStatus: status,
		}
	}
}

func stringValue(obj map[string]any, key string) string {
	value, _ := obj[key].(string)
	return value
}

func historicalOutcomeMalformed(schemaID SchemaID, compatibility CompatibilityState, status, reason string) Outcome {
	out := historicalMalformed(reason)
	out.SchemaID = schemaID
	out.CompatibilityState = compatibility
	out.NormalizedStatus = status
	return out
}

func validateHarness(payload any) Outcome {
	obj, ok := payload.(map[string]any)
	if !ok {
		return malformed("payload is not a JSON object")
	}
	for _, k := range sortedKeys(obj) {
		if !harnessTopLevelKeys[k] {
			return malformed("unknown top-level key %q (closed V1 namespace; nest domain data under context)", k)
		}
	}
	ver, present, verOK := schemaVersion(obj)
	if !present || !verOK || ver != supportedSchemaVersion {
		return malformed("schema_version must be %d", supportedSchemaVersion)
	}
	agent, _, agentOK := optString(obj, "agent")
	if !agentOK || !agentValues[agent] {
		return malformed("agent must be ship or stage")
	}
	for _, k := range []string{"session_id", "phase"} {
		s, _, ok := optString(obj, k)
		if !ok || strings.TrimSpace(s) == "" {
			return malformed("%s must be a non-empty string", k)
		}
	}
	for _, k := range []string{"created_at", "updated_at"} {
		if _, _, ok := optString(obj, k); !ok {
			return malformed("%s has the wrong type", k)
		}
	}
	if st, present, typed := optString(obj, "status"); present && (!typed || !harnessStatuses[st]) {
		return malformed("status must be active or resolved at create")
	}
	if _, ok := optObject(obj, "context"); !ok {
		return malformed("context must be an object")
	}
	prog, ok := optObject(obj, "progress")
	if !ok {
		return malformed("progress must be an object")
	}
	for _, k := range sortedKeys(prog) {
		if !progressKeys[k] {
			return malformed("unknown progress key %q", k)
		}
	}
	present, usable, typed := hintState(obj)
	switch {
	case !present:
		return Outcome{Class: ClassQuarantined, Token: TokenResumeHintMissing, Blocking: true, Reason: "resume_hint is missing"}
	case !typed:
		return malformed("resume_hint has the wrong type")
	case !usable:
		return Outcome{Class: ClassQuarantined, Token: TokenResumeHintEmpty, Blocking: true, Reason: "resume_hint is empty or whitespace-only"}
	}
	return Outcome{Class: ClassValid}
}

// firstDuplicateKey reports the first object key that repeats within one object.
func firstDuplicateKey(data []byte) (string, bool) {
	type frame struct {
		obj       bool
		keys      map[string]bool
		expectKey bool
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var stack []frame
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		if d, isDelim := tok.(json.Delim); isDelim {
			switch d {
			case '{', '[':
				if n := len(stack); n > 0 && stack[n-1].obj {
					stack[n-1].expectKey = true // the container is that key's value
				}
				stack = append(stack, frame{obj: d == '{', keys: map[string]bool{}, expectKey: d == '{'})
			default:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
			continue
		}
		if n := len(stack); n > 0 && stack[n-1].obj {
			top := &stack[n-1]
			if top.expectKey {
				key, _ := tok.(string)
				if top.keys[key] {
					return key, true
				}
				top.keys[key] = true
				top.expectKey = false
			} else {
				top.expectKey = true
			}
		}
	}
}
