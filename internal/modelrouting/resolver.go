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
	sitesList             = map[string]bool{"stage": true, "ship": true, "orchestrator": true}
	kindsList             = map[string]bool{"route": true, "escalation": true}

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

// NestedEscalationDeclared returns true if any nested <role>.escalation declares a family, provider, or effort.
func NestedEscalationDeclared(modelRouting map[string]any) bool {
	_, nested := escalationBlocks(modelRouting)
	for _, block := range nested {
		if EscalationRouteHasAnyField(block) {
			return true
		}
	}
	return false
}

// IsEscalationAmbiguous returns true when both legacy flat and any nested <role>.escalation declare a field.
func IsEscalationAmbiguous(modelRouting map[string]any) bool {
	flat, _ := escalationBlocks(modelRouting)
	return EscalationRouteHasAnyField(flat) && NestedEscalationDeclared(modelRouting)
}

// EffectiveEscalationRoute resolves the effective (family, provider, effort) escalation route for one role.
func EffectiveEscalationRoute(modelRouting map[string]any, role string) (string, string, string) {
	flat, nested := escalationBlocks(modelRouting)
	block := nested[role]
	if len(block) == 0 {
		block = asMapping(asMapping(modelRouting[role])["escalation"])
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
	val, _ := escalationContextTierWithLabel(modelRouting, role)
	return val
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
	if IsEscalationAmbiguous(modelRouting) {
		return errorRoute(
			role,
			"escalation",
			"AMBIGUOUS_ESCALATION_CONFIG: both the legacy flat model_routing.escalation and at least one nested <role>.escalation are declared -- fail closed, never auto-pick a winner (F02FD596/H2). Remove the legacy flat model_routing.escalation once migrated to nested per-role escalation, or remove the nested override(s) to keep the legacy shared route.",
		)
	}
	flat, nested := escalationBlocks(modelRouting)
	block := nested[role]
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

	var degraded []string
	_, roleInMR := modelRouting[role]
	if roleInMR || installedRoles[role] {
		roleRoute := resolveRoleRoute(modelRouting, role)
		providerConflicts := roleRoute.ModelProvider != "" && values["model_provider"] != "" && roleRoute.ModelProvider != values["model_provider"]
		effortConflicts := roleRoute.ReasoningEffort != "" && values["reasoning_effort"] != "" && roleRoute.ReasoningEffort != values["reasoning_effort"]
		if nonblank(roleRoute.ModelFamily) && roleRoute.ModelFamily == values["model_family"] && !providerConflicts && !effortConflicts {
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
