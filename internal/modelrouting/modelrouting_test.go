package modelrouting

import (
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestResolveSiteRoleAndEscalation(t *testing.T) {
	cfg := map[string]any{
		"model_routing": map[string]any{
			"tier1": map[string]any{"model_family": "gpt-5.4-mini", "model_provider": "openai", "reasoning_effort": "low"},
			"tier2": map[string]any{"model_family": "claude-sonnet-5", "model_provider": "anthropic", "reasoning_effort": "medium"},
			"tier3": map[string]any{"model_family": "claude-opus-5", "model_provider": "anthropic", "reasoning_effort": "high", "context_tier": "long_context"},
			"stage": map[string]any{"model_family": "claude-opus-5"},
			"ship":  map[string]any{"model_family": "claude-sonnet-5"},
		},
	}

	stageRoute := ResolveSite(cfg, "stage", "route", nil, nil)
	if len(stageRoute.Errors) != 0 || stageRoute.ModelFamily != "claude-opus-5" || stageRoute.ContextTier != "long_context" {
		t.Fatalf("unexpected stage route: %+v", stageRoute)
	}

	// Stage escalation falls back to tier3 -> matches stage route -> ESCALATION_DEGRADED: same-route
	stageEsc := ResolveSite(cfg, "stage", "escalation", map[string]bool{"stage": true, "ship": true}, nil)
	if len(stageEsc.Degraded) != 1 || stageEsc.Degraded[0] != "ESCALATION_DEGRADED: same-route" {
		t.Fatalf("expected ESCALATION_DEGRADED: same-route, got %+v", stageEsc)
	}

	// Ship escalation falls back to tier3 -> differs from ship route (tier2) -> not degraded
	shipEsc := ResolveSite(cfg, "ship", "escalation", map[string]bool{"stage": true, "ship": true}, nil)
	if len(shipEsc.Degraded) != 0 || shipEsc.ModelFamily != "claude-opus-5" {
		t.Fatalf("expected clean ship escalation to tier3, got %+v", shipEsc)
	}
}

func TestResolveCatalogAndBindings(t *testing.T) {
	cfg := map[string]any{
		"model_routing": map[string]any{
			"tier1": map[string]any{"model_family": "gpt-5.4-mini", "model_provider": "openai", "reasoning_effort": "low"},
			"routes": map[string]any{
				"fast-review": map[string]any{
					"tier":             "tier1",
					"reasoning_effort": "medium",
				},
			},
			"bindings": map[string]any{
				"agent:python-reviewer": map[string]any{
					"route": "fast-review",
				},
			},
		},
	}
	tier2 := "tier2"
	sites := map[string]SiteSpec{
		"python-reviewer": {Site: "python-reviewer", DefaultTier: &tier2, Managed: true},
	}
	res := ResolveSite(cfg, "agent:python-reviewer", "route", nil, sites)
	if len(res.Errors) != 0 || res.ModelFamily != "gpt-5.4-mini" || res.ReasoningEffort != "medium" {
		t.Fatalf("unexpected bound agent route: %+v", res)
	}
}

func TestCheckModelRoutingYAMLGuard(t *testing.T) {
	yamlWithAnchor := "schema_version: \"1.2.0\"\nmodel_routing:\n  tier1: &t1\n    model_family: gpt-5.4-mini\n  tier2: *t1\n"
	v12 := "1.2.0"
	res := CheckModelRoutingYAML(yamlWithAnchor, &v12)
	if len(res.Errors) != 2 {
		t.Fatalf("expected 2 anchor/alias errors at 1.2.0, got %+v", res)
	}

	v11 := "1.1.0"
	resLegacy := CheckModelRoutingYAML(yamlWithAnchor, &v11)
	if len(resLegacy.Errors) != 0 || len(resLegacy.Warnings) != 2 {
		t.Fatalf("expected 0 errors and 2 warnings at 1.1.0, got %+v", resLegacy)
	}
}

func TestDeriveTemplateDefaultTierOnWorkspace(t *testing.T) {
	home := version.Home()
	tier, reason := TemplateDefaultTierFromPath(home + "/templates/agents/review/correctness-reviewer.agent.md.tmpl")
	if reason != nil || tier == nil || *tier != "tier1" {
		t.Fatalf("expected tier1 for correctness-reviewer template, got tier=%v, reason=%v", tier, reason)
	}
}

const (
	escChainMarkerA = "232.003-T:TestResolveEscalationChainDispatchabilityAndSameRouteFallback"
	escChainMarkerB = "232.003-T:TestValidateEscalationChainAmbiguityAndInvalidShapes"
)

// escBaseRouting builds a model_routing mapping with stage/ship role routes and a small route
// catalog. Stage's own route is (claude-opus-5, anthropic, high); Ship's is (claude-sonnet-5,
// anthropic, medium).
func escBaseRouting() map[string]any {
	return map[string]any{
		"tier1": map[string]any{"model_family": "gpt-5.4-mini", "model_provider": "openai", "reasoning_effort": "low"},
		"tier2": map[string]any{"model_family": "claude-sonnet-5", "model_provider": "anthropic", "reasoning_effort": "medium"},
		"tier3": map[string]any{"model_family": "claude-opus-5", "model_provider": "anthropic", "reasoning_effort": "high", "context_tier": "long_context"},
		"stage": map[string]any{"model_family": "claude-opus-5"},
		"ship":  map[string]any{"model_family": "claude-sonnet-5"},
		"routes": map[string]any{
			"architect": map[string]any{"tier": "tier3", "model_family": "gpt-6.1-sol", "model_provider": "openai", "reasoning_effort": "high"},
			"mid":       map[string]any{"tier": "tier2"},
		},
	}
}

func escSetBlock(mr map[string]any, role string, esc map[string]any) {
	block := map[string]any{}
	for k, v := range asMapping(mr[role]) {
		block[k] = v
	}
	block["escalation"] = esc
	mr[role] = block
}

func escResolve(mr map[string]any, role string) ResolvedRoute {
	return ResolveSite(map[string]any{"model_routing": mr}, role, "escalation", map[string]bool{"stage": true, "ship": true}, nil)
}

func escDirect(family, provider, effort string) map[string]any {
	return map[string]any{"model_family": family, "model_provider": provider, "reasoning_effort": effort}
}

func escHasPrefix(chain []string, prefix string) bool {
	if len(chain) == 0 {
		return false
	}
	for _, c := range chain {
		if !strings.HasPrefix(c, prefix) {
			return false
		}
	}
	return true
}

func TestResolveEscalationChainDispatchabilityAndSameRouteFallback(t *testing.T) {
	// Malformed unavailable_* fail closed through the validator and ResolveSite.
	bad := escBaseRouting()
	escSetBlock(bad, "stage", map[string]any{"chain": []any{map[string]any{"route": "architect"}}})
	bad["unavailable_routes"] = "architect"
	if msg := ValidateEscalationChain(bad, "stage"); !strings.HasPrefix(msg, "ROUTING_ESCALATION_CHAIN_INVALID") {
		t.Fatalf("%s: non-list unavailable_routes must be ROUTING_ESCALATION_CHAIN_INVALID, got %q", escChainMarkerA, msg)
	}
	if !ModelRoutingKnownKeys["unavailable_routes"] || !ModelRoutingKnownKeys["unavailable_families"] {
		t.Fatalf("%s: ModelRoutingKnownKeys must recognize unavailable_routes and unavailable_families", escChainMarkerA)
	}

	// (a) 2-level stage chain: level 0 is Stage's own route (same-route no-op); level 1 is selected.
	mr := escBaseRouting()
	escSetBlock(mr, "stage", map[string]any{"chain": []any{
		escDirect("claude-opus-5", "anthropic", "high"),
		map[string]any{"route": "architect"},
	}})
	if msg := ValidateEscalationChain(mr, "stage"); msg != "" {
		t.Fatalf("%s: valid chain must validate, got %q", escChainMarkerA, msg)
	}
	rr := escResolve(mr, "stage")
	if len(rr.Errors) != 0 || len(rr.Degraded) != 0 || rr.ModelFamily != "gpt-6.1-sol" || rr.ModelProvider != "openai" || rr.ReasoningEffort != "high" || rr.ContextTier != "long_context" {
		t.Fatalf("%s: expected clean selection of chain[1], got %+v", escChainMarkerA, rr)
	}
	if !escHasPrefix(rr.ResolutionChain, "stage.escalation.chain[1].") {
		t.Fatalf("%s: resolution chain must be prefixed stage.escalation.chain[1].*, got %v", escChainMarkerA, rr.ResolutionChain)
	}
	// (f) chain-aware effective route accessors.
	if fam, prov, eff := EffectiveEscalationRoute(mr, "stage"); fam != "gpt-6.1-sol" || prov != "openai" || eff != "high" {
		t.Fatalf("%s: EffectiveEscalationRoute must be chain-aware, got %q/%q/%q", escChainMarkerA, fam, prov, eff)
	}
	if ct := EffectiveEscalationContextTier(mr, "stage"); ct != "long_context" {
		t.Fatalf("%s: EffectiveEscalationContextTier must be chain-aware, got %q", escChainMarkerA, ct)
	}

	// (b) 3-level ship chain with dispatchability from config ([]any) and runtime CLI merge ([]string).
	shipChain := func() map[string]any {
		m := escBaseRouting()
		escSetBlock(m, "ship", map[string]any{"chain": []any{
			map[string]any{"route": "architect"},
			map[string]any{"route": "mid"}, // resolves to Ship's own route: same-route no-op
			escDirect("gemini-4", "google", "high"),
		}})
		return m
	}
	clean := escResolve(shipChain(), "ship")
	if len(clean.Errors) != 0 || len(clean.Degraded) != 0 || clean.ModelFamily != "gpt-6.1-sol" || !escHasPrefix(clean.ResolutionChain, "ship.escalation.chain[0].") {
		t.Fatalf("%s: with nothing unavailable level 0 must be selected, got %+v", escChainMarkerA, clean)
	}
	for _, tc := range []struct {
		name string
		key  string
		val  any
	}{
		{"routes-any", "unavailable_routes", []any{"architect"}},
		{"routes-string", "unavailable_routes", []string{"architect"}},
		{"families-any", "unavailable_families", []any{"gpt-6.1-sol"}},
		{"families-string", "unavailable_families", []string{"gpt-6.1-sol"}},
	} {
		m := shipChain()
		m[tc.key] = tc.val
		got := escResolve(m, "ship")
		if len(got.Errors) != 0 || len(got.Degraded) != 0 || got.ModelFamily != "gemini-4" || !escHasPrefix(got.ResolutionChain, "ship.escalation.chain[2].") {
			t.Fatalf("%s: %s must skip levels 0 (unavailable) and 1 (same-route) and select level 2, got %+v", escChainMarkerA, tc.name, got)
		}
	}

	// (c) exhausted chains.
	same := escBaseRouting()
	escSetBlock(same, "stage", map[string]any{"chain": []any{
		escDirect("claude-opus-5", "anthropic", "high"),
		map[string]any{"route": "tier3"},
	}})
	if got := escResolve(same, "stage"); len(got.Degraded) != 1 || got.Degraded[0] != "ESCALATION_DEGRADED: same-route" {
		t.Fatalf("%s: all-same-route chain must be ESCALATION_DEGRADED: same-route, got %+v", escChainMarkerA, got)
	}
	gone := shipChain()
	escSetBlock(gone, "ship", map[string]any{"chain": []any{
		map[string]any{"route": "architect"},
		escDirect("gemini-4", "google", "high"),
	}})
	gone["unavailable_routes"] = []string{"architect"}
	gone["unavailable_families"] = []string{"gemini-4"}
	if got := escResolve(gone, "ship"); len(got.Degraded) != 1 || got.Degraded[0] != "ESCALATION_DEGRADED: route-unavailable" {
		t.Fatalf("%s: all-unavailable chain must be ESCALATION_DEGRADED: route-unavailable, got %+v", escChainMarkerA, got)
	}

	// (d) chain-free routes whose family is unavailable are chain-exhausted immediately.
	nested := escBaseRouting()
	escSetBlock(nested, "stage", escDirect("gpt-6.1-sol", "openai", "high"))
	nested["unavailable_families"] = []any{"gpt-6.1-sol"}
	flat := escBaseRouting()
	flat["escalation"] = escDirect("gpt-6.1-sol", "openai", "high")
	flat["unavailable_routes"] = []string{"gpt-6.1-sol"}
	tier3 := escBaseRouting()
	tier3["unavailable_families"] = []string{"claude-opus-5"}
	for name, c := range map[string]struct {
		mr   map[string]any
		role string
	}{"nested": {nested, "stage"}, "legacy-flat": {flat, "stage"}, "tier3-fallback": {tier3, "ship"}} {
		got := escResolve(c.mr, c.role)
		if len(got.Degraded) != 1 || got.Degraded[0] != "ESCALATION_DEGRADED: chain-exhausted" {
			t.Fatalf("%s: chain-free %s route with unavailable family must be ESCALATION_DEGRADED: chain-exhausted, got %+v", escChainMarkerA, name, got)
		}
	}
	delete(tier3, "unavailable_families")
	if got := escResolve(tier3, "ship"); len(got.Degraded) != 0 || len(got.Errors) != 0 {
		t.Fatalf("%s: available chain-free tier3 escalation must stay clean, got %+v", escChainMarkerA, got)
	}
}

func TestValidateEscalationChainAmbiguityAndInvalidShapes(t *testing.T) {
	archChain := []any{map[string]any{"route": "architect"}}

	// (a) chain alongside direct fields on the same <role>.escalation block.
	for _, direct := range []map[string]any{
		{"model_family": "gpt-6.1-sol"},
		{"model_provider": "openai"},
		{"reasoning_effort": "high"},
		{"context_tier": "long_context"},
	} {
		mr := escBaseRouting()
		block := map[string]any{"chain": archChain}
		for k, v := range direct {
			block[k] = v
		}
		escSetBlock(mr, "stage", block)
		if msg := ValidateEscalationChain(mr, "stage"); !strings.HasPrefix(msg, "AMBIGUOUS_ESCALATION_CONFIG") {
			t.Fatalf("%s: chain + %v must be AMBIGUOUS_ESCALATION_CONFIG, got %q", escChainMarkerB, direct, msg)
		}
		if !IsEscalationAmbiguous(mr) {
			t.Fatalf("%s: IsEscalationAmbiguous must be true for chain + %v", escChainMarkerB, direct)
		}
		if got := escResolve(mr, "stage"); len(got.Errors) != 1 || !strings.HasPrefix(got.Errors[0], "AMBIGUOUS_ESCALATION_CONFIG") {
			t.Fatalf("%s: ResolveSite must fail closed for chain + %v, got %+v", escChainMarkerB, direct, got)
		}
	}

	// (b) chain alongside a non-empty legacy flat model_routing.escalation.
	flatAmb := escBaseRouting()
	flatAmb["escalation"] = escDirect("gpt-6.1-sol", "openai", "high")
	escSetBlock(flatAmb, "stage", map[string]any{"chain": archChain})
	if msg := ValidateEscalationChain(flatAmb, "stage"); !strings.HasPrefix(msg, "AMBIGUOUS_ESCALATION_CONFIG") {
		t.Fatalf("%s: chain + legacy flat escalation must be AMBIGUOUS_ESCALATION_CONFIG, got %q", escChainMarkerB, msg)
	}
	if !IsEscalationAmbiguous(flatAmb) {
		t.Fatalf("%s: IsEscalationAmbiguous must be true for chain + legacy flat escalation", escChainMarkerB)
	}
	if got := escResolve(flatAmb, "stage"); len(got.Errors) != 1 || !strings.HasPrefix(got.Errors[0], "AMBIGUOUS_ESCALATION_CONFIG") {
		t.Fatalf("%s: ResolveSite must fail closed for chain + legacy flat escalation, got %+v", escChainMarkerB, got)
	}

	// (c) invalid shapes are ROUTING_ESCALATION_CHAIN_INVALID.
	invalid := map[string]func(mr map[string]any){
		"max_cycles with chain": func(mr map[string]any) { escSetBlock(mr, "stage", map[string]any{"chain": archChain, "max_cycles": 2}) },
		"max_cycles without chain": func(mr map[string]any) {
			escSetBlock(mr, "stage", map[string]any{"model_family": "gpt-6.1-sol", "max_cycles": 2})
		},
		"empty chain": func(mr map[string]any) { escSetBlock(mr, "stage", map[string]any{"chain": []any{}}) },
		"four levels": func(mr map[string]any) {
			l := map[string]any{"route": "architect"}
			escSetBlock(mr, "stage", map[string]any{"chain": []any{l, l, l, l}})
		},
		"non-list chain": func(mr map[string]any) { escSetBlock(mr, "stage", map[string]any{"chain": "architect"}) },
		"empty level":    func(mr map[string]any) { escSetBlock(mr, "stage", map[string]any{"chain": []any{map[string]any{}}}) },
		"level without route/field": func(mr map[string]any) {
			escSetBlock(mr, "stage", map[string]any{"chain": []any{map[string]any{"foo": "bar"}}})
		},
		"non-map level": func(mr map[string]any) { escSetBlock(mr, "stage", map[string]any{"chain": []any{"architect"}}) },
		"unresolved route": func(mr map[string]any) {
			escSetBlock(mr, "stage", map[string]any{"chain": []any{map[string]any{"route": "nope"}}})
		},
		"non-list unavailable_routes":   func(mr map[string]any) { mr["unavailable_routes"] = "architect" },
		"blank unavailable_families":    func(mr map[string]any) { mr["unavailable_families"] = []any{"ok", "  "} },
		"non-string unavailable_routes": func(mr map[string]any) { mr["unavailable_routes"] = []any{1} },
		"blank []string unavailable":    func(mr map[string]any) { mr["unavailable_families"] = []string{""} },
	}
	for name, mutate := range invalid {
		mr := escBaseRouting()
		mutate(mr)
		msg := ValidateEscalationChain(mr, "stage")
		if !strings.HasPrefix(msg, "ROUTING_ESCALATION_CHAIN_INVALID") {
			t.Fatalf("%s: %s must be ROUTING_ESCALATION_CHAIN_INVALID, got %q", escChainMarkerB, name, msg)
		}
		if got := escResolve(mr, "stage"); len(got.Errors) == 0 || !strings.HasPrefix(got.Errors[0], "ROUTING_ESCALATION_CHAIN_INVALID") {
			t.Fatalf("%s: %s must fail closed in ResolveSite, got %+v", escChainMarkerB, name, got)
		}
	}

	// A valid 3-level chain with both unavailable lists validates for one role and for all roles.
	ok := escBaseRouting()
	escSetBlock(ok, "ship", map[string]any{"chain": []any{
		map[string]any{"route": "architect"}, map[string]any{"route": "mid"}, escDirect("gemini-4", "google", "high"),
	}})
	ok["unavailable_routes"] = []any{"architect"}
	ok["unavailable_families"] = []string{"gemini-4"}
	for _, role := range []string{"ship", ""} {
		if msg := ValidateEscalationChain(ok, role); msg != "" {
			t.Fatalf("%s: valid chain config must validate for role %q, got %q", escChainMarkerB, role, msg)
		}
	}
	if IsEscalationAmbiguous(ok) {
		t.Fatalf("%s: valid chain config must not be ambiguous", escChainMarkerB)
	}
}
