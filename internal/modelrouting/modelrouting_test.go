package modelrouting

import (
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
