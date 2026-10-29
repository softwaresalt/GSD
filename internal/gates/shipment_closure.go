package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"gopkg.in/yaml.v3"
)

// Constants for P-015 shipment closure classification and deliberation disposition.
const (
	ClassifierSchemaVersion  = "1.0.0"
	DispositionSchemaVersion = "1.0.0"
)

var (
	// StatusOrder lists classifierreason codes in deterministic precedence order.
	StatusOrder = []string{
		"ELIGIBLE_CASCADE_SHIP",
		"STANDARD_CLOSURE_SUFFICIENT",
		"SHIPMENT_NOT_FOUND",
		"SHIPMENT_ALREADY_ARCHIVED",
		"MANIFEST_EMPTY",
		"MANIFEST_MEMBER_MISSING",
		"MANIFEST_MEMBER_NOT_TERMINAL",
		"UNSAFE_EXTRA_LIVE_CHILDREN",
	}
	StatusPrecedence = buildStatusPrecedence()

	// EngineCascadeMutationSet is the exact set of statuses mutated by backlogit_ship_shipment.
	EngineCascadeMutationSet = map[string]bool{
		"pending":     true,
		"in_progress": true,
		"done":        true,
	}
	EngineIgnoredDependencies      = true
	TerminalDeliberationStatuses   = map[string]bool{"Harvested": true, "Completed": true, "Deferred": true, "Superseded": true}
	deliberationIDRe               = regexp.MustCompile(`^\d+(?:\.\d+)*-DL$`)
	duplicateFrontmatterSplitterRe = regexp.MustCompile(`(?s)\A---[ \t]*\r?\n(.*?)\r?\n---[ \t]*(?:\r?\n|\z)(.*)\z`)
)

func buildStatusPrecedence() map[string]int {
	m := make(map[string]int, len(StatusOrder))
	for i, code := range StatusOrder {
		m[code] = i
	}
	return m
}

// ShipmentMemberEntry describes one shipment manifest member.
type ShipmentMemberEntry struct {
	ItemID          string   `json:"item_id"`
	Location        string   `json:"location"`
	ArtifactType    string   `json:"artifact_type"`
	Status          string   `json:"status"`
	ArchivedStatus  *string  `json:"archived_status"`
	ParentID        *string  `json:"parent_id"`
	Children        []string `json:"children"`
	EngineInert     bool     `json:"engine_inert"`
	BlockingReasons []string `json:"blocking_reasons"`
}

// ToMap serializes ShipmentMemberEntry to a map.
func (e ShipmentMemberEntry) ToMap() map[string]any {
	var as, pid any
	if e.ArchivedStatus != nil {
		as = *e.ArchivedStatus
	}
	if e.ParentID != nil {
		pid = *e.ParentID
	}
	return map[string]any{
		"item_id":          e.ItemID,
		"location":         e.Location,
		"artifact_type":    e.ArtifactType,
		"status":           e.Status,
		"archived_status":  as,
		"parent_id":        pid,
		"children":         nonNilStrs(e.Children),
		"engine_inert":     e.EngineInert,
		"blocking_reasons": nonNilStrs(e.BlockingReasons),
	}
}

// CascadeEligibilityResult is the structured P-015 shipment cascade eligibility result.
type CascadeEligibilityResult struct {
	SchemaVersion           string                `json:"schema_version"`
	ShipmentID              string                `json:"shipment_id"`
	EligibleForCascadeShip  bool                  `json:"eligible_for_cascade_ship"`
	ReasonCode              string                `json:"reason_code"`
	AllReasonCodes          []string              `json:"all_reason_codes"`
	ShipmentLocation        string                `json:"shipment_location"`
	ShipmentStatus          string                `json:"shipment_status"`
	ShipmentArchivedStatus  *string               `json:"shipment_archived_status"`
	ManifestItemIDs         []string              `json:"manifest_item_ids"`
	Members                 []ShipmentMemberEntry `json:"members"`
	UnsafeExtraLiveChildren []string              `json:"unsafe_extra_live_children"`
	LinkedDeliberationIDs   []string              `json:"linked_deliberation_ids"`
	RecommendedClosurePath  string                `json:"recommended_closure_path"`
	Summary                 string                `json:"summary"`
	Diagnostics             []string              `json:"diagnostics"`
}

// ToMap serializes CascadeEligibilityResult to a map.
func (r CascadeEligibilityResult) ToMap() map[string]any {
	var sas any
	if r.ShipmentArchivedStatus != nil {
		sas = *r.ShipmentArchivedStatus
	}
	members := make([]map[string]any, len(r.Members))
	for i, m := range r.Members {
		members[i] = m.ToMap()
	}
	return map[string]any{
		"schema_version":             r.SchemaVersion,
		"shipment_id":                r.ShipmentID,
		"eligible_for_cascade_ship":  r.EligibleForCascadeShip,
		"reason_code":                r.ReasonCode,
		"all_reason_codes":           nonNilStrs(r.AllReasonCodes),
		"shipment_location":          r.ShipmentLocation,
		"shipment_status":            r.ShipmentStatus,
		"shipment_archived_status":   sas,
		"manifest_item_ids":          nonNilStrs(r.ManifestItemIDs),
		"members":                    members,
		"unsafe_extra_live_children": nonNilStrs(r.UnsafeExtraLiveChildren),
		"linked_deliberation_ids":    nonNilStrs(r.LinkedDeliberationIDs),
		"recommended_closure_path":   r.RecommendedClosurePath,
		"summary":                    r.Summary,
		"diagnostics":                nonNilStrs(r.Diagnostics),
	}
}

// EngineSemanticsSimulation describes the simulated outcome of backlogit_ship_shipment.
type EngineSemanticsSimulation struct {
	ShipmentID              string   `json:"shipment_id"`
	WouldMutateItems        []string `json:"would_mutate_items"`
	InertAlreadyArchived    []string `json:"inert_already_archived"`
	InertNonCascadeStatus   []string `json:"inert_non_cascade_status"`
	IgnoredDependencyLinks  []string `json:"ignored_dependency_links"`
	ExpandedChildrenChecked []string `json:"expanded_children_checked"`
}

// ToMap serializes EngineSemanticsSimulation to a map.
func (s EngineSemanticsSimulation) ToMap() map[string]any {
	return map[string]any{
		"shipment_id":               s.ShipmentID,
		"would_mutate_items":        nonNilStrs(s.WouldMutateItems),
		"inert_already_archived":    nonNilStrs(s.InertAlreadyArchived),
		"inert_non_cascade_status":  nonNilStrs(s.InertNonCascadeStatus),
		"ignored_dependency_links":  nonNilStrs(s.IgnoredDependencyLinks),
		"expanded_children_checked": nonNilStrs(s.ExpandedChildrenChecked),
	}
}

// DeliberationDispositionEntry describes one linked deliberation's disposition.
type DeliberationDispositionEntry struct {
	DeliberationID string   `json:"deliberation_id"`
	Location       string   `json:"location"`
	CurrentStatus  string   `json:"current_status"`
	ArchivedStatus *string  `json:"archived_status"`
	Action         string   `json:"action"`
	TargetStatus   string   `json:"target_status"`
	LinkedViaItems []string `json:"linked_via_items"`
	FilePath       string   `json:"file_path"`
	Reason         string   `json:"reason"`
}

// ToMap serializes DeliberationDispositionEntry to a map.
func (d DeliberationDispositionEntry) ToMap() map[string]any {
	var as any
	if d.ArchivedStatus != nil {
		as = *d.ArchivedStatus
	}
	return map[string]any{
		"deliberation_id":  d.DeliberationID,
		"location":         d.Location,
		"current_status":   d.CurrentStatus,
		"archived_status":  as,
		"action":           d.Action,
		"target_status":    d.TargetStatus,
		"linked_via_items": nonNilStrs(d.LinkedViaItems),
		"file_path":        d.FilePath,
		"reason":           d.Reason,
	}
}

// DispositionPlanResult is the linked-deliberation disposition plan or execution result.
type DispositionPlanResult struct {
	SchemaVersion string                         `json:"schema_version"`
	ShipmentID    string                         `json:"shipment_id"`
	DryRun        bool                           `json:"dry_run"`
	Entries       []DeliberationDispositionEntry `json:"entries"`
	AppliedCount  int                            `json:"applied_count"`
	NoopCount     int                            `json:"noop_count"`
	MissingCount  int                            `json:"missing_count"`
}

// ToMap serializes DispositionPlanResult to a map.
func (p DispositionPlanResult) ToMap() map[string]any {
	entries := make([]map[string]any, len(p.Entries))
	for i, e := range p.Entries {
		entries[i] = e.ToMap()
	}
	return map[string]any{
		"schema_version": p.SchemaVersion,
		"shipment_id":    p.ShipmentID,
		"dry_run":        p.DryRun,
		"entries":        entries,
		"applied_count":  p.AppliedCount,
		"noop_count":     p.NoopCount,
		"missing_count":  p.MissingCount,
	}
}

// ExtractFrontmatterRawYAML returns the raw YAML block from a Markdown document's leading frontmatter, or nil if absent/corrupt.
func ExtractFrontmatterRawYAML(rawText string) *string {
	m := duplicateFrontmatterSplitterRe.FindStringSubmatch(rawText)
	if m == nil {
		return nil
	}
	yamlBlock := m[1]
	return &yamlBlock
}

func checkNoDuplicateYAMLKeys(node *yaml.Node) error {
	if node == nil {
		return nil
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, c := range node.Content {
			if err := checkNoDuplicateYAMLKeys(c); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		seen := make(map[string]bool)
		for i := 0; i+1 < len(node.Content); i += 2 {
			kNode := node.Content[i]
			vNode := node.Content[i+1]
			keyID := kNode.Tag + ":" + kNode.Value
			if seen[keyID] {
				return fmt.Errorf("duplicate YAML key %q in frontmatter", kNode.Value)
			}
			seen[keyID] = true
			if err := checkNoDuplicateYAMLKeys(vNode); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for _, c := range node.Content {
			if err := checkNoDuplicateYAMLKeys(c); err != nil {
				return err
			}
		}
	}
	return nil
}

// ParseMarkdownFrontmatter parses frontmatter and body from a backlogit markdown file, rejecting duplicate YAML keys.
func ParseMarkdownFrontmatter(path string) (map[string]any, string, error) {
	if backlogroot.IsSymlinkOrReparsePoint(path) {
		return map[string]any{}, "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}, "", nil
	}
	text := string(raw)
	m := duplicateFrontmatterSplitterRe.FindStringSubmatch(text)
	if m == nil {
		return map[string]any{}, text, nil
	}
	yamlBlock, body := m[1], m[2]
	var rootNode yaml.Node
	if err := yaml.Unmarshal([]byte(yamlBlock), &rootNode); err != nil {
		return map[string]any{}, text, nil
	}
	if err := checkNoDuplicateYAMLKeys(&rootNode); err != nil {
		return map[string]any{}, text, nil
	}
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(yamlBlock), &parsed); err != nil || parsed == nil {
		return map[string]any{}, text, nil
	}
	return parsed, body, nil
}

// ResolveBacklogStorageRoot locates the active backlog storage root (.backlog or .backlogit).
func ResolveBacklogStorageRoot(workspace string, environ map[string]string) string {
	resolved, err := backlogroot.Resolve(workspace, environ)
	if err == nil && resolved != "" {
		return resolved
	}
	return filepath.Join(workspace, ".backlogit")
}

// LocateItemFile locates an item in queue/ or archive/ under storageRoot, detecting dual-homing or frontmatter corruption.
func LocateItemFile(storageRoot, itemID string) (string, string, map[string]any) {
	queueCandidate := filepath.Join(storageRoot, "queue", itemID+".md")
	archiveCandidate := filepath.Join(storageRoot, "archive", itemID+".md")

	qExists := false
	if info, err := os.Lstat(queueCandidate); err == nil && (info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(queueCandidate)) {
		qExists = true
	}
	aExists := false
	if info, err := os.Lstat(archiveCandidate); err == nil && (info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(archiveCandidate)) {
		aExists = true
	}

	if qExists && aExists {
		return "corrupt", queueCandidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("Item '%s' exists in both queue/ and archive/ simultaneously (dual-homed state).", itemID),
		}
	}

	var location, candidate string
	if qExists {
		location = "queue"
		candidate = queueCandidate
	} else if aExists {
		location = "archive"
		candidate = archiveCandidate
	} else {
		return "missing", "", map[string]any{}
	}

	if backlogroot.IsSymlinkOrReparsePoint(candidate) {
		return "corrupt", candidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("File '%s' is a symlink or reparse point, which is rejected.", candidate),
		}
	}
	raw, err := os.ReadFile(candidate)
	if err != nil {
		return "corrupt", candidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("File '%s' could not be decoded as UTF-8.", candidate),
		}
	}
	rawText := string(raw)
	if ExtractFrontmatterRawYAML(rawText) == nil {
		return "corrupt", candidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("File '%s' is missing valid '---' frontmatter delimiters.", candidate),
		}
	}
	fm, _, _ := ParseMarkdownFrontmatter(candidate)
	if len(fm) == 0 {
		return "corrupt", candidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("File '%s' contains malformed or duplicate-key YAML frontmatter.", candidate),
		}
	}
	fmID := strings.TrimSpace(fmt.Sprintf("%v", fm["id"]))
	if fm["id"] == nil {
		fmID = ""
	}
	if fmID != itemID {
		return "corrupt", candidate, map[string]any{
			"_corruption_reason": fmt.Sprintf("File '%s' has frontmatter id=%q which does not match expected item_id=%q.", candidate, fmID, itemID),
		}
	}
	return location, candidate, fm
}

func normalizeStringList(raw any) []string {
	var out []string
	switch arr := raw.(type) {
	case []any:
		for _, item := range arr {
			if item == nil {
				continue
			}
			if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		for _, item := range arr {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func extractShipmentManifestIDs(shipmentFM map[string]any) []string {
	var rawItems any
	if cf, ok := shipmentFM["custom_fields"].(map[string]any); ok {
		rawItems = cf["items"]
		if rawItems == nil {
			rawItems = cf["member_ids"]
		}
	}
	if rawItems == nil {
		rawItems = shipmentFM["children"]
	}
	seen := make(map[string]bool)
	var ordered []string
	for _, id := range normalizeStringList(rawItems) {
		if !seen[id] {
			seen[id] = true
			ordered = append(ordered, id)
		}
	}
	return ordered
}

func discoverLinkedDeliberations(shipmentFM map[string]any, memberFMs map[string]map[string]any) map[string][]string {
	links := make(map[string][]string)
	record := func(dlID, viaID string) {
		if !deliberationIDRe.MatchString(dlID) {
			return
		}
		for _, existing := range links[dlID] {
			if existing == viaID {
				return
			}
		}
		links[dlID] = append(links[dlID], viaID)
	}

	shipID := strings.TrimSpace(fmt.Sprintf("%v", shipmentFM["id"]))
	if shipID == "" || shipmentFM["id"] == nil {
		shipID = "shipment"
	}
	inspectFM := func(fm map[string]any, ownerID string) {
		for _, dep := range normalizeStringList(fm["dependencies"]) {
			record(dep, ownerID)
		}
		if pid, ok := fm["parent_id"].(string); ok && strings.TrimSpace(pid) != "" {
			record(strings.TrimSpace(pid), ownerID)
		}
		if cf, ok := fm["custom_fields"].(map[string]any); ok {
			for _, key := range []string{"deliberation_id", "source_deliberation", "source_deliberation_id", "deliberations", "linked_deliberations"} {
				val := cf[key]
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					record(strings.TrimSpace(s), ownerID)
				} else {
					for _, item := range normalizeStringList(val) {
						record(item, ownerID)
					}
				}
			}
		}
	}

	inspectFM(shipmentFM, shipID)
	var mIDs []string
	for id := range memberFMs {
		mIDs = append(mIDs, id)
	}
	sort.Strings(mIDs)
	for _, mID := range mIDs {
		inspectFM(memberFMs[mID], mID)
	}
	return links
}

func selectWinningReason(reasons []string) string {
	if len(reasons) == 0 {
		return "STANDARD_CLOSURE_SUFFICIENT"
	}
	sorted := append([]string{}, reasons...)
	sort.Slice(sorted, func(i, j int) bool {
		ri, ok1 := StatusPrecedence[sorted[i]]
		if !ok1 {
			ri = 999
		}
		rj, ok2 := StatusPrecedence[sorted[j]]
		if !ok2 {
			rj = 999
		}
		return ri < rj
	})
	return sorted[0]
}

// EvaluateShipmentCascadeEligibility classifies whether shipmentID is eligible for P-015 backlogit_ship_shipment.
func EvaluateShipmentCascadeEligibility(workspace, shipmentID string, storageRoot string) CascadeEligibilityResult {
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	shipLoc, _, shipFM := LocateItemFile(root, shipmentID)
	if shipLoc == "missing" || shipLoc == "corrupt" {
		diagMsg := fmt.Sprintf("Shipment '%s' not found in queue/ or archive/ under %s.", shipmentID, root)
		if r, ok := shipFM["_corruption_reason"].(string); ok && r != "" {
			diagMsg = r
		}
		return CascadeEligibilityResult{
			SchemaVersion:          ClassifierSchemaVersion,
			ShipmentID:             shipmentID,
			EligibleForCascadeShip: false,
			ReasonCode:             "SHIPMENT_NOT_FOUND",
			AllReasonCodes:         []string{"SHIPMENT_NOT_FOUND"},
			ShipmentLocation:       shipLoc,
			ShipmentStatus:         "unknown",
			RecommendedClosurePath: "abort_blocked",
			Summary:                fmt.Sprintf("Shipment %s cannot be classified: %s", shipmentID, diagMsg),
			Diagnostics:            []string{diagMsg},
		}
	}

	shipStatus := strings.TrimSpace(fmt.Sprintf("%v", shipFM["status"]))
	if shipFM["status"] == nil || shipStatus == "" {
		shipStatus = "unknown"
	}
	var shipArchStatus *string
	if shipFM["archived_status"] != nil {
		s := strings.TrimSpace(fmt.Sprintf("%v", shipFM["archived_status"]))
		shipArchStatus = &s
	}
	manifestIDs := extractShipmentManifestIDs(shipFM)

	if shipLoc == "archive" {
		archStr := ""
		if shipArchStatus != nil {
			archStr = *shipArchStatus
		}
		return CascadeEligibilityResult{
			SchemaVersion:          ClassifierSchemaVersion,
			ShipmentID:             shipmentID,
			EligibleForCascadeShip: false,
			ReasonCode:             "SHIPMENT_ALREADY_ARCHIVED",
			AllReasonCodes:         []string{"SHIPMENT_ALREADY_ARCHIVED"},
			ShipmentLocation:       shipLoc,
			ShipmentStatus:         shipStatus,
			ShipmentArchivedStatus: shipArchStatus,
			ManifestItemIDs:        manifestIDs,
			RecommendedClosurePath: "noop_already_closed",
			Summary:                fmt.Sprintf("Shipment %s is already in archive/ (archived_status=%s); no closure needed.", shipmentID, archStr),
			Diagnostics:            []string{fmt.Sprintf("Shipment '%s' is already located in archive/.", shipmentID)},
		}
	}

	if len(manifestIDs) == 0 {
		return CascadeEligibilityResult{
			SchemaVersion:          ClassifierSchemaVersion,
			ShipmentID:             shipmentID,
			EligibleForCascadeShip: false,
			ReasonCode:             "MANIFEST_EMPTY",
			AllReasonCodes:         []string{"MANIFEST_EMPTY"},
			ShipmentLocation:       shipLoc,
			ShipmentStatus:         shipStatus,
			ShipmentArchivedStatus: shipArchStatus,
			RecommendedClosurePath: "abort_blocked",
			Summary:                fmt.Sprintf("Shipment %s has an empty manifest (custom_fields.items is empty).", shipmentID),
			Diagnostics:            []string{"Shipment custom_fields.items contains zero member IDs."},
		}
	}

	manifestSet := make(map[string]bool, len(manifestIDs))
	for _, id := range manifestIDs {
		manifestSet[id] = true
	}
	var members []ShipmentMemberEntry
	memberFMs := make(map[string]map[string]any)
	var reasonCodes []string
	var diagnostics []string
	var unsafeExtraLiveChildren []string
	seenUnsafe := make(map[string]bool)

	addReason := func(code string) {
		for _, c := range reasonCodes {
			if c == code {
				return
			}
		}
		reasonCodes = append(reasonCodes, code)
	}
	addUnsafe := func(id string) {
		if !seenUnsafe[id] {
			seenUnsafe[id] = true
			unsafeExtraLiveChildren = append(unsafeExtraLiveChildren, id)
		}
	}

	for _, itemID := range manifestIDs {
		loc, _, fm := LocateItemFile(root, itemID)
		if loc == "missing" || loc == "corrupt" {
			addReason("MANIFEST_MEMBER_MISSING")
			reasonText := fmt.Sprintf("Member '%s' not found in queue/ or archive/.", itemID)
			if r, ok := fm["_corruption_reason"].(string); ok && r != "" {
				reasonText = r
			}
			diagnostics = append(diagnostics, fmt.Sprintf("Manifest member '%s' is %s: %s", itemID, loc, reasonText))
			members = append(members, ShipmentMemberEntry{
				ItemID:          itemID,
				Location:        loc,
				ArtifactType:    "unknown",
				Status:          "missing",
				EngineInert:     false,
				BlockingReasons: []string{reasonText},
			})
			continue
		}

		memberFMs[itemID] = fm
		artType := "task"
		if at, ok := fm["artifact_type"].(string); ok && strings.TrimSpace(at) != "" {
			artType = strings.ToLower(strings.TrimSpace(at))
		}
		status := strings.TrimSpace(fmt.Sprintf("%v", fm["status"]))
		if fm["status"] == nil {
			status = ""
		}
		var archStatus *string
		if fm["archived_status"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", fm["archived_status"]))
			archStatus = &s
		}
		var parentID *string
		if fm["parent_id"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", fm["parent_id"]))
			if s != "" {
				parentID = &s
			}
		}
		children := normalizeStringList(fm["children"])
		var blockingReasons []string

		var engineInert bool
		if loc == "archive" {
			termOK := (archStatus != nil && (*archStatus == "done" || *archStatus == "shipped")) ||
				status == "done" || status == "shipped"
			if !termOK {
				addReason("MANIFEST_MEMBER_NOT_TERMINAL")
				asVal := "<nil>"
				if archStatus != nil {
					asVal = *archStatus
				}
				msg := fmt.Sprintf("Archived member '%s' has non-terminal archived_status=%q / status=%q.", itemID, asVal, status)
				blockingReasons = append(blockingReasons, msg)
				diagnostics = append(diagnostics, msg)
				engineInert = false
			} else {
				engineInert = true
			}
		} else {
			if artType == "feature" && parentID == nil && (status == "active" || status == "done") {
				// Qualifying root feature: the engine re-archives it as done on ship;
				// inert provided no unsafe live children (checked in the child loop).
				engineInert = true
			} else if EngineCascadeMutationSet[status] {
				engineInert = false
				if status != "done" {
					addReason("MANIFEST_MEMBER_NOT_TERMINAL")
					msg := fmt.Sprintf("Queue member '%s' has non-terminal status=%q (must be 'done' or archived before closure).", itemID, status)
					blockingReasons = append(blockingReasons, msg)
					diagnostics = append(diagnostics, msg)
				} else {
					diagnostics = append(diagnostics, fmt.Sprintf("Queue member '%s' is live with status='done'; standard single-artifact closure should archive it first.", itemID))
				}
			} else if status == "shipped" {
				engineInert = true
			} else {
				engineInert = false
				addReason("MANIFEST_MEMBER_NOT_TERMINAL")
				msg := fmt.Sprintf("Queue member '%s' has status=%q which is not ready for shipment closure.", itemID, status)
				blockingReasons = append(blockingReasons, msg)
				diagnostics = append(diagnostics, msg)
			}
		}

		for _, childID := range children {
			cLoc, _, cFM := LocateItemFile(root, childID)
			cStatus := strings.TrimSpace(fmt.Sprintf("%v", cFM["status"]))
			if cLoc == "corrupt" {
				addUnsafe(childID)
				addReason("UNSAFE_EXTRA_LIVE_CHILDREN")
				cReason, _ := cFM["_corruption_reason"].(string)
				if cReason == "" {
					cReason = fmt.Sprintf("Expanded child '%s' is corrupt.", childID)
				}
				blockingReasons = append(blockingReasons, cReason)
				diagnostics = append(diagnostics, cReason)
			} else if !manifestSet[childID] {
				if cLoc == "queue" && EngineCascadeMutationSet[cStatus] {
					addUnsafe(childID)
					addReason("UNSAFE_EXTRA_LIVE_CHILDREN")
					msg := fmt.Sprintf("Member '%s' has non-manifest child '%s' live in queue/ (status=%q) that backlogit_ship_shipment would sweep and mutate.", itemID, childID, cStatus)
					blockingReasons = append(blockingReasons, msg)
					diagnostics = append(diagnostics, msg)
				}
			} else if cLoc == "queue" && EngineCascadeMutationSet[cStatus] {
				engineInert = false
				blockingReasons = append(blockingReasons, fmt.Sprintf("Expanded child '%s' of '%s' is still live in queue/ (status=%q).", childID, itemID, cStatus))
			}
		}

		members = append(members, ShipmentMemberEntry{
			ItemID:          itemID,
			Location:        loc,
			ArtifactType:    artType,
			Status:          status,
			ArchivedStatus:  archStatus,
			ParentID:        parentID,
			Children:        children,
			EngineInert:     engineInert,
			BlockingReasons: blockingReasons,
		})
	}

	delibLinks := discoverLinkedDeliberations(shipFM, memberFMs)
	var linkedDelibs []string
	for dlID := range delibLinks {
		linkedDelibs = append(linkedDelibs, dlID)
	}
	sort.Strings(linkedDelibs)

	allMembersInert := len(members) > 0
	hasRootFeature := false
	for _, m := range members {
		if !m.EngineInert || len(m.BlockingReasons) > 0 {
			allMembersInert = false
			break
		}
		if m.ArtifactType == "feature" && m.ParentID == nil {
			hasRootFeature = true
		}
	}
	// An active (not-yet-shipped) shipment is cascade-eligible only when it
	// delivers a qualifying root feature (P-015 INV-11); task-only intermediate
	// deliveries use single-artifact closure.
	shipStatusOK := shipStatus == "shipped" || (shipStatus == "active" && hasRootFeature)

	var eligible bool
	var winningReason, recommendedPath, summary string

	if len(reasonCodes) > 0 {
		sort.Slice(reasonCodes, func(i, j int) bool {
			return StatusPrecedence[reasonCodes[i]] < StatusPrecedence[reasonCodes[j]]
		})
		winningReason = selectWinningReason(reasonCodes)
		eligible = false
		recommendedPath = "abort_blocked"
		summary = fmt.Sprintf("Shipment %s is blocked from cascade closure (%s).", shipmentID, winningReason)
	} else if allMembersInert && shipLoc == "queue" && shipStatusOK && len(unsafeExtraLiveChildren) == 0 {
		winningReason = "ELIGIBLE_CASCADE_SHIP"
		reasonCodes = []string{"ELIGIBLE_CASCADE_SHIP"}
		eligible = true
		recommendedPath = "cascade_ship_shipment"
		summary = fmt.Sprintf(
			"Shipment %s is in queue/ with status=%q while all %d manifest member(s) are engine-inert; P-015 narrow backlogit_ship_shipment exception is eligible.",
			shipmentID, shipStatus, len(members),
		)
	} else {
		winningReason = "STANDARD_CLOSURE_SUFFICIENT"
		reasonCodes = []string{"STANDARD_CLOSURE_SUFFICIENT"}
		eligible = false
		recommendedPath = "standard_single_artifact_close"
		summary = fmt.Sprintf(
			"Shipment %s does not require the P-015 cascade exception (status=%q, all_members_inert=%v); use standard single-artifact closure.",
			shipmentID, shipStatus, allMembersInert,
		)
	}

	return CascadeEligibilityResult{
		SchemaVersion:           ClassifierSchemaVersion,
		ShipmentID:              shipmentID,
		EligibleForCascadeShip:  eligible,
		ReasonCode:              winningReason,
		AllReasonCodes:          reasonCodes,
		ShipmentLocation:        shipLoc,
		ShipmentStatus:          shipStatus,
		ShipmentArchivedStatus:  shipArchStatus,
		ManifestItemIDs:         manifestIDs,
		Members:                 members,
		UnsafeExtraLiveChildren: unsafeExtraLiveChildren,
		LinkedDeliberationIDs:   linkedDelibs,
		RecommendedClosurePath:  recommendedPath,
		Summary:                 summary,
		Diagnostics:             diagnostics,
	}
}

// SimulateCascadeShipSemantics simulates what backlogit_ship_shipment would mutate vs ignore for shipmentID.
func SimulateCascadeShipSemantics(workspace, shipmentID string, storageRoot string) EngineSemanticsSimulation {
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	_, _, shipFM := LocateItemFile(root, shipmentID)
	manifestIDs := extractShipmentManifestIDs(shipFM)

	var wouldMutate, inertArchived, inertNonCascade, ignoredDeps, expandedChildren []string
	addUnique := func(slice *[]string, val string) {
		for _, s := range *slice {
			if s == val {
				return
			}
		}
		*slice = append(*slice, val)
	}

	visited := make(map[string]bool)
	queueItems := append([]string{}, manifestIDs...)
	for len(queueItems) > 0 {
		itemID := queueItems[0]
		queueItems = queueItems[1:]
		if visited[itemID] {
			continue
		}
		visited[itemID] = true
		loc, _, fm := LocateItemFile(root, itemID)
		if loc == "missing" {
			continue
		}
		status := strings.TrimSpace(fmt.Sprintf("%v", fm["status"]))
		if fm["status"] == nil {
			status = ""
		}
		for _, dep := range normalizeStringList(fm["dependencies"]) {
			ignoredDeps = append(ignoredDeps, fmt.Sprintf("%s -> %s", itemID, dep))
		}
		if loc == "archive" {
			inertArchived = append(inertArchived, itemID)
		} else if EngineCascadeMutationSet[status] {
			wouldMutate = append(wouldMutate, itemID)
		} else {
			inertNonCascade = append(inertNonCascade, itemID)
		}
		for _, childID := range normalizeStringList(fm["children"]) {
			addUnique(&expandedChildren, childID)
			if !visited[childID] {
				queueItems = append(queueItems, childID)
			}
		}
	}

	return EngineSemanticsSimulation{
		ShipmentID:              shipmentID,
		WouldMutateItems:        wouldMutate,
		InertAlreadyArchived:    inertArchived,
		InertNonCascadeStatus:   inertNonCascade,
		IgnoredDependencyLinks:  ignoredDeps,
		ExpandedChildrenChecked: expandedChildren,
	}
}

// PlanLinkedDeliberationDispositions builds an explicit disposition plan for all *-DL deliberations linked to shipmentID.
func PlanLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus string, storageRoot string) (DispositionPlanResult, error) {
	if targetTerminalStatus == "" {
		targetTerminalStatus = "Harvested"
	}
	if !TerminalDeliberationStatuses[targetTerminalStatus] {
		return DispositionPlanResult{}, fmt.Errorf("invalid target_terminal_status %q", targetTerminalStatus)
	}
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	shipLoc, _, shipFM := LocateItemFile(root, shipmentID)
	if shipLoc == "missing" {
		return DispositionPlanResult{
			SchemaVersion: DispositionSchemaVersion,
			ShipmentID:    shipmentID,
			DryRun:        true,
		}, nil
	}
	manifestIDs := extractShipmentManifestIDs(shipFM)
	memberFMs := make(map[string]map[string]any)
	for _, itemID := range manifestIDs {
		loc, _, fm := LocateItemFile(root, itemID)
		if loc != "missing" {
			memberFMs[itemID] = fm
		}
	}
	delibLinks := discoverLinkedDeliberations(shipFM, memberFMs)
	var dlIDs []string
	for dlID := range delibLinks {
		dlIDs = append(dlIDs, dlID)
	}
	sort.Strings(dlIDs)

	var entries []DeliberationDispositionEntry
	noopCount := 0
	missingCount := 0

	for _, dlID := range dlIDs {
		viaItems := delibLinks[dlID]
		loc, fpath, fm := LocateItemFile(root, dlID)
		if loc == "missing" {
			missingCount++
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       "missing",
				CurrentStatus:  "missing",
				Action:         "missing",
				TargetStatus:   targetTerminalStatus,
				LinkedViaItems: viaItems,
				Reason:         fmt.Sprintf("Linked deliberation '%s' not found in queue/ or archive/.", dlID),
			})
			continue
		}
		if loc == "corrupt" {
			missingCount++
			cReason, _ := fm["_corruption_reason"].(string)
			if cReason == "" {
				cReason = fmt.Sprintf("Linked deliberation '%s' is corrupt.", dlID)
			}
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       "corrupt",
				CurrentStatus:  "corrupt",
				Action:         "corrupt",
				TargetStatus:   targetTerminalStatus,
				LinkedViaItems: viaItems,
				FilePath:       fpath,
				Reason:         cReason,
			})
			continue
		}

		curStatus := strings.TrimSpace(fmt.Sprintf("%v", fm["status"]))
		if fm["status"] == nil {
			curStatus = ""
		}
		var archStatus *string
		if fm["archived_status"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", fm["archived_status"]))
			archStatus = &s
		}

		if loc == "archive" && ((archStatus != nil && TerminalDeliberationStatuses[*archStatus]) || TerminalDeliberationStatuses[curStatus]) {
			noopCount++
			effStatus := curStatus
			if archStatus != nil && *archStatus != "" {
				effStatus = *archStatus
			}
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       loc,
				CurrentStatus:  curStatus,
				ArchivedStatus: archStatus,
				Action:         "noop_already_archived",
				TargetStatus:   effStatus,
				LinkedViaItems: viaItems,
				FilePath:       fpath,
				Reason:         fmt.Sprintf("Deliberation '%s' is already archived with terminal status.", dlID),
			})
		} else if loc == "queue" {
			effTarget := targetTerminalStatus
			if TerminalDeliberationStatuses[curStatus] {
				effTarget = curStatus
			}
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       loc,
				CurrentStatus:  curStatus,
				ArchivedStatus: archStatus,
				Action:         "transition_and_archive",
				TargetStatus:   effTarget,
				LinkedViaItems: viaItems,
				FilePath:       fpath,
				Reason:         fmt.Sprintf("Deliberation '%s' is in queue/ (status=%q); engine cascade ignores dependency links, so explicit transition to %q and archive is required.", dlID, curStatus, effTarget),
			})
		} else {
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       loc,
				CurrentStatus:  curStatus,
				ArchivedStatus: archStatus,
				Action:         "repair_archived_metadata",
				TargetStatus:   targetTerminalStatus,
				LinkedViaItems: viaItems,
				FilePath:       fpath,
				Reason:         fmt.Sprintf("Deliberation '%s' is in archive/ without a terminal deliberation status; repair archived_status to %q.", dlID, targetTerminalStatus),
			})
		}
	}

	return DispositionPlanResult{
		SchemaVersion: DispositionSchemaVersion,
		ShipmentID:    shipmentID,
		DryRun:        true,
		Entries:       entries,
		AppliedCount:  0,
		NoopCount:     noopCount,
		MissingCount:  missingCount,
	}, nil
}

// ApplyLinkedDeliberationDispositions plans and optionally applies linked-deliberation dispositions.
func ApplyLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus string, dryRun bool, storageRoot string) (DispositionPlanResult, error) {
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	plan, err := PlanLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus, root)
	if err != nil {
		return DispositionPlanResult{}, err
	}
	if dryRun {
		return plan, nil
	}

	archiveDir := filepath.Join(root, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return DispositionPlanResult{}, err
	}
	nowUTC := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	var updatedEntries []DeliberationDispositionEntry
	appliedCount := 0

	for _, entry := range plan.Entries {
		if entry.Action != "transition_and_archive" && entry.Action != "repair_archived_metadata" {
			updatedEntries = append(updatedEntries, entry)
			continue
		}
		srcPath := entry.FilePath
		if _, err := os.Stat(srcPath); err != nil {
			continue
		}
		fm, body, _ := ParseMarkdownFrontmatter(srcPath)
		fm["status"] = entry.TargetStatus
		fm["archived_from"] = entry.Location
		fm["archived_status"] = entry.TargetStatus
		fm["updated_at"] = nowUTC

		destPath := filepath.Join(archiveDir, entry.DeliberationID+".md")
		yamlBytes, err := yaml.Marshal(fm)
		if err != nil {
			return DispositionPlanResult{}, err
		}
		rendered := fmt.Sprintf("---\n%s---\n%s", strings.TrimSpace(string(yamlBytes))+"\n", body)
		tmpDest := filepath.Join(archiveDir, fmt.Sprintf(".%s.tmp.%d", entry.DeliberationID, os.Getpid()))
		if err := os.WriteFile(tmpDest, []byte(rendered), 0o644); err != nil {
			_ = os.Remove(tmpDest)
			return DispositionPlanResult{}, err
		}
		if err := os.Rename(tmpDest, destPath); err != nil {
			_ = os.Remove(tmpDest)
			return DispositionPlanResult{}, err
		}
		if srcPath != destPath {
			_ = os.Remove(srcPath)
		}
		appliedCount++
		ts := entry.TargetStatus
		updatedEntries = append(updatedEntries, DeliberationDispositionEntry{
			DeliberationID: entry.DeliberationID,
			Location:       "archive",
			CurrentStatus:  entry.TargetStatus,
			ArchivedStatus: &ts,
			Action:         "applied_" + entry.Action,
			TargetStatus:   entry.TargetStatus,
			LinkedViaItems: entry.LinkedViaItems,
			FilePath:       destPath,
			Reason:         entry.Reason,
		})
	}

	return DispositionPlanResult{
		SchemaVersion: DispositionSchemaVersion,
		ShipmentID:    shipmentID,
		DryRun:        false,
		Entries:       updatedEntries,
		AppliedCount:  appliedCount,
		NoopCount:     plan.NoopCount,
		MissingCount:  plan.MissingCount,
	}, nil
}
