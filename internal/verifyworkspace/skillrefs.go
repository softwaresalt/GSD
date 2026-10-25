package verifyworkspace

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	// skillInvokeRe matches the documented "invoke the <name> skill" form.
	skillInvokeRe = regexp.MustCompile("(?i)\\binvoke\\s+the\\s+(?:\\*\\*|`)?([a-z][a-z0-9-]*)(?:\\*\\*|`)?\\s+skill\\b")
	// skillPathRe matches explicit skills/<name>/SKILL.md path references.
	skillPathRe = regexp.MustCompile(`\bskills/([a-z][a-z0-9-]*)/SKILL\.md`)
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

// installedSkillSet returns the names of <name>/SKILL.md skills under dir.
func installedSkillSet(dir string) (map[string]bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil && !st.IsDir() {
			set[e.Name()] = true
		}
	}
	return set, nil
}

func findTemplateSkill(name string, roots []string) string {
	for _, r := range roots {
		p := filepath.Join(r, "templates", "skills", name, "SKILL.md.tmpl")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return filepath.ToSlash(filepath.Join("templates", "skills", name, "SKILL.md.tmpl"))
		}
	}
	return ""
}

// CheckAgentSkillReferences resolves every structured skill invocation
// reference ("invoke the <name> skill" or an explicit skills/<name>/SKILL.md
// path) in installed agents (.github/agents/**/*.agent.md). Each reference is
// INSTALLED, KNOWN_TEMPLATE, or DANGLING; only DANGLING fails, and the check
// fails closed (H4) when the agent or skill set cannot be enumerated.
func CheckAgentSkillReferences(workspacePath, gsdHome string) SkillRefReport {
	rep := SkillRefReport{Refs: []SkillRef{}, Failures: []string{}}
	agentsDir := filepath.Join(workspacePath, ".github", "agents")
	skillsDir := filepath.Join(workspacePath, ".github", "skills")

	installed, err := installedSkillSet(skillsDir)
	if err != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot enumerate installed skills at .github/skills: %v", err))
		return rep
	}
	if len(installed) == 0 {
		rep.Failures = append(rep.Failures, "no installed skills found under .github/skills (fail closed: vacuous pass refused)")
		return rep
	}

	var agentFiles []string
	walkErr := filepath.WalkDir(agentsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".agent.md") {
			agentFiles = append(agentFiles, path)
		}
		return nil
	})
	if walkErr != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot enumerate installed agents at .github/agents: %v", walkErr))
		return rep
	}
	if len(agentFiles) == 0 {
		rep.Failures = append(rep.Failures, "no installed agents found under .github/agents (fail closed: vacuous pass refused)")
		return rep
	}
	sort.Strings(agentFiles)

	roots := []string{gsdHome, workspacePath}
	for _, path := range agentFiles {
		f, err := os.Open(path)
		if err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot read agent %s: %v", path, err))
			continue
		}
		rel, relErr := filepath.Rel(workspacePath, path)
		if relErr != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		line := 0
		for sc.Scan() {
			line++
			text := sc.Text()
			seen := map[string]bool{}
			var names []string
			for _, re := range []*regexp.Regexp{skillInvokeRe, skillPathRe} {
				for _, m := range re.FindAllStringSubmatch(text, -1) {
					if !seen[m[1]] {
						seen[m[1]] = true
						names = append(names, m[1])
					}
				}
			}
			for _, name := range names {
				ref := SkillRef{File: rel, Line: line, Skill: name}
				switch {
				case installed[name]:
					ref.Status = SkillRefInstalled
				default:
					if tp := findTemplateSkill(name, roots); tp != "" {
						ref.Status = SkillRefKnownTemplate
						ref.TemplatePath = tp
					} else {
						ref.Status = SkillRefDangling
						rep.Failures = append(rep.Failures, fmt.Sprintf("%s:%d: DANGLING skill reference %q (absent from .github/skills and templates/skills)", rel, line, name))
					}
				}
				rep.Refs = append(rep.Refs, ref)
			}
		}
		if err := sc.Err(); err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot scan agent %s: %v", rel, err))
		}
		_ = f.Close()
	}
	return rep
}
