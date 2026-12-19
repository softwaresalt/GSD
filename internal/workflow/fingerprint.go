package workflow

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/procexec"
)

func workflowPrePRMergeBase(
	ctx context.Context,
	workspace, baseRef string,
	_ bool,
	head string,
) (string, error) {
	mergeBase, err := workflowGitOutput(ctx, workspace, "merge-base", baseRef, head)
	if err == nil && workflowHex40.MatchString(mergeBase) {
		return mergeBase, nil
	}
	if err == nil {
		return "", fmt.Errorf(
			"resolve base ref %q: git merge-base did not return one full OID; pass --base <ref>: %q",
			baseRef, mergeBase,
		)
	}
	return "", fmt.Errorf(
		"resolve base ref %q for %s: %w; pass --base <ref> pointing to a related commit",
		baseRef, head, err,
	)
}

func workflowPrePRLinuxMode(enabled, full bool) string {
	if !enabled {
		return "disabled"
	}
	if full {
		return "linux-ci-full"
	}
	return "linux-ci"
}

func workflowPrePROSArchToolFingerprint(argv []string) string {
	return workflowPrePROSArchToolFingerprintForWorkspace(".", argv)
}

func workflowPrePROSArchToolFingerprintForWorkspace(workspace string, argv []string) string {
	return workflowPrePROSArchToolFingerprintForWorkspaceContext(context.Background(), workspace, argv)
}

func workflowPrePROSArchToolFingerprintForWorkspaceContext(
	ctx context.Context,
	workspace string,
	argv []string,
) string {
	executable, _ := os.Executable()
	runnerPath := ""
	if len(argv) > 0 {
		runnerPath = workflowResolveFingerprintTool(workspace, argv[0])
	}
	linterPath := workflowResolveFingerprintTool(workspace, "golangci-lint")
	goPath := workflowResolveFingerprintTool(workspace, "go")
	values := []string{
		"goos=" + runtime.GOOS,
		"goarch=" + runtime.GOARCH,
		"gsd=" + workflowFingerprintToolStateContext(ctx, executable, nil),
		"runner=" + workflowFingerprintToolStateContext(ctx, runnerPath, []string{"--version"}),
		"linter=" + workflowFingerprintToolStateContext(ctx, linterPath, []string{"version"}),
		"go=" + workflowFingerprintToolStateContext(ctx, goPath, []string{"version"}),
		strings.Join(argv, "\x00"),
	}
	environment := os.Environ()
	sort.Strings(environment)
	for _, entry := range environment {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			name, value = entry, ""
		}
		if workflowSensitiveEnvironmentName(name) {
			sum := sha256.Sum256([]byte(value))
			value = "sha256:" + fmt.Sprintf("%x", sum[:])
		}
		values = append(values, "env="+name+"="+value)
	}
	goenv := strings.TrimSpace(os.Getenv("GOENV"))
	if goenv == "" {
		if configDir, err := os.UserConfigDir(); err == nil {
			goenv = filepath.Join(configDir, "go", "env")
		}
	}
	if goenv != "" && goenv != "off" {
		values = append(values, "GOENV_FILE="+workflowFileBytesFingerprint(goenv))
	}
	sum := sha256.Sum256([]byte(strings.Join(values, "\x00")))
	return fmt.Sprintf("%x", sum[:])
}

func workflowPrePRExecutionFingerprint(
	ctx context.Context,
	workspace string,
	argv []string,
	linuxEnabled bool,
	cfg preprci.PrePRConfig,
) (string, preprci.GuestRunner, error) {
	hostFingerprint := workflowPrePROSArchToolFingerprintForWorkspaceContext(ctx, workspace, argv)
	if !linuxEnabled {
		return hostFingerprint, nil, nil
	}
	guest, err := resolveWorkflowLinuxGuest(ctx, workspace, cfg)
	if err != nil {
		return "", nil, fmt.Errorf("resolve selected Linux guest: %w", err)
	}
	guestFingerprint, err := fingerprintWorkflowLinuxGuest(ctx, workspace, guest)
	if err != nil {
		return "", nil, fmt.Errorf("fingerprint selected Linux guest: %w", err)
	}
	if !workflowHex64.MatchString(guestFingerprint) {
		return "", nil, errors.New("selected Linux guest fingerprint is not a SHA-256 digest")
	}
	sum := sha256.Sum256([]byte(
		"host-os-arch-tool\x00" + hostFingerprint + "\x00linux-guest\x00" + guestFingerprint,
	))
	return fmt.Sprintf("%x", sum[:]), guest, nil
}

func workflowResolveFingerprintTool(workspace, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	resolved, err := exec.LookPath(name)
	if err != nil && (strings.ContainsAny(name, `/\`) || filepath.IsAbs(name)) {
		candidate := name
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(workspace, candidate)
		}
		resolved, err = filepath.Abs(candidate)
	}
	if err != nil {
		return ""
	}
	absolute, err := filepath.Abs(resolved)
	if err == nil {
		resolved = absolute
	}
	if actual, err := filepath.EvalSymlinks(resolved); err == nil {
		resolved = actual
	}
	return filepath.Clean(resolved)
}

func workflowFingerprintToolState(filename string, versionArgs []string) string {
	return workflowFingerprintToolStateContext(context.Background(), filename, versionArgs)
}

func workflowFingerprintToolStateContext(
	parent context.Context,
	filename string,
	versionArgs []string,
) string {
	bytesFingerprint := workflowFileBytesFingerprint(filename)
	if filename == "" || len(versionArgs) == 0 {
		return bytesFingerprint
	}
	return bytesFingerprint + ":version=" + workflowToolVersionFingerprint(parent, filename, versionArgs)
}

func workflowToolVersionFingerprint(parent context.Context, filename string, args []string) string {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	argv := append([]string{filename}, args...)
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{filename},
		Argv:           argv,
		Dir:            ".",
		MaxOutputBytes: 16 << 10,
		WorkspaceRoot:  ".",
	})
	limited := truncateWorkflowUTF8(string(append(result.Stdout, result.Stderr...)), 16<<10)
	status := fmt.Sprintf("exit=%d", result.ExitCode)
	if ctx.Err() != nil {
		status += ":" + ctx.Err().Error()
	} else if err != nil {
		status += ":" + err.Error()
	}
	sum := sha256.Sum256([]byte(status + "\x00" + limited))
	return fmt.Sprintf("%x", sum[:])
}

func workflowSensitiveEnvironmentName(name string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(name))
	for _, marker := range []string{
		"TOKEN",
		"SECRET",
		"PASSWORD",
		"PASSWD",
		"CREDENTIAL",
		"PRIVATE_KEY",
		"API_KEY",
		"ACCESS_KEY",
		"_KEY",
		"AUTH",
		"AUTHORIZATION",
		"BEARER",
		"COOKIE",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func workflowFileBytesFingerprint(filename string) string {
	if strings.TrimSpace(filename) == "" {
		return "unresolved"
	}
	file, err := os.Open(filename)
	if err != nil {
		return filename + ":unreadable:" + err.Error()
	}
	defer func() { _ = file.Close() }()
	digest := sha256.New()
	size, err := io.Copy(digest, file)
	if err != nil {
		return filename + ":unreadable:" + err.Error()
	}
	return fmt.Sprintf("%s:%d:%x", filename, size, digest.Sum(nil))
}
