// Package deploy implements the native `gsd install` (alias `gsd deploy`) and `gsd update`
// workflows directly in the Go binary, reading from `gsd-assets.zip` in memory without shell scripts.
package deploy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const (
	packRegistryRelPath = "templates/packs/capability-pack-registry.yaml"
	releaseDownloadBase = "https://github.com/softwaresalt/GSD/releases/latest/download"
)

// Exit codes matching the documented deploy/install contract.
const (
	ExitOK        = 0
	ExitPreflight = 1
	ExitBootstrap = 2
	ExitRegister  = 3
	ExitScaffold  = 4
	ExitVerify    = 5
)

// InstallOptions configures `gsd install` / `gsd deploy`.
type InstallOptions struct {
	Workspace   string
	Preset      string
	Packs       string
	Register    string
	HomePath    string
	Bootstrap   bool
	Interactive bool
	DryRun      bool
	Force       bool
	EmitJSON    bool
	RegisterFn  func(registerTarget, homePath string, stdout, stderr io.Writer) int
	Stdin       io.Reader
}

// PackDetection holds per-pack presence and version detection results.
type PackDetection struct {
	Pack              string `json:"pack"`
	Status            string `json:"status"`
	Version           string `json:"version,omitempty"`
	RecommendedAction string `json:"recommended_action"`
	Selected          string `json:"selected"`
}

// InstallReport holds the structured result of `gsd install`.
type InstallReport struct {
	Workspace     string          `json:"workspace"`
	Preset        string          `json:"preset"`
	Register      string          `json:"register"`
	GSDHome       string          `json:"gsd_home"`
	SelectedPacks []string        `json:"selected_packs"`
	PackChecklist []PackDetection `json:"pack_checklist"`
	ConfigPath    string          `json:"config_path"`
	DryRun        bool            `json:"dry_run"`
	Status        string          `json:"status"`
}

// UpdateOptions configures `gsd update`.
type UpdateOptions struct {
	TargetDir  string
	SourceDir  string
	ReleaseURL string
	Register   string
	DryRun     bool
	EmitJSON   bool
	RegisterFn func(registerTarget, homePath string, stdout, stderr io.Writer) int
}

// UpdateReport holds the structured result of `gsd update`.
type UpdateReport struct {
	TargetDir  string `json:"target_dir"`
	BinaryPath string `json:"binary_path"`
	BundlePath string `json:"bundle_path"`
	Source     string `json:"source"`
	Register   string `json:"register"`
	DryRun     bool   `json:"dry_run"`
	Status     string `json:"status"`
}

var envLineRe = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$`)

// LoadEnvLocal loads unset KEY=VALUE pairs from <workspace>/.env.local if present.
func LoadEnvLocal(workspace string) {
	p := filepath.Join(workspace, ".env.local")
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		m := envLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		val := strings.TrimSpace(m[2])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(name); !exists {
			_ = os.Setenv(name, val)
		}
	}
}

func defaultGSDDir() string {
	if uh, err := os.UserHomeDir(); err == nil && uh != "" {
		return filepath.Join(uh, ".gsd")
	}
	return ".gsd"
}

// ResolveInstallHome resolves the active gsd_home (zip file or directory).
func ResolveInstallHome(explicitHome, workspace string) string {
	if explicitHome != "" {
		if b, err := bundle.Open(explicitHome); err == nil {
			sp := b.SourcePath()
			_ = b.Close()
			return sp
		}
		return explicitHome
	}
	if env := os.Getenv("GSD_HOME"); env != "" {
		if b, err := bundle.Open(env); err == nil {
			sp := b.SourcePath()
			_ = b.Close()
			return sp
		}
		return env
	}
	if h := version.Home(); h != "" {
		if b, err := bundle.Open(h); err == nil {
			sp := b.SourcePath()
			_ = b.Close()
			return sp
		}
	}
	defDir := defaultGSDDir()
	if b, err := bundle.Open(defDir); err == nil {
		sp := b.SourcePath()
		_ = b.Close()
		return sp
	}
	if workspace != "" {
		if b, err := bundle.Open(workspace); err == nil {
			sp := b.SourcePath()
			_ = b.Close()
			return sp
		}
	}
	return ""
}

type registryEntry struct {
	ID              string   `yaml:"id"`
	DefaultInPreset []string `yaml:"default_in_preset"`
}

type registryDoc struct {
	Packs []registryEntry `yaml:"packs"`
}

func loadPackRegistry(homePath string) ([]registryEntry, error) {
	if homePath == "" {
		return nil, fmt.Errorf("empty gsd_home")
	}
	b, err := bundle.Open(homePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.Close() }()
	raw, err := b.ReadFile(packRegistryRelPath)
	if err != nil {
		return nil, err
	}
	var doc registryDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc.Packs, nil
}

func isFoldedCorePack(packID string) bool {
	return verifyworkspace.IsFoldedCorePack(packID)
}

// RegistryPacks returns all pack IDs defined in capability-pack-registry.yaml inside homePath.
func RegistryPacks(homePath string) []string {
	entries, err := loadPackRegistry(homePath)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.ID != "" {
			out = append(out, e.ID)
		}
	}
	return out
}

// PresetDefaultPacks returns the pack IDs whose default_in_preset includes preset.
func PresetDefaultPacks(homePath, preset string) []string {
	entries, err := loadPackRegistry(homePath)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		for _, p := range e.DefaultInPreset {
			if p == preset {
				out = append(out, e.ID)
				break
			}
		}
	}
	return out
}

func isRetiredPack(packID string) bool {
	return packID == "agent-intercom"
}

func detectPack(workspace, packName string) PackDetection {
	exePath, err := exec.LookPath(packName)
	if err != nil || exePath == "" {
		if packName == "kbdb" || packName == "graphtor-docs" {
			cands := []string{
				filepath.Join(workspace, ".kbdb", "bin", "kbdb.exe"),
				filepath.Join(workspace, ".kbdb", "bin", "kbdb"),
			}
			if packName == "graphtor-docs" {
				cands = append(cands,
					filepath.Join(workspace, ".graphtor", "bin", "graphtor-docs.exe"),
					filepath.Join(workspace, ".graphtor", "bin", "graphtor-docs"),
				)
			}
			for _, cand := range cands {
				if info, sErr := os.Stat(cand); sErr == nil && !info.IsDir() {
					exePath = cand
					break
				}
			}
		}
	}
	if exePath == "" {
		return PackDetection{
			Pack:              packName,
			Status:            "absent",
			RecommendedAction: "needs-install (deferred)",
			Selected:          "n/a",
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exePath, "--version")
	out, err := cmd.Output()
	if err == nil && len(out) > 0 {
		firstLine := strings.TrimSpace(strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")[0])
		if firstLine != "" {
			return PackDetection{
				Pack:              packName,
				Status:            "present",
				Version:           firstLine,
				RecommendedAction: "retain-present",
				Selected:          "n/a",
			}
		}
	}
	return PackDetection{
		Pack:              packName,
		Status:            "undetectable",
		RecommendedAction: "unsupported-undetectable",
		Selected:          "n/a",
	}
}

func validatePreset(preset string) bool {
	switch preset {
	case "starter", "standard", "full":
		return true
	default:
		return false
	}
}

func validateRegister(reg string) bool {
	switch reg {
	case "vscode", "copilot-cli", "claude", "codex", "none":
		return true
	default:
		return false
	}
}

// RunInstall executes the six-phase install/deploy flow natively in Go without shell scripts.
func RunInstall(opts InstallOptions, stdout, stderr io.Writer) (*InstallReport, int) {
	if opts.Preset == "" {
		opts.Preset = "full"
	}
	if opts.Register == "" {
		opts.Register = "copilot-cli"
	}
	if opts.Workspace == "" {
		opts.Workspace = "."
	}
	wsAbs, err := filepath.Abs(opts.Workspace)
	if err != nil {
		wsAbs = opts.Workspace
	}

	if !validatePreset(opts.Preset) {
		_, _ = fmt.Fprintf(stderr, "  [FAIL] invalid --preset: %s (expected starter|standard|full)\n", opts.Preset)
		return nil, ExitPreflight
	}
	if !validateRegister(opts.Register) {
		_, _ = fmt.Fprintf(stderr, "  [FAIL] invalid --register: %s (expected vscode|copilot-cli|claude|codex|none)\n", opts.Register)
		return nil, ExitPreflight
	}

	LoadEnvLocal(wsAbs)

	logf := func(format string, a ...any) {
		if !opts.EmitJSON {
			_, _ = fmt.Fprintf(stdout, format, a...)
		}
	}
	warnf := func(format string, a ...any) {
		_, _ = fmt.Fprintf(stderr, "  [WARN] "+format+"\n", a...)
	}
	failf := func(format string, a ...any) {
		_, _ = fmt.Fprintf(stderr, "  [FAIL] "+format+"\n", a...)
	}

	logf("gsd install -- workspace: %s\n", wsAbs)
	if opts.DryRun {
		logf("DRY RUN -- no mutations will be performed.\n")
	}

	// Phase 1: preflight
	logf("== preflight ==\n")
	var hardMissing []string
	if _, err := exec.LookPath("git"); err == nil {
		logf("  [OK]   git present\n")
	} else {
		failf("git missing (required)")
		hardMissing = append(hardMissing, "git")
	}
	if _, err := exec.LookPath("gh"); err == nil {
		logf("  [OK]   gh present\n")
	} else {
		warnf("gh not found (optional; needed for PR automation)")
	}

	var cliTool string
	switch opts.Register {
	case "copilot-cli":
		cliTool = "copilot"
	case "claude":
		cliTool = "claude"
	case "codex":
		cliTool = "codex"
	}
	if cliTool != "" {
		if _, err := exec.LookPath(cliTool); err == nil {
			logf("  [OK]   %s present\n", cliTool)
		} else {
			warnf("%s not found (needed to register the %s environment)", cliTool, opts.Register)
		}
	}

	var detections []PackDetection
	for _, mcp := range []string{"backlogit", "engram", "kbdb"} {
		d := detectPack(wsAbs, mcp)
		detections = append(detections, d)
		switch d.Status {
		case "present":
			logf("  [OK]   %s MCP prereq present (version: %s)\n", mcp, d.Version)
		case "undetectable":
			warnf("%s present but version undetectable (optional pack MCP prereq)", mcp)
		default:
			logf("  [..]   %s not found (optional pack MCP prereq)\n", mcp)
		}
	}
	if len(hardMissing) > 0 {
		failf("Missing hard prerequisites: %s", strings.Join(hardMissing, ", "))
		return nil, ExitPreflight
	}
	logf("  [OK]   preflight passed\n")

	// Phase 1b: checklist
	logf("== checklist (pre-merge-install; report only) ==\n")
	logf("\n  Pre-merge-install checklist (REPORT ONLY -- no install/upgrade is executed):\n")
	logf("  %-16s %-14s %-36s %-24s %-10s\n", "PACK", "DETECTED", "VERSION", "RECOMMENDED-ACTION", "SELECTED")
	var reader *bufio.Reader
	if opts.Interactive && opts.Stdin != nil {
		reader = bufio.NewReader(opts.Stdin)
	}
	for i := range detections {
		d := &detections[i]
		ver := d.Version
		if ver == "" {
			ver = "-"
		}
		if reader != nil {
			defAns := "n"
			if d.Status == "present" {
				defAns = "y"
			}
			logf("  Include %s in install plan? [%s] ", d.Pack, defAns)
			line, _ := reader.ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if ans == "" {
				ans = defAns
			}
			if ans == "y" || ans == "yes" {
				d.Selected = "included"
			} else {
				d.Selected = "excluded"
			}
		}
		logf("  %-16s %-14s %-36s %-24s %-10s\n", d.Pack, d.Status, ver, d.RecommendedAction, d.Selected)
	}
	logf("\n")

	// Phase 2: bootstrap
	logf("== bootstrap ==\n")
	resolvedHome := ResolveInstallHome(opts.HomePath, wsAbs)
	if opts.Bootstrap {
		targetDir := defaultGSDDir()
		if opts.DryRun {
			logf("  [..]   [dry-run] would install two-file package (gsd + %s) to %s\n", bundle.DefaultBundleFilename, targetDir)
			if resolvedHome == "" {
				resolvedHome = filepath.Join(targetDir, bundle.DefaultBundleFilename)
			}
		} else {
			uRep, uCode := RunUpdate(UpdateOptions{
				TargetDir: targetDir,
				SourceDir: resolvedHome,
				Register:  "none",
			}, stdout, stderr)
			if uCode != 0 || uRep == nil {
				failf("bootstrap failed to populate %s", targetDir)
				return nil, ExitBootstrap
			}
			resolvedHome = uRep.BundlePath
			logf("  [OK]   bootstrapped two-file gsd package to %s\n", resolvedHome)
		}
	} else if resolvedHome != "" {
		logf("  [OK]   gsd_home found: %s (reusing; idempotent skip)\n", resolvedHome)
	} else if opts.DryRun {
		resolvedHome = filepath.Join(defaultGSDDir(), bundle.DefaultBundleFilename)
		logf("  [..]   [dry-run] would install two-file gsd bundle to %s (requires --bootstrap on a real run)\n", resolvedHome)
	} else {
		warnf("gsd-assets.zip not found. Place gsd-assets.zip next to gsd, set --home / GSD_HOME, or re-run with --bootstrap.")
		return nil, ExitBootstrap
	}

	// Phase 3: register
	logf("== register ==\n")
	if opts.Register == "none" {
		logf("  [..]   register skipped (--register none)\n")
	} else if opts.DryRun {
		logf("  [..]   [dry-run] would register %s environment from %s\n", opts.Register, resolvedHome)
	} else if opts.RegisterFn != nil {
		regOut := stdout
		if opts.EmitJSON {
			regOut = io.Discard
		}
		if rc := opts.RegisterFn(opts.Register, resolvedHome, regOut, stderr); rc != 0 {
			failf("register failed for %s", opts.Register)
			return nil, ExitRegister
		}
		logf("  [OK]   registered %s environment\n", opts.Register)
	}

	// Phase 4: scaffold
	logf("== scaffold ==\n")
	var selectedPacks []string
	packsTrimmed := strings.TrimSpace(opts.Packs)
	switch packsTrimmed {
	case "":
		selectedPacks = PresetDefaultPacks(resolvedHome, opts.Preset)
		if opts.Preset == "starter" || opts.Preset == "standard" {
			logf("  [..]   %s preset with no explicit packs: no capability packs by default.\n", opts.Preset)
		} else if len(selectedPacks) == 0 {
			warnf("Could not enumerate preset defaults from the registry; writing config with no packs.")
		} else {
			logf("  [OK]   enumerated %d default packs for preset '%s'\n", len(selectedPacks), opts.Preset)
		}
	case "all":
		for _, p := range RegistryPacks(resolvedHome) {
			if !isRetiredPack(p) && !isFoldedCorePack(p) {
				selectedPacks = append(selectedPacks, p)
			}
		}
		if len(selectedPacks) == 0 {
			warnf("Could not enumerate packs from the registry; writing config with no packs.")
		} else {
			logf("  [OK]   enumerated %d packs from registry\n", len(selectedPacks))
		}
	default:
		regPacks := RegistryPacks(resolvedHome)
		regSet := make(map[string]bool, len(regPacks))
		for _, rp := range regPacks {
			regSet[rp] = true
		}
		if len(regPacks) == 0 {
			warnf("registry unavailable; cannot validate --packs entries against it.")
		}
		for _, rawP := range strings.Split(packsTrimmed, ",") {
			p := strings.TrimSpace(rawP)
			if p == "" {
				continue
			}
			if isRetiredPack(p) {
				warnf("RETIRED_PACK: %s ignored", p)
				continue
			}
			if isFoldedCorePack(p) {
				warnf("FOLDED_CORE_PACK: %s is now part of the core harness (ignored as capability pack)", p)
				continue
			}
			if p == "graphtor-docs" {
				warnf("LEGACY_PACK_ALIAS: graphtor-docs is now kbdb; selecting kbdb")
				p = "kbdb"
				if slices.Contains(selectedPacks, p) {
					continue
				}
			}
			if len(regSet) > 0 && !regSet[p] {
				failf("Unknown pack '%s' (not in registry).", p)
				return nil, ExitScaffold
			}
			selectedPacks = append(selectedPacks, p)
		}
	}

	gsdDir := filepath.Join(wsAbs, ".gsd")
	configPath := filepath.Join(gsdDir, "config.yaml")

	var lines []string
	lines = append(lines, `schema_version: "1.3.0"`, fmt.Sprintf("preset: %s", opts.Preset))
	if len(selectedPacks) > 0 {
		lines = append(lines, "capability_packs:")
		for _, p := range selectedPacks {
			lines = append(lines, "  - "+p)
		}
	} else {
		lines = append(lines, "capability_packs: []")
	}
	configBody := strings.Join(lines, "\n") + "\n"

	if opts.DryRun {
		logf("  [..]   [dry-run] would write %s with preset '%s' and %d packs.\n", configPath, opts.Preset, len(selectedPacks))
	} else {
		for _, guard := range []string{gsdDir, configPath} {
			if info, lErr := os.Lstat(guard); lErr == nil {
				if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
					failf("refusing to write: %s is a symlink/reparse point (cwd containment).", guard)
					return nil, ExitScaffold
				}
			}
		}
		if err := os.MkdirAll(gsdDir, 0o755); err != nil {
			failf("failed to create %s: %v", gsdDir, err)
			return nil, ExitScaffold
		}
		writeConfig := true
		if info, sErr := os.Stat(configPath); sErr == nil && !info.IsDir() {
			stamp := time.Now().Format("20060102-150405")
			backup := fmt.Sprintf("%s.%s.bak", configPath, stamp)
			if raw, rErr := os.ReadFile(configPath); rErr == nil {
				_ = os.WriteFile(backup, raw, 0o644)
				logf("  [OK]   backed up existing config to %s\n", backup)
			}
			if !opts.Force {
				warnf("config.yaml exists; not overwriting without --force (backup written). Re-run with --force to replace.")
				writeConfig = false
			}
		}
		if writeConfig {
			if err := os.WriteFile(configPath, []byte(configBody), 0o644); err != nil {
				failf("failed to write %s: %v", configPath, err)
				return nil, ExitScaffold
			}
			logf("  [OK]   wrote %s\n", configPath)
		}
		if _, err := os.Stat(filepath.Join(wsAbs, ".env.local")); err == nil {
			logf("  [..]   .env.local present; left untouched (never clobbered).\n")
		}
	}

	// Phase 5: compose (handoff)
	logf("== compose (handoff) ==\n")
	logf("  [..]   Template composition is an AI-agent reasoning task.\n\n")
	logf("  Next step -- run the harness installer agent:\n")
	logf("    /install-harness preset=%s\n\n", opts.Preset)
	logf("  [..]   The auto-mergeinstall agent will discover the workspace profile, compose templates directly from gsd-assets.zip, resolve variables, and run verification.\n")

	// Phase 6: verify
	logf("== verify ==\n")
	manifestPath := filepath.Join(wsAbs, ".gsd", "harness-manifest.yaml")
	if _, err := os.Stat(manifestPath); err != nil {
		logf("  [..]   no harness manifest yet (composition not run); skipping deterministic verify.\n")
	} else if opts.DryRun {
		logf("  [..]   [dry-run] would run: gsd verify-workspace --workspace %s\n", wsAbs)
	} else {
		rep, err := verifyworkspace.VerifyWorkspaceMap(wsAbs, resolvedHome, "")
		if err != nil {
			failf("verify failed: %v", err)
			return nil, ExitVerify
		}
		blockers, _ := rep["blockers"].([]map[string]any)
		strictBlockers, _ := rep["strict_schema_blockers"].([]map[string]any)
		if len(blockers) > 0 || len(strictBlockers) > 0 {
			failf("verify-workspace reported %d blockers and %d strict schema blockers", len(blockers), len(strictBlockers))
			return nil, ExitVerify
		}
		logf("  [OK]   verify-workspace completed (0 blockers)\n")
	}

	logf("\n  [OK]   gsd install completed. Run '/install-harness preset=%s' to compose the harness.\n", opts.Preset)

	if selectedPacks == nil {
		selectedPacks = []string{}
	}
	report := &InstallReport{
		Workspace:     wsAbs,
		Preset:        opts.Preset,
		Register:      opts.Register,
		GSDHome:       resolvedHome,
		SelectedPacks: selectedPacks,
		PackChecklist: detections,
		ConfigPath:    configPath,
		DryRun:        opts.DryRun,
		Status:        "ok",
	}
	return report, ExitOK
}

func platformReleaseAssetName() string {
	switch runtime.GOOS {
	case "windows":
		return "gsd-windows-amd64.exe"
	case "darwin":
		return "gsd-darwin-arm64"
	default:
		return "gsd-linux-amd64"
	}
}

func platformExecutableName() string {
	if runtime.GOOS == "windows" {
		return "gsd.exe"
	}
	return "gsd"
}

func copyFile(src, dst string, mode os.FileMode) error {
	srcAbs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dstAbs, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if strings.EqualFold(srcAbs, dstAbs) {
		return nil
	}
	raw, err := os.ReadFile(srcAbs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dstAbs, raw, mode)
}

func downloadFile(url, dst string, mode os.FileMode) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

// RunUpdate installs or updates the two-file (`gsd` + `gsd-assets.zip`) package in TargetDir.
func RunUpdate(opts UpdateOptions, stdout, stderr io.Writer) (*UpdateReport, int) {
	targetDir := opts.TargetDir
	if targetDir == "" {
		targetDir = defaultGSDDir()
	}
	targetAbs, err := filepath.Abs(targetDir)
	if err != nil {
		targetAbs = targetDir
	}
	if opts.Register == "" {
		opts.Register = "copilot-cli"
	}
	if !validateRegister(opts.Register) {
		_, _ = fmt.Fprintf(stderr, "Invalid --register: %s\n", opts.Register)
		return nil, 2
	}

	targetExe := filepath.Join(targetAbs, platformExecutableName())
	targetZip := filepath.Join(targetAbs, bundle.DefaultBundleFilename)
	baseURL := opts.ReleaseURL
	if baseURL == "" {
		baseURL = releaseDownloadBase
	}

	srcDesc := opts.SourceDir
	if srcDesc == "" {
		srcDesc = version.Home()
	}

	if opts.DryRun {
		if !opts.EmitJSON {
			_, _ = fmt.Fprintf(stdout, "[dry-run] would update %s and %s in %s\n", targetExe, targetZip, targetAbs)
		}
		return &UpdateReport{
			TargetDir:  targetAbs,
			BinaryPath: targetExe,
			BundlePath: targetZip,
			Source:     srcDesc,
			Register:   opts.Register,
			DryRun:     true,
			Status:     "dry-run",
		}, 0
	}

	if err := os.MkdirAll(targetAbs, 0o755); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error creating %s: %v\n", targetAbs, err)
		return nil, 1
	}

	// 1. Update or build gsd-assets.zip
	var bundleUpdated bool
	if opts.SourceDir != "" {
		if bundle.IsZipPath(opts.SourceDir) {
			if err := copyFile(opts.SourceDir, targetZip, 0o644); err != nil {
				_, _ = fmt.Fprintf(stderr, "Error copying bundle %s: %v\n", opts.SourceDir, err)
				return nil, 1
			}
			bundleUpdated = true
			srcDesc = opts.SourceDir
		} else if z := bundle.ResolveArchiveInDir(opts.SourceDir); z != "" {
			if err := copyFile(z, targetZip, 0o644); err != nil {
				_, _ = fmt.Fprintf(stderr, "Error copying bundle %s: %v\n", z, err)
				return nil, 1
			}
			bundleUpdated = true
			srcDesc = z
		} else if _, err := os.Stat(filepath.Join(opts.SourceDir, "templates")); err == nil {
			if _, err := bundle.BuildZip(opts.SourceDir, targetZip); err != nil {
				_, _ = fmt.Fprintf(stderr, "Error building bundle from %s: %v\n", opts.SourceDir, err)
				return nil, 1
			}
			bundleUpdated = true
			srcDesc = opts.SourceDir
		}
	}

	if !bundleUpdated && opts.ReleaseURL == "" {
		home := version.Home()
		if bundle.IsZipPath(home) {
			if err := copyFile(home, targetZip, 0o644); err == nil {
				bundleUpdated = true
				srcDesc = home
			}
		} else if _, err := os.Stat(filepath.Join(home, "templates")); err == nil {
			if _, err := bundle.BuildZip(home, targetZip); err == nil {
				bundleUpdated = true
				srcDesc = home
			}
		}
	}

	if !bundleUpdated {
		zipURL := strings.TrimRight(baseURL, "/") + "/" + bundle.DefaultBundleFilename
		if err := downloadFile(zipURL, targetZip, 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error downloading %s: %v\n", zipURL, err)
			return nil, 1
		}
		srcDesc = zipURL
	}

	// 2. Update or copy the gsd executable
	exeUpdated := false
	if opts.ReleaseURL == "" {
		if selfExe, err := os.Executable(); err == nil {
			if copyErr := copyFile(selfExe, targetExe, 0o755); copyErr == nil {
				exeUpdated = true
			}
		}
	}
	if !exeUpdated {
		binURL := strings.TrimRight(baseURL, "/") + "/" + platformReleaseAssetName()
		if err := downloadFile(binURL, targetExe, 0o755); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error downloading %s: %v\n", binURL, err)
			return nil, 1
		}
	}

	if !opts.EmitJSON {
		_, _ = fmt.Fprintf(stdout, "Installed two-file GSD package in %s:\n  Executable: %s\n  Assets Zip: %s\n", targetAbs, targetExe, targetZip)
	}

	if opts.Register != "none" && opts.RegisterFn != nil {
		regOut := stdout
		if opts.EmitJSON {
			regOut = io.Discard
		}
		if rc := opts.RegisterFn(opts.Register, targetZip, regOut, stderr); rc != 0 {
			_, _ = fmt.Fprintf(stderr, "Error registering %s environment\n", opts.Register)
			return nil, 1
		}
	}

	return &UpdateReport{
		TargetDir:  targetAbs,
		BinaryPath: targetExe,
		BundlePath: targetZip,
		Source:     srcDesc,
		Register:   opts.Register,
		DryRun:     false,
		Status:     "ok",
	}, 0
}
