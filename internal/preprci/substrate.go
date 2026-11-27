package preprci

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

type GuestExecSpec = ops.ExecSpec

type GuestRunner interface {
	Exec(context.Context, GuestExecSpec) (ops.ExecResult, error)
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
	WSLDistro           string `json:"wsl_distro,omitempty"`
	DockerImage         string `json:"docker_image,omitempty"`
	RequireLinuxRuntime bool   `json:"require_linux_runtime,omitempty"`
	Full                bool   `json:"full,omitempty"`
}

type CheckRequest struct {
	WorkspaceRoot string   `json:"workspace_root"`
	MergeBase     string   `json:"merge_base,omitempty"`
	SelectedTests []string `json:"selected_tests,omitempty"`
	Full          bool     `json:"full,omitempty"`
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
	defer f.Close()
	r := tar.NewReader(f)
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
		case tar.TypeReg, tar.TypeRegA, tar.TypeDir, tar.TypeXHeader, tar.TypeXGlobalHeader:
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

func ClassifyLinuxResult(_ bool, result ops.ExecResult, err error) string {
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
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		return "", err
	}
	pinned, err := os.OpenRoot(tmpRoot)
	if err != nil {
		return "", fmt.Errorf("pin runtime tmp: %w", err)
	}
	defer pinned.Close()
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	stem := fmt.Sprintf("gsd-ci-check-%x", nonce)
	tarPath := filepath.Join(tmpRoot, stem+".tar")
	dest := filepath.Join(tmpRoot, stem)
	cleanup := true
	defer func() {
		_ = os.Remove(tarPath)
		if cleanup {
			_ = os.RemoveAll(dest)
		}
	}()
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "archive", "--format=tar", "--output", tarPath, ref},
		Dir: workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("git archive: %s", RedactOutput(result.Stderr))
	}
	if err := ValidateTarNoLinks(tarPath); err != nil {
		return "", err
	}
	if err := extractTarContained(tarPath, dest); err != nil {
		return "", err
	}
	cleanup = false
	return dest, nil
}

func extractTarContained(tarPath, dest string) error {
	if err := os.Mkdir(dest, 0o700); err != nil {
		return err
	}
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := tar.NewReader(f)
	for {
		h, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := ops.ResolveContainedPath(dest, filepath.FromSlash(h.Name))
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeXHeader, tar.TypeXGlobalHeader:
			continue
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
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
