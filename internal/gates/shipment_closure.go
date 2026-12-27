package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/artifactschema"
	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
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
	EngineIgnoredDependencies    = true
	TerminalDeliberationStatuses = map[string]bool{"Harvested": true, "Completed": true, "Deferred": true, "Superseded": true}
	// NonLiveDeliberationStatusAllowlist lists the exact raw deliberation statuses that INV-12 may archive.
	NonLiveDeliberationStatusAllowlist = map[string]bool{
		"queued": true, "done": true, "accepted": true, "rejected": true,
		"Harvested": true, "Completed": true, "Deferred": true, "Superseded": true,
	}
	liveDeliberationStatuses       = map[string]bool{"active": true, "blocked": true, "review": true}
	deliberationIDRe               = regexp.MustCompile(`^\d+(?:\.\d+)*-DL$`)
	deliberationLinkTextRe         = regexp.MustCompile(`\b(?:DL\d+|[0-9]+(?:\.[0-9]+)*-DL)\b`)
	lenientParentIDRe              = regexp.MustCompile(`(?m)^parent_id:[ \t]*["']?([^\s"'#]+)`)
	duplicateFrontmatterSplitterRe = regexp.MustCompile(`(?s)\A---[ \t]*\r?\n(.*?)\r?\n---[ \t]*(?:\r?\n|\z)(.*)\z`)
)

// LinkedDeliberationOutcome is the closed outcome enum of the INV-12 linked-deliberation disposition planner.
type LinkedDeliberationOutcome string

// The closed 8-value LinkedDeliberationOutcome enum.
const (
	LinkedOutcomeRetainedReadError          LinkedDeliberationOutcome = "retained_read_error"
	LinkedOutcomeRetainedAmbiguous          LinkedDeliberationOutcome = "retained_ambiguous"
	LinkedOutcomeAlreadyArchived            LinkedDeliberationOutcome = "already-archived"
	LinkedOutcomeRetainedEngineUnverified   LinkedDeliberationOutcome = "retained_engine_unverified"
	LinkedOutcomeRetainedLiveStatus         LinkedDeliberationOutcome = "retained_live_status"
	LinkedOutcomeRetainedSharedReference    LinkedDeliberationOutcome = "retained_shared_reference"
	LinkedOutcomeRetainedDescriptionMention LinkedDeliberationOutcome = "retained_description_mention"
	LinkedOutcomeArchived                   LinkedDeliberationOutcome = "archived"
)

// LinkedDeliberationOutcomes lists every LinkedDeliberationOutcome in precedence order.
var LinkedDeliberationOutcomes = []LinkedDeliberationOutcome{
	LinkedOutcomeRetainedReadError,
	LinkedOutcomeRetainedAmbiguous,
	LinkedOutcomeAlreadyArchived,
	LinkedOutcomeRetainedEngineUnverified,
	LinkedOutcomeRetainedLiveStatus,
	LinkedOutcomeRetainedSharedReference,
	LinkedOutcomeRetainedDescriptionMention,
	LinkedOutcomeArchived,
}

// Link-source kinds recorded for a discovered linked deliberation.
const (
	linkKindSourceDeliberationID = "source_deliberation_id"
	linkKindDescription          = "description"
	linkKindReferences           = "references"
	linkKindDependencies         = "dependencies"
	linkKindParentID             = "parent_id"
)

// DeliberationActionApplyFailed marks an entry whose INV-12 apply step failed after cascade-close.
const DeliberationActionApplyFailed = "apply_failed"

// DeliberationActionNotApplied marks an apply candidate that was skipped because an earlier entry failed to apply.
const DeliberationActionNotApplied = "not_applied_after_failure"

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
	// QualifyingFeatureIDs lists the root feature members whose descendants were walked; populated only when eligible.
	QualifyingFeatureIDs []string `json:"qualifying_feature_ids"`
	// OutOfManifestDescendantIDs lists transitive descendants of qualifying root features outside closure_scope(S).
	OutOfManifestDescendantIDs []string `json:"out_of_manifest_descendant_ids"`
	RecommendedClosurePath     string   `json:"recommended_closure_path"`
	Summary                    string   `json:"summary"`
	Diagnostics                []string `json:"diagnostics"`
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
		"schema_version":                 r.SchemaVersion,
		"shipment_id":                    r.ShipmentID,
		"eligible_for_cascade_ship":      r.EligibleForCascadeShip,
		"reason_code":                    r.ReasonCode,
		"all_reason_codes":               nonNilStrs(r.AllReasonCodes),
		"shipment_location":              r.ShipmentLocation,
		"shipment_status":                r.ShipmentStatus,
		"shipment_archived_status":       sas,
		"manifest_item_ids":              nonNilStrs(r.ManifestItemIDs),
		"members":                        members,
		"unsafe_extra_live_children":     nonNilStrs(r.UnsafeExtraLiveChildren),
		"linked_deliberation_ids":        nonNilStrs(r.LinkedDeliberationIDs),
		"qualifying_feature_ids":         nonNilStrs(r.QualifyingFeatureIDs),
		"out_of_manifest_descendant_ids": nonNilStrs(r.OutOfManifestDescendantIDs),
		"recommended_closure_path":       r.RecommendedClosurePath,
		"summary":                        r.Summary,
		"diagnostics":                    nonNilStrs(r.Diagnostics),
	}
}

// EngineSemanticsSimulation describes the simulated outcome of backlogit_ship_shipment.
type EngineSemanticsSimulation struct {
	ShipmentID           string   `json:"shipment_id"`
	WouldMutateItems     []string `json:"would_mutate_items"`
	InertAlreadyArchived []string `json:"inert_already_archived"`
	// ArchiveResidentDone is the subset of WouldMutateItems already relocated to archive/ with status: done.
	ArchiveResidentDone     []string `json:"archive_resident_done"`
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
		"archive_resident_done":     nonNilStrs(s.ArchiveResidentDone),
		"inert_non_cascade_status":  nonNilStrs(s.InertNonCascadeStatus),
		"ignored_dependency_links":  nonNilStrs(s.IgnoredDependencyLinks),
		"expanded_children_checked": nonNilStrs(s.ExpandedChildrenChecked),
	}
}

// DeliberationDispositionEntry describes one linked deliberation's disposition.
type DeliberationDispositionEntry struct {
	DeliberationID string                    `json:"deliberation_id"`
	Location       string                    `json:"location"`
	CurrentStatus  string                    `json:"current_status"`
	ArchivedStatus *string                   `json:"archived_status"`
	Action         string                    `json:"action"`
	TargetStatus   string                    `json:"target_status"`
	LinkedViaItems []string                  `json:"linked_via_items"`
	LinkSources    []string                  `json:"link_sources"`
	Outcome        LinkedDeliberationOutcome `json:"outcome"`
	ReasonCode     string                    `json:"reason_code"`
	FilePath       string                    `json:"file_path"`
	Reason         string                    `json:"reason"`
	plannedSHA256  string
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
		"link_sources":     nonNilStrs(d.LinkSources),
		"outcome":          string(d.Outcome),
		"reason_code":      d.ReasonCode,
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

// DeliberationIDs returns the sorted IDs of every deliberation in the disposition set.
func (p DispositionPlanResult) DeliberationIDs() []string {
	ids := make([]string, 0, len(p.Entries))
	for _, e := range p.Entries {
		ids = append(ids, e.DeliberationID)
	}
	sort.Strings(ids)
	return ids
}

// HasCorruptOrAmbiguous reports whether any linked deliberation is corrupt or dual-homed, with the offending IDs
// in entry order. A deliberation that is merely missing is not corrupt.
func (r DispositionPlanResult) HasCorruptOrAmbiguous() (bool, []string) {
	var ids []string
	for _, e := range r.Entries {
		if e.Action == "corrupt" || e.Location == "corrupt" || e.Outcome == LinkedOutcomeRetainedAmbiguous {
			ids = append(ids, e.DeliberationID)
		}
	}
	return len(ids) > 0, ids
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
	return parseMarkdownFrontmatterText(string(raw))
}

func parseMarkdownFrontmatterText(text string) (map[string]any, string, error) {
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

	return locateItemAt(location, candidate, itemID)
}

func locateItemAt(location, candidate, itemID string) (string, string, map[string]any) {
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

// deliberationLinkInfo records how a deliberation is linked into a shipment's closure scope.
type deliberationLinkInfo struct {
	ViaItems []string
	Kinds    []string
}

func (i *deliberationLinkInfo) addKind(kind string) {
	for _, k := range i.Kinds {
		if k == kind {
			return
		}
	}
	i.Kinds = append(i.Kinds, kind)
	sort.Strings(i.Kinds)
}

// isWeakOnly reports whether every link source is a prose/reference mention rather than a structured link.
func (i *deliberationLinkInfo) isWeakOnly() bool {
	for _, k := range i.Kinds {
		if k != linkKindDescription && k != linkKindReferences {
			return false
		}
	}
	return len(i.Kinds) > 0
}

// discoverDeliberationLinks scans the shipment and its members across every gsd-defined link source and
// excludes the shipment and every ID in closureScope (H10). bodies maps owner ID to its Markdown body.
func discoverDeliberationLinks(shipmentFM map[string]any, shipmentBody string, memberFMs map[string]map[string]any, bodies map[string]string, closureScope map[string]bool) map[string]*deliberationLinkInfo {
	links := make(map[string]*deliberationLinkInfo)
	shipID := strings.TrimSpace(fmt.Sprintf("%v", shipmentFM["id"]))
	if shipID == "" || shipmentFM["id"] == nil {
		shipID = "shipment"
	}
	excluded := func(id string) bool { return id == shipID || closureScope[id] }
	record := func(dlID, viaID, kind string) {
		if excluded(dlID) {
			return
		}
		info := links[dlID]
		if info == nil {
			info = &deliberationLinkInfo{}
			links[dlID] = info
		}
		info.addKind(kind)
		for _, existing := range info.ViaItems {
			if existing == viaID {
				return
			}
		}
		info.ViaItems = append(info.ViaItems, viaID)
	}
	recordStructured := func(dlID, viaID, kind string) {
		if deliberationIDRe.MatchString(dlID) {
			record(dlID, viaID, kind)
		}
	}
	recordText := func(text, viaID, kind string) {
		for _, m := range deliberationLinkTextRe.FindAllString(text, -1) {
			record(m, viaID, kind)
		}
	}
	inspect := func(fm map[string]any, body, ownerID string) {
		for _, dep := range normalizeStringList(fm["dependencies"]) {
			recordStructured(dep, ownerID, linkKindDependencies)
		}
		if pid, ok := fm["parent_id"].(string); ok && strings.TrimSpace(pid) != "" {
			recordStructured(strings.TrimSpace(pid), ownerID, linkKindParentID)
		}
		if cf, ok := fm["custom_fields"].(map[string]any); ok {
			for _, key := range []string{"deliberation_id", "source_deliberation", "source_deliberation_id", "deliberations", "linked_deliberations"} {
				val := cf[key]
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					recordStructured(strings.TrimSpace(s), ownerID, linkKindSourceDeliberationID)
				} else {
					for _, item := range normalizeStringList(val) {
						recordStructured(item, ownerID, linkKindSourceDeliberationID)
					}
				}
			}
		}
		for _, ref := range normalizeStringList(fm["references"]) {
			recordText(ref, ownerID, linkKindReferences)
		}
		if desc, ok := fm["description"].(string); ok {
			recordText(desc, ownerID, linkKindDescription)
		}
		recordText(body, ownerID, linkKindDescription)
	}

	inspect(shipmentFM, shipmentBody, shipID)
	var mIDs []string
	for id := range memberFMs {
		mIDs = append(mIDs, id)
	}
	sort.Strings(mIDs)
	for _, mID := range mIDs {
		inspect(memberFMs[mID], bodies[mID], mID)
	}
	return links
}

func discoverLinkedDeliberations(shipmentFM map[string]any, memberFMs map[string]map[string]any) map[string][]string {
	scope := make(map[string]bool, len(memberFMs))
	for id := range memberFMs {
		scope[id] = true
	}
	links := make(map[string][]string)
	for dlID, info := range discoverDeliberationLinks(shipmentFM, "", memberFMs, nil, scope) {
		links[dlID] = info.ViaItems
	}
	return links
}

// workspaceChildIndex maps each item ID to its sorted children, unioning explicit `children` lists with
// reverse `parent_id` links from every item file in queue/ and archive/. Torn records contribute a
// best-effort lenient parent_id so they cannot hide from the descendant walk. The second result lists
// item IDs whose file cannot be scanned (symlink/reparse point, directory, or read failure); callers
// must fail closed because such an entry could hide a descendant.
func workspaceChildIndex(storageRoot string) (map[string][]string, []string) {
	var unscannable []string
	index := make(map[string]map[string]bool)
	add := func(parent, child string) {
		if parent == "" || child == "" || parent == child {
			return
		}
		if index[parent] == nil {
			index[parent] = make(map[string]bool)
		}
		index[parent][child] = true
	}
	for _, dir := range []string{"queue", "archive"} {
		entries, err := os.ReadDir(filepath.Join(storageRoot, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
				continue
			}
			id := strings.TrimSuffix(name, ".md")
			path := filepath.Join(storageRoot, dir, name)
			if e.IsDir() || backlogroot.IsSymlinkOrReparsePoint(path) {
				unscannable = append(unscannable, id)
				continue
			}
			fm, _, _ := ParseMarkdownFrontmatter(path)
			if len(fm) > 0 {
				if pid, ok := fm["parent_id"].(string); ok {
					add(strings.TrimSpace(pid), id)
				}
				for _, c := range normalizeStringList(fm["children"]) {
					add(id, c)
				}
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				unscannable = append(unscannable, id)
				continue
			}
			if m := lenientParentIDRe.FindStringSubmatch(string(raw)); m != nil {
				add(m[1], id)
			}
		}
	}
	out := make(map[string][]string, len(index))
	for parent, kids := range index {
		for k := range kids {
			out[parent] = append(out[parent], k)
		}
		sort.Strings(out[parent])
	}
	sort.Strings(unscannable)
	return out, unscannable
}

// isInertArchivedDescendant applies the P-015 INV-6 allowlist: archive/ residency with the exact string status "archived".
func isInertArchivedDescendant(loc string, fm map[string]any) bool {
	if loc != "archive" {
		return false
	}
	status, ok := fm["status"].(string)
	return ok && status == "archived"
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
	shipLoc, shipPath, shipFM := LocateItemFile(root, shipmentID)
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
	memberBodies := make(map[string]string)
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
		loc, memberPath, fm := LocateItemFile(root, itemID)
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
		if _, body, _ := ParseMarkdownFrontmatter(memberPath); body != "" {
			memberBodies[itemID] = body
		}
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

	var shipBody string
	if _, b, _ := ParseMarkdownFrontmatter(shipPath); b != "" {
		shipBody = b
	}
	delibLinks := discoverDeliberationLinks(shipFM, shipBody, memberFMs, memberBodies, closureScopeSet(shipmentID, manifestSet))
	var linkedDelibs []string
	for dlID := range delibLinks {
		linkedDelibs = append(linkedDelibs, dlID)
	}
	sort.Strings(linkedDelibs)

	var rootFeatureIDs []string
	for _, m := range members {
		if m.ArtifactType == "feature" && m.ParentID == nil && m.Location != "missing" && m.Location != "corrupt" {
			rootFeatureIDs = append(rootFeatureIDs, m.ItemID)
		}
	}
	sort.Strings(rootFeatureIDs)
	var outOfManifest []string
	if len(rootFeatureIDs) > 0 {
		childIndex, unscannable := workspaceChildIndex(root)
		for _, id := range unscannable {
			if id == shipmentID {
				continue
			}
			addUnsafe(id)
			addReason("UNSAFE_EXTRA_LIVE_CHILDREN")
			diagnostics = append(diagnostics, fmt.Sprintf(
				"Item file '%s' cannot be scanned (symlink, reparse point, or unreadable); it could hide a descendant of a qualifying root feature, so P-015 INV-6 fails closed.", id))
		}
		visited := make(map[string]bool)
		for _, rootID := range rootFeatureIDs {
			visited[rootID] = true
		}
		var walk func(parentID string)
		walk = func(parentID string) {
			for _, descID := range childIndex[parentID] {
				if visited[descID] {
					continue
				}
				visited[descID] = true
				if !manifestSet[descID] && descID != shipmentID {
					dLoc, _, dFM := LocateItemFile(root, descID)
					if dLoc != "missing" {
						outOfManifest = append(outOfManifest, descID)
						if !isInertArchivedDescendant(dLoc, dFM) {
							addUnsafe(descID)
							addReason("UNSAFE_EXTRA_LIVE_CHILDREN")
							diagnostics = append(diagnostics, fmt.Sprintf(
								"Out-of-manifest descendant '%s' under '%s' is not inert (location=%s, status=%v); P-015 INV-6 requires archive/ residency with status \"archived\".",
								descID, parentID, dLoc, dFM["status"]))
						}
					}
				}
				walk(descID)
			}
		}
		for _, rootID := range rootFeatureIDs {
			walk(rootID)
		}
		sort.Strings(outOfManifest)
	}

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

	var qualifying []string
	if eligible {
		qualifying = rootFeatureIDs
	}

	return CascadeEligibilityResult{
		SchemaVersion:              ClassifierSchemaVersion,
		ShipmentID:                 shipmentID,
		EligibleForCascadeShip:     eligible,
		ReasonCode:                 winningReason,
		AllReasonCodes:             reasonCodes,
		ShipmentLocation:           shipLoc,
		ShipmentStatus:             shipStatus,
		ShipmentArchivedStatus:     shipArchStatus,
		ManifestItemIDs:            manifestIDs,
		Members:                    members,
		UnsafeExtraLiveChildren:    unsafeExtraLiveChildren,
		LinkedDeliberationIDs:      linkedDelibs,
		QualifyingFeatureIDs:       qualifying,
		OutOfManifestDescendantIDs: outOfManifest,
		RecommendedClosurePath:     recommendedPath,
		Summary:                    summary,
		Diagnostics:                diagnostics,
	}
}

func closureScopeSet(shipmentID string, manifestSet map[string]bool) map[string]bool {
	scope := make(map[string]bool, len(manifestSet)+1)
	for id := range manifestSet {
		scope[id] = true
	}
	scope[shipmentID] = true
	return scope
}

// SimulateCascadeShipSemantics simulates what backlogit_ship_shipment would mutate vs ignore for shipmentID.
func SimulateCascadeShipSemantics(workspace, shipmentID string, storageRoot string) EngineSemanticsSimulation {
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	_, _, shipFM := LocateItemFile(root, shipmentID)
	manifestIDs := extractShipmentManifestIDs(shipFM)

	var wouldMutate, inertArchived, archiveResidentDone, inertNonCascade, ignoredDeps, expandedChildren []string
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
		if loc == "archive" && status == "done" {
			// Relocated by `backlogit move --status done` but not yet status: archived; the cascade archives it.
			wouldMutate = append(wouldMutate, itemID)
			archiveResidentDone = append(archiveResidentDone, itemID)
		} else if loc == "archive" {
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
		ArchiveResidentDone:     archiveResidentDone,
		InertNonCascadeStatus:   inertNonCascade,
		IgnoredDependencyLinks:  ignoredDeps,
		ExpandedChildrenChecked: expandedChildren,
	}
}

// ComputeLinkedDeliberationDisposition plans the INV-12 disposition of every deliberation linked to shipmentID.
// engineVerdict "" skips the engine guard; any value other than "VERIFIED" retains every candidate.
func ComputeLinkedDeliberationDisposition(workspace, shipmentID, engineVerdict, storageRoot string) DispositionPlanResult {
	return computeLinkedDeliberationDisposition(workspace, shipmentID, engineVerdict, "Harvested", storageRoot)
}

// PlanLinkedDeliberationDispositions builds an explicit disposition plan for all *-DL deliberations linked to shipmentID.
func PlanLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus string, storageRoot string) (DispositionPlanResult, error) {
	if targetTerminalStatus == "" {
		targetTerminalStatus = "Harvested"
	}
	if !TerminalDeliberationStatuses[targetTerminalStatus] {
		switch targetTerminalStatus {
		case "done", "accepted", "rejected", "abandoned":
		default:
			return DispositionPlanResult{}, fmt.Errorf("invalid target_terminal_status %q", targetTerminalStatus)
		}
	}
	return computeLinkedDeliberationDisposition(workspace, shipmentID, "", targetTerminalStatus, storageRoot), nil
}

func computeLinkedDeliberationDisposition(workspace, shipmentID, engineVerdict, targetTerminalStatus, storageRoot string) DispositionPlanResult {
	root := storageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(workspace, nil)
	}
	shipLoc, shipPath, shipFM := LocateItemFile(root, shipmentID)
	if shipLoc == "missing" {
		return DispositionPlanResult{
			SchemaVersion: DispositionSchemaVersion,
			ShipmentID:    shipmentID,
			DryRun:        true,
		}
	}
	manifestIDs := extractShipmentManifestIDs(shipFM)
	manifestSet := make(map[string]bool, len(manifestIDs))
	memberFMs := make(map[string]map[string]any)
	memberBodies := make(map[string]string)
	for _, itemID := range manifestIDs {
		manifestSet[itemID] = true
		loc, mPath, fm := LocateItemFile(root, itemID)
		if loc != "missing" {
			memberFMs[itemID] = fm
			if _, body, _ := ParseMarkdownFrontmatter(mPath); body != "" {
				memberBodies[itemID] = body
			}
		}
	}
	_, shipBody, _ := ParseMarkdownFrontmatter(shipPath)
	scope := closureScopeSet(shipmentID, manifestSet)
	delibLinks := discoverDeliberationLinks(shipFM, shipBody, memberFMs, memberBodies, scope)
	var dlIDs []string
	for dlID := range delibLinks {
		dlIDs = append(dlIDs, dlID)
	}
	sort.Strings(dlIDs)

	refs := &sharedReferenceScanner{root: root, scope: scope}
	var entries []DeliberationDispositionEntry
	noopCount := 0
	missingCount := 0

	for _, dlID := range dlIDs {
		viaItems := delibLinks[dlID].ViaItems
		linkSources := delibLinks[dlID].Kinds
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
				LinkSources:    linkSources,
				Outcome:        LinkedOutcomeRetainedReadError,
				ReasonCode:     "linked_deliberation_missing",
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
			outcome, code := LinkedOutcomeRetainedReadError, "retained_read_error"
			if dualHomed(root, dlID) {
				outcome, code = LinkedOutcomeRetainedAmbiguous, "retained_ambiguous"
			}
			entries = append(entries, DeliberationDispositionEntry{
				DeliberationID: dlID,
				Location:       "corrupt",
				CurrentStatus:  "corrupt",
				Action:         "corrupt",
				TargetStatus:   targetTerminalStatus,
				LinkedViaItems: viaItems,
				LinkSources:    linkSources,
				Outcome:        outcome,
				ReasonCode:     code,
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

		entry := DeliberationDispositionEntry{
			DeliberationID: dlID,
			Location:       loc,
			CurrentStatus:  curStatus,
			ArchivedStatus: archStatus,
			TargetStatus:   targetTerminalStatus,
			LinkedViaItems: viaItems,
			LinkSources:    linkSources,
			FilePath:       fpath,
			plannedSHA256:  sha256File(fpath),
		}
		retain := func(outcome LinkedDeliberationOutcome, code, reason string) {
			entry.Action = "retained"
			entry.Outcome = outcome
			entry.ReasonCode = code
			entry.Reason = reason
			entries = append(entries, entry)
		}

		rawStatus, statusIsString := fm["status"].(string)
		switch {
		case loc == "archive" && rawStatus == "archived" &&
			!TerminalDeliberationStatuses[targetTerminalStatus] &&
			(archStatus == nil || *archStatus != targetTerminalStatus):
			entry.Action = "repair_archived_metadata"
			entry.Outcome = LinkedOutcomeArchived
			entry.ReasonCode = "archived_metadata_reconciled"
			entry.Reason = fmt.Sprintf("reconcile archived status for deliberation %s linked to shipment %s", dlID, shipmentID)
			entries = append(entries, entry)
		case loc == "archive" && statusIsString && rawStatus == "archived":
			noopCount++
			entry.TargetStatus = curStatus
			if archStatus != nil && *archStatus != "" {
				entry.TargetStatus = *archStatus
			}
			entry.Action = "noop_already_archived"
			entry.Outcome = LinkedOutcomeAlreadyArchived
			entry.ReasonCode = "already_archived"
			entry.Reason = fmt.Sprintf("Deliberation '%s' is already archived (status=\"archived\").", dlID)
			entries = append(entries, entry)
		case loc == "archive":
			retain(LinkedOutcomeRetainedLiveStatus, "archive_resident_status_not_archived",
				fmt.Sprintf("Deliberation '%s' is in archive/ but its status is %v, not \"archived\"; retained for operator review.", dlID, fm["status"]))
		case engineVerdict != "" && engineVerdict != "VERIFIED":
			retain(LinkedOutcomeRetainedEngineUnverified, "retained_engine_unverified",
				fmt.Sprintf("Engine semantics are %s; deliberation '%s' is retained.", engineVerdict, dlID))
		case !statusIsString || !NonLiveDeliberationStatusAllowlist[rawStatus]:
			code := "unknown_or_invalid_status"
			if statusIsString && liveDeliberationStatuses[rawStatus] {
				code = "retained_live_status"
			}
			retain(LinkedOutcomeRetainedLiveStatus, code,
				fmt.Sprintf("Deliberation '%s' has status %v, which is not on the non-live allowlist; retained.", dlID, fm["status"]))
		case hasSourceStashLink(fm):
			retain(LinkedOutcomeRetainedSharedReference, "retained_source_stash_link",
				fmt.Sprintf("Deliberation '%s' carries custom_fields.source_stash_id; retained.", dlID))
		case refs.referencedBy(dlID) != "":
			retain(LinkedOutcomeRetainedSharedReference, "retained_shared_reference",
				fmt.Sprintf("Deliberation '%s' is still referenced by %s outside closure_scope(S); retained.", dlID, refs.referencedBy(dlID)))
		case refs.scanIncomplete():
			retain(LinkedOutcomeRetainedSharedReference, "shared_reference_scan_incomplete",
				fmt.Sprintf("Deliberation '%s' cannot be proven unreferenced because the shared-reference scan could not read every item or stash source; retained.", dlID))
		case delibLinks[dlID].isWeakOnly():
			retain(LinkedOutcomeRetainedDescriptionMention, "retained_description_mention",
				fmt.Sprintf("Deliberation '%s' is only mentioned in description/references (%v), not linked via source_deliberation_id; retained.", dlID, linkSources))
		default:
			effTarget := targetTerminalStatus
			if TerminalDeliberationStatuses[effTarget] && TerminalDeliberationStatuses[curStatus] {
				effTarget = curStatus
			}
			entry.Action = "transition_and_archive"
			entry.TargetStatus = effTarget
			entry.Outcome = LinkedOutcomeArchived
			entry.ReasonCode = "archived"
			entry.Reason = fmt.Sprintf("Deliberation '%s' is in queue/ (status=%q); the flat engine cascade leaves it untouched, so explicit transition to %q and archive is required.", dlID, curStatus, effTarget)
			entries = append(entries, entry)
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
	}
}

func hasSourceStashLink(fm map[string]any) bool {
	cf, ok := fm["custom_fields"].(map[string]any)
	if !ok || cf["source_stash_id"] == nil {
		return false
	}
	return strings.TrimSpace(fmt.Sprintf("%v", cf["source_stash_id"])) != ""
}

// dualHomed reports whether itemID exists in both queue/ and archive/.
func dualHomed(root, itemID string) bool {
	_, qErr := os.Lstat(filepath.Join(root, "queue", itemID+".md"))
	_, aErr := os.Lstat(filepath.Join(root, "archive", itemID+".md"))
	return qErr == nil && aErr == nil
}

// sharedReferenceScanner finds live backlog items and active stash entries outside closure_scope(S) that mention a deliberation ID.
type sharedReferenceScanner struct {
	root       string
	scope      map[string]bool
	loaded     bool
	loadErr    error
	incomplete bool
	sources    []sharedReferenceSource
}

type sharedReferenceSource struct {
	label string
	id    string
	ref   string
	text  string
}

func (s *sharedReferenceScanner) load() {
	_ = s.loadContext(context.Background())
}

// loadContext reads every source once; a canceled context stops the scan and leaves the result incomplete.
func (s *sharedReferenceScanner) loadContext(ctx context.Context) error {
	if s.loaded {
		return nil
	}
	s.loaded = true
	s.loadErr = s.readSources(ctx)
	if s.loadErr != nil {
		s.incomplete = true
	}
	return s.loadErr
}

func (s *sharedReferenceScanner) readSources(ctx context.Context) error {
	// An item is closed by its declared status, never by its directory: a file relocated to archive/ that still
	// declares an open status remains a live referrer.
	for _, dir := range []string{"queue", "archive"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		dirPath := filepath.Join(s.root, dir)
		entries, err := os.ReadDir(dirPath)
		if err != nil {
			_, statErr := os.Stat(dirPath)
			if statErr == nil || !os.IsNotExist(statErr) {
				s.incomplete = true
			}
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
				continue
			}
			id := strings.TrimSuffix(name, ".md")
			path := filepath.Join(s.root, dir, name)
			if s.scope[id] {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if e.IsDir() || backlogroot.IsSymlinkOrReparsePoint(path) {
				s.incomplete = true
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				s.incomplete = true
				continue
			}
			text := string(raw)
			fm, _, _ := ParseMarkdownFrontmatter(path)
			if fm["status"] == "archived" || (fm["artifact_type"] == "shipment" && fm["status"] == "shipped") {
				continue
			}
			s.sources = append(s.sources, sharedReferenceSource{label: "live item " + id, id: id, ref: id, text: text})
		}
	}
	raw, err := os.ReadFile(filepath.Join(s.root, "stash.jsonl"))
	if err != nil {
		if !os.IsNotExist(err) {
			s.incomplete = true
		}
		return nil
	}
	for i, line := range strings.Split(string(raw), "\n") {
		if err := ctx.Err(); err != nil {
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec map[string]any
		ref := fmt.Sprintf("stash-line-%d", i+1)
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			s.incomplete = true
		} else {
			if state, ok := rec["state"].(string); ok && state != "" && state != "active" {
				continue
			}
			for _, key := range []string{"id", "stash_id"} {
				if id, ok := rec[key].(string); ok && id != "" {
					ref = "stash:" + id
					break
				}
			}
		}
		s.sources = append(s.sources, sharedReferenceSource{label: fmt.Sprintf("active stash entry (line %d)", i+1), ref: ref, text: line})
	}
	return nil
}

// scanIncomplete reports whether any item file or the stash could not be read, so absence of a reference is unproven.
func (s *sharedReferenceScanner) scanIncomplete() bool {
	s.load()
	return s.incomplete
}

// referencedBy returns a description of the first outside source mentioning dlID, or "".
func (s *sharedReferenceScanner) referencedBy(dlID string) string {
	s.load()
	re := regexp.MustCompile(`(?:^|[^\w.-])` + regexp.QuoteMeta(dlID) + `(?:$|[^\w-])`)
	for _, src := range s.sources {
		if src.id == dlID {
			continue
		}
		if re.MatchString(src.text) {
			return src.label
		}
	}
	return ""
}

// DeliberationReferrerIndex answers "which live sources mention this deliberation" for any number of
// deliberations after one read of the backlog items and the stash.
type DeliberationReferrerIndex struct {
	scanner *sharedReferenceScanner
	byID    map[string][]string
}

var deliberationMentionRe = regexp.MustCompile(`\d+(?:\.\d+)*-DL`)

func isDeliberationIDByte(b byte, allowDot bool) bool {
	return b == '_' || b == '-' || (allowDot && b == '.') || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// NewDeliberationReferrerIndex reads every live source once and indexes the deliberation IDs they mention,
// excluding closure_scope(shipmentID). A canceled context stops the read and returns its error.
func NewDeliberationReferrerIndex(ctx context.Context, root, shipmentID string) (*DeliberationReferrerIndex, error) {
	_, _, shipment := LocateItemFile(root, shipmentID)
	manifestSet := map[string]bool{}
	for _, id := range extractShipmentManifestIDs(shipment) {
		manifestSet[id] = true
	}
	scanner := &sharedReferenceScanner{root: root, scope: closureScopeSet(shipmentID, manifestSet)}
	if err := scanner.loadContext(ctx); err != nil {
		return nil, err
	}
	byID := map[string][]string{}
	for _, src := range scanner.sources {
		seen := map[string]bool{}
		for _, loc := range deliberationMentionRe.FindAllStringIndex(src.text, -1) {
			token := src.text[loc[0]:loc[1]]
			if (loc[0] > 0 && isDeliberationIDByte(src.text[loc[0]-1], true)) ||
				(loc[1] < len(src.text) && isDeliberationIDByte(src.text[loc[1]], false)) ||
				src.id == token || seen[token] {
				continue
			}
			seen[token] = true
			byID[token] = append(byID[token], src.ref)
		}
	}
	return &DeliberationReferrerIndex{scanner: scanner, byID: byID}, nil
}

// Referrers returns the sorted IDs of the live items and active stash entries that mention dlID, and whether
// the scan read every source.
func (x *DeliberationReferrerIndex) Referrers(dlID string) ([]string, bool) {
	ids := []string{}
	if deliberationIDRe.MatchString(dlID) {
		ids = append(ids, x.byID[dlID]...)
	} else {
		re := regexp.MustCompile(`(?:^|[^\w.-])` + regexp.QuoteMeta(dlID) + `(?:$|[^\w-])`)
		for _, src := range x.scanner.sources {
			if src.id != dlID && re.MatchString(src.text) {
				ids = append(ids, src.ref)
			}
		}
	}
	sort.Strings(ids)
	return ids, !x.scanner.incomplete
}

// LiveDeliberationReferrers returns the sorted IDs of the live items and active stash entries outside
// closure_scope(shipmentID) that mention dlID, and whether the scan read every source.
func LiveDeliberationReferrers(root, shipmentID, dlID string) ([]string, bool) {
	index, err := newLiveDeliberationReferrerIndex(context.Background(), root, shipmentID)
	if err != nil || index == nil {
		return []string{}, false
	}
	return index.Referrers(dlID)
}

var newLiveDeliberationReferrerIndex = NewDeliberationReferrerIndex

// Filesystem seams for ApplyLinkedDeliberationDispositions so tests can inject os.Stat/os.Remove failures
// platform-neutrally.
var (
	deliberationStatFunc           = os.Stat
	deliberationRemoveFunc         = os.Remove
	deliberationRollbackRemoveFunc = os.Remove
)

// ApplyLinkedDeliberationDispositions plans and optionally applies linked-deliberation dispositions.
func ApplyLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus string, dryRun bool, storageRoot string) (DispositionPlanResult, error) {
	raw, _, configErr := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), 1<<20)
	var config struct {
		Backlog struct {
			Tool      string `yaml:"tool"`
			Directory string `yaml:"directory"`
		} `yaml:"backlog"`
	}
	if configErr == nil {
		if err := yaml.Unmarshal(raw, &config); err != nil {
			return DispositionPlanResult{}, fmt.Errorf("parse backlog adapter config: %w", err)
		}
	} else if !os.IsNotExist(configErr) {
		return DispositionPlanResult{}, fmt.Errorf("read backlog adapter config: %w", configErr)
	}
	tool, directory := config.Backlog.Tool, config.Backlog.Directory
	if raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), 1<<20); err == nil {
		var registry struct {
			Tool      string `yaml:"tool_name"`
			Directory string `yaml:"directory"`
		}
		if err := yaml.Unmarshal(raw, &registry); err != nil {
			return DispositionPlanResult{}, fmt.Errorf("parse backlog registry: %w", err)
		}
		if tool != "" && registry.Tool != tool {
			return DispositionPlanResult{}, fmt.Errorf("backlog config and registry disagree; refusing direct deliberation dispositions")
		}
		tool = registry.Tool
		if registry.Directory != "" {
			directory = registry.Directory
		}
	} else if !os.IsNotExist(err) {
		return DispositionPlanResult{}, fmt.Errorf("read backlog registry: %w", err)
	}
	var root string
	switch tool {
	case "none", "manual", "backlog-md":
		if targetTerminalStatus != "" && !TerminalDeliberationStatuses[targetTerminalStatus] {
			return DispositionPlanResult{}, fmt.Errorf("native Backlogit disposition target %q requires the Backlogit adapter", targetTerminalStatus)
		}
		root = storageRoot
		if root == "" {
			root = directory
		}
		if root == "" {
			// Legacy file-only fixtures follow the former default storage names.
			var err error
			root, err = backlogroot.Resolve(workspace, nil)
			if err != nil {
				return DispositionPlanResult{}, err
			}
			root, err = filepath.Abs(root)
			if err != nil {
				return DispositionPlanResult{}, err
			}
		}
		var err error
		root, err = safefs.ResolveContainedPath(workspace, root)
		if err != nil {
			return DispositionPlanResult{}, fmt.Errorf("resolve file-only disposition root: %w", err)
		}
		workspaceRoot, err := safefs.ResolveContainedPath(workspace, ".")
		if err != nil || root == workspaceRoot {
			return DispositionPlanResult{}, fmt.Errorf("file-only disposition root must be a contained subdirectory")
		}
	case "", "backlogit":
		var err error
		root, err = backlogroot.Resolve(workspace, nil)
		if err != nil {
			return DispositionPlanResult{}, err
		}
		if storageRoot != "" {
			supplied, err := filepath.Abs(storageRoot)
			if err != nil {
				return DispositionPlanResult{}, err
			}
			owned, err := filepath.Abs(root)
			if err != nil || supplied != owned {
				return DispositionPlanResult{}, fmt.Errorf("disposition storage root must match the resolved workspace backlog root")
			}
		}
	default:
		return DispositionPlanResult{}, fmt.Errorf("unsupported backlog tool %q for linked deliberation dispositions", tool)
	}
	plan, err := PlanLinkedDeliberationDispositions(workspace, shipmentID, targetTerminalStatus, root)
	if err != nil || dryRun {
		return plan, err
	}
	if tool == "manual" || tool == "none" || tool == "backlog-md" {
		return applyFileDeliberationPlan(root, plan)
	}
	binary, err := backlogexec.ResolveWorkspaceBacklogit(workspace)
	if err != nil {
		return DispositionPlanResult{}, fmt.Errorf("resolve Backlogit for linked deliberations: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return ApplyBacklogitDeliberationPlan(ctx, workspace, root, binary.Path, plan, procexec.ExecFixedArgv)
}

// ApplyBacklogitDeliberationPlan gives a pinned Backlogit executable exclusive
// ownership of the planned transitions and verifies each archived result.
func ApplyBacklogitDeliberationPlan(ctx context.Context, workspace, root, binary string, plan DispositionPlanResult, run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error)) (DispositionPlanResult, error) {
	plan.DryRun = false
	for i, entry := range plan.Entries {
		fail := func(err error) (DispositionPlanResult, error) {
			if deliberationIDRe.MatchString(entry.DeliberationID) {
				location, file, fm := LocateItemFile(root, entry.DeliberationID)
				entry.Location, entry.FilePath = location, file
				entry.CurrentStatus, _ = fm["status"].(string)
				entry.ArchivedStatus = nil
				if status, ok := fm["archived_status"].(string); ok {
					entry.ArchivedStatus = &status
				}
				err = fmt.Errorf("%w; Backlogit reports %s in %s with status %q; inspect the item before retrying",
					err, entry.DeliberationID, location, entry.CurrentStatus)
			}
			entry.Action, entry.Outcome, entry.ReasonCode = DeliberationActionApplyFailed, LinkedOutcomeRetainedReadError, "apply_failed"
			entry.Reason = err.Error()
			plan.Entries[i] = entry
			for j := i + 1; j < len(plan.Entries); j++ {
				next := &plan.Entries[j]
				if next.Action == "transition_and_archive" || next.Action == "repair_archived_metadata" {
					next.Action, next.Outcome, next.ReasonCode = DeliberationActionNotApplied, LinkedOutcomeRetainedReadError, "not_applied_after_failure"
					next.Reason = fmt.Sprintf("earlier disposition for %s failed", entry.DeliberationID)
				}
			}
			return plan, err
		}
		var commands [][]string
		retain := func(outcome LinkedDeliberationOutcome, reasonCode, reason string) {
			entry.Action, entry.Outcome, entry.ReasonCode, entry.Reason = "retained", outcome, reasonCode, reason
			plan.Entries[i] = entry
		}
		if entry.Action != "transition_and_archive" && entry.Action != "repair_archived_metadata" {
			continue
		}
		if !deliberationIDRe.MatchString(entry.DeliberationID) {
			return fail(fmt.Errorf("invalid linked deliberation ID %q", entry.DeliberationID))
		}
		if plan.ShipmentID != "" {
			_, _, shipment := LocateItemFile(root, plan.ShipmentID)
			members := extractShipmentManifestIDs(shipment)
			explicit := false
			for _, id := range members {
				_, _, metadata := LocateItemFile(root, id)
				fields, _ := metadata["custom_fields"].(map[string]any)
				if fields["source_deliberation_id"] == entry.DeliberationID {
					explicit = true
					break
				}
				for _, id := range normalizeStringList(fields["source_deliberation_id"]) {
					explicit = explicit || id == entry.DeliberationID
				}
			}
			if !explicit {
				retain(LinkedOutcomeRetainedDescriptionMention, "retained_no_manifest_provenance", "no explicit shipment member names this source_deliberation_id")
				continue
			}
			location, file, metadata := LocateItemFile(root, entry.DeliberationID)
			status, _ := metadata["status"].(string)
			beforeArchived, hasArchived := metadata["archived_status"].(string)
			if entry.plannedSHA256 == "" || sha256File(file) != entry.plannedSHA256 ||
				location != entry.Location || status != entry.CurrentStatus ||
				hasArchived != (entry.ArchivedStatus != nil) || (hasArchived && beforeArchived != *entry.ArchivedStatus) {
				return fail(fmt.Errorf("deliberation state changed since planning: %s", entry.DeliberationID))
			}
			manifestSet := make(map[string]bool, len(members))
			for _, id := range members {
				manifestSet[id] = true
			}
			refs := &sharedReferenceScanner{root: root, scope: closureScopeSet(plan.ShipmentID, manifestSet)}
			if hasSourceStashLink(metadata) || refs.referencedBy(entry.DeliberationID) != "" || refs.scanIncomplete() {
				retain(LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "source stash or live work still refers to the deliberation, or references could not be verified")
				continue
			}
			if status == "Deferred" || status == "Superseded" || entry.TargetStatus == "Deferred" || entry.TargetStatus == "Superseded" {
				retain(LinkedOutcomeRetainedLiveStatus, "retained_unmapped_legacy_status", "legacy disposition has no lossless Backlogit terminal mapping")
				continue
			}
			query := "SELECT count(*) AS active_links FROM stash_links JOIN stash_entries USING (stash_id) WHERE item_id = '" +
				entry.DeliberationID + "' AND state = 'active'"
			check, err := run(ctx, procexec.ExecSpec{
				Allowlist: []string{binary}, Argv: []string{binary, "--cwd", workspace, "--no-update-check", "--log-level", "error", "query", query},
				Dir: workspace, WorkspaceRoot: workspace, Env: SanitizedGitEnv(), MaxOutputBytes: 1 << 20,
			})
			var rows []struct {
				ActiveLinks *int `json:"active_links"`
			}
			if err != nil || check.ExitCode != 0 || json.Unmarshal(check.Stdout, &rows) != nil ||
				len(rows) != 1 || rows[0].ActiveLinks == nil || *rows[0].ActiveLinks != 0 {
				retain(LinkedOutcomeRetainedSharedReference, "retained_active_stash_links", "Backlogit reports active stash links or could not verify their absence")
				continue
			}
		}
		switch entry.Action {
		case "transition_and_archive":
			entry.TargetStatus = nativeDispositionTarget(entry)
			if entry.CurrentStatus == "queued" {
				// Backlogit's transition graph requires activation before completion.
				commands = append(commands, []string{"move", entry.DeliberationID, "--status", "active"})
			}
			if entry.CurrentStatus != entry.TargetStatus {
				commands = append(commands, []string{"move", entry.DeliberationID, "--status", entry.TargetStatus})
			}
			commands = append(commands, []string{"archive", entry.DeliberationID})
		case "repair_archived_metadata":
			commands = [][]string{{"reconcile", entry.DeliberationID, "--target-status", entry.TargetStatus, "--actor", "ship", "--reason", entry.Reason}}
		default:
			continue
		}
		for _, command := range commands {
			var before map[string]any
			var body, beforeLocation string
			var stash [][]byte
			if plan.ShipmentID != "" && (command[0] == "archive" || command[0] == "reconcile") {
				var file string
				beforeLocation, file, before = LocateItemFile(root, entry.DeliberationID)
				if beforeLocation != "queue" && beforeLocation != "archive" {
					return fail(fmt.Errorf("deliberation %s disappeared before %s", entry.DeliberationID, command[0]))
				}
				var err error
				_, body, err = ParseMarkdownFrontmatter(file)
				if err != nil {
					return fail(err)
				}
				stash, err = dispositionStashBytes(root)
				if err != nil {
					return fail(err)
				}
			}
			argv := append([]string{binary, "--cwd", workspace, "--no-update-check"}, command...)
			result, err := run(ctx, procexec.ExecSpec{
				Allowlist: []string{binary}, Argv: argv, Dir: workspace, WorkspaceRoot: workspace,
				Env: SanitizedGitEnv(), MaxOutputBytes: 1 << 20,
			})
			if err != nil {
				return fail(fmt.Errorf("backlogit %s %s: %w", command[0], entry.DeliberationID, err))
			}
			if result.ExitCode != 0 {
				diagnostic := strings.TrimSpace(string(result.Stderr))
				if diagnostic == "" {
					diagnostic = strings.TrimSpace(string(result.Stdout))
				}
				return fail(fmt.Errorf("backlogit %s %s exited %d: %.1000s", command[0], entry.DeliberationID, result.ExitCode, diagnostic))
			}
			if before != nil {
				afterStash, err := dispositionStashBytes(root)
				if err != nil || !reflect.DeepEqual(stash, afterStash) {
					return fail(fmt.Errorf("stash changed or could not be verified after Backlogit %s for %s", command[0], entry.DeliberationID))
				}
				_, file, after := LocateItemFile(root, entry.DeliberationID)
				_, afterBody, err := ParseMarkdownFrontmatter(file)
				wantArchivedFrom, _ := before["archived_from"].(string)
				if command[0] == "archive" {
					wantArchivedFrom = nativeDispositionQueuePath(root, entry.DeliberationID)
				}
				actualArchivedFrom, _ := after["archived_from"].(string)
				beforeFields, afterFields := dispositionStableFields(before), dispositionStableFields(after)
				if command[0] == "reconcile" {
					beforeFields, afterFields = dispositionReconcileFields(before), dispositionReconcileFields(after)
				}
				if err != nil || afterBody != body || normalizeNativeProvenance(actualArchivedFrom) != normalizeNativeProvenance(wantArchivedFrom) ||
					!reflect.DeepEqual(beforeFields, afterFields) {
					return fail(fmt.Errorf("Backlogit %s changed deliberation body, metadata, or archive provenance for %s", command[0], entry.DeliberationID))
				}
			}
		}
		location, file, fm := LocateItemFile(root, entry.DeliberationID)
		if location != "archive" || fm["status"] != "archived" || fm["archived_status"] != entry.TargetStatus {
			return fail(fmt.Errorf("backlogit did not archive %s with archived_status %q (location=%s, status=%v, archived_status=%v)", entry.DeliberationID, entry.TargetStatus, location, fm["status"], fm["archived_status"]))
		}
		entry.Location, entry.FilePath, entry.CurrentStatus = location, file, "archived"
		entry.ArchivedStatus = &entry.TargetStatus
		entry.Action = "applied_" + entry.Action
		plan.Entries[i] = entry
		plan.AppliedCount++
	}
	return plan, nil
}

func dispositionStashBytes(root string) ([][]byte, error) {
	var snapshots [][]byte
	for _, rel := range []string{"stash.jsonl", "archive/stash.jsonl"} {
		raw, _, err := safefs.ReadContainedReviewFile(root, rel, 16<<20)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("read stash snapshot %s: %w", rel, err)
		}
		snapshots = append(snapshots, raw)
	}
	return snapshots, nil
}

func dispositionStableFields(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		switch k {
		case "status", "archived_status", "archived_from", "archived_at", "updated_at":
		default:
			out[k] = v
		}
	}
	artifactschema.DropDefault(out)
	return out
}

func dispositionReconcileFields(fields map[string]any) map[string]any {
	out := dispositionStableFields(fields)
	if custom, ok := out["custom_fields"].(map[string]any); ok {
		stable := make(map[string]any, len(custom))
		for key, value := range custom {
			switch key {
			case "reconciled_at", "reconciliation_reason", "reconciliation_actor", "original_archived_status", "reconciliation_idempotency_key":
			default:
				stable[key] = value
			}
		}
		if len(stable) == 0 {
			delete(out, "custom_fields")
		} else {
			out["custom_fields"] = stable
		}
	}
	return out
}

func applyFileDeliberationPlan(root string, plan DispositionPlanResult) (DispositionPlanResult, error) {
	archiveDir := filepath.Join(root, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return DispositionPlanResult{}, err
	}
	nowUTC := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	var updatedEntries []DeliberationDispositionEntry
	appliedCount := 0

	recordApplyFailed := func(entry DeliberationDispositionEntry, reason string) DeliberationDispositionEntry {
		entry.Action = DeliberationActionApplyFailed
		entry.Outcome = LinkedOutcomeRetainedReadError
		entry.ReasonCode = "apply_failed"
		entry.Reason = reason
		return entry
	}

	// After the first failed apply, remaining entries are never mutated; apply candidates among them are
	// reported as not applied rather than keeping their planned archived outcome.
	stopped := false
	failedID := ""
	fail := func(entry DeliberationDispositionEntry, reason string) {
		updatedEntries = append(updatedEntries, recordApplyFailed(entry, reason))
		stopped = true
		failedID = entry.DeliberationID
	}

	for _, entry := range plan.Entries {
		isCandidate := entry.Action == "transition_and_archive" || entry.Action == "repair_archived_metadata"
		if stopped && isCandidate {
			entry.Action = DeliberationActionNotApplied
			entry.Outcome = LinkedOutcomeRetainedReadError
			entry.ReasonCode = "not_applied_after_failure"
			entry.Reason = fmt.Sprintf("not applied: an earlier deliberation %s failed to apply and the apply step stopped", failedID)
			updatedEntries = append(updatedEntries, entry)
			continue
		}
		if stopped || !isCandidate {
			updatedEntries = append(updatedEntries, entry)
			continue
		}
		srcPath := entry.FilePath
		if _, err := deliberationStatFunc(srcPath); err != nil {
			fail(entry, fmt.Sprintf("cannot stat deliberation source %s: %v", srcPath, err))
			continue
		}
		fm, body, err := ParseMarkdownFrontmatter(srcPath)
		if err != nil {
			fail(entry, fmt.Sprintf("cannot parse deliberation source %s: %v", srcPath, err))
			continue
		}
		// ParseMarkdownFrontmatter reports unreadable files and malformed frontmatter as an empty map, not an error.
		if len(fm) == 0 {
			fail(entry, fmt.Sprintf("deliberation source %s is unreadable or has empty or malformed frontmatter", srcPath))
			continue
		}
		fm["status"] = entry.TargetStatus
		fm["archived_from"] = entry.Location
		fm["archived_status"] = entry.TargetStatus
		fm["updated_at"] = nowUTC

		destPath := filepath.Join(archiveDir, entry.DeliberationID+".md")
		yamlBytes, err := yaml.Marshal(fm)
		if err != nil {
			fail(entry, err.Error())
			continue
		}
		rendered := fmt.Sprintf("---\n%s---\n%s", strings.TrimSpace(string(yamlBytes))+"\n", body)
		tmpDest := filepath.Join(archiveDir, fmt.Sprintf(".%s.tmp.%d", entry.DeliberationID, os.Getpid()))
		if err := os.WriteFile(tmpDest, []byte(rendered), 0o644); err != nil {
			_ = os.Remove(tmpDest)
			fail(entry, err.Error())
			continue
		}
		if err := os.Rename(tmpDest, destPath); err != nil {
			_ = os.Remove(tmpDest)
			fail(entry, err.Error())
			continue
		}
		if srcPath != destPath {
			if rmErr := deliberationRemoveFunc(srcPath); rmErr != nil {
				// Roll back the archive copy so the deliberation is never left dual-homed.
				if rbErr := deliberationRollbackRemoveFunc(destPath); rbErr != nil {
					failed := recordApplyFailed(entry, fmt.Sprintf("failed to remove queue source %s after archive write: %v; rollback removal of archive copy %s also failed: %v; both copies remain and need manual reconciliation", srcPath, rmErr, destPath, rbErr))
					failed.Outcome = LinkedOutcomeRetainedAmbiguous
					failed.ReasonCode = "apply_failed_dual_homed"
					updatedEntries = append(updatedEntries, failed)
					stopped = true
					failedID = entry.DeliberationID
					continue
				}
				fail(entry, fmt.Sprintf("failed to remove queue source %s after archive write: %v", srcPath, rmErr))
				continue
			}
		}
		appliedCount++
		ts := entry.TargetStatus
		outcome, reasonCode := entry.Outcome, entry.ReasonCode
		if outcome == "" {
			outcome = LinkedOutcomeArchived
		}
		if reasonCode == "" {
			reasonCode = "archived"
		}
		updatedEntries = append(updatedEntries, DeliberationDispositionEntry{
			DeliberationID: entry.DeliberationID,
			Location:       "archive",
			CurrentStatus:  entry.TargetStatus,
			ArchivedStatus: &ts,
			Action:         "applied_" + entry.Action,
			TargetStatus:   entry.TargetStatus,
			LinkedViaItems: entry.LinkedViaItems,
			LinkSources:    entry.LinkSources,
			Outcome:        outcome,
			ReasonCode:     reasonCode,
			FilePath:       destPath,
			Reason:         entry.Reason,
		})
	}

	return DispositionPlanResult{
		SchemaVersion: DispositionSchemaVersion,
		ShipmentID:    plan.ShipmentID,
		DryRun:        false,
		Entries:       updatedEntries,
		AppliedCount:  appliedCount,
		NoopCount:     plan.NoopCount,
		MissingCount:  plan.MissingCount,
	}, nil
}
