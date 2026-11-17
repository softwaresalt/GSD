package verifyworkspace

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/bundle"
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

func findTemplateSkill(name string, home *bundle.Bundle, workspacePath string) string {
	rel := "templates/skills/" + name + "/SKILL.md.tmpl"
	// The gsd home may be a directory or a two-file zip bundle (gsd-assets.zip).
	if home != nil && home.Exists(rel) {
		return rel
	}
	p := filepath.Join(workspacePath, filepath.FromSlash(rel))
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
		return rel
	}
	engineRel := ".github/skills/" + name + "/SKILL.md"
	if home != nil && home.Exists(engineRel) {
		return engineRel
	}
	return ""
}

// CoreTemplateSkillNames returns the sorted names of every skill directory in
// templates/skills that carries a SKILL.md.tmpl, from the gsd home (directory or
// zip bundle) or, failing that, the workspace.
func CoreTemplateSkillNames(gsdHome, workspacePath string) ([]string, error) {
	var names []string
	if gsdHome != "" {
		if b, err := bundle.Open(gsdHome); err == nil {
			defer func() { _ = b.Close() }()
			if files, lErr := b.List("templates/skills"); lErr == nil {
				seen := map[string]bool{}
				for _, f := range files {
					parts := strings.Split(strings.TrimPrefix(f, "templates/skills/"), "/")
					if len(parts) == 2 && parts[1] == "SKILL.md.tmpl" && !seen[parts[0]] {
						seen[parts[0]] = true
						names = append(names, parts[0])
					}
				}
			}
		}
	}
	if len(names) == 0 {
		dir := filepath.Join(workspacePath, "templates", "skills")
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("cannot enumerate template skills at %s: %w", dir, err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if st, sErr := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md.tmpl")); sErr == nil && st.Mode().IsRegular() {
				names = append(names, e.Name())
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no template skills found")
	}
	sort.Strings(names)
	return names, nil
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
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			// Symlinks (including a symlinked subtree), FIFOs and devices are rejected
			// before any name filtering so no subtree can be silently unenumerated.
			rep.Failures = append(rep.Failures, fmt.Sprintf("rejected non-regular entry %s (symlink or special file)", filepath.ToSlash(path)))
			return nil
		}
		if !strings.HasSuffix(path, ".agent.md") {
			return nil
		}
		agentFiles = append(agentFiles, path)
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

	var homeBundle *bundle.Bundle
	if gsdHome != "" {
		if b, bErr := bundle.Open(gsdHome); bErr == nil {
			homeBundle = b
			defer func() { _ = homeBundle.Close() }()
		}
	}
	for _, path := range agentFiles {
		raw, err := os.ReadFile(path)
		if err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot read agent %s: %v", path, err))
			continue
		}
		rel, relErr := filepath.Rel(workspacePath, path)
		if relErr != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		// Match over the whole text so an invocation wrapped across Markdown lines
		// is still found; the reported line is where the match starts.
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		type hit struct {
			name string
			line int
		}
		seen := map[hit]bool{}
		var hits []hit
		for _, re := range []*regexp.Regexp{skillInvokeRe, skillPathRe} {
			for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
				h := hit{name: text[m[2]:m[3]], line: 1 + strings.Count(text[:m[0]], "\n")}
				if !seen[h] {
					seen[h] = true
					hits = append(hits, h)
				}
			}
		}
		sort.Slice(hits, func(i, j int) bool {
			if hits[i].line != hits[j].line {
				return hits[i].line < hits[j].line
			}
			return hits[i].name < hits[j].name
		})
		for _, h := range hits {
			name, line := h.name, h.line
			ref := SkillRef{File: rel, Line: line, Skill: name}
			switch {
			case installed[name]:
				ref.Status = SkillRefInstalled
			default:
				if tp := findTemplateSkill(name, homeBundle, workspacePath); tp != "" {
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
	return rep
}
