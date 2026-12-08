package preprci

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

type GuestExecSpec = ops.ExecSpec

type GuestRunner interface {
	Exec(context.Context, GuestExecSpec) (ops.ExecResult, error)
}

type nativeLinuxGuestRunner struct{}

var execGuestFixedArgv = ops.ExecFixedArgv

func (nativeLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (ops.ExecResult, error) {
	return ops.ExecFixedArgv(ctx, spec)
}

type wslLinuxGuestRunner struct {
	executable string
	distro     string
	hostRoot   string
}

func (r wslLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (ops.ExecResult, error) {
	root, err := canonicalGuestSpecRoot(spec)
	if err != nil {
		return ops.ExecResult{}, err
	}
	if _, err := ops.ResolveContainedPath(root, spec.Dir); err != nil {
		return ops.ExecResult{}, err
	}
	linuxRoot, err := windowsPathToWSL(root)
	if err != nil {
		return ops.ExecResult{}, err
	}
	dir, err := ops.ResolveContainedPath(root, spec.Dir)
	if err != nil {
		return ops.ExecResult{}, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return ops.ExecResult{}, err
	}
	guestRoot := path.Join("/tmp", "gsd-ci-"+guestPathID(root))
	guestDir := path.Join(guestRoot, filepath.ToSlash(rel))
	copySpec := ops.ExecSpec{Allowlist: []string{r.executable}, Dir: r.hostRoot, Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot}
	if result, err := r.execGuestCopy(ctx, copySpec, guestRoot, linuxRoot); err != nil || result.ExitCode != 0 {
		return result, guestCommandError("prepare WSL snapshot", result, err)
	}
	defer func() {
		_, _ = r.execWSL(ctx, copySpec, "--exec", "rm", "-rf", guestRoot)
	}()
	argv := []string{r.executable}
	if r.distro != "" {
		argv = append(argv, "--distribution", r.distro)
	}
	argv = append(argv, "--cd", guestDir, "--exec", "env")
	argv = append(argv, containedWSLGuestEnvironment(root, guestRoot, spec.Env)...)
	argv = append(argv, spec.Argv...)
	return execGuestFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

func (r wslLinuxGuestRunner) execGuestCopy(ctx context.Context, spec ops.ExecSpec, guestRoot, linuxRoot string) (ops.ExecResult, error) {
	if result, err := r.execWSL(ctx, spec, "--exec", "mkdir", "-p", guestRoot); err != nil || result.ExitCode != 0 {
		return result, guestCommandError("mkdir WSL snapshot", result, err)
	}
	return r.execWSL(ctx, spec, "--exec", "cp", "-a", linuxRoot+"/.", guestRoot)
}

func (r wslLinuxGuestRunner) execWSL(ctx context.Context, spec ops.ExecSpec, args ...string) (ops.ExecResult, error) {
	argv := []string{r.executable}
	if r.distro != "" {
		argv = append(argv, "--distribution", r.distro)
	}
	argv = append(argv, args...)
	spec.Argv = argv
	return execGuestFixedArgv(ctx, spec)
}

type dockerLinuxGuestRunner struct {
	executable string
	image      string
	hostRoot   string
}

func (r dockerLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (ops.ExecResult, error) {
	root, err := canonicalGuestSpecRoot(spec)
	if err != nil {
		return ops.ExecResult{}, err
	}
	dir, err := ops.ResolveContainedPath(root, spec.Dir)
	if err != nil {
		return ops.ExecResult{}, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return ops.ExecResult{}, err
	}
	guestRoot := "/workspace"
	guestDir := path.Join(guestRoot, filepath.ToSlash(rel))
	volume := "gsd-ci-" + guestPathID(root)
	copyID, err := r.prepareDockerVolume(ctx, volume, root)
	if err != nil {
		return ops.ExecResult{}, err
	}
	defer func() {
		_, _ = r.execDocker(ctx, "rm", "-f", copyID)
		_, _ = r.execDocker(ctx, "volume", "rm", "-f", volume)
	}()
	argv := []string{
		r.executable, "run", "--rm", "--cap-drop=ALL", "--security-opt=no-new-privileges",
		"--pids-limit=512", "--mount", "type=volume,src=" + volume + ",dst=" + guestRoot,
		"--workdir", guestDir,
	}
	for _, assignment := range containedGuestEnvironment(guestRoot, spec.Env) {
		argv = append(argv, "--env", assignment)
	}
	argv = append(argv, r.image)
	argv = append(argv, spec.Argv...)
	return execGuestFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

func (r dockerLinuxGuestRunner) prepareDockerVolume(ctx context.Context, volume, root string) (string, error) {
	if result, err := r.execDocker(ctx, "volume", "create", volume); err != nil || result.ExitCode != 0 {
		return "", guestCommandError("create Docker volume", result, err)
	}
	result, err := r.execDocker(ctx, "create", "--mount", "type=volume,src="+volume+",dst=/workspace", r.image, "true")
	if err != nil || result.ExitCode != 0 {
		_, _ = r.execDocker(ctx, "volume", "rm", "-f", volume)
		return "", guestCommandError("create Docker copy container", result, err)
	}
	containerID := strings.TrimSpace(string(result.Stdout))
	if containerID == "" {
		_, _ = r.execDocker(ctx, "volume", "rm", "-f", volume)
		return "", errors.New("create Docker copy container returned no ID")
	}
	result, err = r.execDocker(ctx, "cp", root+"/.", containerID+":/workspace")
	if err != nil || result.ExitCode != 0 {
		_, _ = r.execDocker(ctx, "rm", "-f", containerID)
		_, _ = r.execDocker(ctx, "volume", "rm", "-f", volume)
		return "", guestCommandError("copy snapshot into Docker volume", result, err)
	}
	return containerID, nil
}

func (r dockerLinuxGuestRunner) execDocker(ctx context.Context, args ...string) (ops.ExecResult, error) {
	argv := append([]string{r.executable}, args...)
	return execGuestFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

func guestPathID(root string) string {
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:])[:16]
}

func guestCommandError(action string, result ops.ExecResult, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	return fmt.Errorf("%s: exit %d: %s", action, result.ExitCode, RedactOutput(result.Stderr))
}

func canonicalGuestSpecRoot(spec GuestExecSpec) (string, error) {
	if spec.WorkspaceRoot == "" {
		return "", errors.New("isolated guest requires WorkspaceRoot")
	}
	root, err := filepath.Abs(spec.WorkspaceRoot)
	if err != nil {
		return "", fmt.Errorf("resolve guest workspace: %w", err)
	}
	if len(spec.Env) == 0 {
		return "", errors.New("isolated guest requires ChildEnvironment")
	}
	return filepath.Clean(root), nil
}

func containedGuestEnvironment(root string, inherited []string) []string {
	tmp := path.Join(root, ".gsd/runtime/tmp")
	env := []string{
		"HOME=" + path.Join(tmp, "home"),
		"TEMP=" + tmp,
		"TMP=" + tmp,
		"TMPDIR=" + tmp,
		"GOTMPDIR=" + tmp,
		"GOCACHE=" + path.Join(tmp, "gocache"),
		"GOMODCACHE=" + path.Join(tmp, "gomodcache"),
		"GOPATH=" + path.Join(tmp, "gopath"),
		"GOLANGCI_LINT_CACHE=" + path.Join(tmp, "golangci-lint"),
		"GIT_CEILING_DIRECTORIES=" + root,
	}
	for _, assignment := range inherited {
		name, _, _ := strings.Cut(assignment, "=")
		if name == "GOTOOLCHAIN" || name == "GOSUMDB" {
			env = append(env, assignment)
		}
	}
	return env
}

func containedWSLGuestEnvironment(workspaceRoot, snapshotRoot string, inherited []string) []string {
	cacheRoot := path.Join("/var/tmp/gsd-ci-cache", guestPathID(workspaceRoot))
	overrides := map[string]string{
		"GOCACHE":    path.Join(cacheRoot, "go-build"),
		"GOMODCACHE": path.Join(cacheRoot, "pkg/mod"),
		"GOPATH":     path.Join(cacheRoot, "gopath"),
	}
	env := containedGuestEnvironment(snapshotRoot, inherited)
	out := make([]string, 0, len(env))
	for _, assignment := range env {
		name, _, _ := strings.Cut(assignment, "=")
		if _, replaced := overrides[name]; !replaced {
			out = append(out, assignment)
		}
	}
	return append(out,
		"GOCACHE="+overrides["GOCACHE"],
		"GOMODCACHE="+overrides["GOMODCACHE"],
		"GOPATH="+overrides["GOPATH"],
	)
}

func windowsPathToWSL(value string) (string, error) {
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	vol := filepath.VolumeName(abs)
	if len(vol) != 2 || vol[1] != ':' {
		return "", fmt.Errorf("WSL cannot map host path %q", value)
	}
	rest := strings.TrimPrefix(abs, vol)
	return "/mnt/" + strings.ToLower(vol[:1]) + "/" + filepath.ToSlash(strings.TrimPrefix(rest, `\`)), nil
}

// ResolveLinuxGuest selects a real Linux execution facility. Cross-compilation
// alone never implements this contract.
func ResolveLinuxGuest(ctx context.Context, workspace string, cfg PrePRConfig) (GuestRunner, error) {
	if cfg.WSLDistro != "" {
		if err := ValidateWSLDistro(cfg.WSLDistro); err != nil {
			return nil, err
		}
	}
	if cfg.DockerImage != "" {
		if err := ValidateDockerImage(cfg.DockerImage); err != nil {
			return nil, err
		}
	}
	if runtime.GOOS == "linux" {
		return nativeLinuxGuestRunner{}, nil
	}
	var failures []string
	for _, executable := range []string{"wsl.exe", "wsl"} {
		argv := []string{executable}
		if cfg.WSLDistro != "" {
			argv = append(argv, "--distribution", cfg.WSLDistro)
		}
		argv = append(argv, "--exec", "go", "version")
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{executable}, Argv: argv, Dir: workspace,
			Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		})
		if err == nil && result.ExitCode == 0 && strings.Contains(string(result.Stdout), "go version") {
			return wslLinuxGuestRunner{executable: executable, distro: cfg.WSLDistro, hostRoot: workspace}, nil
		}
		failures = append(failures, executable+" unavailable")
	}
	image := cfg.DockerImage
	if image == "" {
		image = "golang:1.24-bookworm"
	}
	for _, executable := range []string{"docker.exe", "docker"} {
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{executable},
			Argv:      []string{executable, "version", "--format", "{{.Server.Version}}"},
			Dir:       workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		})
		if err == nil && result.ExitCode == 0 && strings.TrimSpace(string(result.Stdout)) != "" {
			return dockerLinuxGuestRunner{executable: executable, image: image, hostRoot: workspace}, nil
		}
		failures = append(failures, executable+" unavailable")
	}
	return nil, fmt.Errorf("no Linux guest runtime: %s", strings.Join(failures, ", "))
}

type AdapterTarget struct {
	AdapterID     string `json:"adapter_id"`
	ModuleRootRel string `json:"module_root_rel"`
	Manifest      string `json:"manifest,omitempty"`
}

type WorkspaceProfileSummary struct {
	WorkspaceRoot string `json:"workspace_root,omitempty"`
}

type PrePRConfig struct {
	LinuxCI             bool     `json:"linux_ci,omitempty" yaml:"linux_ci,omitempty"`
	WSLDistro           string   `json:"wsl_distro,omitempty" yaml:"wsl_distro,omitempty"`
	DockerImage         string   `json:"docker_image,omitempty" yaml:"docker_image,omitempty"`
	RequireLinuxRuntime bool     `json:"require_linux_runtime,omitempty" yaml:"require_linux_runtime,omitempty"`
	Full                bool     `json:"full,omitempty" yaml:"full,omitempty"`
	Adapters            []string `json:"adapters,omitempty" yaml:"adapters,omitempty"`
}

func LoadPrePRConfig(workspace string) (PrePRConfig, error) {
	raw, _, err := ops.ReadContainedReviewFile(workspace, filepath.FromSlash(".gsd/config.yaml"), 4<<20)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return PrePRConfig{}, nil
		}
		return PrePRConfig{}, err
	}
	var root struct {
		Workflow struct {
			PrePR PrePRConfig `yaml:"pre_pr"`
		} `yaml:"workflow"`
	}
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return PrePRConfig{}, fmt.Errorf("parse workflow pre_pr config: %w", err)
	}
	cfg := root.Workflow.PrePR
	if cfg.WSLDistro != "" {
		if err := ValidateWSLDistro(cfg.WSLDistro); err != nil {
			return PrePRConfig{}, err
		}
	}
	if cfg.DockerImage != "" {
		if err := ValidateDockerImage(cfg.DockerImage); err != nil {
			return PrePRConfig{}, err
		}
	}
	seen := map[string]bool{}
	for _, adapter := range cfg.Adapters {
		adapter = strings.TrimSpace(adapter)
		if adapter == "" || seen[adapter] {
			return PrePRConfig{}, fmt.Errorf("invalid workflow.pre_pr.adapters entry %q", adapter)
		}
		seen[adapter] = true
	}
	return cfg, nil
}

func AdapterEnabled(cfg PrePRConfig, adapterID string) bool {
	if len(cfg.Adapters) == 0 {
		return true
	}
	for _, configured := range cfg.Adapters {
		if configured == adapterID {
			return true
		}
	}
	return false
}

type CheckRequest struct {
	WorkspaceRoot           string   `json:"workspace_root"`
	DeltaWorkspace          string   `json:"delta_workspace,omitempty"`
	MergeBase               string   `json:"merge_base,omitempty"`
	SelectedTests           []string `json:"selected_tests,omitempty"`
	ImpactedTests           []string `json:"impacted_tests,omitempty"`
	ZeroEdgeTests           []string `json:"zero_edge_tests,omitempty"`
	Full                    bool     `json:"full,omitempty"`
	FullSuiteFallback       bool     `json:"full_suite_fallback,omitempty"`
	SerializedDaemonPattern string   `json:"serialized_daemon_pattern,omitempty"`
}

type AdapterReport struct {
	AdapterID           string
	Target              AdapterTarget
	CandidateGSDBinary  string
	HostPass            bool
	IsolatedLinuxStatus string
	Output              string
}

type Adapter interface {
	ID() string
	Detect(WorkspaceProfileSummary, PrePRConfig, string) []AdapterTarget
	RunHostChecks(context.Context, AdapterTarget, CheckRequest) (AdapterReport, error)
	RunIsolatedLinuxChecks(context.Context, GuestRunner, AdapterTarget, CheckRequest) (AdapterReport, error)
}

var (
	wslDistroPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	dockerImagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,199}$`)
	manifestToAdapter  = map[string]string{
		"go.mod": "golang", "Cargo.toml": "rust", "package.json": "nodejs", "pyproject.toml": "python",
	}
	excludedRoots = map[string]bool{
		"references": true, "vendor": true, "node_modules": true, ".git": true, ".gsd": true, ".backlogit": true, ".bin": true, ".copilot": true,
	}
)

func ValidateWSLDistro(v string) error {
	if gates.IsOptionLike(v) || !wslDistroPattern.MatchString(v) {
		return fmt.Errorf("invalid wsl_distro %q", v)
	}
	return nil
}

func ValidateDockerImage(v string) error {
	if gates.IsOptionLike(v) || !dockerImagePattern.MatchString(v) {
		return fmt.Errorf("invalid docker_image %q", v)
	}
	return nil
}

func DiscoverAdapterTargets(workspace string, adapters []Adapter) ([]AdapterTarget, error) {
	registered := make(map[string]Adapter)
	for _, adapter := range adapters {
		registered[adapter.ID()] = adapter
	}
	targets := make([]AdapterTarget, 0)
	err := filepath.WalkDir(workspace, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(workspace, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		parts := strings.Split(relSlash, "/")
		if len(parts) > 0 && excludedRoots[parts[0]] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		adapterID, ok := manifestToAdapter[d.Name()]
		if d.IsDir() || !ok {
			return nil
		}
		rootRel := "."
		manifest := relSlash
		if dir := path.Dir(relSlash); dir != "." {
			rootRel = dir
		}
		if _, present := registered[adapterID]; !present {
			adapterID = "ADAPTER_NOT_REGISTERED_INFO"
		}
		targets = append(targets, AdapterTarget{AdapterID: adapterID, ModuleRootRel: rootRel, Manifest: manifest})
		return nil
	})
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].ModuleRootRel == targets[j].ModuleRootRel {
			return targets[i].Manifest < targets[j].Manifest
		}
		return targets[i].ModuleRootRel < targets[j].ModuleRootRel
	})
	return targets, err
}

func ValidateTarNoLinks(tarPath string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return validateTarNoLinks(f)
}

func validateTarNoLinks(reader io.Reader) error {
	r := tar.NewReader(reader)
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("scan tar: %w", err)
		}
		name := filepath.ToSlash(h.Name)
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains("/"+name, "/../") {
			return fmt.Errorf("tar path escapes root: %q", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeDir, tar.TypeXHeader, tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("tar entry type %d refused: %q", h.Typeflag, h.Name)
		}
	}
}

const (
	IsolatedLinuxExecutedPass = "ISOLATED_LINUX_EXECUTED_PASS"
	IsolatedLinuxExecutedFail = "ISOLATED_LINUX_EXECUTED_FAIL"
	IsolatedLinuxUnavailable  = "ISOLATED_LINUX_UNAVAILABLE"
)

func ClassifyLinuxResult(executedInLinux bool, result ops.ExecResult, err error) string {
	if !executedInLinux {
		return IsolatedLinuxUnavailable
	}
	if err != nil {
		return IsolatedLinuxUnavailable
	}

	if result.ExitCode != 0 {
		return IsolatedLinuxExecutedFail
	}
	return IsolatedLinuxExecutedPass
}

func CreateContainedSnapshot(ctx context.Context, workspace, ref string, cfg PrePRConfig) (string, error) {
	if cfg.WSLDistro != "" {
		if err := ValidateWSLDistro(cfg.WSLDistro); err != nil {
			return "", err
		}
	}
	if cfg.DockerImage != "" {
		if err := ValidateDockerImage(cfg.DockerImage); err != nil {
			return "", err
		}
	}
	if ref == "" || gates.IsOptionLike(ref) || strings.ContainsRune(ref, 0) {
		return "", fmt.Errorf("invalid git archive ref %q", ref)
	}
	tmpRoot := filepath.Join(workspace, ".gsd", "runtime", "tmp")
	workspaceRoot, err := ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return "", fmt.Errorf("pin workspace: %w", err)
	}
	root, err := os.OpenRoot(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("pin workspace: %w", err)
	}
	if err := rootMkdirAll(root, filepath.FromSlash(".gsd/runtime/tmp")); err != nil {
		_ = root.Close()
		return "", fmt.Errorf("create runtime tmp: %w", err)
	}
	_ = root.Close()
	tmpRoot, err = ops.ResolveContainedPath(workspaceRoot, tmpRoot)
	if err != nil {
		return "", fmt.Errorf("contain runtime tmp: %w", err)
	}
	pinned, err := os.OpenRoot(tmpRoot)
	if err != nil {
		return "", fmt.Errorf("pin runtime tmp: %w", err)
	}
	defer func() { _ = pinned.Close() }()
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	stem := fmt.Sprintf("gsd-ci-check-%x", nonce)
	tarRel := stem + ".tar"
	dest := filepath.Join(tmpRoot, stem)
	cleanup := true
	defer func() {
		_ = pinned.Remove(tarRel)
		if cleanup {
			_ = rootRemoveAll(pinned, stem)
		}
	}()
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "archive", "--format=tar", ref},
		Dir: workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace, MaxOutputBytes: 512 << 20,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("git archive: %s", RedactOutput(result.Stderr))
	}
	if err := rootWriteFile(pinned, tarRel, result.Stdout); err != nil {
		return "", fmt.Errorf("pin git archive: %w", err)
	}
	if err := validatePinnedTarNoLinks(pinned, tarRel); err != nil {
		return "", err
	}
	if err := extractTarContainedRoot(pinned, tarRel, stem); err != nil {
		return "", err
	}
	if err := rootMkdirAll(pinned, filepath.Join(stem, ".gsd", "runtime", "tmp")); err != nil {
		return "", err
	}
	if err := initializeSnapshotRepository(ctx, dest); err != nil {
		return "", err
	}
	cleanup = false
	return dest, nil
}

func initializeSnapshotRepository(ctx context.Context, root string) error {
	for _, argv := range [][]string{
		{"git", "init", "-q", "-b", "main"},
		{"git", "config", "user.email", "preprci@localhost"},
		{"git", "config", "user.name", "GSD Pre-PR CI"},
		{"git", "add", "-A"},
		{"git", "commit", "-qm", "candidate snapshot"},
	} {
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: root,
			Env: gates.SanitizedGitEnv(), WorkspaceRoot: root,
		})
		if err != nil {
			return fmt.Errorf("initialize candidate snapshot: %w", err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("initialize candidate snapshot %q: %s", strings.Join(argv, " "), RedactOutput(result.Stderr))
		}
	}
	return nil
}

func validatePinnedTarNoLinks(root *os.Root, name string) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return validateTarNoLinks(f)
}

func extractTarContainedRoot(root *os.Root, tarRel, destRel string) error {
	if err := root.Mkdir(destRel, 0o700); err != nil {
		return err
	}
	f, err := root.Open(tarRel)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	reader := tar.NewReader(f)
	for {
		h, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.ToSlash(h.Name)
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains("/"+name, "/../") {
			return fmt.Errorf("tar path escapes root: %q", h.Name)
		}
		target := filepath.Join(destRel, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader:
			continue
		case tar.TypeDir:
			if err := rootMkdirAll(root, target); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := rootMkdirAll(root, filepath.Dir(target)); err != nil {
				return err
			}
			out, err := root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, reader)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("refuse tar entry %q", h.Name)
		}
	}
}

func RemoveContainedSnapshot(workspace, snapshot string) error {
	tmpRoot := filepath.Join(workspace, ".gsd", "runtime", "tmp")
	contained, err := ops.ResolveContainedPath(workspace, snapshot)
	if err != nil {
		return err
	}
	rootPath, err := ops.ResolveContainedPath(workspace, tmpRoot)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootPath, contained)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return errors.New("snapshot is not a direct runtime tmp child")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return rootRemoveAll(root, rel)
}

func rootMkdirAll(root *os.Root, name string) error {
	name = filepath.Clean(name)
	if name == "." {
		return nil
	}
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return errors.New("empty pinned path")
	}
	current := ""
	for _, part := range parts {
		current = filepath.Join(current, part)
		if err := root.Mkdir(current, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}

func rootWriteFile(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func rootRemoveAll(root *os.Root, name string) error {
	paths := []string{}
	err := fs.WalkDir(root.FS(), filepath.ToSlash(name), func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		paths = append(paths, filepath.FromSlash(path))
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for i := len(paths) - 1; i >= 0; i-- {
		if err := root.Remove(paths[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func ChildEnvironment(workspace string) []string {
	drop := func(name string) bool {
		u := strings.ToUpper(name)
		for _, suffix := range []string{"_TOKEN", "_KEY", "_SECRET", "_PASSWORD"} {
			if strings.HasSuffix(u, suffix) {
				return true
			}
		}
		return strings.HasPrefix(u, "AWS_") || strings.HasPrefix(u, "AZURE_") ||
			strings.HasPrefix(u, "GITHUB_") || strings.HasPrefix(u, "GH_") ||
			u == "WSLENV" || u == "GSD_SESSION_ID" || u == "GSD_SESSION_ATTEMPT"
	}
	tmp := filepath.Join(workspace, ".gsd", "runtime", "tmp")
	out := make([]string, 0, len(os.Environ())+6)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !drop(name) {
			out = append(out, kv)
		}
	}
	return append(out,
		"TEMP="+tmp, "TMP="+tmp, "TMPDIR="+tmp, "GOTMPDIR="+tmp,
		"GOLANGCI_LINT_CACHE="+filepath.Join(tmp, "golangci-lint"),
		"GIT_CEILING_DIRECTORIES="+workspace,
	)
}
