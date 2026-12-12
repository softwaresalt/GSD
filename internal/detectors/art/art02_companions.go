package art

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
)

const art02CompanionMetadataMaxBytes = 1 << 20

var art02WindowsDriveRe = regexp.MustCompile(`^[A-Za-z]:`)

type art02LanguageProfile struct {
	Languages []string
}

type art02BudgetClassification struct {
	Passengers []string
	Luggage    []string
}

func art02ParseLanguageProfile(raw []byte) (*art02LanguageProfile, error) {
	var doc struct {
		SchemaVersion string `yaml:"schema_version"`
		Languages     struct {
			Primary   string   `yaml:"primary"`
			Secondary []string `yaml:"secondary"`
		} `yaml:"languages"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("malformed workspace profile YAML: %w", err)
	}
	switch doc.SchemaVersion {
	case "1.0.0", "1.1.0", "1.2.0":
	default:
		return nil, fmt.Errorf("unsupported workspace profile schema_version %q", doc.SchemaVersion)
	}
	primary := strings.TrimSpace(doc.Languages.Primary)
	if primary == "" {
		return nil, errors.New("workspace profile languages.primary must be a non-empty string")
	}
	languages := make([]string, 0, 1+len(doc.Languages.Secondary))
	seen := map[string]bool{}
	for _, language := range append([]string{primary}, doc.Languages.Secondary...) {
		normalized := art02NormalizeLanguage(language)
		if normalized == "" {
			return nil, errors.New("workspace profile language values must be non-empty strings")
		}
		if !art02IsSupportedLanguage(normalized) {
			return nil, fmt.Errorf("workspace profile language %q is not supported by ART-02", strings.TrimSpace(language))
		}
		if !seen[normalized] {
			seen[normalized] = true
			languages = append(languages, normalized)
		}
	}
	return &art02LanguageProfile{Languages: languages}, nil
}

func art02UniversalLanguageProfile() *art02LanguageProfile {
	return &art02LanguageProfile{
		Languages: []string{"go", "typescript", "javascript", "python", "rust", "csharp", "java", "kotlin"},
	}
}

func art02NormalizeLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "golang", "go":
		return "go"
	case "ts", "typescript":
		return "typescript"
	case "js", "javascript":
		return "javascript"
	case "py", "python":
		return "python"
	case "rs", "rust":
		return "rust"
	case "c#", "csharp", "dotnet":
		return "csharp"
	case "java":
		return "java"
	case "kt", "kotlin":
		return "kotlin"
	case "md", "markdown":
		return "markdown"
	case "yaml", "yml":
		return "yaml"
	case "json":
		return "json"
	default:
		return strings.ToLower(strings.TrimSpace(language))
	}
}

func art02HasLanguagePatternMapping(language string) bool {
	switch language {
	case "go", "typescript", "javascript", "python", "rust", "csharp", "java", "kotlin":
		return true
	default:
		return false
	}
}

func art02IsSupportedLanguage(language string) bool {
	return art02HasLanguagePatternMapping(language) || language == "markdown" || language == "yaml" || language == "json"
}

func art02LoadCompanionConfig(root string) (*art02LanguageProfile, map[string]string, error) {
	gsdDir := filepath.Join(root, ".gsd")
	if backlogroot.IsSymlinkOrReparsePoint(gsdDir) {
		return nil, nil, fmt.Errorf("read .gsd companion metadata: %s is a symlink or reparse point", gsdDir)
	}
	profilePath := filepath.Join(root, ".gsd", "workspace-profile.yaml")
	if backlogroot.IsSymlinkOrReparsePoint(profilePath) {
		return nil, nil, fmt.Errorf("read .gsd companion metadata: %s is a symlink or reparse point", profilePath)
	}
	profileRaw, _, err := ops.ReadContainedReviewFile(root, filepath.ToSlash(filepath.Join(".gsd", "workspace-profile.yaml")), art02CompanionMetadataMaxBytes)
	var profile *art02LanguageProfile
	switch {
	case errors.Is(err, fs.ErrNotExist):
		profile = art02UniversalLanguageProfile()
	case err != nil:
		return nil, nil, fmt.Errorf("read .gsd/workspace-profile.yaml: %w", err)
	default:
		profile, err = art02ParseLanguageProfile(profileRaw)
		if err != nil {
			return nil, nil, fmt.Errorf("read .gsd/workspace-profile.yaml: %w", err)
		}
	}

	manifestPath := filepath.Join(root, ".gsd", "harness-manifest.yaml")
	if backlogroot.IsSymlinkOrReparsePoint(manifestPath) {
		return nil, nil, fmt.Errorf("read .gsd companion metadata: %s is a symlink or reparse point", manifestPath)
	}
	manifestRaw, _, err := ops.ReadContainedReviewFile(root, filepath.ToSlash(filepath.Join(".gsd", "harness-manifest.yaml")), art02CompanionMetadataMaxBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return profile, nil, nil
	case err != nil:
		return nil, nil, fmt.Errorf("read .gsd/harness-manifest.yaml: %w", err)
	}
	manifestMap, err := art02ParseManifestMap(manifestRaw)
	if err != nil {
		return nil, nil, fmt.Errorf("read .gsd/harness-manifest.yaml: %w", err)
	}
	return profile, manifestMap, nil
}

func art02ParseManifestMap(raw []byte) (map[string]string, error) {
	var manifest struct {
		Artifacts []struct {
			Path     string `yaml:"path"`
			Template string `yaml:"template"`
		} `yaml:"artifacts"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("malformed harness manifest YAML: %w", err)
	}
	out := map[string]string{}
	for _, artifact := range manifest.Artifacts {
		path, pathErr := art02NormalizeBudgetPath(artifact.Path)
		template, templateErr := art02NormalizeManifestTemplatePath(artifact.Template)
		if pathErr != nil || templateErr != nil || !strings.HasPrefix(path, ".github/") || !strings.HasPrefix(template, "templates/") {
			continue
		}
		out[path] = template
	}
	return out, nil
}

func art02NormalizeManifestTemplatePath(raw string) (string, error) {
	normalized, err := art02NormalizeBudgetPath(raw)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(normalized, "templates/") {
		return normalized, nil
	}
	if normalized == "templates" {
		return "", fmt.Errorf("path %q does not name a template below templates", raw)
	}
	return art02NormalizeBudgetPath("templates/" + normalized)
}

func art02NormalizeBudgetPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" || strings.ContainsRune(p, 0) {
		return "", errors.New("path is empty or contains NUL")
	}
	normalizedSlash := strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(normalizedSlash, "/") || strings.HasPrefix(normalizedSlash, `\\`) ||
		art02WindowsDriveRe.MatchString(normalizedSlash) {
		return "", fmt.Errorf("path %q is absolute, drive-qualified, or UNC", raw)
	}
	segments := strings.Split(normalizedSlash, "/")
	cleaned := make([]string, 0, len(segments))
	for _, segment := range segments {
		switch segment {
		case "", ".":
			continue
		case "..":
			return "", fmt.Errorf("path %q contains parent traversal", raw)
		default:
			cleaned = append(cleaned, segment)
		}
	}
	if len(cleaned) == 0 {
		return "", fmt.Errorf("path %q is empty after normalization", raw)
	}
	return strings.Join(cleaned, "/"), nil
}

func art02LanguageExts(profile *art02LanguageProfile) map[string]string {
	languages := profile.Languages
	exts := map[string]string{}
	for _, language := range languages {
		switch language {
		case "go":
			exts[".go"] = "go"
		case "typescript", "javascript":
			for _, ext := range []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"} {
				exts[ext] = "typescript"
			}
		case "python":
			exts[".py"] = "python"
		case "rust":
			exts[".rs"] = "rust"
		case "csharp":
			exts[".cs"] = "csharp"
		case "java":
			exts[".java"] = "java"
		case "kotlin":
			exts[".kt"] = "kotlin"
		}
	}
	return exts
}

func art02IsPrimarySource(profile *art02LanguageProfile, relPath string) bool {
	relPath, err := art02NormalizeBudgetPath(relPath)
	if err != nil {
		return false
	}
	language, ok := art02LanguageExts(profile)[strings.ToLower(filepath.Ext(relPath))]
	if !ok {
		return false
	}
	return !art02IsTestCompanion(relPath, language)
}

func art02IsTestCompanion(relPath, language string) bool {
	base := filepath.Base(filepath.FromSlash(relPath))
	lower := strings.ToLower(base)
	switch language {
	case "go":
		return strings.HasSuffix(lower, "_test.go")
	case "typescript", "javascript":
		ext := strings.ToLower(filepath.Ext(base))
		stem := strings.TrimSuffix(base, ext)
		return strings.HasSuffix(strings.ToLower(stem), ".test") ||
			strings.HasSuffix(strings.ToLower(stem), ".spec") ||
			strings.Contains(strings.ToLower(filepath.ToSlash(filepath.Dir(relPath))), "/__tests__")
	case "python":
		return strings.HasPrefix(lower, "test_") || strings.HasSuffix(lower, "_test.py")
	case "rust":
		return strings.HasSuffix(lower, "_test.rs")
	case "csharp", "java", "kotlin":
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		return strings.HasSuffix(strings.ToLower(stem), "test") || strings.HasSuffix(strings.ToLower(stem), "tests")
	default:
		return false
	}
}

func art02ColocatedTestCandidates(profile *art02LanguageProfile, primaryPath string) []string {
	primaryPath, err := art02NormalizeBudgetPath(primaryPath)
	if err != nil || !art02IsPrimarySource(profile, primaryPath) {
		return nil
	}
	dir, base := filepath.Split(filepath.FromSlash(primaryPath))
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	language := art02LanguageExts(profile)[strings.ToLower(ext)]
	var candidates []string
	switch language {
	case "go":
		candidates = append(candidates, filepath.Join(dir, stem+"_test.go"))
	case "typescript", "javascript":
		candidates = append(candidates,
			filepath.Join(dir, stem+".test"+ext),
			filepath.Join(dir, stem+".spec"+ext),
			filepath.Join(dir, "__tests__", stem+".test"+ext),
			filepath.Join(dir, "__tests__", stem+".spec"+ext),
		)
	case "python":
		candidates = append(candidates, filepath.Join(dir, "test_"+stem+".py"), filepath.Join(dir, stem+"_test.py"))
	case "rust":
		candidates = append(candidates, filepath.Join(dir, stem+"_test.rs"))
	case "csharp":
		candidates = append(candidates, filepath.Join(dir, stem+"Test.cs"), filepath.Join(dir, stem+"Tests.cs"))
	case "java":
		candidates = append(candidates, filepath.Join(dir, stem+"Test.java"), filepath.Join(dir, stem+"Tests.java"))
	case "kotlin":
		candidates = append(candidates, filepath.Join(dir, stem+"Test.kt"), filepath.Join(dir, stem+"Tests.kt"))
	}
	normalized := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		normalized = append(normalized, filepath.ToSlash(candidate))
	}
	return normalized
}

func art02CanonicalTemplateForMirror(mirror string) string {
	const prefix = ".github/"
	if !strings.HasPrefix(mirror, prefix) {
		return ""
	}
	switch {
	case strings.HasPrefix(mirror, ".github/agents/"),
		strings.HasPrefix(mirror, ".github/skills/"),
		strings.HasPrefix(mirror, ".github/instructions/"),
		strings.HasPrefix(mirror, ".github/prompts/"):
		return "templates/" + strings.TrimPrefix(mirror, prefix) + ".tmpl"
	default:
		return ""
	}
}

func art02ClassifyBudgetPaths(profile *art02LanguageProfile, manifestMap map[string]string, paths []string) (*art02BudgetClassification, error) {
	normalized := make([]string, 0, len(paths))
	seen := map[string]bool{}
	for _, path := range paths {
		rel, err := art02NormalizeBudgetPath(path)
		if err != nil {
			return nil, err
		}
		if !seen[rel] {
			seen[rel] = true
			normalized = append(normalized, rel)
		}
	}
	sort.Strings(normalized)
	pairedTests := map[string]bool{}
	for _, source := range normalized {
		if !art02IsPrimarySource(profile, source) {
			continue
		}
		for _, candidate := range art02ColocatedTestCandidates(profile, source) {
			if seen[candidate] {
				pairedTests[candidate] = true
			}
		}
	}
	pairedMirrors := map[string]bool{}
	for _, mirror := range normalized {
		if !strings.HasPrefix(mirror, ".github/") {
			continue
		}
		template := manifestMap[mirror]
		if template == "" {
			template = art02CanonicalTemplateForMirror(mirror)
		}
		normalizedTemplate, err := art02NormalizeManifestTemplatePath(template)
		if err == nil && seen[normalizedTemplate] {
			pairedMirrors[mirror] = true
		}
	}
	manifestPaired := false
	if seen[".gsd/harness-manifest.yaml"] {
		manifestPaired = len(pairedMirrors) > 0
	}
	classification := &art02BudgetClassification{}
	for _, rel := range normalized {
		switch {
		case pairedTests[rel], pairedMirrors[rel], rel == ".gsd/harness-manifest.yaml" && manifestPaired:
			classification.Luggage = append(classification.Luggage, rel)
		default:
			classification.Passengers = append(classification.Passengers, rel)
		}
	}
	if len(classification.Passengers) == 0 && len(classification.Luggage) > 0 {
		classification.Passengers = append(classification.Passengers, classification.Luggage...)
		sort.Strings(classification.Passengers)
		classification.Luggage = nil
	}
	return classification, nil
}

func art02ExistingRegularContainedFile(workspaceRoot, relPath string) bool {
	relPath, err := art02NormalizeBudgetPath(relPath)
	if err != nil {
		return false
	}
	rootDir, err := os.OpenRoot(workspaceRoot)
	if err != nil {
		return false
	}
	defer func() { _ = rootDir.Close() }()
	parts := strings.Split(relPath, "/")
	cur := rootDir
	defer func() {
		if cur != rootDir {
			_ = cur.Close()
		}
	}()
	for _, part := range parts[:len(parts)-1] {
		info, statErr := cur.Lstat(part)
		if statErr != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return false
		}
		next, openErr := cur.OpenRoot(part)
		if openErr != nil {
			return false
		}
		if cur != rootDir {
			_ = cur.Close()
		}
		cur = next
	}
	leaf := parts[len(parts)-1]
	info, err := cur.Lstat(leaf)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	return !backlogroot.IsSymlinkOrReparsePoint(filepath.Join(workspaceRoot, filepath.FromSlash(relPath)))
}
