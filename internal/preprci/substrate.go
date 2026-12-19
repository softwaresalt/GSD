package preprci

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

type GuestExecSpec = procexec.ExecSpec

type GuestRunner interface {
	Exec(context.Context, GuestExecSpec) (procexec.ExecResult, error)
}

// GoGuestEnvironment describes the effective Go environment used by a Linux guest.
type GoGuestEnvironment struct {
	GOOS             string
	GOARCH           string
	GOVERSION        string
	GOFLAGS          string
	CGOEnabled       string
	ReleaseTags      []string
	ToolTags         []string
	ToolTagsComplete bool
}

type linuxGuestGoEnvironmentProvider interface {
	LinuxGoEnvironment(context.Context, string) (GoGuestEnvironment, error)
}

type nativeLinuxGuestRunner struct{}

var execGuestFixedArgv = procexec.ExecFixedArgv

const (
	guestCleanupTimeout       = 30 * time.Second
	guestFingerprintOutputMax = 64 << 10
)

func (nativeLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (procexec.ExecResult, error) {
	return procexec.ExecFixedArgv(ctx, spec)
}

func (r nativeLinuxGuestRunner) LinuxGoEnvironment(ctx context.Context, workspace string) (GoGuestEnvironment, error) {
	return linuxGoEnvironmentFromRunner(ctx, workspace, r)
}

type wslLinuxGuestRunner struct {
	executable string
	distro     string
	hostRoot   string
}

func (r wslLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (procexec.ExecResult, error) {
	root, err := canonicalGuestSpecRoot(spec)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	if _, err := safefs.ResolveContainedPath(root, spec.Dir); err != nil {
		return procexec.ExecResult{}, err
	}
	linuxRoot, err := windowsPathToWSL(root)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	cacheRoot, err := prepareWSLGuestCacheRoot(r.hostRoot)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	dir, err := safefs.ResolveContainedPath(root, spec.Dir)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	guestRoot := path.Join("/tmp", "gsd-ci-"+guestPathID(r.hostRoot))
	guestDir := path.Join(guestRoot, filepath.ToSlash(rel))
	copySpec := procexec.ExecSpec{Allowlist: []string{r.executable}, Dir: r.hostRoot, Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot}
	result, err := r.execWSL(ctx, copySpec, "--exec", "rm", "-rf", guestRoot)
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("clear WSL snapshot", result, err)
	}
	result, err = r.execWSL(ctx, copySpec, "--exec", "mkdir", "-p", guestRoot)
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("mkdir WSL snapshot", result, err)
	}
	defer runGuestCleanup(func(cleanupCtx context.Context) {
		_, _ = r.execWSL(cleanupCtx, copySpec, "--exec", "rm", "-rf", guestRoot)
	})
	result, err = r.execWSL(ctx, copySpec, "--exec", "cp", "-a", linuxRoot+"/.", guestRoot)
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("prepare WSL snapshot", result, err)
	}
	argv := []string{r.executable}
	if r.distro != "" {
		argv = append(argv, "--distribution", r.distro)
	}
	argv = append(argv, "--cd", guestDir, "--exec", "env")
	argv = append(argv, containedWSLGuestEnvironment(cacheRoot, guestRoot, spec.Env)...)
	argv = append(argv, spec.Argv...)
	return execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

func (r wslLinuxGuestRunner) LinuxGoEnvironment(ctx context.Context, workspace string) (GoGuestEnvironment, error) {
	return linuxGoEnvironmentFromRunner(ctx, workspace, r)
}

func (r wslLinuxGuestRunner) execWSL(ctx context.Context, spec procexec.ExecSpec, args ...string) (procexec.ExecResult, error) {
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

func (r dockerLinuxGuestRunner) Exec(ctx context.Context, spec GuestExecSpec) (procexec.ExecResult, error) {
	root, err := canonicalGuestSpecRoot(spec)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	identity, err := resolveDockerImage(ctx, r.hostRoot, &r)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	r.image = identity
	dir, err := safefs.ResolveContainedPath(root, spec.Dir)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return procexec.ExecResult{}, err
	}
	guestRoot := "/workspace"
	guestDir := path.Join(guestRoot, filepath.ToSlash(rel))
	volume := "gsd-ci-" + guestPathID(root)
	result, err := r.execDocker(ctx, "volume", "create", volume)
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("create Docker volume", result, err)
	}
	defer runGuestCleanup(func(cleanupCtx context.Context) {
		_, _ = r.execDocker(cleanupCtx, "volume", "rm", "-f", volume)
	})
	var copyNonce [8]byte
	if _, err := rand.Read(copyNonce[:]); err != nil {
		return procexec.ExecResult{}, fmt.Errorf("name Docker copy container: %w", err)
	}
	copyContainer := volume + "-" + hex.EncodeToString(copyNonce[:])
	result, err = r.execDocker(ctx, "create", "--name", copyContainer, "--mount", "type=volume,src="+volume+",dst=/workspace", r.image, "true")
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("create Docker copy container", result, err)
	}
	defer runGuestCleanup(func(cleanupCtx context.Context) {
		_, _ = r.execDocker(cleanupCtx, "rm", "-f", copyContainer)
	})
	copyID := strings.TrimSpace(string(result.Stdout))
	if copyID == "" {
		copyID = copyContainer
	}
	result, err = r.execDocker(ctx, "cp", root+"/.", copyID+":/workspace")
	if err != nil || result.ExitCode != 0 {
		return result, guestCommandError("copy snapshot into Docker volume", result, err)
	}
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
	return execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

func (r dockerLinuxGuestRunner) LinuxGoEnvironment(ctx context.Context, workspace string) (GoGuestEnvironment, error) {
	return linuxGoEnvironmentFromRunner(ctx, workspace, r)
}

func (r dockerLinuxGuestRunner) execDocker(ctx context.Context, args ...string) (procexec.ExecResult, error) {
	argv := append([]string{r.executable}, args...)
	return execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{r.executable}, Argv: argv, Dir: r.hostRoot,
		Env: ChildEnvironment(r.hostRoot), WorkspaceRoot: r.hostRoot,
	})
}

// LinuxGuestFingerprint identifies the selected Linux execution facility and
// hashes its bounded runtime and tool-state probe outputs.
func LinuxGuestFingerprint(
	ctx context.Context,
	workspace string,
	guest GuestRunner,
) (string, error) {
	if strings.TrimSpace(workspace) == "" {
		return "", errors.New("linux guest fingerprint requires a workspace")
	}
	workspace, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve linux guest fingerprint workspace: %w", err)
	}
	digest := sha256.New()
	switch runner := guest.(type) {
	case nativeLinuxGuestRunner, *nativeLinuxGuestRunner:
		appendGuestFingerprintValue(digest, "kind", []byte("native-go-host"))
		appendGuestFingerprintValue(digest, "go-runtime", []byte(runtime.GOOS+"/"+runtime.GOARCH+" "+runtime.Version()))
		if err := fingerprintGuestProbe(
			ctx, digest, workspace, "native-go-version",
			"go", "version",
		); err != nil {
			return "", err
		}
		if err := fingerprintGuestProbe(
			ctx, digest, workspace, "native-go-env",
			"go", "env", "GOOS", "GOARCH", "GOVERSION", "GOROOT", "GOTOOLDIR", "GOTOOLCHAIN",
			"CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GO386", "GOAMD64", "GOARM",
			"GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
		); err != nil {
			return "", err
		}
	case wslLinuxGuestRunner:
		appendGuestFingerprintValue(digest, "kind", []byte("wsl"))
		appendGuestFingerprintValue(digest, "executable", []byte(fingerprintGuestExecutable(runner.executable)))
		appendGuestFingerprintValue(digest, "configured-distro", []byte(runner.distro))
		if err := fingerprintGuestProbe(
			ctx, digest, workspace, "wsl-version",
			runner.executable, "--version",
		); err != nil {
			return "", err
		}
		prefix := []string{runner.executable}
		if runner.distro != "" {
			prefix = append(prefix, "--distribution", runner.distro)
		}
		for _, probe := range []struct {
			label string
			argv  []string
		}{
			{"wsl-distro", []string{"--exec", "cat", "/etc/os-release"}},
			{"wsl-machine", []string{"--exec", "uname", "-a"}},
			{"wsl-go-version", []string{"--exec", "go", "version"}},
			{"wsl-go-env", []string{
				"--exec", "go", "env", "GOOS", "GOARCH", "GOVERSION", "GOROOT",
				"GOTOOLDIR", "GOTOOLCHAIN", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT",
				"GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64",
				"GOPPC64", "GORISCV64", "GOWASM",
			}},
		} {
			argv := append(append([]string(nil), prefix...), probe.argv...)
			if err := fingerprintGuestArgvProbe(ctx, digest, workspace, probe.label, argv); err != nil {
				return "", err
			}
		}
	case *wslLinuxGuestRunner:
		return LinuxGuestFingerprint(ctx, workspace, *runner)
	case dockerLinuxGuestRunner:
		return dockerLinuxGuestFingerprint(ctx, workspace, digest, &runner)
	case *dockerLinuxGuestRunner:
		return dockerLinuxGuestFingerprint(ctx, workspace, digest, runner)
	default:
		return "", fmt.Errorf("unsupported linux guest runner %T", guest)
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), nil
}

func dockerLinuxGuestFingerprint(
	ctx context.Context,
	workspace string,
	digest hash.Hash,
	runner *dockerLinuxGuestRunner,
) (string, error) {
	appendGuestFingerprintValue(digest, "kind", []byte("docker"))
	appendGuestFingerprintValue(digest, "executable", []byte(fingerprintGuestExecutable(runner.executable)))
	appendGuestFingerprintValue(digest, "configured-image", []byte(runner.image))
	for _, probe := range []struct {
		label string
		argv  []string
	}{
		{"docker-version", []string{runner.executable, "version", "--format", "{{.Server.Version}}"}},
		{"docker-identity", []string{runner.executable, "info", "--format", "{{.ID}}|{{.ServerVersion}}|{{.Driver}}|{{.OSType}}|{{.Architecture}}"}},
	} {
		if err := fingerprintGuestArgvProbe(ctx, digest, workspace, probe.label, probe.argv); err != nil {
			return "", err
		}
	}
	identity, inspect, err := resolveDockerImageWithInspect(ctx, workspace, runner)
	if err != nil {
		return "", err
	}
	runner.image = identity
	appendGuestFingerprintValue(digest, "docker-image", append([]byte(identity+"\x00"), inspect...))
	return fmt.Sprintf("%x", digest.Sum(nil)), nil
}

func resolveDockerImage(
	ctx context.Context,
	workspace string,
	runner *dockerLinuxGuestRunner,
) (string, error) {
	identity, _, err := resolveDockerImageWithInspect(ctx, workspace, runner)
	return identity, err
}

func resolveDockerImageWithInspect(
	ctx context.Context,
	workspace string,
	runner *dockerLinuxGuestRunner,
) (string, []byte, error) {
	inspect, err := inspectDockerImage(ctx, workspace, runner)
	if err != nil {
		return "", nil, err
	}
	if inspect.ExitCode != 0 {
		if !dockerImageAbsent(inspect) {
			return "", nil, guestCommandError("inspect Docker image "+runner.image, inspect, nil)
		}
		if err := pullDockerImage(ctx, workspace, runner); err != nil {
			return "", nil, err
		}
		inspect, err = inspectDockerImage(ctx, workspace, runner)
		if err != nil {
			return "", nil, err
		}
	}
	if inspect.ExitCode != 0 {
		return "", nil, guestCommandError("inspect Docker image "+runner.image+" after pull", inspect, nil)
	}
	identity, _, _ := strings.Cut(strings.TrimSpace(string(inspect.Stdout)), "|")
	identity = strings.TrimSpace(identity)
	if !strings.HasPrefix(identity, "sha256:") || len(identity) < len("sha256:")+64 {
		return "", nil, fmt.Errorf("docker image %q did not resolve to an immutable image ID", runner.image)
	}
	return identity, inspect.Stdout, nil
}

func inspectDockerImage(
	ctx context.Context,
	workspace string,
	runner *dockerLinuxGuestRunner,
) (procexec.ExecResult, error) {
	inspect, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{runner.executable},
		Argv: []string{
			runner.executable, "image", "inspect", "--format",
			"{{.Id}}|{{join .RepoDigests \",\"}}|{{.Os}}|{{.Architecture}}",
			runner.image,
		},
		Dir: workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		MaxOutputBytes: guestFingerprintOutputMax,
	})
	if err != nil {
		return inspect, fmt.Errorf("inspect Docker image %q: %w", runner.image, err)
	}
	return inspect, nil
}

func dockerImageAbsent(result procexec.ExecResult) bool {
	output := strings.ToLower(string(result.Stdout) + "\n" + string(result.Stderr))
	return strings.Contains(output, "no such image") ||
		strings.Contains(output, "no such object") ||
		strings.Contains(output, "not found")
}

func pullDockerImage(
	ctx context.Context,
	workspace string,
	runner *dockerLinuxGuestRunner,
) error {
	pull, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{runner.executable},
		Argv:      []string{runner.executable, "pull", runner.image},
		Dir:       workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		MaxOutputBytes: guestFingerprintOutputMax,
	})
	if err != nil {
		return fmt.Errorf("pull Docker image %q: %w", runner.image, err)
	}
	if pull.ExitCode != 0 {
		return guestCommandError("pull Docker image "+runner.image, pull, nil)
	}
	return nil
}

// ResolveLinuxGuestGoEnvironment reports the guest's effective Go environment.
// Unknown custom runners intentionally return known=false so callers can avoid
// build-constraint filtering rather than guess the execution context.
func ResolveLinuxGuestGoEnvironment(
	ctx context.Context,
	workspace string,
	guest GuestRunner,
) (environment GoGuestEnvironment, known bool, err error) {
	provider, ok := guest.(linuxGuestGoEnvironmentProvider)
	if !ok {
		return GoGuestEnvironment{}, false, nil
	}
	environment, err = provider.LinuxGoEnvironment(ctx, workspace)
	if err != nil {
		return GoGuestEnvironment{}, false, err
	}
	if environment.GOOS == "" || environment.GOARCH == "" ||
		environment.GOVERSION == "" || len(environment.ReleaseTags) == 0 ||
		(environment.CGOEnabled != "0" && environment.CGOEnabled != "1") ||
		(len(environment.ToolTags) == 0 && !environment.ToolTagsComplete) {
		return GoGuestEnvironment{}, false, nil
	}
	return environment, true, nil
}

func linuxGoEnvironmentFromRunner(
	ctx context.Context,
	workspace string,
	runner GuestRunner,
) (GoGuestEnvironment, error) {
	result, err := runner.Exec(ctx, GuestExecSpec{
		Allowlist: []string{"go"},
		Argv: []string{
			"go", "env", "-json", "GOOS", "GOARCH", "GOVERSION", "GOFLAGS", "CGO_ENABLED",
			"GOEXPERIMENT", "GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS",
			"GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
		},
		Dir:           ".",
		Env:           ChildEnvironment(workspace),
		WorkspaceRoot: workspace,
	})
	if err != nil {
		return GoGuestEnvironment{}, fmt.Errorf("resolve Linux guest Go environment: %w", err)
	}
	if result.ExitCode != 0 {
		return GoGuestEnvironment{}, guestCommandError("resolve Linux guest Go environment", result, nil)
	}
	var probe goGuestEnvironmentProbe
	if err := json.Unmarshal(result.Stdout, &probe); err != nil {
		return GoGuestEnvironment{}, fmt.Errorf("parse Linux guest Go environment: %w", err)
	}
	releaseTags, err := goReleaseTags(probe.GOVERSION)
	if err != nil {
		return GoGuestEnvironment{}, fmt.Errorf("parse Linux guest Go version: %w", err)
	}
	toolTags, toolTagsComplete := goToolTags(probe)
	return GoGuestEnvironment{
		GOOS:             probe.GOOS,
		GOARCH:           probe.GOARCH,
		GOVERSION:        probe.GOVERSION,
		GOFLAGS:          probe.GOFLAGS,
		CGOEnabled:       probe.CGOEnabled,
		ReleaseTags:      releaseTags,
		ToolTags:         toolTags,
		ToolTagsComplete: toolTagsComplete,
	}, nil
}

type goGuestEnvironmentProbe struct {
	GOOS         string `json:"GOOS"`
	GOARCH       string `json:"GOARCH"`
	GOVERSION    string `json:"GOVERSION"`
	GOFLAGS      string `json:"GOFLAGS"`
	CGOEnabled   string `json:"CGO_ENABLED"`
	GOEXPERIMENT string `json:"GOEXPERIMENT"`
	GO386        string `json:"GO386"`
	GOAMD64      string `json:"GOAMD64"`
	GOARM        string `json:"GOARM"`
	GOARM64      string `json:"GOARM64"`
	GOMIPS       string `json:"GOMIPS"`
	GOMIPS64     string `json:"GOMIPS64"`
	GOPPC64      string `json:"GOPPC64"`
	GORISCV64    string `json:"GORISCV64"`
	GOWASM       string `json:"GOWASM"`
}

func goReleaseTags(goVersion string) ([]string, error) {
	value := strings.TrimPrefix(goVersion, "devel ")
	if !strings.HasPrefix(value, "go1.") {
		return nil, fmt.Errorf("unexpected GOVERSION %q", goVersion)
	}
	value = strings.TrimPrefix(value, "go1.")
	minorEnd := 0
	for minorEnd < len(value) && value[minorEnd] >= '0' && value[minorEnd] <= '9' {
		minorEnd++
	}
	if minorEnd > 0 {
		value = value[:minorEnd]
	}
	minor, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("unexpected GOVERSION %q: %w", goVersion, err)
	}
	tags := make([]string, minor)
	for i := 1; i <= minor; i++ {
		tags[i-1] = "go1." + strconv.Itoa(i)
	}
	return tags, nil
}

func goToolTags(probe goGuestEnvironmentProbe) ([]string, bool) {
	tags := make([]string, 0)
	for _, experiment := range strings.Split(probe.GOEXPERIMENT, ",") {
		experiment = strings.TrimSpace(experiment)
		if experiment != "" && experiment != "none" {
			tags = append(tags, "goexperiment."+experiment)
		}
	}
	switch probe.GOARCH {
	case "386":
		if probe.GO386 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GO386)
	case "amd64":
		level := strings.TrimPrefix(probe.GOAMD64, "v")
		maxLevel, err := strconv.Atoi(level)
		if err != nil || maxLevel < 1 || maxLevel > 4 {
			return nil, false
		}
		for i := 1; i <= maxLevel; i++ {
			tags = append(tags, fmt.Sprintf("%s.v%d", probe.GOARCH, i))
		}
	case "arm":
		arm, _, _ := strings.Cut(probe.GOARM, ",")
		level, err := strconv.Atoi(arm)
		if err != nil || level < 5 || level > 7 {
			return nil, false
		}
		for i := 5; i <= level; i++ {
			tags = append(tags, fmt.Sprintf("%s.%d", probe.GOARCH, i))
		}
	case "arm64":
		appendArm64Tags := func(major, minor int) {
			for i := 0; i <= minor; i++ {
				tags = append(tags, fmt.Sprintf("%s.v%d.%d", probe.GOARCH, major, i))
			}
		}
		majorText, minorText, ok := strings.Cut(
			strings.TrimPrefix(probe.GOARM64, "v"), ".",
		)
		if ok {
			major, majorErr := strconv.Atoi(majorText)
			minor, minorErr := strconv.Atoi(minorText)
			if majorErr != nil || minorErr != nil {
				return nil, false
			}
			appendArm64Tags(major, minor)
			if major == 9 {
				appendArm64Tags(8, min(minor+5, 9))
			}
		} else {
			return nil, false
		}
	case "mips", "mipsle":
		if probe.GOMIPS == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS)
	case "mips64", "mips64le":
		if probe.GOMIPS64 == "" {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+"."+probe.GOMIPS64)
	case "ppc64", "ppc64le":
		level := strings.TrimPrefix(probe.GOPPC64, "power")
		maxLevel, err := strconv.Atoi(level)
		if err != nil || maxLevel < 8 || maxLevel > 10 {
			return nil, false
		}
		for i := 8; i <= maxLevel; i++ {
			tags = append(tags, fmt.Sprintf("%s.power%d", probe.GOARCH, i))
		}
	case "riscv64":
		level := strings.TrimPrefix(probe.GORISCV64, "rva")
		level = strings.TrimSuffix(level, "u64")
		maxLevel, err := strconv.Atoi(level)
		if err != nil || maxLevel < 20 {
			return nil, false
		}
		tags = append(tags, probe.GOARCH+".rva20u64")
		if maxLevel >= 22 {
			tags = append(tags, probe.GOARCH+".rva22u64")
		}
		if maxLevel >= 23 {
			tags = append(tags, probe.GOARCH+".rva23u64")
		}
	case "wasm":
		for _, feature := range strings.Split(probe.GOWASM, ",") {
			feature = strings.TrimSpace(feature)
			switch feature {
			case "satconv", "signext":
				tags = append(tags, probe.GOARCH+"."+feature)
			case "":
			default:
				return nil, false
			}
		}
		return tags, true
	case "loong64", "s390x":
		// These architectures do not currently expose feature-level build tags.
	default:
		return nil, false
	}
	return tags, true
}

func fingerprintGuestProbe(
	ctx context.Context,
	digest hash.Hash,
	workspace, label, executable string,
	args ...string,
) error {
	argv := append([]string{executable}, args...)
	return fingerprintGuestArgvProbe(ctx, digest, workspace, label, argv)
}

func fingerprintGuestArgvProbe(
	ctx context.Context,
	digest hash.Hash,
	workspace, label string,
	argv []string,
) error {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return fmt.Errorf("fingerprint %s: empty argv", label)
	}
	result, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{argv[0]}, Argv: argv, Dir: workspace,
		Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		MaxOutputBytes: guestFingerprintOutputMax,
	})
	if err != nil {
		return fmt.Errorf("fingerprint %s: %w", label, err)
	}
	if result.ExitCode != 0 {
		return guestCommandError("fingerprint "+label, result, nil)
	}
	if len(bytes.TrimSpace(result.Stdout)) == 0 {
		return fmt.Errorf("fingerprint %s: probe returned empty output", label)
	}
	appendGuestFingerprintValue(digest, label+"-stdout", result.Stdout)
	appendGuestFingerprintValue(digest, label+"-stderr", result.Stderr)
	return nil
}

func appendGuestFingerprintValue(digest hash.Hash, label string, value []byte) {
	_, _ = digest.Write([]byte(label))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write(value)
	_, _ = digest.Write([]byte{0})
}

func fingerprintGuestExecutable(name string) string {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return name + ":unresolved:" + err.Error()
	}
	absolute, err := filepath.Abs(resolved)
	if err != nil {
		return resolved + ":unresolved:" + err.Error()
	}
	file, err := os.Open(absolute)
	if err != nil {
		return absolute + ":unreadable:" + err.Error()
	}
	defer func() { _ = file.Close() }()
	sum := sha256.New()
	size, err := io.Copy(sum, file)
	if err != nil {
		return absolute + ":unreadable:" + err.Error()
	}
	return fmt.Sprintf("%s:%d:%x", absolute, size, sum.Sum(nil))
}

func runGuestCleanup(cleanup func(context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), guestCleanupTimeout)
	defer cancel()
	cleanup(ctx)
}

func guestPathID(root string) string {
	sum := sha256.Sum256([]byte(root))
	return hex.EncodeToString(sum[:])[:16]
}

func guestCommandError(action string, result procexec.ExecResult, err error) error {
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
		"GIT_CEILING_DIRECTORIES=" + path.Dir(root),
	}
	for _, assignment := range inherited {
		name, _, _ := strings.Cut(assignment, "=")
		if name == "GOTOOLCHAIN" || name == "GOSUMDB" {
			env = append(env, assignment)
		}
	}
	return env
}

func containedWSLGuestEnvironment(cacheRoot, snapshotRoot string, inherited []string) []string {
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

func containedWSLGuestCacheRoot(workspaceRoot string) string {
	wslRoot := filepath.ToSlash(filepath.Clean(workspaceRoot))
	if mapped, err := windowsPathToWSL(workspaceRoot); err == nil {
		wslRoot = mapped
	}
	wslRoot = path.Clean(wslRoot)
	return path.Join(wslRoot, ".gsd/runtime/preprci-wsl-cache", guestPathID(workspaceRoot))
}

func prepareWSLGuestCacheRoot(workspaceRoot string) (string, error) {
	physicalRoot, err := safefs.ResolveContainedPath(workspaceRoot, ".")
	if err != nil {
		return "", fmt.Errorf("pin WSL workspace cache root: %w", err)
	}
	wslWorkspaceRoot, err := windowsPathToWSL(physicalRoot)
	if err != nil {
		return "", err
	}
	cacheRel := filepath.FromSlash(path.Join(
		".gsd/runtime/preprci-wsl-cache",
		guestPathID(workspaceRoot),
	))
	cacheRoot, err := safefs.ResolveContainedPath(physicalRoot, cacheRel)
	if err != nil {
		return "", fmt.Errorf("contain WSL guest cache: %w", err)
	}
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		return "", fmt.Errorf("create WSL guest cache: %w", err)
	}
	if _, err = safefs.ResolveContainedPath(physicalRoot, cacheRel); err != nil {
		return "", fmt.Errorf("contain WSL guest cache: %w", err)
	}
	for _, child := range []string{
		filepath.Join("go-build"),
		filepath.Join("pkg", "mod"),
		filepath.Join("gopath"),
	} {
		childRel := filepath.Join(cacheRel, child)
		childRoot, err := safefs.ResolveContainedPath(physicalRoot, childRel)
		if err != nil {
			return "", fmt.Errorf("contain WSL guest cache child %s: %w", filepath.ToSlash(child), err)
		}
		if err := os.MkdirAll(childRoot, 0o700); err != nil {
			return "", fmt.Errorf("create WSL guest cache child %s: %w", filepath.ToSlash(child), err)
		}
		childRoot, err = safefs.ResolveContainedPath(physicalRoot, childRel)
		if err != nil {
			return "", fmt.Errorf("revalidate WSL guest cache child %s: %w", filepath.ToSlash(child), err)
		}
		info, err := os.Lstat(childRoot)
		if err != nil {
			return "", fmt.Errorf("stat WSL guest cache child %s: %w", filepath.ToSlash(child), err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("WSL guest cache child %s is not a directory", filepath.ToSlash(child))
		}
		guestChild, err := windowsPathToWSL(childRoot)
		if err != nil {
			return "", err
		}
		expectedChild := path.Join(wslWorkspaceRoot, filepath.ToSlash(childRel))
		if path.Clean(guestChild) != path.Clean(expectedChild) {
			return "", fmt.Errorf(
				"WSL guest cache child %s resolves to %s, expected %s",
				filepath.ToSlash(child),
				guestChild,
				expectedChild,
			)
		}
	}
	return path.Join(wslWorkspaceRoot, filepath.ToSlash(cacheRel)), nil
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
		result, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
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
		result, err := execGuestFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{executable},
			Argv:      []string{executable, "version", "--format", "{{.Server.Version}}"},
			Dir:       workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
		})
		if err == nil && result.ExitCode == 0 && strings.TrimSpace(string(result.Stdout)) != "" {
			return &dockerLinuxGuestRunner{executable: executable, image: image, hostRoot: workspace}, nil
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
	ExcludedRoots       []string `json:"excluded_roots,omitempty" yaml:"excluded_roots,omitempty"`
}

func LoadPrePRConfig(workspace string) (PrePRConfig, error) {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.FromSlash(".gsd/config.yaml"), 4<<20)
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
	seen = map[string]bool{}
	for _, root := range cfg.ExcludedRoots {
		root = strings.TrimSpace(root)
		if root == "" || seen[root] {
			return PrePRConfig{}, fmt.Errorf("invalid workflow.pre_pr.excluded_roots entry %q", root)
		}
		seen[root] = true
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
	GOOS                    string   `json:"goos,omitempty"`
	GOARCH                  string   `json:"goarch,omitempty"`
	GOVERSION               string   `json:"goversion,omitempty"`
	GOFLAGS                 string   `json:"goflags,omitempty"`
	CGOEnabled              string   `json:"cgo_enabled,omitempty"`
	GoReleaseTags           []string `json:"go_release_tags,omitempty"`
	GoToolTags              []string `json:"go_tool_tags,omitempty"`
	GoEnvironmentResolved   bool     `json:"go_environment_resolved,omitempty"`
	UnfilteredGoSuite       bool     `json:"unfiltered_go_suite,omitempty"`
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
)

// DefaultExcludedRoots returns the non-workspace roots ignored during adapter discovery.
func DefaultExcludedRoots() []string {
	return []string{
		"references",
		"vendor",
		"node_modules",
		".git",
		".gsd",
		".backlogit",
		".bin",
		".copilot",
		".proof-scratch",
		".worktrees",
	}
}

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
	cfg, err := LoadPrePRConfig(workspace)
	if err != nil {
		return nil, err
	}
	return DiscoverAdapterTargetsWithConfig(workspace, adapters, cfg)
}

// DiscoverAdapterTargetsWithConfig discovers adapter manifests while honoring configured excluded roots.
func DiscoverAdapterTargetsWithConfig(workspace string, adapters []Adapter, cfg PrePRConfig) ([]AdapterTarget, error) {
	registered := make(map[string]Adapter)
	for _, adapter := range adapters {
		registered[adapter.ID()] = adapter
	}
	excludedRoots := make([]adapterExcludedRoot, 0, len(DefaultExcludedRoots())+len(cfg.ExcludedRoots))
	for _, root := range append(DefaultExcludedRoots(), cfg.ExcludedRoots...) {
		relSlash := filepath.ToSlash(filepath.Clean(strings.TrimSpace(root)))
		if relSlash == "." || !filepath.IsLocal(relSlash) {
			continue
		}
		excluded := adapterExcludedRoot{relSlash: relSlash}
		if runtime.GOOS == "windows" {
			if info, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(relSlash))); err == nil && info.IsDir() {
				excluded.info = info
			}
		}
		excludedRoots = append(excludedRoots, excluded)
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
		if d.IsDir() && rel != "." {
			for _, part := range parts {
				if strings.HasPrefix(part, ".") {
					return filepath.SkipDir
				}
			}
			for _, root := range excludedRoots {
				if adapterRootExcluded(relSlash, d, root) {
					return filepath.SkipDir
				}
			}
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

type adapterExcludedRoot struct {
	relSlash string
	info     fs.FileInfo
}

func adapterRootExcluded(relSlash string, dir fs.DirEntry, root adapterExcludedRoot) bool {
	if relSlash == root.relSlash || strings.HasPrefix(relSlash, root.relSlash+"/") {
		return true
	}
	if root.info == nil {
		return false
	}
	info, err := dir.Info()
	if err != nil {
		return false
	}
	return os.SameFile(info, root.info)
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

func ClassifyLinuxResult(executedInLinux bool, result procexec.ExecResult, err error) string {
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
	workspaceRoot, err := safefs.ResolveContainedPath(workspace, ".")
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
	tmpRoot, err = safefs.ResolveContainedPath(workspaceRoot, tmpRoot)
	if err != nil {
		return "", fmt.Errorf("contain runtime tmp: %w", err)
	}
	pinned, err := os.OpenRoot(tmpRoot)
	if err != nil {
		return "", fmt.Errorf("pin runtime tmp: %w", err)
	}
	defer func() { _ = pinned.Close() }()
	if err := pruneStaleRuntimeSnapshots(pinned, time.Now().Add(-7*24*time.Hour)); err != nil {
		slog.Warn("stale pre-PR snapshot cleanup failed", "error", err)
	}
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
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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

func pruneStaleRuntimeSnapshots(root *os.Root, cutoff time.Time) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("list runtime temp: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "gsd-ci-check-") || entry.Type()&os.ModeSymlink != 0 ||
			(!entry.IsDir() && !strings.HasSuffix(name, ".tar")) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("inspect stale snapshot %q: %w", name, err)
		}
		if !info.ModTime().Before(cutoff) {
			continue
		}
		if entry.IsDir() {
			err = rootRemoveAll(root, name)
		} else {
			err = root.Remove(name)
		}
		if err != nil {
			return fmt.Errorf("remove stale snapshot %q: %w", name, err)
		}
	}
	return nil
}

func initializeSnapshotRepository(ctx context.Context, root string) error {
	for _, argv := range [][]string{
		{"git", "init", "-q", "-b", "main"},
		{"git", "config", "user.email", "preprci@localhost"},
		{"git", "config", "user.name", "GSD Pre-PR CI"},
		{"git", "add", "-A"},
		{"git", "commit", "-qm", "candidate snapshot"},
	} {
		result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	contained, err := safefs.ResolveContainedPath(workspace, snapshot)
	if err != nil {
		return err
	}
	rootPath, err := safefs.ResolveContainedPath(workspace, tmpRoot)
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
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(workspace),
	)
}
