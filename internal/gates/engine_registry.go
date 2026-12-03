package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const (
	// EngineVerdictVerified marks an engine build whose behavior assumptions are all verified.
	EngineVerdictVerified = "VERIFIED"
	// EngineVerdictUnverified marks an engine build that must fail closed to the conservative path.
	EngineVerdictUnverified = "UNVERIFIED"
	// ReasonEngineSemanticsVerified is the reason code for a verified engine decision.
	ReasonEngineSemanticsVerified = "ENGINE_SEMANTICS_VERIFIED"
	// ReasonEngineSemanticsUnverified is the reason code for an unverified engine decision.
	ReasonEngineSemanticsUnverified = "ENGINE_SEMANTICS_UNVERIFIED"
	// MinBacklogitVersion is the minimum released backlogit version supported by GSD.
	MinBacklogitVersion = "1.13.0"

	// ClosePathCascade selects backlogit's flat cascade ship.
	ClosePathCascade = "cascade"
	// ClosePathSafeClose selects the per-member conservative close.
	ClosePathSafeClose = "safe_close"

	engineEntryShipFlatCascade = "shipment_ship_flat_cascade"
	engineEntryArchiveItem     = "archive_item_single_artifact"
)

// VerifiedCascadeEngineMinorLines lists the backlogit minor lines whose cascade
// engine semantics were verified against released builds.
var VerifiedCascadeEngineMinorLines = []string{"1.13+"}

// EngineBehaviorEntry records one backlogit engine behavior GSD relies on and
// the released minor lines against which that behavior was verified.
type EngineBehaviorEntry struct {
	ID                   string
	AssumedBehavior      string
	VerifiedMinorLines   []string
	EngineCommit         string
	EngineTest           string
	ContractSurfaces     []string
	FallbackOnUnverified string
}

// BacklogitEngineCompatibilityRegistry is the authoritative list of backlogit
// engine behaviors GSD depends on, with the minor lines verified for each.
var BacklogitEngineCompatibilityRegistry = []EngineBehaviorEntry{
	{
		ID:                   engineEntryShipFlatCascade,
		AssumedBehavior:      "backlogit shipment ship archives only manifest members and leaves unlisted linked deliberations untouched",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "5d47e8d",
		EngineTest:           "TestUArchiveCandidateFlat_UnlistedLinkedDeliberationIsUntouched",
		ContractSurfaces:     []string{"P-015", "shipment-reconcile Cascade Close Sub-Procedure"},
		FallbackOnUnverified: "SAFE_CLOSE with ENGINE_SEMANTICS_UNVERIFIED",
	},
	{
		ID:                   "shipment_claim_cascade",
		AssumedBehavior:      "backlogit shipment claim cascades member status transitions to active",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"P-002.7 Claim-Cascade Gate"},
		FallbackOnUnverified: "VERIFY_MEMBER_STATUS_AFTER_CLAIM",
	},
	{
		ID:                   engineEntryArchiveItem,
		AssumedBehavior:      "backlogit archive_item archives exactly the single named artifact",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/archive.go ArchiveItem", "P-015 SAFE_CLOSE", "INV-12 Linked-Deliberation Disposition"},
		FallbackOnUnverified: "VERIFY_AFTER_EACH_SINGLE_ARCHIVE",
	},
	{
		ID:                   "archived_ids_transition_log",
		AssumedBehavior:      "shipment lifecycle logs archived_ids so allowed_ids and required_ids can be compared",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/shipment_lifecycle.go archiveItems", "P-015 two-set allowed_ids/required_ids gate"},
		FallbackOnUnverified: "VERIFY_ARCHIVED_SET_FROM_DISK",
	},
	{
		ID:                   "stash_archive_non_destructive",
		AssumedBehavior:      "backlogit stash archive retires an entry without deleting its record",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/stash.go", "Stage P-021 C5/C6 duplicate archival", "Stage Step 5.6"},
		FallbackOnUnverified: "OPERATOR_CONFIRM_STASH_ARCHIVE",
	},
	{
		ID:                   "checkpoint_schema_v1",
		AssumedBehavior:      "backlogit validates and persists CheckpointV1 records",
		VerifiedMinorLines:   []string{"1.13+"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"CheckpointV1", "Stage/Ship/Orchestrator crash-resumption protocol"},
		FallbackOnUnverified: "OPERATOR_HANDOFF",
	},
}

var releasedSemverRe = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
var releasedMinimumSemverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
var exactEngineMinorRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
var floorEngineMinorRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\+$`)
var floorEngineVersionRe = regexp.MustCompile(`^>=(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// releasedMinorLine returns the "major.minor" line of a released X.Y.Z or
// vX.Y.Z build; pre-release, build-metadata, and pseudo versions are rejected.
func releasedMinorLine(version string) (string, bool) {
	m := releasedSemverRe.FindStringSubmatch(version)
	if m == nil {
		return "", false
	}
	return m[1] + "." + m[2], true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func matchesEngineLineSpec(releasedVersion, minorLine string, specs []string) bool {
	parsed := releasedSemverRe.FindStringSubmatch(releasedVersion)
	if parsed == nil || minorLine != parsed[1]+"."+parsed[2] {
		return false
	}
	normVersion := strings.TrimPrefix(releasedVersion, "v")
	for _, spec := range specs {
		if exact := exactEngineMinorRe.FindStringSubmatch(spec); exact != nil {
			if minorLine == exact[1]+"."+exact[2] {
				return true
			}
			continue
		}

		var floor, floorMajor string
		if sameMajorMinor := floorEngineMinorRe.FindStringSubmatch(spec); sameMajorMinor != nil {
			floorMajor = sameMajorMinor[1]
			floor = sameMajorMinor[1] + "." + sameMajorMinor[2] + ".0"
		} else if sameMajorVersion := floorEngineVersionRe.FindStringSubmatch(spec); sameMajorVersion != nil {
			floorMajor = sameMajorVersion[1]
			floor = sameMajorVersion[1] + "." + sameMajorVersion[2] + "." + sameMajorVersion[3]
		}
		if floorMajor == parsed[1] && bundle.CompareSemver(normVersion, floor) >= 0 {
			return true
		}
	}
	return false
}

// EngineSemanticsDecision is the verdict on whether a probed backlogit build
// has verified cascade engine semantics.
type EngineSemanticsDecision struct {
	ProbeSurface       string
	Version            string
	Commit             string
	MinorLine          string
	EngineVerdict      string
	ReasonCode         string
	VerifiedMinorLines []string
}

// ToMap serializes the decision for evidence records.
func (d EngineSemanticsDecision) ToMap() map[string]any {
	return map[string]any{
		"probe_surface":        d.ProbeSurface,
		"version":              d.Version,
		"commit":               d.Commit,
		"minor_line":           d.MinorLine,
		"engine_verdict":       d.EngineVerdict,
		"reason_code":          d.ReasonCode,
		"verified_minor_lines": append([]string{}, d.VerifiedMinorLines...),
	}
}

// AssessCascadeEngineSemantics decides whether the probed backlogit build has
// verified cascade semantics. It fails closed unless the probe surface matches
// the expected surface and the version is a released build on a verified line.
func AssessCascadeEngineSemantics(probeSurface, expectedSurface, version, commit string) EngineSemanticsDecision {
	return AssessCascadeEngineSemanticsForWorkspace("", probeSurface, expectedSurface, version, commit)
}

type engineCompatibilityYAML struct {
	Cascade   []string             `yaml:"verified_cascade_minor_lines"`
	All       []string             `yaml:"verified_minor_lines"`
	Behaviors map[string]yaml.Node `yaml:"behaviors"`
}

// Project each layer before decoding so malformed sibling layers remain independent.
func engineCompatibilityFields(node *yaml.Node, names ...string) (map[string]yaml.Node, bool) {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	active := make(map[*yaml.Node]bool)
	projectedNodes := make(map[*yaml.Node]*yaml.Node)
	var project func(*yaml.Node) *yaml.Node
	project = func(n *yaml.Node) *yaml.Node {
		if n == nil || active[n] {
			return nil
		}
		if cached := projectedNodes[n]; cached != nil {
			return cached
		}
		active[n] = true
		defer delete(active, n)
		copy := *n
		if n.Kind == yaml.AliasNode {
			copy.Alias = project(n.Alias)
			if copy.Alias == nil {
				return nil
			}
			projectedNodes[n] = &copy
			return &copy
		}
		switch n.Kind {
		case yaml.MappingNode:
			if len(n.Content)%2 != 0 {
				return nil
			}
			copy.Content = nil
			seenKeys := make(map[string]bool)
			for i := 0; i < len(n.Content); i += 2 {
				key, value := n.Content[i], n.Content[i+1]
				if key == nil || value == nil {
					return nil
				}
				if key.Tag == "!!merge" {
					value = project(value)
					if value == nil {
						return nil
					}
				} else if !wanted[key.Value] {
					continue
				} else if seenKeys[key.Value] {
					return nil
				} else {
					seenKeys[key.Value] = true
				}
				copy.Content = append(copy.Content, key, value)
			}
		case yaml.SequenceNode:
			copy.Content = nil
			for _, child := range n.Content {
				child = project(child)
				if child == nil {
					return nil
				}
				copy.Content = append(copy.Content, child)
			}
		}
		projectedNodes[n] = &copy
		return &copy
	}
	projected := project(node)
	if projected == nil {
		return nil, false
	}
	var fields map[string]yaml.Node
	if err := projected.Decode(&fields); err != nil {
		return nil, false
	}
	return fields, true
}

func decodeEngineBehaviorOverride(node *yaml.Node) ([]string, bool, bool) {
	resolve := func(n *yaml.Node) *yaml.Node {
		seen := make(map[*yaml.Node]bool)
		for n != nil && n.Kind == yaml.AliasNode {
			if seen[n] {
				return nil
			}
			seen[n] = true
			n = n.Alias
		}
		return n
	}
	node = resolve(node)
	if node == nil {
		return nil, false, false
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil, false, true
	}
	if node.Kind == yaml.SequenceNode {
		var lines []string
		if err := node.Decode(&lines); err != nil {
			return nil, false, false
		}
		return lines, true, true
	}
	if node.Kind != yaml.MappingNode {
		return nil, false, false
	}
	fields, ok := engineCompatibilityFields(node, "verified_minor_lines", "min_version")
	if !ok {
		return nil, false, false
	}
	if field, found := fields["verified_minor_lines"]; found {
		value := resolve(&field)
		if value == nil {
			return nil, false, false
		}
		if value.Kind != yaml.ScalarNode || value.Tag != "!!null" {
			if value.Kind != yaml.SequenceNode {
				return nil, false, false
			}
			var lines []string
			if err := value.Decode(&lines); err != nil {
				return nil, false, false
			}
			return lines, true, true
		}
	}
	if field, found := fields["min_version"]; found {
		value := resolve(&field)
		if value == nil {
			return nil, false, false
		}
		if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
			return nil, false, true
		}
		if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || !releasedMinimumSemverRe.MatchString(value.Value) {
			return nil, false, false
		}
		return []string{">=" + value.Value}, true, true
	}
	return nil, false, true
}

func decodeEngineCompatibilityLayer(node *yaml.Node) (engineCompatibilityYAML, bool) {
	var layer engineCompatibilityYAML
	resolve := func(n *yaml.Node) *yaml.Node {
		seen := make(map[*yaml.Node]bool)
		for n != nil && n.Kind == yaml.AliasNode {
			if seen[n] {
				return nil
			}
			seen[n] = true
			n = n.Alias
		}
		return n
	}
	node = resolve(node)
	if node == nil {
		return layer, false
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return layer, true
	}
	if node.Kind != yaml.MappingNode || len(node.Content)%2 != 0 {
		return layer, false
	}
	active := make(map[*yaml.Node]bool)
	complete := make(map[*yaml.Node]bool)
	var acyclic func(*yaml.Node) bool
	acyclic = func(n *yaml.Node) bool {
		if n == nil || active[n] {
			return false
		}
		if complete[n] {
			return true
		}
		active[n] = true
		defer delete(active, n)
		if n.Kind == yaml.AliasNode {
			if !acyclic(n.Alias) {
				return false
			}
		} else {
			for _, child := range n.Content {
				if !acyclic(child) {
					return false
				}
			}
		}
		complete[n] = true
		return true
	}
	fields, ok := engineCompatibilityFields(node, "verified_cascade_minor_lines", "verified_minor_lines", "min_cascade_version", "min_version", "behaviors")
	if !ok {
		return layer, false
	}
	decodeLines := func(listKey, minKey string) ([]string, bool, bool) {
		if field, found := fields[listKey]; found {
			value := resolve(&field)
			if value == nil || !acyclic(value) {
				return nil, false, false
			}
			if value.Kind != yaml.ScalarNode || value.Tag != "!!null" {
				if value.Kind != yaml.SequenceNode {
					return nil, false, false
				}
				var lines []string
				if err := value.Decode(&lines); err != nil {
					return nil, false, false
				}
				return lines, true, true
			}
		}
		if field, found := fields[minKey]; found {
			value := resolve(&field)
			if value == nil || !acyclic(value) {
				return nil, false, false
			}
			if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
				return nil, false, true
			}
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || !releasedMinimumSemverRe.MatchString(value.Value) {
				return nil, false, false
			}
			return []string{">=" + value.Value}, true, true
		}
		return nil, false, true
	}
	if lines, present, valid := decodeLines("verified_cascade_minor_lines", "min_cascade_version"); !valid {
		return engineCompatibilityYAML{}, false
	} else if present {
		layer.Cascade = lines
	}
	if lines, present, valid := decodeLines("verified_minor_lines", "min_version"); !valid {
		return engineCompatibilityYAML{}, false
	} else if present {
		layer.All = lines
	}
	for _, key := range []string{"behaviors"} {
		field, ok := fields[key]
		if !ok {
			continue
		}
		value := resolve(&field)
		if value == nil || !acyclic(value) {
			return engineCompatibilityYAML{}, false
		}
		if value.Kind == yaml.ScalarNode && value.Tag == "!!null" {
			continue
		}
		switch key {
		case "behaviors":
			if value.Kind != yaml.MappingNode {
				return engineCompatibilityYAML{}, false
			}
			if err := value.Decode(&layer.Behaviors); err != nil {
				return engineCompatibilityYAML{}, false
			}
			for _, entry := range layer.Behaviors {
				if _, _, valid := decodeEngineBehaviorOverride(&entry); !valid {
					return engineCompatibilityYAML{}, false
				}
			}
		}
	}
	return layer, true
}

// engineCompatibilityRoot keeps an explicit workspace or environment binding
// authoritative. Only unbound cwd discovery walks ancestors; Home is last.
func engineCompatibilityRoot(root string) string {
	if root != "" {
		return root
	}
	if root = os.Getenv("GSD_WORKSPACE"); root != "" {
		return root
	}
	// Unbound test callers exercise the compiled baseline, not the checkout's
	// operator configuration. Explicit workspace and environment bindings above
	// still load YAML in tests; normal CLI callers retain ancestor discovery.
	if flag.Lookup("test.v") != nil {
		return ""
	}
	if cwd, err := os.Getwd(); err == nil {
		for dir := cwd; ; dir = filepath.Dir(dir) {
			for _, name := range []string{"config.yaml", "backlog-registry.yaml"} {
				path := filepath.Join(dir, ".gsd", name)
				if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && !backlogroot.IsSymlinkOrReparsePoint(path) {
					return dir
				}
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return version.Home()
}

// readEngineCompatibilityYAML never follows workspace configuration links or
// opens nonregular files. Descriptor-rooted opens and identity rechecks keep a
// concurrently replaced .gsd directory from redirecting the read outside root.
func readEngineCompatibilityYAML(workspaceRoot, name string) ([]byte, error) {
	const maxBytes = 4 << 20
	dirPath := filepath.Join(workspaceRoot, ".gsd")
	dirInfo, err := os.Lstat(dirPath)
	if err != nil {
		return nil, err
	}
	if !dirInfo.IsDir() || backlogroot.IsSymlinkOrReparsePoint(dirPath) {
		return nil, fmt.Errorf("unsafe engine compatibility directory: %s", dirPath)
	}
	leafPath := filepath.Join(dirPath, name)
	leafInfo, err := os.Lstat(leafPath)
	if err != nil {
		return nil, err
	}
	if !leafInfo.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(leafPath) || leafInfo.Size() > maxBytes {
		return nil, fmt.Errorf("unsafe engine compatibility file: %s", leafPath)
	}
	root, err := os.OpenRoot(workspaceRoot)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	dir, err := root.OpenRoot(".gsd")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	before, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || !os.SameFile(leafInfo, before) {
		return nil, fmt.Errorf("engine compatibility file changed before open: %s", name)
	}
	// O_NONBLOCK prevents a regular-file-to-FIFO swap from stalling the open
	// before f.Stat can reject it. Windows ignores this compatibility flag.
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(leafInfo, opened) {
		return nil, fmt.Errorf("engine compatibility file changed during open: %s", name)
	}
	after, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	postDir, err := os.Lstat(dirPath)
	if err != nil {
		return nil, err
	}
	if !after.Mode().IsRegular() || !os.SameFile(opened, after) ||
		!postDir.IsDir() || backlogroot.IsSymlinkOrReparsePoint(dirPath) || !os.SameFile(dirInfo, postDir) {
		return nil, fmt.Errorf("engine compatibility path changed after open: %s", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("engine compatibility file exceeds %d bytes: %s", maxBytes, name)
	}
	return data, nil
}

// LoadWorkspaceEngineCompatibility returns independent copies of the verified
// minor lines. Precedence is built-ins, config backlog fields, config nested
// engine_compatibility, then backlog-registry engine_compatibility. Within each
// layer a behavior-specific declaration overrides verified_minor_lines.
// Missing, unreadable or malformed YAML leaves the previous layer intact.
// Explicit empty sequences disable verification; absent/null fields inherit.
// Minor floors such as 1.13+ match only released versions within the same major.
func LoadWorkspaceEngineCompatibility(workspaceRoot string) ([]string, map[string][]string) {
	cascade := append([]string{}, VerifiedCascadeEngineMinorLines...)
	behaviors := make(map[string][]string, len(BacklogitEngineCompatibilityRegistry))
	for _, entry := range BacklogitEngineCompatibilityRegistry {
		behaviors[entry.ID] = append([]string{}, entry.VerifiedMinorLines...)
	}
	apply := func(layer engineCompatibilityYAML) {
		// Decode the entire layer before changing inherited allowlists. A bad
		// restriction must not leave the layer's broad authorization in effect.
		overrides := make(map[string][]string, len(layer.Behaviors))
		for id, node := range layer.Behaviors {
			lines, present, valid := decodeEngineBehaviorOverride(&node)
			if !valid {
				return
			}
			if present {
				overrides[id] = lines
			}
		}
		if layer.Cascade != nil {
			cascade = append([]string{}, layer.Cascade...)
		}
		for id := range behaviors {
			if layer.All != nil {
				behaviors[id] = append([]string{}, layer.All...)
			}
			if lines, ok := overrides[id]; ok {
				behaviors[id] = append([]string{}, lines...)
			}
		}
	}
	root := engineCompatibilityRoot(workspaceRoot)
	if root == "" {
		return cascade, behaviors
	}
	var config struct {
		Backlog yaml.Node `yaml:"backlog"`
	}
	if data, err := readEngineCompatibilityYAML(root, "config.yaml"); err == nil {
		if err := yaml.Unmarshal(data, &config); err == nil {
			if layer, ok := decodeEngineCompatibilityLayer(&config.Backlog); ok {
				apply(layer)
			}
			backlog := &config.Backlog
			seen := make(map[*yaml.Node]bool)
			for backlog != nil && backlog.Kind == yaml.AliasNode && !seen[backlog] {
				seen[backlog] = true
				backlog = backlog.Alias
			}
			if backlog != nil && backlog.Kind == yaml.MappingNode {
				var nested *yaml.Node
				nestedCount := 0
				for i := 0; i+1 < len(backlog.Content); i += 2 {
					if key := backlog.Content[i]; key != nil && key.Value == "engine_compatibility" {
						nested = backlog.Content[i+1]
						nestedCount++
					}
				}
				if nestedCount > 1 {
					nested = nil
				} else if nestedCount == 0 {
					if fields, ok := engineCompatibilityFields(backlog, "engine_compatibility"); ok {
						if field, ok := fields["engine_compatibility"]; ok {
							nested = &field
						}
					}
				}
				if nested != nil {
					if layer, ok := decodeEngineCompatibilityLayer(nested); ok {
						apply(layer)
					}
				}
			}
		}
	}
	var registry struct {
		Compatibility yaml.Node `yaml:"engine_compatibility"`
	}
	if data, err := readEngineCompatibilityYAML(root, "backlog-registry.yaml"); err == nil {
		if err := yaml.Unmarshal(data, &registry); err == nil {
			if layer, ok := decodeEngineCompatibilityLayer(&registry.Compatibility); ok {
				apply(layer)
			}
		}
	}
	return cascade, behaviors
}

// ResolveBehaviorEngineLines returns the resolved verified minor lines for behaviorID in workspaceRoot.
func ResolveBehaviorEngineLines(workspaceRoot, behaviorID string) ([]string, bool) {
	_, behaviors := LoadWorkspaceEngineCompatibility(workspaceRoot)
	lines, ok := behaviors[behaviorID]
	return lines, ok
}

// AssessCascadeEngineSemanticsForWorkspace evaluates a workspace's cascade contract.
func AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, probeSurface, expectedSurface, version, commit string) EngineSemanticsDecision {
	cascadeLines, behaviorLines := LoadWorkspaceEngineCompatibility(workspaceRoot)
	minorLine, released := releasedMinorLine(version)
	surfaceOK := (probeSurface == "cli" || probeSurface == "mcp") && probeSurface == expectedSurface
	verified := surfaceOK && released &&
		matchesEngineLineSpec(version, minorLine, cascadeLines) &&
		matchesEngineLineSpec(version, minorLine, behaviorLines[engineEntryShipFlatCascade]) &&
		matchesEngineLineSpec(version, minorLine, behaviorLines[engineEntryArchiveItem])
	d := EngineSemanticsDecision{
		ProbeSurface:       probeSurface,
		Version:            version,
		Commit:             commit,
		MinorLine:          minorLine,
		EngineVerdict:      EngineVerdictUnverified,
		ReasonCode:         ReasonEngineSemanticsUnverified,
		VerifiedMinorLines: append([]string{}, cascadeLines...),
	}
	if verified {
		d.EngineVerdict = EngineVerdictVerified
		d.ReasonCode = ReasonEngineSemanticsVerified
	}
	return d
}

// ClosePathSelection is the outcome of combining the classifier verdict with
// the engine decision.
type ClosePathSelection struct {
	ClassifierVerdict string
	EngineVerdict     string
	SelectedClosePath string
	ReasonCode        string
}

// ToMap serializes the selection for evidence records.
func (s ClosePathSelection) ToMap() map[string]any {
	return map[string]any{
		"classifier_verdict":  s.ClassifierVerdict,
		"engine_verdict":      s.EngineVerdict,
		"selected_close_path": s.SelectedClosePath,
		"reason_code":         s.ReasonCode,
	}
}

// SelectClosePath applies the 2x2 close-path table: the cascade path requires
// both a CASCADE classifier verdict and a VERIFIED engine; anything else is safe_close.
func SelectClosePath(classifierVerdict, classifierReason string, engineDecision EngineSemanticsDecision) ClosePathSelection {
	sel := ClosePathSelection{
		ClassifierVerdict: classifierVerdict,
		EngineVerdict:     engineDecision.EngineVerdict,
		SelectedClosePath: ClosePathSafeClose,
		ReasonCode:        classifierReason,
	}
	if classifierVerdict == "CASCADE" {
		if engineDecision.EngineVerdict == EngineVerdictVerified {
			sel.SelectedClosePath = ClosePathCascade
		} else {
			sel.ReasonCode = ReasonEngineSemanticsUnverified
		}
	}
	return sel
}

// EngineEntryProbe is the per-registry-entry result of a compatibility check.
type EngineEntryProbe struct {
	ID       string
	Verified bool
}

// EngineRegistryProbeReport is the result of checking every registry entry
// against a probed backlogit build.
type EngineRegistryProbeReport struct {
	Surface           string
	Version           string
	Commit            string
	MinorLine         string
	EngineVerdict     string
	Entries           []EngineEntryProbe
	UnverifiedEntries []string
}

// ToMap serializes the report for verify-workspace output.
func (r EngineRegistryProbeReport) ToMap() map[string]any {
	entries := make([]map[string]any, 0, len(r.Entries))
	for _, e := range r.Entries {
		entries = append(entries, map[string]any{"id": e.ID, "verified": e.Verified})
	}
	return map[string]any{
		"surface":            r.Surface,
		"version":            r.Version,
		"commit":             r.Commit,
		"minor_line":         r.MinorLine,
		"engine_verdict":     r.EngineVerdict,
		"entries":            entries,
		"unverified_entries": append([]string{}, r.UnverifiedEntries...),
	}
}

// EvaluateEngineRegistryCompatibility checks every registry entry against the
// probed version. Unreleased or unparsable versions leave every entry unverified.
func EvaluateEngineRegistryCompatibility(version, commit, surface string) EngineRegistryProbeReport {
	return EvaluateEngineRegistryCompatibilityForWorkspace("", version, commit, surface)
}

// EvaluateEngineRegistryCompatibilityForWorkspace evaluates workspace behavior declarations.
func EvaluateEngineRegistryCompatibilityForWorkspace(workspaceRoot, version, commit, surface string) EngineRegistryProbeReport {
	_, behaviorLines := LoadWorkspaceEngineCompatibility(workspaceRoot)
	minorLine, released := releasedMinorLine(version)
	report := EngineRegistryProbeReport{
		Surface:           surface,
		Version:           version,
		Commit:            commit,
		MinorLine:         minorLine,
		EngineVerdict:     EngineVerdictVerified,
		Entries:           make([]EngineEntryProbe, 0, len(BacklogitEngineCompatibilityRegistry)),
		UnverifiedEntries: []string{},
	}
	for _, e := range BacklogitEngineCompatibilityRegistry {
		ok := released && matchesEngineLineSpec(version, minorLine, behaviorLines[e.ID])
		report.Entries = append(report.Entries, EngineEntryProbe{ID: e.ID, Verified: ok})
		if !ok {
			report.UnverifiedEntries = append(report.UnverifiedEntries, e.ID)
			report.EngineVerdict = EngineVerdictUnverified
		}
	}
	return report
}

// ProbeBacklogitVersionFunc is an injectable seam for the contemporaneous
// backlogit version probe so callers and tests never need a real binary.
var ProbeBacklogitVersionFunc = ProbeBacklogitVersionCLI

// ProbeBacklogitVersionCLI runs `<binaryPath> version --no-update-check --format json`
// and returns the reported version, commit, and probe latency.
func ProbeBacklogitVersionCLI(binaryPath string, timeout time.Duration) (version, commit string, latency time.Duration, err error) {
	if strings.TrimSpace(binaryPath) == "" {
		return "", "", 0, errors.New("backlogit binary path is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "version", "--no-update-check", "--format", "json")
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = SanitizedRuntimeProbeEnvironment()
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	start := time.Now()
	runErr := cmd.Run()
	latency = time.Since(start)
	if runErr != nil {
		if ctx.Err() != nil {
			return "", "", latency, fmt.Errorf("backlogit version probe timed out after %s: %w", timeout, ctx.Err())
		}
		return "", "", latency, fmt.Errorf("backlogit version probe failed: %w", runErr)
	}
	var payload struct {
		Version string `json:"version"`
		Current string `json:"current"`
		Commit  string `json:"commit"`
	}
	if jerr := json.Unmarshal(stdout.Bytes(), &payload); jerr != nil {
		return "", "", latency, fmt.Errorf("backlogit version probe returned invalid JSON: %w", jerr)
	}
	version = strings.TrimSpace(payload.Version)
	if version == "" {
		version = strings.TrimSpace(payload.Current)
	}
	if version == "" {
		return "", "", latency, errors.New("backlogit version probe reported no version")
	}
	return version, strings.TrimSpace(payload.Commit), latency, nil
}

// SanitizedRuntimeProbeEnvironment returns the bounded environment inherited by
// workspace-owned runtime binaries during passive and lifecycle probes.
func SanitizedRuntimeProbeEnvironment() []string {
	allow := map[string]bool{
		"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "WINDIR": true,
		"COMSPEC": true, "TEMP": true, "TMP": true, "TMPDIR": true,
		"LANG": true, "LC_ALL": true, "OS": true,
		"GO_WANT_HELPER_PROCESS": true, "GSD_ENGINE_PROBE_HELPER": true,
	}
	var env []string
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if allow[strings.ToUpper(name)] {
			env = append(env, item)
		}
	}
	return env
}
