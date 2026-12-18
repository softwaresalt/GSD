package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/gates"
)

var (
	errTestBacklogitMissing  = errors.New("test Backlogit fixture is missing")
	errTestBacklogitRejected = errors.New("test Backlogit fixture is rejected")
)

func testBacklogitName() string {
	if runtime.GOOS == "windows" {
		return "backlogit.exe"
	}
	return "backlogit"
}

func publishedTestBacklogitDigests() (baseline, legacy string) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		return "b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9",
			"5f44dcd6dd130e70c4ea8f617848ec5e67e7d27e337e8d29e19bf8c49da6188f"
	case "windows/amd64":
		return "62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0",
			"7564066ef3415f6bd85f66f8aa9ab123b6ad52d2fd08e627d92288cf5d58f462"
	default:
		return "", ""
	}
}

func selectTestBacklogit(explicit, checkout string) ([]byte, error) {
	explicit = strings.TrimSpace(explicit)
	source, label := explicit, "GSD_TEST_BACKLOGIT"
	switch {
	case explicit == "":
		label = "checkout .bin Backlogit"
		source = filepath.Join(checkout, ".bin", testBacklogitName())
	case filepath.IsLocal(explicit):
		source = filepath.Join(checkout, explicit)
	case !filepath.IsAbs(explicit):
		return nil, fmt.Errorf("%w: %s %q must be absolute or checkout-relative", errTestBacklogitRejected, label, explicit)
	}
	info, err := os.Lstat(source)
	if err != nil {
		if explicit == "" && errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s %s", errTestBacklogitMissing, label, source)
		}
		return nil, fmt.Errorf("%w: %s %s: %v", errTestBacklogitRejected, label, source, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s %s is not a regular file", errTestBacklogitRejected, label, source)
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %v", errTestBacklogitRejected, label, err)
	}
	want, _ := publishedTestBacklogitDigests()
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != want {
		return nil, fmt.Errorf("%w: %s SHA-256 %s does not match the published v1.13.0 fixture for %s/%s", errTestBacklogitRejected, label, got, runtime.GOOS, runtime.GOARCH)
	}
	return raw, nil
}

func TestSelectTestBacklogitMissingAndRejected(t *testing.T) {
	checkout := t.TempDir()
	if _, err := selectTestBacklogit("", checkout); !errors.Is(err, errTestBacklogitMissing) {
		t.Fatalf("default missing fixture: %v", err)
	}
	if _, err := selectTestBacklogit("missing", checkout); !errors.Is(err, errTestBacklogitRejected) ||
		!strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") {
		t.Fatalf("explicit missing fixture: %v", err)
	}
	binDir := filepath.Join(checkout, ".bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(binDir, testBacklogitName())
	src := filepath.Join(checkout, "main.go")
	if err := os.WriteFile(src, []byte("package main\nimport \"fmt\"\nfunc main(){fmt.Println(`{\"version\":\"1.13.0\",\"commit\":\"2e0de25\"}`)}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, src).CombinedOutput(); err != nil {
		t.Fatalf("build local fixture with published version metadata: %v\n%s", err, out)
	}
	for _, path := range []string{"", binary, filepath.Join(".bin", testBacklogitName())} {
		if _, err := selectTestBacklogit(path, checkout); !errors.Is(err, errTestBacklogitRejected) ||
			!strings.Contains(err.Error(), "SHA-256") || (path != "" && !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT")) {
			t.Errorf("non-published fixture path %q: %v", path, err)
		}
	}
}

func TestSelectTestBacklogitRejectsSymlink(t *testing.T) {
	checkout := t.TempDir()
	target := filepath.Join(checkout, "fixture")
	if err := os.WriteFile(target, []byte("fixture contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(checkout, "fixture-link")
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Base(link)} {
		if _, err := selectTestBacklogit(path, checkout); !errors.Is(err, errTestBacklogitRejected) ||
			!strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("symlink %q must be rejected before inspecting bytes: %v", path, err)
		}
	}
}

func TestShipRealBacklogitFixture(t *testing.T) {
	required := os.Getenv("GSD_REQUIRE_PUBLISHED_BACKLOGIT") == "true"
	explicit := strings.TrimSpace(os.Getenv("GSD_TEST_BACKLOGIT"))
	baselineSHA, legacySHA := publishedTestBacklogitDigests()
	if required && explicit == "" {
		t.Fatal("published Backlogit required: GSD_TEST_BACKLOGIT is unset")
	}
	if explicit == "" && baselineSHA == "" {
		t.Skipf("published Backlogit fixture is unavailable on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := selectTestBacklogit(explicit, checkout)
	if !required && errors.Is(err, errTestBacklogitMissing) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Run("init", func(t *testing.T) {
		workspace := t.TempDir()
		executable := writeTestBacklogit(t, workspace, baseline)
		version, commit, _, err := gates.ProbeBacklogitVersionCLI(executable, 5*time.Second)
		if err != nil || version != "1.13.0" || commit != "2e0de25" {
			t.Fatalf("copied fixture identity %s (%s): %v", version, commit, err)
		}
		t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
		t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
		t.Setenv("GIT_TERMINAL_PROMPT", "0")
		t.Setenv(backlogroot.OverrideEnv, ".backlog")
		cmd := exec.CommandContext(t.Context(), executable, "--cwd", workspace, "--no-update-check", "--log-level", "error", "init")
		cmd.Dir = workspace
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("initialize isolated Backlogit fixture: %v\n%s", err, out)
		}
		if info, err := os.Stat(filepath.Join(workspace, ".backlog")); err != nil || !info.IsDir() {
			t.Fatalf("Backlogit did not initialize fixture-local storage: %v", err)
		}
		t.Logf("initialized with Backlogit %s (%s) on %s/%s", version, commit, runtime.GOOS, runtime.GOARCH)
	})
	t.Run("published_upgrade", func(t *testing.T) {
		legacyPath := strings.TrimSpace(os.Getenv("GSD_TEST_BACKLOGIT_LEGACY"))
		if legacyPath == "" {
			if required {
				t.Fatal("published upgrade required: GSD_TEST_BACKLOGIT_LEGACY is unset")
			}
			t.Skip("no published legacy Backlogit fixture")
		}
		if filepath.IsLocal(legacyPath) {
			legacyPath = filepath.Join(checkout, legacyPath)
		}
		legacy, err := os.ReadFile(legacyPath)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(legacy)); got != legacySHA {
			t.Fatalf("GSD_TEST_BACKLOGIT_LEGACY SHA-256 %s does not match the published v1.12.0 fixture for %s/%s", got, runtime.GOOS, runtime.GOARCH)
		}
		workspace := t.TempDir()
		executable := writeTestBacklogit(t, workspace, legacy)
		wantPath := "/repos/softwaresalt/backlogit/releases/download/v1.13.0/" +
			"backlogit-" + runtime.GOOS + "-" + runtime.GOARCH + filepath.Ext(testBacklogitName())
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != wantPath {
				t.Errorf("requested %s, want only compiled default asset %s", r.URL.Path, wantPath)
				http.NotFound(w, r)
				return
			}
			http.ServeContent(w, r, filepath.Base(wantPath), time.Time{}, bytes.NewReader(baseline))
		}))
		defer server.Close()
		reports, err := deploy.ProvisionSelectedPackBinaries(t.Context(), workspace, deploy.InstallOptions{
			PackReleaseBaseURL: server.URL,
		}, []string{"backlogit"})
		if err != nil || len(reports) != 1 || reports[0].Version != "1.13.0" || reports[0].Action != "upgraded" {
			t.Fatalf("provision published upgrade: %+v, %v", reports, err)
		}
		raw, err := os.ReadFile(executable)
		if err != nil || !bytes.Equal(raw, baseline) {
			t.Fatalf("published upgrade did not activate exact baseline bytes: %v", err)
		}
		reports, err = deploy.ProvisionSelectedPackBinaries(t.Context(), workspace, deploy.InstallOptions{Offline: true}, []string{"backlogit"})
		if err != nil || len(reports) != 1 || reports[0].Version != "1.13.0" || reports[0].Action != "retain-present" {
			t.Fatalf("offline baseline retention: %+v, %v", reports, err)
		}
		t.Logf("upgraded published Backlogit v1.12.0 to v1.13.0 and retained the exact bytes on %s/%s", runtime.GOOS, runtime.GOARCH)
	})
}

func writeTestBacklogit(t *testing.T, workspace string, raw []byte) string {
	t.Helper()
	dir := filepath.Join(workspace, ".bin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, testBacklogitName())
	if err := os.WriteFile(path, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
