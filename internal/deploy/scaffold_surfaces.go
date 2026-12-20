package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/ops"
	_ "github.com/softwaresalt/GSD/internal/review" // Registers review MCP operations.
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/startupscript"
	"github.com/softwaresalt/GSD/schemas"
	"gopkg.in/yaml.v3"
)

// PinCheckpointSchemas additively materializes the active checkpoint schema catalog.
func PinCheckpointSchemas(workspace, homePath string) ([]string, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(workspaceAbs)
	if err != nil {
		return nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(workspaceAbs) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: workspace is not a safe directory", safefs.ErrPathEscape)
	}

	entries, err := schemas.CheckpointSchemaPaths()
	if err != nil {
		return nil, err
	}
	catalog := make(map[string][]byte, len(entries))
	for _, rel := range entries {
		raw, err := fs.ReadFile(schemas.CheckpointSchemasFS, rel)
		if err != nil {
			return nil, err
		}
		catalog[rel] = raw
	}
	b, openErr := bundle.Open(homePath)
	switch {
	case openErr == nil:
		entries, listErr := b.List("schemas/checkpoints")
		if listErr != nil {
			_ = b.Close()
			return nil, listErr
		}
		for _, rel := range entries {
			if !strings.HasSuffix(rel, ".schema.json") {
				continue
			}
			raw, readErr := b.ReadFile(rel)
			if readErr != nil {
				_ = b.Close()
				return nil, readErr
			}
			catalog[strings.TrimPrefix(rel, "schemas/")] = raw
		}
		_ = b.Close()
	case strings.TrimSpace(homePath) == "" || errors.Is(openErr, fs.ErrNotExist):
		// An unavailable bundle falls back to the catalog embedded in this binary.
	default:
		return nil, fmt.Errorf("open active checkpoint schema bundle: %w", openErr)
	}

	paths := make([]string, 0, len(catalog))
	for rel := range catalog {
		relative := strings.TrimPrefix(rel, "checkpoints/")
		relative = strings.TrimPrefix(relative, "schemas/checkpoints/")
		if relative == rel || path.Clean(relative) != relative ||
			strings.HasPrefix(relative, "../") || !strings.HasSuffix(relative, ".schema.json") {
			return nil, fmt.Errorf("invalid checkpoint schema catalog path %q", rel)
		}
		paths = append(paths, path.Join(".gsd/schemas/checkpoints", relative))
	}
	sort.Strings(paths)
	for _, rel := range paths {
		sourceRel := path.Join("checkpoints", strings.TrimPrefix(rel, ".gsd/schemas/checkpoints/"))
		raw, ok := catalog[sourceRel]
		if !ok {
			raw, ok = catalog[path.Join("schemas", sourceRel)]
		}
		if !ok {
			return nil, fmt.Errorf("checkpoint schema catalog entry disappeared for %s", rel)
		}
		if _, err := createOnlyScaffoldFile(workspaceAbs, filepath.FromSlash(rel), raw, 0o644); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

var scaffoldCustomTailMarkers = []string{
	"─ Claude Code ─",
	"─ OpenAI Codex / Agents ─",
	"─ Custom ─",
}

func rejectScaffoldControl(value, name string) error {
	if strings.ContainsAny(value, "\r\n\x00") {
		return fmt.Errorf("%s contains a control character", name)
	}
	return nil
}

func scaffoldTarget(workspace, rel string) (string, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	target, err := safefs.ResolveContainedPath(workspaceAbs, rel)
	if err != nil {
		return "", err
	}
	parts := strings.FieldsFunc(filepath.ToSlash(rel), func(r rune) bool { return r == '/' })
	current := workspaceAbs
	for _, part := range parts {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return "", statErr
		}
		if backlogroot.IsSymlinkOrReparsePoint(current) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return "", fmt.Errorf("%w: scaffold path %s traverses a symlink or reparse point", safefs.ErrPathEscape, rel)
		}
	}
	return target, nil
}

func scaffoldTargetState(workspace, rel string) (target string, exists bool, err error) {
	target, err = scaffoldTarget(workspace, rel)
	if err != nil {
		return "", false, err
	}
	info, statErr := os.Lstat(target)
	if errors.Is(statErr, fs.ErrNotExist) {
		return target, false, nil
	}
	if statErr != nil {
		return "", false, statErr
	}
	if !info.Mode().IsRegular() {
		return "", false, fmt.Errorf("%w: scaffold target %s is not a regular file", safefs.ErrPathEscape, rel)
	}
	return target, true, nil
}

func scaffoldBackupPath(workspace, rel string) (string, error) {
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	return scaffoldTarget(workspace, filepath.Join(".gsd", "backups", stamp, filepath.FromSlash(rel)))
}

func backupScaffoldTarget(workspace, rel, target string) error {
	backup, err := scaffoldBackupPath(workspace, rel)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	backupDir := filepath.Dir(backup)
	backupRoot, err := scaffoldTarget(workspace, filepath.Join(".gsd", "backups"))
	if err != nil {
		return err
	}
	parts := strings.FieldsFunc(filepath.ToSlash(filepath.Clean(strings.TrimPrefix(backupDir, backupRoot))), func(r rune) bool { return r == '/' })
	current := backupRoot
	if err := os.MkdirAll(current, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(current, 0o700); err != nil {
		return err
	}
	for _, part := range parts {
		current = filepath.Join(current, part)
		if err := os.MkdirAll(current, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(current, 0o700); err != nil {
			return err
		}
	}
	return safefs.AtomicWriteFile(backup, raw, 0o600)
}

func renderScaffoldTemplate(raw []byte, vars map[string]string) ([]byte, error) {
	rendered := string(raw)
	for name, value := range vars {
		rendered = strings.ReplaceAll(rendered, "{{"+name+"}}", value)
	}
	if strings.Contains(rendered, "{{") {
		return nil, errors.New("rendered scaffold retains unresolved template variables")
	}
	return []byte(strings.ReplaceAll(strings.ReplaceAll(rendered, "\r\n", "\n"), "\r", "\n")), nil
}

func createOnlyScaffoldFile(workspace, rel string, raw []byte, mode os.FileMode) (bool, error) {
	target, exists, err := scaffoldTargetState(workspace, rel)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	workspaceRoot, err := os.OpenRoot(workspace)
	if err != nil {
		return false, err
	}
	defer func() { _ = workspaceRoot.Close() }()
	parentRel, err := filepath.Rel(workspace, filepath.Dir(target))
	if err != nil {
		return false, err
	}
	if err := mkdirScaffoldParentsRooted(workspaceRoot, filepath.ToSlash(parentRel), 0o755); err != nil {
		return false, err
	}
	_, err = safefs.CASWriteWithBackoff(context.Background(), workspace, filepath.ToSlash(rel), safefs.CASBackoffConfig{FileMode: mode}, func(pre safefs.FilePreState) ([]byte, error) {
		if pre.Exists {
			return nil, errScaffoldTargetExists
		}
		return raw, nil
	})
	if errors.Is(err, errScaffoldTargetExists) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

var errScaffoldTargetExists = errors.New("scaffold target already exists")

func mkdirScaffoldParentsRooted(root *os.Root, rel string, mode os.FileMode) error {
	parts := strings.FieldsFunc(filepath.ToSlash(rel), func(r rune) bool { return r == '/' })
	roots := []*os.Root{root}
	defer func() {
		for _, item := range roots[1:] {
			_ = item.Close()
		}
	}()
	current := root
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		info, err := current.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			if err := current.Mkdir(part, mode); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
			info, err = current.Lstat(part)
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("%w: scaffold parent %s is not a regular directory", safefs.ErrPathEscape, part)
		}
		next, err := current.OpenRoot(part)
		if err != nil {
			return err
		}
		dot, err := next.Stat(".")
		if err != nil || !os.SameFile(info, dot) {
			_ = next.Close()
			return fmt.Errorf("%w: scaffold parent %s changed while opening", safefs.ErrPathEscape, part)
		}
		roots = append(roots, next)
		current = next
	}
	return nil
}

func writeScaffoldFile(workspace, rel string, raw []byte, mode os.FileMode, force bool) (bool, error) {
	target, exists, err := scaffoldTargetState(workspace, rel)
	if err != nil {
		return false, err
	}
	liveMode := mode
	if exists {
		existing, err := os.ReadFile(target)
		if err != nil {
			return false, err
		}
		if bytes.Equal(existing, raw) {
			return false, nil
		}
		if !force {
			return false, nil
		}
		if err := backupScaffoldTarget(workspace, rel, target); err != nil {
			return false, err
		}
		info, err := os.Lstat(target)
		if err != nil {
			return false, err
		}
		liveMode = info.Mode().Perm() & mode
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := safefs.AtomicWriteFile(target, raw, liveMode); err != nil {
		return false, err
	}
	return true, nil
}

func mergeScaffoldFile(workspace, rel string, raw []byte, mode os.FileMode, force bool) (bool, error) {
	target, exists, err := scaffoldTargetState(workspace, rel)
	if err != nil {
		return false, err
	}
	liveMode := mode
	if exists {
		existing, err := os.ReadFile(target)
		if err != nil {
			return false, err
		}
		if bytes.Equal(existing, raw) {
			return false, nil
		}
		if force {
			if err := backupScaffoldTarget(workspace, rel, target); err != nil {
				return false, err
			}
		}
		info, err := os.Lstat(target)
		if err != nil {
			return false, err
		}
		liveMode = info.Mode().Perm() & mode
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	if err := safefs.AtomicWriteFile(target, raw, liveMode); err != nil {
		return false, err
	}
	return true, nil
}

func scaffoldCustomTail(content string) string {
	offset := -1
	for _, marker := range scaffoldCustomTailMarkers {
		if idx := strings.Index(content, marker); idx >= 0 && (offset < 0 || idx < offset) {
			lineStart := strings.LastIndex(content[:idx], "\n")
			offset = lineStart + 1
		}
	}
	if offset < 0 {
		return ""
	}
	return content[offset:]
}

func replaceScaffoldCustomTail(rendered, tail string) string {
	if strings.TrimSpace(tail) == "" {
		return rendered
	}
	offset := -1
	for _, marker := range scaffoldCustomTailMarkers {
		if idx := strings.Index(rendered, marker); idx >= 0 && (offset < 0 || idx < offset) {
			lineStart := strings.LastIndex(rendered[:idx], "\n")
			offset = lineStart + 1
		}
	}
	if offset < 0 {
		return rendered
	}
	return strings.TrimRight(rendered[:offset], "\n") + "\n\n" + strings.TrimLeft(tail, "\n")
}

func powershellScaffoldList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + strings.ReplaceAll(item, "'", "''") + "'"
	}
	return strings.Join(quoted, ", ")
}

func posixScaffoldList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + strings.ReplaceAll(item, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func selectedSidecarNames(selected []string) []string {
	seen := make(map[string]bool)
	for _, pack := range selected {
		switch pack {
		case "backlogit":
			seen["backlogit"] = true
		case "agent-engram":
			seen["engram"] = true
		case "kbdb", "graphtor-docs":
			seen["kbdb"] = true
		}
	}
	names := make([]string, 0, len(seen))
	for _, ordered := range []string{"backlogit", "engram", "kbdb"} {
		if seen[ordered] {
			names = append(names, ordered)
		}
	}
	return names
}

func loadScaffoldConfig(workspace string) (string, []string, error) {
	configPath, exists, err := scaffoldTargetState(workspace, ".gsd/config.yaml")
	if err != nil {
		return "", nil, err
	}
	if !exists {
		return "copilot", nil, nil
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return "", nil, err
	}
	var config map[string]any
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return "", nil, err
	}
	exePath := "copilot"
	var args []string
	if ai, ok := config["ai_tools"].(map[string]any); ok {
		if copilot, ok := ai["copilot_cli"].(map[string]any); ok {
			if configured, ok := copilot["exe_path"].(string); ok && strings.TrimSpace(configured) != "" {
				exePath = strings.TrimSpace(configured)
			}
			switch rawArgs := copilot["args"].(type) {
			case []any:
				for _, item := range rawArgs {
					value, ok := item.(string)
					if !ok {
						return "", nil, errors.New("ai_tools.copilot_cli.args contains a non-string value")
					}
					args = append(args, value)
				}
			case []string:
				args = append(args, rawArgs...)
			}
		}
	}
	if err := rejectScaffoldControl(exePath, "ai_tools.copilot_cli.exe_path"); err != nil {
		return "", nil, err
	}
	if strings.ContainsAny(exePath, `"$`+"`") {
		return "", nil, fmt.Errorf("ai_tools.copilot_cli.exe_path contains an unsafe shell interpolation character")
	}
	for _, arg := range args {
		if err := rejectScaffoldControl(arg, "ai_tools.copilot_cli.args"); err != nil {
			return "", nil, err
		}
	}
	return exePath, args, nil
}

func scaffoldEnvLocal(ctx context.Context, workspace string, b *bundle.Bundle, projectName, workspaceRoot string, selected []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	template, err := b.ReadFile("templates/scripts/.env.local.tmpl")
	if err != nil {
		return err
	}
	kbdbBlock := ""
	for _, pack := range selected {
		if pack == "kbdb" {
			kbdbBlock = "\n# KBDB embedding model cache is owned and populated by kbdb setup/sync.\nKBDB_EMBED_MODEL_DIR=" +
				filepath.Join(workspaceRoot, ".kbdb", "models", "all-MiniLM-L6-v2")
			break
		}
	}
	raw, err := renderScaffoldTemplate(template, map[string]string{
		"PROJECT_NAME":   projectName,
		"WORKSPACE_ROOT": workspaceRoot,
		"KBDB_ENV_BLOCK": kbdbBlock,
	})
	if err != nil {
		return err
	}
	_, err = createOnlyScaffoldFile(workspace, ".env.local", raw, 0o600)
	return err
}

func scaffoldStartupScripts(workspace string, b *bundle.Bundle, opts InstallOptions, projectName string, sidecars []string) error {
	if isGSDSourceWorkspace(workspace) {
		return nil
	}
	exePath, cliArgs, err := loadScaffoldConfig(workspace)
	if err != nil {
		return err
	}
	for _, spec := range []struct {
		rel, shell, template string
		mode                 os.FileMode
		args                 string
	}{
		{"start.ps1", "ps1", "templates/scripts/start.ps1.tmpl", 0o644, powershellScaffoldList(cliArgs)},
		{"start.sh", "sh", "templates/scripts/start.sh.tmpl", 0o755, posixScaffoldList(cliArgs)},
	} {
		template, err := b.ReadFile(spec.template)
		if err != nil {
			return err
		}
		sidecarValue := powershellScaffoldList(sidecars)
		argsPlaceholder := "COPILOT_CLI_ARGS_PS1"
		if spec.shell == "sh" {
			sidecarValue = posixScaffoldList(sidecars)
			argsPlaceholder = "COPILOT_CLI_ARGS_SH"
		}
		rendered, err := renderScaffoldTemplate(template, map[string]string{
			"PROJECT_NAME":     projectName,
			"COPILOT_EXE_PATH": exePath,
			"ENABLED_SIDECARS_" + strings.ToUpper(spec.shell): sidecarValue,
			argsPlaceholder: spec.args,
		})
		if err != nil {
			return err
		}
		target, exists, err := scaffoldTargetState(workspace, spec.rel)
		if err != nil {
			return err
		}
		if exists {
			existingRaw, err := os.ReadFile(target)
			if err != nil {
				return err
			}
			existingText := string(existingRaw)
			var manifestVersion *string
			classification := startupscript.ClassifyStartupScript(spec.shell, &existingText, manifestVersion)
			status, _ := classification["status"].(string)
			switch {
			case status == "customized" || status == "known-legacy":
				rendered = []byte(replaceScaffoldCustomTail(string(rendered), scaffoldCustomTail(existingText)))
			case status == "ambiguous" && !opts.Force:
				continue
			}
		}
		if _, err := writeScaffoldFile(workspace, spec.rel, rendered, spec.mode, opts.Force); err != nil {
			return err
		}
	}
	return nil
}

func managedMCPServer(marker string, server map[string]any) bool {
	value, _ := server[marker].(bool)
	return value
}

func scaffoldMCPConfig(workspace string, opts InstallOptions, selected []string) error {
	target, exists, err := scaffoldTargetState(workspace, ".mcp.json")
	if err != nil {
		return err
	}
	root := make(map[string]any)
	if exists {
		raw, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &root); err != nil {
			return fmt.Errorf("malformed .mcp.json: %w", err)
		}
		if root == nil {
			return errors.New("malformed .mcp.json: root is null")
		}
	}
	rawServers, existsServers := root["mcpServers"]
	servers := make(map[string]any)
	if existsServers && rawServers != nil {
		parsed, ok := rawServers.(map[string]any)
		if !ok {
			return errors.New("malformed .mcp.json: mcpServers is not an object")
		}
		servers = parsed
	}
	gsdName := "gsd"
	if runtime.GOOS == "windows" {
		gsdName += ".exe"
	}
	servers["gsd"] = map[string]any{
		"type":    "stdio",
		"command": "./.bin/" + gsdName,
		"args":    []string{"mcp"},
		"env":     map[string]any{"GSD_MCP_DEFAULT_FORMAT": "toon"},
		"tools":   ops.DefaultRegistry().ProjectionAllowlist(),
	}
	selectedSet := make(map[string]bool)
	for _, pack := range selected {
		selectedSet[pack] = true
	}
	if selectedSet["agent-engram"] {
		exe := "engram"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, customized := servers["engram"]; !customized || opts.Force {
			servers["engram"] = map[string]any{
				"type": "stdio", "command": "./.bin/" + exe, "args": []string{"shim"}, "tools": []string{"*"},
			}
		}
	}
	if selectedSet["kbdb"] {
		if legacy, ok := servers["graphtor-docs"].(map[string]any); ok && managedMCPServer("x-graphtor-managed", legacy) {
			delete(servers, "graphtor-docs")
		}
		exe := "kbdb"
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		if _, customized := servers["kbdb"]; !customized || opts.Force {
			servers["kbdb"] = map[string]any{
				"type":           "stdio",
				"command":        "./.bin/" + exe,
				"args":           []string{"serve", "--read-only"},
				"x-kbdb-managed": true,
				"tools":          []string{"*"},
			}
		}
	}
	root["mcpServers"] = servers
	rendered, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	rendered = append(rendered, '\n')
	_, err = mergeScaffoldFile(workspace, ".mcp.json", rendered, 0o644, opts.Force)
	return err
}

func seedUniversalBootstrapSurfaces(workspace string, b *bundle.Bundle, opts InstallOptions) error {
	if opts.Register != "workspace" && opts.Register != "vscode" {
		return nil
	}
	for _, rel := range UniversalBootstrapFiles {
		target, exists, err := scaffoldTargetState(workspace, rel)
		if err != nil {
			return err
		}
		raw, err := b.ReadFile(rel)
		if err != nil {
			return err
		}
		if exists {
			existing, err := os.ReadFile(target)
			if err != nil {
				return err
			}
			if bytes.Equal(existing, raw) {
				continue
			}
			if !opts.Force {
				continue
			}
		}
		if _, err := writeScaffoldFile(workspace, rel, raw, 0o644, opts.Force); err != nil {
			return err
		}
	}
	return nil
}

// ScaffoldWorkspaceSurfaces creates the runnable workspace files owned by gsd install.
func ScaffoldWorkspaceSurfaces(ctx context.Context, workspace, homePath string, opts InstallOptions, selectedPacks []string) error {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return err
	}
	info, err := os.Lstat(workspaceAbs)
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(workspaceAbs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return fmt.Errorf("%w: workspace is not a safe directory", safefs.ErrPathEscape)
	}
	if opts.planned != nil {
		effective, err := verifyEffectiveRuntimeIgnorePathsContext(ctx, workspaceAbs, planRuntimeIgnoreProbePaths(workspaceAbs, opts.planned))
		if err != nil {
			return fmt.Errorf("verify runtime ignore rules before scaffold writes: %w", err)
		}
		if !effective {
			return errors.New("runtime ignore rules are not effective before scaffold writes")
		}
	} else if _, err := EnsureWorkspaceRuntimeIgnoreRulesContext(ctx, workspaceAbs, ""); err != nil {
		return fmt.Errorf("verify runtime ignore rules before scaffold writes: %w", err)
	}
	projectName := filepath.Base(workspaceAbs)
	workspaceRoot := workspaceAbs
	if err := rejectScaffoldControl(projectName, "PROJECT_NAME"); err != nil {
		return err
	}
	if err := rejectScaffoldControl(workspaceRoot, "WORKSPACE_ROOT"); err != nil {
		return err
	}
	b, err := bundle.Open(homePath)
	if err != nil {
		return err
	}
	defer func() { _ = b.Close() }()
	if _, err := PinCheckpointSchemas(workspaceAbs, homePath); err != nil {
		return fmt.Errorf("pin checkpoint schemas: %w", err)
	}
	if err := scaffoldEnvLocal(ctx, workspaceAbs, b, projectName, workspaceRoot, selectedPacks); err != nil {
		return err
	}
	sidecars := selectedSidecarNames(selectedPacks)
	sort.Strings(sidecars)
	if err := scaffoldStartupScripts(workspaceAbs, b, opts, projectName, sidecars); err != nil {
		return err
	}
	if err := scaffoldMCPConfig(workspaceAbs, opts, selectedPacks); err != nil {
		return err
	}
	return seedUniversalBootstrapSurfaces(workspaceAbs, b, opts)
}
