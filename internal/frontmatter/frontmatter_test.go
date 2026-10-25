package frontmatter

import (
	"testing"
)

func TestParseAndCheckAgentProfiles(t *testing.T) {
	tierRoutedRaw := []byte(`---
id: gsd/pipeline/stage
name: _Stage
description: Stage pipeline agent
max_subagent_tier: 3
subagent_depth: 1
model_family: "{{STAGE_FAMILY}}"
model_provider: "{{STAGE_PROVIDER}}"
reasoning_effort: "{{STAGE_REASONING_EFFORT}}"
context_tier: "{{STAGE_CONTEXT_TIER}}"
---
Body text.
`)
	// Template mode allows placeholders
	parsedTmpl := ParseFrontmatter(tierRoutedRaw, ModeTemplate)
	if parsedTmpl.Error != nil {
		t.Fatalf("unexpected template parse error: %+v", parsedTmpl.Error)
	}
	findings, err := CheckAgent(parsedTmpl, ProfileTierRouted, ModeTemplate)
	if err != nil || len(findings) != 0 {
		t.Fatalf("expected 0 findings in template mode, got %v, %v", findings, err)
	}

	// Installed mode flags unresolved placeholders
	parsedInst := ParseFrontmatter(tierRoutedRaw, ModeInstalled)
	findings, err = CheckAgent(parsedInst, ProfileTierRouted, ModeInstalled)
	if err != nil || len(findings) != 4 {
		t.Fatalf("expected 4 unresolved placeholder findings in installed mode, got %v", findings)
	}
}

func TestCheckSkillAndDuplicateKeys(t *testing.T) {
	skillRaw := []byte(`---
name: my-skill
description: Does something useful
---
# Skill
`)
	parsed := ParseFrontmatter(skillRaw, ModeInstalled)
	findings, err := CheckSkill(parsed, "my-skill", ModeInstalled)
	if err != nil || len(findings) != 0 {
		t.Fatalf("expected 0 findings on matching skill, got %v, %v", findings, err)
	}

	findingsMismatch, _ := CheckSkill(parsed, "other-dir", ModeInstalled)
	if len(findingsMismatch) != 1 || findingsMismatch[0].Code != FMTypeInvalid {
		t.Fatalf("expected FMTypeInvalid on directory name mismatch, got %v", findingsMismatch)
	}

	dupRaw := []byte("---\nname: a\nname: b\ndescription: d\n---\n")
	parsedDup := ParseFrontmatter(dupRaw, ModeInstalled)
	if parsedDup.Error == nil || parsedDup.Error.Code != FMParseError {
		t.Fatalf("expected FMParseError on duplicate YAML key, got %+v", parsedDup.Error)
	}
}
