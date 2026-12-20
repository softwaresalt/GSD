package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/version"
)

// StripJSONC strips JSONC line/block comments and trailing commas without touching quoted strings.
func StripJSONC(text string) (string, error) {
	var result strings.Builder
	inString := false
	escape := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(text); i++ {
		ch := text[i]
		var nxt byte
		if i+1 < len(text) {
			nxt = text[i+1]
		}
		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				result.WriteByte(ch)
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && nxt == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inString {
			result.WriteByte(ch)
			switch {
			case escape:
				escape = false
			case ch == '\\':
				escape = true
			case ch == '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			result.WriteByte(ch)
			continue
		}
		if ch == '/' && nxt == '/' {
			inLineComment = true
			i++
			continue
		}
		if ch == '/' && nxt == '*' {
			inBlockComment = true
			i++
			continue
		}
		result.WriteByte(ch)
	}
	if inString {
		return "", errors.New("invalid JSONC: unterminated string literal in VS Code settings")
	}
	if inBlockComment {
		return "", errors.New("invalid JSONC: unterminated block comment in VS Code settings")
	}

	stripped := result.String()
	var cleaned strings.Builder
	inString = false
	escape = false
	for i := 0; i < len(stripped); i++ {
		ch := stripped[i]
		if inString {
			cleaned.WriteByte(ch)
			switch {
			case escape:
				escape = false
			case ch == '\\':
				escape = true
			case ch == '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			cleaned.WriteByte(ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(stripped) && (stripped[j] == ' ' || stripped[j] == '\t' || stripped[j] == '\r' || stripped[j] == '\n') {
				j++
			}
			if j < len(stripped) && (stripped[j] == '}' || stripped[j] == ']') {
				continue
			}
		}
		cleaned.WriteByte(ch)
	}
	return cleaned.String(), nil
}

func vscodeUserSettingsPath() string {
	switch runtime.GOOS {
	case "windows":
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return ""
		}
		return filepath.Join(appdata, "Code", "User", "settings.json")
	case "darwin":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")
	default:
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, "Code", "User", "settings.json")
	}
}

func parseSetupArgs(args []string) (force bool, help bool, err error) {
	for _, arg := range args {
		switch arg {
		case "--force":
			force = true
		case "--help", "-h", "help":
			help = true
		default:
			return false, false, fmt.Errorf("unknown setup argument: %s", arg)
		}
	}
	return force, help, nil
}

func writeVSCodeSettings(settingsPath string, locations map[string]string) error {
	if strings.TrimSpace(settingsPath) == "" {
		return errors.New("could not determine VS Code settings path")
	}
	if err := rejectLinkedSetupAncestors(settingsPath); err != nil {
		return err
	}
	info, err := os.Lstat(settingsPath)
	if err == nil && (backlogroot.IsSymlinkOrReparsePoint(settingsPath) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular()) {
		return fmt.Errorf("%w: VS Code settings path is not a regular non-linked file", safefs.ErrPathEscape)
	}
	settings := make(map[string]any)
	if err == nil {
		raw, readErr := os.ReadFile(settingsPath)
		if readErr != nil {
			return readErr
		}
		if json.Unmarshal(raw, &settings) != nil {
			cleaned, cleanErr := StripJSONC(string(raw))
			if cleanErr != nil || json.Unmarshal([]byte(cleaned), &settings) != nil {
				return fmt.Errorf("could not parse %s", settingsPath)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for key, location := range locations {
		var bucket map[string]any
		switch existing := settings[key].(type) {
		case nil:
			bucket = make(map[string]any)
			settings[key] = bucket
		case map[string]any:
			bucket = existing
		default:
			return fmt.Errorf("%s in %s is not an object", key, settingsPath)
		}
		bucket[location] = true
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		return err
	}
	return safefs.AtomicWriteFile(settingsPath, append(raw, '\n'), 0o644)
}

func workspaceVSCodeLocations() map[string]string {
	return map[string]string{
		"chat.agentFilesLocations":  ".github/agents",
		"chat.agentSkillsLocations": ".github/skills",
		"chat.promptFilesLocations": ".github/prompts",
	}
}

func runSetupVSCode(args []string, stdout, stderr io.Writer) int {
	_, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-vscode [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil || home == "" {
		if err != nil {
			writeln(stderr, err.Error())
		}
		return 1
	}
	if bundle.IsZipPath(home) {
		writeln(stderr, "Error: setup-vscode requires an unpacked source home; refusing a .zip bundle.")
		return 1
	}
	settingsPath := vscodeUserSettingsPath()
	entries := map[string]string{
		"chat.agentFilesLocations":  filepath.ToSlash(filepath.Join(home, ".github", "agents")),
		"chat.agentSkillsLocations": filepath.ToSlash(filepath.Join(home, ".github", "skills")),
		"chat.promptFilesLocations": filepath.ToSlash(filepath.Join(home, ".github", "prompts")),
	}
	if err := writeVSCodeSettings(settingsPath, entries); err != nil {
		writef(stderr, "Error: %v\n", err)
		return 1
	}
	writef(stdout, "VS Code user settings: %s\n", settingsPath)
	return 0
}

func universalBootstrapPath(rel string) bool {
	norm := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	for _, allowed := range deploy.UniversalBootstrapFiles {
		if norm == filepath.ToSlash(allowed) {
			return true
		}
	}
	return false
}

func setupCopyBackup(dstFile, backupRoot, rel string) (string, error) {
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	if strings.TrimSpace(backupRoot) == "" {
		return dstFile + "." + stamp + ".bak", nil
	}
	cleanRel := path.Clean(filepath.ToSlash(rel))
	if cleanRel == "." || strings.HasPrefix(cleanRel, "../") || path.IsAbs(cleanRel) {
		return "", fmt.Errorf("%w: invalid backup relative path %q", safefs.ErrPathEscape, rel)
	}
	return filepath.Join(backupRoot, stamp, filepath.FromSlash(cleanRel)), nil
}

func rejectLinkedSetupAncestors(target string) error {
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	for current := abs; ; current = filepath.Dir(current) {
		info, statErr := os.Lstat(current)
		if statErr == nil && (backlogroot.IsSymlinkOrReparsePoint(current) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0) {
			return fmt.Errorf("%w: setup path %s traverses a symlink or reparse point", safefs.ErrPathEscape, target)
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}

func writeSetupCopy(dstFile, rel string, raw []byte, force bool, backupRoot string) (added, updated bool, err error) {
	if err := rejectLinkedSetupAncestors(dstFile); err != nil {
		return false, false, err
	}
	info, statErr := os.Lstat(dstFile)
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return false, false, statErr
	}
	liveMode := os.FileMode(0o644)
	if existed {
		if backlogroot.IsSymlinkOrReparsePoint(dstFile) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return false, false, fmt.Errorf("%w: setup target %s is not a regular non-linked file", safefs.ErrPathEscape, dstFile)
		}
		if !force {
			return false, false, nil
		}
		backupPath, backupErr := setupCopyBackup(dstFile, backupRoot, rel)
		if backupErr != nil {
			return false, false, backupErr
		}
		if err := rejectLinkedSetupAncestors(backupPath); err != nil {
			return false, false, err
		}
		existingRaw, readErr := os.ReadFile(dstFile)
		if readErr != nil {
			return false, false, readErr
		}
		backupDir := filepath.Dir(backupPath)
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return false, false, err
		}
		if strings.TrimSpace(backupRoot) != "" {
			for current := backupDir; ; current = filepath.Dir(current) {
				if err := os.Chmod(current, 0o700); err != nil {
					return false, false, err
				}
				if filepath.Clean(current) == filepath.Clean(backupRoot) {
					break
				}
				if parent := filepath.Dir(current); parent == current {
					break
				}
			}
		}
		if err := safefs.AtomicWriteFile(backupPath, existingRaw, 0o600); err != nil {
			return false, false, err
		}
		liveMode = info.Mode().Perm() & liveMode
	}
	if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
		return false, false, err
	}
	parentInfo, err := os.Lstat(filepath.Dir(dstFile))
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(filepath.Dir(dstFile)) || parentInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !parentInfo.IsDir() {
		return false, false, fmt.Errorf("%w: setup target directory %s is unsafe", safefs.ErrPathEscape, filepath.Dir(dstFile))
	}
	if err := safefs.AtomicWriteFile(dstFile, raw, liveMode); err != nil {
		return false, false, err
	}
	return !existed, existed, nil
}

func copyTree(srcDir, dstDir, bundlePrefix, matchName string, force bool, backupRoot string) ([]string, []string, error) {
	var added, updated []string
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		matched, _ := filepath.Match(matchName, d.Name())
		if !matched {
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		fullRel := path.Join(filepath.ToSlash(bundlePrefix), filepath.ToSlash(rel))
		if !universalBootstrapPath(fullRel) {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil || backlogroot.IsSymlinkOrReparsePoint(p) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: setup source %s is not a regular non-linked file", safefs.ErrPathEscape, p)
		}
		dstFile := filepath.Join(dstDir, rel)
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		wasAdded, wasUpdated, err := writeSetupCopy(dstFile, fullRel, raw, force, backupRoot)
		if err != nil {
			return err
		}
		if wasAdded {
			added = append(added, "  "+rel)
		}
		if wasUpdated {
			updated = append(updated, "  "+rel)
		}
		return nil
	})
	return added, updated, err
}

func reportCopy(stdout io.Writer, label string, added, updated []string) {
	if len(added) > 0 {
		writef(stdout, "%s added:\n%s\n", label, strings.Join(added, "\n"))
	}
	if len(updated) > 0 {
		writef(stdout, "%s updated:\n%s\n", label, strings.Join(updated, "\n"))
	}
	if len(added) == 0 && len(updated) == 0 {
		writef(stdout, "%s: nothing to copy (source directory empty or missing)\n", label)
	}
	writeln(stdout)
}

func copyFromBundleOrTree(home, bundlePrefix, dstDir, matchName string, force bool, backupRoot string) ([]string, []string, error) {
	if b, err := bundle.Open(home); err == nil {
		defer func() { _ = b.Close() }()
		entries, lErr := b.List(bundlePrefix)
		if lErr != nil {
			return nil, nil, lErr
		}
		if len(entries) > 0 {
			var added, updated []string
			p := strings.Trim(strings.ReplaceAll(bundlePrefix, "\\", "/"), "/") + "/"
			for _, relEntry := range entries {
				baseName := filepath.Base(filepath.FromSlash(relEntry))
				matched, _ := filepath.Match(matchName, baseName)
				if !matched || !universalBootstrapPath(relEntry) {
					continue
				}
				rel := strings.TrimPrefix(relEntry, p)
				relOS := filepath.FromSlash(rel)
				dstFile := filepath.Join(dstDir, relOS)
				raw, rErr := b.ReadFile(relEntry)
				if rErr != nil {
					return nil, nil, rErr
				}
				wasAdded, wasUpdated, writeErr := writeSetupCopy(dstFile, relEntry, raw, force, backupRoot)
				if writeErr != nil {
					return nil, nil, writeErr
				}
				if wasAdded {
					added = append(added, "  "+relOS)
				}
				if wasUpdated {
					updated = append(updated, "  "+relOS)
				}
			}
			return added, updated, nil
		}
	} else if bundle.IsZipPath(home) {
		return nil, nil, err
	}
	return copyTree(filepath.Join(home, filepath.FromSlash(bundlePrefix)), dstDir, bundlePrefix, matchName, force, backupRoot)
}

func setupBackupRoot(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		return ""
	}
	return filepath.Join(workspace, ".gsd", "backups")
}

func runSetupCopilotCLIWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("COPILOT_HOME")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".copilot")
	}
	writef(stdout, "Copilot CLI config dir: %s\n\n", cfgDir)
	backupRoot := setupBackupRoot(workspace)
	a, u, err := copyFromBundleOrTree(home, ".github/agents", filepath.Join(cfgDir, "agents"), "*.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-copilot-cli agents: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Agents", a, u)
	a, u, err = copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-copilot-cli skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupCopilotCLI(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-copilot-cli [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupCopilotCLIWithHome(home, "", force, stdout, stderr)
}

func runSetupClaudeWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".claude")
	}
	writef(stdout, "Claude Code config dir: %s\n\n", cfgDir)
	backupRoot := setupBackupRoot(workspace)
	a, u, err := copyFromBundleOrTree(home, ".github/agents", filepath.Join(cfgDir, "agents"), "*.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-claude agents: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Agents", a, u)
	a, u, err = copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-claude skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupClaude(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-claude [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupClaudeWithHome(home, "", force, stdout, stderr)
}

func runSetupCodexWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("CODEX_HOME")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".codex")
	}
	writef(stdout, "Codex config dir: %s\n\n", cfgDir)
	a, u, err := copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, setupBackupRoot(workspace))
	if err != nil {
		writef(stderr, "setup-codex skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupCodex(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-codex [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupCodexWithHome(home, "", force, stdout, stderr)
}

func seedWorkspaceBootstrap(workspace, homePath string, force bool, stdout, stderr io.Writer) int {
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	backupRoot := setupBackupRoot(wsAbs)
	for _, prefix := range []string{".github/agents", ".github/skills", ".github/prompts"} {
		dst := filepath.Join(wsAbs, filepath.FromSlash(prefix))
		added, updated, copyErr := copyFromBundleOrTree(homePath, prefix, dst, "*", force, backupRoot)
		if copyErr != nil {
			writef(stderr, "seed %s: %v\n", prefix, copyErr)
			return 1
		}
		reportCopy(stdout, prefix, added, updated)
	}
	return 0
}

func registerEnvironment(target, homePath, workspace string, force bool, stdout, stderr io.Writer) int {
	workspace = strings.TrimSpace(workspace)
	switch target {
	case "workspace":
		return seedWorkspaceBootstrap(workspace, homePath, force, stdout, stderr)
	case "vscode":
		if workspace == "" {
			return runSetupVSCode(nil, stdout, stderr)
		}
		if seedWorkspaceBootstrap(workspace, homePath, force, stdout, stderr) != 0 {
			return 1
		}
		wsAbs, err := filepath.Abs(workspace)
		if err != nil {
			writeln(stderr, err.Error())
			return 1
		}
		settingsPath := filepath.Join(wsAbs, ".vscode", "settings.json")
		if err := writeVSCodeSettings(settingsPath, workspaceVSCodeLocations()); err != nil {
			writef(stderr, "workspace VS Code settings: %v\n", err)
			return 1
		}
		return 0
	case "copilot-cli":
		return runSetupCopilotCLIWithHome(homePath, workspace, force, stdout, stderr)
	case "claude":
		return runSetupClaudeWithHome(homePath, workspace, force, stdout, stderr)
	case "codex":
		return runSetupCodexWithHome(homePath, workspace, force, stdout, stderr)
	case "none":
		return 0
	default:
		writef(stderr, "Unknown registration target: %s\n", target)
		return 1
	}
}
