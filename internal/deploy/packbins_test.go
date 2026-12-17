package deploy

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

type packRoundTripFunc func(*http.Request) (*http.Response, error)

func (f packRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCompiledPackRegistryParityAndSchema(t *testing.T) {
	home := version.Home()
	compiled, err := loadPackRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := loadPackRegistry(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(compiled, catalog) {
		t.Fatalf("compiled fallback differs from capability-pack registry:\ncompiled=%#v\ncatalog=%#v", compiled, catalog)
	}

	schemaRaw, err := os.ReadFile(filepath.Join(home, "schemas", "capability-pack-registry.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalogRaw, err := os.ReadFile(filepath.Join(home, packRegistryRelPath))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	var valid map[string]any
	if err := yaml.Unmarshal(catalogRaw, &valid); err != nil {
		t.Fatal(err)
	}
	if errs := jsonschema.Validate(schema, valid); len(errs) != 0 {
		t.Fatalf("catalog schema errors: %v", errs)
	}

	var invalid map[string]any
	if err := yaml.Unmarshal(catalogRaw, &invalid); err != nil {
		t.Fatal(err)
	}
	packs := invalid["packs"].([]any)
	first := packs[0].(map[string]any)
	first["runtime_distribution"].(map[string]any)["repo"] = "bad repo"
	if errs := jsonschema.Validate(schema, invalid); len(errs) == 0 {
		t.Fatal("invalid runtime_distribution repo unexpectedly passed schema validation")
	}
	var engram RuntimeDistribution
	for _, entry := range compiled {
		if entry.ID == "agent-engram" && entry.RuntimeDistribution != nil {
			engram = *entry.RuntimeDistribution
			break
		}
	}
	for platform, patterns := range engram.AssetPatterns {
		for _, pattern := range patterns {
			if !strings.HasPrefix(pattern, "engram-{tag}-") {
				t.Fatalf("engram %s pattern %q is not bound to its tagged release asset", platform, pattern)
			}
		}
	}
}

func TestProvisionSelectedPackBinariesOffline(t *testing.T) {
	const marker = "244.009-T:TestProvisionSelectedPackBinariesOffline"
	_, err := ProvisionSelectedPackBinaries(context.Background(), t.TempDir(), InstallOptions{
		Offline: true,
	}, []string{"backlogit"})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "offline") {
		t.Fatalf("%s: err=%v, want offline refusal", marker, err)
	}
}

func compilePackVersionBinary(t *testing.T, version string) string {
	t.Helper()
	return compilePackProbeProgram(t, fmt.Sprintf("package main\nimport \"fmt\"\nfunc main(){fmt.Println(%q)}\n", version))
}

func compilePackProbeProgram(t *testing.T, program string) string {
	t.Helper()
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(src, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(srcDir, platformPackExecutableName("pack-probe"))
	cmd := exec.Command("go", "build", "-o", out, src)
	cmd.Env = os.Environ()
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build version probe binary: %v\n%s", err, raw)
	}
	return out
}

func TestProvisionSelectedPackBinariesBacklogitAdmission(t *testing.T) {
	certifiedPlatform := runtime.GOARCH == "amd64" && (runtime.GOOS == "windows" || runtime.GOOS == "linux")
	cases := []struct {
		name, identity, action, refusal string
		skip, certifiedOnly             bool
	}{
		{"newer", `{"version":"1.14.0","commit":"2e0de25"}`, "", "refusing to downgrade", false, false},
		{"operator-managed", `{"version":"1.14.0","commit":"2e0de25"}`, "skip-pack-binaries", "", true, false},
		{"published", `{"version":"1.13.0","commit":"2e0de25"}`, "retain-present", "", false, true},
		{"uncertified", `{"version":"1.13.0","commit":"deadbee"}`, "", "certified", false, true},
		{"malformed", `{"version":"0.invalid","commit":"2e0de25"}`, "", "invalid version", false, true},
	}
	for _, tc := range cases {
		if tc.certifiedOnly && !certifiedPlatform {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			target := filepath.Join(ws, ".bin", platformPackExecutableName("backlogit"))
			if err := os.Mkdir(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			probe := compilePackVersionBinary(t, tc.identity)
			if err := copyFile(probe, target, 0o755); err != nil {
				t.Fatal(err)
			}
			reports, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{
				Offline: true, SkipPackBinaries: tc.skip,
			}, []string{"backlogit"})
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) || len(reports) != 0 {
					t.Fatalf("want refusal %q, got reports=%+v error=%v", tc.refusal, reports, err)
				}
				want, readErr := os.ReadFile(probe)
				if readErr != nil {
					t.Fatal(readErr)
				}
				got, readErr := os.ReadFile(target)
				if readErr != nil || !bytes.Equal(want, got) {
					t.Fatalf("refusal changed installed executable: %v", readErr)
				}
			} else if err != nil || len(reports) != 1 || reports[0].Action != tc.action {
				t.Fatalf("want action %q, got reports=%+v error=%v", tc.action, reports, err)
			}
		})
	}
}

func deployTestBacklogitAsset(ctx context.Context, explicit string) ([]byte, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit == "" {
		return fakePlatformExecutableBytes(runtime.GOOS), nil
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return nil, fmt.Errorf("GSD_TEST_BACKLOGIT checkout root: %w", err)
	}
	relative := explicit
	if !filepath.IsAbs(explicit) {
		if !filepath.IsLocal(explicit) {
			return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %q must be absolute or checkout-relative", explicit)
		}
	} else {
		relative, err = filepath.Rel(root, explicit)
		if err != nil || !filepath.IsLocal(relative) {
			relative = ""
		}
	}
	if relative != "" {
		candidate, found, err := safePackCandidate(root, relative)
		if err != nil {
			return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %q: %w", explicit, err)
		}
		if !found {
			return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", filepath.Join(root, relative), os.ErrNotExist)
		}
		explicit = candidate
	}
	info, err := os.Lstat(explicit)
	if err != nil {
		return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", explicit, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s is not a regular file", explicit)
	}
	if err := ValidateExecutableHeader(explicit, runtime.GOOS); err != nil {
		return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", explicit, err)
	}
	if backlogexec.CloseBaselineSupported() {
		version, commit, err := probeInstalledBacklogit(ctx, filepath.Dir(explicit), explicit)
		if err != nil {
			return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", explicit, err)
		}
		if err := backlogexec.VerifyCloseBaseline(version, commit); err != nil {
			return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", explicit, err)
		}
	}
	raw, err := os.ReadFile(explicit)
	if err != nil {
		return nil, fmt.Errorf("GSD_TEST_BACKLOGIT %s: %w", explicit, err)
	}
	return raw, nil
}

func TestProvisionSelectedPackBinariesVerifiesDownloadAndScopesToken(t *testing.T) {
	assetName := "backlogit-" + runtime.GOOS + "-" + runtime.GOARCH
	assetFileName := assetName
	if runtime.GOOS == "windows" {
		assetFileName += ".exe"
	}
	assetRaw, err := deployTestBacklogitAsset(t.Context(), os.Getenv("GSD_TEST_BACKLOGIT"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(assetRaw)
	digest := "sha256:" + fmt.Sprintf("%x", sum[:])
	backlog := compiledBacklogitDistribution()
	published := backlog.BaselineSHA256[assetFileName] == strings.TrimPrefix(digest, "sha256:")
	if os.Getenv("GSD_REQUIRE_PUBLISHED_LINUX_BACKLOGIT") == "true" && !published {
		t.Fatal("Linux CI must exercise provisioning with the published Backlogit binary")
	}

	var redirected atomic.Bool
	var sinkSawAuth atomic.Bool
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sinkSawAuth.Store(strings.TrimSpace(r.Header.Get("Authorization")) != "")
		_, _ = w.Write(assetRaw)
	}))
	defer sink.Close()

	var api *httptest.Server
	api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/softwaresalt/backlogit/releases":
			if r.Header.Get("Authorization") != "Bearer loopback-token" {
				t.Errorf("API request did not carry scoped loopback token: %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode([]packRelease{
				{TagName: "v1.15.0-rc.1", Prerelease: true},
				{TagName: "v1.14.0", Assets: []packReleaseAsset{{
					Name: assetFileName, BrowserDownloadURL: api.URL + "/unexpected-newer", Digest: digest,
				}}},
				{TagName: "v1.13.0", Assets: []packReleaseAsset{{
					Name: assetFileName, BrowserDownloadURL: api.URL + "/asset", Digest: digest,
				}}},
			})
		case "/asset":
			if r.Header.Get("Authorization") != "Bearer loopback-token" {
				t.Errorf("asset request did not carry scoped loopback token: %q", r.Header.Get("Authorization"))
			}
			redirected.Store(true)
			http.Redirect(w, r, sink.URL+"/binary", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	ws := t.TempDir()
	backlog.BaselineSHA256[assetFileName] = strings.TrimPrefix(digest, "sha256:")
	target := filepath.Join(ws, ".bin", platformPackExecutableName("backlogit"))
	if err := os.Mkdir(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := compilePackProbeProgram(t, `package main
import ("fmt"; "os")
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("backlogit 1.0.0")
		return
	}
	os.Exit(1)
}
`)
	if err := copyFile(legacy, target, 0o755); err != nil {
		t.Fatal(err)
	}
	reports, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{
		PackReleaseBaseURL: api.URL,
		PackAuthToken:      "loopback-token",
		planned: &BootstrapPlan{
			RuntimeDistribution: map[string]RuntimeDistribution{"backlogit": *backlog},
		},
	}, []string{"backlogit"})
	wantRaw := assetRaw
	if published {
		if err != nil || len(reports) != 1 || reports[0].Action != "upgraded" || reports[0].Version != "1.13.0" {
			t.Fatalf("want published v1.13.0 upgrade, got reports=%+v error=%v", reports, err)
		}
	} else {
		if !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("registry or override endpoint escaped the published checksum: %v", err)
		}
		wantRaw, err = os.ReadFile(legacy)
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, wantRaw) {
		t.Fatal("published upgrade or rejected-upgrade preservation did not match expected bytes")
	}
	if !redirected.Load() || sinkSawAuth.Load() {
		t.Fatalf("redirect=%v sink saw Authorization=%v", redirected.Load(), sinkSawAuth.Load())
	}
}

func TestDeployTestBacklogitAssetExplicitPaths(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	relative := filepath.Join(".gsd", "runtime", "successor-a", "missing-deploy-fixture")
	if _, err := deployTestBacklogitAsset(t.Context(), relative); err == nil || !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") || !strings.Contains(err.Error(), filepath.Join(root, relative)) {
		t.Fatalf("explicit relative fixture was not resolved from checkout root: %v", err)
	}
	for _, path := range []string{"go.mod", filepath.Join("..", "outside"), filepath.Join(t.TempDir(), "missing")} {
		if _, err := deployTestBacklogitAsset(t.Context(), path); err == nil || !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") {
			t.Fatalf("invalid explicit fixture %q was silently replaced: %v", path, err)
		}
	}
	invalid := filepath.Join(t.TempDir(), "invalid")
	if err := os.WriteFile(invalid, []byte("not an executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := deployTestBacklogitAsset(t.Context(), invalid); err == nil || !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") {
		t.Fatalf("invalid executable fixture was silently replaced: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(invalid, link); err == nil {
		if _, err := deployTestBacklogitAsset(t.Context(), link); err == nil || !strings.Contains(err.Error(), "GSD_TEST_BACKLOGIT") {
			t.Fatalf("symlinked explicit fixture was not rejected: %v", err)
		}
	}
	if got, err := deployTestBacklogitAsset(t.Context(), ""); err != nil || !bytes.Equal(got, fakePlatformExecutableBytes(runtime.GOOS)) {
		t.Fatalf("absent fixture did not use the fake negative path: %v", err)
	}
}

func TestBacklogitProvisioningRejectsIncompatibleRegistryIdentity(t *testing.T) {
	for _, field := range []string{"repo", "binary", "tag", "archive"} {
		t.Run(field, func(t *testing.T) {
			dist := compiledBacklogitDistribution()
			switch field {
			case "repo":
				dist.Repo = "example/alternate"
			case "binary":
				dist.BinaryName = "alternate"
			case "tag":
				dist.BaselineTag = "v1.14.0"
			case "archive":
				dist.ArchiveFormat = "zip"
			}
			reports, err := ProvisionSelectedPackBinaries(t.Context(), t.TempDir(), InstallOptions{
				Offline: true,
				planned: &BootstrapPlan{
					RuntimeDistribution: map[string]RuntimeDistribution{"backlogit": *dist},
				},
			}, []string{"backlogit"})
			if err == nil || !strings.Contains(err.Error(), "Backlogit distribution must use") || len(reports) != 0 {
				t.Fatalf("registry override %q was not refused, reports=%+v error=%v", field, reports, err)
			}
		})
	}
}

func TestBacklogitIdentityProbeHonorsCallerCancellation(t *testing.T) {
	binary := compilePackVersionBinary(t, `{"version":"1.13.0","commit":"2e0de25"}`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := probeInstalledBacklogit(ctx, filepath.Dir(binary), binary); !errors.Is(err, context.Canceled) {
		t.Fatalf("probe cancellation was lost: %v", err)
	}
}

func TestBacklogitBaselineDigestPinsReleaseEndpointOverride(t *testing.T) {
	assetName := "backlogit-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}
	dist := RuntimeDistribution{
		Repo: "softwaresalt/backlogit", BinaryName: "backlogit",
		MinSupportedVersion: "1.13.0", BaselineTag: "v1.13.0", ArchiveFormat: "raw",
		AssetPatterns:  map[string][]string{runtime.GOOS + "/" + runtime.GOARCH: {assetName}},
		BaselineSHA256: map[string]string{assetName: strings.Repeat("b", 64)},
	}
	release := packRelease{
		TagName: "v1.13.0",
		Assets: []packReleaseAsset{{
			Name: assetName, BrowserDownloadURL: "https://example.invalid/" + assetName,
			Digest: "sha256:" + strings.Repeat("b", 64),
		}},
	}
	asset := release.Assets[0]
	err := verifyPackAssetDigest(
		context.Background(),
		InstallOptions{PackReleaseBaseURL: "https://example.invalid"},
		release,
		&dist,
		asset,
		strings.Repeat("b", 64),
		filepath.Join(t.TempDir(), assetName),
		false,
	)
	if err == nil || !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("release endpoint override escaped baseline pin: %v", err)
	}
}

func TestExtractPackArchivesRefusesUnsafeEntries(t *testing.T) {
	t.Run("tar safe binary", func(t *testing.T) {
		archive := filepath.Join(t.TempDir(), "pack.tar.gz")
		f, err := os.Create(archive)
		if err != nil {
			t.Fatal(err)
		}
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		data := fakePlatformExecutableBytes(runtime.GOOS)
		if err := tw.WriteHeader(&tar.Header{Name: "nested/kbdb" + func() string {
			if runtime.GOOS == "windows" {
				return ".exe"
			}
			return ""
		}(), Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(data)
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		got, err := extractPackTarGz(archive, t.TempDir(), []string{"kbdb", "graphtor-docs"})
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateExecutableHeader(got, runtime.GOOS); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("zip traversal", func(t *testing.T) {
		archive := filepath.Join(t.TempDir(), "bad.zip")
		f, err := os.Create(archive)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, err := zw.Create("../kbdb")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("bad"))
		_ = zw.Close()
		_ = f.Close()
		if _, err := extractPackZip(archive, t.TempDir(), []string{"kbdb"}); err == nil || !errors.Is(err, ops.ErrPathEscape) {
			t.Fatalf("unsafe zip error=%v", err)
		}
	})
}

func TestProvisionSelectedPackBinariesRefusesTrackedCandidate(t *testing.T) {
	for _, tc := range []struct {
		pack string
		dir  string
	}{
		{pack: "backlogit", dir: ".bin"},
		{pack: "kbdb", dir: filepath.Join(".kbdb", "bin")},
	} {
		t.Run(tc.pack, func(t *testing.T) {
			ws := t.TempDir()
			runGit := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = ws
				cmd.Env = ChildGitEnv()
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			runGit("init")
			tracked := filepath.Join(tc.dir, platformPackExecutableName(tc.pack))
			target := filepath.Join(ws, tracked)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("not executable"), 0o600); err != nil {
				t.Fatal(err)
			}
			runGit("add", "-f", "--", filepath.ToSlash(tracked))
			_, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{Offline: true}, []string{tc.pack})
			if err == nil || !strings.Contains(err.Error(), "tracked-binary refused") {
				t.Fatalf("tracked pack binary error=%v", err)
			}
			_, err = ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{Offline: true, SkipPackBinaries: true}, []string{tc.pack})
			if err == nil || !strings.Contains(err.Error(), "tracked-binary refused") {
				t.Fatalf("skip ignored tracked pack binary: %v", err)
			}
		})
	}
}

func TestResolveNormalPackReleaseUsesPinnedBaselineDigest(t *testing.T) {
	var backlog registryEntry
	for _, entry := range compiledPackRegistry() {
		if entry.ID == "backlogit" {
			backlog = entry
			break
		}
	}
	if backlog.RuntimeDistribution == nil {
		t.Fatal("backlogit runtime distribution missing")
	}
	dist := cloneRuntimeDistribution(*backlog.RuntimeDistribution)
	assetName := "backlogit-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}
	gotSHA := strings.Repeat("0", 64)
	payload, err := json.Marshal([]packRelease{{
		TagName: dist.BaselineTag,
		Assets: []packReleaseAsset{{
			Name: assetName, BrowserDownloadURL: "https://github.com/example/download/" + assetName,
			Digest: "sha256:" + gotSHA,
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	oldTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = oldTransport })
	http.DefaultTransport = packRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(string(payload))),
			Request:    req,
		}, nil
	})

	release, defaultOrigin, err := resolvePackRelease(context.Background(), InstallOptions{}, &dist)
	if err != nil {
		t.Fatal(err)
	}
	if !defaultOrigin {
		t.Fatal("normal GitHub release API discovery was not marked authoritative for baseline digest enforcement")
	}
	asset, err := selectPackAsset(release, &dist)
	if err != nil {
		t.Fatal(err)
	}
	err = verifyPackAssetDigest(context.Background(), InstallOptions{}, release, &dist, asset, gotSHA, filepath.Join(t.TempDir(), asset.Name), defaultOrigin)
	if err == nil || !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("normal baseline discovery accepted a release digest that conflicts with pinned baseline: %v", err)
	}
}

func TestPackProbeRejectsSymlinkedLexicalAncestor(t *testing.T) {
	ws := t.TempDir()
	external := t.TempDir()
	externalBin := filepath.Join(external, "managed")
	if err := os.MkdirAll(externalBin, 0o755); err != nil {
		t.Fatal(err)
	}
	managed := filepath.Join(externalBin, platformPackExecutableName("kbdb"))
	if err := os.WriteFile(managed, fakePlatformExecutableBytes(runtime.GOOS), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(ws, ".bin")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	dist := cloneRuntimeDistribution(*compiledPackRegistry()[2].RuntimeDistribution)
	_, _, err := findContainedPackBinary(ws, &dist)
	if err == nil || !errors.Is(err, ops.ErrPathEscape) {
		t.Fatalf("symlinked pack probe ancestor error=%v, want ErrPathEscape", err)
	}
}

func TestPackDetectionIgnoresArbitraryPathExecutables(t *testing.T) {
	external := t.TempDir()
	name := "backlogit"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(external, name), fakePlatformExecutableBytes(runtime.GOOS), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", external)
	got := detectPack(t.TempDir(), "backlogit")
	if got.Status != "absent" {
		t.Fatalf("PATH-only pack detection=%+v, want absent", got)
	}
}

func TestContainedTestdriveGitProbeFailsClosed(t *testing.T) {
	ws := t.TempDir()
	cmd := exec.Command("git", "init", ws)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	indexPath := filepath.Join(ws, ".git", "index")
	if err := os.Mkdir(indexPath, 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(ws, ".bin", platformPackExecutableName("testdrive"))
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	probe := compilePackVersionBinary(t, "testdrive 1.0.0")
	if err := copyFile(probe, binary, 0o755); err != nil {
		t.Fatal(err)
	}
	got := detectContainedTestdrive(ws)
	if got.Status != "undetectable" {
		t.Fatalf("Git-index probe failure was not fail-closed: %+v", got)
	}
}

func TestContainedTestdriveRejectsInvalidExecutableImage(t *testing.T) {
	ws := t.TempDir()
	binary := filepath.Join(ws, ".bin", platformPackExecutableName("testdrive"))
	if err := os.MkdirAll(filepath.Dir(binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, bytes.Repeat([]byte{'x'}, 4096), 0o755); err != nil {
		t.Fatal(err)
	}
	got := detectContainedTestdrive(ws)
	if got.Status != "undetectable" || !strings.Contains(got.RecommendedAction, "header") {
		t.Fatalf("invalid testdrive executable image was accepted: %+v", got)
	}
}

func TestProvisionPackRejectsUntrustedReleaseFilename(t *testing.T) {
	assetRaw := fakePlatformExecutableBytes(runtime.GOOS)
	sum := sha256.Sum256(assetRaw)
	digest := hex.EncodeToString(sum[:])
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/example/pack/releases":
			_ = json.NewEncoder(w).Encode([]packRelease{{
				TagName: "v1.0.0",
				Assets: []packReleaseAsset{{
					Name: "../escape", BrowserDownloadURL: server.URL + "/asset",
					Digest: "sha256:" + digest,
				}},
			}})
		case "/asset":
			_, _ = w.Write(assetRaw)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dist := RuntimeDistribution{
		Repo: "example/pack", BinaryName: "pack", MinSupportedVersion: "1.0.0",
		BaselineTag: "v1.0.0", ArchiveFormat: "raw",
		AssetPatterns: map[string][]string{runtime.GOOS + "/" + runtime.GOARCH: {"../escape"}},
	}
	stageDir := filepath.Join(t.TempDir(), "staging")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := provisionPackBinary(context.Background(), t.TempDir(), t.TempDir(), stageDir,
		InstallOptions{PackReleaseBaseURL: server.URL}, &dist, "pack", "", "")
	if err == nil || !errors.Is(err, ops.ErrPathEscape) {
		t.Fatalf("unsafe release filename error=%v, want ErrPathEscape", err)
	}
}

func TestPackProbeEnvironmentIsAllowlisted(t *testing.T) {
	t.Setenv("PACK_PROBE_SECRET", "must-not-pass")
	t.Setenv("LD_PRELOAD", "must-not-pass")
	for _, item := range packProbeEnvironment() {
		name, _, _ := strings.Cut(item, "=")
		if name == "PACK_PROBE_SECRET" || name == "LD_PRELOAD" || strings.HasPrefix(name, "GIT_") {
			t.Fatalf("probe environment leaked %s", name)
		}
	}
}

func TestProvisionAdoptsLegacyKBDBAndRetainsManagedTargetOffline(t *testing.T) {
	ws := t.TempDir()
	name := platformPackExecutableName("kbdb")
	legacy := filepath.Join(ws, ".kbdb", "bin", name)
	managed := filepath.Join(ws, ".bin", name)
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	probe := compilePackVersionBinary(t, "kbdb 0.4.0")
	if err := copyFile(probe, legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()
	opts := InstallOptions{Offline: true, PackReleaseBaseURL: server.URL}
	for _, wantAction := range []string{"adopt-retained", "retain-present"} {
		reports, err := ProvisionSelectedPackBinaries(context.Background(), ws, opts, []string{"kbdb"})
		if err != nil {
			t.Fatalf("%s: %v", wantAction, err)
		}
		if len(reports) != 1 || filepath.Clean(reports[0].BinaryPath) != filepath.Clean(managed) ||
			reports[0].Action != wantAction || reports[0].Version != "0.4.0" {
			t.Fatalf("want %s of KBDB 0.4.0 at %q, got %+v", wantAction, managed, reports)
		}
	}
	if requests.Load() != 0 {
		t.Fatalf("offline provision made %d network requests", requests.Load())
	}
	if _, err := os.Lstat(legacy); err != nil {
		t.Fatalf("adoption did not preserve the legacy KBDB executable: %v", err)
	}
}

func TestPackReleaseAssetsSynthesisAndBaselineDigests(t *testing.T) {
	entries := compiledPackRegistry()
	tests := []struct {
		id  string
		tag string
	}{
		{id: "backlogit", tag: "v1.13.0"},
		{id: "agent-engram", tag: "v0.3.0-rc.1"},
		{id: "kbdb", tag: "v0.3.1"},
	}
	byID := make(map[string]registryEntry, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			entry := byID[tc.id]
			if entry.RuntimeDistribution == nil {
				t.Fatalf("%s runtime distribution missing", tc.id)
			}
			dist := cloneRuntimeDistribution(*entry.RuntimeDistribution)
			if dist.BaselineTag != tc.tag {
				t.Fatalf("%s baseline tag=%q, want %q", tc.id, dist.BaselineTag, tc.tag)
			}
			for platform, patterns := range dist.AssetPatterns {
				extension := "tar.gz"
				if strings.HasPrefix(platform, "windows/") || dist.ArchiveFormat == "zip" {
					extension = "zip"
				}
				for _, pattern := range patterns {
					name := strings.ReplaceAll(pattern, "{tag}", dist.BaselineTag)
					name = strings.ReplaceAll(name, ".*", "."+extension)
					name = strings.ReplaceAll(name, "*", extension)
					if !packPatternMatches(pattern, dist.BaselineTag, name) {
						t.Errorf("%s/%s synthesized %q does not match pattern", tc.id, platform, name)
					}
					if dist.ArchiveFormat != "raw" && baselineSHAForAsset(&dist, name) == "" {
						t.Errorf("%s/%s release asset %q has no pinned baseline digest", tc.id, platform, name)
					}
					if dist.ArchiveFormat == "raw" && dist.BaselineSHA256[name] == "" {
						t.Errorf("%s/%s raw asset %q has no exact pinned baseline digest", tc.id, platform, name)
					}
				}
			}

			key := runtime.GOOS + "/" + runtime.GOARCH
			if len(dist.AssetPatterns[key]) == 0 {
				t.Skipf("no current-platform %s asset", key)
			}
			release := synthesizePackRelease(InstallOptions{}, &dist)
			asset, err := selectPackAsset(release, &dist)
			if err != nil {
				t.Fatal(err)
			}
			if baselineSHAForAsset(&dist, asset.Name) == "" {
				t.Fatalf("synthesized %s asset %q has no baseline digest", tc.id, asset.Name)
			}
			fallback := &RuntimeDistribution{
				Repo:                    "example.invalid/" + tc.id,
				BinaryName:              dist.BinaryName,
				MinSupportedVersion:     dist.MinSupportedVersion,
				BaselineTag:             dist.BaselineTag,
				ArchiveFormat:           dist.ArchiveFormat,
				ArchiveBinaryCandidates: append([]string(nil), dist.ArchiveBinaryCandidates...),
				AssetPatterns:           map[string][]string{key: append([]string(nil), dist.AssetPatterns[key]...)},
				BaselineSHA256:          map[string]string{asset.Name: strings.Repeat("a", 64)},
			}
			fallbackAsset := synthesizePackRelease(InstallOptions{PackReleaseBaseURL: "https://example.invalid"}, fallback)
			if _, err := selectPackAsset(fallbackAsset, fallback); err != nil {
				t.Fatalf("fallback synthesized release is not selectable: %v", err)
			}
			oldTransport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = oldTransport })
			http.DefaultTransport = packRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusNotFound, Header: make(http.Header),
					Body: io.NopCloser(strings.NewReader(`{}`)), Request: req,
				}, nil
			})
			resolvedFallback, _, err := resolvePackRelease(
				context.Background(),
				InstallOptions{PackReleaseBaseURL: "https://example.invalid"},
				fallback,
			)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := selectPackAsset(resolvedFallback, fallback); err != nil {
				t.Fatalf("resolved API fallback is not selectable: %v", err)
			}
		})
	}
}
