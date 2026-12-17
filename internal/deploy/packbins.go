package deploy

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/ops"
)

// RuntimeDistribution describes how a capability-pack executable is published.
type RuntimeDistribution struct {
	Repo                    string              `yaml:"repo" json:"repo"`
	BinaryName              string              `yaml:"binary_name" json:"binary_name"`
	MinSupportedVersion     string              `yaml:"min_supported_version" json:"min_supported_version"`
	BaselineTag             string              `yaml:"baseline_tag" json:"baseline_tag"`
	ArchiveFormat           string              `yaml:"archive_format" json:"archive_format"`
	ArchiveBinaryCandidates []string            `yaml:"archive_binary_candidates,omitempty" json:"archive_binary_candidates,omitempty"`
	AssetPatterns           map[string][]string `yaml:"asset_patterns" json:"asset_patterns"`
	BaselineSHA256          map[string]string   `yaml:"baseline_sha256" json:"baseline_sha256"`
}

// ProvisionedBinaryReport describes the final disposition of a selected pack binary.
type ProvisionedBinaryReport struct {
	Pack            string `json:"pack"`
	BinaryPath      string `json:"binary_path,omitempty"`
	Version         string `json:"version,omitempty"`
	Action          string `json:"action"`
	Source          string `json:"source,omitempty"`
	RestartRequired bool   `json:"restart_required,omitempty"`
}

func compiledPackRegistry() []registryEntry {
	return []registryEntry{
		{
			ID:              "agent-engram",
			Title:           "Agent Engram",
			Purpose:         "Engram-first indexed search, code graph lookup, and workspace context retrieval",
			PrimitiveImpact: []int{1, 4, 6, 9},
			EligibilitySignals: []string{
				".engram/config.toml, .engram/registry.yaml, or .engram/code-graph/ exists",
				".mcp.json (workspace root) or legacy editor settings reference agent-engram, engram, or engram tool names",
				"existing docs describe Engram-first search, workspace binding, or .engram/ persistence",
			},
			OverlayInstruction: "templates/instructions/agent-engram.instructions.md.tmpl",
			MCPRequirements:    []string{"engram"},
			DefaultInPreset:    []string{"full"},
			RetrievalEnforced:  true,
			RuntimeDistribution: &RuntimeDistribution{
				Repo:                    "softwaresalt/agent-engram",
				BinaryName:              "engram",
				MinSupportedVersion:     "0.3.0-rc.1",
				BaselineTag:             "v0.3.0-rc.1",
				ArchiveFormat:           "tar.gz",
				ArchiveBinaryCandidates: []string{"engram"},
				AssetPatterns: map[string][]string{
					"darwin/arm64":  {"engram-{tag}-aarch64-apple-darwin.tar.gz"},
					"linux/amd64":   {"engram-{tag}-x86_64-unknown-linux-gnu.tar.gz"},
					"windows/amd64": {"engram-{tag}-x86_64-pc-windows-msvc.zip"},
				},
				BaselineSHA256: map[string]string{
					"aarch64-apple-darwin.tar.gz":     "03805de09126c86b0f433ecbc57e207473b3ac1699cbfc7ceddd2e9b1748a817",
					"x86_64-pc-windows-msvc.zip":      "324bc50060646c8eaba2097b2e5019807c19b8ef3d37fe4e0581de9b04357710",
					"x86_64-unknown-linux-gnu.tar.gz": "ea6cf5fd16a7a265afa12d6b5ac9992d58f9fd772d1243ec1afc5915188730fb",
				},
			},
		},
		{
			ID:              "backlogit",
			Title:           "Backlogit",
			Purpose:         "backlogit-native query, queue, dependencies, memory, checkpoints, traceability, and source-artifact lifecycle guidance",
			PrimitiveImpact: []int{1, 2, 4, 7, 8, 9},
			EligibilitySignals: []string{
				".backlogit/ directory with config.yaml exists at the workspace root",
				"backlogit binary is present on PATH",
				"go.mod or existing docs reference backlogit-native backlog workflows",
			},
			OverlayInstruction:  "templates/instructions/backlogit.instructions.md.tmpl",
			MCPRequirements:     []string{"backlogit"},
			DefaultInPreset:     []string{"full"},
			RuntimeDistribution: compiledBacklogitDistribution(),
		},
		{
			ID:              "kbdb",
			Title:           "KBDB",
			Purpose:         "Indexed local documentation search and semantic retrieval via kbdb MCP server",
			PrimitiveImpact: []int{1, 6, 9},
			EligibilitySignals: []string{
				".kbdb/ directory exists at the workspace root",
				".kbdb/config/sources.yaml or .kbdb/config/ directory exists",
				".mcp.json (workspace root) or legacy editor settings reference kbdb or kbdb MCP tool names",
				"kbdb binary is present on PATH or at .kbdb/bin/",
			},
			OverlayInstruction: "templates/instructions/kbdb.instructions.md.tmpl",
			MCPRequirements:    []string{"kbdb"},
			DefaultInPreset:    []string{"full"},
			RetrievalEnforced:  true,
			RuntimeDistribution: &RuntimeDistribution{
				Repo:                    "softwaresalt/kbdb",
				BinaryName:              "kbdb",
				MinSupportedVersion:     "0.3.1",
				BaselineTag:             "v0.3.1",
				ArchiveFormat:           "tar.gz",
				ArchiveBinaryCandidates: []string{"kbdb", "graphtor-docs"},
				AssetPatterns: map[string][]string{
					"darwin/amd64":  {"kbdb-{tag}-x86_64-apple-darwin.*", "graphtor-docs-{tag}-x86_64-apple-darwin.*"},
					"darwin/arm64":  {"kbdb-{tag}-aarch64-apple-darwin.*", "graphtor-docs-{tag}-aarch64-apple-darwin.*"},
					"windows/amd64": {"kbdb-{tag}-x86_64-pc-windows-msvc.*", "graphtor-docs-{tag}-x86_64-pc-windows-msvc.*"},
					"linux/amd64":   {"kbdb-{tag}-x86_64-unknown-linux-gnu.*", "graphtor-docs-{tag}-x86_64-unknown-linux-gnu.*"},
				},
				BaselineSHA256: map[string]string{
					"aarch64-apple-darwin.tar.gz":     "2388161ae8359c50dc5ae1a9010dbfed7ad7d31e15889543ac94083d745b0eaf",
					"x86_64-apple-darwin.tar.gz":      "c635a628bc4a3c19c96e9feaa050326ea3f9154a768482d48f3674036dbb4a12",
					"x86_64-pc-windows-msvc.zip":      "d7105b24d8b0817faae6f9a5f3926d11de99527fdbde4d603a338d06266b946f",
					"x86_64-unknown-linux-gnu.tar.gz": "08701d61e3cce1f63ac2eef64446c1095b8b4746b3078bc331d9060fc1c97267",
				},
			},
		},
		{
			ID:                 "testdrive",
			Title:              "Testdrive",
			Purpose:            "Optional workspace-contained post-build runtime validator",
			PrimitiveImpact:    []int{7, 10},
			EligibilitySignals: []string{".bin/testdrive or .bin/testdrive.exe exists"},
			OverlayInstruction: "",
			MCPRequirements:    []string{},
			DefaultInPreset:    []string{},
		},
	}
}

func compiledBacklogitDistribution() *RuntimeDistribution {
	return &RuntimeDistribution{
		Repo:                "softwaresalt/backlogit",
		BinaryName:          "backlogit",
		MinSupportedVersion: backlogexec.CloseVersion,
		BaselineTag:         "v" + backlogexec.CloseVersion,
		ArchiveFormat:       "raw",
		AssetPatterns: map[string][]string{
			"darwin/amd64":  {"backlogit-darwin-amd64"},
			"darwin/arm64":  {"backlogit-darwin-arm64"},
			"linux/amd64":   {"backlogit-linux-amd64"},
			"linux/arm64":   {"backlogit-linux-arm64"},
			"windows/amd64": {"backlogit-windows-amd64.exe"},
			"windows/arm64": {"backlogit-windows-arm64.exe"},
		},
		BaselineSHA256: map[string]string{
			"backlogit-darwin-amd64":      "bdd5503fa5ed320f703938118b1d84a74cc0049aa44d8195bee942f631150bab",
			"backlogit-darwin-arm64":      "e2de482fe4e2bd88d50a41a397221ef1eee0edc84b9d4e8a0936b95baf31a5e8",
			"backlogit-linux-amd64":       "b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9",
			"backlogit-linux-arm64":       "48a36e172c3aaa907a870ce912fd846d0ac16bb0d157eaa5073667743a659878",
			"backlogit-windows-amd64.exe": "62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0",
			"backlogit-windows-arm64.exe": "b340d59f0d188daa67d1370979154d36c7f5dbaf35a1b48cbdd3700a1f133209",
		},
	}
}

func effectivePackDistribution(packID string, dist *RuntimeDistribution, skip bool) (*RuntimeDistribution, error) {
	if packID != "backlogit" {
		return dist, nil
	}
	certified := compiledBacklogitDistribution()
	if skip {
		// The opt-out still needs safe lookup, not the acquisition catalog.
		return certified, nil
	}
	if dist == nil || dist.Repo != certified.Repo || dist.BinaryName != certified.BinaryName ||
		dist.BaselineTag != certified.BaselineTag || dist.ArchiveFormat != certified.ArchiveFormat {
		return nil, fmt.Errorf("Backlogit distribution must use %s@%s and the published %s binary", certified.Repo, certified.BaselineTag, certified.BinaryName)
	}
	// Compatible registry identities cannot replace the sealed platform/digest catalog.
	return certified, nil
}

func packRegistryForExecution(opts InstallOptions, selectedPacks []string) ([]registryEntry, error) {
	if opts.planned == nil {
		return loadPackRegistry(opts.HomePath)
	}
	entries := make([]registryEntry, 0, len(selectedPacks))
	for _, selected := range selectedPacks {
		packID := strings.TrimSpace(selected)
		if packID == "graphtor-docs" {
			packID = "kbdb"
		}
		dist, ok := opts.planned.RuntimeDistribution[packID]
		entry := registryEntry{ID: packID}
		if ok {
			frozen := cloneRuntimeDistribution(dist)
			entry.RuntimeDistribution = &frozen
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// ProvisionSelectedPackBinaries verifies or installs selected capability-pack executables under <workspace>/.bin.
func ProvisionSelectedPackBinaries(ctx context.Context, workspace string, opts InstallOptions, selectedPacks []string) ([]ProvisionedBinaryReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Lstat(workspaceAbs); statErr != nil || backlogroot.IsSymlinkOrReparsePoint(workspaceAbs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: workspace %s is not a safe directory", ops.ErrPathEscape, workspaceAbs)
	}
	if opts.planned != nil {
		effective, err := verifyEffectiveRuntimeIgnorePathsContext(ctx, workspaceAbs, planRuntimeIgnoreProbePaths(workspaceAbs, opts.planned))
		if err != nil {
			return nil, fmt.Errorf("verify runtime ignore rules before pack provisioning: %w", err)
		}
		if !effective {
			return nil, errors.New("runtime ignore rules are not effective before pack provisioning")
		}
	} else if _, err := EnsureWorkspaceRuntimeIgnoreRulesContext(ctx, workspaceAbs, ""); err != nil {
		return nil, fmt.Errorf("verify runtime ignore rules before pack provisioning: %w", err)
	}
	entries, err := packRegistryForExecution(opts, selectedPacks)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]registryEntry, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	binDir, err := ops.ResolveContainedPath(workspaceAbs, ".bin")
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Lstat(binDir); statErr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(binDir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return nil, fmt.Errorf("%w: %s is not a safe directory", ops.ErrPathEscape, binDir)
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return nil, statErr
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return nil, err
	}
	releaseLock, err := AcquireRuntimeActivationLock(binDir)
	if err != nil {
		return nil, err
	}
	defer releaseLock()
	if err := RecoverInterruptedActivation(binDir); err != nil {
		return nil, err
	}
	stagingRoot, err := ensureSafeStagingRoot(binDir)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var reports []ProvisionedBinaryReport
	for _, selected := range selectedPacks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		packID := strings.TrimSpace(selected)
		if packID == "graphtor-docs" {
			packID = "kbdb"
		}
		if packID == "" || seen[packID] {
			continue
		}
		seen[packID] = true
		entry, ok := byID[packID]
		if !ok {
			return nil, fmt.Errorf("selected capability pack %q is not in the runtime registry", selected)
		}
		dist, err := effectivePackDistribution(packID, entry.RuntimeDistribution, opts.SkipPackBinaries)
		if err != nil {
			return nil, err
		}
		if dist == nil {
			reports = append(reports, ProvisionedBinaryReport{Pack: packID, Action: "no-runtime-distribution"})
			continue
		}
		presentPath, present, probeErr := findContainedPackBinaryContext(ctx, workspaceAbs, dist)
		if probeErr != nil {
			return nil, fmt.Errorf("probe %s binary: %w", packID, probeErr)
		}
		if packID == "backlogit" && opts.SkipPackBinaries {
			reports = append(reports, ProvisionedBinaryReport{
				Pack: packID, BinaryPath: presentPath, Action: "skip-pack-binaries",
			})
			continue
		}
		var installedVersion string
		if present {
			if err := ValidateExecutableHeader(presentPath, runtime.GOOS); err != nil {
				return nil, fmt.Errorf("validate present %s executable %s: %w", packID, presentPath, err)
			}
			var commit string
			if packID == "backlogit" && backlogexec.CloseBaselineSupported() {
				installedVersion, commit, err = probeInstalledBacklogit(ctx, workspaceAbs, presentPath)
			} else {
				installedVersion, err = probePackBinaryVersion(ctx, workspaceAbs, presentPath)
			}
			if err != nil {
				return nil, fmt.Errorf("probe %s %s: %w", packID, presentPath, err)
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			minVersion := dist.MinSupportedVersion
			if packID == "backlogit" {
				minVersion = backlogexec.CloseVersion
				if !bundle.IsValidSemver(installedVersion) {
					return nil, fmt.Errorf("installed Backlogit reported invalid version %q", installedVersion)
				}
				comparison := bundle.CompareSemver(installedVersion, minVersion)
				if comparison > 0 {
					return nil, fmt.Errorf(
						"refusing to downgrade present Backlogit %s to certified baseline %s",
						installedVersion, minVersion,
					)
				}
				if comparison == 0 && backlogexec.CloseBaselineSupported() {
					if err := backlogexec.VerifyCloseBaseline(installedVersion, commit); err != nil {
						return nil, fmt.Errorf("installed Backlogit is not certified for close: %w", err)
					}
				}
			}
			if bundle.CompareSemver(installedVersion, minVersion) >= 0 {
				target := filepath.Join(binDir, platformPackExecutableName(dist.BinaryName))
				if filepath.Clean(target) != filepath.Clean(presentPath) {
					if err := ValidateExecutableHeader(presentPath, runtime.GOOS); err != nil {
						return nil, fmt.Errorf("validate retained %s executable %s: %w", packID, presentPath, err)
					}
					adoptDir := filepath.Join(stagingRoot, fmt.Sprintf("adopt-%s-%d", packID, time.Now().UnixNano()))
					if err := os.MkdirAll(adoptDir, 0o755); err != nil {
						return nil, err
					}
					staged := filepath.Join(adoptDir, platformPackExecutableName(dist.BinaryName))
					if err := copyFile(presentPath, staged, 0o755); err != nil {
						_ = os.RemoveAll(adoptDir)
						return nil, err
					}
					if err := ctx.Err(); err != nil {
						_ = os.RemoveAll(adoptDir)
						return nil, err
					}
					replaced, activateErr := ActivateSidecarBinaryLocked(binDir, dist.BinaryName, staged)
					_ = os.RemoveAll(adoptDir)
					if activateErr != nil {
						return nil, activateErr
					}
					reports = append(reports, ProvisionedBinaryReport{
						Pack: packID, BinaryPath: target, Version: installedVersion,
						Action: "adopt-retained", RestartRequired: replaced,
					})
					continue
				}
				reports = append(reports, ProvisionedBinaryReport{
					Pack: packID, BinaryPath: presentPath, Version: installedVersion, Action: "retain-present",
				})
				continue
			}
		}
		if opts.SkipPackBinaries {
			reports = append(reports, ProvisionedBinaryReport{
				Pack: packID, BinaryPath: presentPath, Version: installedVersion, Action: "skip-pack-binaries",
			})
			continue
		}
		if opts.Offline {
			return nil, fmt.Errorf("offline capability-pack acquisition refused for %s (minimum %s, installed %q)", packID, dist.MinSupportedVersion, installedVersion)
		}
		stageDir := filepath.Join(stagingRoot, fmt.Sprintf("pack-%s-%d", packID, time.Now().UnixNano()))
		if err := os.MkdirAll(stageDir, 0o755); err != nil {
			return nil, err
		}
		report, provisionErr := provisionPackBinary(ctx, workspaceAbs, binDir, stageDir, opts, dist, packID, presentPath, installedVersion)
		_ = os.RemoveAll(stageDir)
		if provisionErr != nil {
			return nil, provisionErr
		}
		reports = append(reports, report)
	}
	return reports, nil
}

type packReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

type packRelease struct {
	TagName    string             `json:"tag_name"`
	Prerelease bool               `json:"prerelease"`
	Assets     []packReleaseAsset `json:"assets"`
}

var installedPackVersionRE = regexp.MustCompile(`v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?`)

func platformPackExecutableName(binaryName string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(binaryName), ".exe") {
		return binaryName + ".exe"
	}
	return binaryName
}

func candidatePackPaths(dist *RuntimeDistribution) []string {
	name := platformPackExecutableName(dist.BinaryName)
	var alternate string
	if runtime.GOOS == "windows" {
		alternate = dist.BinaryName
	} else {
		alternate = dist.BinaryName + ".exe"
	}
	out := []string{filepath.Join(".bin", name), filepath.Join(".bin", alternate)}
	if dist.BinaryName == "kbdb" {
		out = append(out, filepath.Join(".kbdb", "bin", name), filepath.Join(".kbdb", "bin", alternate))
	}
	return out
}

func safePackCandidate(workspace, rel string) (string, bool, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", false, err
	}
	rootInfo, err := os.Lstat(workspaceAbs)
	if err != nil {
		return "", false, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(workspaceAbs) ||
		rootInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !rootInfo.IsDir() {
		return "", false, fmt.Errorf("%w: pack probe workspace %s is not a safe directory", ops.ErrPathEscape, workspaceAbs)
	}
	candidate, err := ops.ResolveContainedPath(workspaceAbs, rel)
	if err != nil {
		return "", false, err
	}
	parts := strings.FieldsFunc(filepath.Clean(rel), func(r rune) bool {
		return r == '/' || r == '\\'
	})
	current := workspaceAbs
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, fs.ErrNotExist) {
			return "", false, nil
		}
		if statErr != nil {
			return "", false, statErr
		}
		if backlogroot.IsSymlinkOrReparsePoint(current) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return "", false, fmt.Errorf("%w: pack probe path %s traverses a symlink or reparse point", ops.ErrPathEscape, rel)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return "", false, fmt.Errorf("%w: pack probe ancestor %s is not a directory", ops.ErrPathEscape, current)
		}
		if i == len(parts)-1 && !info.Mode().IsRegular() {
			return "", false, fmt.Errorf("%w: pack binary %s is not a regular file", ops.ErrPathEscape, rel)
		}
	}
	return candidate, true, nil
}

func gitTracksPackCandidate(ctx context.Context, workspace, rel string) (bool, error) {
	env := append(ChildGitEnv(), "LC_ALL=C")
	spec := ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "rev-parse", "--is-inside-work-tree"},
		Dir:            workspace,
		Env:            env,
		WorkspaceRoot:  workspace,
		MaxOutputBytes: 1 << 20,
	}
	repo, err := ops.ExecFixedArgv(ctx, spec)
	if err != nil {
		return false, err
	}
	if repo.ExitCode == 128 && strings.HasPrefix(string(repo.Stderr), "fatal: not a git repository") {
		// A broken local repository marker can produce the same diagnostic.
		if _, err := os.Lstat(filepath.Join(workspace, ".git")); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		} else if err != nil {
			return false, fmt.Errorf("inspect workspace repository marker: %w", err)
		}
	}
	if repo.ExitCode != 0 || strings.TrimSpace(string(repo.Stdout)) != "true" {
		return false, fmt.Errorf("git rev-parse could not verify workspace work tree for %s (exit %d): %s", rel, repo.ExitCode, strings.TrimSpace(string(repo.Stderr)))
	}

	want := filepath.ToSlash(rel)
	pathspec := ":(literal)" + want
	if runtime.GOOS == "windows" {
		pathspec = ":(icase,literal)" + want
	}
	spec.Argv = []string{"git", "ls-files", "-z", "--", pathspec}
	result, err := ops.ExecFixedArgv(ctx, spec)
	if err != nil {
		return false, err
	}
	if result.ExitCode != 0 {
		return false, fmt.Errorf("git ls-files could not verify %s is untracked (exit %d): %s", rel, result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	for _, tracked := range strings.Split(string(result.Stdout), "\x00") {
		if tracked == want || (runtime.GOOS == "windows" && strings.EqualFold(tracked, want)) {
			return true, nil
		}
	}
	return false, nil
}

func findContainedPackBinary(workspace string, dist *RuntimeDistribution) (string, bool, error) {
	return findContainedPackBinaryContext(context.Background(), workspace, dist)
}

func findContainedPackBinaryContext(ctx context.Context, workspace string, dist *RuntimeDistribution) (string, bool, error) {
	for _, rel := range candidatePackPaths(dist) {
		candidate, found, err := safePackCandidate(workspace, rel)
		if err != nil {
			return "", false, err
		}
		if !found {
			continue
		}
		tracked, err := gitTracksPackCandidate(ctx, workspace, rel)
		if err != nil {
			return "", false, err
		}
		if tracked {
			return "", false, fmt.Errorf("tracked-binary refused: %s", rel)
		}
		return candidate, true, nil
	}
	return "", false, nil
}

func inspectContainedPackBinary(workspace string, dist *RuntimeDistribution) (string, bool, error) {
	return findContainedPackBinary(workspace, dist)
}

func allowlistedEnvironment(allow map[string]bool) []string {
	env := make([]string, 0, len(allow))
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if allow[strings.ToUpper(name)] {
			env = append(env, item)
		}
	}
	return env
}

func packProbeEnvironment() []string {
	return allowlistedEnvironment(map[string]bool{
		"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "WINDIR": true,
		"COMSPEC": true, "TEMP": true, "TMP": true, "LANG": true, "LC_ALL": true, "OS": true,
	})
}

func probePackBinaryVersion(ctx context.Context, workspace, binaryPath string) (string, error) {
	result, err := runPackVersionProbe(ctx, workspace, binaryPath, "--version")
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("--version exited %d: %s", result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	combined := append(append([]byte(nil), result.Stdout...), result.Stderr...)
	match := installedPackVersionRE.FindString(string(combined))
	if match == "" {
		return "", errors.New("pack --version output did not contain a SemVer")
	}
	return bundle.NormalizeSemver(match), nil
}

func probeInstalledBacklogit(ctx context.Context, workspace, binaryPath string) (string, string, error) {
	result, err := runPackVersionProbe(ctx, workspace, binaryPath, "version", "--no-update-check", "--format", "json")
	if err != nil {
		return "", "", err
	}
	if result.ExitCode != 0 {
		// Older releases only provide --version. Without a build identity they
		// may be upgraded, but cannot pass certified retention.
		version, err := probePackBinaryVersion(ctx, workspace, binaryPath)
		if err != nil {
			return "", "", fmt.Errorf("Backlogit identity exited %d and legacy version probe failed: %w", result.ExitCode, err)
		}
		return version, "", nil
	}
	var identity struct {
		Version string `json:"version"`
		Current string `json:"current"`
		Commit  string `json:"commit"`
	}
	if err := json.Unmarshal(result.Stdout, &identity); err != nil {
		return "", "", fmt.Errorf("decode Backlogit identity: %w", err)
	}
	version := strings.TrimSpace(identity.Version)
	if version == "" {
		version = strings.TrimSpace(identity.Current)
	}
	return version, strings.TrimSpace(identity.Commit), nil
}

func runPackVersionProbe(ctx context.Context, workspace, binaryPath string, args ...string) (ops.ExecResult, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return ops.ExecFixedArgv(probeCtx, ops.ExecSpec{
		Allowlist:      []string{binaryPath},
		Argv:           append([]string{binaryPath}, args...),
		Dir:            workspace,
		Env:            packProbeEnvironment(),
		WorkspaceRoot:  workspace,
		MaxOutputBytes: 1 << 20,
	})
}

func packAPIBase(opts InstallOptions, repo string) string {
	base := strings.TrimRight(strings.TrimSpace(opts.PackReleaseBaseURL), "/")
	if base == "" {
		return "https://api.github.com/repos/" + repo + "/releases"
	}
	if strings.Contains(base, "{repo}") {
		return strings.ReplaceAll(base, "{repo}", repo) + "/releases"
	}
	return base + "/repos/" + repo + "/releases"
}

func packDownloadBase(opts InstallOptions, repo string) string {
	base := strings.TrimRight(strings.TrimSpace(opts.PackReleaseBaseURL), "/")
	if base == "" {
		return "https://github.com/" + repo + "/releases/download"
	}
	if strings.Contains(base, "{repo}") {
		return strings.ReplaceAll(base, "{repo}", repo) + "/releases/download"
	}
	return base + "/repos/" + repo + "/releases/download"
}

func packRequestToken(rawURL string, opts InstallOptions) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Scheme, "https") && strings.EqualFold(u.Host, "api.github.com") {
		if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
			return token
		}
		return strings.TrimSpace(os.Getenv("GH_TOKEN"))
	}
	if isLoopbackHost(u.Hostname()) {
		return strings.TrimSpace(opts.PackAuthToken)
	}
	return ""
}

func packRequest(ctx context.Context, rawURL string, opts InstallOptions) (*http.Response, error) {
	initial, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if err := validateDownloadRedirectURL(initial, nil); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := packRequestToken(rawURL, opts); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if err := validateDownloadRedirectURL(next.URL, via); err != nil {
				return err
			}
			if !strings.EqualFold(next.URL.Scheme, initial.Scheme) || !strings.EqualFold(next.URL.Host, initial.Host) {
				next.Header.Del("Authorization")
			}
			return nil
		},
	}
	return client.Do(req)
}

func readPackJSON(ctx context.Context, rawURL string, opts InstallOptions, out any) (int, error) {
	resp, err := packRequest(ctx, rawURL, opts)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return resp.StatusCode, err
	}
	if len(raw) > 4<<20 {
		return resp.StatusCode, errors.New("release API response exceeds 4 MiB")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

func releaseQualifies(release packRelease, minVersion string) bool {
	version := bundle.NormalizeSemver(release.TagName)
	return bundle.IsValidSemver(version) && bundle.CompareSemver(version, minVersion) >= 0
}

func choosePackRelease(releases []packRelease, minVersion string) (packRelease, bool) {
	stable, prerelease := make([]packRelease, 0, len(releases)), make([]packRelease, 0, len(releases))
	for _, release := range releases {
		if !releaseQualifies(release, minVersion) {
			continue
		}
		version := bundle.NormalizeSemver(release.TagName)
		if !release.Prerelease && !strings.Contains(version, "-") {
			stable = append(stable, release)
		} else {
			prerelease = append(prerelease, release)
		}
	}
	for _, candidate := range [][]packRelease{stable, prerelease} {
		sort.Slice(candidate, func(i, j int) bool {
			return bundle.CompareSemver(bundle.NormalizeSemver(candidate[i].TagName), bundle.NormalizeSemver(candidate[j].TagName)) > 0
		})
		if len(candidate) > 0 {
			return candidate[0], true
		}
	}
	return packRelease{}, false
}

func synthesizePackRelease(opts InstallOptions, dist *RuntimeDistribution) packRelease {
	key := runtime.GOOS + "/" + runtime.GOARCH
	release := packRelease{TagName: dist.BaselineTag}
	extension := "tar.gz"
	if runtime.GOOS == "windows" || dist.ArchiveFormat == "zip" {
		extension = "zip"
	}
	assetBase := packDownloadBase(opts, dist.Repo) + "/" + dist.BaselineTag
	seen := make(map[string]bool)
	for _, pattern := range dist.AssetPatterns[key] {
		name := strings.ReplaceAll(pattern, "{tag}", dist.BaselineTag)
		name = strings.ReplaceAll(name, ".*", "."+extension)
		name = strings.ReplaceAll(name, "*", extension)
		name = path.Clean(name)
		if name == "." || strings.ContainsAny(name, `/\:`) || seen[name] {
			continue
		}
		seen[name] = true
		release.Assets = append(release.Assets, packReleaseAsset{
			Name:               name,
			BrowserDownloadURL: assetBase + "/" + name,
		})
	}
	return release
}

func resolvePackRelease(ctx context.Context, opts InstallOptions, dist *RuntimeDistribution) (packRelease, bool, error) {
	pinnedBacklogit := dist.Repo == "softwaresalt/backlogit" && dist.BinaryName == "backlogit"
	if pinnedBacklogit && dist.BaselineTag != "v"+backlogexec.CloseVersion {
		return packRelease{}, false, fmt.Errorf("Backlogit release must be pinned to v%s; registry specifies %q", backlogexec.CloseVersion, dist.BaselineTag)
	}
	releasesURL := packAPIBase(opts, dist.Repo)
	var releases []packRelease
	status, err := readPackJSON(ctx, releasesURL, opts, &releases)
	if err != nil {
		return packRelease{}, false, err
	}
	defaultOrigin := strings.TrimSpace(opts.PackReleaseBaseURL) == ""
	if pinnedBacklogit {
		if status == http.StatusOK {
			for _, release := range releases {
				if release.TagName == dist.BaselineTag && !release.Prerelease && len(release.Assets) > 0 {
					return release, defaultOrigin, nil
				}
			}
		}
		if status == http.StatusForbidden || status == http.StatusTooManyRequests {
			var baseline packRelease
			tagStatus, tagErr := readPackJSON(ctx, releasesURL+"/tags/"+url.PathEscape(dist.BaselineTag), opts, &baseline)
			if tagErr == nil && tagStatus == http.StatusOK && baseline.TagName == dist.BaselineTag && !baseline.Prerelease && len(baseline.Assets) > 0 {
				return baseline, defaultOrigin, nil
			}
		}
		return synthesizePackRelease(opts, dist), defaultOrigin, nil
	}
	if status == http.StatusOK {
		if selected, ok := choosePackRelease(releases, dist.MinSupportedVersion); ok {
			return selected, defaultOrigin, nil
		}
	}
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return synthesizePackRelease(opts, dist), defaultOrigin, nil
	}

	var latest packRelease
	latestStatus, latestErr := readPackJSON(ctx, releasesURL+"/latest", opts, &latest)
	if latestErr == nil && latestStatus == http.StatusOK && releaseQualifies(latest, dist.MinSupportedVersion) {
		return latest, defaultOrigin, nil
	}

	var baseline packRelease
	tagStatus, tagErr := readPackJSON(ctx, releasesURL+"/tags/"+url.PathEscape(dist.BaselineTag), opts, &baseline)
	if tagErr == nil && tagStatus == http.StatusOK && len(baseline.Assets) > 0 {
		return baseline, defaultOrigin, nil
	}
	return synthesizePackRelease(opts, dist), defaultOrigin, nil
}

func packPatternMatches(pattern, tag, asset string) bool {
	expanded := strings.ReplaceAll(pattern, "{tag}", tag)
	matched, err := path.Match(expanded, asset)
	return err == nil && matched
}

func selectPackAsset(release packRelease, dist *RuntimeDistribution) (packReleaseAsset, error) {
	key := runtime.GOOS + "/" + runtime.GOARCH
	for _, pattern := range dist.AssetPatterns[key] {
		for _, asset := range release.Assets {
			if packPatternMatches(pattern, release.TagName, asset.Name) {
				return asset, nil
			}
		}
	}
	return packReleaseAsset{}, fmt.Errorf("release %s has no asset matching %s patterns %v", release.TagName, key, dist.AssetPatterns[key])
}

func parsePackDigest(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.HasPrefix(strings.ToLower(raw), "sha256:") {
		return "", fmt.Errorf("unsupported release digest %q", raw)
	}
	digest := strings.ToLower(strings.TrimSpace(raw[len("sha256:"):]))
	if !isValidSHA256Hex(digest) {
		return "", fmt.Errorf("invalid release SHA-256 digest %q", raw)
	}
	return digest, nil
}

func baselineSHAForAsset(dist *RuntimeDistribution, assetName string) string {
	if digest := dist.BaselineSHA256[assetName]; digest != "" {
		return digest
	}
	var matched string
	for name, digest := range dist.BaselineSHA256 {
		if strings.HasSuffix(assetName, name) {
			if matched != "" {
				return ""
			}
			matched = digest
		}
	}
	return matched
}

func downloadPackAsset(ctx context.Context, opts InstallOptions, rawURL, dst string) (string, error) {
	resp, err := packRequest(ctx, rawURL, opts)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadFileBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(raw)) > maxDownloadFileBytes {
		return "", fmt.Errorf("download %s exceeds maximum allowed size (%d bytes)", rawURL, maxDownloadFileBytes)
	}
	if err := ops.AtomicWriteFile(dst, raw, 0o600); err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func verifyPackAssetDigest(ctx context.Context, opts InstallOptions, release packRelease, dist *RuntimeDistribution, asset packReleaseAsset, gotSHA, assetPath string, defaultOrigin bool) error {
	digest, err := parsePackDigest(asset.Digest)
	if err != nil {
		return err
	}
	var sumsDigest string
	for _, candidate := range release.Assets {
		if candidate.Name != "SHA256SUMS" {
			continue
		}
		sumsPath := assetPath + ".SHA256SUMS"
		if _, err := downloadPackAsset(ctx, opts, candidate.BrowserDownloadURL, sumsPath); err != nil {
			return err
		}
		raw, err := os.ReadFile(sumsPath)
		if err != nil {
			return err
		}
		sums := ParseSHA256Sums(raw)
		sumsDigest = sums[asset.Name]
		if sumsDigest == "" {
			return fmt.Errorf("%w: SHA256SUMS omits %s", ErrChecksumManifestMissing, asset.Name)
		}
		break
	}

	isBaseline := release.TagName == dist.BaselineTag
	var baseline string
	pinnedBacklogit := dist.Repo == "softwaresalt/backlogit" && dist.BinaryName == "backlogit"
	if pinnedBacklogit {
		baseline = compiledBacklogitDistribution().BaselineSHA256[asset.Name]
	} else if isBaseline && defaultOrigin {
		baseline = baselineSHAForAsset(dist, asset.Name)
	}
	if (pinnedBacklogit || (isBaseline && defaultOrigin)) && baseline == "" {
		return fmt.Errorf("%w: no authoritative baseline SHA-256 for %s@%s", ErrChecksumManifestMissing, asset.Name, release.TagName)
	}
	for source, want := range map[string]string{
		"release digest":   digest,
		"SHA256SUMS":       sumsDigest,
		"baseline SHA-256": baseline,
	} {
		if want != "" && !strings.EqualFold(gotSHA, want) {
			return fmt.Errorf("%w: %s for %s (got %s, want %s)", ErrChecksumMismatch, source, asset.Name, gotSHA, want)
		}
	}
	if baseline == "" && digest == "" && sumsDigest == "" {
		return fmt.Errorf("%w: %s@%s has neither SHA256SUMS nor a sha256 release digest", ErrChecksumManifestMissing, asset.Name, release.TagName)
	}
	return nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.n += int64(n)
	return n, err
}

func validPackArchivePath(name string) bool {
	slash := strings.ReplaceAll(name, `\`, "/")
	clean := path.Clean(strings.TrimPrefix(slash, "/"))
	return name != "" && !strings.HasPrefix(name, "/") && !strings.HasPrefix(name, `\`) &&
		!strings.Contains(name, ":") && clean != ".." && !strings.HasPrefix(clean, "../")
}

func packBinaryBaseName(name string) string {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	return strings.TrimSuffix(strings.ToLower(base), ".exe")
}

func extractPackTarGz(src, stageDir string, candidates []string) (string, error) {
	f, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer func() { _ = gz.Close() }()
	counter := &countingReader{r: gz}
	tr := tar.NewReader(io.LimitReader(counter, (512<<20)+1))
	found := make(map[string][]byte)
	entries := 0
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		entries++
		if entries > 64 || counter.n > 512<<20 {
			return "", errors.New("pack tar archive exceeds entry or expanded-size limit")
		}
		if !validPackArchivePath(header.Name) {
			return "", fmt.Errorf("%w: unsafe pack tar path %q", ops.ErrPathEscape, header.Name)
		}
		if header.Typeflag == tar.TypeDir {
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != 0 {
			return "", fmt.Errorf("%w: unsupported pack tar entry %q", ops.ErrPathEscape, header.Name)
		}
		base := packBinaryBaseName(header.Name)
		wanted := false
		for _, candidate := range candidates {
			wanted = wanted || base == strings.ToLower(candidate)
		}
		if !wanted {
			if _, err := io.Copy(io.Discard, io.LimitReader(tr, header.Size+1)); err != nil {
				return "", err
			}
			continue
		}
		if header.Size < 0 || header.Size > 256<<20 {
			return "", errors.New("pack tar binary exceeds 256 MiB")
		}
		raw, err := io.ReadAll(io.LimitReader(tr, header.Size+1))
		if err != nil {
			return "", err
		}
		if int64(len(raw)) != header.Size {
			return "", fmt.Errorf("pack tar entry %q size mismatch", header.Name)
		}
		found[base] = raw
	}
	return writeExtractedPackBinary(stageDir, candidates, found)
}

func extractPackZip(src, stageDir string, candidates []string) (string, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) > 64 {
		return "", errors.New("pack zip archive exceeds 64 entries")
	}
	found := make(map[string][]byte)
	var total uint64
	for _, file := range zr.File {
		if !validPackArchivePath(file.Name) {
			return "", fmt.Errorf("%w: unsafe pack zip path %q", ops.ErrPathEscape, file.Name)
		}
		mode := file.Mode()
		if file.FileInfo().IsDir() {
			continue
		}
		if mode&(os.ModeSymlink|os.ModeIrregular|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 || !mode.IsRegular() {
			return "", fmt.Errorf("%w: unsupported pack zip entry %q", ops.ErrPathEscape, file.Name)
		}
		total += file.UncompressedSize64
		if total > 512<<20 || file.UncompressedSize64 > 256<<20 {
			return "", errors.New("pack zip expanded binary exceeds archive limit")
		}
		base := packBinaryBaseName(file.Name)
		wanted := false
		for _, candidate := range candidates {
			wanted = wanted || base == strings.ToLower(candidate)
		}
		if !wanted {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return "", err
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, (256<<20)+1))
		closeErr := rc.Close()
		if readErr != nil {
			return "", readErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if len(raw) > 256<<20 {
			return "", errors.New("pack zip binary exceeds 256 MiB")
		}
		found[base] = raw
	}
	return writeExtractedPackBinary(stageDir, candidates, found)
}

func writeExtractedPackBinary(stageDir string, candidates []string, found map[string][]byte) (string, error) {
	for _, candidate := range candidates {
		raw, ok := found[strings.ToLower(candidate)]
		if !ok {
			continue
		}
		name := platformPackExecutableName(candidate)
		out := filepath.Join(stageDir, name)
		if err := ops.AtomicWriteFile(out, raw, 0o755); err != nil {
			return "", err
		}
		return out, nil
	}
	return "", fmt.Errorf("pack archive does not contain any binary candidate %v", candidates)
}

func provisionPackBinary(ctx context.Context, workspace, binDir, stageDir string, opts InstallOptions, dist *RuntimeDistribution, packID, existingPath, existingVersion string) (ProvisionedBinaryReport, error) {
	release, defaultOrigin, err := resolvePackRelease(ctx, opts, dist)
	if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("resolve %s release: %w", packID, err)
	}
	asset, err := selectPackAsset(release, dist)
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if !isCleanSingleName(asset.Name) {
		return ProvisionedBinaryReport{}, fmt.Errorf("%w: unsafe pack release filename %q", ops.ErrPathEscape, asset.Name)
	}
	assetPath, err := ops.ResolveContainedPath(stageDir, asset.Name)
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	rel, err := filepath.Rel(stageDir, assetPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ProvisionedBinaryReport{}, fmt.Errorf("%w: pack release destination %s escapes staging root", ops.ErrPathEscape, assetPath)
	}
	gotSHA, err := downloadPackAsset(ctx, opts, asset.BrowserDownloadURL, assetPath)
	if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("download %s: %w", packID, err)
	}
	if err := verifyPackAssetDigest(ctx, opts, release, dist, asset, gotSHA, assetPath, defaultOrigin); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	candidates := dist.ArchiveBinaryCandidates
	if len(candidates) == 0 {
		candidates = []string{dist.BinaryName}
	}
	stagedBinary := assetPath
	lowerName := strings.ToLower(asset.Name)
	switch {
	case dist.ArchiveFormat == "raw":
	case strings.HasSuffix(lowerName, ".zip"):
		stagedBinary, err = extractPackZip(assetPath, stageDir, candidates)
	case strings.HasSuffix(lowerName, ".tar.gz"):
		stagedBinary, err = extractPackTarGz(assetPath, stageDir, candidates)
	default:
		err = fmt.Errorf("unsupported pack archive format for %s", asset.Name)
	}
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if err := ValidateExecutableHeader(stagedBinary, runtime.GOOS); err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("validate %s executable: %w", packID, err)
	}
	if err := os.Chmod(stagedBinary, 0o755); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if err := ctx.Err(); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	replaced, err := ActivateSidecarBinaryLocked(binDir, dist.BinaryName, stagedBinary)
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	target := filepath.Join(binDir, platformPackExecutableName(dist.BinaryName))
	action := "installed"
	if existingPath != "" {
		action = "upgraded"
	}
	return ProvisionedBinaryReport{
		Pack:            packID,
		BinaryPath:      target,
		Version:         bundle.NormalizeSemver(release.TagName),
		Action:          action,
		Source:          dist.Repo + "@" + release.TagName,
		RestartRequired: replaced,
	}, nil
}
