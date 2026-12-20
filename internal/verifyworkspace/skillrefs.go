package verifyworkspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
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

func hasContainedRegularSkillFile(rootPath, slashRel string) (bool, error) {
	segments, err := skillRelativeSegments(slashRel)
	if err != nil {
		return false, err
	}
	rootInfo, err := os.Lstat(rootPath)
	if err != nil {
		return false, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(rootPath) || rootInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !rootInfo.IsDir() {
		return false, fmt.Errorf("%w: skill root is not a regular directory: %s", safefs.ErrPathEscape, rootPath)
	}
	wsRoot, err := os.OpenRoot(rootPath)
	if err != nil {
		return false, fmt.Errorf("%w: open skill root: %v", safefs.ErrPathEscape, err)
	}
	defer func() { _ = wsRoot.Close() }()

	curRoot := wsRoot
	curPath := rootPath
	defer func() {
		if curRoot != nil && curRoot != wsRoot {
			_ = curRoot.Close()
		}
	}()
	for _, seg := range segments[:len(segments)-1] {
		nextPath := filepath.Join(curPath, seg)
		pathInfo, lErr := os.Lstat(nextPath)
		if lErr != nil {
			if errors.Is(lErr, fs.ErrNotExist) {
				return false, nil
			}
			return false, fmt.Errorf("%w: inspect skill ancestor %s: %v", safefs.ErrPathEscape, nextPath, lErr)
		}
		rootInfo, lErr = curRoot.Lstat(seg)
		if lErr != nil {
			return false, fmt.Errorf("%w: lstat skill ancestor %s: %v", safefs.ErrPathEscape, seg, lErr)
		}
		if backlogroot.IsSymlinkOrReparsePoint(nextPath) ||
			pathInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !pathInfo.IsDir() ||
			rootInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !rootInfo.IsDir() ||
			!os.SameFile(pathInfo, rootInfo) {
			return false, fmt.Errorf("%w: skill ancestor %s is not a regular directory", safefs.ErrPathEscape, seg)
		}
		nextRoot, openErr := curRoot.OpenRoot(seg)
		if openErr != nil {
			return false, fmt.Errorf("%w: open skill ancestor %s: %v", safefs.ErrPathEscape, seg, openErr)
		}
		dotInfo, statErr := nextRoot.Stat(".")
		postInfo, postErr := curRoot.Lstat(seg)
		if statErr != nil || postErr != nil || !dotInfo.IsDir() || !postInfo.IsDir() ||
			postInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
			!os.SameFile(pathInfo, dotInfo) || !os.SameFile(dotInfo, postInfo) {
			_ = nextRoot.Close()
			return false, fmt.Errorf("%w: skill ancestor identity changed on %s", safefs.ErrPathEscape, seg)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
		curPath = nextPath
	}

	leaf := segments[len(segments)-1]
	leafPath := filepath.Join(curPath, leaf)
	leafInfo, leafErr := curRoot.Lstat(leaf)
	if leafErr != nil {
		if errors.Is(leafErr, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w: lstat skill leaf %s: %v", safefs.ErrPathEscape, leaf, leafErr)
	}
	pathLeafInfo, pathLeafErr := os.Lstat(leafPath)
	if pathLeafErr != nil {
		if errors.Is(pathLeafErr, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w: inspect skill leaf %s: %v", safefs.ErrPathEscape, leafPath, pathLeafErr)
	}
	if backlogroot.IsSymlinkOrReparsePoint(leafPath) ||
		leafInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !leafInfo.Mode().IsRegular() ||
		pathLeafInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !pathLeafInfo.Mode().IsRegular() ||
		!os.SameFile(leafInfo, pathLeafInfo) {
		return false, fmt.Errorf("%w: skill leaf %s is not a regular file", safefs.ErrPathEscape, slashRel)
	}
	if curRoot != wsRoot {
		_ = curRoot.Close()
		curRoot = wsRoot
	}

	if _, _, err := safefs.ReadContainedReviewFile(rootPath, slashRel, 1<<20); err != nil {
		return false, err
	}
	return true, nil
}

func skillRelativeSegments(slashRel string) ([]string, error) {
	if slashRel == "" || strings.ContainsRune(slashRel, 0) || strings.Contains(slashRel, `\`) {
		return nil, fmt.Errorf("%w: invalid skill relative path %q", safefs.ErrPathEscape, slashRel)
	}
	cleaned := path.Clean(slashRel)
	if cleaned == "." || cleaned == ".." || path.IsAbs(cleaned) || strings.HasPrefix(cleaned, "../") {
		return nil, fmt.Errorf("%w: invalid skill relative path %q", safefs.ErrPathEscape, slashRel)
	}
	segments := strings.Split(cleaned, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("%w: invalid skill relative path %q", safefs.ErrPathEscape, slashRel)
		}
	}
	return segments, nil
}

func requireRegularDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(dir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return fmt.Errorf("%w: path is not a regular directory: %s", safefs.ErrPathEscape, dir)
	}
	return nil
}

func requireContainedDirectory(rootPath, slashRel string) error {
	segments, err := skillRelativeSegments(slashRel)
	if err != nil {
		return err
	}
	if err := requireRegularDirectory(rootPath); err != nil {
		return err
	}
	cur := rootPath
	for _, seg := range segments {
		cur = filepath.Join(cur, seg)
		if err := requireRegularDirectory(cur); err != nil {
			return err
		}
	}
	return nil
}

// installedSkillSet returns the names of <name>/SKILL.md skills under dir.
func installedSkillSet(dir string) (map[string]bool, error) {
	if err := requireRegularDirectory(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, e := range entries {
		entryPath := filepath.Join(dir, e.Name())
		if backlogroot.IsSymlinkOrReparsePoint(entryPath) || e.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: installed skill entry %s is a symlink, reparse point, or special file", safefs.ErrPathEscape, entryPath)
		}
		if !e.IsDir() {
			info, infoErr := e.Info()
			if infoErr != nil {
				return nil, infoErr
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("%w: installed skill entry %s is not a regular file or directory", safefs.ErrPathEscape, entryPath)
			}
			continue
		}
		ok, err := hasContainedRegularSkillFile(dir, path.Join(e.Name(), "SKILL.md"))
		if err != nil {
			return nil, err
		}
		if ok {
			set[e.Name()] = true
		}
	}
	return set, nil
}

func findTemplateSkill(name string, home *bundle.Bundle, workspacePath string) string {
	found, _ := findTemplateSkillChecked(name, home, workspacePath)
	return found
}

func findTemplateSkillChecked(name string, home *bundle.Bundle, workspacePath string) (string, error) {
	rel := "templates/skills/" + name + "/SKILL.md.tmpl"
	if home != nil {
		if home.IsZip() {
			if home.Exists(rel) {
				return rel, nil
			}
		} else {
			ok, err := hasContainedRegularSkillFile(home.SourcePath(), rel)
			if err != nil {
				return "", err
			}
			if ok {
				return rel, nil
			}
		}
	}
	ok, err := hasContainedRegularSkillFile(workspacePath, rel)
	if err != nil {
		return "", err
	}
	if ok {
		return rel, nil
	}
	engineRel := ".github/skills/" + name + "/SKILL.md"
	if home != nil {
		if home.IsZip() {
			if home.Exists(engineRel) {
				return engineRel, nil
			}
		} else {
			ok, err := hasContainedRegularSkillFile(home.SourcePath(), engineRel)
			if err != nil {
				return "", err
			}
			if ok {
				return engineRel, nil
			}
		}
	}
	return "", nil
}

func coreTemplateSkillNamesAt(rootPath string) ([]string, error) {
	const skillsRel = "templates/skills"
	if err := requireContainedDirectory(rootPath, skillsRel); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	dir := filepath.Join(rootPath, filepath.FromSlash(skillsRel))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		entryPath := filepath.Join(dir, e.Name())
		if backlogroot.IsSymlinkOrReparsePoint(entryPath) || e.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: template skill entry %s is a symlink, reparse point, or special file", safefs.ErrPathEscape, entryPath)
		}
		if !e.IsDir() {
			info, infoErr := e.Info()
			if infoErr != nil {
				return nil, infoErr
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("%w: template skill entry %s is not a regular file or directory", safefs.ErrPathEscape, entryPath)
			}
			continue
		}
		ok, err := hasContainedRegularSkillFile(rootPath, path.Join(skillsRel, e.Name(), "SKILL.md.tmpl"))
		if err != nil {
			return nil, err
		}
		if ok {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// CoreTemplateSkillNames returns the sorted names of every skill directory in
// templates/skills that carries a SKILL.md.tmpl, from the gsd home (directory or
// zip bundle) or, failing that, the workspace.
func CoreTemplateSkillNames(gsdHome, workspacePath string) ([]string, error) {
	var names []string
	if gsdHome != "" {
		info, statErr := os.Lstat(gsdHome)
		if statErr == nil && (backlogroot.IsSymlinkOrReparsePoint(gsdHome) || info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0) {
			return nil, fmt.Errorf("%w: gsd home is a symlink, reparse point, or special file: %s", safefs.ErrPathEscape, gsdHome)
		}
		switch {
		case statErr == nil && info.IsDir():
			homeNames, err := coreTemplateSkillNamesAt(gsdHome)
			if err != nil {
				return nil, err
			}
			names = homeNames
		case statErr == nil:
			b, err := bundle.Open(gsdHome)
			if err == nil {
				if files, listErr := b.List("templates/skills"); listErr == nil {
					seen := map[string]bool{}
					for _, f := range files {
						parts := strings.Split(strings.TrimPrefix(f, "templates/skills/"), "/")
						if len(parts) == 2 && parts[1] == "SKILL.md.tmpl" && !seen[parts[0]] {
							seen[parts[0]] = true
							names = append(names, parts[0])
						}
					}
				}
				_ = b.Close()
			}
		}
	}
	if len(names) == 0 {
		workspaceNames, err := coreTemplateSkillNamesAt(workspacePath)
		if err != nil {
			return nil, fmt.Errorf("cannot enumerate template skills at %s: %w", filepath.Join(workspacePath, "templates", "skills"), err)
		}
		names = workspaceNames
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

	if err := requireRegularDirectory(workspacePath); err != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot inspect workspace root: %v", err))
		return rep
	}
	if err := requireContainedDirectory(workspacePath, ".github"); err != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot inspect .github directory: %v", err))
		return rep
	}
	if err := requireContainedDirectory(workspacePath, ".github/agents"); err != nil {
		rep.Failures = append(rep.Failures, fmt.Sprintf("cannot inspect .github/agents directory: %v", err))
		return rep
	}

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
		if d.Type()&os.ModeSymlink != 0 || backlogroot.IsSymlinkOrReparsePoint(path) {
			rep.Failures = append(rep.Failures, fmt.Sprintf("rejected non-regular entry %s (symlink, reparse point, or special file)", filepath.ToSlash(path)))
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot inspect entry %s: %v", filepath.ToSlash(path), infoErr))
			return nil
		}
		if !info.Mode().IsRegular() {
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
		if b, bErr := bundle.Open(gsdHome); bErr != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot open gsd home %s: %v", gsdHome, bErr))
			return rep
		} else {
			homeBundle = b
			defer func() { _ = homeBundle.Close() }()
		}
	}
	for _, path := range agentFiles {
		rel, relErr := filepath.Rel(workspacePath, path)
		if relErr != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot make agent path relative to workspace %s: %v", path, relErr))
			continue
		}
		rel = filepath.ToSlash(rel)
		raw, _, err := safefs.ReadContainedReviewFile(workspacePath, rel, 1<<20)
		if err != nil {
			rep.Failures = append(rep.Failures, fmt.Sprintf("cannot read agent %s: %v", path, err))
			continue
		}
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
				tp, findErr := findTemplateSkillChecked(name, homeBundle, workspacePath)
				if findErr != nil {
					ref.Status = SkillRefDangling
					rep.Failures = append(rep.Failures, fmt.Sprintf("%s:%d: cannot resolve skill reference %q: %v", rel, line, name, findErr))
				} else if tp != "" {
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
