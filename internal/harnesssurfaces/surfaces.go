// Package harnesssurfaces implements the one-entry harness surface resolver (188-F / 189-F).
package harnesssurfaces

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/harnessread"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

// Constants for harness surface resolution.
const (
	SchemaVersion = "1.0.0"
	NoneSurface   = "none"

	maxMembers      = 48
	maxYAMLDepth    = 64
	manifestRelPath = "harness-manifest.yaml"
	templatesDir    = "templates"
)

// ResolutionState is one of the three resolution states.
type ResolutionState string

const (
	StateHarnessReady ResolutionState = "HARNESS_READY"
	StateNoHarness    ResolutionState = "NO_HARNESS"
	StateUnresolved   ResolutionState = "UNRESOLVED"
)

// StateExit maps each ResolutionState to its exit code.
var StateExit = map[ResolutionState]int{
	StateHarnessReady: 0,
	StateNoHarness:    1,
	StateUnresolved:   2,
}

// SurfaceState is the per-surface classification carried by a surface row.
type SurfaceState string

const (
	SurfacePresent SurfaceState = "PRESENT"
	SurfaceMissing SurfaceState = "MISSING"
	SurfaceStale   SurfaceState = "STALE"
	SurfaceInvalid SurfaceState = "INVALID"
)

// ReadStage identifies where a read happened.
type ReadStage string

const (
	StageShipmentCandidate ReadStage = "shipment_queue_or_archive_candidate"
	StageMemberCandidate   ReadStage = "member_queue_or_archive_candidate"
	StageManifest          ReadStage = "manifest_read"
	StageTemplate          ReadStage = "template_read"
	StageInstalled         ReadStage = "installed_file_read"
	StageCandidateRecheck  ReadStage = "candidate_ledger_recheck"
	StageSurfaceRecheck    ReadStage = "surface_recheck"
)

// BacklogRootNames lists the candidate backlog storage root names in order.
var BacklogRootNames = []string{".backlog", ".backlogit"}

// ReasonSpec describes one entry in the 47-code reason registry.
type ReasonSpec struct {
	Code         string
	ReasonClass  string
	State        ResolutionState
	ExitCode     int
	SurfaceState *SurfaceState
}

func surfPtr(s SurfaceState) *SurfaceState { return &s }

// ReasonRegistry is the ordered 47-code reason registry.
var ReasonRegistry = buildReasonRegistry()
var reasonByCode = buildReasonMap()
var reasonPrecedence = buildPrecedenceMap()

func buildReasonRegistry() []ReasonSpec {
	type codeEntry struct {
		code string
		surf *SurfaceState
	}
	type groupEntry struct {
		class string
		state ResolutionState
		codes []codeEntry
	}
	plain := func(codes ...string) []codeEntry {
		out := make([]codeEntry, len(codes))
		for i, c := range codes {
			out[i] = codeEntry{code: c}
		}
		return out
	}
	withSurf := func(s SurfaceState, codes ...string) []codeEntry {
		out := make([]codeEntry, len(codes))
		for i, c := range codes {
			out[i] = codeEntry{code: c, surf: surfPtr(s)}
		}
		return out
	}

	groups := []groupEntry{
		{"1", StateUnresolved, plain("INPUT_CHANGED_DURING_RESOLUTION")},
		{"1b", StateUnresolved, plain("FILE_COUNT_LIMIT", "TOTAL_SIZE_LIMIT", "FILE_SIZE_LIMIT")},
		{"2", StateUnresolved, plain(
			"BACKLOG_ROOT_NOT_FOUND",
			"BACKLOG_ROOT_AMBIGUOUS",
			"SHIPMENT_ID_INVALID",
			"SHIPMENT_NOT_FOUND",
			"SHIPMENT_AMBIGUOUS",
			"SHIPMENT_RECORD_INVALID",
			"SHIPMENT_ID_MISMATCH",
			"MEMBERS_INVALID",
			"MEMBERS_EMPTY",
			"MEMBERS_TOO_MANY",
			"MEMBER_ID_INVALID",
			"MEMBER_KIND_UNSUPPORTED",
			"MEMBER_DUPLICATE",
			"MEMBER_NOT_FOUND",
			"MEMBER_AMBIGUOUS",
			"MEMBER_RECORD_INVALID",
			"MEMBER_ID_MISMATCH",
			"NO_TASK_MEMBERS",
		)},
		{"3", StateUnresolved, plain(
			"FEATURE_DECLARES_SURFACE",
			"DECLARATION_MISSING",
			"DECLARATION_MALFORMED",
			"DECLARATION_DUPLICATE",
			"DECLARATION_MIXED",
			"SURFACE_UNSUPPORTED",
		)},
		{"4", StateHarnessReady, plain("NO_SURFACES_REQUIRED")},
		{"5", StateUnresolved, plain(
			"MANIFEST_NOT_FOUND",
			"MANIFEST_UNREADABLE",
			"MANIFEST_DECODE_INVALID",
			"MANIFEST_YAML_INVALID",
			"MANIFEST_DUPLICATE_KEY",
			"MANIFEST_SHAPE_INVALID",
		)},
		{"6", StateUnresolved, withSurf(SurfaceInvalid,
			"MANIFEST_ENTRY_AMBIGUOUS",
			"MANIFEST_TEMPLATE_MISMATCH",
			"MANIFEST_ENTRY_INVALID",
			"TEMPLATE_NOT_FOUND",
			"TEMPLATE_UNREADABLE",
			"TEMPLATE_VARIABLE_UNRESOLVED",
			"INSTALLED_UNREADABLE",
		)},
		{"7", StateNoHarness, []codeEntry{
			{"MANIFEST_ENTRY_NOT_FOUND", surfPtr(SurfaceMissing)},
			{"INSTALLED_NOT_FOUND", surfPtr(SurfaceMissing)},
			{"CHECKSUM_MISMATCH", surfPtr(SurfaceStale)},
			{"RENDER_MISMATCH", surfPtr(SurfaceStale)},
		}},
		{"8", StateHarnessReady, withSurf(SurfacePresent, "ALL_SURFACES_PRESENT")},
	}

	var specs []ReasonSpec
	for _, g := range groups {
		for _, c := range g.codes {
			specs = append(specs, ReasonSpec{
				Code:         c.code,
				ReasonClass:  g.class,
				State:        g.state,
				ExitCode:     StateExit[g.state],
				SurfaceState: c.surf,
			})
		}
	}
	return specs
}

func buildReasonMap() map[string]ReasonSpec {
	m := make(map[string]ReasonSpec, len(ReasonRegistry))
	for _, s := range ReasonRegistry {
		m[s.Code] = s
	}
	return m
}

func buildPrecedenceMap() map[string]int {
	m := make(map[string]int, len(ReasonRegistry))
	for idx, s := range ReasonRegistry {
		m[s.Code] = idx
	}
	return m
}

var readLimitCodes = map[harnessread.ReadErrorCode]bool{
	harnessread.ErrFileCountLimit: true,
	harnessread.ErrTotalSizeLimit: true,
	harnessread.ErrFileSizeLimit:  true,
}

var readLimitCodeNames = map[string]bool{
	"FILE_COUNT_LIMIT": true,
	"TOTAL_SIZE_LIMIT": true,
	"FILE_SIZE_LIMIT":  true,
}

var rootCodes = map[string]bool{
	"BACKLOG_ROOT_NOT_FOUND": true,
	"BACKLOG_ROOT_AMBIGUOUS": true,
}

// SurfaceSpec describes a supported harness surface.
type SurfaceSpec struct {
	SurfaceID     string
	InstalledPath string
	Template      string
}

// SupportedSurfaces maps supported surface IDs to their specs.
var SupportedSurfaces = map[string]SurfaceSpec{
	"harness-architect": {
		SurfaceID:     "harness-architect",
		InstalledPath: ".github/skills/harness-architect/SKILL.md",
		Template:      "skills/harness-architect/SKILL.md.tmpl",
	},
}

// SurfaceRow is one per-surface result row.
type SurfaceRow struct {
	SurfaceID     string       `json:"surface_id"`
	InstalledPath string       `json:"installed_path"`
	Template      string       `json:"template"`
	State         SurfaceState `json:"state"`
	ReasonCode    string       `json:"reason_code"`
}

// Declaration is one task member's surface declaration.
type Declaration struct {
	MemberID  string `json:"member_id"`
	SurfaceID string `json:"surface_id"`
}

// ResolutionResult holds the complete harness-resolution result.
type ResolutionResult struct {
	SchemaVersion string          `json:"schema_version"`
	State         ResolutionState `json:"state"`
	ReasonCode    string          `json:"reason_code"`
	ExitCode      int             `json:"exit_code"`
	ShipmentID    *string         `json:"shipment_id"`
	BacklogRoot   *string         `json:"backlog_root"`
	Surfaces      []SurfaceRow    `json:"surfaces"`
	Declarations  []Declaration   `json:"declarations"`
	InputsSHA256  string          `json:"inputs_sha256"`
	Diagnostics   []string        `json:"diagnostics"`
}

// ToDocument returns the JSON document map.
func (r ResolutionResult) ToDocument() map[string]any {
	surfaces := make([]map[string]any, len(r.Surfaces))
	for i, row := range r.Surfaces {
		surfaces[i] = map[string]any{
			"surface_id":     row.SurfaceID,
			"installed_path": row.InstalledPath,
			"template":       row.Template,
			"state":          string(row.State),
			"reason_code":    row.ReasonCode,
		}
	}
	decls := make([]map[string]any, len(r.Declarations))
	for i, d := range r.Declarations {
		decls[i] = map[string]any{
			"member_id":  d.MemberID,
			"surface_id": d.SurfaceID,
		}
	}
	var shipID, blRoot any
	if r.ShipmentID != nil {
		shipID = *r.ShipmentID
	}
	if r.BacklogRoot != nil {
		blRoot = *r.BacklogRoot
	}
	diags := r.Diagnostics
	if diags == nil {
		diags = []string{}
	}
	return map[string]any{
		"schema_version": r.SchemaVersion,
		"state":          string(r.State),
		"reason_code":    r.ReasonCode,
		"exit_code":      r.ExitCode,
		"shipment_id":    shipID,
		"backlog_root":   blRoot,
		"surfaces":       surfaces,
		"declarations":   decls,
		"inputs_sha256":  r.InputsSHA256,
		"diagnostics":    diags,
	}
}

// ReasonSpecFor returns the ReasonSpec for code.
func ReasonSpecFor(code string) (ReasonSpec, bool) {
	spec, ok := reasonByCode[code]
	return spec, ok
}

// ReadLimitDiagnostics returns the two class 1b diagnostics.
func ReadLimitDiagnostics(code harnessread.ReadErrorCode, stage ReadStage) ([]string, error) {
	if !readLimitCodes[code] {
		return nil, fmt.Errorf("%q is not a read-limit code", code)
	}
	return []string{
		fmt.Sprintf("read_error_code=%s", code),
		fmt.Sprintf("read_stage=%s", stage),
	}, nil
}

var (
	shipmentIDRe   = regexp.MustCompile(`^[0-9]+-S$`)
	memberIDRe     = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)*)-([A-Z]+)$`)
	sha256HexRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	surfaceLabelRe = regexp.MustCompile(`^harness-surface:([a-z0-9]+(?:-[a-z0-9]+)*)$`)
	placeholderRe  = regexp.MustCompile(`\{\{[A-Z0-9_]+\}\}`)
	sexagesimalRe  = regexp.MustCompile(`^[+-]?[0-9]+(?::[0-5]?[0-9])+$`)
	isoDateLikeRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[Tt \t]\d{1,2}:\d{2}:\d{2}.*)?$`)
	explicitTagRe  = regexp.MustCompile(`(?:^|[\s,\[\]\{\}:])(?:![A-Za-z0-9_!\-/<>.:]*|!)(\s|$)`)
	artifactSuffix = map[byte]string{'S': "shipment", 'F': "feature", 'T': "task"}
)

// TaskIDSortKey parses a task ID (<n>[.<n>...]-T) into numeric parts for sorting.
func TaskIDSortKey(memberID string) ([]int, error) {
	m := memberIDRe.FindStringSubmatch(memberID)
	if m == nil || m[2] != "T" {
		return nil, fmt.Errorf("not a task ID: %q", memberID)
	}
	parts := strings.Split(m[1], ".")
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, err
		}
		nums[i] = n
	}
	return nums, nil
}

func compareTaskIDs(a, b string) int {
	ka, err1 := TaskIDSortKey(a)
	kb, err2 := TaskIDSortKey(b)
	if err1 != nil || err2 != nil {
		return strings.Compare(a, b)
	}
	minLen := len(ka)
	if len(kb) < minLen {
		minLen = len(kb)
	}
	for i := 0; i < minLen; i++ {
		if ka[i] != kb[i] {
			if ka[i] < kb[i] {
				return -1
			}
			return 1
		}
	}
	if len(ka) != len(kb) {
		if len(ka) < len(kb) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// MakeResult builds a validated ResolutionResult.
func MakeResult(reasonCode string, shipmentID, backlogRoot *string, inputsSHA256 string, surfaces []SurfaceRow, declarations []Declaration, diagnostics []string) (ResolutionResult, error) {
	spec, ok := reasonByCode[reasonCode]
	if !ok {
		return ResolutionResult{}, fmt.Errorf("unknown reason code: %q", reasonCode)
	}
	if surfaces == nil {
		surfaces = []SurfaceRow{}
	}
	if declarations == nil {
		declarations = []Declaration{}
	}
	if diagnostics == nil {
		diagnostics = []string{}
	}
	res := ResolutionResult{
		SchemaVersion: SchemaVersion,
		State:         spec.State,
		ReasonCode:    reasonCode,
		ExitCode:      spec.ExitCode,
		ShipmentID:    shipmentID,
		BacklogRoot:   backlogRoot,
		Surfaces:      surfaces,
		Declarations:  declarations,
		InputsSHA256:  inputsSHA256,
		Diagnostics:   diagnostics,
	}
	if err := checkResult(res); err != nil {
		return ResolutionResult{}, err
	}
	return res, nil
}

func checkResult(res ResolutionResult) error {
	spec, ok := reasonByCode[res.ReasonCode]
	if !ok {
		return fmt.Errorf("unknown reason code: %q", res.ReasonCode)
	}
	if res.SchemaVersion != SchemaVersion {
		return fmt.Errorf("schema_version must be %s", SchemaVersion)
	}
	if res.State != spec.State || res.ExitCode != spec.ExitCode {
		return fmt.Errorf("%s requires %s / %d", res.ReasonCode, spec.State, spec.ExitCode)
	}
	if res.ReasonCode == "SHIPMENT_ID_INVALID" {
		if res.ShipmentID != nil {
			return errors.New("SHIPMENT_ID_INVALID carries no shipment ID")
		}
	} else if res.ShipmentID == nil {
		if !rootCodes[res.ReasonCode] {
			return fmt.Errorf("%s requires a shipment ID", res.ReasonCode)
		}
	} else if !shipmentIDRe.MatchString(*res.ShipmentID) {
		return fmt.Errorf("invalid shipment ID: %q", *res.ShipmentID)
	}

	if rootCodes[res.ReasonCode] {
		if res.BacklogRoot != nil {
			return fmt.Errorf("%s carries no backlog root", res.ReasonCode)
		}
	} else if res.BacklogRoot == nil || (*res.BacklogRoot != ".backlog" && *res.BacklogRoot != ".backlogit") {
		return fmt.Errorf("invalid backlog root: %v", res.BacklogRoot)
	}

	if spec.SurfaceState == nil {
		if len(res.Surfaces) > 0 {
			return fmt.Errorf("%s carries no surface row", res.ReasonCode)
		}
	} else {
		if len(res.Surfaces) != 1 {
			return fmt.Errorf("%s requires exactly one surface row", res.ReasonCode)
		}
		row := res.Surfaces[0]
		supported, ok := SupportedSurfaces[row.SurfaceID]
		if !ok || row.InstalledPath != supported.InstalledPath || row.Template != supported.Template {
			return fmt.Errorf("unsupported surface row: %+v", row)
		}
		if row.State != *spec.SurfaceState || row.ReasonCode != res.ReasonCode {
			return fmt.Errorf("surface row disagrees with %s: %+v", res.ReasonCode, row)
		}
	}

	seenMembers := make(map[string]bool)
	for i, d := range res.Declarations {
		if _, err := TaskIDSortKey(d.MemberID); err != nil {
			return err
		}
		if seenMembers[d.MemberID] {
			return errors.New("declarations must be unique and sorted by task ID")
		}
		seenMembers[d.MemberID] = true
		if i > 0 && compareTaskIDs(res.Declarations[i-1].MemberID, d.MemberID) > 0 {
			return errors.New("declarations must be unique and sorted by task ID")
		}
		if d.SurfaceID != NoneSurface {
			if _, ok := SupportedSurfaces[d.SurfaceID]; !ok {
				return errors.New("a declaration names a supported surface or none")
			}
		}
	}

	if !sha256HexRe.MatchString(res.InputsSHA256) {
		return errors.New("inputs_sha256 must be 64 lowercase hex digits")
	}

	if readLimitCodeNames[res.ReasonCode] {
		if len(res.Diagnostics) != 2 || !strings.HasPrefix(res.Diagnostics[0], "read_error_code=") || !strings.HasPrefix(res.Diagnostics[1], "read_stage=") {
			return fmt.Errorf("%s requires exactly its read-limit code and stage diagnostics", res.ReasonCode)
		}
	} else {
		for _, diag := range res.Diagnostics {
			if strings.HasPrefix(diag, "read_error_code=") || strings.HasPrefix(diag, "read_stage=") {
				return fmt.Errorf("%s carries no read-limit diagnostics", res.ReasonCode)
			}
		}
	}
	return nil
}

type duplicateKeyError struct{ msg string }

func (e *duplicateKeyError) Error() string { return e.msg }

func hasExplicitYAMLTag(text string) bool {
	inSingle := false
	inDouble := false
	inBlockScalar := false
	blockIndent := 0
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimLeft(rawLine, " ")
		indent := len(rawLine) - len(trimmed)
		if inBlockScalar {
			if trimmed == "" || indent > blockIndent {
				continue
			}
			inBlockScalar = false
		}
		var unquoted strings.Builder
		for i := 0; i < len(rawLine); i++ {
			ch := rawLine[i]
			if inSingle {
				if ch == '\'' {
					if i+1 < len(rawLine) && rawLine[i+1] == '\'' {
						i++
						continue
					}
					inSingle = false
				}
				continue
			}
			if inDouble {
				if ch == '\\' && i+1 < len(rawLine) {
					i++
					continue
				}
				if ch == '"' {
					inDouble = false
				}
				continue
			}
			if ch == '\'' {
				inSingle = true
				unquoted.WriteByte(' ')
				continue
			}
			if ch == '"' {
				inDouble = true
				unquoted.WriteByte(' ')
				continue
			}
			if ch == '#' && (i == 0 || rawLine[i-1] == ' ' || rawLine[i-1] == '\t') {
				break
			}
			unquoted.WriteByte(ch)
		}
		lineStr := strings.TrimSpace(unquoted.String())
		if strings.HasSuffix(lineStr, "|") || strings.HasSuffix(lineStr, ">") ||
			strings.HasSuffix(lineStr, "|-") || strings.HasSuffix(lineStr, ">-") ||
			strings.HasSuffix(lineStr, "|+") || strings.HasSuffix(lineStr, ">+") {
			inBlockScalar = true
			blockIndent = indent
		}
		if explicitTagRe.MatchString(unquoted.String()) {
			return true
		}
	}
	return false
}

func loadStrictYAML(text string) (any, error) {
	if hasExplicitYAMLTag(text) {
		return nil, errors.New("explicit tags are not accepted")
	}
	dec := yaml.NewDecoder(strings.NewReader(text))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if err.Error() == "EOF" {
			return nil, nil
		}
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("multiple YAML documents are not accepted")
	}
	if root.Kind == 0 || (root.Kind == yaml.DocumentNode && len(root.Content) == 0) {
		return nil, nil
	}
	node := &root
	if root.Kind == yaml.DocumentNode {
		node = root.Content[0]
	}
	return decodeStrictNode(node, 1)
}

func decodeStrictNode(node *yaml.Node, depth int) (any, error) {
	if depth > maxYAMLDepth {
		return nil, fmt.Errorf("nesting deeper than %d", maxYAMLDepth)
	}
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return nil, errors.New("anchors and aliases are not accepted")
	}
	if node.Tag != "" && !strings.HasPrefix(node.Tag, "!!") {
		return nil, errors.New("explicit tags are not accepted")
	}
	if node.Tag == "!!merge" {
		return nil, errors.New("explicit tags are not accepted")
	}
	switch node.Kind {
	case yaml.MappingNode:
		seen := make(map[string]bool)
		out := make(map[string]any, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			kNode := node.Content[i]
			vNode := node.Content[i+1]
			if kNode.Kind == yaml.AliasNode || kNode.Anchor != "" {
				return nil, errors.New("anchors and aliases are not accepted")
			}
			if kNode.Tag == "!!merge" || (kNode.Kind == yaml.ScalarNode && kNode.Value == "<<" && kNode.Style == 0) {
				return nil, errors.New("merge keys are not accepted")
			}
			if kNode.Kind != yaml.ScalarNode {
				return nil, errors.New("unhashable mapping key")
			}
			if _, err := decodeStrictNode(kNode, depth+1); err != nil {
				return nil, err
			}
			keyID := kNode.Tag + ":" + kNode.Value
			if seen[keyID] {
				return nil, &duplicateKeyError{msg: fmt.Sprintf("duplicate key at line %d", kNode.Line)}
			}
			seen[keyID] = true
			val, err := decodeStrictNode(vNode, depth+1)
			if err != nil {
				return nil, err
			}
			out[kNode.Value] = val
		}
		return out, nil
	case yaml.SequenceNode:
		out := make([]any, 0, len(node.Content))
		for _, child := range node.Content {
			val, err := decodeStrictNode(child, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		return out, nil
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return nil, nil
		}
		if node.Style == 0 && isoDateLikeRe.MatchString(node.Value) {
			datePart := node.Value[:10]
			var y, m, d int
			if _, err := fmt.Sscanf(datePart, "%04d-%02d-%02d", &y, &m, &d); err != nil || m < 1 || m > 12 || d < 1 || d > 31 {
				return nil, errors.New("invalid date scalar")
			}
		}
		if node.Tag == "!!int" && strings.Contains(node.Value, ":") && sexagesimalRe.MatchString(node.Value) {
			return node.Value, nil
		}
		var val any
		if err := node.Decode(&val); err != nil {
			return nil, err
		}
		return val, nil
	default:
		return nil, nil
	}
}

type readLimitHit struct {
	Code  harnessread.ReadErrorCode
	Stage ReadStage
}

type ledgerEntry struct {
	Stage     ReadStage
	Root      harnessread.TrustRoot
	Path      string
	Data      []byte
	Error     harnessread.ReadErrorCode
	SurfaceID *string
	// Home is the resolved gsd home (directory or archive path) a TrustRootGSDHome
	// read was served from, so the recheck can detect directory-vs-archive switches.
	Home string
}

func ledgeredRead(reader *harnessread.Reader, ledger *[]ledgerEntry, root harnessread.TrustRoot, path string, stage ReadStage, surfaceID *string) harnessread.ReadResult {
	res := reader.ReadBytes(root, path)
	if ledger != nil {
		*ledger = append(*ledger, ledgerEntry{
			Stage:     stage,
			Root:      root,
			Path:      path,
			Data:      res.Data,
			Error:     res.Error,
			SurfaceID: surfaceID,
		})
	}
	return res
}

type recordsPhase struct {
	BacklogRoot  *string
	ShipmentID   *string
	Facts        []string
	Declarations []Declaration
	SurfaceIDs   []string
	ReadLimit    *readLimitHit
}

func firstApplicable(codes []string) string {
	bestRank := -1
	bestCode := ""
	for _, code := range codes {
		rank, ok := reasonPrecedence[code]
		if !ok {
			continue
		}
		if bestRank < 0 || rank < bestRank {
			bestRank = rank
			bestCode = code
		}
	}
	return bestCode
}

func parseRecordFrontmatter(data []byte) map[string]any {
	if !utf8.Valid(data) {
		return nil
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return nil
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil
	}
	loaded, err := loadStrictYAML(strings.Join(lines[1:end], "\n"))
	if err != nil {
		return nil
	}
	m, ok := loaded.(map[string]any)
	if !ok {
		return nil
	}
	return m
}

type recordStatus string

const (
	recPresent   recordStatus = "present"
	recLimit     recordStatus = "limit"
	recAbsent    recordStatus = "absent"
	recAmbiguous recordStatus = "ambiguous"
	recInvalid   recordStatus = "invalid"
	recMismatch  recordStatus = "mismatch"
)

func readRecordCandidates(reader *harnessread.Reader, backlogRoot, itemID string, stage ReadStage, ledger *[]ledgerEntry) (recordStatus, map[string]any, *readLimitHit) {
	var present [][]byte
	invalid := false
	for _, folder := range []string{"queue", "archive"} {
		res := ledgeredRead(reader, ledger, harnessread.TrustRootWorkspace, fmt.Sprintf("%s/%s/%s.md", backlogRoot, folder, itemID), stage, nil)
		if res.Error == "" && res.Data != nil {
			present = append(present, res.Data)
		} else if readLimitCodes[res.Error] {
			return recLimit, nil, &readLimitHit{Code: res.Error, Stage: stage}
		} else if res.Error != harnessread.ErrPathNotFound {
			invalid = true
		}
	}
	if invalid {
		return recInvalid, nil, nil
	}
	if len(present) == 0 {
		return recAbsent, nil, nil
	}
	if len(present) > 1 {
		return recAmbiguous, nil, nil
	}
	rec := parseRecordFrontmatter(present[0])
	if rec == nil {
		return recInvalid, nil, nil
	}
	recID, ok1 := rec["id"].(string)
	artType, ok2 := rec["artifact_type"].(string)
	if !ok1 || !ok2 {
		return recInvalid, nil, nil
	}
	expectedType := artifactSuffix[itemID[len(itemID)-1]]
	if recID != itemID || artType != expectedType {
		return recMismatch, nil, nil
	}
	return recPresent, rec, nil
}

var shipmentStatusCodes = map[recordStatus]string{
	recAbsent:    "SHIPMENT_NOT_FOUND",
	recAmbiguous: "SHIPMENT_AMBIGUOUS",
	recInvalid:   "SHIPMENT_RECORD_INVALID",
	recMismatch:  "SHIPMENT_ID_MISMATCH",
}

var memberStatusCodes = map[recordStatus]string{
	recAbsent:    "MEMBER_NOT_FOUND",
	recAmbiguous: "MEMBER_AMBIGUOUS",
	recInvalid:   "MEMBER_RECORD_INVALID",
	recMismatch:  "MEMBER_ID_MISMATCH",
}

func isSurfaceLabel(label string) bool {
	return label == "harness-surface" || strings.HasPrefix(label, "harness-surface:")
}

func parseTaskDeclaration(labels []string) ([]string, string) {
	var declared []string
	for _, l := range labels {
		if isSurfaceLabel(l) {
			declared = append(declared, l)
		}
	}
	if len(declared) == 0 {
		return []string{"DECLARATION_MISSING"}, ""
	}
	var facts []string
	anyMalformed := false
	seenDecl := make(map[string]bool)
	dupDecl := false
	surfaces := make(map[string]bool)
	for _, d := range declared {
		if seenDecl[d] {
			dupDecl = true
		}
		seenDecl[d] = true
		m := surfaceLabelRe.FindStringSubmatch(d)
		if m == nil {
			anyMalformed = true
		} else {
			surfaces[m[1]] = true
		}
	}
	if anyMalformed {
		facts = append(facts, "DECLARATION_MALFORMED")
	}
	if dupDecl {
		facts = append(facts, "DECLARATION_DUPLICATE")
	}
	if len(surfaces) > 1 {
		facts = append(facts, "DECLARATION_MIXED")
	}
	for s := range surfaces {
		if s != NoneSurface {
			if _, ok := SupportedSurfaces[s]; !ok {
				facts = append(facts, "SURFACE_UNSUPPORTED")
				break
			}
		}
	}
	if len(facts) > 0 {
		return facts, ""
	}
	for s := range surfaces {
		return nil, s
	}
	return nil, ""
}

func readRecordsPhase(reader *harnessread.Reader, workspaceRoot, shipmentID string, ledger *[]ledgerEntry) recordsPhase {
	var roots []string
	for _, name := range BacklogRootNames {
		info, err := os.Stat(filepath.Join(workspaceRoot, name))
		if err == nil && info.IsDir() {
			roots = append(roots, name)
		}
	}
	var facts []string
	var backlogRoot *string
	if len(roots) == 0 {
		facts = append(facts, "BACKLOG_ROOT_NOT_FOUND")
	} else if len(roots) > 1 {
		facts = append(facts, "BACKLOG_ROOT_AMBIGUOUS")
	} else {
		r := roots[0]
		backlogRoot = &r
	}

	var validID *string
	if shipmentIDRe.MatchString(shipmentID) {
		s := shipmentID
		validID = &s
	} else {
		facts = append(facts, "SHIPMENT_ID_INVALID")
	}

	done := func(rl *readLimitHit, decls []Declaration) recordsPhase {
		ordered := make([]Declaration, len(decls))
		copy(ordered, decls)
		sort.Slice(ordered, func(i, j int) bool {
			return compareTaskIDs(ordered[i].MemberID, ordered[j].MemberID) < 0
		})
		surfSet := make(map[string]bool)
		for _, item := range ordered {
			if _, ok := SupportedSurfaces[item.SurfaceID]; ok {
				surfSet[item.SurfaceID] = true
			}
		}
		var surfIDs []string
		for s := range surfSet {
			surfIDs = append(surfIDs, s)
		}
		sort.Strings(surfIDs)
		return recordsPhase{
			BacklogRoot:  backlogRoot,
			ShipmentID:   validID,
			Facts:        facts,
			Declarations: ordered,
			SurfaceIDs:   surfIDs,
			ReadLimit:    rl,
		}
	}

	if len(facts) > 0 || backlogRoot == nil || validID == nil {
		return done(nil, nil)
	}

	st, rec, rl := readRecordCandidates(reader, *backlogRoot, *validID, StageShipmentCandidate, ledger)
	if rl != nil {
		return done(rl, nil)
	}
	if rec == nil {
		facts = append(facts, shipmentStatusCodes[st])
		return done(nil, nil)
	}

	cf, _ := rec["custom_fields"].(map[string]any)
	rawItems, hasItems := cf["items"].([]any)
	var strItems []string
	itemsValid := hasItems
	if hasItems {
		for _, item := range rawItems {
			s, ok := item.(string)
			if !ok {
				itemsValid = false
				break
			}
			strItems = append(strItems, s)
		}
	}
	if !itemsValid {
		facts = append(facts, "MEMBERS_INVALID")
	} else if len(strItems) == 0 {
		facts = append(facts, "MEMBERS_EMPTY")
	} else if len(strItems) > maxMembers {
		facts = append(facts, "MEMBERS_TOO_MANY")
	}
	if len(facts) > 0 {
		return done(nil, nil)
	}

	var lookups []string
	seenLookup := make(map[string]bool)
	for _, item := range strItems {
		m := memberIDRe.FindStringSubmatch(item)
		if m == nil {
			facts = append(facts, "MEMBER_ID_INVALID")
		} else if m[2] != "F" && m[2] != "T" {
			facts = append(facts, "MEMBER_KIND_UNSUPPORTED")
		} else if seenLookup[item] {
			facts = append(facts, "MEMBER_DUPLICATE")
		} else {
			seenLookup[item] = true
			lookups = append(lookups, item)
		}
	}
	hasTask := false
	for _, item := range lookups {
		if strings.HasSuffix(item, "-T") {
			hasTask = true
			break
		}
	}
	if !hasTask {
		facts = append(facts, "NO_TASK_MEMBERS")
	}

	var decls []Declaration
	for _, item := range lookups {
		mSt, member, mRL := readRecordCandidates(reader, *backlogRoot, item, StageMemberCandidate, ledger)
		if mRL != nil {
			return done(mRL, decls)
		}
		if member == nil {
			facts = append(facts, memberStatusCodes[mSt])
			continue
		}
		rawLabels, exists := member["labels"]
		var labels []string
		labelsValid := true
		if exists && rawLabels != nil {
			arr, ok := rawLabels.([]any)
			if !ok {
				labelsValid = false
			} else {
				for _, l := range arr {
					ls, ok := l.(string)
					if !ok {
						labelsValid = false
						break
					}
					labels = append(labels, ls)
				}
			}
		}
		if !labelsValid {
			facts = append(facts, "MEMBER_RECORD_INVALID")
			continue
		}
		if strings.HasSuffix(item, "-F") {
			for _, l := range labels {
				if isSurfaceLabel(l) {
					facts = append(facts, "FEATURE_DECLARES_SURFACE")
					break
				}
			}
			continue
		}
		issues, surf := parseTaskDeclaration(labels)
		facts = append(facts, issues...)
		if surf != "" {
			decls = append(decls, Declaration{MemberID: item, SurfaceID: surf})
		}
	}
	return done(nil, decls)
}

type classificationPhase struct {
	GlobalCode string
	Rows       []SurfaceRow
	ReadLimit  *readLimitHit
}

func makeSurfaceRow(spec SurfaceSpec, code string) SurfaceRow {
	rs := reasonByCode[code]
	return SurfaceRow{
		SurfaceID:     spec.SurfaceID,
		InstalledPath: spec.InstalledPath,
		Template:      spec.Template,
		State:         *rs.SurfaceState,
		ReasonCode:    code,
	}
}

func parseManifestSnapshot(data []byte) (string, []map[string]any, map[string]string) {
	if !utf8.Valid(data) {
		return "MANIFEST_DECODE_INVALID", nil, nil
	}
	loaded, err := loadStrictYAML(string(data))
	if err != nil {
		var dupErr *duplicateKeyError
		if errors.As(err, &dupErr) {
			return "MANIFEST_DUPLICATE_KEY", nil, nil
		}
		return "MANIFEST_YAML_INVALID", nil, nil
	}
	m, ok := loaded.(map[string]any)
	if !ok || m == nil {
		return "MANIFEST_SHAPE_INVALID", nil, nil
	}
	rawArts, ok1 := m["artifacts"].([]any)
	rawVars, ok2 := m["variables_used"].(map[string]any)
	if !ok1 || !ok2 {
		return "MANIFEST_SHAPE_INVALID", nil, nil
	}
	var artifacts []map[string]any
	for _, entry := range rawArts {
		em, ok := entry.(map[string]any)
		if !ok {
			return "MANIFEST_SHAPE_INVALID", nil, nil
		}
		if _, ok := em["path"].(string); !ok {
			return "MANIFEST_SHAPE_INVALID", nil, nil
		}
		artifacts = append(artifacts, em)
	}
	variables := make(map[string]string, len(rawVars))
	for k, v := range rawVars {
		vs, ok := v.(string)
		if !ok {
			return "MANIFEST_SHAPE_INVALID", nil, nil
		}
		variables[k] = vs
	}
	return "", artifacts, variables
}

func boundedRender(text string, variables map[string]string) (string, bool) {
	maxChars := harnessread.DefaultReadLimits().MaxFileBytes
	maxWork := 64 * maxChars
	rendered := text
	work := 0
	keys := make([]string, 0, len(variables))
	for k := range variables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		val := variables[k]
		work += len(rendered)
		if work > maxWork {
			return "", false
		}
		token := "{{" + k + "}}"
		occurrences := strings.Count(rendered, token)
		if occurrences > 0 && len(rendered)+occurrences*(len(val)-len(token)) > maxChars {
			return "", false
		}
		rendered = strings.ReplaceAll(rendered, token, val)
	}
	return rendered, true
}

// resolveTemplateHome applies installation precedence for GSD_HOME: a directory
// carrying templates/ and schemas/ wins over an archive inside it.
func resolveTemplateHome() string {
	if env := os.Getenv("GSD_HOME"); env != "" {
		if b, err := bundle.Open(env); err == nil {
			sp := b.SourcePath()
			_ = b.Close()
			return sp
		}
		return env
	}
	return version.Home()
}

// readSurfaceTemplate reads a surface template from the workspace and, only when it is
// absent there (installed-only workspace), from the gsd home, recording one ledger entry.
func readSurfaceTemplate(reader *harnessread.Reader, ledger *[]ledgerEntry, template string, sid *string) harnessread.ReadResult {
	rel := fmt.Sprintf("%s/%s", templatesDir, template)
	res := reader.ReadBytes(harnessread.TrustRootWorkspace, rel)
	root := harnessread.TrustRootWorkspace
	usedHome := ""
	if res.Error == harnessread.ErrPathNotFound {
		if home := resolveTemplateHome(); home != "" {
			if ledger != nil {
				// Record the workspace absence so a template appearing before recheck is detected.
				*ledger = append(*ledger, ledgerEntry{Stage: StageTemplate, Root: root, Path: rel, Data: res.Data, Error: res.Error, SurfaceID: sid})
			}
			reader.SetGSDHome(home)
			res = reader.ReadBytes(harnessread.TrustRootGSDHome, rel)
			root = harnessread.TrustRootGSDHome
			usedHome = home
		}
	}
	if ledger != nil {
		*ledger = append(*ledger, ledgerEntry{Stage: StageTemplate, Root: root, Path: rel, Data: res.Data, Error: res.Error, SurfaceID: sid, Home: usedHome})
	}
	return res
}

func classifySingleSurface(reader *harnessread.Reader, spec SurfaceSpec, artifacts []map[string]any, variables map[string]string, ledger *[]ledgerEntry) (SurfaceRow, *readLimitHit) {
	var matches []map[string]any
	for _, entry := range artifacts {
		if entry["path"] == spec.InstalledPath {
			matches = append(matches, entry)
		}
	}
	if len(matches) == 0 {
		return makeSurfaceRow(spec, "MANIFEST_ENTRY_NOT_FOUND"), nil
	}
	if len(matches) > 1 {
		return makeSurfaceRow(spec, "MANIFEST_ENTRY_AMBIGUOUS"), nil
	}
	tmpl, tmplIsStr := matches[0]["template"].(string)
	cs, csIsStr := matches[0]["checksum"].(string)
	if tmplIsStr && tmpl != spec.Template {
		return makeSurfaceRow(spec, "MANIFEST_TEMPLATE_MISMATCH"), nil
	}
	if !tmplIsStr || !csIsStr || !sha256HexRe.MatchString(cs) {
		return makeSurfaceRow(spec, "MANIFEST_ENTRY_INVALID"), nil
	}

	sid := spec.SurfaceID
	source := readSurfaceTemplate(reader, ledger, spec.Template, &sid)
	if readLimitCodes[source.Error] {
		return SurfaceRow{}, &readLimitHit{Code: source.Error, Stage: StageTemplate}
	}
	if source.Error == harnessread.ErrPathNotFound {
		return makeSurfaceRow(spec, "TEMPLATE_NOT_FOUND"), nil
	}
	if source.Error != "" || source.Data == nil || !utf8.Valid(source.Data) {
		return makeSurfaceRow(spec, "TEMPLATE_UNREADABLE"), nil
	}
	rendered, ok := boundedRender(strings.ReplaceAll(string(source.Data), "\r\n", "\n"), variables)
	if !ok {
		return makeSurfaceRow(spec, "TEMPLATE_UNREADABLE"), nil
	}
	if placeholderRe.MatchString(rendered) {
		return makeSurfaceRow(spec, "TEMPLATE_VARIABLE_UNRESOLVED"), nil
	}

	installed := ledgeredRead(reader, ledger, harnessread.TrustRootWorkspace, spec.InstalledPath, StageInstalled, &sid)
	if readLimitCodes[installed.Error] {
		return SurfaceRow{}, &readLimitHit{Code: installed.Error, Stage: StageInstalled}
	}
	if installed.Error == harnessread.ErrPathNotFound {
		return makeSurfaceRow(spec, "INSTALLED_NOT_FOUND"), nil
	}
	if installed.Error != "" || installed.Data == nil {
		return makeSurfaceRow(spec, "INSTALLED_UNREADABLE"), nil
	}
	sum := sha256.Sum256(installed.Data)
	if hex.EncodeToString(sum[:]) != cs {
		return makeSurfaceRow(spec, "CHECKSUM_MISMATCH"), nil
	}
	if rendered != string(installed.Data) {
		return makeSurfaceRow(spec, "RENDER_MISMATCH"), nil
	}
	return makeSurfaceRow(spec, "ALL_SURFACES_PRESENT"), nil
}

func classifySurfacesPhase(reader *harnessread.Reader, surfaceIDs []string, ledger *[]ledgerEntry) classificationPhase {
	if len(surfaceIDs) == 0 {
		return classificationPhase{}
	}
	manifest := ledgeredRead(reader, ledger, harnessread.TrustRootGSD, manifestRelPath, StageManifest, nil)
	if readLimitCodes[manifest.Error] {
		return classificationPhase{ReadLimit: &readLimitHit{Code: manifest.Error, Stage: StageManifest}}
	}
	if manifest.Error == harnessread.ErrPathNotFound {
		return classificationPhase{GlobalCode: "MANIFEST_NOT_FOUND"}
	}
	if manifest.Error != "" || manifest.Data == nil {
		return classificationPhase{GlobalCode: "MANIFEST_UNREADABLE"}
	}
	code, artifacts, variables := parseManifestSnapshot(manifest.Data)
	if code != "" {
		return classificationPhase{GlobalCode: code}
	}
	var rows []SurfaceRow
	for _, sid := range surfaceIDs {
		row, rl := classifySingleSurface(reader, SupportedSurfaces[sid], artifacts, variables, ledger)
		if rl != nil {
			return classificationPhase{ReadLimit: rl}
		}
		rows = append(rows, row)
	}
	return classificationPhase{Rows: rows}
}

type recheckEntry struct {
	Index int
	Stage ReadStage
	Data  []byte
	Error harnessread.ReadErrorCode
}

type surfaceCodePair struct {
	SurfaceID string
	Code      string
}

type recheckPhase struct {
	Entries      []recheckEntry
	ChangedStage *ReadStage
	Facts        []string
	SurfaceCodes []surfaceCodePair
	ReadLimit    *readLimitHit
}

var recheckMap = map[ReadStage]struct {
	stage ReadStage
	code  string
}{
	StageShipmentCandidate: {StageCandidateRecheck, "SHIPMENT_RECORD_INVALID"},
	StageMemberCandidate:   {StageCandidateRecheck, "MEMBER_RECORD_INVALID"},
	StageManifest:          {StageSurfaceRecheck, "MANIFEST_UNREADABLE"},
	StageTemplate:          {StageSurfaceRecheck, "TEMPLATE_UNREADABLE"},
	StageInstalled:         {StageSurfaceRecheck, "INSTALLED_UNREADABLE"},
}

func runRecheck(reader *harnessread.Reader, ledger []ledgerEntry) recheckPhase {
	var entries []recheckEntry
	var changed *ReadStage
	var facts []string
	var surfCodes []surfaceCodePair

	for idx, first := range ledger {
		rm := recheckMap[first.Stage]
		homeSwitched := false
		if first.Root == harnessread.TrustRootGSDHome && first.Home != "" {
			// Re-resolve installation precedence: a directory (templates/ + schemas/)
			// appearing beside an archive switches the home away from the one read.
			if nowHome := resolveTemplateHome(); nowHome != first.Home {
				homeSwitched = true
				if nowHome != "" {
					reader.SetGSDHome(nowHome)
				}
			}
		}
		res := reader.ReadBytes(first.Root, first.Path)
		entries = append(entries, recheckEntry{
			Index: idx,
			Stage: rm.stage,
			Data:  res.Data,
			Error: res.Error,
		})
		if readLimitCodes[res.Error] {
			return recheckPhase{
				Entries:      entries,
				ChangedStage: changed,
				Facts:        facts,
				SurfaceCodes: surfCodes,
				ReadLimit:    &readLimitHit{Code: res.Error, Stage: rm.stage},
			}
		}
		if res.Error == "" || res.Error == harnessread.ErrPathNotFound {
			if changed == nil && (homeSwitched || res.Error != first.Error || string(res.Data) != string(first.Data)) {
				st := rm.stage
				changed = &st
			}
		} else if first.SurfaceID == nil {
			facts = append(facts, rm.code)
		} else {
			surfCodes = append(surfCodes, surfaceCodePair{SurfaceID: *first.SurfaceID, Code: rm.code})
		}
	}
	return recheckPhase{
		Entries:      entries,
		ChangedStage: changed,
		Facts:        facts,
		SurfaceCodes: surfCodes,
	}
}

type observedState struct {
	ShipmentID     string
	Records        recordsPhase
	Classification *classificationPhase
	Ledger         []ledgerEntry
	Recheck        *recheckPhase
}

var digestDomain = []byte("gsd/harness-resolution/1.0.0/inputs_sha256")

func frameBytes(parts ...[]byte) []byte {
	var out []byte
	var lenBuf [8]byte
	for _, p := range parts {
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(p)))
		out = append(out, lenBuf[:]...)
		out = append(out, p...)
	}
	return out
}

func outcomeBytes(data []byte, errCode harnessread.ReadErrorCode) ([]byte, []byte) {
	if errCode == "" && data != nil {
		return []byte("data"), data
	}
	return []byte("error"), []byte(errCode)
}

func computeInputsSHA256(obs observedState, projection map[string]any) string {
	h := sha256.New()
	h.Write(frameBytes(digestDomain))
	h.Write(frameBytes([]byte("request"), []byte("str"), []byte(obs.ShipmentID)))

	for _, entry := range obs.Ledger {
		var surfTag, surfVal []byte
		if entry.SurfaceID == nil {
			surfTag, surfVal = []byte("no-surface"), []byte("")
		} else {
			surfTag, surfVal = []byte("surface"), []byte(*entry.SurfaceID)
		}
		oTag, oVal := outcomeBytes(entry.Data, entry.Error)
		h.Write(frameBytes(
			[]byte("read"),
			[]byte(entry.Stage),
			[]byte(entry.Root),
			[]byte(entry.Path),
			oTag, oVal,
			surfTag, surfVal,
		))
	}

	if obs.Recheck == nil {
		h.Write(frameBytes([]byte("recheck-not-run")))
	} else {
		h.Write(frameBytes([]byte("recheck"), []byte(strconv.Itoa(len(obs.Recheck.Entries)))))
		for _, again := range obs.Recheck.Entries {
			oTag, oVal := outcomeBytes(again.Data, again.Error)
			h.Write(frameBytes(
				[]byte("reread"),
				[]byte(strconv.Itoa(again.Index)),
				[]byte(again.Stage),
				oTag, oVal,
			))
		}
	}

	for _, item := range obs.Records.Declarations {
		h.Write(frameBytes([]byte("declaration"), []byte(item.MemberID), []byte(item.SurfaceID)))
	}

	canonicalJSON, _ := json.Marshal(projection)
	h.Write(frameBytes([]byte("projection"), canonicalJSON))
	return hex.EncodeToString(h.Sum(nil))
}

func reduceObserved(obs observedState) (ResolutionResult, error) {
	facts := append([]string{}, obs.Records.Facts...)
	surfaceCodes := make(map[string][]string)
	var firstHit *readLimitHit
	if obs.Records.ReadLimit != nil {
		firstHit = obs.Records.ReadLimit
	}
	if obs.Classification != nil {
		if obs.Classification.GlobalCode != "" {
			facts = append(facts, obs.Classification.GlobalCode)
		}
		for _, row := range obs.Classification.Rows {
			surfaceCodes[row.SurfaceID] = append(surfaceCodes[row.SurfaceID], row.ReasonCode)
		}
		if firstHit == nil && obs.Classification.ReadLimit != nil {
			firstHit = obs.Classification.ReadLimit
		}
	}
	if obs.Recheck != nil {
		facts = append(facts, obs.Recheck.Facts...)
		for _, sc := range obs.Recheck.SurfaceCodes {
			surfaceCodes[sc.SurfaceID] = append(surfaceCodes[sc.SurfaceID], sc.Code)
		}
		if firstHit == nil && obs.Recheck.ReadLimit != nil {
			firstHit = obs.Recheck.ReadLimit
		}
	}

	var rows []SurfaceRow
	var diagnostics []string
	var code string

	if obs.Recheck != nil && obs.Recheck.ChangedStage != nil {
		code = "INPUT_CHANGED_DURING_RESOLUTION"
	} else if firstHit != nil {
		code = string(firstHit.Code)
		diags, err := ReadLimitDiagnostics(firstHit.Code, firstHit.Stage)
		if err != nil {
			return ResolutionResult{}, err
		}
		diagnostics = diags
	} else {
		var surfIDs []string
		for sid := range surfaceCodes {
			surfIDs = append(surfIDs, sid)
		}
		sort.Strings(surfIDs)
		selected := make(map[string]string, len(surfIDs))
		candidates := append([]string{}, facts...)
		for _, sid := range surfIDs {
			rc := firstApplicable(surfaceCodes[sid])
			selected[sid] = rc
			if rc != "" {
				candidates = append(candidates, rc)
			}
		}
		if len(obs.Records.SurfaceIDs) == 0 {
			candidates = append(candidates, "NO_SURFACES_REQUIRED")
		}
		code = firstApplicable(candidates)
		spec := reasonByCode[code]
		if spec.SurfaceState != nil {
			var chosenSID string
			for _, sid := range surfIDs {
				if selected[sid] == code {
					chosenSID = sid
					break
				}
			}
			rows = []SurfaceRow{makeSurfaceRow(SupportedSurfaces[chosenSID], code)}
		}
	}

	provisional, err := MakeResult(
		code,
		obs.Records.ShipmentID,
		obs.Records.BacklogRoot,
		strings.Repeat("0", 64),
		rows,
		obs.Records.Declarations,
		diagnostics,
	)
	if err != nil {
		return ResolutionResult{}, err
	}
	projection := provisional.ToDocument()
	delete(projection, "inputs_sha256")
	provisional.InputsSHA256 = computeInputsSHA256(obs, projection)
	return provisional, nil
}

// ResolveShipment resolves the harness surfaces for shipmentID under workspaceRoot.
func ResolveShipment(workspaceRoot, shipmentID string, limits *harnessread.ReadLimits) (ResolutionResult, error) {
	reader, err := harnessread.OpenReader(workspaceRoot, limits)
	if err != nil {
		return ResolutionResult{}, err
	}
	var ledger []ledgerEntry
	records := readRecordsPhase(reader, workspaceRoot, shipmentID, &ledger)
	if records.ReadLimit != nil {
		return reduceObserved(observedState{
			ShipmentID: shipmentID,
			Records:    records,
			Ledger:     ledger,
		})
	}
	classification := classifySurfacesPhase(reader, records.SurfaceIDs, &ledger)
	if classification.ReadLimit != nil {
		return reduceObserved(observedState{
			ShipmentID:     shipmentID,
			Records:        records,
			Classification: &classification,
			Ledger:         ledger,
		})
	}
	recheck := runRecheck(reader, ledger)
	return reduceObserved(observedState{
		ShipmentID:     shipmentID,
		Records:        records,
		Classification: &classification,
		Ledger:         ledger,
		Recheck:        &recheck,
	})
}
