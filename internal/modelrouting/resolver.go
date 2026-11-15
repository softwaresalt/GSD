// Package modelrouting implements the pure model_routing resolver, raw YAML guard, and site registry.
package modelrouting

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/softwaresalt/GSD/internal/frontmatter"
)

// Constants for model routing.
const (
	EscalationFallbackTier    = "tier3"
	OrchestratorDefaultFamily = "gpt-5.4"
	AgentSitePrefix           = "agent:"
)

var (
	// RouteFields lists all route fields in resolution order.
	RouteFields = []string{"model_family", "model_provider", "reasoning_effort", "context_tier"}

	// RoleDefaultTier maps pipeline roles to their default tier.
	RoleDefaultTier = map[string]string{
		"orchestrator": "tier2",
		"stage":        "tier3",
		"ship":         "tier2",
	}

	// EscalationRoles lists roles that support escalation routes.
	EscalationRoles = []string{"stage", "ship"}

	// TierOwnFamilyDefault maps each tier to its documented default model_family.
	TierOwnFamilyDefault = map[string]string{
		"tier1": "gpt-5.4-mini",
		"tier2": "claude-sonnet-5",
		"tier3": "claude-opus-5",
	}

	escalationRouteFields = []string{"model_family", "model_provider", "reasoning_effort"}
	// escalationDirectFields are the direct per-block fields that may not coexist with chain.
	escalationDirectFields   = []string{"model_family", "model_provider", "reasoning_effort", "context_tier"}
	escalationChainLevelKeys = map[string]bool{"route": true, "model_family": true, "model_provider": true, "reasoning_effort": true, "context_tier": true}
	sitesList                = map[string]bool{"stage": true, "ship": true, "orchestrator": true}
	kindsList                = map[string]bool{"route": true, "escalation": true}

	// ModelRoutingKnownKeys is the closed set of keys recognized under model_routing.
	ModelRoutingKnownKeys = map[string]bool{
		"tier1":          true,
		"tier2":          true,
		"tier3":          true,
		"orchestrator":   true,
		"stage":          true,
		"ship":           true,
		"escalation":     true,
		"anchor_review":  true,
		"alt_review":     true,
		"alt_doc_review": true,
		"routes":         true,
		"bindings":       true,
		// unavailable_routes / unavailable_families declare dispatchability denylists consumed by
		// ordered escalation.chain resolution (040-DL D7 R2).
		"unavailable_routes":   true,
		"unavailable_families": true,
	}

	agentIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	pipelineAgents = map[string]string{
		"_orchestrator": "orchestrator",
		"_stage":        "stage",
		"_ship":         "ship",
	}
	tierKeysSet        = map[string]bool{"tier1": true, "tier2": true, "tier3": true}
	reservedRouteNames = map[string]bool{"tier1": true, "tier2": true, "tier3": true, "default": true}
)

func nonblank(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func asMapping(v any) map[string]any {
	if m, ok := v.(map[string]any); ok && m != nil {
		return m
	}
	return map[string]any{}
}

func asText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// TierDict normalizes model_routing.<tierKey> (plain string or mapping) to a mapping.
func TierDict(modelRouting map[string]any, tierKey string) map[string]any {
	tier := modelRouting[tierKey]
	if s, ok := tier.(string); ok && strings.TrimSpace(s) != "" {
		return map[string]any{"model": s, "model_family": s}
	}
	if m, ok := tier.(map[string]any); ok && m != nil {
		return m
	}
	return map[string]any{}
}

// TierFallbackDict returns a tier mapping whose model_family defaults to the tier's own documented family.
func TierFallbackDict(modelRouting map[string]any, tierKey string) map[string]any {
	raw := TierDict(modelRouting, tierKey)
	res := make(map[string]any, len(raw)+1)
	for k, v := range raw {
		res[k] = v
	}
	if !nonblank(res["model_family"]) {
		if ownDefault, ok := TierOwnFamilyDefault[tierKey]; ok && ownDefault != "" {
			if m, ok := res["model"].(string); ok && m != "" {
				res["model_family"] = m
			} else {
				res["model_family"] = ownDefault
			}
		}
	}
	return res
}

func routeField(route, tierFallback any, field, routeLabel, tierLabel string) (any, *string) {
	if rm, ok := route.(map[string]any); ok {
		if val := rm[field]; nonblank(val) {
			lbl := fmt.Sprintf("%s.%s", routeLabel, field)
			return val, &lbl
		}
	}
	var tier map[string]any
	if s, ok := tierFallback.(string); ok && strings.TrimSpace(s) != "" {
		tier = map[string]any{"model": s, "model_family": s}
	} else if m, ok := tierFallback.(map[string]any); ok && m != nil {
		tier = m
	} else {
		tier = map[string]any{}
	}
	fallbackVal, hasKey := tier[field]
	if field != "context_tier" {
		if s, ok := fallbackVal.(string); ok && s != "" && strings.TrimSpace(s) == "" {
			fallbackVal = nil
			hasKey = false
		}
	}
	lbl := fmt.Sprintf("%s.%s", tierLabel, field)
	if field == "model_family" && !nonblank(fallbackVal) {
		fallbackVal, hasKey = tier["model"]
		lbl = fmt.Sprintf("%s.model", tierLabel)
	}
	if hasKey && isTruthyValue(fallbackVal) {
		return fallbackVal, &lbl
	}
	return fallbackVal, nil
}

func isTruthyValue(v any) bool {
	if v == nil {
		return false
	}
	if s, ok := v.(string); ok {
		return s != ""
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return true
}

// ResolveRouteField resolves a single route field with per-field fallback to tierFallback.
func ResolveRouteField(route, tierFallback any, field string) any {
	val, _ := routeField(route, tierFallback, field, "", "")
	return val
}

func contextTierWithLabel(route, tierFallback any, routeLabel, tierLabel string) (string, string) {
	val, lbl := routeField(route, tierFallback, "context_tier", routeLabel, tierLabel)
	if nonblank(val) && lbl != nil {
		return asText(val), *lbl
	}
	return "default", "default.context_tier"
}

// ResolveContextTier resolves a route's context_tier: route -> tier -> "default".
func ResolveContextTier(route, tierFallback any) string {
	val, _ := contextTierWithLabel(route, tierFallback, "", "")
	return val
}

// EscalationRouteHasAnyField returns true when a route declares at least one non-empty family/provider/effort.
func EscalationRouteHasAnyField(route any) bool {
	m, ok := route.(map[string]any)
	if !ok {
		return false
	}
	for _, f := range escalationRouteFields {
		if nonblank(m[f]) {
			return true
		}
	}
	return false
}

func escalationBlocks(modelRouting map[string]any) (map[string]any, map[string]map[string]any) {
	flat := asMapping(modelRouting["escalation"])
	nested := make(map[string]map[string]any, len(EscalationRoles))
	for _, role := range EscalationRoles {
		nested[role] = asMapping(asMapping(modelRouting[role])["escalation"])
	}
	return flat, nested
}

// EscalationBlockHasChain returns true when an escalation block declares a chain key. A declared
// chain is recognized even when malformed so validation can reject it instead of ignoring it.
func EscalationBlockHasChain(block any) bool {
	m, ok := block.(map[string]any)
	if !ok {
		return false
	}
	_, has := m["chain"]
	return has
}

func escalationBlockHasDirectFields(block map[string]any) bool {
	for _, f := range escalationDirectFields {
		if nonblank(block[f]) {
			return true
		}
	}
	return false
}

// NestedEscalationDeclared returns true if any nested <role>.escalation declares a family, provider, effort, or chain.
func NestedEscalationDeclared(modelRouting map[string]any) bool {
	_, nested := escalationBlocks(modelRouting)
	for _, block := range nested {
		if EscalationRouteHasAnyField(block) || EscalationBlockHasChain(block) {
			return true
		}
	}
	return false
}

// IsEscalationAmbiguous returns true when the legacy flat escalation and any nested <role>.escalation
// (fields or chain) are both declared, or when one <role>.escalation block declares chain alongside
// direct escalation fields.
func IsEscalationAmbiguous(modelRouting map[string]any) bool {
	flat, nested := escalationBlocks(modelRouting)
	if EscalationRouteHasAnyField(flat) && NestedEscalationDeclared(modelRouting) {
		return true
	}
	for _, block := range nested {
		if EscalationBlockHasChain(block) && escalationBlockHasDirectFields(block) {
			return true
		}
	}
	return false
}

// EffectiveEscalationRoute resolves the effective (family, provider, effort) escalation route for one role.
// A declared escalation.chain resolves to the first dispatchable, non-same-route level.
func EffectiveEscalationRoute(modelRouting map[string]any, role string) (string, string, string) {
	flat, nested := escalationBlocks(modelRouting)
	block := nested[role]
	if len(block) == 0 {
		block = asMapping(asMapping(modelRouting[role])["escalation"])
	}
	if EscalationBlockHasChain(block) {
		rr := resolveEscalation(modelRouting, role, nil)
		return rr.ModelFamily, rr.ModelProvider, rr.ReasoningEffort
	}
	source := flat
	if EscalationRouteHasAnyField(block) {
		source = block
	}
	fallback := TierFallbackDict(modelRouting, EscalationFallbackTier)
	family := asText(ResolveRouteField(source, fallback, "model_family"))
	provider := asText(ResolveRouteField(source, fallback, "model_provider"))
	effort := asText(ResolveRouteField(source, fallback, "reasoning_effort"))
	return family, provider, effort
}

func escalationContextTierWithLabel(modelRouting map[string]any, role string) (string, string) {
	flat, nested := escalationBlocks(modelRouting)
	block := nested[role]
	if len(block) == 0 {
		block = asMapping(asMapping(modelRouting[role])["escalation"])
	}
	if nestedVal := block["context_tier"]; nonblank(nestedVal) {
		return asText(nestedVal), fmt.Sprintf("%s.escalation.context_tier", role)
	}
	source := flat
	if EscalationRouteHasAnyField(block) {
		source = map[string]any{}
	}
	fallback := TierFallbackDict(modelRouting, EscalationFallbackTier)
	return contextTierWithLabel(source, fallback, "escalation", EscalationFallbackTier)
}

// EffectiveEscalationContextTier resolves the effective escalation context_tier for one role.
func EffectiveEscalationContextTier(modelRouting map[string]any, role string) string {
	_, nested := escalationBlocks(modelRouting)
	block := nested[role]
	if len(block) == 0 {
		block = asMapping(asMapping(modelRouting[role])["escalation"])
	}
	if EscalationBlockHasChain(block) {
		return resolveEscalation(modelRouting, role, nil).ContextTier
	}
	val, _ := escalationContextTierWithLabel(modelRouting, role)
	return val
}

const (
	// EscalationChainMaxLevels is the maximum number of levels allowed in escalation.chain.
	EscalationChainMaxLevels = 3
	// KeyUnavailableRoutes is the model_routing key listing unavailable catalog route names.
	KeyUnavailableRoutes = "unavailable_routes"
	// KeyUnavailableFamilies is the model_routing key listing unavailable model families.
	KeyUnavailableFamilies = "unavailable_families"

	escalationChainMaxLevels = EscalationChainMaxLevels

	escalationChainInvalidPrefix = "ROUTING_ESCALATION_CHAIN_INVALID: "
	escalationAmbiguousPrefix    = "AMBIGUOUS_ESCALATION_CONFIG: "
)

// MergeRuntimeUnavailable classifies runtime --unavailable tokens into unavailable_routes and
// unavailable_families on modelRouting, preserving ambiguous tokens in both lists.
func MergeRuntimeUnavailable(modelRouting map[string]any, tokens []string) {
	if modelRouting == nil || len(tokens) == 0 {
		return
	}
	declaredRoutes := map[string]bool{}
	for name := range asMapping(modelRouting["routes"]) {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			declaredRoutes[trimmed] = true
		}
	}
	declaredFamilies := collectDeclaredModelFamilies(modelRouting)

	var routeTokens, familyTokens []string
	for _, raw := range tokens {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		isRoute := declaredRoutes[tok]
		isFamily := declaredFamilies[tok]
		switch {
		case isRoute && !isFamily:
			routeTokens = append(routeTokens, tok)
		case isFamily && !isRoute:
			familyTokens = append(familyTokens, tok)
		default:
			routeTokens = append(routeTokens, tok)
			familyTokens = append(familyTokens, tok)
		}
	}

	if len(routeTokens) > 0 {
		existing, _ := unavailableList(modelRouting, KeyUnavailableRoutes)
		modelRouting[KeyUnavailableRoutes] = mergeUniqueTokens(existing, routeTokens)
	}
	if len(familyTokens) > 0 {
		existing, _ := unavailableList(modelRouting, KeyUnavailableFamilies)
		modelRouting[KeyUnavailableFamilies] = mergeUniqueTokens(existing, familyTokens)
	}
}

func collectDeclaredModelFamilies(modelRouting map[string]any) map[string]bool {
	families := map[string]bool{}
	addFamily := func(m map[string]any) {
		if fam := strings.TrimSpace(asText(m["model_family"])); fam != "" {
			families[fam] = true
			return
		}
		if mod := strings.TrimSpace(asText(m["model"])); mod != "" {
			families[mod] = true
		}
	}
	for _, tk := range []string{"tier1", "tier2", "tier3"} {
		addFamily(TierFallbackDict(modelRouting, tk))
	}
	if _, hasOrch := modelRouting["orchestrator"]; hasOrch {
		orch := asMapping(modelRouting["orchestrator"])
		if strings.TrimSpace(asText(orch["model_family"])) == "" {
			families[OrchestratorDefaultFamily] = true
		}
	}
	for _, rk := range []string{"orchestrator", "stage", "ship", "anchor_review", "alt_review", "alt_doc_review", "escalation"} {
		m := asMapping(modelRouting[rk])
		addFamily(m)
		if esc := asMapping(m["escalation"]); len(esc) > 0 {
			addFamily(esc)
			collectChainFamilies(modelRouting, esc, addFamily)
		}
	}
	collectChainFamilies(modelRouting, asMapping(modelRouting["escalation"]), addFamily)
	for _, raw := range asMapping(modelRouting["routes"]) {
		entry := asMapping(raw)
		addFamily(entry)
		if tierName := strings.TrimSpace(asText(entry["tier"])); tierKeysSet[tierName] {
			addFamily(TierFallbackDict(modelRouting, tierName))
		}
	}
	for _, raw := range asMapping(modelRouting["bindings"]) {
		bm := asMapping(raw)
		addFamily(bm)
		if routeRef := strings.TrimSpace(asText(bm["route"])); routeRef != "" {
			if delta, tierKey, _, errStr := resolveRouteRef(modelRouting, routeRef); errStr == "" {
				addFamily(delta)
				addFamily(TierFallbackDict(modelRouting, tierKey))
			}
		}
	}
	return families
}

func collectChainFamilies(modelRouting, esc map[string]any, addFamily func(map[string]any)) {
	visit := func(item map[string]any) {
		addFamily(item)
		if routeRef := strings.TrimSpace(asText(item["route"])); routeRef != "" {
			if delta, tierKey, _, errStr := resolveRouteRef(modelRouting, routeRef); errStr == "" {
				addFamily(delta)
				addFamily(TierFallbackDict(modelRouting, tierKey))
			}
		}
	}
	switch raw := esc["chain"].(type) {
	case []any:
		for _, item := range raw {
			visit(asMapping(item))
		}
	case []map[string]any:
		for _, item := range raw {
			visit(item)
		}
	}
}

func mergeUniqueTokens(existing, extra []string) []string {
	out := make([]string, 0, len(existing)+len(extra))
	seen := make(map[string]bool, len(existing)+len(extra))
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range existing {
		add(s)
	}
	for _, s := range extra {
		add(s)
	}
	return out
}

// unavailableList reads model_routing.<key> as a list of non-empty strings. ok is false when the
// value is declared with an invalid shape. An absent or null key is an empty valid list.
func unavailableList(modelRouting map[string]any, key string) ([]string, bool) {
	raw, present := modelRouting[key]
	if !present || raw == nil {
		return nil, true
	}
	var items []string
	switch v := raw.(type) {
	case []string:
		items = v
	case []any:
		for _, item := range v {
			s, isStr := item.(string)
			if !isStr {
				return nil, false
			}
			items = append(items, s)
		}
	default:
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, s := range items {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func unavailableSet(modelRouting map[string]any, key string) map[string]bool {
	items, _ := unavailableList(modelRouting, key)
	set := make(map[string]bool, len(items))
	for _, s := range items {
		set[s] = true
	}
	return set
}

func chainLevels(block map[string]any) ([]map[string]any, string) {
	var raw []any
	switch v := block["chain"].(type) {
	case []any:
		raw = v
	case []map[string]any:
		for _, l := range v {
			raw = append(raw, l)
		}
	default:
		return nil, "escalation.chain must be a list of 1..3 levels"
	}
	if len(raw) < 1 || len(raw) > escalationChainMaxLevels {
		return nil, fmt.Sprintf("escalation.chain must declare 1..%d levels, got %d", escalationChainMaxLevels, len(raw))
	}
	levels := make([]map[string]any, 0, len(raw))
	for i, item := range raw {
		level, ok := item.(map[string]any)
		if !ok || level == nil {
			return nil, fmt.Sprintf("escalation.chain[%d] must be a mapping", i)
		}
		for k := range level {
			if !escalationChainLevelKeys[k] {
				return nil, fmt.Sprintf("escalation.chain[%d] has unsupported key %q", i, k)
			}
		}
		if rv, declared := level["route"]; declared && !nonblank(rv) {
			return nil, fmt.Sprintf("escalation.chain[%d].route must be a non-empty string", i)
		}
		if !nonblank(level["route"]) && !EscalationRouteHasAnyField(level) {
			return nil, fmt.Sprintf("escalation.chain[%d] must declare route or at least one of model_family/model_provider/reasoning_effort", i)
		}
		levels = append(levels, level)
	}
	return levels, ""
}

// ValidateEscalationChain validates the ordered escalation.chain shape, its ambiguity with direct
// and legacy flat escalation fields, and the unavailable_routes/unavailable_families lists. It
// validates one role, or all escalation roles when role is empty. It returns "" when valid, else
// an AMBIGUOUS_ESCALATION_CONFIG or ROUTING_ESCALATION_CHAIN_INVALID message.
func ValidateEscalationChain(modelRouting map[string]any, role string) string {
	for _, key := range []string{"unavailable_routes", "unavailable_families"} {
		if _, ok := unavailableList(modelRouting, key); !ok {
			return fmt.Sprintf("%smodel_routing.%s must be a list of non-empty strings", escalationChainInvalidPrefix, key)
		}
	}
	flat := asMapping(modelRouting["escalation"])
	if _, has := flat["max_cycles"]; has {
		return escalationChainInvalidPrefix + "model_routing.escalation.max_cycles is not supported"
	}
	roles := EscalationRoles
	if role != "" {
		roles = []string{role}
	}
	for _, r := range roles {
		block, ok := asMapping(modelRouting[r])["escalation"].(map[string]any)
		if !ok || block == nil {
			continue
		}
		if _, has := block["max_cycles"]; has {
			return fmt.Sprintf("%smodel_routing.%s.escalation.max_cycles is not supported", escalationChainInvalidPrefix, r)
		}
		if !EscalationBlockHasChain(block) {
			continue
		}
		if escalationBlockHasDirectFields(block) {
			return fmt.Sprintf("%smodel_routing.%s.escalation declares chain alongside direct escalation fields -- fail closed, never auto-pick a winner (040-DL D7). Use either chain or direct fields.", escalationAmbiguousPrefix, r)
		}
		if EscalationRouteHasAnyField(flat) {
			return fmt.Sprintf("%smodel_routing.%s.escalation.chain is declared alongside the legacy flat model_routing.escalation -- fail closed, never auto-pick a winner (040-DL D7). Remove the legacy flat escalation.", escalationAmbiguousPrefix, r)
		}
		levels, errStr := chainLevels(block)
		if errStr != "" {
			return fmt.Sprintf("%smodel_routing.%s.%s", escalationChainInvalidPrefix, r, errStr)
		}
		for i, level := range levels {
			if nonblank(level["route"]) {
				if _, _, _, refErr := resolveRouteRef(modelRouting, strings.TrimSpace(asText(level["route"]))); refErr != "" {
					return fmt.Sprintf("%smodel_routing.%s.escalation.chain[%d].route: %s", escalationChainInvalidPrefix, r, i, refErr)
				}
			}
		}
	}
	return ""
}

type chainTuple struct{ family, provider, effort string }

// sameRoute mirrors the same-route guard: equal family with no conflicting provider or effort.
func sameRoute(a, b chainTuple) bool {
	if !nonblank(a.family) || a.family != b.family {
		return false
	}
	if a.provider != "" && b.provider != "" && a.provider != b.provider {
		return false
	}
	if a.effort != "" && b.effort != "" && a.effort != b.effort {
		return false
	}
	return true
}

// chainLevelValues resolves one chain level's route fields: level fields, then the referenced route
// entry, then the referenced tier (tier3 for a level without route). Labels are prefixed with the
// level's resolution path.
func chainLevelValues(modelRouting map[string]any, role string, idx int, level map[string]any) (map[string]string, []string, string, string) {
	base := fmt.Sprintf("%s.escalation.chain[%d]", role, idx)
	routeName := ""
	tierKey := EscalationFallbackTier
	var entry map[string]any
	entryLabel := ""
	if nonblank(level["route"]) {
		routeName = strings.TrimSpace(asText(level["route"]))
		e, tk, lbl, refErr := resolveRouteRef(modelRouting, routeName)
		if refErr != "" {
			return nil, nil, routeName, escalationChainInvalidPrefix + refErr
		}
		entry, tierKey, entryLabel = e, tk, lbl
	}
	tier := TierFallbackDict(modelRouting, tierKey)
	values := make(map[string]string, 4)
	var labels []string
	for _, f := range escalationRouteFields {
		switch {
		case nonblank(level[f]):
			values[f] = asText(level[f])
			labels = append(labels, base+"."+f)
		case entry != nil && entryLabel != "" && nonblank(entry[f]):
			values[f] = asText(entry[f])
			labels = append(labels, base+"."+entryLabel+"."+f)
		default:
			val, lbl := routeField(map[string]any{}, tier, f, "", tierKey)
			values[f] = asText(val)
			if lbl != nil && values[f] != "" {
				labels = append(labels, base+"."+*lbl)
			}
		}
	}
	switch {
	case nonblank(level["context_tier"]):
		values["context_tier"] = asText(level["context_tier"])
		labels = append(labels, base+".context_tier")
	case entry != nil && entryLabel != "" && nonblank(entry["context_tier"]):
		values["context_tier"] = asText(entry["context_tier"])
		labels = append(labels, base+"."+entryLabel+".context_tier")
	default:
		val, lbl := routeField(map[string]any{}, tier, "context_tier", "", tierKey)
		if nonblank(val) && lbl != nil {
			values["context_tier"] = asText(val)
			labels = append(labels, base+"."+*lbl)
		} else {
			values["context_tier"] = "default"
			labels = append(labels, base+".default.context_tier")
		}
	}
	return values, labels, routeName, ""
}

// resolveEscalationChain selects the first level that is dispatchable and not a same-route no-op
// against the acting role's own route and earlier skipped levels.
func resolveEscalationChain(modelRouting map[string]any, role string, installedRoles map[string]bool, levels []map[string]any) ResolvedRoute {
	unavailRoutes := unavailableSet(modelRouting, "unavailable_routes")
	unavailFamilies := unavailableSet(modelRouting, "unavailable_families")
	var roleTuple *chainTuple
	if _, roleInMR := modelRouting[role]; roleInMR || installedRoles[role] {
		rr := resolveRoleRoute(modelRouting, role)
		roleTuple = &chainTuple{rr.ModelFamily, rr.ModelProvider, rr.ReasoningEffort}
	}
	tc := EscalationFallbackTier
	var skipped []chainTuple
	sawUnavailable := false
	var lastValues map[string]string
	var lastLabels []string
	for i, level := range levels {
		values, labels, routeName, errStr := chainLevelValues(modelRouting, role, i, level)
		if errStr != "" {
			return errorRoute(role, "escalation", errStr)
		}
		lastValues, lastLabels = values, labels
		tuple := chainTuple{values["model_family"], values["model_provider"], values["reasoning_effort"]}
		if (routeName != "" && unavailRoutes[routeName]) || unavailFamilies[tuple.family] {
			sawUnavailable = true
			skipped = append(skipped, tuple)
			continue
		}
		same := roleTuple != nil && sameRoute(*roleTuple, tuple)
		for _, s := range skipped {
			if sameRoute(s, tuple) {
				same = true
			}
		}
		if same {
			skipped = append(skipped, tuple)
			continue
		}
		return finishRoute(role, "escalation", values, &tc, labels, nil, nil, "nested_chain")
	}
	token := "ESCALATION_DEGRADED: same-route"
	if sawUnavailable {
		token = "ESCALATION_DEGRADED: route-unavailable"
	}
	return finishRoute(role, "escalation", lastValues, &tc, lastLabels, []string{token}, nil, "nested_chain")
}

// ResolvedRoute holds the resolution outcome for one invocation site.
type ResolvedRoute struct {
	Site            string
	Kind            string
	ModelFamily     string
	ModelProvider   string
	ReasoningEffort string
	ContextTier     string
	TierClass       *string
	ResolutionChain []string
	Degraded        []string
	Errors          []string
	Source          string
}

// ToDocument formats the ResolvedRoute as a JSON-serializable map.
func (r ResolvedRoute) ToDocument() map[string]any {
	var tc any
	if r.TierClass != nil {
		tc = *r.TierClass
	}
	chain := r.ResolutionChain
	if chain == nil {
		chain = []string{}
	}
	deg := r.Degraded
	if deg == nil {
		deg = []string{}
	}
	errs := r.Errors
	if errs == nil {
		errs = []string{}
	}
	return map[string]any{
		"site": r.Site,
		"kind": r.Kind,
		"resolved": map[string]any{
			"model_family":     r.ModelFamily,
			"model_provider":   r.ModelProvider,
			"reasoning_effort": r.ReasoningEffort,
			"context_tier":     r.ContextTier,
			"tier_class":       tc,
		},
		"resolution_chain": chain,
		"degraded":         deg,
		"errors":           errs,
	}
}

func errorRoute(site, kind, errMsg string) ResolvedRoute {
	return ResolvedRoute{
		Site:            site,
		Kind:            kind,
		ResolutionChain: []string{},
		Degraded:        []string{},
		Errors:          []string{errMsg},
	}
}

func finishRoute(site, kind string, values map[string]string, tierClass *string, chain, degraded, errs []string, source string) ResolvedRoute {
	if !nonblank(values["model_family"]) {
		errs = append(errs, "ROUTING_UNRESOLVED: model_family")
	}
	validCT := false
	for _, allowed := range frontmatter.ContextTierValues {
		if values["context_tier"] == allowed {
			validCT = true
			break
		}
	}
	if !validCT {
		errs = append(errs, "ROUTING_INVALID: context_tier")
	}
	if chain == nil {
		chain = []string{}
	}
	if degraded == nil {
		degraded = []string{}
	}
	if errs == nil {
		errs = []string{}
	}
	return ResolvedRoute{
		Site:            site,
		Kind:            kind,
		ModelFamily:     values["model_family"],
		ModelProvider:   values["model_provider"],
		ReasoningEffort: values["reasoning_effort"],
		ContextTier:     values["context_tier"],
		TierClass:       tierClass,
		ResolutionChain: chain,
		Degraded:        degraded,
		Errors:          errs,
		Source:          source,
	}
}

func resolveFields(route, tier any, routeLabel, tierLabel string) (map[string]string, []string) {
	values := make(map[string]string, 4)
	var chain []string
	for _, f := range escalationRouteFields {
		val, lbl := routeField(route, tier, f, routeLabel, tierLabel)
		values[f] = asText(val)
		if lbl != nil && values[f] != "" {
			chain = append(chain, *lbl)
		}
	}
	ct, ctLbl := contextTierWithLabel(route, tier, routeLabel, tierLabel)
	values["context_tier"] = ct
	chain = append(chain, ctLbl)
	return values, chain
}

func resolveRoleRoute(modelRouting map[string]any, role string) ResolvedRoute {
	tierKey := RoleDefaultTier[role]
	values, chain := resolveFields(asMapping(modelRouting[role]), modelRouting[tierKey], role, tierKey)
	return finishRoute(role, "route", values, &tierKey, chain, nil, nil, "")
}

func resolveOrchestratorRoute(modelRouting map[string]any) ResolvedRoute {
	orch := modelRouting["orchestrator"]
	var route map[string]any
	if s, ok := orch.(string); ok && strings.TrimSpace(s) != "" {
		route = map[string]any{"model_family": s}
	} else {
		route = asMapping(orch)
	}
	tier2 := modelRouting["tier2"]
	values, chain := resolveFields(route, tier2, "orchestrator", "tier2")
	var familyLabel string
	if nonblank(route["model_family"]) {
		values["model_family"] = asText(route["model_family"])
		familyLabel = "orchestrator.model_family"
	} else {
		values["model_family"] = OrchestratorDefaultFamily
		familyLabel = "default.model_family"
	}
	filtered := []string{familyLabel}
	for _, item := range chain {
		if !strings.HasSuffix(item, ".model_family") && !strings.HasSuffix(item, ".model") {
			filtered = append(filtered, item)
		}
	}
	tc := "tier2"
	return finishRoute("orchestrator", "route", values, &tc, filtered, nil, nil, "")
}

func escalationFamilyLabel(modelRouting map[string]any, lbl *string) *string {
	if lbl == nil || *lbl != "tier3.model_family" {
		return lbl
	}
	raw := TierDict(modelRouting, EscalationFallbackTier)
	if nonblank(raw["model_family"]) {
		return lbl
	}
	var res string
	if nonblank(raw["model"]) {
		res = "tier3.model"
	} else {
		res = "tier3.default.model_family"
	}
	return &res
}

func resolveEscalation(modelRouting map[string]any, role string, installedRoles map[string]bool) ResolvedRoute {
	if msg := ValidateEscalationChain(modelRouting, role); msg != "" {
		return errorRoute(role, "escalation", msg)
	}
	if IsEscalationAmbiguous(modelRouting) {
		return errorRoute(
			role,
			"escalation",
			"AMBIGUOUS_ESCALATION_CONFIG: both the legacy flat model_routing.escalation and at least one nested <role>.escalation are declared -- fail closed, never auto-pick a winner (F02FD596/H2). Remove the legacy flat model_routing.escalation once migrated to nested per-role escalation, or remove the nested override(s) to keep the legacy shared route.",
		)
	}
	flat, nested := escalationBlocks(modelRouting)
	block := nested[role]
	if EscalationBlockHasChain(block) {
		levels, _ := chainLevels(block)
		return resolveEscalationChain(modelRouting, role, installedRoles, levels)
	}
	var source, routeLabel string
	var route map[string]any
	if EscalationRouteHasAnyField(block) {
		source = "nested"
		routeLabel = role + ".escalation"
		route = block
	} else {
		if EscalationRouteHasAnyField(flat) {
			source = "legacy_flat"
		} else {
			source = "tier3_fallback"
		}
		routeLabel = "escalation"
		route = flat
	}
	fallback := TierFallbackDict(modelRouting, EscalationFallbackTier)
	values := make(map[string]string, 4)
	var chain []string
	for _, f := range escalationRouteFields {
		val, lbl := routeField(route, fallback, f, routeLabel, EscalationFallbackTier)
		values[f] = asText(val)
		if f == "model_family" {
			lbl = escalationFamilyLabel(modelRouting, lbl)
		}
		if lbl != nil && values[f] != "" {
			chain = append(chain, *lbl)
		}
	}
	ct, ctLbl := escalationContextTierWithLabel(modelRouting, role)
	values["context_tier"] = ct
	chain = append(chain, ctLbl)

	// A chain-free escalation route whose resolved family is unavailable has no next level to
	// advance to: it is chain-exhausted immediately (never an infinite retry on the same route).
	if fam := values["model_family"]; nonblank(fam) &&
		(unavailableSet(modelRouting, "unavailable_families")[fam] || unavailableSet(modelRouting, "unavailable_routes")[fam]) {
		tc := EscalationFallbackTier
		return finishRoute(role, "escalation", values, &tc, chain, []string{"ESCALATION_DEGRADED: chain-exhausted"}, nil, source)
	}

	var degraded []string
	_, roleInMR := modelRouting[role]
	if roleInMR || installedRoles[role] {
		roleRoute := resolveRoleRoute(modelRouting, role)
		if sameRoute(
			chainTuple{roleRoute.ModelFamily, roleRoute.ModelProvider, roleRoute.ReasoningEffort},
			chainTuple{values["model_family"], values["model_provider"], values["reasoning_effort"]},
		) {
			degraded = []string{"ESCALATION_DEGRADED: same-route"}
		}
	}
	tc := EscalationFallbackTier
	return finishRoute(role, "escalation", values, &tc, chain, degraded, nil, source)
}

// SiteSpec describes one registered agent:<id> site.
type SiteSpec struct {
	Site        string
	DefaultTier *string
	Managed     bool
}

func pipelineName(site string) string {
	if sitesList[site] {
		return site
	}
	if strings.HasPrefix(site, AgentSitePrefix) {
		return pipelineAgents[strings.TrimPrefix(site, AgentSitePrefix)]
	}
	return ""
}

func pipelineBindingError(modelRouting map[string]any, site string) string {
	name := pipelineName(site)
	if name == "" {
		return ""
	}
	bindings := asMapping(modelRouting["bindings"])
	_, hasName := bindings[name]
	_, hasPrefixed := bindings[AgentSitePrefix+"_"+name]
	if hasName || hasPrefixed {
		return fmt.Sprintf("ROUTING_BINDING_ON_PIPELINE_SITE: %s", site)
	}
	return ""
}

func resolveRouteRef(modelRouting map[string]any, name string) (map[string]any, string, string, string) {
	routes := asMapping(modelRouting["routes"])
	_, inRoutes := routes[name]
	if reservedRouteNames[name] && inRoutes {
		return nil, "", "", fmt.Sprintf("ROUTING_CATALOG_INVALID: %s: reserved route name", name)
	}
	if tierKeysSet[name] {
		return map[string]any{}, name, "", ""
	}
	if !inRoutes {
		return nil, "", "", fmt.Sprintf("ROUTING_REF_UNRESOLVED: %s", name)
	}
	entry, ok := routes[name].(map[string]any)
	if !ok || entry == nil {
		return nil, "", "", fmt.Sprintf("ROUTING_CATALOG_INVALID: %s: not a mapping", name)
	}
	tierRaw := entry["tier"]
	if !nonblank(tierRaw) {
		return nil, "", "", fmt.Sprintf("ROUTING_CATALOG_INVALID: %s: missing tier", name)
	}
	tier := asText(tierRaw)
	if !tierKeysSet[tier] {
		return nil, "", "", fmt.Sprintf("ROUTING_CATALOG_INVALID: %s: invalid tier", name)
	}
	return entry, tier, "routes." + name, ""
}

func resolveBoundAgent(modelRouting map[string]any, site string, binding any) ResolvedRoute {
	bm, ok := binding.(map[string]any)
	var name string
	if ok {
		name, _ = bm["route"].(string)
	}
	if !nonblank(name) {
		return errorRoute(site, "route", fmt.Sprintf("ROUTING_REF_UNRESOLVED: %s", site))
	}
	delta, tierKey, deltaLabel, errStr := resolveRouteRef(modelRouting, name)
	if errStr != "" {
		return errorRoute(site, "route", errStr)
	}
	tier := modelRouting[tierKey]
	type layerSpec struct {
		data  map[string]any
		label string
	}
	layers := []layerSpec{
		{data: bm, label: "bindings." + site},
		{data: delta, label: deltaLabel},
	}
	values := make(map[string]string, 4)
	var chain []string
	for _, f := range RouteFields {
		var val any
		var lbl *string
		found := false
		for _, l := range layers {
			if l.label != "" && l.data != nil && nonblank(l.data[f]) {
				val = l.data[f]
				s := fmt.Sprintf("%s.%s", l.label, f)
				lbl = &s
				found = true
				break
			}
		}
		if !found {
			val, lbl = routeField(map[string]any{}, tier, f, "", tierKey)
		}
		if f == "context_tier" && !nonblank(val) {
			val = "default"
			s := "default.context_tier"
			lbl = &s
		}
		values[f] = asText(val)
		if lbl != nil && values[f] != "" {
			chain = append(chain, *lbl)
		}
	}
	return finishRoute(site, "route", values, &tierKey, chain, nil, nil, "")
}

func resolveUnboundAgent(modelRouting map[string]any, site string, spec SiteSpec) ResolvedRoute {
	if spec.DefaultTier == nil || !tierKeysSet[*spec.DefaultTier] {
		return errorRoute(site, "route", "ROUTING_UNRESOLVED: model_family")
	}
	tierKey := *spec.DefaultTier
	values, chain := resolveFields(map[string]any{}, modelRouting[tierKey], "", tierKey)
	return finishRoute(site, "route", values, &tierKey, chain, nil, nil, "")
}

func resolveAgentRoute(modelRouting map[string]any, site string, sites map[string]SiteSpec) ResolvedRoute {
	agentID := strings.TrimPrefix(site, AgentSitePrefix)
	if sites == nil || !agentIDPattern.MatchString(agentID) {
		return errorRoute(site, "route", fmt.Sprintf("ROUTING_UNKNOWN_SITE: %s", site))
	}
	spec, exists := sites[agentID]
	if !exists {
		return errorRoute(site, "route", fmt.Sprintf("ROUTING_UNKNOWN_SITE: %s", site))
	}
	bindings := asMapping(modelRouting["bindings"])
	if b, bound := bindings[site]; bound {
		return resolveBoundAgent(modelRouting, site, b)
	}
	return resolveUnboundAgent(modelRouting, site, spec)
}

// ResolveSite resolves one invocation site's route (or its escalation route) from parsed config.
func ResolveSite(config map[string]any, site, kind string, installedRoles map[string]bool, sites map[string]SiteSpec) ResolvedRoute {
	if kind == "" {
		kind = "route"
	}
	isAgentSite := strings.HasPrefix(site, AgentSitePrefix)
	if !sitesList[site] && !isAgentSite {
		return errorRoute(site, kind, fmt.Sprintf("UNKNOWN_SITE: %s", site))
	}
	if !kindsList[kind] {
		return errorRoute(site, kind, fmt.Sprintf("UNKNOWN_KIND: %s", kind))
	}
	modelRouting := asMapping(asMapping(config)["model_routing"])
	if pErr := pipelineBindingError(modelRouting, site); pErr != "" {
		return errorRoute(site, kind, pErr)
	}
	if isAgentSite {
		if kind != "route" {
			return errorRoute(site, kind, fmt.Sprintf("UNSUPPORTED: escalation is not defined for site %s", site))
		}
		return resolveAgentRoute(modelRouting, site, sites)
	}
	if kind == "route" {
		if site == "orchestrator" {
			return resolveOrchestratorRoute(modelRouting)
		}
		return resolveRoleRoute(modelRouting, site)
	}
	if site != "stage" && site != "ship" {
		return errorRoute(site, kind, fmt.Sprintf("UNSUPPORTED: escalation is not defined for site %s", site))
	}
	return resolveEscalation(modelRouting, site, installedRoles)
}
