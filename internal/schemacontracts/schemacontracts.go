// Package schemacontracts provides schema contract metadata, compatibility helpers, and migration planning.
package schemacontracts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/bundle"
	"gopkg.in/yaml.v3"
)

var (
	legacyCapabilityPackErrorRe = regexp.MustCompile(`^((?:[A-Za-z0-9_]+\.)*(?:capability_packs\.\d+|capability_pack_overlays\.\d+\.pack|recommendation_reasons\.capability_packs\.\d+\.item)): '([^']+)' is not one of`)
	legacyDriftCategoryErrorRe  = regexp.MustCompile(`^drift_report\.changes\.\d+\.category: '([^']+)' is not one of`)
	missingSchemaVersionErrorRe = regexp.MustCompile(`^(?:<root>|schema_version): 'schema_version' is a required property$`)
)

// FoldedCoreCapabilityPacks lists the former internal capability packs now folded
// into the core harness install set; they are not capability packs any longer.
var FoldedCoreCapabilityPacks = map[string]bool{
	"browser-verification":  true,
	"continuous-learning":   true,
	"strict-safety":         true,
	"release-observability": true,
	"adversarial-review":    true,
}

// RenamedCapabilityPacks maps capability pack IDs that were renamed to their canonical successor.
var RenamedCapabilityPacks = map[string]string{
	"graphtor-docs": "kbdb",
}

// LegacyUnsupportedPacks lists legacy capability packs degraded to warnings.
var LegacyUnsupportedPacks = map[string]bool{
	"graphtor-docs":         true,
	"circuit-breaker":       true,
	"concurrency":           true,
	"browser-verification":  true,
	"continuous-learning":   true,
	"strict-safety":         true,
	"release-observability": true,
	"adversarial-review":    true,
}

// LegacyDriftCategories lists legacy drift_report categories degraded to warnings.
var LegacyDriftCategories = map[string]bool{
	"interrupted_tuning":        true,
	"deleted_artifact":          true,
	"deprecated_agents_removed": true,
	"existing_modified":         true,
	"gitignore_updated":         true,
}

// RemovedPackInfo holds removal metadata for a capability pack that is no longer supported.
type RemovedPackInfo struct {
	Pack                   string
	RemovedIn              string
	OverlayInstructionPath string
	OverlayTemplatePath    string
	ProfileBlockKey        string
}

// Removed pack constants.
const (
	RemovedPackWarningKind       = "removed-capability-pack"
	RemovedPackProposalID        = "remove-retired-capability-pack"
	ValidationGatesSchemaDir     = "validation-gates"
	ValidationGatesSchemaVersion = "1.1.0"
)

// RemovedCapabilityPacks maps retired pack names to their removal metadata.
var RemovedCapabilityPacks = map[string]RemovedPackInfo{
	"agent-intercom": {
		Pack:                   "agent-intercom",
		RemovedIn:              "209-F",
		OverlayInstructionPath: ".github/instructions/agent-intercom.instructions.md",
		OverlayTemplatePath:    "templates/instructions/agent-intercom.instructions.md.tmpl",
		ProfileBlockKey:        "agent_intercom",
	},
}

// SupportsEscalationChainSchemaVersion reports whether a config schema_version supports
// escalation.chain and model_routing.unavailable_routes/unavailable_families (040-DL D7 R2).
// Supported at 1.4.0 and later; the immutable 1.3.0 mirror rejects the features.
func SupportsEscalationChainSchemaVersion(version string) bool {
	v := strings.TrimSpace(version)
	return v == "1.4.0" || v == "1.5.0" || v == "1.6.0" || v == "1.7.0"
}

// SupportsWorkflowRefactorSchemaVersion reports whether a config schema_version supports
// workflow refactor features (workflow.pr_mode, workflow.enforce_session_per_shipment,
// workflow.output_format_llm, test_graph.artifact_edges, and ship.cost_override_acknowledged).
func SupportsWorkflowRefactorSchemaVersion(version string) bool {
	v := strings.TrimSpace(version)
	return v == "1.5.0" || v == "1.6.0" || v == "1.7.0"
}

// SupportsWave4SchemaVersion reports whether a config schema_version supports Wave 4 features.
func SupportsWave4SchemaVersion(version string) bool {
	v := strings.TrimSpace(version)
	return v == "1.6.0" || v == "1.7.0"
}

// SupportsCheckpointConfigSchemaVersion reports whether a config schema_version supports checkpoints.
func SupportsCheckpointConfigSchemaVersion(version string) bool {
	return strings.TrimSpace(version) == "1.7.0"
}

// ContractSpec describes a versioned schema contract.
type ContractSpec struct {
	ContractName       string
	SchemaFile         string
	VersionedSchemaDir string
	CurrentVersion     string
	KnownVersions      []string
	CompatibilityModel string
}

// SchemaContracts maps contract kinds to their specifications.
var SchemaContracts = map[string]ContractSpec{
	"execution-epoch": {
		ContractName:       "execution-epoch",
		SchemaFile:         "execution-epoch.schema.json",
		VersionedSchemaDir: "execution-epoch",
		CurrentVersion:     "1.1.0",
		KnownVersions:      []string{"1.1.0"},
		CompatibilityModel: "versioned-contract",
	},
	"tool-telemetry-event": {
		ContractName:       "tool-telemetry-event",
		SchemaFile:         "tool-telemetry-event.schema.json",
		VersionedSchemaDir: "tool-telemetry-event",
		CurrentVersion:     "1.1.0",
		KnownVersions:      []string{"1.0.0", "1.1.0"},
		CompatibilityModel: "versioned-contract",
	},
	"manifest": {
		ContractName:       "harness-manifest",
		SchemaFile:         "harness-manifest.schema.json",
		VersionedSchemaDir: "harness-manifest",
		CurrentVersion:     "1.3.0",
		KnownVersions:      []string{"0.9.0", "1.0.0", "1.1.0", "1.2.0", "1.3.0"},
		CompatibilityModel: "versioned-contract",
	},
	"config": {
		ContractName:       "harness-config",
		SchemaFile:         "harness-config.schema.json",
		VersionedSchemaDir: "harness-config",
		CurrentVersion:     "1.3.0",
		KnownVersions:      []string{"0.9.0", "1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0", "1.6.0", "1.7.0"},
		CompatibilityModel: "versioned-contract",
	},
	"profile": {
		ContractName:       "workspace-profile",
		SchemaFile:         "workspace-profile.schema.json",
		VersionedSchemaDir: "workspace-profile",
		CurrentVersion:     "1.1.0",
		KnownVersions:      []string{"0.9.0", "1.0.0", "1.1.0", "1.2.0"},
		CompatibilityModel: "versioned-contract",
	},
	"docs-only-check": {
		ContractName:       "docs-only-check",
		SchemaFile:         "docs-only-check.schema.json",
		VersionedSchemaDir: "docs-only-check",
		CurrentVersion:     "1.0.0",
		KnownVersions:      []string{"1.0.0"},
		CompatibilityModel: "versioned-contract",
	},
	"harness-resolution": {
		ContractName:       "harness-resolution",
		SchemaFile:         "harness-resolution.schema.json",
		VersionedSchemaDir: "harness-resolution",
		CurrentVersion:     "1.0.0",
		KnownVersions:      []string{"1.0.0"},
		CompatibilityModel: "versioned-contract",
	},
	"carry-forward": {
		ContractName:       "carry-forward",
		SchemaFile:         "carry-forward.schema.json",
		VersionedSchemaDir: "carry-forward",
		CurrentVersion:     "1.0.0",
		KnownVersions:      []string{"1.0.0"},
		CompatibilityModel: "versioned-contract",
	},
}

// MigrationRule defines a migration proposal rule.
type MigrationRule struct {
	ProposalID    string
	Status        string
	FromVersion   *string // nil means missing-version; "*" means wildcard
	ToVersion     string
	Severity      string
	WarningKind   string
	FieldPath     string
	Summary       string
	ChangedFields []string
	Action        string
	ManualReview  bool
}

func strPtr(s string) *string { return &s }

// ContractMigrations holds the migration rules per contract kind.
var ContractMigrations = map[string][]MigrationRule{
	"manifest": {
		{
			ProposalID:    "upgrade-manifest-contract-0.9.0-to-1.0.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("0.9.0"),
			ToVersion:     "1.0.0",
			Severity:      "degrading",
			Summary:       "Upgrade the harness-manifest contract from 0.9.0 to 1.0.0.",
			ChangedFields: []string{"schema_version", "capability_packs", "capability_pack_overlays"},
			Action:        "Back up the installed manifest, normalize legacy capability-pack records and overlay metadata to the 1.0.0 contract, then rerun verify-workspace.",
		},
		{
			ProposalID:    "upgrade-manifest-contract-1.0.0-to-1.1.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("1.0.0"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Upgrade the harness-manifest contract from 1.0.0 to 1.1.0 (the retired agent-intercom capability pack is no longer a valid pack record).",
			ChangedFields: []string{"schema_version", "capability_packs", "capability_pack_overlays[*].pack"},
			Action:        "Back up the installed manifest, remove the retired agent-intercom pack and its overlay record, write schema_version: 1.1.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "backfill-manifest-schema-version",
			Status:        "missing-version",
			FromVersion:   nil,
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Backfill manifest schema_version to the current contract version.",
			ChangedFields: []string{"schema_version"},
			Action:        "Back up the installed manifest, write schema_version: 1.1.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "review-unknown-manifest-contract",
			Status:        "unknown-version",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "manual-review",
			Summary:       "Review the unknown manifest contract before auto-applying tune changes.",
			ChangedFields: []string{"schema_version"},
			Action:        "Do not auto-apply. Inspect the installed manifest contract and choose a manual migration or regeneration path.",
			ManualReview:  true,
		},
		{
			ProposalID:    "normalize-legacy-manifest-capability-packs",
			WarningKind:   "legacy-manifest-capability-pack",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Replace legacy manifest capability-pack values with current overlay or health-report signals.",
			ChangedFields: []string{"capability_packs", "capability_pack_overlays[*].pack"},
			Action:        "Rewrite legacy capability-pack entries so the manifest uses the current overlay vocabulary and verification checks.",
		},
		{
			ProposalID:    RemovedPackProposalID,
			WarningKind:   RemovedPackWarningKind,
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Remove the retired capability pack from the manifest pack list and overlay records.",
			ChangedFields: []string{"capability_packs", "capability_pack_overlays[*].pack"},
			Action:        "Remove the retired pack from capability_packs and its capability_pack_overlays record; delete its orphan overlay instruction file only when its checksum still matches the manifest record (a modified file needs manual review).",
		},
	},
	"config": {
		{
			ProposalID:    "upgrade-config-contract-0.9.0-to-1.0.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("0.9.0"),
			ToVersion:     "1.0.0",
			Severity:      "degrading",
			Summary:       "Upgrade the harness-config contract from 0.9.0 to 1.0.0.",
			ChangedFields: []string{"schema_version", "backlog.prefix_map", "backlog.suffix_map", "capability_packs"},
			Action:        "Back up .gsd/config.yaml, rename legacy config keys such as backlog.prefix_map, normalize any legacy capability-pack values, write schema_version: 1.0.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "upgrade-config-contract-1.1.0-to-1.2.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("1.1.0"),
			ToVersion:     "1.2.0",
			Severity:      "degrading",
			Summary:       "Upgrade the harness-config contract from 1.1.0 to 1.2.0 (model_routing is now closed: unknown keys are rejected at 1.2.0; routes and bindings are the additive part).",
			ChangedFields: []string{"schema_version"},
			Action:        "Back up .gsd/config.yaml, bump schema_version to 1.2.0 (optionally adopt model_routing.routes and model_routing.bindings; model_routing now rejects unknown keys), and rerun verify-workspace.",
		},
		{
			ProposalID:    "upgrade-config-contract-1.2.0-to-1.3.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("1.2.0"),
			ToVersion:     "1.3.0",
			Severity:      "degrading",
			Summary:       "Upgrade the harness-config contract from 1.2.0 to 1.3.0 (the retired agent-intercom capability pack is no longer a valid capability_packs entry).",
			ChangedFields: []string{"schema_version", "capability_packs"},
			Action:        "Back up .gsd/config.yaml, remove the retired agent-intercom pack from capability_packs, bump schema_version to 1.3.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "backfill-config-schema-version",
			Status:        "missing-version",
			FromVersion:   nil,
			ToVersion:     "1.3.0",
			Severity:      "degrading",
			Summary:       "Backfill config schema_version to the current contract version.",
			ChangedFields: []string{"schema_version"},
			Action:        "Back up .gsd/config.yaml, write schema_version: 1.3.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "review-unknown-config-contract",
			Status:        "unknown-version",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.3.0",
			Severity:      "manual-review",
			Summary:       "Review the unknown config contract before auto-applying tune changes.",
			ChangedFields: []string{"schema_version"},
			Action:        "Do not auto-apply. Inspect the installed config contract and choose a manual migration or regeneration path.",
			ManualReview:  true,
		},
		{
			ProposalID:    "rename-config-prefix-map",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.0.0",
			Severity:      "degrading",
			FieldPath:     "backlog.prefix_map",
			Summary:       "Rename backlog.prefix_map to backlog.suffix_map.",
			ChangedFields: []string{"backlog.prefix_map", "backlog.suffix_map"},
			Action:        "Rename backlog.prefix_map to backlog.suffix_map while preserving all child values, then rerun verify-workspace.",
		},
		{
			ProposalID:    "normalize-legacy-config-capability-packs",
			WarningKind:   "legacy-config-capability-pack",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.3.0",
			Severity:      "degrading",
			Summary:       "Replace legacy config capability-pack values with currently supported packs.",
			ChangedFields: []string{"capability_packs"},
			Action:        "Remove legacy pack names from .gsd/config.yaml and express the intended behavior through current capability packs or explicit config.",
		},
		{
			ProposalID:    RemovedPackProposalID,
			WarningKind:   RemovedPackWarningKind,
			FromVersion:   strPtr("*"),
			ToVersion:     "1.3.0",
			Severity:      "degrading",
			Summary:       "Remove the retired capability pack from the config capability_packs list.",
			ChangedFields: []string{"capability_packs"},
			Action:        "Remove the retired pack from capability_packs in .gsd/config.yaml; delete its orphan overlay instruction file only when its checksum still matches the manifest record (a modified file needs manual review).",
		},
	},
	"profile": {
		{
			ProposalID:    "upgrade-profile-contract-0.9.0-to-1.0.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("0.9.0"),
			ToVersion:     "1.0.0",
			Severity:      "degrading",
			Summary:       "Upgrade the workspace-profile contract from 0.9.0 to 1.0.0.",
			ChangedFields: []string{"schema_version", "drift_report.changes[*].category", "harness_recommendations.capability_packs"},
			Action:        "Back up .gsd/workspace-profile.yaml, rewrite legacy drift categories and capability-pack recommendations to the 1.0.0 vocabulary, write schema_version: 1.0.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "upgrade-profile-contract-1.0.0-to-1.1.0",
			Status:        "known-legacy",
			FromVersion:   strPtr("1.0.0"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Upgrade the workspace-profile contract from 1.0.0 to 1.1.0 (the retired agent-intercom capability pack is no longer a valid recommendation).",
			ChangedFields: []string{"schema_version", "harness_recommendations.capability_packs", "harness_recommendations.recommendation_reasons.capability_packs[*].item", "agent_intercom"},
			Action:        "Back up .gsd/workspace-profile.yaml, remove the retired agent-intercom pack from the recommendations and drop any agent_intercom block, write schema_version: 1.1.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "backfill-profile-schema-version",
			Status:        "missing-version",
			FromVersion:   nil,
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Backfill workspace-profile schema_version to the current contract version.",
			ChangedFields: []string{"schema_version"},
			Action:        "Back up .gsd/workspace-profile.yaml, write schema_version: 1.1.0, and rerun verify-workspace.",
		},
		{
			ProposalID:    "review-unknown-profile-contract",
			Status:        "unknown-version",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "manual-review",
			Summary:       "Review the unknown workspace-profile contract before auto-applying tune changes.",
			ChangedFields: []string{"schema_version"},
			Action:        "Do not auto-apply. Inspect the installed workspace-profile contract and choose a manual migration or regeneration path.",
			ManualReview:  true,
		},
		{
			ProposalID:    "normalize-legacy-profile-drift-categories",
			WarningKind:   "legacy-profile-drift-category",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Rewrite legacy drift_report category values into the current taxonomy.",
			ChangedFields: []string{"drift_report.changes[*].category"},
			Action:        "Rewrite legacy drift categories to the current breaking/degrading/cosmetic/growth taxonomy or regenerate the profile from fresh discovery.",
		},
		{
			ProposalID:    "normalize-legacy-profile-capability-packs",
			WarningKind:   "legacy-profile-capability-pack",
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Replace legacy workspace-profile capability-pack recommendations with the current pack vocabulary.",
			ChangedFields: []string{"harness_recommendations.capability_packs"},
			Action:        "Remove legacy pack names from the recommended capability-pack set and regenerate the profile if needed.",
		},
		{
			ProposalID:    RemovedPackProposalID,
			WarningKind:   RemovedPackWarningKind,
			FromVersion:   strPtr("*"),
			ToVersion:     "1.1.0",
			Severity:      "degrading",
			Summary:       "Remove the retired capability pack from the workspace-profile recommendations and drop its leftover profile block.",
			ChangedFields: []string{"harness_recommendations.capability_packs", "harness_recommendations.recommendation_reasons.capability_packs[*].item", "agent_intercom"},
			Action:        "Remove the retired pack from the recommendations and reasons and drop its leftover profile block; delete its orphan overlay instruction file only when its checksum still matches the manifest record (a modified file needs manual review).",
		},
	},
}

func observedSchemaVersion(data map[string]any) *string {
	if data == nil {
		return nil
	}
	raw, exists := data["schema_version"]
	if !exists || raw == nil {
		return nil
	}
	s := fmt.Sprint(raw)
	return &s
}

func lookupNested(data map[string]any, dottedPath string) (bool, any) {
	var cur any = data
	for _, part := range strings.Split(dottedPath, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return false, nil
		}
		v, exists := m[part]
		if !exists {
			return false, nil
		}
		cur = v
	}
	return true, cur
}

func versionedSchemaRelPath(contract ContractSpec, version string) string {
	return "schemas/" + contract.VersionedSchemaDir + "/" + version + ".schema.json"
}

func versionedSchemaPath(contract ContractSpec, gsdHome, version string) string {
	return filepath.Join(gsdHome, "schemas", contract.VersionedSchemaDir, version+".schema.json")
}

// ResolveContractSchemaRelPath resolves the bundle-relative schema path (e.g. "schemas/versions/harness-config/1.2.0.schema.json").
func ResolveContractSchemaRelPath(kind string, data map[string]any, b *bundle.Bundle) string {
	contract := SchemaContracts[kind]
	obs := observedSchemaVersion(data)
	known := make(map[string]bool, len(contract.KnownVersions))
	for _, v := range contract.KnownVersions {
		known[v] = true
	}
	if obs != nil && *obs != "" && known[*obs] {
		cand := versionedSchemaRelPath(contract, *obs)
		if b == nil || b.Exists(cand) {
			return cand
		}
		if kind == "config" && SupportsEscalationChainSchemaVersion(*obs) {
			return "schemas/" + contract.SchemaFile
		}
	}
	curCand := versionedSchemaRelPath(contract, contract.CurrentVersion)
	if b == nil || b.Exists(curCand) {
		return curCand
	}
	return "schemas/" + contract.SchemaFile
}

// CheckVersionGatedContractFeatures enforces cross-version feature gates when validating against
// historical versioned mirrors whose root object allows additionalProperties (e.g., 1.3.0/1.4.0
// harness-config mirrors rejecting 1.5.0-only workflow and test_graph blocks).
func CheckVersionGatedContractFeatures(kind string, data map[string]any) []string {
	if data == nil {
		return nil
	}
	obs := observedSchemaVersion(data)
	ver := ""
	if obs != nil {
		ver = strings.TrimSpace(*obs)
	}
	var errs []string
	switch kind {
	case "manifest":
		if ver != "1.2.0" && ver != "1.3.0" && containsCapabilityPack(data, "testdrive") {
			errs = append(errs, "capability_packs: 'testdrive' requires harness-manifest schema_version '1.2.0' or '1.3.0'")
		}
		if ver != "1.3.0" {
			artifacts, _ := data["artifacts"].([]any)
			for i, entry := range artifacts {
				artifact, _ := entry.(map[string]any)
				for _, field := range []string{"mode", "template_source"} {
					if _, present := artifact[field]; present {
						errs = append(errs, fmt.Sprintf("artifacts[%d].%s requires harness-manifest schema_version '1.3.0'", i, field))
					}
				}
			}
		}
		return errs
	case "profile":
		_, hasTestdrive := data["testdrive"]
		if strings.TrimSpace(ver) != "1.2.0" && hasTestdrive {
			errs = append(errs, "testdrive: 'testdrive' requires workspace-profile schema_version '1.2.0'")
		}
		return errs
	case "config":
	default:
		return nil
	}
	if _, hasCheckpoints := data["checkpoints"]; hasCheckpoints && !SupportsCheckpointConfigSchemaVersion(ver) {
		errs = append(errs, "checkpoints: 'checkpoints' requires harness-config schema_version '1.7.0'")
	}
	if !SupportsWorkflowRefactorSchemaVersion(ver) {
		if _, hasWorkflow := data["workflow"]; hasWorkflow {
			errs = append(errs, "workflow: 'workflow' requires harness-config schema_version '1.5.0'")
		}
		if _, hasTestGraph := data["test_graph"]; hasTestGraph {
			errs = append(errs, "test_graph: 'test_graph' requires harness-config schema_version '1.5.0'")
		}
		if hasAck, _ := lookupNested(data, "model_routing.ship.cost_override_acknowledged"); hasAck {
			errs = append(errs, "model_routing.ship.cost_override_acknowledged: requires harness-config schema_version '1.5.0'")
		}
	}
	if !SupportsWave4SchemaVersion(ver) {
		if _, hasTestdrive := data["testdrive"]; hasTestdrive {
			errs = append(errs, "testdrive: 'testdrive' requires harness-config schema_version '1.6.0'")
		}
		workflow, _ := data["workflow"].(map[string]any)
		if workflow != nil {
			if _, hasPrePR := workflow["pre_pr"]; hasPrePR {
				errs = append(errs, "workflow.pre_pr: 'workflow.pre_pr' requires harness-config schema_version '1.6.0'")
			}
		}
	}
	return errs
}

func containsCapabilityPack(data map[string]any, pack string) bool {
	if packs, ok := data["capability_packs"].([]any); ok {
		for _, item := range packs {
			if value, ok := item.(string); ok && value == pack {
				return true
			}
		}
	}
	overlays, _ := data["capability_pack_overlays"].([]any)
	for _, item := range overlays {
		overlay, ok := item.(map[string]any)
		if ok && overlay["pack"] == pack {
			return true
		}
	}
	return false
}

// ReadContractSchemaBytes reads the resolved contract schema JSON bytes from gsdHome (zip bundle or directory).
func ReadContractSchemaBytes(kind, gsdHome string, data map[string]any) ([]byte, error) {
	b, err := bundle.Open(gsdHome)
	if err == nil {
		defer func() { _ = b.Close() }()
		rel := ResolveContractSchemaRelPath(kind, data, b)
		return b.ReadFile(rel)
	}
	sp := ResolveContractSchemaPath(kind, gsdHome, data)
	return os.ReadFile(sp)
}

// ResolveContractSchemaPath resolves the best schema path for an observed contract instance.
func ResolveContractSchemaPath(kind, gsdHome string, data map[string]any) string {
	if b, err := bundle.Open(gsdHome); err == nil {
		defer func() { _ = b.Close() }()
		rel := ResolveContractSchemaRelPath(kind, data, b)
		if b.IsZip() {
			return b.SourcePath() + "::" + rel
		}
		return filepath.Join(b.SourcePath(), filepath.FromSlash(rel))
	}
	contract := SchemaContracts[kind]
	obs := observedSchemaVersion(data)
	known := make(map[string]bool, len(contract.KnownVersions))
	for _, v := range contract.KnownVersions {
		known[v] = true
	}
	if obs != nil && *obs != "" && known[*obs] {
		candidate := versionedSchemaPath(contract, gsdHome, *obs)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	curCandidate := versionedSchemaPath(contract, gsdHome, contract.CurrentVersion)
	if _, err := os.Stat(curCandidate); err == nil {
		return curCandidate
	}
	return filepath.Join(gsdHome, "schemas", contract.SchemaFile)
}

// SummarizeSchemaContract describes the observed schema contract for an installed artifact.
func SummarizeSchemaContract(kind, path string, data map[string]any) map[string]any {
	contract := SchemaContracts[kind]
	obs := observedSchemaVersion(data)
	known := make(map[string]bool, len(contract.KnownVersions))
	for _, v := range contract.KnownVersions {
		known[v] = true
	}
	var status string
	switch {
	case obs != nil && *obs == contract.CurrentVersion:
		status = "current"
	case kind == "config" && obs != nil && SupportsWave4SchemaVersion(*obs):
		status = "current"
	case kind == "config" && obs != nil && SupportsEscalationChainSchemaVersion(*obs):
		// 1.4.0 is an additive sibling of 1.3.0 (escalation.chain, unavailable_*): both are current.
		status = "current"
	case kind == "manifest" && obs != nil && (*obs == "1.1.0" || *obs == "1.2.0"):
		status = "current"
	case kind == "profile" && obs != nil && *obs == "1.2.0":
		status = "current"
	case obs != nil && known[*obs]:
		status = "known-legacy"
	case obs == nil:
		status = "missing-version"
	default:
		status = "unknown-version"
	}
	var obsVal any
	if obs != nil {
		obsVal = *obs
	}
	knownCopy := make([]string, len(contract.KnownVersions))
	copy(knownCopy, contract.KnownVersions)
	return map[string]any{
		"kind":                kind,
		"contract_name":       contract.ContractName,
		"path":                path,
		"schema_file":         contract.SchemaFile,
		"compatibility_model": contract.CompatibilityModel,
		"current_version":     contract.CurrentVersion,
		"known_versions":      knownCopy,
		"observed_version":    obsVal,
		"status":              status,
	}
}

func legacyPackWarning(kind, path, field, pack string) map[string]any {
	contract := SchemaContracts[kind]
	return map[string]any{
		"kind":            fmt.Sprintf("legacy-%s-capability-pack", kind),
		"path":            path,
		"field":           field,
		"legacy_value":    pack,
		"contract":        contract.ContractName,
		"current_version": contract.CurrentVersion,
		"message": fmt.Sprintf(
			"Installed %s still records legacy capability pack '%s'. verify-workspace treats this as compatibility drift instead of a hard schema failure.",
			contract.ContractName, pack,
		),
		"suggested_action": "Tune the installed artifact to replace legacy capability-pack records with current pack names or overlay signals.",
	}
}

func removedPackWarning(kind, path, field, pack string) map[string]any {
	contract := SchemaContracts[kind]
	return map[string]any{
		"kind":            RemovedPackWarningKind,
		"path":            path,
		"field":           field,
		"legacy_value":    pack,
		"contract":        contract.ContractName,
		"current_version": contract.CurrentVersion,
		"message": fmt.Sprintf(
			"Installed %s still records the removed capability pack '%s'. verify-workspace treats this as compatibility drift and ignores the pack instead of failing.",
			contract.ContractName, pack,
		),
		"suggested_action": fmt.Sprintf(
			"Remove the retired '%s' capability pack from the installed artifact (see the %s proposal).",
			pack, RemovedPackProposalID,
		),
	}
}

// RemovedOverlayRecordWarning returns a warning for a legacy manifest artifact record of a retired pack's overlay, or nil.
func RemovedOverlayRecordWarning(path string, index int, artifact map[string]any) map[string]any {
	if artifact == nil {
		return nil
	}
	recPath := strings.ReplaceAll(fmt.Sprint(artifact["path"]), "\\", "/")
	tmpl := strings.ReplaceAll(fmt.Sprint(artifact["template"]), "\\", "/")
	for _, info := range RemovedCapabilityPacks {
		trimmed := strings.TrimPrefix(info.OverlayTemplatePath, "templates/")
		if recPath == info.OverlayInstructionPath || tmpl == info.OverlayTemplatePath || tmpl == trimmed {
			return removedPackWarning("manifest", path, fmt.Sprintf("artifacts.%d.path", index), info.Pack)
		}
	}
	return nil
}

// RemovedPackSiteKey returns a dedupe key for a removed-capability-pack or
// legacy-{manifest,config,profile}-capability-pack warning, or "".
func RemovedPackSiteKey(warning map[string]any) string {
	if warning == nil {
		return ""
	}
	kind, _ := warning["kind"].(string)
	switch kind {
	case RemovedPackWarningKind, "legacy-manifest-capability-pack", "legacy-config-capability-pack", "legacy-profile-capability-pack":
		return fmt.Sprintf("%v|%v|%v", warning["path"], warning["field"], warning["legacy_value"])
	}
	return ""
}

type packSite struct {
	Field  string
	Pack   string
	Folded bool
}

func removedPackSites(kind string, data map[string]any) []packSite {
	if data == nil {
		return nil
	}
	var sites []packSite
	addPackList := func(prefix string, values any, itemKey string) {
		list, ok := values.([]any)
		if !ok {
			return
		}
		for idx, item := range list {
			val := item
			if itemKey != "" {
				if m, ok := item.(map[string]any); ok {
					val = m[itemKey]
				} else {
					val = nil
				}
			}
			if s, ok := val.(string); ok {
				_, retired := RemovedCapabilityPacks[s]
				_, renamed := RenamedCapabilityPacks[s]
				folded := FoldedCoreCapabilityPacks[s] || renamed
				if retired || folded {
					suffix := ""
					if itemKey != "" {
						suffix = "." + itemKey
					}
					sites = append(sites, packSite{Field: fmt.Sprintf("%s.%d%s", prefix, idx, suffix), Pack: s, Folded: folded && !retired})
				}
			}
		}
	}

	switch kind {
	case "manifest":
		addPackList("capability_packs", data["capability_packs"], "")
		addPackList("capability_pack_overlays", data["capability_pack_overlays"], "pack")
	case "config":
		addPackList("capability_packs", data["capability_packs"], "")
	case "profile":
		if recs, ok := data["harness_recommendations"].(map[string]any); ok {
			addPackList("harness_recommendations.capability_packs", recs["capability_packs"], "")
			if reasons, ok := recs["recommendation_reasons"].(map[string]any); ok {
				addPackList("harness_recommendations.recommendation_reasons.capability_packs", reasons["capability_packs"], "item")
			}
		}
		for _, info := range RemovedCapabilityPacks {
			if _, exists := data[info.ProfileBlockKey]; exists {
				sites = append(sites, packSite{Field: info.ProfileBlockKey, Pack: info.Pack})
			}
		}
	}
	return sites
}

func recordedOverlayChecksum(kind, path string, data map[string]any, overlayPath string) string {
	manifest := data
	if kind != "manifest" {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(path), "harness-manifest.yaml"))
		if err != nil {
			return ""
		}
		var loaded map[string]any
		if err := yaml.Unmarshal(raw, &loaded); err != nil {
			return ""
		}
		manifest = loaded
	}
	if manifest == nil {
		return ""
	}
	artifacts, ok := manifest["artifacts"].([]any)
	if !ok {
		return ""
	}
	for _, rawArt := range artifacts {
		art, ok := rawArt.(map[string]any)
		if !ok {
			continue
		}
		p := strings.ReplaceAll(fmt.Sprint(art["path"]), "\\", "/")
		if p == overlayPath {
			if cs, ok := art["checksum"].(string); ok {
				return cs
			}
		}
	}
	return ""
}

func retiredOverlayNeedsReview(kind, path string, data map[string]any, packs []string) bool {
	workspaceRoot := filepath.Dir(filepath.Dir(path))
	for _, pack := range packs {
		info, ok := RemovedCapabilityPacks[pack]
		if !ok {
			continue
		}
		overlay := filepath.Join(workspaceRoot, filepath.FromSlash(info.OverlayInstructionPath))
		lstat, err := os.Lstat(overlay)
		if err != nil {
			continue
		}
		if lstat.Mode()&os.ModeSymlink != 0 {
			return true
		}
		if lstat.IsDir() {
			continue
		}
		raw, err := os.ReadFile(overlay)
		if err != nil {
			return true
		}
		recorded := recordedOverlayChecksum(kind, path, data, info.OverlayInstructionPath)
		if recorded == "" {
			return true
		}
		hRaw := sha256.Sum256(raw)
		lfBytes := []byte(strings.ReplaceAll(string(raw), "\r\n", "\n"))
		hLF := sha256.Sum256(lfBytes)
		dRaw := hex.EncodeToString(hRaw[:])
		dLF := hex.EncodeToString(hLF[:])
		if recorded != dRaw && recorded != dLF {
			return true
		}
	}
	return false
}

// ClassifySchemaError classifies a schema validation error as "warning" or "strict_schema_blocker".
func ClassifySchemaError(kind, path string, data map[string]any, errText string) (string, map[string]any) {
	contract := SchemaContracts[kind]
	summary := SummarizeSchemaContract(kind, path, data)

	if missingSchemaVersionErrorRe.MatchString(errText) {
		return "warning", map[string]any{
			"kind":            fmt.Sprintf("missing-%s-schema-version", kind),
			"path":            path,
			"contract":        contract.ContractName,
			"current_version": contract.CurrentVersion,
			"message": fmt.Sprintf(
				"Installed %s omits schema_version. verify-workspace treats this as compatibility drift instead of a hard schema failure.",
				contract.ContractName,
			),
			"suggested_action": fmt.Sprintf(
				"Backfill schema_version: %s or regenerate the artifact from the current contract.",
				contract.CurrentVersion,
			),
		}
	}

	if kind == "manifest" || kind == "config" || kind == "profile" {
		if m := legacyCapabilityPackErrorRe.FindStringSubmatch(errText); m != nil {
			fieldPath, pack := m[1], m[2]
			if _, retired := RemovedCapabilityPacks[pack]; retired {
				return "warning", removedPackWarning(kind, path, fieldPath, pack)
			}
			if LegacyUnsupportedPacks[pack] {
				return "warning", legacyPackWarning(kind, path, fieldPath, pack)
			}
		}
	}

	if kind == "profile" {
		if m := legacyDriftCategoryErrorRe.FindStringSubmatch(errText); m != nil {
			category := m[1]
			if LegacyDriftCategories[category] {
				return "warning", map[string]any{
					"kind":            "legacy-profile-drift-category",
					"path":            path,
					"legacy_value":    category,
					"contract":        contract.ContractName,
					"current_version": contract.CurrentVersion,
					"message": fmt.Sprintf(
						"Workspace profile drift report still uses legacy category '%s'. verify-workspace treats this as compatibility drift instead of a hard schema failure.",
						category,
					),
					"suggested_action": "Tune the workspace profile drift report into the current category taxonomy or regenerate it from fresh discovery.",
				}
			}
		}
	}

	return "strict_schema_blocker", map[string]any{
		"kind":             fmt.Sprintf("invalid-%s-schema", kind),
		"path":             path,
		"contract":         summary["contract_name"],
		"observed_version": summary["observed_version"],
		"current_version":  summary["current_version"],
		"message":          errText,
	}
}

// CollectContractStateWarnings collects compatibility findings that do not naturally arise from schema validation.
func CollectContractStateWarnings(kind, path string, data map[string]any) []map[string]any {
	var warnings []map[string]any
	for _, site := range removedPackSites(kind, data) {
		if site.Folded {
			warnings = append(warnings, legacyPackWarning(kind, path, site.Field, site.Pack))
			continue
		}
		warnings = append(warnings, removedPackWarning(kind, path, site.Field, site.Pack))
	}
	if kind == "config" {
		if found, _ := lookupNested(data, "backlog.prefix_map"); found {
			contract := SchemaContracts[kind]
			warnings = append(warnings, map[string]any{
				"kind":             "legacy-config-key",
				"path":             path,
				"field":            "backlog.prefix_map",
				"legacy_value":     "backlog.prefix_map",
				"contract":         contract.ContractName,
				"current_version":  contract.CurrentVersion,
				"message":          "Installed config still uses backlog.prefix_map. verify-workspace treats this as compatibility drift instead of a hard schema failure.",
				"suggested_action": "Rename backlog.prefix_map to backlog.suffix_map while preserving the existing child values.",
			})
		}
	}
	return warnings
}

// PlanSchemaContractMigrations plans version-aware migration proposals for a schema-bearing artifact.
func PlanSchemaContractMigrations(kind, path string, data map[string]any, findings []map[string]any) []map[string]any {
	contract := SchemaContracts[kind]
	summary := SummarizeSchemaContract(kind, path, data)
	status, _ := summary["status"].(string)
	obsVal := summary["observed_version"]
	obsStr, hasObs := obsVal.(string)

	var proposals []map[string]any
	for _, rule := range ContractMigrations[kind] {
		if rule.Status != "" && status != rule.Status {
			continue
		}
		if rule.FromVersion == nil {
			if hasObs {
				continue
			}
		} else if *rule.FromVersion != "*" {
			if !hasObs || obsStr != *rule.FromVersion {
				continue
			}
		}

		var evidence []map[string]any
		if rule.WarningKind != "" {
			for _, f := range findings {
				if f["kind"] == rule.WarningKind {
					evidence = append(evidence, f)
				}
			}
			if len(evidence) == 0 {
				continue
			}
		}

		if rule.FieldPath != "" {
			found, val := lookupNested(data, rule.FieldPath)
			if !found {
				continue
			}
			evidence = append(evidence, map[string]any{
				"kind":  "field-presence",
				"path":  path,
				"field": rule.FieldPath,
				"value": val,
			})
		}

		toVer := rule.ToVersion
		if toVer == "" {
			toVer = contract.CurrentVersion
		}
		changedCopy := make([]string, len(rule.ChangedFields))
		copy(changedCopy, rule.ChangedFields)

		proposal := map[string]any{
			"proposal_id":    rule.ProposalID,
			"contract":       contract.ContractName,
			"path":           path,
			"from_version":   obsVal,
			"to_version":     toVer,
			"status":         status,
			"severity":       rule.Severity,
			"summary":        rule.Summary,
			"changed_fields": changedCopy,
			"action":         rule.Action,
			"manual_review":  rule.ManualReview,
		}
		if len(evidence) > 0 {
			proposal["evidence"] = evidence
			legacySet := make(map[string]bool)
			for _, item := range evidence {
				if lv, ok := item["legacy_value"]; ok && lv != nil {
					legacySet[fmt.Sprint(lv)] = true
				}
			}
			if len(legacySet) > 0 {
				var legacyValues []string
				for lv := range legacySet {
					legacyValues = append(legacyValues, lv)
				}
				sort.Strings(legacyValues)
				proposal["legacy_values"] = legacyValues
				if rule.WarningKind == RemovedPackWarningKind && retiredOverlayNeedsReview(kind, path, data, legacyValues) {
					proposal["manual_review"] = true
				}
			}
		}
		proposals = append(proposals, proposal)
	}
	return proposals
}

// ResolveValidationGatesSchemaPath resolves the versioned validation-gates schema, falling back to the pointer.
func ResolveValidationGatesSchemaPath(gsdHome string) string {
	versioned := filepath.Join(gsdHome, "schemas", ValidationGatesSchemaDir, ValidationGatesSchemaVersion+".schema.json")
	if _, err := os.Stat(versioned); err == nil {
		return versioned
	}
	pointer := filepath.Join(gsdHome, "schemas", "validation-gates.schema.json")
	if _, err := os.Stat(pointer); err == nil {
		return pointer
	}
	return ""
}
