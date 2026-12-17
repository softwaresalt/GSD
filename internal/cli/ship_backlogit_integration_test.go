package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
)

const (
	testBacklogitProbeTimeout = 5 * time.Second
	requireLinuxBacklogitEnv  = "GSD_REQUIRE_PUBLISHED_LINUX_BACKLOGIT"
)

var (
	errTestBacklogitMissing  = errors.New("test Backlogit fixture is missing")
	errTestBacklogitRejected = errors.New("test Backlogit fixture is rejected")
)

func TestSelectTestBacklogitMissingAndRejected(t *testing.T) {
	root := t.TempDir()
	if _, err := selectTestBacklogit("", root); !errors.Is(err, errTestBacklogitMissing) {
		t.Fatalf("missing checkout binary was not classified as missing: %v", err)
	}
	explicit := filepath.Join(root, "missing")
	if _, err := selectTestBacklogit(explicit, root); !errors.Is(err, errTestBacklogitRejected) || !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") {
		t.Fatalf("missing explicit binary was not rejected with a clear diagnostic: %v", err)
	}
	if runtime.GOARCH != "amd64" || (runtime.GOOS != "linux" && runtime.GOOS != "windows") {
		return
	}

	name := "backlogit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binDir := filepath.Join(root, ".bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "main.go")
	if err := os.WriteFile(src, []byte(`package main
import "fmt"
func main() { fmt.Println("{\"version\":\"1.13.0\",\"commit\":\"deadbee\"}") }
`), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(binDir, name)
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", binary, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build incompatible Backlogit fixture: %v\n%s", err, out)
	}
	if _, err := selectTestBacklogit("", root); !errors.Is(err, errTestBacklogitRejected) ||
		errors.Is(err, errTestBacklogitMissing) || !strings.Contains(err.Error(), "deadbee") {
		t.Fatalf("installed uncertified binary was not rejected: %v", err)
	}
	if _, err := selectTestBacklogit(binary, root); !errors.Is(err, errTestBacklogitRejected) ||
		!strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") || !strings.Contains(err.Error(), "deadbee") {
		t.Fatalf("explicit incompatible binary was not rejected with a clear diagnostic: %v", err)
	}
	if _, err := selectTestBacklogit(filepath.Join(".bin", name), root); !errors.Is(err, errTestBacklogitRejected) ||
		!strings.Contains(err.Error(), "deadbee") {
		t.Fatalf("relative explicit path was not resolved from the checkout root: %v", err)
	}
}

func TestShipRealBacklogitFixture(t *testing.T) {
	binary := installTestBacklogit(t)
	ws := filepath.Dir(filepath.Dir(binary))
	version, commit, _, err := gates.ProbeBacklogitVersionCLI(binary, testBacklogitProbeTimeout)
	if err != nil {
		t.Fatalf("probe copied Backlogit fixture: %v", err)
	}
	if err := backlogexec.VerifyCloseBaseline(version, commit); err != nil {
		t.Fatalf("validate copied Backlogit fixture: %v", err)
	}
	if os.Getenv(requireLinuxBacklogitEnv) == "true" && (runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || commit != "2e0de25") {
		t.Fatalf("expected the published Linux Backlogit build in hosted CI, got %s/%s (%s)", runtime.GOOS, runtime.GOARCH, commit)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv(backlogroot.OverrideEnv, ".backlog")
	cmd := exec.CommandContext(t.Context(), binary, "--cwd", ws, "--no-update-check", "--log-level", "error", "init")
	cmd.Dir = ws
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("initialize isolated Backlogit fixture: %v\n%s", err, out)
	}
	if info, err := os.Stat(filepath.Join(ws, ".backlog")); err != nil || !info.IsDir() {
		t.Fatalf("Backlogit did not initialize fixture-local storage: %v", err)
	}
	t.Logf("ran real Backlogit %s (%s) on %s/%s", version, commit, runtime.GOOS, runtime.GOARCH)
}

func selectTestBacklogit(explicit, checkoutRoot string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	source := explicit
	if source == "" {
		name := "backlogit"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		source = filepath.Join(checkoutRoot, ".bin", name)
	} else if filepath.IsLocal(source) {
		source = filepath.Join(checkoutRoot, source)
	} else if !filepath.IsAbs(source) {
		return "", fmt.Errorf("%w: GSD_TEST_BACKLOGIT %q must be absolute or checkout-relative", errTestBacklogitRejected, source)
	}
	absolute, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("%w: resolve %s: %v", errTestBacklogitRejected, testBacklogitSourceLabel(explicit), err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		class := errTestBacklogitRejected
		if explicit == "" && errors.Is(err, os.ErrNotExist) {
			class = errTestBacklogitMissing
		}
		return "", fmt.Errorf("%w: %s %s: %v", class, testBacklogitSourceLabel(explicit), absolute, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: %s %s is not a regular file", errTestBacklogitRejected, testBacklogitSourceLabel(explicit), absolute)
	}
	version, commit, _, err := gates.ProbeBacklogitVersionCLI(absolute, testBacklogitProbeTimeout)
	if err != nil {
		return "", fmt.Errorf("%w: probe %s: %v", errTestBacklogitRejected, testBacklogitSourceLabel(explicit), err)
	}
	if err := backlogexec.VerifyCloseBaseline(version, commit); err != nil {
		return "", fmt.Errorf("%w: %s reports Backlogit %s (%s): %v", errTestBacklogitRejected, testBacklogitSourceLabel(explicit), version, commit, err)
	}
	return absolute, nil
}

func testBacklogitSourceLabel(explicit string) string {
	if explicit != "" {
		return "GSD_TEST_BACKLOGIT"
	}
	return "checkout .bin Backlogit"
}

func installTestBacklogit(t *testing.T) string {
	t.Helper()
	explicit := strings.TrimSpace(os.Getenv("GSD_TEST_BACKLOGIT"))
	required := os.Getenv(requireLinuxBacklogitEnv) == "true"
	if required && explicit == "" {
		t.Fatal("published Linux Backlogit required: GSD_TEST_BACKLOGIT is unset")
	}
	if explicit == "" && !required && !backlogexec.CloseBaselineSupported() {
		t.Skipf("Backlogit close baseline is unsupported on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	source, err := selectTestBacklogit(explicit, root)
	if err != nil {
		if explicit == "" && !required && errors.Is(err, errTestBacklogitMissing) {
			t.Skipf("no certified local Backlogit fixture: %v", err)
		}
		t.Fatal(err)
	}
	in, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	dir := filepath.Join(t.TempDir(), ".bin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "backlogit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatalf("copy test Backlogit: %v, close: %v", copyErr, closeErr)
	}
	return path
}
