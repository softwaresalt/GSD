package verifyworkspace

import (
	"path/filepath"
)

// SkillRefStatus is the resolution of one agent-to-skill reference.
type SkillRefStatus string

const (
	// SkillRefInstalled means .github/skills/<name>/SKILL.md exists.
	SkillRefInstalled SkillRefStatus = "INSTALLED"
	// SkillRefKnownTemplate means the skill is absent from .github/skills/ but a
	// templates/skills/<name>/SKILL.md.tmpl source exists.
	SkillRefKnownTemplate SkillRefStatus = "KNOWN_TEMPLATE"
	// SkillRefDangling means the skill exists in neither location.
	SkillRefDangling SkillRefStatus = "DANGLING"
)

// SkillRef is one structured agent-to-skill invocation reference.
type SkillRef struct {
	File         string         `json:"file"`
	Line         int            `json:"line"`
	Skill        string         `json:"skill"`
	Status       SkillRefStatus `json:"status"`
	TemplatePath string         `json:"template_path,omitempty"`
}

// SkillRefReport is the result of CheckAgentSkillReferences.
type SkillRefReport struct {
	Refs     []SkillRef `json:"refs"`
	Failures []string   `json:"failures"`
}

// CheckAgentSkillReferences resolves every structured skill invocation
// reference in installed agents. Only DANGLING references and an
// unenumerable agent or skill set fail.
func CheckAgentSkillReferences(workspacePath, gsdHome string) SkillRefReport {
	panic("not implemented: skillrefs:" + filepath.Base(workspacePath))
}
