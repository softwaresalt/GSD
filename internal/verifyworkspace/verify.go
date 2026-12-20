// Package verifyworkspace implements deterministic workspace harness verification and staged rendering.
package verifyworkspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/backlogsuf"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/modelrouting"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"github.com/softwaresalt/GSD/internal/startupscript"
	"gopkg.in/yaml.v3"
)

// VerifySummary holds summary check counts for VerifyReport.
type VerifySummary struct {
	TotalChecks int `json:"total_checks"`
	Passed      int `json:"passed"`
	Failed      int `json:"failed"`
	Warnings    int `json:"warnings"`
}

// VerifyReport wraps the full verification report map with convenient typed summary fields.
type VerifyReport struct {
	Status  string         `json:"status"`
	Summary VerifySummary  `json:"summary"`
	Raw     map[string]any `json:"raw"`
}

var (
	placeholderTokenRe            = regexp.MustCompile(`\{\{[A-Z][A-Z0-9_]*\}\}`)
	frontmatterLeadRe             = regexp.MustCompile(`(?s)^---[ \t]*\r?\n(.*?)\r?\n---[ \t]*\r?\n`)
	verifyWorkspaceCommandContext = exec.CommandContext

	retrievalEnforcedPacks = map[string]bool{
		"agent-engram":  true,
		"kbdb":          true,
		"graphtor-docs": true,
	}
	workspaceSourceTemplates = map[string]bool{
		"workspace merge install":         true,
		"workspace deliberation template": true,
	}
	defaultSuffixes = map[string]string{
		"feature":      "F",
		"chore":        "C",
		"task":         "T",
		"spike":        "SP",
		"deliberation": "D",
		"bug":          "B",
		"epic":         "E",
		"subtask":      "ST",
		"shipment":     "S",
	}
	operationVariables = map[string]string{
		"create_task":        "OP_CREATE_MCP",
		"list_tasks":         "OP_LIST_MCP",
		"get_task":           "OP_GET_MCP",
		"update_task":        "OP_UPDATE_MCP",
		"move_task":          "OP_MOVE_MCP",
		"search_tasks":       "OP_SEARCH_MCP",
		"complete_task":      "OP_COMPLETE_MCP",
		"sync_index":         "OP_SYNC_INDEX_MCP",
		"create_shipment":    "OP_CREATE_SHIPMENT_MCP",
		"get_shipment":       "OP_GET_SHIPMENT_MCP",
		"list_shipments":     "OP_LIST_SHIPMENTS_MCP",
		"claim_shipment":     "OP_CLAIM_SHIPMENT_MCP",
		"ship_shipment":      "OP_SHIP_SHIPMENT_MCP",
		"add_to_shipment":    "OP_ADD_TO_SHIPMENT_MCP",
		"add_dependency":     "OP_ADD_DEPENDENCY_MCP",
		"return_blocked":     "OP_RETURN_BLOCKED_MCP",
		"archive_item":       "OP_ARCHIVE_ITEM_MCP",
		"create_checkpoint":  "OP_CREATE_CHECKPOINT_MCP",
		"list_checkpoints":   "OP_LIST_CHECKPOINTS_MCP",
		"get_checkpoint":     "OP_GET_CHECKPOINT_MCP",
		"resolve_checkpoint": "OP_RESOLVE_CHECKPOINT_MCP",
		"poll_hook_events":   "OP_POLL_HOOK_EVENTS_MCP",
		"ack_hook_events":    "OP_ACK_HOOK_EVENTS_MCP",
	}
	cliOperationVariables = map[string]string{
		"create_task":   "OP_CREATE_CLI",
		"list_tasks":    "OP_LIST_CLI",
		"get_task":      "OP_GET_CLI",
		"update_task":   "OP_UPDATE_CLI",
		"move_task":     "OP_MOVE_CLI",
		"search_tasks":  "OP_SEARCH_CLI",
		"complete_task": "OP_COMPLETE_CLI",
		"sync_index":    "OP_SYNC_INDEX_CLI",
		"archive_item":  "OP_ARCHIVE_ITEM_CLI",
	}
	coreOperations = map[string]bool{
		"create_task":   true,
		"list_tasks":    true,
		"get_task":      true,
		"update_task":   true,
		"move_task":     true,
		"delete_task":   true,
		"search_tasks":  true,
		"complete_task": true,
	}
	statusVariables = map[string][]string{
		"STATUS_QUEUED":  {"queued", "todo"},
		"STATUS_ACTIVE":  {"active", "in_progress"},
		"STATUS_DONE":    {"done"},
		"STATUS_BLOCKED": {"blocked"},
	}
	fieldVariables = map[string][]string{
		"FIELD_TASK_ID":     {"task_id", "id"},
		"FIELD_TITLE":       {"title"},
		"FIELD_STATUS":      {"status"},
		"FIELD_LABELS":      {"labels"},
		"FIELD_PARENT_ID":   {"parent_id"},
		"FIELD_TYPE":        {"item_type", "artifact_type", "type"},
		"FIELD_DESCRIPTION": {"description"},
	}
	cpeRelativePath     = ".github/instructions/capability-pack-enforcement.instructions.md"
	cpeRouteBegin       = "<!-- BEGIN:capability-pack-routes -->"
	cpeRouteEnd         = "<!-- END:capability-pack-routes -->"
	cpeDeferBegin       = "<!-- BEGIN:capability-pack-deferral -->"
	cpeDeferEnd         = "<!-- END:capability-pack-deferral -->"
	cpeSafeguardMarkers = []string{
		"<!-- safeguard:pack-deferral -->",
		"<!-- safeguard:direct-search-exemptions -->",
		"<!-- safeguard:per-phase-health-reuse -->",
		"<!-- safeguard:internal-no-public-web -->",
	}
	codeFenceRe = regexp.MustCompile("^[ \\t]*```")
)

type portabilityRule struct {
	rule     string
	re       *regexp.Regexp
	severity string
	message  string
}

var portabilityRules = []portabilityRule{
	{
		rule:     "hardcoded_user_home",
		re:       regexp.MustCompile(`~/\.[a-zA-Z]|%USERPROFILE%|%APPDATA%|C:\\Users\\`),
		severity: "P1",
		message:  "Hardcoded home or user-profile path detected; use an env var or runtime path resolution instead",
	},
	{
		rule:     "local_agents_dir",
		re:       regexp.MustCompile(`\.github/local-agents`),
		severity: "P1",
		message:  ".github/local-agents is injected at runtime by start scripts, not a stable harness artifact location",
	},
	{
		rule:     "hardcoded_ah_home",
		re:       regexp.MustCompile(`~/\.gsd|~\\\.gsd`),
		severity: "P1",
		message:  "Hardcoded gsd home path detected; use GSD_HOME env var or runtime resolution",
	},
}

var portabilityAllowList = map[[2]string]bool{
	{"hardcoded_user_home", ".github/agents/auto-mergeinstall.agent.md"}:   true,
	{"local_agents_dir", ".github/agents/auto-mergeinstall.agent.md"}:      true,
	{"hardcoded_ah_home", ".github/agents/auto-mergeinstall.agent.md"}:     true,
	{"hardcoded_user_home", ".github/agents/auto-tune.agent.md"}:           true,
	{"hardcoded_ah_home", ".github/agents/auto-tune.agent.md"}:             true,
	{"hardcoded_user_home", ".github/skills/install-harness/SKILL.md"}:     true,
	{"local_agents_dir", ".github/skills/install-harness/SKILL.md"}:        true,
	{"hardcoded_ah_home", ".github/skills/install-harness/SKILL.md"}:       true,
	{"hardcoded_user_home", ".github/skills/tune-harness/SKILL.md"}:        true,
	{"local_agents_dir", ".github/skills/tune-harness/SKILL.md"}:           true,
	{"hardcoded_ah_home", ".github/skills/tune-harness/SKILL.md"}:          true,
	{"hardcoded_user_home", ".github/skills/workspace-discovery/SKILL.md"}: true,
	{"local_agents_dir", ".github/skills/workspace-discovery/SKILL.md"}:    true,
	{"hardcoded_user_home", ".github/copilot-instructions.md"}:             true,
	{"hardcoded_ah_home", ".github/copilot-instructions.md"}:               true,
}

func loadYAMLFile(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var loaded any
	if err := yaml.Unmarshal(raw, &loaded); err != nil {
		return nil, err
	}
	if loaded == nil {
		return map[string]any{}, nil
	}
	m, ok := loaded.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected YAML mapping at root of %s", path)
	}
	return m, nil
}

func schemaErrorsFromBytes(raw []byte, label string, data map[string]any) []string {
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return []string{fmt.Sprintf("<root>: invalid schema JSON %s: %v", label, err)}
	}
	vErrs := jsonschema.Validate(schema, data)
	out := make([]string, len(vErrs))
	for i, ve := range vErrs {
		out[i] = fmt.Sprintf("%s: %s", ve.DotPath(), ve.Message)
	}
	return out
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func emptyLearningSignals() map[string]any {
	return map[string]any{
		"compound_patterns":    []any{},
		"promotion_candidates": []any{},
		"observation_patterns": []any{},
		"closure_patterns":     []any{},
	}
}

func yamlFlowList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	parts := make([]string, len(items))
	for i, item := range items {
		b, _ := json.Marshal(item)
		parts[i] = string(b)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func yamlFlowMap(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		v := m[k]
		if v == nil {
			parts[i] = fmt.Sprintf("%s: null", k)
		} else {
			b, _ := json.Marshal(fmt.Sprintf("%v", v))
			parts[i] = fmt.Sprintf("%s: %s", k, string(b))
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func posixQuotedList(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "'" + strings.ReplaceAll(item, "'", `'\''`) + "'"
	}
	return strings.Join(parts, " ")
}

func powershellQuotedList(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "'" + strings.ReplaceAll(item, "'", "''") + "'"
	}
	return strings.Join(parts, ", ")
}

func resolveDefaultBranch(workspacePath string) string {
	return resolveDefaultBranchContext(context.Background(), workspacePath)
}

func resolveDefaultBranchContext(ctx context.Context, workspacePath string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := verifyWorkspaceCommandContext(
		ctx, "git", "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD",
	)
	cmd.Dir = workspacePath
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil {
		ref := strings.TrimSpace(out.String())
		if idx := strings.LastIndex(ref, "/"); idx >= 0 {
			return ref[idx+1:]
		}
	}
	return "main"
}

func deriveRouteFamilyVariables(mr map[string]any) map[string]string {
	vars := make(map[string]string)
	tierDefaults := map[string][3]string{
		"tier1": {"MODEL_ROUTING_TIER1", "TIER_1", "gpt-5.4-mini"},
		"tier2": {"MODEL_ROUTING_TIER2", "TIER_2", "claude-sonnet-5"},
		"tier3": {"MODEL_ROUTING_TIER3", "TIER_3", "claude-opus-5"},
	}
	for tierKey, info := range tierDefaults {
		modelVar, prefix, ownDefault := info[0], info[1], info[2]
		td := modelrouting.TierDict(mr, tierKey)
		modelVal := strOr(td["model"], strOr(td["model_family"], ownDefault))
		famVal := strOr(td["model_family"], strOr(td["model"], ownDefault))
		provVal := strOr(td["model_provider"], "")
		effVal := strOr(td["reasoning_effort"], "")
		ctVal := strOr(td["context_tier"], "default")
		vars[modelVar] = modelVal
		vars[prefix+"_FAMILY"] = famVal
		vars[prefix+"_PROVIDER"] = provVal
		vars[prefix+"_REASONING_EFFORT"] = effVal
		vars[prefix+"_CONTEXT_TIER"] = ctVal
	}

	cfg := map[string]any{"model_routing": mr}
	orch := modelrouting.ResolveSite(cfg, "orchestrator", "route", nil, nil)
	vars["ORCHESTRATOR_FAMILY"] = orch.ModelFamily
	vars["ORCHESTRATOR_PROVIDER"] = orch.ModelProvider
	vars["ORCHESTRATOR_REASONING_EFFORT"] = orch.ReasoningEffort
	vars["ORCHESTRATOR_CONTEXT_TIER"] = orch.ContextTier

	for _, role := range []string{"stage", "ship"} {
		fallbackKey := modelrouting.RoleDefaultTier[role]
		res := modelrouting.ResolveSite(cfg, role, "route", nil, nil)
		prefix := strings.ToUpper(role)
		fam := res.ModelFamily
		if fam == "" {
			fam = modelrouting.TierOwnFamilyDefault[fallbackKey]
		}
		vars[prefix+"_FAMILY"] = fam
		vars[prefix+"_PROVIDER"] = res.ModelProvider
		vars[prefix+"_REASONING_EFFORT"] = res.ReasoningEffort
		vars[prefix+"_CONTEXT_TIER"] = res.ContextTier
	}

	rawFields := [][2]string{
		{"model_family", "FAMILY"},
		{"model_provider", "PROVIDER"},
		{"reasoning_effort", "REASONING_EFFORT"},
		{"context_tier", "CONTEXT_TIER"},
	}
	flatEsc, _ := mr["escalation"].(map[string]any)
	for _, rf := range rawFields {
		vars["LEGACY_ESCALATION_"+rf[1]] = rawEscField(flatEsc, rf[0])
	}
	for _, role := range []string{"stage", "ship"} {
		rb, _ := mr[role].(map[string]any)
		var nested map[string]any
		if rb != nil {
			nested, _ = rb["escalation"].(map[string]any)
		}
		prefix := strings.ToUpper(role)
		hasChain := false
		if nested != nil {
			if chainRaw, ok := nested["chain"].([]any); ok && len(chainRaw) > 0 {
				hasChain = true
				cb, _ := json.Marshal(chainRaw)
				vars[prefix+"_ESCALATION_CHAIN_YAML"] = string(cb)
			} else if chainMaps, ok := nested["chain"].([]map[string]any); ok && len(chainMaps) > 0 {
				hasChain = true
				cb, _ := json.Marshal(chainMaps)
				vars[prefix+"_ESCALATION_CHAIN_YAML"] = string(cb)
			}
		}
		if hasChain {
			vars[prefix+"_ESCALATION_DIRECT_PREFIX"] = "# "
			for _, rf := range rawFields {
				vars[prefix+"_ESCALATION_"+rf[1]] = ""
			}
		} else {
			vars[prefix+"_ESCALATION_CHAIN_YAML"] = ""
			vars[prefix+"_ESCALATION_DIRECT_PREFIX"] = ""
			for _, rf := range rawFields {
				vars[prefix+"_ESCALATION_"+rf[1]] = rawEscField(nested, rf[0])
			}
		}
	}

	if ur := toStrSlice(mr["unavailable_routes"]); len(ur) > 0 {
		vars["UNAVAILABLE_ROUTES_YAML"] = yamlFlowList(ur)
	} else {
		vars["UNAVAILABLE_ROUTES_YAML"] = ""
	}
	if uf := toStrSlice(mr["unavailable_families"]); len(uf) > 0 {
		vars["UNAVAILABLE_FAMILIES_YAML"] = yamlFlowList(uf)
	} else {
		vars["UNAVAILABLE_FAMILIES_YAML"] = ""
	}

	t3Fallback := modelrouting.TierFallbackDict(mr, "tier3")
	vars["ESCALATION_FAMILY"] = resolveSubField(flatEsc, t3Fallback, "model_family")
	vars["ESCALATION_PROVIDER"] = resolveSubField(flatEsc, t3Fallback, "model_provider")
	vars["ESCALATION_REASONING_EFFORT"] = resolveSubField(flatEsc, t3Fallback, "reasoning_effort")
	escCT := resolveSubField(flatEsc, t3Fallback, "context_tier")
	if escCT == "" {
		escCT = "default"
	}
	vars["ESCALATION_CONTEXT_TIER"] = escCT
	return vars
}

func rawEscField(route map[string]any, field string) string {
	if route == nil {
		return ""
	}
	if s, ok := route[field].(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return ""
}

func resolveSubField(primary, fallback map[string]any, field string) string {
	if primary != nil {
		if s, ok := primary[field].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	if fallback != nil {
		if s, ok := fallback[field].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func strOr(v any, fallback string) string {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

// SupportedCapabilityPacks lists the external-tool capability packs; it must match
// templates/packs/capability-pack-registry.yaml.
var SupportedCapabilityPacks = map[string]bool{
	"agent-engram": true,
	"backlogit":    true,
	"kbdb":         true,
	"testdrive":    true,
}

// FoldedCorePacks lists the former internal packs folded into the core harness.
var FoldedCorePacks = schemacontracts.FoldedCoreCapabilityPacks

// IsSupportedCapabilityPack reports whether packID is an external-tool capability pack.
func IsSupportedCapabilityPack(packID string) bool {
	return SupportedCapabilityPacks[packID]
}

// IsFoldedCorePack reports whether packID is a folded core pack rather than a capability pack.
func IsFoldedCorePack(packID string) bool {
	return schemacontracts.FoldedCoreCapabilityPacks[packID]
}

func profileSourceRoots(profile map[string]any) []string {
	structure, _ := profile["structure"].(map[string]any)
	rawRoots := toStrSlice(structure["source_dirs"])
	if len(rawRoots) == 0 {
		if layout, ok := structure["source_layout"].(string); ok {
			rawRoots = strings.Split(layout, ",")
		}
	}
	var roots []string
	seen := map[string]bool{}
	for _, r := range rawRoots {
		r = strings.TrimSuffix(strings.TrimSpace(filepath.ToSlash(r)), "/")
		if r != "" && !seen[r] {
			seen[r] = true
			roots = append(roots, r)
		}
	}
	return roots
}

// deriveSourceGlob builds the source glob across every source root declared in the
// workspace profile structure block, falling back to the single SOURCE_DIR.
func deriveSourceGlob(profile map[string]any, sourceDir, fileExt string) string {
	roots := profileSourceRoots(profile)
	ext := fileExt
	if strings.ToLower(strOr(languagesPrimary(profile), "")) == "typescript" {
		ext = "{ts,tsx}"
	}
	if len(roots) > 1 {
		return "{" + strings.Join(roots, ",") + "}/**/*." + ext
	}
	return strings.TrimSuffix(strOr(sourceDir, "src"), "/") + "/**/*." + ext
}

func deriveCopilotReviewScope(profile map[string]any, sourceDir string) string {
	roots := profileSourceRoots(profile)
	if len(roots) == 0 {
		roots = []string{strings.TrimSuffix(strings.TrimSpace(filepath.ToSlash(sourceDir)), "/")}
	}
	const reviewPaths = "docs/reviews/**,.github/skills/review/**,.github/skills/plan-review/**,.github/agents/**"
	patterns := make([]string, 0, len(roots)+1)
	for _, root := range roots {
		if root == "." || !fs.ValidPath(root) || strings.ContainsAny(root, "\\:*?[]{}',\r\n") {
			// A root-level or unknown layout must retain hosted review coverage.
			return "**"
		}
		patterns = append(patterns, root+"/**")
	}
	return strings.Join(append(patterns, reviewPaths), ",")
}

func languagesPrimary(profile map[string]any) string {
	languages, _ := profile["languages"].(map[string]any)
	return strOr(languages["primary"], "")
}

func securityDefaults(lang string) (string, string) {
	const common = "No hardcoded credentials or tokens; least-privilege workflow permissions; input validation on instruction and hook surfaces"
	switch strings.ToLower(lang) {
	case "go":
		return common, "Command injection via exec.Command; path traversal and symlink or reparse escapes; unsafe deserialization; hardcoded secrets; SSRF in HTTP clients"
	case "python":
		return common, "Code execution via eval, exec, or os.system; unsafe deserialization via pickle.loads or yaml.load; subprocess with shell=True; path traversal; hardcoded secrets; SSRF in HTTP clients"
	case "typescript":
		return common, "XSS via innerHTML or dangerouslySetInnerHTML; command injection via child_process.exec; eval or new Function; prototype pollution; path traversal; hardcoded secrets; SSRF in HTTP clients"
	case "rust":
		return common, "Memory-safety violations in unsafe blocks; command injection via std::process::Command; path traversal and symlink escapes; unsafe deserialization; hardcoded secrets; SSRF in HTTP clients"
	}
	return common, "Command or code injection; path traversal and symlink escapes; unsafe deserialization; hardcoded secrets; SSRF in HTTP clients"
}

func fileExtForLanguage(lang string) string {
	switch strings.ToLower(lang) {
	case "go":
		return "go"
	case "python":
		return "py"
	case "rust":
		return "rs"
	case "typescript":
		return "ts"
	}
	return "*"
}

func toStrSlice(v any) []string {
	switch arr := v.(type) {
	case []string:
		return arr
	case []any:
		var out []string
		for _, item := range arr {
			if item != nil {
				out = append(out, fmt.Sprintf("%v", item))
			}
		}
		return out
	}
	return nil
}

func deriveTemplateVariables(
	workspacePath string,
	manifest, config, profile, registry map[string]any,
	configAuthoritative bool,
) map[string]string {
	return deriveTemplateVariablesContext(
		context.Background(), workspacePath, manifest, config, profile, registry,
		configAuthoritative,
	)
}

func deriveTemplateVariablesContext(
	ctx context.Context,
	workspacePath string,
	manifest, config, profile, registry map[string]any,
	configAuthoritative bool,
) map[string]string {
	vars := make(map[string]string)
	if vu, ok := manifest["variables_used"].(map[string]any); ok {
		for k, v := range vu {
			if v != nil {
				vars[k] = fmt.Sprintf("%v", v)
			}
		}
	}
	setDef := func(k, v string) {
		if _, exists := vars[k]; !exists {
			vars[k] = v
		}
	}

	// Legacy manifests record GRAPHTOR_* values; seed any missing canonical KBDB_* variable from its
	// saved legacy equivalent so existing installations keep rendering the operator-resolved values.
	for k, v := range vars {
		if rest, ok := strings.CutPrefix(k, "GRAPHTOR_"); ok {
			setDef("KBDB_"+rest, v)
		}
	}
	// The rendered .env.local kbdb block is empty unless a recorded value supplies it.
	setDef("KBDB_ENV_BLOCK", "")
	setDef("BACKLOGIT_WORKSPACE_OVERRIDE", "")
	setDef("PROJECT_NAME", filepath.Base(workspacePath))
	setDef("DATE", time.Now().UTC().Format("2006-01-02"))
	setDef("CIRCUIT_BREAKER_COOLDOWN", "5 minutes")
	if sv := strOr(config["schema_version"], ""); sv != "" {
		vars["CONFIG_SCHEMA_VERSION"] = sv
	} else {
		setDef("CONFIG_SCHEMA_VERSION", "1.3.0")
	}

	configPacks := toStrSlice(config["capability_packs"])
	manifestPacks := toStrSlice(manifest["capability_packs"])
	packs := manifestPacks
	if len(packs) == 0 {
		packs = configPacks
	}
	if len(packs) > 0 {
		setDef("CAPABILITY_PACKS", strings.Join(packs, ","))
	}
	clCfg, _ := config["continuous_learning"].(map[string]any)
	setDef("CONTINUOUS_LEARNING_DIR", strOr(clCfg["directory"], ".gsd/continuous-learning"))

	mr, _ := config["model_routing"].(map[string]any)
	if mr == nil {
		mr = map[string]any{}
	}
	routeVars := deriveRouteFamilyVariables(mr)
	overrides, _ := config["overrides"].(map[string]any)
	if configAuthoritative {
		for k, v := range routeVars {
			vars[k] = v
			if overrides != nil {
				if ov, ok := overrides[k]; ok && ov != nil {
					vars[k] = fmt.Sprintf("%v", ov)
				}
			}
		}
	} else {
		for k, v := range routeVars {
			setDef(k, v)
		}
	}

	anchor, _ := mr["anchor_review"].(map[string]any)
	anchorValues := map[string]string{
		"ANCHOR_REVIEW_PROVIDER":         strOr(anchor["model_provider"], "openai"),
		"ANCHOR_REVIEW_FAMILY":           strOr(anchor["model_family"], "gpt-5.6-sol"),
		"ANCHOR_REVIEW_REASONING_EFFORT": strOr(anchor["reasoning_effort"], "high"),
	}
	for key, value := range anchorValues {
		if configAuthoritative {
			vars[key] = value
		} else {
			setDef(key, value)
		}
	}

	testdriveCfg, _ := config["testdrive"].(map[string]any)
	if testdriveCfg == nil {
		testdriveCfg, _ = profile["testdrive"].(map[string]any)
	}
	setDef("TESTDRIVE_BINARY_PATH", strOr(testdriveCfg["binary_path"], ".bin/testdrive"))

	presetBytes, _ := json.Marshal(strOr(config["preset"], "standard"))
	setDef("INSTALL_PRESET", string(presetBytes))
	pspBytes, _ := json.Marshal(strOr(config["primary_stack_pack"], "web-app"))
	setDef("PRIMARY_STACK_PACK", string(pspBytes))

	stackPacks := toStrSlice(config["stack_packs"])
	if len(stackPacks) == 0 {
		stackPacks = []string{"web-app", "deployable-service"}
	}
	setDef("STACK_PACKS_YAML", yamlFlowList(stackPacks))

	installLayers := toStrSlice(config["install_layers"])
	if len(installLayers) == 0 {
		installLayers = []string{"foundation", "instructions", "workflow", "review", "runtime", "backlog", "knowledge"}
	}
	setDef("INSTALL_LAYERS_YAML", yamlFlowList(installLayers))
	setDef("CAPABILITY_PACKS_YAML", yamlFlowList(packs))
	setDef("HARNESS_OVERRIDES_YAML", yamlFlowMap(overrides))

	sidecars := toStrSlice(config["sidecars"])
	if len(sidecars) == 0 {
		packToSidecar := map[string]string{
			"backlogit":     "backlogit",
			"agent-engram":  "engram",
			"graphtor-docs": "kbdb",
			"kbdb":          "kbdb",
		}
		for _, p := range packs {
			if sc, ok := packToSidecar[p]; ok {
				sidecars = append(sidecars, sc)
			}
		}
	}
	setDef("ENABLED_SIDECARS_YAML", yamlFlowList(sidecars))
	setDef("ENABLED_SIDECARS_PS1", powershellQuotedList(sidecars))
	setDef("ENABLED_SIDECARS_SH", posixQuotedList(sidecars))

	aiTools, _ := config["ai_tools"].(map[string]any)
	copilotCLI, _ := aiTools["copilot_cli"].(map[string]any)
	copilotArgs := toStrSlice(copilotCLI["args"])
	setDef("COPILOT_CLI_ARGS_YAML", yamlFlowList(copilotArgs))
	setDef("COPILOT_CLI_ARGS_PS1", powershellQuotedList(copilotArgs))
	setDef("COPILOT_CLI_ARGS_SH", posixQuotedList(copilotArgs))

	setDef("DEFAULT_BRANCH", resolveDefaultBranchContext(ctx, workspacePath))

	backlogCfg, _ := config["backlog"].(map[string]any)
	renderRawBacklogField := func(key string, value any, present bool, defaultValue any) string {
		if !present {
			value = defaultValue
			if value == nil {
				return ""
			}
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return ""
		}
		return "  " + key + ": " + string(raw)
	}
	value, present := backlogCfg["verified_cascade_minor_lines"]
	vars["BACKLOG_VERIFIED_CASCADE_MINOR_LINES_YAML"] = renderRawBacklogField("verified_cascade_minor_lines", value, present, nil)
	value, present = backlogCfg["verified_minor_lines"]
	vars["BACKLOG_VERIFIED_MINOR_LINES_YAML"] = renderRawBacklogField("verified_minor_lines", value, present, nil)
	value, present = backlogCfg["min_version"]
	vars["BACKLOG_MIN_VERSION"] = renderRawBacklogField("min_version", value, present, nil)
	value, present = backlogCfg["min_cascade_version"]
	vars["BACKLOG_MIN_CASCADE_VERSION"] = renderRawBacklogField("min_cascade_version", value, present, nil)
	value, present = backlogCfg["engine_compatibility"]
	vars["BACKLOG_ENGINE_COMPATIBILITY_YAML"] = renderRawBacklogField("engine_compatibility", value, present, nil)
	suffixMap, _ := backlogCfg["suffix_map"].(map[string]any)
	for k, def := range defaultSuffixes {
		pk := "PREFIX_" + strings.ToUpper(k)
		sk := "SUFFIX_" + strings.ToUpper(k)
		val := strOr(suffixMap[k], strOr(vars[pk], strOr(vars[sk], def)))
		setDef(pk, val)
		setDef(sk, val)
	}

	docsCfg, _ := config["docs"].(map[string]any)
	docsRoot := strOr(docsCfg["root"], strOr(vars["DOCS_ROOT"], "docs"))
	docsSubdirs, _ := docsCfg["subdirectories"].(map[string]any)
	docsDefaults := map[string]string{
		"COMPOUND":      "compound",
		"PLANS":         "plans",
		"DECISIONS":     "decisions",
		"MEMORY":        "memory",
		"CLOSURE":       "closure",
		"DESIGN_DOCS":   "design-docs",
		"PRODUCT_SPECS": "product-specs",
	}
	setDef("DOCS_ROOT", docsRoot)
	for suf, def := range docsDefaults {
		cfgKey := strings.ToLower(suf)
		sub := strOr(docsSubdirs[cfgKey], strOr(vars["DOCS_"+suf+"_DIR"], def))
		setDef("DOCS_"+suf+"_DIR", sub)
		setDef("DOCS_"+suf, docsRoot+"/"+sub)
	}

	strictSafety, _ := config["strict_safety"].(map[string]any)
	ssEnabled := "false"
	if strictSafety != nil {
		if b, ok := strictSafety["enabled"].(bool); ok && b {
			ssEnabled = "true"
		}
	}
	setDef("STRICT_SAFETY_ENABLED", ssEnabled)

	clCapture := "false"
	if clCfg != nil {
		if b, ok := clCfg["capture_hooks"].(bool); ok && b {
			clCapture = "true"
		}
	}
	setDef("CONTINUOUS_LEARNING_CAPTURE_HOOKS", clCapture)
	setDef("CONTINUOUS_LEARNING_ENVIRONMENT_ADAPTER", strOr(clCfg["environment_adapter"], "none"))
	promThresh := "3"
	if clCfg != nil && clCfg["promotion_threshold"] != nil {
		promThresh = fmt.Sprintf("%v", clCfg["promotion_threshold"])
	}
	setDef("CONTINUOUS_LEARNING_PROMOTION_THRESHOLD", promThresh)

	kbdbCfg, _ := profile["kbdb"].(map[string]any)
	if kbdbCfg == nil {
		kbdbCfg, _ = profile["graphtor_docs"].(map[string]any)
	}
	kSources := strOr(kbdbCfg["sources_path"], "")
	if kSources == "" {
		kSources = ".kbdb/config/sources.yaml"
		for _, cand := range []string{".kbdb/config/sources.yaml", ".kbdb/sources.yaml", ".graphtor/config/sources.yaml", ".graphtor/sources.yaml"} {
			if _, err := os.Stat(filepath.Join(workspacePath, filepath.FromSlash(cand))); err == nil {
				kSources = cand
				break
			}
		}
	}
	setDef("KBDB_SOURCES_PATH", kSources)
	setDef("GRAPHTOR_SOURCES_PATH", kSources)

	kBin := strOr(kbdbCfg["binary_path"], "")
	if kBin == "" {
		if runtime.GOOS == "windows" {
			kBin = ".bin/kbdb.exe"
		} else {
			kBin = ".bin/kbdb"
		}
	}
	setDef("KBDB_BINARY_PATH", kBin)
	setDef("GRAPHTOR_BINARY_PATH", kBin)

	languages, _ := profile["languages"].(map[string]any)
	buildCfg, _ := profile["build"].(map[string]any)
	testCfg, _ := profile["test"].(map[string]any)
	lintCfg, _ := profile["lint"].(map[string]any)
	formatCfg, _ := profile["format"].(map[string]any)
	ciCfg, _ := profile["ci"].(map[string]any)

	if primLang := strOr(languages["primary"], ""); primLang != "" {
		setDef("PRIMARY_LANGUAGE", primLang)
		setDef("PRIMARY_LANGUAGE_LOWER", strings.ToLower(primLang))
		ld := languageDefaults(primLang)
		setDef("UNSAFE_POLICY", ld["unsafe_policy"])
		setDef("LINT_POLICY", ld["lint_policy"])
		setDef("ERROR_HANDLING_POLICY", ld["error_handling_policy"])
		setDef("ERROR_HANDLING_CONVENTIONS", ld["error_handling_conventions"])
		setDef("NAMING_CONVENTIONS", ld["naming_conventions"])
		setDef("DOCUMENTATION_CONVENTIONS", ld["documentation_conventions"])
		setDef("CONCURRENCY_PATTERNS", ld["concurrency_patterns"])
		setDef("ERROR_PATTERN", ld["error_pattern"])
		setDef("DOC_COMMENT_STYLE", ld["doc_comment_style"])
		if strings.ToLower(primLang) == "python" {
			setDef("LANGUAGE_SAFETY_CHECKS", "* Prefer typed, explicit Python over dynamic shortcuts that hide failure modes.\n* Silent failures are forbidden; every failure path must be explicit and observable.\n* Prefer the standard library and existing project dependencies over new ones.\n* Lint and format failures block the change until corrected.")
			setDef("LANGUAGE_IDIOM_CHECKS", "* Use snake_case for modules, functions, and variables; PascalCase for classes.\n* Use docstrings for public modules, classes, and functions.\n* Prefer standard-library constructs over hand-rolled equivalents.\n* Keep each module to a single responsibility.")
			setDef("LANGUAGE_ERROR_HANDLING_CHECKS", "* Raise specific exceptions and handle them at clear boundaries.\n* Use explicit exceptions with contextual messages; avoid bare `except` blocks.\n* Do not swallow exceptions \u2014 a caught exception must be handled, re-raised, or logged with context.\n* Preserve the original error context when wrapping or re-raising.")
			setDef("LANGUAGE_PERFORMANCE_CHECKS", "* Return minimal, targeted data; avoid bulk file reads or directory scans where a structured query suffices.\n* Prefer a structured query over directory scanning when both are available.\n* Avoid repeated I/O or re-parsing inside loops; read once and reuse.\n* Flag unbounded in-memory accumulation over workspace-sized inputs.")
		} else if strings.ToLower(primLang) == "go" {
			setDef("LANGUAGE_SAFETY_CHECKS", "* Prefer standard-library concurrency and avoid unsafe or panic-driven control flow in library code.\n* Silent failures are forbidden; every error return must be checked or explicitly handled.\n* Prefer the standard library and existing module dependencies over new ones.\n* gofmt, go vet, and golangci-lint failures block the change until corrected.")
			setDef("LANGUAGE_IDIOM_CHECKS", "* Use MixedCaps for exported Go identifiers and short, lowercase package names.\n* Write GoDoc comments on exported packages, types, and functions.\n* Prefer standard-library constructs over hand-rolled equivalents.\n* Keep each package focused on a single cohesive responsibility.")
			setDef("LANGUAGE_ERROR_HANDLING_CHECKS", "* Return explicit errors and wrap them with context (`fmt.Errorf(\"...: %w\", err)`).\n* Prefer `errors.Is` and `errors.As` for error inspection.\n* Do not ignore returned errors silently \u2014 handle, wrap, or explicitly document why an error is safe to ignore.\n* Reserve `panic` for unrecoverable initialization or programmer invariants.")
			setDef("LANGUAGE_PERFORMANCE_CHECKS", "* Return minimal, targeted data; avoid bulk file reads or directory scans where a structured query suffices.\n* Preallocate slices and maps when capacity is known.\n* Avoid repeated I/O or re-parsing inside loops; read once and reuse.\n* Flag unbounded in-memory accumulation over workspace-sized inputs.")
		}
	}
	if lv := strOr(languages["version"], ""); lv != "" {
		setDef("LANGUAGE_VERSION", lv)
		setDef("LANGUAGE_NOTES", fmt.Sprintf("(%s)", lv))
	}
	if s := strOr(buildCfg["command"], ""); s != "" {
		setDef("BUILD_COMMAND", s)
	}
	if s := strOr(buildCfg["check_command"], ""); s != "" {
		setDef("BUILD_CHECK_COMMAND", s)
	}
	if s := strOr(buildCfg["tool"], ""); s != "" {
		setDef("BUILD_TOOL", s)
	}
	if s := strOr(testCfg["command"], ""); s != "" {
		setDef("TEST_COMMAND", s)
	}
	if s := strOr(testCfg["runner"], ""); s != "" {
		setDef("TEST_RUNNER", s)
	}
	if s := strOr(testCfg["directory"], ""); s != "" {
		setDef("TEST_DIR", s)
	}
	if s := strOr(lintCfg["command"], ""); s != "" {
		setDef("LINT_COMMAND", s)
	}
	if s := strOr(lintCfg["tool"], ""); s != "" {
		setDef("LINTER", s)
	}
	if s := strOr(formatCfg["command"], ""); s != "" {
		setDef("FORMAT_COMMAND", s)
	}
	if s := strOr(formatCfg["check_command"], ""); s != "" {
		setDef("FORMAT_CHECK_COMMAND", s)
	}
	if s := strOr(formatCfg["tool"], ""); s != "" {
		setDef("FORMATTER", s)
	}
	if cip := strOr(ciCfg["platform"], ""); cip != "" {
		setDef("CI_PLATFORM", cip)
		setDef("CI_NOTES", strOr(ciCfg["notes"], fmt.Sprintf("Uses %s for CI validation.", cip)))
		wfGlob := ""
		if strings.ToLower(cip) == "github actions" {
			wfGlob = "**/.github/workflows/*.yml"
		}
		setDef("CI_WORKFLOW_GLOB", wfGlob)
	}

	setDef("FORMAT_FIX_COMMAND", strOr(formatCfg["fix_command"], strOr(formatCfg["command"], "")))
	altDoc, _ := mr["alt_doc_review"].(map[string]any)
	setDef("ALT_DOC_REVIEW_PROVIDER", strOr(altDoc["model_provider"], "none"))
	setDef("ALT_DOC_REVIEW_FAMILY", strOr(altDoc["model_family"], "none"))
	altRev, _ := mr["alt_review"].(map[string]any)
	setDef("ALT_REVIEW_PROVIDER", strOr(altRev["model_provider"], "none"))
	setDef("ALT_REVIEW_FAMILY", strOr(altRev["model_family"], "none"))
	harnessCfg, _ := config["harness"].(map[string]any)
	setDef("HARNESS_MANIFEST_PATH", strOr(harnessCfg["manifest_path"], ".gsd/harness-manifest.yaml"))
	setDef("GSD_VERSION", strOr(manifest["gsd_version"], "1.6.0"))
	setDef("DOCS_SECURITY", docsRoot+"/security")
	setDef("AGENTIC_CONFIG_GLOB", ".github/**,.vscode/**")
	setDef("FILE_EXT", fileExtForLanguage(strOr(languages["primary"], "")))
	setDef("SOURCE_GLOB", deriveSourceGlob(profile, vars["SOURCE_DIR"], vars["FILE_EXT"]))
	setDef("COPILOT_REVIEW_SCOPE", deriveCopilotReviewScope(profile, vars["SOURCE_DIR"]))
	secRules, secPatterns := securityDefaults(strOr(languages["primary"], ""))
	setDef("SECURITY_CONFIG_RULES", secRules)
	setDef("SECURITY_OWASP_PATTERNS", secPatterns)

	setDef("LANGUAGE_VERSION", "")
	setDef("LANGUAGE_NOTES", "")
	setDef("LINTER", "")
	setDef("FORMATTER", "")
	setDef("FORMAT_CHECK_COMMAND", "")
	setDef("ERROR_PATTERN", "")
	setDef("DOC_COMMENT_STYLE", "")

	testDir := strOr(vars["TEST_DIR"], "tests/")
	if tc := vars["TEST_COMMAND"]; tc != "" {
		setDef("TEST_TIER_DESCRIPTION", fmt.Sprintf("Primary test command: %s", tc))
	}
	setDef("TEST_STRUCTURE", fmt.Sprintf("Primary tests live in %s.", testDir))

	hr, _ := profile["harness_recommendations"].(map[string]any)
	projDesc := strOr(hr["project_description"], fmt.Sprintf("%s workspace", filepath.Base(workspacePath)))
	setDef("PROJECT_DESCRIPTION", projDesc)
	setDef("REPOSITORY_OPERATING_MODEL", fmt.Sprintf("Git-tracked workspace with generated harness artifacts under .github/, .gsd/, and the configured docs root (%s/).", docsRoot))
	setDef("ADDITIONAL_STACK_ROWS", "")

	toolName := strOr(registry["tool_name"], strOr(backlogCfg["tool"], vars["BACKLOG_TOOL_NAME"]))
	if toolName != "" {
		setDef("BACKLOG_TOOL_NAME", toolName)
		setDef("BACKLOG_TOOLS", toolName)
		guardedTools := toolName
		if toolName == "backlogit" {
			// Stage, Ship, and the Orchestrator never declare the raw create tool; checkpoints are created
			// only through the guarded adapter (gsd checkpoint create).
			guardedTools = checkpoint.BacklogitToolDeclarations()
		}
		setDef("BACKLOG_TOOLS_GUARDED", guardedTools)
	}
	blDir := strOr(registry["directory"], strOr(backlogCfg["directory"], vars["BACKLOG_DIRECTORY"]))
	if blDir != "" {
		setDef("BACKLOG_DIRECTORY", blDir)
	}
	toolType := strOr(registry["tool_type"], vars["BACKLOG_TOOL_TYPE"])
	if toolType != "" {
		setDef("BACKLOG_TOOL_TYPE", toolType)
	}
	featuresMap, _ := registry["features"].(map[string]any)
	featShip := "false"
	if featuresMap != nil {
		if b, ok := featuresMap["shipments"].(bool); ok && b {
			featShip = "true"
		}
	}
	setDef("FEATURE_SHIPMENTS", featShip)

	for k, v := range registryScopedVariables(registry) {
		setDef(k, v)
	}

	browserCfg, _ := config["browser"].(map[string]any)
	setDef("BROWSER_CLI", strOr(browserCfg["cli"], "agent-browser"))
	setDef("BROWSER_HEADLESS_FLAG", strOr(browserCfg["headless_flag"], "--headless"))

	expCfg, _ := config["experiments"].(map[string]any)
	branchPfx := strOr(expCfg["branch_prefix"], "experiment/")
	if !strings.HasSuffix(branchPfx, "/") {
		branchPfx += "/"
	}
	setDef("EXPERIMENT_BRANCH_PREFIX", branchPfx)
	setDef("EXPERIMENT_RESULTS_DIR", strOr(expCfg["results_dir"], "docs/experiments"))

	return vars
}

func buildExtendedOperationsTable(opsMap map[string]any) string {
	if len(opsMap) == 0 {
		return ""
	}
	var names []string
	for k := range opsMap {
		if !coreOperations[k] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return ""
	}
	rows := []string{
		"| Operation | MCP Tool | CLI Command | Purpose |",
		"|---|---|---|---|",
	}
	for _, opName := range names {
		opEntry, _ := opsMap[opName].(map[string]any)
		mcpTool := strOr(opEntry["mcp_tool"], "")
		cliCmd := strOr(opEntry["cli_command"], "")
		purpose := strings.ReplaceAll(opName, "_", " ")
		rows = append(rows, fmt.Sprintf("| `%s` | `%s` | `%s` | %s |", opName, mcpTool, cliCmd, purpose))
	}
	return strings.Join(rows, "\n")
}

func languageDefaults(lang string) map[string]string {
	switch strings.ToLower(lang) {
	case "python":
		return map[string]string{
			"unsafe_policy":              "Prefer typed, explicit Python over dynamic shortcuts that hide failure modes.",
			"lint_policy":                "Lint and format failures should block the change until corrected.",
			"error_handling_policy":      "Raise specific exceptions and handle them at clear boundaries.",
			"error_handling_conventions": "Use explicit exceptions with contextual messages and avoid bare except blocks.",
			"naming_conventions":         "Use snake_case for modules, functions, and variables; PascalCase for classes.",
			"documentation_conventions":  "Use docstrings for public modules, classes, and functions.",
			"concurrency_patterns":       "asyncio, task, queue, thread, process",
			"error_pattern":              "raise/except",
			"doc_comment_style":          `"""docstring"""`,
		}
	case "go":
		return map[string]string{
			"unsafe_policy":              "Prefer standard-library concurrency and avoid unsafe or panic-driven control flow in library code.",
			"lint_policy":                "golangci-lint warnings are treated as real defects.",
			"error_handling_policy":      "Return explicit errors, wrap them with context, and prefer errors.Is/errors.As friendly patterns.",
			"error_handling_conventions": "Use explicit error returns with wrapping context instead of panic in normal library flows.",
			"naming_conventions":         "Use MixedCaps for exported Go identifiers and short, descriptive package names.",
			"documentation_conventions":  "Write GoDoc comments on exported packages, types, and functions.",
			"concurrency_patterns":       "goroutine, channel, mutex, WaitGroup, context.Context",
			"error_pattern":              "error return + errors.Is/errors.As",
			"doc_comment_style":          "// GoDoc comment",
		}
	default:
		return map[string]string{
			"unsafe_policy":              "Use the language's safe default constructs and avoid unsafe escape hatches unless the repository explicitly requires them.",
			"lint_policy":                "Treat lint failures as actionable defects.",
			"error_handling_policy":      "Use explicit error propagation and repository-standard error types.",
			"error_handling_conventions": "Prefer explicit, typed error handling with context at the boundary where failures matter.",
			"naming_conventions":         "Follow the repository's established naming rules for files, types, and symbols.",
			"documentation_conventions":  "Document public surfaces and non-obvious decisions close to the code that owns them.",
			"concurrency_patterns":       "thread, lock, queue, worker, async",
			"error_pattern":              "the language's idiomatic error-propagation construct (exceptions, explicit error returns, or a result/outcome type), with context preserved at the boundary where failures matter",
			"doc_comment_style":          "the language's standard doc-comment convention for public APIs",
		}
	}
}

func composeArtifactVariables(base map[string]string, mr map[string]any, relativePath string, configAuthoritative bool, overrides map[string]any) map[string]string {
	var role string
	switch relativePath {
	case ".github/agents/_stage.agent.md":
		role = "stage"
	case ".github/agents/_ship.agent.md":
		role = "ship"
	}
	if role == "" || !configAuthoritative {
		return base
	}
	fam, prov, eff := modelrouting.EffectiveEscalationRoute(mr, role)
	ct := modelrouting.EffectiveEscalationContextTier(mr, role)
	composed := make(map[string]string, len(base))
	for k, v := range base {
		composed[k] = v
	}
	composed["ESCALATION_FAMILY"] = fam
	composed["ESCALATION_PROVIDER"] = prov
	composed["ESCALATION_REASONING_EFFORT"] = eff
	composed["ESCALATION_CONTEXT_TIER"] = ct
	if overrides != nil {
		for _, k := range []string{"ESCALATION_FAMILY", "ESCALATION_PROVIDER", "ESCALATION_REASONING_EFFORT", "ESCALATION_CONTEXT_TIER"} {
			if ov, ok := overrides[k]; ok && ov != nil {
				composed[k] = fmt.Sprintf("%v", ov)
			}
		}
	}
	return composed
}

func renderTemplate(source string, variables map[string]string) string {
	var keys []string
	for k := range variables {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rendered := omitUnconfiguredGateLines(source, variables)
	for _, k := range keys {
		rendered = strings.ReplaceAll(rendered, "{{"+k+"}}", variables[k])
	}
	return rendered
}

// resolveContainedRel lexically validates a slash- or OS-separated relative path
// and proves it resolves inside root.
func resolveContainedRel(root, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" || rel == "<nil>" {
		return "", errors.New("empty path")
	}
	native := filepath.FromSlash(rel)
	if filepath.IsAbs(native) || filepath.VolumeName(native) != "" || !filepath.IsLocal(native) || hasDotDotComponent(native) {
		return "", fmt.Errorf("path %q is not a local relative path", rel)
	}
	return safefs.ResolveContainedPath(root, native)
}

var testLstatModeOverride func(relPath string, info os.FileInfo) os.FileMode
var testAfterPreAncestorWalk func(workspacePath, relPath string)
var testAfterRootLstat func()

func safeInstalledArtifactBytes(workspacePath, relPath string, maxBytes int64) ([]byte, bool, error) {
	if _, err := resolveContainedRel(workspacePath, relPath); err != nil {
		return nil, false, err
	}
	native := filepath.Clean(filepath.FromSlash(relPath))
	type ancestor struct {
		path string
		info os.FileInfo
	}
	var ancestors []ancestor
	current := workspacePath
	for _, part := range strings.Split(filepath.Dir(native), string(filepath.Separator)) {
		if part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, errors.Is(err, os.ErrNotExist), err
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(current) || !info.IsDir() {
			return nil, false, fmt.Errorf("unsafe installed artifact ancestor: %s", current)
		}
		ancestors = append(ancestors, ancestor{current, info})
	}
	leaf := filepath.Join(workspacePath, native)
	info, err := os.Lstat(leaf)
	if err != nil {
		return nil, errors.Is(err, os.ErrNotExist), err
	}
	mode := info.Mode()
	if testLstatModeOverride != nil {
		mode = testLstatModeOverride(relPath, info)
	}
	if mode&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(leaf) || !mode.IsRegular() {
		return nil, false, fmt.Errorf("installed artifact is not a regular non-link file: %s", relPath)
	}
	if info.Size() > maxBytes {
		return nil, false, fmt.Errorf("installed artifact exceeds %d bytes: %s", maxBytes, relPath)
	}
	if testAfterPreAncestorWalk != nil {
		testAfterPreAncestorWalk(workspacePath, relPath)
	}
	root, err := os.OpenRoot(workspacePath)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = root.Close() }()
	rootInfo, err := root.Lstat(native)
	if err != nil {
		return nil, false, err
	}
	if !rootInfo.Mode().IsRegular() || rootInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(info, rootInfo) {
		return nil, false, fmt.Errorf("installed artifact changed before open: %s", relPath)
	}
	if testAfterRootLstat != nil {
		testAfterRootLstat()
	}
	f, err := openInstalledArtifact(root, native)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	openInfo, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !openInfo.Mode().IsRegular() || !os.SameFile(info, openInfo) {
		return nil, false, fmt.Errorf("installed artifact changed during open: %s", relPath)
	}
	postInfo, err := root.Lstat(native)
	if err != nil {
		return nil, false, err
	}
	if !postInfo.Mode().IsRegular() || !os.SameFile(openInfo, postInfo) {
		return nil, false, fmt.Errorf("installed artifact changed after open: %s", relPath)
	}
	for _, a := range ancestors {
		post, err := os.Lstat(a.path)
		if err != nil {
			return nil, false, err
		}
		if !post.IsDir() || post.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(a.path) || !os.SameFile(a.info, post) {
			return nil, false, fmt.Errorf("installed artifact ancestor changed during open: %s", a.path)
		}
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, false, fmt.Errorf("installed artifact exceeds %d bytes: %s", maxBytes, relPath)
	}
	return raw, false, nil
}

func canonicalInstalledArtifactDigest(relPath string, raw []byte) string {
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return sha256Bytes(raw)
	}
	return sha256Bytes(safefs.NormalizeManagedTextBytes(relPath, raw))
}

func installedArtifactChecksumMatches(relPath string, raw []byte, expected string) bool {
	return sha256Bytes(raw) == expected || canonicalInstalledArtifactDigest(relPath, raw) == expected
}

const installedArtifactMaxBytes = 4 << 20

type installedArtifactReader func(string) ([]byte, bool, error)

func installedReader(workspacePath string, readers []installedArtifactReader) installedArtifactReader {
	if len(readers) != 0 {
		return readers[0]
	}
	return func(rel string) ([]byte, bool, error) {
		return safeInstalledArtifactBytes(workspacePath, rel, installedArtifactMaxBytes)
	}
}

func checkInstalledAgentFrontmatter(workspacePath string, readInstalled installedArtifactReader) []string {
	var errs []string
	agentDirs := []struct {
		path string
		rel  string
	}{
		{path: filepath.Join(workspacePath, ".github", "agents"), rel: ".github/agents"},
		{path: filepath.Join(workspacePath, ".github", "agents", "subagents"), rel: ".github/agents/subagents"},
	}
	for _, dir := range agentDirs {
		entries, err := os.ReadDir(dir.path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Sprintf("%s: unable to scan agent definitions: %v", dir.rel, err))
			}
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".agent.md") {
				continue
			}
			rel := path.Join(dir.rel, entry.Name())
			raw, missing, err := readInstalled(rel)
			if err != nil {
				if !missing && !errors.Is(err, os.ErrNotExist) {
					errs = append(errs, fmt.Sprintf("%s: unable to read installed agent: %v", rel, err))
				}
				continue
			}
			if missing {
				continue
			}
			parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
			findings, checkErr := frontmatter.CheckAgent(parsed, frontmatter.AgentProfileFor(rel), frontmatter.ModeInstalled)
			if checkErr != nil {
				errs = append(errs, fmt.Sprintf("%s: agent frontmatter check failed: %v", rel, checkErr))
				continue
			}
			for _, finding := range findings {
				if !finding.Informational {
					errs = append(errs, fmt.Sprintf("%s: %s %s", rel, finding.Code, finding.Key))
				}
			}
		}
	}
	return errs
}

func checkSelfInstallShipBacklogOwnership(readInstalled installedArtifactReader, backlogDir string) map[string]any {
	const ship = ".github/agents/_ship.agent.md"
	var errs []string
	raw, missing, err := readInstalled(ship)
	if err != nil || missing {
		errs = append(errs, "cannot read "+ship)
		return map[string]any{"ok": false, "errors": errs}
	}
	parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
	if parsed.Error != nil {
		errs = append(errs, "cannot parse "+ship+" frontmatter")
	}
	addTool := func(tool string) {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(tool)), "backlogit/") {
			errs = append(errs, "CLI-only Ship advertises Backlogit MCP tool "+strings.TrimSpace(tool))
		}
	}
	switch tools := parsed.Data["tools"].(type) {
	case string:
		for _, tool := range strings.Split(tools, ",") {
			addTool(tool)
		}
	case []any:
		for _, tool := range tools {
			if name, ok := tool.(string); ok {
				addTool(name)
			}
		}
	}
	section, _ := markdownSection(string(raw), "## Role Boundary (NON-NEGOTIABLE)")
	root := "`" + strings.ToLower(backlogDir) + "/**`"
	prohibition := "directly create, edit, rename, move, or delete files under " + root + " when backlogit is configured"
	required := map[string]bool{"backlog": false, "source code": false}
	for _, line := range strings.Split(strings.ToLower(section), "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) != 3 {
			continue
		}
		role := strings.TrimSpace(cells[0])
		if _, ok := required[role]; ok {
			required[role] = strings.Contains(cells[2], prohibition) &&
				(role != "backlog" || strings.Contains(cells[1], "mutate "+root+" only through backlogit cli"))
		}
	}
	for _, role := range []string{"backlog", "source code"} {
		if !required[role] {
			errs = append(errs, ship+" lacks the Backlogit write-ownership boundary in its "+role+" row")
		}
	}
	return map[string]any{"ok": len(errs) == 0, "errors": errs}
}

func markdownSection(text, heading string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	headingLevel, headingText, ok := markdownATXHeading(heading)
	if !ok {
		return "", false
	}
	start := -1
	var section []string
	var fenceChar byte
	fenceLength := 0
	for i, line := range lines {
		if fenceChar != 0 {
			if markdownFenceClose(line, fenceChar, fenceLength) {
				fenceChar = 0
				fenceLength = 0
			}
			continue
		}
		if char, length, ok := markdownFenceOpen(line); ok {
			fenceChar = char
			fenceLength = length
			continue
		}

		level, title, isHeading := markdownATXHeading(line)
		if start < 0 {
			if isHeading && level == headingLevel && title == headingText {
				start = i + 1
			}
			continue
		}
		if isHeading && level <= headingLevel {
			break
		}
		if markdownIndentedCode(line) {
			continue
		}
		section = append(section, line)
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(section, "\n"), true
}

func markdownATXHeading(line string) (int, string, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != '#' {
		return 0, "", false
	}
	endHashes := indent
	for endHashes < len(line) && line[endHashes] == '#' {
		endHashes++
	}
	level := endHashes - indent
	if level < 1 || level > 6 || endHashes < len(line) && line[endHashes] != ' ' && line[endHashes] != '\t' {
		return 0, "", false
	}
	title := strings.TrimSpace(line[endHashes:])
	if title != "" {
		closing := len(title)
		for closing > 0 && title[closing-1] == '#' {
			closing--
		}
		if closing < len(title) && closing > 0 && (title[closing-1] == ' ' || title[closing-1] == '\t') {
			title = strings.TrimSpace(title[:closing])
		}
	}
	return level, title, true
}

func markdownFenceOpen(line string) (byte, int, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != '`' && line[indent] != '~' {
		return 0, 0, false
	}
	char := line[indent]
	end := indent
	for end < len(line) && line[end] == char {
		end++
	}
	length := end - indent
	if length < 3 || char == '`' && strings.Contains(line[end:], "`") {
		return 0, 0, false
	}
	return char, length, true
}

func markdownFenceClose(line string, char byte, openingLength int) bool {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) || line[indent] != char {
		return false
	}
	end := indent
	for end < len(line) && line[end] == char {
		end++
	}
	return end-indent >= openingLength && strings.TrimSpace(line[end:]) == ""
}

func markdownIndentedCode(line string) bool {
	if strings.HasPrefix(line, "\t") {
		return true
	}
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	return indent >= 4
}

func adversarialDepthSectionErrors(raw []byte, heading string) []string {
	section, found := markdownSection(string(raw), heading)
	if !found {
		return []string{fmt.Sprintf("missing anchored section %q", heading)}
	}
	normalized := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(section, "`", "")), " "))
	sentences := strings.FieldsFunc(normalized, func(r rune) bool { return r == '.' || r == ';' || r == '\n' })
	leafOnly := false
	antiRecursion := false
	for _, sentence := range sentences {
		if strings.Contains(sentence, "dispatch only") &&
			strings.Contains(sentence, "subagent_depth: 0") &&
			strings.Contains(sentence, "leaf") {
			leafOnly = true
		}
		if strings.Contains(sentence, "recursive") &&
			strings.Contains(sentence, "adversarial review") &&
			strings.Contains(sentence, "prohibit") {
			antiRecursion = true
		}
	}
	var errs []string
	if !leafOnly {
		errs = append(errs, fmt.Sprintf("section %q missing affirmative leaf-only dispatch contract", heading))
	}
	if !antiRecursion {
		errs = append(errs, fmt.Sprintf("section %q missing affirmative anti-recursion contract", heading))
	}
	contradictions := []*regexp.Regexp{
		regexp.MustCompile(`\bnot\s+(?:a\s+)?(?:explicitly\s+)?prohibit(?:ed|ion)?\b`),
		regexp.MustCompile(`\b(?:recursive|recursion|adversarial review|non-leaf)[^.;]{0,160}\b(?:allowed|permitted|supported|optional)\b`),
		regexp.MustCompile(`\b(?:allow|permit|support)[^.;]{0,120}\b(?:recursive|recursion|non-leaf|delegate|delegation)\b`),
		regexp.MustCompile(`\bdelegat(?:e|ion|ing)\b[^.;]{0,80}\b(?:allowed|permitted|supported)\b`),
		regexp.MustCompile(`\b(?:may|can|must|should)\s+(?:recursively\s+)?(?:delegate|spawn\s+(?:an?\s+)?non-leaf|spawn\s+adversarial review)\b`),
		regexp.MustCompile(`\bdispatch\s+(?:any|all|non-leaf)\b`),
	}
	negatedPermission := regexp.MustCompile(
		`\b(?:(?:do|does|did|must|should|shall|can|will)\s+not|cannot|can't|never)\s+(?:\w+\s+){0,3}(?:allow|permit|support)\b|\bnot\s+(?:explicitly\s+)?(?:allowed|permitted|supported|optional)\b(?:\s+(?:or|and)\s+(?:allowed|permitted|supported)){0,2}`,
	)
	for _, sentence := range sentences {
		positiveText := negatedPermission.ReplaceAllString(sentence, " ")
		for _, contradiction := range contradictions {
			if contradiction.MatchString(positiveText) {
				errs = append(errs, fmt.Sprintf("section %q contains contradictory anti-recursion language %q", heading, contradiction.FindString(positiveText)))
			}
		}
	}
	return errs
}

func checkAdversarialReviewDepthGuard(readInstalled installedArtifactReader) map[string]any {
	const rel = ".github/agents/subagents/adversarial-review.agent.md"
	raw, missing, err := readInstalled(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{"path": rel, "ok": true, "status": "not_installed", "errors": []string{}}
		}
		return map[string]any{
			"path": rel, "ok": false, "status": "read_error",
			"errors": []string{fmt.Sprintf("failed closed while reading adversarial review agent: %v", err)},
		}
	}
	if missing {
		return map[string]any{"path": rel, "ok": true, "status": "not_installed", "errors": []string{}}
	}

	var errs []string
	parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
	if parsed.Error != nil {
		errs = append(errs, parsed.Error.Message)
	} else {
		depth, ok := parsed.Data["subagent_depth"].(int)
		if !ok {
			if depth64, ok64 := parsed.Data["subagent_depth"].(int64); ok64 && depth64 == 1 {
				depth, ok = 1, true
			}
		}
		if !ok || depth != 1 {
			errs = append(errs, fmt.Sprintf("subagent_depth must be the integer 1, got %T(%v)", parsed.Data["subagent_depth"], parsed.Data["subagent_depth"]))
		}
	}
	for _, heading := range []string{
		"## Subagent Depth",
		"### Phase 2: Mandatory Parallel Dispatch",
	} {
		errs = append(errs, adversarialDepthSectionErrors(raw, heading)...)
	}
	return map[string]any{"path": rel, "ok": len(errs) == 0, "status": "validated", "errors": errs}
}

// hasDotDotComponent rejects ".." segments that IsLocal tolerates when they stay inside the root.
func hasDotDotComponent(native string) bool {
	for _, part := range strings.FieldsFunc(native, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if part == ".." {
			return true
		}
	}
	return false
}

func validateTemplateRel(tmplRel string) error {
	if strings.TrimSpace(tmplRel) == "" {
		return errors.New("empty template path")
	}
	if strings.Contains(tmplRel, "\\") {
		return fmt.Errorf("template path %q contains a backslash", tmplRel)
	}
	native := filepath.FromSlash(tmplRel)
	if filepath.IsAbs(native) || filepath.VolumeName(native) != "" || strings.HasPrefix(tmplRel, "/") || !filepath.IsLocal(native) || hasDotDotComponent(native) {
		return fmt.Errorf("template path %q is not a local relative path", tmplRel)
	}
	if !fs.ValidPath(path.Join("templates", filepath.ToSlash(tmplRel))) {
		return fmt.Errorf("template path %q is not a valid archive path", tmplRel)
	}
	return nil
}

func unsafeTemplateBlocker(srcPath, artifact string, err error) map[string]any {
	return map[string]any{
		"kind":     "unsafe-template-path",
		"path":     srcPath,
		"artifact": artifact,
		"message":  "Manifest template path is unsafe or escapes gsd_home: " + err.Error(),
	}
}

func resolveSourceTemplate(gsdHome, workspacePath string, artifact map[string]any, homeBundle *bundle.Bundle) (string, string, string) {
	if artifact["mode"] == "custom" {
		return "", "", ""
	}
	if source, ok := artifact["template_source"].(string); ok {
		return filepath.Join(gsdHome, filepath.FromSlash(source)), source, "template"
	}
	tmpl := strings.TrimSpace(fmt.Sprintf("%v", artifact["template"]))
	if artifact["template"] == nil || tmpl == "" {
		return "", "", ""
	}
	artRel := fmt.Sprintf("%v", artifact["path"])
	artName := filepath.Base(filepath.FromSlash(artRel))

	const legacyKBDBTmpl = "instructions/graphtor-docs.instructions.md.tmpl"
	if tmpl == legacyKBDBTmpl || tmpl == "templates/"+legacyKBDBTmpl {
		legacyRel := "templates/" + legacyKBDBTmpl
		legacyPresent := false
		if homeBundle != nil {
			legacyPresent = homeBundle.Exists(legacyRel)
		} else if _, err := os.Stat(filepath.Join(gsdHome, filepath.FromSlash(legacyRel))); err == nil {
			legacyPresent = true
		}
		if !legacyPresent {
			tmpl = "templates/instructions/kbdb.instructions.md.tmpl"
		}
	}

	if strings.HasPrefix(tmpl, "templates/") {
		return filepath.Join(gsdHome, filepath.FromSlash(tmpl)), tmpl, "template"
	}
	for _, suf := range []string{".tmpl", ".yaml", ".json", ".md", ".ps1", ".sh"} {
		if strings.HasSuffix(tmpl, suf) {
			return filepath.Join(gsdHome, "templates", filepath.FromSlash(tmpl)), "templates/" + strings.ReplaceAll(tmpl, "\\", "/"), "template"
		}
	}
	if tmpl == "concurrency pack script" {
		return filepath.Join(gsdHome, "templates", "skills", "file-lock", "scripts", artName), "templates/skills/file-lock/scripts/" + artName, "copy"
	}
	if tmpl == "skill-search pack script" {
		return filepath.Join(gsdHome, "templates", "skills", "skill-search", "scripts", artName), "templates/skills/skill-search/scripts/" + artName, "copy"
	}
	if workspaceSourceTemplates[tmpl] {
		return filepath.Join(workspacePath, filepath.FromSlash(artRel)), "", "workspace"
	}
	return "", "", ""
}

func findUnresolvedPlaceholders(path string, contents ...[]byte) []map[string]any {
	var raw []byte
	if len(contents) != 0 {
		raw = contents[0]
	} else {
		var err error
		raw, err = os.ReadFile(path)
		if err != nil {
			return nil
		}
	}
	var out []map[string]any
	inCodeFence := false
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for idx, line := range lines {
		if codeFenceRe.MatchString(line) {
			inCodeFence = !inCodeFence
			continue
		}
		if inCodeFence {
			continue
		}
		for _, tok := range placeholderTokenRe.FindAllString(line, -1) {
			out = append(out, map[string]any{
				"path":        path,
				"line":        idx + 1,
				"placeholder": tok,
			})
		}
	}
	return out
}

func runPortabilityScan(workspacePath string, readers ...installedArtifactReader) []map[string]any {
	read := installedReader(workspacePath, readers)
	scanDirs := []string{
		".github/agents",
		".github/skills",
		".github/instructions",
		".github/prompts",
		".github/policies",
	}
	var candidateFiles []string
	for _, sd := range scanDirs {
		base := filepath.Join(workspacePath, filepath.FromSlash(sd))
		if info, err := os.Lstat(base); err == nil && info.IsDir() && !backlogroot.IsSymlinkOrReparsePoint(base) {
			_ = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
					candidateFiles = append(candidateFiles, p)
				}
				return nil
			})
		}
	}
	ciFile := filepath.Join(workspacePath, ".github", "copilot-instructions.md")
	if _, err := os.Stat(ciFile); err == nil {
		candidateFiles = append(candidateFiles, ciFile)
	}
	sort.Strings(candidateFiles)

	var findings []map[string]any
	for _, fp := range candidateFiles {
		rel, err := filepath.Rel(workspacePath, fp)
		if err != nil {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		raw, _, err := read(relSlash)
		if err != nil {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		for _, pr := range portabilityRules {
			if portabilityAllowList[[2]string{pr.rule, relSlash}] {
				continue
			}
			for lineNo, line := range lines {
				if m := pr.re.FindString(line); m != "" {
					findings = append(findings, map[string]any{
						"rule":     pr.rule,
						"severity": pr.severity,
						"path":     relSlash,
						"line":     lineNo + 1,
						"match":    m,
						"message":  pr.message,
					})
					break
				}
			}
		}
	}
	return findings
}

const carryForwardMaxBytes = 64 * 1024

// safeCarryForwardBytes reads the carry-forward file defensively: neither the .gsd directory nor
// the file may be a link (symlink or reparse point), the file must be regular, and the read is
// capped at 64 KiB.
func safeCarryForwardBytes(workspacePath, path string) ([]byte, error) {
	rel, err := filepath.Rel(workspacePath, path)
	if err != nil {
		return nil, err
	}
	raw, _, err := safeInstalledArtifactBytes(workspacePath, rel, carryForwardMaxBytes)
	return raw, err
}

// loadCarryForwardYAML reads the file via safeCarryForwardBytes and requires exactly one YAML
// document with a mapping root.
func loadCarryForwardYAML(workspacePath, path string) (map[string]any, error) {
	raw, err := safeCarryForwardBytes(workspacePath, path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var loaded any
	if err := dec.Decode(&loaded); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("carry-forward file must contain exactly one YAML document")
	}
	if loaded == nil {
		return map[string]any{}, nil
	}
	m, ok := loaded.(map[string]any)
	if !ok {
		return nil, errors.New("expected YAML mapping at root of carry-forward file")
	}
	return m, nil
}

// CheckModelRoutingEscalationConfig validates model_routing escalation configuration: ordered
// escalation.chain shape, chain/direct/legacy-flat ambiguity, and unavailable_routes /
// unavailable_families. It returns one deduplicated message per violation (AMBIGUOUS_ESCALATION_CONFIG
// or ROUTING_ESCALATION_CHAIN_INVALID) and nil for a valid or empty configuration.
func CheckModelRoutingEscalationConfig(mr map[string]any) []string {
	if len(mr) == 0 {
		return nil
	}
	var errs []string
	seen := map[string]bool{}
	add := func(msg string) {
		if msg != "" && !seen[msg] {
			seen[msg] = true
			errs = append(errs, msg)
		}
	}
	for _, role := range modelrouting.EscalationRoles {
		add(modelrouting.ValidateEscalationChain(mr, role))
	}
	if len(errs) == 0 && modelrouting.IsEscalationAmbiguous(mr) {
		add("AMBIGUOUS_ESCALATION_CONFIG: both the legacy flat model_routing.escalation and at least one nested <role>.escalation are declared -- fail closed, never auto-pick a winner (F02FD596/H2)")
	}
	return errs
}

// escalationChainParityPairs lists the four escalation template+installed-mirror pairs (040-DL D7 R2).
var escalationChainParityPairs = [][2]string{
	{"templates/instructions/escalation-protocol.instructions.md.tmpl", ".github/instructions/escalation-protocol.instructions.md"},
	{"templates/agents/_stage.agent.md.tmpl", ".github/agents/_stage.agent.md"},
	{"templates/agents/_ship.agent.md.tmpl", ".github/agents/_ship.agent.md"},
	{"templates/policies/workflow-policies.md.tmpl", ".github/policies/workflow-policies.md"},
}

var (
	// escalationChainRequiredTokens must appear in every escalation template and installed mirror.
	escalationChainRequiredTokens = []string{
		"escalation.chain",
		"gsd routing resolve",
		"--unavailable",
		"ESCALATION_DEGRADED: chain-exhausted",
		"AMBIGUOUS_ESCALATION_CONFIG",
		"ROUTING_ESCALATION_CHAIN_INVALID",
	}
	// escalationChainStaleTokens are retired route claims that must not appear in installed mirrors.
	escalationChainStaleTokens = []string{"gpt-6-sol", "claude-opus-5.5"}
)

var escDirectiveHeadingRe = regexp.MustCompile(`^(#{1,4})\s+(.*)$`)
var escDirectiveFenceRe = regexp.MustCompile("^\\s*(`{3,}|~{3,})")

// extractEscalationDirectiveWindow returns the escalation directive section(s) from text so
// retired-model checks do not false-positive on unrelated historical notes elsewhere in a mirror.
func extractEscalationDirectiveWindow(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	inSection := false
	sectionLevel := 0
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for _, line := range lines {
		if m := escDirectiveFenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			if !inFence {
				inFence = true
				fenceChar = marker[0]
				fenceLen = len(marker)
			} else if marker[0] == fenceChar && len(marker) >= fenceLen && strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), string(fenceChar))) == "" {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			if inSection {
				out = append(out, line)
			}
			continue
		}
		if !inFence {
			if m := escDirectiveHeadingRe.FindStringSubmatch(line); m != nil {
				lvl := len(m[1])
				title := m[2]
				if strings.Contains(strings.ToLower(title), "escalation") {
					if !inSection || lvl < sectionLevel {
						inSection = true
						sectionLevel = lvl
					}
					out = append(out, line)
					continue
				}
				if inSection && lvl <= sectionLevel {
					inSection = false
				}
			}
		}
		if inSection {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return text
	}
	return strings.Join(out, "\n")
}

func hasAllEscalationParityPairs(wsAbs string) bool {
	for _, pair := range escalationChainParityPairs {
		if _, err := os.Stat(filepath.Join(wsAbs, filepath.FromSlash(pair[0]))); err != nil {
			return false
		}
		if _, err := os.Stat(filepath.Join(wsAbs, filepath.FromSlash(pair[1]))); err != nil {
			return false
		}
	}
	return true
}

func hasAnyEscalationMirrorFile(wsAbs string) bool {
	for _, pair := range escalationChainParityPairs {
		if _, err := os.Lstat(filepath.Join(wsAbs, filepath.FromSlash(pair[1]))); err == nil {
			return true
		}
	}
	return false
}

// CheckEscalationChainDirectiveParityForWorkspace verifies the four escalation template+installed-mirror pairs
// against external homeAbs / homeBundle templates when wsAbs is an ordinary consumer workspace without templates/.
func CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle) []string {
	var errs []string
	checksums := map[string]string{}
	manifestRel := ".gsd/harness-manifest.yaml"
	if raw, _, err := safeInstalledArtifactBytes(wsAbs, manifestRel, installedArtifactMaxBytes); err != nil {
		errs = append(errs, fmt.Sprintf("%s: unreadable: %v", manifestRel, err))
	} else {
		var manifest struct {
			Artifacts []struct {
				Path     string `yaml:"path"`
				Checksum string `yaml:"checksum"`
			} `yaml:"artifacts"`
		}
		if err := yaml.Unmarshal(raw, &manifest); err != nil {
			errs = append(errs, fmt.Sprintf("%s: invalid YAML: %v", manifestRel, err))
		}
		for _, a := range manifest.Artifacts {
			checksums[a.Path] = strings.TrimSpace(a.Checksum)
		}
	}
	var openedHomeBundle *bundle.Bundle
	if homeBundle == nil && bundle.IsZipPath(homeAbs) {
		if b, bErr := bundle.Open(homeAbs); bErr == nil {
			homeBundle = b
			openedHomeBundle = b
			defer func() { _ = openedHomeBundle.Close() }()
		}
	}
	readTemplate := func(tmplRel string) ([]byte, error) {
		if raw, missing, err := safeInstalledArtifactBytes(wsAbs, tmplRel, installedArtifactMaxBytes); err == nil {
			return raw, nil
		} else if !missing {
			return nil, err
		}
		if homeBundle != nil && homeBundle.IsZip() {
			return homeBundle.ReadFile(tmplRel)
		}
		if homeBundle != nil {
			if raw, err := homeBundle.ReadFile(tmplRel); err == nil {
				return raw, nil
			} else if homeAbs == "" {
				return nil, err
			}
		}
		if homeAbs != "" {
			if safePath, err := safefs.ResolveContainedPath(homeAbs, tmplRel); err == nil {
				return os.ReadFile(safePath)
			} else {
				return nil, err
			}
		}
		return nil, fmt.Errorf("missing template %s", tmplRel)
	}
	for _, pair := range escalationChainParityPairs {
		tmplRel, mirrorRel := pair[0], pair[1]
		tmplRaw, tmplErr := readTemplate(tmplRel)
		mirrorRaw, _, mirrorErr := safeInstalledArtifactBytes(wsAbs, mirrorRel, installedArtifactMaxBytes)
		if tmplErr != nil {
			errs = append(errs, fmt.Sprintf("%s: unreadable: %v", tmplRel, tmplErr))
		}
		if mirrorErr != nil {
			errs = append(errs, fmt.Sprintf("%s: unreadable: %v", mirrorRel, mirrorErr))
		}
		for _, side := range []struct {
			rel string
			raw []byte
			err error
		}{{tmplRel, tmplRaw, tmplErr}, {mirrorRel, mirrorRaw, mirrorErr}} {
			if side.err != nil {
				continue
			}
			text := string(side.raw)
			for _, tok := range escalationChainRequiredTokens {
				if !strings.Contains(text, tok) {
					errs = append(errs, fmt.Sprintf("%s: missing required escalation directive token %q", side.rel, tok))
				}
			}
		}
		if mirrorErr != nil {
			continue
		}
		mirrorWindow := extractEscalationDirectiveWindow(string(mirrorRaw))
		for _, tok := range escalationChainStaleTokens {
			if strings.Contains(mirrorWindow, tok) {
				errs = append(errs, fmt.Sprintf("%s: stale route claim %q", mirrorRel, tok))
			}
		}
		expected, listed := checksums[mirrorRel]
		switch {
		case !listed:
			errs = append(errs, fmt.Sprintf("%s: not listed in %s", mirrorRel, manifestRel))
		case !installedArtifactChecksumMatches(mirrorRel, mirrorRaw, expected):
			errs = append(errs, fmt.Sprintf("%s: manifest checksum mismatch (expected %s, actual %s)", mirrorRel, expected, canonicalInstalledArtifactDigest(mirrorRel, mirrorRaw)))
		}
	}
	return errs
}

// CheckEscalationChainDirectiveParity verifies the four escalation template+installed-mirror pairs
// (escalation-protocol.instructions.md, _stage.agent.md, _ship.agent.md, workflow-policies.md):
// each template and mirror contains every required chain/--unavailable directive token, no installed
// mirror carries a stale route claim, and each mirror matches its LF-normalized SHA-256 checksum in
// .gsd/harness-manifest.yaml. It returns one message per violation and nil when all pairs are in parity.
func CheckEscalationChainDirectiveParity(home string) []string {
	return CheckEscalationChainDirectiveParityForWorkspace(home, home, nil)
}

// checkCarryForwardConfig validates the operator-owned .gsd/carry-forward.yaml, when present,
// against the carry-forward contract. A missing file is valid; findings are advisory warnings.
func checkCarryForwardConfig(workspacePath, gsdHome string) (map[string]any, []map[string]any) {
	rel := ".gsd/carry-forward.yaml"
	// "ok" stays true: findings are advisory and must not fail the report (ReportHasFailures).
	check := map[string]any{"path": rel, "present": false, "ok": true, "valid": true, "errors": []string{}}
	cfPath := filepath.Join(workspacePath, filepath.FromSlash(rel))
	if _, err := os.Lstat(cfPath); errors.Is(err, os.ErrNotExist) {
		return check, nil
	}
	check["present"] = true
	var errs []string
	if data, err := loadCarryForwardYAML(workspacePath, cfPath); err != nil {
		errs = []string{err.Error()}
	} else if rawSchema, sErr := schemacontracts.ReadContractSchemaBytes("carry-forward", gsdHome, data); sErr != nil {
		errs = []string{fmt.Sprintf("unable to read carry-forward schema: %v", sErr)}
	} else {
		errs = schemaErrorsFromBytes(rawSchema, "carry-forward", data)
	}
	if len(errs) == 0 {
		return check, nil
	}
	check["valid"] = false
	check["errors"] = errs
	return check, []map[string]any{{
		"kind":    "carry-forward-schema-invalid",
		"path":    cfPath,
		"message": "carry-forward.yaml does not validate against carry-forward 1.0.0; the P-011 gate fails closed to its built-in carry-forward set: " + strings.Join(errs, "; "),
	}}
}

func checkCopilotCodeReviewInstruction(report map[string]any, workspacePath, reviewScope string, readers ...installedArtifactReader) {
	rel := ".github/instructions/copilot-code-review.instructions.md"
	p := filepath.Join(workspacePath, filepath.FromSlash(rel))
	raw, missing, err := installedReader(workspacePath, readers)(rel)
	if missing {
		return
	}
	tc := report["targeted_checks"].(map[string]any)
	if err != nil {
		tc["copilot_code_review_frontmatter"] = map[string]any{"path": p, "ok": false, "errors": []string{err.Error()}}
		return
	}
	text := string(raw)
	var errs []string
	m := frontmatterLeadRe.FindStringSubmatch(text)
	var fm map[string]any
	if m == nil {
		errs = append(errs, "missing or unterminated YAML frontmatter block")
	} else if err := yaml.Unmarshal([]byte(m[1]), &fm); err != nil || fm == nil {
		errs = append(errs, "invalid YAML frontmatter")
	}
	if fm != nil {
		if fm["excludeAgent"] != "cloud-agent" {
			errs = append(errs, fmt.Sprintf("excludeAgent must be 'cloud-agent' (got %v)", fm["excludeAgent"]))
		}
		// Existing installed harnesses can still carry the previous global scope.
		if fm["applyTo"] != reviewScope && fm["applyTo"] != "**" {
			errs = append(errs, fmt.Sprintf("applyTo must be %q or legacy '**' (got %v)", reviewScope, fm["applyTo"]))
		}
	}
	if unres := findUnresolvedPlaceholders(p, raw); len(unres) > 0 {
		errs = append(errs, "unresolved template placeholders")
	}
	tc["copilot_code_review_frontmatter"] = map[string]any{
		"path":   p,
		"ok":     len(errs) == 0,
		"errors": errs,
	}
}

// checkAgentSkillReferences records the agent_skill_references targeted check.
// It applies only to a workspace that carries an installed harness surface
// (.github/agents or .github/skills); within one, an absent or empty set fails
// closed. A workspace with neither is not an installed harness and is skipped.
func checkAgentSkillReferences(report map[string]any, workspacePath, gsdHome string, manifest map[string]any, readers ...installedArtifactReader) {
	_, aErr := os.Stat(filepath.Join(workspacePath, ".github", "agents"))
	_, sErr := os.Stat(filepath.Join(workspacePath, ".github", "skills"))
	declared := false
	if arts, ok := manifest["artifacts"].([]any); ok {
		for _, a := range arts {
			if am, ok := a.(map[string]any); ok {
				p, _ := am["path"].(string)
				if strings.HasPrefix(p, ".github/agents/") || strings.HasPrefix(p, ".github/skills/") {
					declared = true
					break
				}
			}
		}
	}
	if aErr != nil && sErr != nil && !declared {
		return
	}
	read := installedReader(workspacePath, readers)
	rep := SkillRefReport{Refs: []SkillRef{}, Failures: []string{}}
	installed := map[string]bool{}
	skillsDir := filepath.Join(workspacePath, ".github", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot enumerate installed skills at .github/skills: %v", err))
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, _, err := read(".github/skills/" + entry.Name() + "/SKILL.md"); err == nil {
			installed[entry.Name()] = true
		}
	}
	if len(installed) == 0 {
		rep.Failures = append(rep.Failures, "no installed skills found under .github/skills (fail closed: vacuous pass refused)")
	}
	var homeBundle *bundle.Bundle
	if b, err := bundle.Open(gsdHome); err == nil {
		homeBundle = b
		defer func() { _ = homeBundle.Close() }()
	}
	agentCount := 0
	walkErr := filepath.WalkDir(filepath.Join(workspacePath, ".github", "agents"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if backlogroot.IsSymlinkOrReparsePoint(p) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(workspacePath, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		raw, _, err := read(rel)
		if err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot read agent %s: %v", rel, err))
			return nil
		}
		if !strings.HasSuffix(p, ".agent.md") {
			return nil
		}
		agentCount++
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		seen := map[string]bool{}
		for _, re := range []*regexp.Regexp{skillInvokeRe, skillPathRe} {
			for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
				name := text[m[2]:m[3]]
				line := 1 + strings.Count(text[:m[0]], "\n")
				key := fmt.Sprintf("%d:%s", line, name)
				if seen[key] {
					continue
				}
				seen[key] = true
				ref := SkillRef{File: rel, Line: line, Skill: name}
				if installed[name] {
					ref.Status = SkillRefInstalled
				} else if tp := findTemplateSkill(name, homeBundle, workspacePath); tp != "" {
					ref.Status, ref.TemplatePath = SkillRefKnownTemplate, tp
				} else {
					ref.Status = SkillRefDangling
					rep.Failures = append(rep.Failures, fmt.Sprintf("%s:%d: DANGLING skill reference %q (absent from .github/skills and templates/skills)", rel, line, name))
				}
				rep.Refs = append(rep.Refs, ref)
			}
		}
		return nil
	})
	if walkErr != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot enumerate installed agents at .github/agents: %v", walkErr))
	}
	if agentCount == 0 {
		rep.Failures = append(rep.Failures, "no installed agents found under .github/agents (fail closed: vacuous pass refused)")
	}
	sort.Slice(rep.Refs, func(i, j int) bool {
		a, b := rep.Refs[i], rep.Refs[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Skill < b.Skill
	})
	tc := report["targeted_checks"].(map[string]any)
	tc["agent_skill_references"] = map[string]any{
		"ok":       len(rep.Failures) == 0,
		"refs":     len(rep.Refs),
		"failures": rep.Failures,
		"details":  rep.Refs,
	}
}

func checkCapabilityPackEnforcement(report map[string]any, workspacePath string, manifest, config map[string]any, readers ...installedArtifactReader) {
	enabledSource := make(map[string]bool)
	if _, hasCP := config["capability_packs"]; hasCP {
		for _, p := range toStrSlice(config["capability_packs"]) {
			enabledSource[p] = true
		}
	} else {
		for _, p := range toStrSlice(manifest["capability_packs"]) {
			enabledSource[p] = true
		}
	}
	enabledRetrieval := make(map[string]bool)
	for p := range enabledSource {
		if retrievalEnforcedPacks[p] {
			enabledRetrieval[p] = true
		}
	}
	p := filepath.Join(workspacePath, filepath.FromSlash(cpeRelativePath))
	raw, missing, readErr := installedReader(workspacePath, readers)(cpeRelativePath)
	fileExists := !missing

	checksumByPath := make(map[string]string)
	if arts, ok := manifest["artifacts"].([]any); ok {
		for _, a := range arts {
			if am, ok := a.(map[string]any); ok {
				ap := strings.ReplaceAll(fmt.Sprintf("%v", am["path"]), "\\", "/")
				cs := strings.TrimSpace(fmt.Sprintf("%v", am["checksum"]))
				if am["checksum"] == nil {
					cs = ""
				}
				checksumByPath[ap] = cs
			}
		}
	}
	_, manifestListed := checksumByPath[cpeRelativePath]
	tc := report["targeted_checks"].(map[string]any)
	if readErr != nil && !missing {
		tc["capability_pack_enforcement"] = map[string]any{"path": p, "ok": false, "errors": []string{readErr.Error()}}
		return
	}

	if len(enabledRetrieval) == 0 {
		if fileExists || manifestListed {
			tc["capability_pack_enforcement"] = map[string]any{
				"path":   p,
				"ok":     false,
				"errors": []string{"orphaned enforcement overlay"},
			}
		}
		return
	}
	if !fileExists {
		tc["capability_pack_enforcement"] = map[string]any{
			"path":   p,
			"ok":     false,
			"errors": []string{"capability-pack usage-enforcement instruction is missing"},
		}
		return
	}
	var errs []string
	text := string(raw)
	if !manifestListed {
		errs = append(errs, "enforcement instruction is not recorded in the manifest artifacts[]")
	} else {
		expCS := checksumByPath[cpeRelativePath]
		if expCS == "" || !installedArtifactChecksumMatches(cpeRelativePath, raw, expCS) {
			errs = append(errs, "manifest checksum does not match the installed enforcement instruction")
		}
	}
	if !strings.Contains(text, cpeRouteBegin) || !strings.Contains(text, cpeRouteEnd) {
		errs = append(errs, "route block markers are missing")
	}
	if !strings.Contains(text, cpeDeferBegin) || !strings.Contains(text, cpeDeferEnd) {
		errs = append(errs, "deferral block markers are missing")
	}
	for _, sm := range cpeSafeguardMarkers {
		if !strings.Contains(text, sm) {
			errs = append(errs, "missing safeguard-invariant marker: "+sm)
		}
	}
	tc["capability_pack_enforcement"] = map[string]any{
		"path":   p,
		"ok":     len(errs) == 0,
		"errors": errs,
	}
}

func writeMarkdownReport(report map[string]any, markdownPath string) {
	lines := []string{
		"# verify-workspace report",
		"",
		fmt.Sprintf("- Workspace: `%v`", report["workspace_path"]),
		fmt.Sprintf("- gsd_home: `%v`", report["gsd_home"]),
		fmt.Sprintf("- Staging dir: `%v`", report["staging_dir"]),
		"",
		"## Strict-Schema Blockers",
		"",
	}
	ssb, _ := report["strict_schema_blockers"].([]map[string]any)
	if len(ssb) == 0 {
		lines = append(lines, "none")
	} else {
		for _, b := range ssb {
			jb, _ := json.Marshal(b)
			lines = append(lines, "- "+string(jb))
		}
	}
	lines = append(lines, "", "## Blockers", "")
	blk, _ := report["blockers"].([]map[string]any)
	if len(blk) == 0 {
		lines = append(lines, "none")
	} else {
		for _, b := range blk {
			jb, _ := json.Marshal(b)
			lines = append(lines, "- "+string(jb))
		}
	}
	lines = append(lines, "", "## Targeted Checks", "")
	tc, _ := report["targeted_checks"].(map[string]any)
	if len(tc) == 0 {
		lines = append(lines, "none")
	} else {
		var keys []string
		for k := range tc {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			cm, _ := tc[k].(map[string]any)
			ok, _ := cm["ok"].(bool)
			st := "FAIL"
			if ok {
				st = "PASS"
			}
			lines = append(lines, fmt.Sprintf("- %s: %s", k, st))
		}
	}
	_ = os.WriteFile(markdownPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// ReportHasFailures returns true when a verification report map contains failing conditions.
func ReportHasFailures(report map[string]any) bool {
	if ssb, ok := report["strict_schema_blockers"].([]map[string]any); ok && len(ssb) > 0 {
		return true
	}
	if ssbAny, ok := report["strict_schema_blockers"].([]any); ok && len(ssbAny) > 0 {
		return true
	}
	if blk, ok := report["blockers"].([]map[string]any); ok && len(blk) > 0 {
		return true
	}
	if blkAny, ok := report["blockers"].([]any); ok && len(blkAny) > 0 {
		return true
	}
	if unres, ok := report["unresolved"].([]map[string]any); ok && len(unres) > 0 {
		return true
	}
	if unresAny, ok := report["unresolved"].([]any); ok && len(unresAny) > 0 {
		return true
	}
	if tc, ok := report["targeted_checks"].(map[string]any); ok {
		for _, v := range tc {
			if cm, ok := v.(map[string]any); ok {
				if okVal, _ := cm["ok"].(bool); !okVal {
					return true
				}
			}
		}
	}
	return false
}

// VerifyWorkspaceMapContext runs deterministic workspace verification with context cancellation.
func VerifyWorkspaceMapContext(
	ctx context.Context,
	workspacePath, gsdHome, stagingDir string,
) (map[string]any, error) {
	return verifyWorkspaceMapContext(ctx, workspacePath, gsdHome, stagingDir, true)
}

// VerifyWorkspaceMapAfterInstall avoids probing Backlogit if installation did not provision it.
func VerifyWorkspaceMapAfterInstall(
	ctx context.Context,
	workspacePath, gsdHome string,
	backlogitProvisioned bool,
) (map[string]any, error) {
	return verifyWorkspaceMapContext(ctx, workspacePath, gsdHome, "", backlogitProvisioned)
}

func verifyWorkspaceMapContext(
	ctx context.Context,
	workspacePath, gsdHome, stagingDir string,
	probeBacklogit bool,
) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	wsAbs, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil, err
	}
	homeAbs, err := filepath.Abs(gsdHome)
	if err != nil {
		return nil, err
	}
	var stagingRoot string
	if stagingDir != "" {
		stagingRoot, _ = filepath.Abs(stagingDir)
	} else {
		stagingRoot = filepath.Join(wsAbs, ".gsd", "staging")
	}
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return nil, err
	}

	strictSchemaBlockers := []map[string]any{}
	warnings := []map[string]any{}
	blockers := []map[string]any{}
	rendered := []map[string]any{}
	skipped := []map[string]any{}
	unresolved := []map[string]any{}
	checksumScan := []map[string]any{}
	schemaContractsMap := map[string]any{}
	startupScriptContracts := map[string]any{}
	migrationProposals := []map[string]any{}
	newArtifacts := []map[string]any{}
	targetedChecks := map[string]any{}

	report := map[string]any{
		"mode":                     "verify-workspace",
		"workspace_path":           wsAbs,
		"gsd_home":                 homeAbs,
		"staging_dir":              stagingRoot,
		"strict_schema_blockers":   strictSchemaBlockers,
		"warnings":                 warnings,
		"warning_instances":        0,
		"blockers":                 blockers,
		"rendered":                 rendered,
		"skipped":                  skipped,
		"unresolved":               unresolved,
		"checksum_scan":            checksumScan,
		"schema_contracts":         schemaContractsMap,
		"startup_script_contracts": startupScriptContracts,
		"migration_proposals":      migrationProposals,
		"new_artifacts":            newArtifacts,
		"targeted_checks":          targetedChecks,
		"learning_signals":         emptyLearningSignals(),
		"portability_findings":     []map[string]any{},
		"report_paths":             map[string]any{},
	}

	manifestPath := filepath.Join(wsAbs, ".gsd", "harness-manifest.yaml")
	configPath := filepath.Join(wsAbs, ".gsd", "config.yaml")
	profilePath := filepath.Join(wsAbs, ".gsd", "workspace-profile.yaml")
	registryPath := filepath.Join(wsAbs, ".gsd", "backlog-registry.yaml")

	rejectedPaths := map[string]error{}
	installedBytes := map[string][]byte{}
	readInstalled := installedArtifactReader(func(rel string) ([]byte, bool, error) {
		key := rel
		_, err := resolveContainedRel(wsAbs, rel)
		if err == nil {
			key = filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
		}
		if err := rejectedPaths[key]; err != nil {
			return nil, false, err
		}
		var raw []byte
		missing := false
		if err == nil {
			if cached, ok := installedBytes[key]; ok {
				return cached, false, nil
			}
			maxBytes := int64(installedArtifactMaxBytes)
			if key == ".gsd/carry-forward.yaml" {
				maxBytes = carryForwardMaxBytes
			}
			raw, missing, err = safeInstalledArtifactBytes(wsAbs, rel, maxBytes)
		}
		if err != nil && !missing {
			rejectedPaths[key] = err
			checksumScan = append(checksumScan, map[string]any{"path": rel, "status": "unreadable", "reason": err.Error()})
			finding := map[string]any{"kind": "unsafe-installed-artifact", "path": rel, "message": err.Error()}
			warnings = append(warnings, finding)
			if key != ".gsd/carry-forward.yaml" {
				blockers = append(blockers, finding)
			}
		} else if err == nil {
			installedBytes[key] = raw
		}
		return raw, missing, err
	})
	loadInstalledYAML := func(rel string) (map[string]any, bool, error) {
		raw, missing, err := readInstalled(rel)
		if err != nil {
			return map[string]any{}, missing, err
		}
		var data map[string]any
		if err := yaml.Unmarshal(raw, &data); err != nil {
			return map[string]any{}, false, err
		}
		if data == nil {
			data = map[string]any{}
		}
		return data, false, nil
	}
	manifest, missing, err := loadInstalledYAML(".gsd/harness-manifest.yaml")
	if missing {
		blockers = append(blockers, map[string]any{
			"kind":    "missing-manifest",
			"path":    manifestPath,
			"message": "verify-workspace requires an installed .gsd/harness-manifest.yaml",
		})
		report["blockers"] = blockers
		jsonPath := filepath.Join(stagingRoot, "verify-workspace-report.json")
		mdPath := filepath.Join(stagingRoot, "verify-workspace-report.md")
		report["report_paths"] = map[string]any{"json": jsonPath, "markdown": mdPath}
		jb, _ := json.MarshalIndent(report, "", "  ")
		_ = os.WriteFile(jsonPath, jb, 0o644)
		writeMarkdownReport(report, mdPath)
		return report, nil
	}

	if err != nil {
		blockers = append(blockers, map[string]any{
			"kind":    "invalid-manifest-yaml",
			"path":    manifestPath,
			"message": err.Error(),
		})
		manifest = map[string]any{}
	}

	config := map[string]any{}
	configValid := true
	if data, missing, loadErr := loadInstalledYAML(".gsd/config.yaml"); !missing {
		config = data
		if loadErr != nil {
			configValid = false
			strictSchemaBlockers = append(strictSchemaBlockers, map[string]any{
				"kind":    "invalid-config-yaml",
				"path":    configPath,
				"message": loadErr.Error(),
			})
			config = map[string]any{}
		}
	}

	profile := map[string]any{}
	if data, missing, loadErr := loadInstalledYAML(".gsd/workspace-profile.yaml"); !missing {
		profile = data
		if loadErr != nil {
			strictSchemaBlockers = append(strictSchemaBlockers, map[string]any{
				"kind":    "invalid-profile-yaml",
				"path":    profilePath,
				"message": loadErr.Error(),
			})
			profile = map[string]any{}
		}
	}

	registry := map[string]any{}
	if data, missing, loadErr := loadInstalledYAML(".gsd/backlog-registry.yaml"); !missing {
		registry = data
		if loadErr != nil {
			warnings = append(warnings, map[string]any{
				"kind":    "invalid-registry-yaml",
				"path":    registryPath,
				"message": loadErr.Error(),
			})
			registry = map[string]any{}
		}
	}

	type schemaTarget struct {
		kind string
		path string
		data map[string]any
	}
	targets := []schemaTarget{
		{"manifest", manifestPath, manifest},
		{"config", configPath, config},
		{"profile", profilePath, profile},
	}
	for _, t := range targets {
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		schemaContractsMap[t.kind] = schemacontracts.SummarizeSchemaContract(t.kind, t.path, t.data)
		if len(t.data) == 0 {
			continue
		}
		stateWarnings := schemacontracts.CollectContractStateWarnings(t.kind, t.path, t.data)
		warnings = append(warnings, stateWarnings...)
		reportedSites := make(map[string]bool)
		for _, w := range warnings {
			if k := schemacontracts.RemovedPackSiteKey(w); k != "" {
				reportedSites[k] = true
			}
		}
		rawSchema, sErr := schemacontracts.ReadContractSchemaBytes(t.kind, homeAbs, t.data)
		var sErrs []string
		if sErr != nil {
			sErrs = []string{fmt.Sprintf("<root>: unable to read schema for %s: %v", t.kind, sErr)}
		} else {
			sErrs = schemaErrorsFromBytes(rawSchema, t.kind, t.data)
			sErrs = append(sErrs, schemacontracts.CheckVersionGatedContractFeatures(t.kind, t.data)...)
		}
		for _, se := range sErrs {
			cls, payload := schemacontracts.ClassifySchemaError(t.kind, t.path, t.data, se)
			if cls == "warning" {
				if sk := schemacontracts.RemovedPackSiteKey(payload); sk != "" {
					if reportedSites[sk] {
						continue
					}
					reportedSites[sk] = true
				}
				warnings = append(warnings, payload)
			} else {
				strictSchemaBlockers = append(strictSchemaBlockers, payload)
			}
		}
	}

	for _, t := range targets {
		if _, err := os.Stat(t.path); err != nil || len(t.data) == 0 {
			continue
		}
		var cw []map[string]any
		for _, w := range warnings {
			if w["path"] == t.path {
				cw = append(cw, w)
			}
		}
		props := schemacontracts.PlanSchemaContractMigrations(t.kind, t.path, t.data, cw)
		migrationProposals = append(migrationProposals, props...)
	}

	_, hasMR := config["model_routing"].(map[string]any)
	configAuthoritative := configValid && len(config) > 0 && hasMR
	variables := deriveTemplateVariablesContext(
		ctx, wsAbs, manifest, config, profile, registry, configAuthoritative,
	)
	testdriveEnabled := slices.Contains(toStrSlice(config["capability_packs"]), "testdrive") ||
		slices.Contains(toStrSlice(manifest["capability_packs"]), "testdrive")
	if testdriveEnabled {
		testdriveCfg, _ := config["testdrive"].(map[string]any)
		if testdriveCfg == nil {
			testdriveCfg, _ = profile["testdrive"].(map[string]any)
		}
		testdrivePath := strOr(testdriveCfg["binary_path"], ".bin/testdrive")
		if _, err := safefs.ResolveContainedPath(wsAbs, testdrivePath); err != nil {
			blockers = append(blockers, map[string]any{
				"kind":    "invalid-testdrive-binary-path",
				"message": fmt.Sprintf("testdrive.binary_path must remain inside the workspace: %v", err),
				"path":    testdrivePath,
			})
		}
	}
	mrBlock, _ := config["model_routing"].(map[string]any)
	if mrBlock == nil {
		mrBlock = map[string]any{}
	}
	escErrs := CheckModelRoutingEscalationConfig(mrBlock)
	if escErrs == nil {
		escErrs = []string{}
	}
	targetedChecks["model_routing_escalation"] = map[string]any{
		"ok":     len(escErrs) == 0,
		"errors": escErrs,
	}
	for _, e := range escErrs {
		blockers = append(blockers, map[string]any{
			"kind":    "invalid-model-routing-escalation",
			"message": e,
		})
	}
	if cfgSV, _ := config["schema_version"].(string); schemacontracts.SupportsWorkflowRefactorSchemaVersion(strings.TrimSpace(cfgSV)) {
		shipFam, _ := modelrouting.ResolveRouteField(mrBlock["ship"], mrBlock["tier2"], "model_family").(string)
		tier3Fam, _ := modelrouting.ResolveRouteField(nil, mrBlock["tier3"], "model_family").(string)
		shipMap, _ := mrBlock["ship"].(map[string]any)
		ack, _ := shipMap["cost_override_acknowledged"].(bool)
		if strings.TrimSpace(shipFam) != "" && strings.TrimSpace(shipFam) == strings.TrimSpace(tier3Fam) && !ack {
			warnings = append(warnings, map[string]any{
				"kind":    "COST_AMPLIFICATION_WARN",
				"path":    filepath.Join(wsAbs, ".gsd", "config.yaml"),
				"message": fmt.Sprintf("COST_AMPLIFICATION_WARN: effective model_routing.ship.model_family (%q) matches Frontier tier3 without model_routing.ship.cost_override_acknowledged: true", strings.TrimSpace(shipFam)),
			})
		}
	}
	var homeBundle *bundle.Bundle
	var toolCtx *ToolScopeContext
	if b, bErr := bundle.Open(homeAbs); bErr == nil {
		homeBundle = b
		toolCtx = LoadToolScopeContext(homeBundle)
		defer func() { _ = homeBundle.Close() }()
	} else {
		blockers = append(blockers, map[string]any{
			"kind":    "invalid-gsd-home-bundle",
			"path":    homeAbs,
			"message": fmt.Sprintf("Failed to open GSD home bundle %q: %v", homeAbs, bErr),
		})
	}

	if installMode, _ := manifest["install_mode"].(string); installMode == "self-install" || hasAllEscalationParityPairs(wsAbs) || hasAnyEscalationMirrorFile(wsAbs) {
		parityErrs := CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, homeBundle)
		if parityErrs == nil {
			parityErrs = []string{}
		}
		targetedChecks["escalation_chain_directive_parity"] = map[string]any{
			"ok":     len(parityErrs) == 0,
			"errors": parityErrs,
		}
		for _, e := range parityErrs {
			blockers = append(blockers, map[string]any{
				"kind":    "escalation-chain-directive-parity",
				"message": e,
			})
		}
	}
	var overridesMap map[string]any
	if configAuthoritative {
		overridesMap, _ = config["overrides"].(map[string]any)
	}

	if arts, ok := manifest["artifacts"].([]any); ok {
		for idx, rawArt := range arts {
			art, ok := rawArt.(map[string]any)
			if !ok {
				continue
			}
			if ow := schemacontracts.RemovedOverlayRecordWarning(manifestPath, idx, art); ow != nil {
				warnings = append(warnings, ow)
				continue
			}
			relPath := fmt.Sprintf("%v", art["path"])
			if !filepath.IsLocal(filepath.FromSlash(relPath)) || hasDotDotComponent(filepath.FromSlash(relPath)) {
				blockers = append(blockers, map[string]any{
					"kind":     "unsafe-artifact-path",
					"artifact": relPath,
					"message":  "Manifest artifact path is not a local relative path.",
				})
				continue
			}
			expChecksum := strings.TrimSpace(fmt.Sprintf("%v", art["checksum"]))
			if art["checksum"] == nil {
				expChecksum = ""
			}
			var checksumStatus string
			fileBytes, missing, readErr := readInstalled(relPath)
			if readErr != nil && !missing {
				continue
			}
			if missing {
				checksumStatus = "missing"
				entry := map[string]any{"path": relPath, "status": "missing"}
				if expChecksum != "" {
					entry["expected"] = expChecksum
				} else {
					entry["reason"] = "manifest checksum missing"
				}
				checksumScan = append(checksumScan, entry)
				warnings = append(warnings, map[string]any{
					"kind":    "missing-installed-artifact",
					"path":    relPath,
					"message": "Manifest-listed artifact is missing from the workspace.",
				})
			} else {
				actChecksum := sha256Bytes(fileBytes)
				if expChecksum != "" {
					if installedArtifactChecksumMatches(relPath, fileBytes, expChecksum) {
						checksumStatus = "unchanged"
						actChecksum = expChecksum
					} else {
						checksumStatus = "user-modified"
					}
					checksumScan = append(checksumScan, map[string]any{
						"path":     relPath,
						"status":   checksumStatus,
						"expected": expChecksum,
						"actual":   actChecksum,
					})
				} else {
					checksumStatus = "checksum-untracked"
					checksumScan = append(checksumScan, map[string]any{
						"path":   relPath,
						"status": "checksum-untracked",
						"actual": actChecksum,
						"reason": "manifest checksum missing",
					})
				}
			}

			tmplStr, _ := art["template"].(string)
			if shell := startupscript.ResolveStartupScriptShell(relPath, tmplStr); shell != "" {
				var contentPtr *string
				if !missing {
					s := string(fileBytes)
					contentPtr = &s
				}
				var cvPtr *string
				if cvStr, ok := art["contract_version"].(string); ok && cvStr != "" {
					s := cvStr
					cvPtr = &s
				}
				cls := startupscript.ClassifyStartupScript(shell, contentPtr, cvPtr)
				if checksumStatus == "user-modified" && (cls["status"] == "known-legacy" || cls["status"] == "current") {
					if cs, ok := cls["custom_sections"].([]string); !ok || len(cs) == 0 {
						cls["status"] = "ambiguous"
					}
				}
				startupScriptContracts[relPath] = cls
				if prop := startupscript.PlanStartupScriptMigration(shell, relPath, cls); prop != nil {
					migrationProposals = append(migrationProposals, prop)
				}
			}

			srcPath, bundleRel, mode := resolveSourceTemplate(homeAbs, wsAbs, art, homeBundle)
			if srcPath == "" || mode == "" {
				reason := "template source could not be resolved deterministically"
				if art["mode"] == "custom" {
					reason = "workspace-owned artifact (mode: custom)"
				}
				skipped = append(skipped, map[string]any{
					"path":     relPath,
					"template": tmplStr,
					"reason":   reason,
				})
				continue
			}
			var srcBytes []byte
			var srcReadErr error
			archiveOnly := homeBundle != nil && homeBundle.IsZip()
			if mode == "workspace" {
				srcBytes, _, srcReadErr = readInstalled(relPath)
			} else {
				tmplRel := strings.TrimPrefix(bundleRel, "templates/")
				if perr := validateTemplateRel(tmplRel); perr != nil {
					blockers = append(blockers, unsafeTemplateBlocker(srcPath, relPath, perr))
					continue
				}
				if archiveOnly {
					srcBytes, srcReadErr = homeBundle.ReadFile(path.Join("templates", filepath.ToSlash(tmplRel)))
				} else {
					contained, perr := safefs.ResolveContainedPath(homeAbs, filepath.Join("templates", filepath.FromSlash(tmplRel)))
					if perr != nil {
						blockers = append(blockers, unsafeTemplateBlocker(srcPath, relPath, perr))
						continue
					}
					srcBytes, srcReadErr = os.ReadFile(contained)
				}
			}
			if srcReadErr != nil {
				if mode == "workspace" {
					skipped = append(skipped, map[string]any{
						"path":     relPath,
						"template": tmplStr,
						"reason":   "workspace-owned source file is missing from the installed workspace",
					})
					continue
				}
				blockers = append(blockers, map[string]any{
					"kind":     "missing-template-source",
					"path":     srcPath,
					"artifact": relPath,
					"message":  "Manifest points at a template or source artifact that does not exist in gsd_home.",
				})
				continue
			}

			stagePath := filepath.Join(stagingRoot, filepath.FromSlash(relPath))
			if _, perr := safefs.ResolveContainedPath(stagingRoot, filepath.FromSlash(relPath)); perr != nil {
				blockers = append(blockers, map[string]any{
					"kind":     "unsafe-artifact-path",
					"artifact": relPath,
					"message":  "Rendered staging path is not contained within the staging root: " + perr.Error(),
				})
				continue
			}
			_ = os.MkdirAll(filepath.Dir(stagePath), 0o755)
			srcContent := string(srcBytes)
			var renderMode string
			if mode == "template" {
				artVars := composeArtifactVariables(variables, mrBlock, relPath, configAuthoritative, overridesMap)
				outText, renderErr := RenderTemplateWithToolScopes(srcPath, srcContent, artVars, toolCtx)
				if renderErr != nil {
					blockers = append(blockers, map[string]any{
						"kind":     "render-error",
						"path":     srcPath,
						"artifact": relPath,
						"message":  renderErr.Error(),
					})
					continue
				}
				_ = os.WriteFile(stagePath, []byte(outText), 0o644)
				renderMode = "rendered"
			} else {
				_ = os.WriteFile(stagePath, srcBytes, 0o644)
				if mode == "workspace" {
					renderMode = "workspace-copied"
				} else {
					renderMode = "copied"
				}
			}
			rendered = append(rendered, map[string]any{
				"path":     relPath,
				"template": srcPath,
				"mode":     renderMode,
			})
			unresolved = append(unresolved, findUnresolvedPlaceholders(stagePath)...)
		}
	}

	if community, ok := manifest["community_templates"].([]any); ok {
		for _, rawEntry := range community {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			rel, _ := entry["installed_path"].(string)
			expected, _ := entry["installed_checksum"].(string)
			raw, missing, err := readInstalled(rel)
			if err != nil && !missing {
				continue
			}
			scan := map[string]any{"path": rel, "expected": expected}
			switch {
			case missing:
				scan["status"] = "missing"
			case expected == "":
				scan["status"] = "checksum-untracked"
				scan["actual"] = sha256Bytes(raw)
			case installedArtifactChecksumMatches(rel, raw, expected):
				scan["status"], scan["actual"] = "unchanged", expected
			default:
				scan["status"], scan["actual"] = "user-modified", sha256Bytes(raw)
			}
			checksumScan = append(checksumScan, scan)
		}
	}

	// Frontmatter conformity check
	fmErrors := checkInstalledAgentFrontmatter(wsAbs, readInstalled)
	skillsDir := filepath.Join(wsAbs, ".github", "skills")
	if entries, err := os.ReadDir(skillsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				if raw, _, err := readInstalled(".github/skills/" + e.Name() + "/SKILL.md"); err == nil {
					parsed := frontmatter.ParseFrontmatter(raw, frontmatter.ModeInstalled)
					findings, _ := frontmatter.CheckSkill(parsed, e.Name(), frontmatter.ModeInstalled)
					for _, fe := range findings {
						if !fe.Informational {
							fmErrors = append(fmErrors, fmt.Sprintf(".github/skills/%s/SKILL.md: %s %s", e.Name(), fe.Code, fe.Key))
						}
					}
				}
			}
		}
	}
	targetedChecks["frontmatter_conformity"] = map[string]any{
		"ok":     len(fmErrors) == 0,
		"errors": fmErrors,
	}
	targetedChecks["adversarial_review_depth_guard"] = checkAdversarialReviewDepthGuard(readInstalled)
	if manifest["install_mode"] == "self-install" && registry["tool_name"] == "backlogit" {
		targetedChecks["ship_backlog_write_ownership"] = checkSelfInstallShipBacklogOwnership(readInstalled, variables["BACKLOG_DIRECTORY"])
	}

	checkCopilotCodeReviewInstruction(report, wsAbs, variables["COPILOT_REVIEW_SCOPE"], readInstalled)
	checkCapabilityPackEnforcement(report, wsAbs, manifest, config, readInstalled)
	checkAgentSkillReferences(report, wsAbs, homeAbs, manifest, readInstalled)
	cfCheck, cfWarnings := checkCarryForwardConfig(wsAbs, homeAbs)
	targetedChecks["carry_forward_config"] = cfCheck
	warnings = append(warnings, cfWarnings...)

	if registry["tool_name"] == "backlogit" {
		surfErrs := backlogsuf.RegistryCLISurfaceErrors(registry, nil)
		targetedChecks["backlog_registry_cli_surface"] = map[string]any{
			"ok":     len(surfErrs) == 0,
			"errors": surfErrs,
		}
		if probeBacklogit {
			engineCheck, engineWarnings := checkBacklogitEngineCompatibilityContext(ctx, wsAbs)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			targetedChecks["backlogit_engine_compatibility"] = engineCheck
			warnings = append(warnings, engineWarnings...)
		} else {
			targetedChecks["backlogit_engine_compatibility"] = map[string]any{
				"ok": true, "probed": false, "status": "skipped_unprovisioned",
			}
		}
	}

	projectName := variables["PROJECT_NAME"]
	if projectName == "" {
		projectName = filepath.Base(wsAbs)
	}
	projNameRe := regexp.MustCompile(`for the \*\*` + regexp.QuoteMeta(projectName) + `\*\* repository`)
	for _, item := range [][2]string{
		{".github/agents/_orchestrator.agent.md", "orchestrator_workspace_identity"},
		{".github/agents/_stage.agent.md", "stage_workspace_identity"},
		{".github/agents/_ship.agent.md", "ship_workspace_identity"},
	} {
		if raw, _, err := readInstalled(item[0]); err == nil {
			content := string(raw)
			hasProj := projNameRe.MatchString(content)
			hasUnres := strings.Contains(content, "{{PROJECT_NAME}}")
			targetedChecks[item[1]] = map[string]any{
				"path":                    item[0],
				"ok":                      hasProj && !hasUnres,
				"has_project_name":        hasProj,
				"has_unresolved_variable": hasUnres,
			}
		}
	}

	portFindings := runPortabilityScan(wsAbs, readInstalled)
	for _, pf := range portFindings {
		warnings = append(warnings, map[string]any{
			"kind":     "portability-finding",
			"path":     pf["path"],
			"message":  pf["message"],
			"rule":     pf["rule"],
			"severity": pf["severity"],
		})
	}

	report["strict_schema_blockers"] = strictSchemaBlockers
	report["warnings"] = warnings
	report["warning_instances"] = len(warnings)
	report["blockers"] = blockers
	report["rendered"] = rendered
	report["skipped"] = skipped
	report["unresolved"] = unresolved
	report["checksum_scan"] = checksumScan
	report["migration_proposals"] = migrationProposals
	report["portability_findings"] = portFindings

	jsonPath := filepath.Join(stagingRoot, "verify-workspace-report.json")
	mdPath := filepath.Join(stagingRoot, "verify-workspace-report.md")
	report["report_paths"] = map[string]any{"json": jsonPath, "markdown": mdPath}
	jb, _ := json.MarshalIndent(report, "", "  ")
	_ = os.WriteFile(jsonPath, jb, 0o644)
	writeMarkdownReport(report, mdPath)
	return report, nil
}

// VerifyWorkspaceMap runs deterministic workspace verification and returns the full report map.
func VerifyWorkspaceMap(workspacePath, gsdHome, stagingDir string) (map[string]any, error) {
	return VerifyWorkspaceMapContext(
		context.Background(), workspacePath, gsdHome, stagingDir,
	)
}

// defaultLookupBacklogitBinary resolves an explicitly opted-in backlogit binary.
func defaultLookupBacklogitBinary() (string, bool) {
	name := strings.TrimSpace(os.Getenv("GSD_BACKLOGIT_BIN"))
	if name == "" {
		return "", false
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", false
	}
	info, err := os.Lstat(abs)
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(abs) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return "", false
	}
	return abs, true
}

// lookupBacklogitBinaryFunc is replaceable so verifier tests stay hermetic.
var lookupBacklogitBinaryFunc = defaultLookupBacklogitBinary

func operationSubstrateCommandAllowed(command string) (bool, error) {
	switch strings.ReplaceAll(strings.TrimSpace(command), `\`, "/") {
	case "gsd", "./.bin/gsd", "./.bin/gsd.exe":
		return true, nil
	default:
		return false, nil
	}
}

func resolveBacklogitBinaryForWorkspace(workspacePath string) (string, bool, error) {
	return resolveBacklogitBinaryForWorkspaceContext(context.Background(), workspacePath)
}

func resolveBacklogitBinaryForWorkspaceContext(
	ctx context.Context,
	workspacePath string,
) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if explicit := strings.TrimSpace(os.Getenv("GSD_BACKLOGIT_BIN")); explicit != "" {
		if reflect.ValueOf(lookupBacklogitBinaryFunc).Pointer() != reflect.ValueOf(defaultLookupBacklogitBinary).Pointer() {
			p, found := lookupBacklogitBinaryFunc()
			return p, found, nil
		}
		p := explicit
		if !filepath.IsAbs(p) {
			p = filepath.Join(workspacePath, p)
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", false, fmt.Errorf("resolve GSD_BACKLOGIT_BIN: %w", err)
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return "", false, fmt.Errorf("inspect GSD_BACKLOGIT_BIN %s: %w", abs, err)
		}
		if backlogroot.IsSymlinkOrReparsePoint(abs) ||
			info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return "", false, fmt.Errorf("%w: GSD_BACKLOGIT_BIN %s is not a regular non-linked file", safefs.ErrPathEscape, abs)
		}
		return abs, true, nil
	}
	if reflect.ValueOf(lookupBacklogitBinaryFunc).Pointer() != reflect.ValueOf(defaultLookupBacklogitBinary).Pointer() {
		p, found := lookupBacklogitBinaryFunc()
		return p, found, nil
	}
	workspacePath, err := filepath.Abs(workspacePath)
	if err != nil {
		return "", false, fmt.Errorf("resolve workspace for backlogit probe: %w", err)
	}
	names := []string{"backlogit.exe", "backlogit"}
	if runtime.GOOS != "windows" {
		names = []string{"backlogit", "backlogit.exe"}
	}
	for _, name := range names {
		rel := filepath.Join(".bin", name)
		candidate, resolveErr := safefs.ResolveContainedPath(workspacePath, rel)
		if resolveErr != nil {
			return "", false, resolveErr
		}
		info, statErr := os.Lstat(candidate)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return "", false, fmt.Errorf("inspect workspace backlogit candidate %s: %w", rel, statErr)
		}
		if backlogroot.IsSymlinkOrReparsePoint(candidate) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return "", false, fmt.Errorf("%w: workspace backlogit candidate %s is not a regular non-linked file", safefs.ErrPathEscape, rel)
		}
		tracked, trackedErr := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist:      []string{"git"},
			Argv:           []string{"git", "ls-files", "-z", "--", ".bin"},
			Dir:            workspacePath,
			Env:            gates.SanitizedGitEnv(),
			WorkspaceRoot:  workspacePath,
			MaxOutputBytes: 1 << 20,
		})
		if trackedErr != nil {
			return "", false, fmt.Errorf("verify workspace backlogit candidate is untracked: %w", trackedErr)
		}
		switch tracked.ExitCode {
		case 0:
			want := filepath.ToSlash(rel)
			for _, entry := range strings.Split(string(tracked.Stdout), "\x00") {
				entry = filepath.ToSlash(entry)
				if entry == want || (runtime.GOOS == "windows" && strings.EqualFold(entry, want)) {
					return "", false, fmt.Errorf("tracked-binary refused: %s", rel)
				}
			}
			return candidate, true, nil
		default:
			return "", false, fmt.Errorf("git ls-files could not verify %s is untracked (exit %d): %s", rel, tracked.ExitCode, strings.TrimSpace(string(tracked.Stderr)))
		}
	}
	return "", false, nil
}

// checkBacklogitEngineCompatibility probes the installed backlogit build against
// the engine compatibility registry. It is advisory: drift yields a warning,
// never a failure, so CI environments with older pinned binaries stay green.
func checkBacklogitEngineCompatibility(workspacePath string) (map[string]any, []map[string]any) {
	return checkBacklogitEngineCompatibilityContext(context.Background(), workspacePath)
}

func checkBacklogitEngineCompatibilityContext(
	ctx context.Context,
	workspacePath string,
) (map[string]any, []map[string]any) {
	bin, found, err := resolveBacklogitBinaryForWorkspaceContext(ctx, workspacePath)
	if err != nil {
		return map[string]any{"ok": true, "probed": false, "status": "binary_refused", "error": err.Error()}, nil
	}
	if !found {
		return map[string]any{"ok": true, "probed": false, "status": "binary_not_installed"}, nil
	}
	ver, commit, _, err := probeBacklogitVersionForVerificationContext(ctx, bin, 30*time.Second)
	if err != nil {
		return map[string]any{"ok": true, "probed": false, "status": "probe_failed", "error": err.Error()}, nil
	}
	report := gates.EvaluateEngineRegistryCompatibilityForWorkspace(workspacePath, ver, commit, "cli")
	check := map[string]any{
		"ok":                 true,
		"probed":             true,
		"version":            ver,
		"commit":             commit,
		"engine_verdict":     report.EngineVerdict,
		"unverified_entries": report.UnverifiedEntries,
	}
	var warns []map[string]any
	if len(report.UnverifiedEntries) > 0 {
		cascadeLines, _ := gates.LoadWorkspaceEngineCompatibility(workspacePath)
		warns = append(warns, map[string]any{
			"kind": "backlogit-engine-version-unverified",
			"message": fmt.Sprintf("backlogit %s is not verified for engine behaviors %s (verified minor lines: %s)",
				ver, strings.Join(report.UnverifiedEntries, ", "), strings.Join(cascadeLines, ", ")),
		})
	}
	return check, warns
}

func probeBacklogitVersionForVerificationContext(
	parent context.Context,
	binaryPath string,
	timeout time.Duration,
) (version, commit string, latency time.Duration, err error) {
	if reflect.ValueOf(gates.ProbeBacklogitVersionFunc).Pointer() !=
		reflect.ValueOf(gates.ProbeBacklogitVersionCLI).Pointer() {
		return gates.ProbeBacklogitVersionFunc(binaryPath, timeout)
	}
	if strings.TrimSpace(binaryPath) == "" {
		return "", "", 0, errors.New("backlogit binary path is empty")
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "version", "--no-update-check", "--format", "json")
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = gates.SanitizedRuntimeProbeEnvironment()
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	start := time.Now()
	runErr := cmd.Run()
	latency = time.Since(start)
	if runErr != nil {
		if parent.Err() != nil {
			return "", "", latency, fmt.Errorf("backlogit version probe canceled: %w", parent.Err())
		}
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
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		return "", "", latency, fmt.Errorf("backlogit version probe returned invalid JSON: %w", err)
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

// VerifyWorkspace runs VerifyWorkspaceMap and returns a structured VerifyReport.
func VerifyWorkspace(workspacePath, gsdHome, stagingDir string) (VerifyReport, error) {
	raw, err := VerifyWorkspaceMap(workspacePath, gsdHome, stagingDir)
	if err != nil {
		return VerifyReport{}, err
	}
	tc, _ := raw["targeted_checks"].(map[string]any)
	passed := 0
	failed := 0
	for _, v := range tc {
		if cm, ok := v.(map[string]any); ok {
			if okVal, _ := cm["ok"].(bool); okVal {
				passed++
			} else {
				failed++
			}
		}
	}
	hasFail := ReportHasFailures(raw)
	if hasFail && failed == 0 {
		failed = 1
	}
	if !hasFail && passed == 0 {
		passed = 1
	}
	status := "PASS"
	if hasFail {
		status = "FAIL"
	}
	warns, _ := raw["warnings"].([]map[string]any)
	return VerifyReport{
		Status: status,
		Summary: VerifySummary{
			TotalChecks: passed + failed,
			Passed:      passed,
			Failed:      failed,
			Warnings:    len(warns),
		},
		Raw: raw,
	}, nil
}
