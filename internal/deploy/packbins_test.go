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

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/safefs"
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

func TestBacklogitDestinationReservedBeforeProvisioning(t *testing.T) {
	const packID = "kbdb"
	dist := cloneRuntimeDistribution(*compiledPackRegistry()[2].RuntimeDistribution)
	dist.BinaryName = "backlogit"
	if runtime.GOOS == "windows" {
		dist.BinaryName = "Backlogit.EXE"
	}
	entries := compiledPackRegistry()
	entries[2].RuntimeDistribution = &dist
	home := t.TempDir()
	registry := filepath.Join(home, packRegistryRelPath)
	if err := os.MkdirAll(filepath.Dir(registry), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := yaml.Marshal(map[string][]registryEntry{"packs": entries})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registry, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, packs := range []string{packID, packID + ",backlogit", "backlogit," + packID} {
		t.Run(packs, func(t *testing.T) {
			workspace := t.TempDir()
			opts := InstallOptions{Workspace: workspace, Preset: "full", Register: "none", Packs: packs, Offline: true}
			inspection := &WorkspaceInspection{Workspace: workspace, PackRegistry: entries}
			_, _, planErr := BuildBootstrapPlan(context.Background(), inspection, opts, nil)
			if planErr == nil || !strings.Contains(planErr.Error(), "reserved Backlogit destination") {
				t.Errorf("planning: got %v, want reserved Backlogit destination error", planErr)
			}
			opts.HomePath = home
			_, provisionErr := ProvisionSelectedPackBinaries(context.Background(), workspace, opts, strings.Split(packs, ","))
			if provisionErr == nil || !strings.Contains(provisionErr.Error(), "reserved Backlogit destination") {
				t.Errorf("direct provisioning: got %v, want reserved Backlogit destination error", provisionErr)
			}
			files, err := os.ReadDir(workspace)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 0 {
				t.Errorf("rejected provisioning wrote workspace entries: %v", files)
			}
		})
	}
}

func compilePackVersionBinary(t *testing.T, version string) string {
	t.Helper()
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(src, []byte(fmt.Sprintf("package main\nimport \"fmt\"\nfunc main(){fmt.Println(%q)}\n", version)), 0o600); err != nil {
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

func TestBacklogitRejectsUnapprovedNewerBinaryAndSkipDoesNotProbe(t *testing.T) {
	ws := t.TempDir()
	binDir := filepath.Join(ws, ".bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	probe := compilePackVersionBinary(t, "backlogit 1.14.0")
	target := filepath.Join(binDir, platformPackExecutableName("backlogit"))
	if err := copyFile(probe, target, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{
		Offline: true,
	}, []string{"backlogit"})
	if err == nil || !strings.Contains(err.Error(), "unapproved Backlogit") {
		t.Fatalf("unapproved newer Backlogit was not rejected: %v", err)
	}

	if err := os.WriteFile(target, []byte("not an executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	registry := filepath.Join(home, packRegistryRelPath)
	if err := os.MkdirAll(filepath.Dir(registry), 0o755); err != nil {
		t.Fatal(err)
	}
	entries := compiledPackRegistry()
	for i := range entries {
		if entries[i].ID == "backlogit" {
			entries[i].RuntimeDistribution.BaselineTag = "v1.12.0"
			entries[i].RuntimeDistribution.MinSupportedVersion = "1.12.0"
		}
	}
	metadata, err := yaml.Marshal(map[string][]registryEntry{"packs": entries})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registry, metadata, 0o600); err != nil {
		t.Fatal(err)
	}
	reports, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{
		Offline: true, SkipPackBinaries: true, HomePath: home,
	}, []string{"backlogit"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].Action != "skip-pack-binaries" || reports[0].Version != "" {
		t.Fatalf("unexpected skip report: %+v", reports)
	}
}

func TestProvisionSelectedPackBinariesVerifiesDownloadAndScopesToken(t *testing.T) {
	assetName := "backlogit-" + runtime.GOOS + "-" + runtime.GOARCH
	assetFileName := assetName
	if runtime.GOOS == "windows" {
		assetFileName += ".exe"
	}
	assetRaw, err := os.ReadFile(compilePackVersionBinary(t, `{"version":"1.14.0"}`))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(assetRaw)
	digest := "sha256:" + fmt.Sprintf("%x", sum[:])

	var redirected atomic.Bool
	var sinkSawAuth atomic.Bool
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sinkSawAuth.Store(strings.TrimSpace(r.Header.Get("Authorization")) != "")
		_, _ = w.Write(assetRaw)
	}))
	defer sink.Close()

	var assetRequests atomic.Int32
	var api *httptest.Server
	api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/softwaresalt/backlogit/releases/tags/v1.14.0":
			if r.Header.Get("Authorization") != "Bearer loopback-token" {
				t.Errorf("API request did not carry scoped loopback token: %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(packRelease{
				TagName: "v1.14.0", Assets: []packReleaseAsset{{
					Name: assetFileName, BrowserDownloadURL: api.URL + "/asset", Digest: digest,
				}},
			})
		case "/asset":
			assetRequests.Add(1)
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
	reports, err := ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{
		PackReleaseBaseURL:  api.URL,
		PackAuthToken:       "loopback-token",
		BacklogitReleaseTag: "v1.14.0",
		BacklogitSHA256:     fmt.Sprintf("%x", sum),
	}, []string{"backlogit"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].Action != "installed" || reports[0].Version != "1.14.0" {
		t.Fatalf("unexpected provision report: %+v", reports)
	}
	raw, err := os.ReadFile(filepath.Join(ws, ".bin", platformPackExecutableName("backlogit")))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != strings.TrimPrefix(digest, "sha256:") {
		t.Fatal("provisioned binary digest mismatch")
	}
	if !redirected.Load() || sinkSawAuth.Load() {
		t.Fatalf("redirect=%v sink saw Authorization=%v", redirected.Load(), sinkSawAuth.Load())
	}
	reports, err = ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{Offline: true}, []string{"backlogit"})
	if err != nil || len(reports) != 1 || reports[0].Action != "retain-present" || reports[0].Version != "1.14.0" {
		t.Fatalf("ordinary offline provisioning did not verify and retain the approved binary: %+v, %v", reports, err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".bin", platformPackExecutableName("backlogit")), append(raw, 0), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = ProvisionSelectedPackBinaries(context.Background(), ws, InstallOptions{Offline: true}, []string{"backlogit"})
	if err == nil || !strings.Contains(err.Error(), "unapproved Backlogit") {
		t.Fatalf("tampered binary was not refused: %v", err)
	}
}

func TestBacklogitOrphanedBackupBlocksProvisioning(t *testing.T) {
	ws := t.TempDir()
	target := filepath.Join(ws, ".bin", platformPackExecutableName("backlogit"))
	if err := os.Mkdir(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	backup := target + ".old"
	prior := []byte("prior Backlogit")
	if err := os.WriteFile(backup, prior, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ProvisionSelectedPackBinaries(t.Context(), ws, InstallOptions{Offline: true}, []string{"backlogit"})
	if err == nil || !strings.Contains(err.Error(), "orphaned Backlogit backup") {
		t.Fatalf("got %v, want explicit orphaned Backlogit backup refusal", err)
	}
	if got, err := os.ReadFile(backup); err != nil || !bytes.Equal(got, prior) {
		t.Fatalf("orphaned backup was not preserved: %v", err)
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphaned backup refusal created a managed binary: %v", err)
	}
}

func TestBacklogitVerifiedUpgradePreservesInstalledBytesOnFailure(t *testing.T) {
	const oldTag, newTag = "v1.14.0", "v1.15.0"
	dist := compiledBacklogitDistribution()
	asset, err := selectPackAsset(synthesizePackRelease(InstallOptions{}, dist), dist)
	if err != nil {
		t.Skipf("Backlogit is not published for this test platform: %v", err)
	}
	old, err := os.ReadFile(compilePackVersionBinary(t, `{"version":"1.14.0"}`))
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := os.ReadFile(compilePackVersionBinary(t, `{"version":"1.15.0"}`))
	if err != nil {
		t.Fatal(err)
	}
	oldSHA := fmt.Sprintf("%x", sha256.Sum256(old))
	newSHA := fmt.Sprintf("%x", sha256.Sum256(candidate))
	for _, tc := range []struct {
		name, release, approvalSHA string
		body                       []byte
		failRename, failSync       bool
		want                       string
	}{
		{name: "release identity", release: oldTag, approvalSHA: newSHA, want: "not verified"},
		{name: "staged digest", release: newTag, approvalSHA: newSHA, body: old, want: ErrChecksumMismatch.Error()},
		{name: "version preflight", release: newTag, approvalSHA: oldSHA, body: old, want: "reported version"},
		{name: "activation rename", release: newTag, approvalSHA: newSHA, body: candidate, failRename: true, want: "injected rename failure"},
		{name: "activation sync", release: newTag, approvalSHA: newSHA, body: candidate, failSync: true, want: "injected sync failure"},
		{name: "approved upgrade", release: newTag, approvalSHA: newSHA, body: candidate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			binDir := filepath.Join(workspace, ".bin")
			target := filepath.Join(binDir, platformPackExecutableName("backlogit"))
			if err := os.Mkdir(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, old, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := saveBacklogitApproval(t.Context(), workspace, backlogitApproval{Tag: oldTag, Asset: asset.Name, SHA256: oldSHA}); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/softwaresalt/backlogit/releases/tags/" + newTag:
					_ = json.NewEncoder(w).Encode(packRelease{TagName: tc.release, Assets: []packReleaseAsset{{
						Name: asset.Name, BrowserDownloadURL: "http://" + r.Host + "/asset",
					}}})
				case "/asset":
					_, _ = w.Write(tc.body)
				default:
					t.Errorf("unexpected Backlogit release request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			if tc.failRename {
				original := activateSidecarRenameFile
				t.Cleanup(func() { activateSidecarRenameFile = original })
				activateSidecarRenameFile = func(src, dst string) error {
					if filepath.Base(src) == asset.Name && filepath.Base(dst) == filepath.Base(target) {
						return errors.New("injected rename failure")
					}
					return original(src, dst)
				}
			}
			if tc.failSync {
				original := activateSidecarSyncDir
				t.Cleanup(func() { activateSidecarSyncDir = original })
				activateSidecarSyncDir = func(string) error {
					return errors.New("injected sync failure")
				}
			}
			reports, err := ProvisionSelectedPackBinaries(t.Context(), workspace, InstallOptions{
				PackReleaseBaseURL: server.URL, BacklogitReleaseTag: newTag, BacklogitSHA256: tc.approvalSHA,
			}, []string{"backlogit"})
			wantBytes, wantVersion := old, "1.14.0"
			if tc.want == "" {
				if err != nil || len(reports) != 1 || reports[0].Action != "upgraded" {
					t.Fatalf("approved upgrade: %+v, %v", reports, err)
				}
				wantBytes, wantVersion = candidate, "1.15.0"
				_, err = ProvisionSelectedPackBinaries(t.Context(), workspace, InstallOptions{
					PackReleaseBaseURL: server.URL, BacklogitReleaseTag: oldTag, BacklogitSHA256: oldSHA,
				}, []string{"backlogit"})
				if err == nil || !strings.Contains(err.Error(), "non-higher release") {
					t.Fatalf("explicit downgrade was not refused: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("upgrade error = %v, want %q", err, tc.want)
			}
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, wantBytes) {
				t.Fatalf("installed bytes do not match the expected version %s: %v", wantVersion, err)
			}
			retained, err := ProvisionSelectedPackBinaries(t.Context(), workspace, InstallOptions{Offline: true}, []string{"backlogit"})
			if err != nil || len(retained) != 1 || retained[0].Version != wantVersion || retained[0].Action != "retain-present" {
				t.Fatalf("verified version %s was not retained: %+v, %v", wantVersion, retained, err)
			}
		})
	}
}

func TestBacklogitDefaultRejectsBytesWithoutCompiledDigest(t *testing.T) {
	dist := compiledBacklogitDistribution()
	asset, err := selectPackAsset(synthesizePackRelease(InstallOptions{}, dist), dist)
	if err != nil {
		t.Skipf("Backlogit is not published for this test platform: %v", err)
	}
	raw := fakePlatformExecutableBytes(runtime.GOOS)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "/repos/softwaresalt/backlogit/releases/download/" + backlogitDefaultTag + "/" + asset.Name
		if r.URL.Path != want {
			t.Errorf("requested %s, want only %s", r.URL.Path, want)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Digest", fmt.Sprintf("sha256:%x", sha256.Sum256(raw)))
		_, _ = w.Write(raw)
	}))
	defer server.Close()
	ws := t.TempDir()
	_, err = ProvisionSelectedPackBinaries(t.Context(), ws, InstallOptions{PackReleaseBaseURL: server.URL}, []string{"backlogit"})
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("got %v, want rejection by compiled baseline checksum before version probe", err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".bin", platformPackExecutableName("backlogit"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unverified default bytes reached the installed path: %v", err)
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
		if _, err := extractPackZip(archive, t.TempDir(), []string{"kbdb"}); err == nil || !errors.Is(err, safefs.ErrPathEscape) {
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
	if err == nil || !errors.Is(err, safefs.ErrPathEscape) {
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
	if err == nil || !errors.Is(err, safefs.ErrPathEscape) {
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
