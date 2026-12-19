package preprci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestGolangAdapter(t *testing.T) {
	adapter := GolangAdapter{}
	targets := adapter.Detect(WorkspaceProfileSummary{}, PrePRConfig{}, ".")
	if targets == nil {
		t.Fatal("targets unexpectedly nil")
	}
}

func TestResolveGolangCILintToolchainEnv(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, ".golangci.yml"), []byte("linters:\n  enable:\n    - gofmt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := ResolveGolangCILintToolchainEnv(context.Background(), ws, "golangci-lint")
	if err == nil && strings.Contains(strings.Join(env, "\n"), "+auto") {
		t.Fatal("GOTOOLCHAIN includes +auto")
	}
}

func TestCommittedGofmtBlobCheck(t *testing.T) {
	blob := []byte("package x\n\nconst Value=1\n")
	if err := CheckCommittedGoFormat("fixture.go", blob); err == nil {
		t.Fatal("unformatted blob accepted")
	}
}

func TestCommittedGoFilesIgnoreDeletedTrackedPaths(t *testing.T) {
	ws := t.TempDir()
	for _, argv := range [][]string{
		{"git", "init", "-q"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
	} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, "gone.go"), []byte("package fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-qm", "base"}} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = ws
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(string(out))
	if err := os.Remove(filepath.Join(ws, "gone.go")); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "-A"}, {"git", "commit", "-qm", "delete"}} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	if err := CheckCommittedGoFiles(context.Background(), ws, base); err != nil {
		t.Fatal(err)
	}
}

type recordingGuest struct {
	specs   []GuestExecSpec
	result  procexec.ExecResult
	err     error
	goos    string
	goarch  string
	goflags string
}

func (g *recordingGuest) Exec(_ context.Context, spec GuestExecSpec) (procexec.ExecResult, error) {
	g.specs = append(g.specs, spec)
	return g.result, g.err
}

func (g *recordingGuest) LinuxGoEnvironment(context.Context, string) (GoGuestEnvironment, error) {
	goos := g.goos
	if goos == "" {
		goos = "linux"
	}
	goarch := g.goarch
	if goarch == "" {
		goarch = "amd64"
	}
	return GoGuestEnvironment{
		GOOS: goos, GOARCH: goarch, GOVERSION: runtime.Version(),
		GOFLAGS: g.goflags, CGOEnabled: "1",
		ReleaseTags: build.Default.ReleaseTags, ToolTags: build.Default.ToolTags,
	}, nil
}

type unknownGoEnvironmentGuest struct {
	specs []GuestExecSpec
}

func (g *unknownGoEnvironmentGuest) Exec(_ context.Context, spec GuestExecSpec) (procexec.ExecResult, error) {
	g.specs = append(g.specs, spec)
	return procexec.ExecResult{}, nil
}

func TestLinuxGoEnvironmentProbeCapturesCompleteBuildContext(t *testing.T) {
	guest := &recordingGuest{
		result: procexec.ExecResult{Stdout: []byte(`{
			"GOOS":"linux",
			"GOARCH":"amd64",
			"GOVERSION":"go1.25.3",
			"GOFLAGS":"-tags=guesttag",
			"CGO_ENABLED":"0",
			"GOEXPERIMENT":"arenas",
			"GOAMD64":"v2"
		}`)},
	}

	environment, err := linuxGoEnvironmentFromRunner(
		context.Background(), t.TempDir(), guest,
	)
	if err != nil {
		t.Fatal(err)
	}
	if environment.GOOS != "linux" || environment.GOARCH != "amd64" ||
		environment.GOVERSION != "go1.25.3" || environment.GOFLAGS != "-tags=guesttag" ||
		environment.CGOEnabled != "0" {
		t.Fatalf("incomplete guest environment: %#v", environment)
	}
	if len(environment.ReleaseTags) == 0 ||
		environment.ReleaseTags[len(environment.ReleaseTags)-1] != "go1.25" {
		t.Fatalf("release tags=%#v", environment.ReleaseTags)
	}
	if !slices.Equal(environment.ToolTags, []string{
		"goexperiment.arenas", "amd64.v1", "amd64.v2",
	}) {
		t.Fatalf("tool tags=%#v", environment.ToolTags)
	}
	if len(guest.specs) != 1 {
		t.Fatalf("probe executions=%d", len(guest.specs))
	}
	for _, key := range []string{
		"GOVERSION", "CGO_ENABLED", "GOEXPERIMENT", "GOAMD64", "GOARM64", "GOWASM",
	} {
		if !slices.Contains(guest.specs[0].Argv, key) {
			t.Fatalf("probe omitted %s: %#v", key, guest.specs[0].Argv)
		}
	}
}

func TestLinuxGuestFingerprintIncludesEffectiveGoBuildSettings(t *testing.T) {
	workspace := t.TempDir()
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })

	var calls []GuestExecSpec
	execGuestFixedArgv = func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		calls = append(calls, spec)
		return procexec.ExecResult{Stdout: []byte(strings.Join(spec.Argv, "\x00"))}, nil
	}
	if _, err := LinuxGuestFingerprint(
		context.Background(), workspace, nativeLinuxGuestRunner{},
	); err != nil {
		t.Fatal(err)
	}
	var environment []string
	for _, call := range calls {
		if len(call.Argv) >= 2 && call.Argv[0] == "go" && call.Argv[1] == "env" {
			environment = call.Argv
		}
	}
	for _, key := range []string{
		"GOFLAGS", "GOEXPERIMENT", "GO386", "GOAMD64", "GOARM", "GOARM64",
		"GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
	} {
		if !slices.Contains(environment, key) {
			t.Fatalf("fingerprint omitted %s: %#v", key, environment)
		}
	}
}

func TestGoToolTagsRejectIncompleteArchitectureContext(t *testing.T) {
	_, complete := goToolTags(goGuestEnvironmentProbe{
		GOARCH: "amd64",
	})
	if complete {
		t.Fatal("missing GOAMD64 was treated as complete")
	}
	_, complete = goToolTags(goGuestEnvironmentProbe{
		GOARCH: "wasm",
		GOWASM: "unknown",
	})
	if complete {
		t.Fatal("unknown GOWASM setting was treated as complete")
	}
}

func TestGolangAdapterPreservesTestBinaryArgsAndCoverageProfile(t *testing.T) {
	runner := &recordingGuest{}
	req := CheckRequest{
		WorkspaceRoot: t.TempDir(),
		ImpactedTests: []string{"./internal/changed"},
		ZeroEdgeTests: []string{"./internal/untouched"},
	}
	flags := []string{
		"-race", "-coverprofile=coverage.out", "-args", "-test.v", "-custom=value",
	}
	if _, err := RunTwoPhaseGoTests(
		context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, flags,
	); err != nil {
		t.Fatal(err)
	}
	if len(runner.specs) != 2 {
		t.Fatalf("coverage run executions=%d want ordinary full and daemon", len(runner.specs))
	}
	ordinary := runner.specs[0].Argv
	daemon := runner.specs[1].Argv
	if !slices.Contains(ordinary, "-coverprofile=coverage.out") ||
		!slices.Contains(ordinary, "./...") {
		t.Fatalf("ordinary phase did not retain full-suite coverage: %#v", ordinary)
	}
	if slices.Contains(daemon, "-coverprofile=coverage.out") {
		t.Fatalf("daemon phase overwrote ordinary coverage: %#v", daemon)
	}
	for _, argv := range [][]string{ordinary, daemon} {
		argsIndex := slices.Index(argv, "-args")
		packageIndex := slices.Index(argv, "./...")
		if argsIndex < 0 || packageIndex < 0 || packageIndex > argsIndex {
			t.Fatalf("test args or package operands are misordered: %#v", argv)
		}
		if !slices.Equal(argv[argsIndex+1:], []string{"-test.v", "-custom=value"}) {
			t.Fatalf("test-binary args changed: %#v", argv)
		}
	}
	if _, err := RunIsolatedPackageRetry(
		context.Background(), runner, AdapterTarget{ModuleRootRel: "."},
		req, "./internal/daemon", flags, true,
	); err != nil {
		t.Fatal(err)
	}
	retry := runner.specs[len(runner.specs)-1].Argv
	if slices.Contains(retry, "-coverprofile=coverage.out") {
		t.Fatalf("serialized retry overwrote ordinary coverage: %#v", retry)
	}
	if argsIndex := slices.Index(retry, "-args"); argsIndex < 0 ||
		slices.Index(retry, "./internal/daemon") > argsIndex {
		t.Fatalf("retry operands are misordered: %#v", retry)
	}
}

func TestGolangAdapterHonorsIsolatedFullMode(t *testing.T) {
	adapter := GolangAdapter{}
	target := AdapterTarget{AdapterID: "golang", ModuleRootRel: "."}
	for _, tc := range []struct {
		name        string
		request     CheckRequest
		wantPackage string
	}{
		{name: "legacy_selected", request: CheckRequest{WorkspaceRoot: t.TempDir(), SelectedTests: []string{"./internal/preprci"}}, wantPackage: "./internal/preprci"},
		{name: "full", request: CheckRequest{WorkspaceRoot: t.TempDir(), Full: true, SelectedTests: []string{"./internal/preprci"}}, wantPackage: "./..."},
		{name: "legacy_default", request: CheckRequest{WorkspaceRoot: t.TempDir()}, wantPackage: "./..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guest := &recordingGuest{}
			if err := os.MkdirAll(tc.request.WorkspaceRoot, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tc.request.WorkspaceRoot, ".golangci.yml"), []byte("version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			report, err := adapter.RunIsolatedLinuxChecks(context.Background(), guest, target, tc.request)
			if err != nil || report.IsolatedLinuxStatus != IsolatedLinuxExecutedPass {
				t.Fatalf("report=%#v err=%v", report, err)
			}
			pattern := defaultSerializedDaemonPattern
			wantStandard := []string{"go", "test", "-race", "-p", "2", "-timeout=20m", "-json", "-count=1", "-skip", pattern, tc.wantPackage}
			wantDaemon := []string{"go", "test", "-race", "-timeout=20m", "-json", "-p", "1", "-count=1", "-run", pattern, "./..."}
			if len(guest.specs) != 2 {
				t.Fatalf("expected standard and serialized invocations, got %#v", guest.specs)
			}
			if !slices.Equal(guest.specs[0].Argv, wantStandard) {
				t.Fatalf("standard argv=%#v want %#v", guest.specs[0].Argv, wantStandard)
			}
			if !slices.Equal(guest.specs[1].Argv, wantDaemon) {
				t.Fatalf("serialized argv=%#v want %#v", guest.specs[1].Argv, wantDaemon)
			}
		})
	}
}

func TestGolangAdapterSelective(t *testing.T) {
	t.Run("Phase1", func(t *testing.T) {
		runner := &recordingGuest{}
		req := CheckRequest{
			WorkspaceRoot:           t.TempDir(),
			ImpactedTests:           []string{"./internal/changed"},
			ZeroEdgeTests:           []string{"./internal/untouched"},
			SerializedDaemonPattern: "^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)",
		}
		var err error
		requireProductionStubPanic(t, "HARNESS_U2_RED:TestGolangAdapterSelective/Phase1", func() {
			_, err = RunTwoPhaseGoTests(context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, []string{"-race"})
		})
		t.Run("BuildConstraintsAndTags", func(t *testing.T) {
			workspace := t.TempDir()
			for rel, content := range map[string]string{
				"go.mod":                    "module example.invalid/constraints\n\ngo 1.24.0\n",
				"linux/linux_test.go":       "//go:build linux\n\npackage linux\n",
				"windows/windows_test.go":   "//go:build windows\n\npackage windows\n",
				"tagged/tagged_test.go":     "//go:build integration\n\npackage tagged\n",
				"arm64/arm64_test.go":       "//go:build arm64\n\npackage arm64\n",
				"raceonly/raceonly_test.go": "//go:build race\n\npackage raceonly\n",
				"goflags/goflags_test.go":   "//go:build guesttag\n\npackage goflags\n",
			} {
				name := filepath.Join(workspace, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			runner := &recordingGuest{}
			request := CheckRequest{
				WorkspaceRoot: workspace,
				GOOS:          "linux",
				GOARCH:        "arm64",
				GOFLAGS:       "-tags=guesttag",
				ImpactedTests: []string{
					"./linux", "./windows", "./tagged", "./arm64", "./raceonly", "./goflags",
				},
			}
			if _, err := RunTwoPhaseGoTests(
				context.Background(), runner, AdapterTarget{ModuleRootRel: "."},
				request, []string{"-race", "-tags=integration"},
			); err != nil {
				t.Fatal(err)
			}
			if len(runner.specs) != 2 {
				t.Fatalf("executions=%d want phase 1 and serialized phase 2", len(runner.specs))
			}
			packages := runner.specs[0].Argv[len(runner.specs[0].Argv)-4:]
			if !slices.Equal(packages, []string{
				"./linux", "./tagged", "./arm64", "./raceonly",
			}) {
				t.Fatalf("Linux/tagged package partition=%#v", packages)
			}
		})
		t.Run("CommandLineTagsOverrideGOFLAGS", func(t *testing.T) {
			for _, tc := range []struct {
				name        string
				command     []string
				environment []string
				want        []string
			}{
				{
					name:        "command_line_wins",
					command:     []string{"-race", "-tags=integration"},
					environment: []string{"-tags=guesttag"},
					want:        []string{"integration", "race"},
				},
				{
					name:        "environment_used_without_override",
					command:     []string{"-race"},
					environment: []string{"-tags=guesttag"},
					want:        []string{"guesttag", "race"},
				},
				{
					name:        "last_command_line_value_wins",
					command:     []string{"-tags=first", "-tags", "last"},
					environment: []string{"-tags=guesttag"},
					want:        []string{"last"},
				},
				{
					name:        "empty_command_line_value_clears_environment",
					command:     []string{"-tags="},
					environment: []string{"-tags=guesttag"},
					want:        nil,
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if got := goTestBuildTags(tc.command, tc.environment); !slices.Equal(got, tc.want) {
						t.Fatalf("effective tags=%#v want %#v", got, tc.want)
					}
				})
			}
		})
		t.Run("ResolvedGuestContextFiltersVersionToolAndCGO", func(t *testing.T) {
			workspace := t.TempDir()
			for rel, content := range map[string]string{
				"go.mod":                  "module example.invalid/guest-context\n\ngo 1.25.0\n",
				"old/old_test.go":         "//go:build go1.24\n\npackage old\n",
				"new/new_test.go":         "//go:build go1.25\n\npackage newpkg\n",
				"cgo/cgo_test.go":         "//go:build cgo\n\npackage cgopkg\n",
				"nocgo/nocgo_test.go":     "//go:build !cgo\n\npackage nocgo\n",
				"tool/tool_test.go":       "//go:build amd64.v2\n\npackage tool\n",
				"nottool/nottool_test.go": "//go:build amd64.v3\n\npackage nottool\n",
			} {
				name := filepath.Join(workspace, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			packages := []string{"./old", "./new", "./cgo", "./nocgo", "./tool", "./nottool"}
			for _, tc := range []struct {
				name       string
				version    string
				cgoEnabled string
				toolTags   []string
				want       []string
			}{
				{
					name:       "older_no_cgo_v1",
					version:    "go1.24.6",
					cgoEnabled: "0",
					toolTags:   []string{"amd64.v1"},
					want:       []string{"./old", "./nocgo"},
				},
				{
					name:       "newer_cgo_v2",
					version:    "go1.25.1",
					cgoEnabled: "1",
					toolTags:   []string{"amd64.v1", "amd64.v2"},
					want:       []string{"./old", "./new", "./cgo", "./tool"},
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					releaseTags, err := goReleaseTags(tc.version)
					if err != nil {
						t.Fatal(err)
					}
					filtered, err := filterBuildableGoPackages(
						CheckRequest{
							WorkspaceRoot: workspace, GOOS: "linux", GOARCH: "amd64",
							GOVERSION: tc.version, CGOEnabled: tc.cgoEnabled,
							GoReleaseTags: releaseTags, GoToolTags: tc.toolTags,
							GoEnvironmentResolved: true,
						},
						AdapterTarget{ModuleRootRel: "."}, packages, nil,
					)
					if err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(filtered, tc.want) {
						t.Fatalf("filtered packages=%#v want %#v", filtered, tc.want)
					}
				})
			}
		})
		t.Run("UnknownEnvironmentUsesFullSuite", func(t *testing.T) {
			runner := &unknownGoEnvironmentGuest{}
			req := CheckRequest{
				WorkspaceRoot: t.TempDir(),
				ImpactedTests: []string{"./internal/changed"},
				ZeroEdgeTests: []string{"./internal/untouched"},
			}
			if _, err := (GolangAdapter{}).RunIsolatedLinuxChecks(
				context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req,
			); err != nil {
				t.Fatal(err)
			}
			if len(runner.specs) != 2 || !slices.Contains(runner.specs[0].Argv, "./...") {
				t.Fatalf("unknown environment did not use unfiltered suite: %#v", runner.specs)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(runner.specs) != 3 {
			t.Fatalf("expected impacted, zero-edge, and serialized invocations, got %#v", runner.specs)
		}
		if !slices.Equal(runner.specs[0].Argv, []string{"go", "test", "-race", "-p", "2", "-timeout=20m", "-json", "-count=1", "-skip", req.SerializedDaemonPattern, "./internal/changed"}) {
			t.Fatalf("unexpected impacted argv: %#v", runner.specs[0].Argv)
		}
		if !slices.Equal(runner.specs[1].Argv, []string{"go", "test", "-race", "-p", "2", "-timeout=20m", "-json", "-skip", req.SerializedDaemonPattern, "./internal/untouched"}) {
			t.Fatalf("unexpected zero-edge argv: %#v", runner.specs[1].Argv)
		}
	})
	t.Run("ExplicitParallelism", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			flags []string
			want  []string
		}{
			{name: "separate", flags: []string{"-race", "-p", "3"}, want: []string{"go", "test", "-race", "-p", "3"}},
			{name: "equals", flags: []string{"-race", "-p=3"}, want: []string{"go", "test", "-race", "-p=3"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				runner := &recordingGuest{}
				req := CheckRequest{
					WorkspaceRoot:           t.TempDir(),
					ImpactedTests:           []string{"./internal/changed"},
					SerializedDaemonPattern: "daemon-pattern",
				}
				if _, err := RunTwoPhaseGoTests(context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, tc.flags); err != nil {
					t.Fatal(err)
				}
				wantPhase1 := append(slices.Clone(tc.want), "-timeout=20m", "-json", "-count=1", "-skip", req.SerializedDaemonPattern, "./internal/changed")
				wantDaemon := []string{"go", "test", "-race", "-timeout=20m", "-json", "-p", "1", "-count=1", "-run", req.SerializedDaemonPattern, "./..."}
				if len(runner.specs) != 2 {
					t.Fatalf("expected phase 1 and daemon invocations, got %#v", runner.specs)
				}
				if !slices.Equal(runner.specs[0].Argv, wantPhase1) {
					t.Fatalf("phase 1 lost explicit parallelism: got %#v want %#v", runner.specs[0].Argv, wantPhase1)
				}
				if !slices.Equal(runner.specs[1].Argv, wantDaemon) {
					t.Fatalf("daemon lane must contain only -p 1: got %#v want %#v", runner.specs[1].Argv, wantDaemon)
				}
			})
		}
	})
	t.Run("ExplicitTimeout", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			flags []string
		}{
			{name: "separate", flags: []string{"-race", "-timeout", "7m"}},
			{name: "equals", flags: []string{"-race", "-timeout=7m"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				runner := &recordingGuest{}
				req := CheckRequest{
					WorkspaceRoot:           t.TempDir(),
					ImpactedTests:           []string{"./internal/changed"},
					SerializedDaemonPattern: "daemon-pattern",
				}
				if _, err := RunTwoPhaseGoTests(context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, tc.flags); err != nil {
					t.Fatal(err)
				}
				wantPhase1 := append([]string{"go", "test"}, tc.flags...)
				wantPhase1 = append(wantPhase1, "-p", "2", "-json", "-count=1", "-skip", req.SerializedDaemonPattern, "./internal/changed")
				wantDaemon := append([]string{"go", "test"}, tc.flags...)
				wantDaemon = append(wantDaemon, "-json", "-p", "1", "-count=1", "-run", req.SerializedDaemonPattern, "./...")
				if len(runner.specs) != 2 {
					t.Fatalf("expected phase 1 and daemon invocations, got %#v", runner.specs)
				}
				if !slices.Equal(runner.specs[0].Argv, wantPhase1) {
					t.Fatalf("phase 1 lost explicit timeout: got %#v want %#v", runner.specs[0].Argv, wantPhase1)
				}
				if !slices.Equal(runner.specs[1].Argv, wantDaemon) {
					t.Fatalf("daemon lane lost explicit timeout: got %#v want %#v", runner.specs[1].Argv, wantDaemon)
				}
			})
		}
	})
	t.Run("FullFallback", func(t *testing.T) {
		runner := &recordingGuest{}
		req := CheckRequest{
			WorkspaceRoot:           t.TempDir(),
			ImpactedTests:           []string{"./internal/changed"},
			ZeroEdgeTests:           []string{"./internal/untouched"},
			FullSuiteFallback:       true,
			SerializedDaemonPattern: "^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)",
		}
		var err error
		requireProductionStubPanic(t, "HARNESS_U2_RED:TestGolangAdapterSelective/FullFallback", func() {
			_, err = RunTwoPhaseGoTests(context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, nil)
		})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"go", "test", "-p", "2", "-timeout=20m", "-json", "-count=1", "-skip", req.SerializedDaemonPattern, "./..."}
		if len(runner.specs) != 2 || !slices.Equal(runner.specs[0].Argv, want) {
			t.Fatalf("full-suite fallback argv=%#v want %#v", runner.specs, want)
		}
	})
	t.Run("JSON", func(t *testing.T) {
		raw := []byte("{\"Action\":\"fail\",\"Package\":\"example/one\",\"Elapsed\":0.1}\n" +
			"{\"Action\":\"output\",\"Package\":\"example/two\",\"Output\":\"WARNING: DATA RACE\\n\"}\n" +
			"{\"Action\":\"output\",\"Package\":\"example/three\",\"Output\":\"timeout is a supported setting\\n\"}\n" +
			"{\"Action\":\"pass\",\"Package\":\"example/clean\",\"Elapsed\":0.2}\r\n" +
			"{malformed after CRLF}\n")
		var summary GoTestFailureSummary
		var err error
		requireProductionStubPanic(t, "HARNESS_U2_RED:TestGolangAdapterSelective/JSON", func() {
			summary, err = ParseGoTestJSON(raw)
		})
		if err == nil {
			t.Fatal("LF-only parser accepted CR-framed JSON")
		}
		if !slices.Equal(summary.FailedPackages, []string{"example/one"}) || !summary.HasDataRace || summary.HasBuildOrTimeoutError {
			t.Fatalf("unexpected JSON summary: %#v", summary)
		}
	})
	t.Run("JSONTimeoutMarker", func(t *testing.T) {
		raw := []byte("{\"Action\":\"output\",\"Package\":\"example/timeout\",\"Output\":\"panic: test timed out after 30s\\n\"}\n")
		summary, err := ParseGoTestJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !summary.HasBuildOrTimeoutError {
			t.Fatalf("actual Go timeout marker was not classified: %#v", summary)
		}
	})
	t.Run("JSONFailedTestsAndPackageOutput", func(t *testing.T) {
		secret := "xoxb-" + strings.Repeat("S", 64)
		events := []struct {
			Action  string `json:"Action"`
			Package string `json:"Package"`
			Test    string `json:"Test,omitempty"`
			Output  string `json:"Output,omitempty"`
		}{
			{Action: "run", Package: "example/fail", Test: "TestEarly"},
			{Action: "output", Package: "example/fail", Test: "TestEarly", Output: "early assertion: got 1 want 2 " + secret + "\n"},
			{Action: "fail", Package: "example/fail", Test: "TestEarly"},
			{Action: "output", Package: "example/fail", Test: "TestLater", Output: strings.Repeat("benign-", 2<<10)},
			{Action: "pass", Package: "example/fail", Test: "TestLater"},
			{Action: "fail", Package: "example/fail"},
		}
		raw := encodeGoTestEvents(t, events)

		summary, err := ParseGoTestJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(summary.FailedTests, []string{"TestEarly"}) {
			t.Fatalf("unexpected failed tests: %#v", summary.FailedTests)
		}
		excerpt := summary.FailedPackageOutput["example/fail"]
		for _, want := range []string{"early assertion", "[REDACTED]"} {
			if !strings.Contains(excerpt, want) {
				t.Fatalf("package excerpt missing %q: %s", want, excerpt)
			}
		}
		if strings.Contains(excerpt, secret) || len(excerpt) > goTestPackageDiagnosticBytes {
			t.Fatalf("package excerpt is not redacted and capped: %d bytes", len(excerpt))
		}
		if strings.Contains(excerpt, "benign-benign") {
			t.Fatalf("passing test output displaced failed test diagnostics: %s", excerpt)
		}
	})
	t.Run("NonzeroDiagnostic", func(t *testing.T) {
		secret := "xoxb-" + strings.Repeat("S", 64)
		framePrefix := `{"Action":"output","Package":"example/fail","Output":"` +
			strings.Repeat("p", 1024) + secret
		frameSuffix := `"}` + "\n" +
			`{"Action":"fail","Package":"example/fail","Elapsed":0.1}` + "\n"
		trailing := strings.Repeat(
			"t",
			goTestDiagnosticTailBytes+16-len(secret)-len(frameSuffix),
		)
		stdout := framePrefix + trailing + frameSuffix
		runner := &recordingGuest{result: procexec.ExecResult{
			Stdout:   []byte(stdout),
			ExitCode: 1,
		}}
		_, err := runGoTestJSON(
			context.Background(),
			runner,
			AdapterTarget{ModuleRootRel: "."},
			t.TempDir(),
			[]string{"go", "test", "-json", "./example/fail"},
		)
		if err == nil {
			t.Fatal("nonzero command unexpectedly passed")
		}
		diagnostic := err.Error()
		for _, want := range []string{"example/fail", "stdout tail", "[REDACTED]"} {
			if !strings.Contains(diagnostic, want) {
				t.Fatalf("diagnostic missing %q: %s", want, diagnostic)
			}
		}
		for _, unwanted := range []string{secret, strings.Repeat("S", 32)} {
			if strings.Contains(diagnostic, unwanted) {
				t.Fatalf("diagnostic contains unbounded or unredacted output %q: %s", unwanted, diagnostic)
			}
		}
		if !utf8.ValidString(diagnostic) {
			t.Fatal("diagnostic is not valid UTF-8")
		}
		if len(diagnostic) > goTestDiagnosticTailBytes+goTestStderrTailBytes+2048 {
			t.Fatalf("diagnostic is not bounded: %d bytes", len(diagnostic))
		}
	})
	t.Run("SevenPackageDiagnosticsSurvivePassingTail", func(t *testing.T) {
		type event struct {
			Action  string `json:"Action"`
			Package string `json:"Package"`
			Test    string `json:"Test,omitempty"`
			Output  string `json:"Output,omitempty"`
		}
		var events []event
		for i := 1; i <= 7; i++ {
			pkg := fmt.Sprintf("example/fail%d", i)
			test := fmt.Sprintf("TestFailure%d", i)
			events = append(events,
				event{Action: "output", Package: pkg, Test: test, Output: fmt.Sprintf("assertion failure marker %d\n", i)},
				event{Action: "fail", Package: pkg, Test: test},
				event{Action: "fail", Package: pkg},
			)
		}
		events = append(events, event{
			Action:  "output",
			Package: "example/passing",
			Test:    "TestBenignTail",
			Output:  strings.Repeat("benign passing tail\n", 1024),
		})
		runner := &recordingGuest{result: procexec.ExecResult{
			Stdout:   encodeGoTestEvents(t, events),
			ExitCode: 1,
		}}
		summary, err := runGoTestJSON(
			context.Background(),
			runner,
			AdapterTarget{ModuleRootRel: "."},
			t.TempDir(),
			[]string{"go", "test", "-json", "./..."},
		)
		if err == nil {
			t.Fatal("nonzero command unexpectedly passed")
		}
		diagnostic := err.Error()
		for _, want := range []string{"failed tests:", "failed package output:", "TestFailure1", "TestFailure7"} {
			if !strings.Contains(diagnostic, want) {
				t.Fatalf("diagnostic missing %q: %s", want, diagnostic)
			}
		}
		for i := 1; i <= 7; i++ {
			pkg := fmt.Sprintf("example/fail%d", i)
			marker := fmt.Sprintf("assertion failure marker %d", i)
			if !strings.Contains(diagnostic, "["+pkg+"]") || !strings.Contains(diagnostic, marker) {
				t.Fatalf("diagnostic lost %s failure excerpt: %s", pkg, diagnostic)
			}
		}
		if len(summary.FailedPackages) != 7 || len(summary.FailedTests) != 7 {
			t.Fatalf("unexpected failure summary: %#v", summary)
		}
	})
	t.Run("HugeNonzeroStderrDiagnostic", func(t *testing.T) {
		secret := "xoxb-1234567890STDERRSECRET"
		finalMarker := "FINAL_STDERR_FAILURE_MARKER"
		runner := &recordingGuest{result: procexec.ExecResult{
			Stdout:   []byte("{\"Action\":\"fail\",\"Package\":\"example/fail\",\"Elapsed\":0.1}\n"),
			Stderr:   []byte(strings.Repeat("stderr-output-", 16<<10) + secret + "\n" + finalMarker),
			ExitCode: 1,
		}}
		_, err := runGoTestJSON(
			context.Background(),
			runner,
			AdapterTarget{ModuleRootRel: "."},
			t.TempDir(),
			[]string{"go", "test", "-json", "./example/fail"},
		)
		if err == nil {
			t.Fatal("nonzero command unexpectedly passed")
		}
		diagnostic := err.Error()
		if strings.Contains(diagnostic, secret) {
			t.Fatalf("diagnostic contains stderr secret: %s", diagnostic)
		}
		if !strings.Contains(diagnostic, finalMarker) {
			t.Fatalf("diagnostic lost final stderr marker: %s", diagnostic)
		}
		if !utf8.ValidString(diagnostic) {
			t.Fatal("diagnostic is not valid UTF-8")
		}
		if len(diagnostic) > goTestDiagnosticTailBytes+goTestStderrTailBytes+2048 {
			t.Fatalf("diagnostic is not bounded: %d bytes", len(diagnostic))
		}
	})
	t.Run("ExecutionErrorSurvivesMalformedFrame", func(t *testing.T) {
		execCause := errors.New("guest process unavailable")
		runner := &recordingGuest{
			result: procexec.ExecResult{Stdout: []byte(
				"{\"Action\":\"fail\",\"Package\":\"example/partial\"}\n" +
					"{malformed-frame}\n",
			)},
			err: execCause,
		}
		summary, err := runGoTestJSON(
			context.Background(),
			runner,
			AdapterTarget{ModuleRootRel: "."},
			t.TempDir(),
			[]string{"go", "test", "-json", "./..."},
		)
		if err == nil {
			t.Fatal("execution and parse failures unexpectedly passed")
		}
		if !errors.Is(err, execCause) {
			t.Fatalf("execution cause was lost: %v", err)
		}
		if !strings.Contains(err.Error(), "parse go test json") {
			t.Fatalf("parse diagnostic was lost: %v", err)
		}
		if !slices.Equal(summary.FailedPackages, []string{"example/partial"}) {
			t.Fatalf("partial summary was lost: %#v", summary)
		}
	})
	t.Run("Retry", func(t *testing.T) {
		pattern := "^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)"
		for _, tc := range []struct {
			name             string
			serializedDaemon []bool
			selectionFlag    string
		}{
			{name: "standard"},
			{name: "serialized", serializedDaemon: []bool{true}, selectionFlag: "-run"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				runner := &recordingGuest{}
				req := CheckRequest{
					WorkspaceRoot:           t.TempDir(),
					SerializedDaemonPattern: pattern,
				}
				var err error
				requireProductionStubPanic(t, "HARNESS_U2_RED:TestGolangAdapterSelective/Retry/"+tc.name, func() {
					_, err = RunIsolatedPackageRetry(
						context.Background(),
						runner,
						AdapterTarget{ModuleRootRel: "."},
						req,
						"./internal/flake",
						[]string{"-race"},
						tc.serializedDaemon...,
					)
				})
				if err != nil {
					t.Fatal(err)
				}
				selectionFlag := tc.selectionFlag
				if selectionFlag == "" {
					selectionFlag = "-skip"
				}
				want := []string{"go", "test", "-race", "-timeout=20m", "-json", "-p", "1", "-count=1", selectionFlag, pattern, "./internal/flake"}
				if len(runner.specs) != 1 || !slices.Equal(runner.specs[0].Argv, want) {
					t.Fatalf("retry must preserve the failing lane flags: got %#v want %#v", runner.specs, want)
				}
			})
		}
		t.Run("ExplicitTimeout", func(t *testing.T) {
			for _, flags := range [][]string{
				{"-race", "-timeout", "7m"},
				{"-race", "-timeout=7m"},
			} {
				runner := &recordingGuest{}
				req := CheckRequest{
					WorkspaceRoot:           t.TempDir(),
					SerializedDaemonPattern: pattern,
				}
				if _, err := RunIsolatedPackageRetry(
					context.Background(),
					runner,
					AdapterTarget{ModuleRootRel: "."},
					req,
					"./internal/flake",
					flags,
				); err != nil {
					t.Fatal(err)
				}
				want := append([]string{"go", "test"}, flags...)
				want = append(want, "-json", "-p", "1", "-count=1", "-skip", pattern, "./internal/flake")
				if len(runner.specs) != 1 || !slices.Equal(runner.specs[0].Argv, want) {
					t.Fatalf("retry replaced explicit timeout: got %#v want %#v", runner.specs, want)
				}
			}
		})
	})
}

func encodeGoTestEvents(t *testing.T, events any) []byte {
	t.Helper()
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, string(item))
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func TestSerializedDaemonLane(t *testing.T) {
	runner := &recordingGuest{}
	req := CheckRequest{WorkspaceRoot: t.TempDir()}
	var err error
	requireProductionStubPanic(t, "HARNESS_U2_RED:TestSerializedDaemonLane", func() {
		_, err = RunTwoPhaseGoTests(context.Background(), runner, AdapterTarget{ModuleRootRel: "."}, req, []string{"-race"})
	})
	if err != nil {
		t.Fatal(err)
	}
	defaultPattern := "^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)"
	wantStandard := []string{"go", "test", "-race", "-p", "2", "-timeout=20m", "-json", "-count=1", "-skip", defaultPattern, "./..."}
	wantDaemon := []string{"go", "test", "-race", "-timeout=20m", "-json", "-p", "1", "-count=1", "-run", defaultPattern, "./..."}
	if len(runner.specs) != 2 {
		t.Fatalf("expected standard and serialized invocations, got %#v", runner.specs)
	}
	if !slices.Equal(runner.specs[0].Argv, wantStandard) {
		t.Fatalf("standard argv=%#v want %#v", runner.specs[0].Argv, wantStandard)
	}
	if !slices.Equal(runner.specs[1].Argv, wantDaemon) {
		t.Fatalf("serialized lane argv=%#v want %#v", runner.specs[1].Argv, wantDaemon)
	}
}

func TestWSLContainedCache(t *testing.T) {
	workspace := t.TempDir()
	snapshot := "/tmp/gsd-ci-fixture"
	wslWorkspace := filepath.ToSlash(filepath.Clean(workspace))
	if runtime.GOOS == "windows" {
		var err error
		wslWorkspace, err = windowsPathToWSL(workspace)
		if err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	requireProductionStubPanic(t, "HARNESS_U2_RED:TestWSLContainedCache", func() {
		cacheRoot := containedWSLGuestCacheRoot(workspace)
		env = containedWSLGuestEnvironment(cacheRoot, snapshot, ChildEnvironment(workspace))
	})
	joined := strings.Join(env, "\n")
	cacheRoot := path.Join(wslWorkspace, ".gsd/runtime/preprci-wsl-cache", guestPathID(workspace))
	for _, want := range []string{
		"GOCACHE=" + path.Join(cacheRoot, "go-build"),
		"GOMODCACHE=" + path.Join(cacheRoot, "pkg/mod"),
		"GOPATH=" + path.Join(cacheRoot, "gopath"),
		"GIT_CEILING_DIRECTORIES=" + path.Dir(snapshot),
	} {
		if !strings.Contains(joined, want+"\n") && !strings.HasSuffix(joined, want) {
			t.Fatalf("persistent contained cache missing %q in %q", want, joined)
		}
	}
	if strings.Contains(cacheRoot, snapshot) || strings.Contains(joined, "/var/tmp/") {
		t.Fatalf("WSL cache escaped the original workspace: %q", joined)
	}
	if strings.Contains(joined, snapshot+"/.gsd/runtime/tmp/gocache") || strings.Contains(joined, snapshot+"/.gsd/runtime/tmp/gomodcache") {
		t.Fatalf("WSL cache is still inside the ephemeral snapshot: %q", joined)
	}
}

func requireProductionStubPanic(t *testing.T, marker string, call func()) {
	t.Helper()
	defer func() {
		got := recover()
		if got == nil {
			return
		}
		if fmt.Sprint(got) != marker {
			t.Fatalf("%s: wrong production stub marker: %v", marker, got)
		}
		t.Fatalf("%s", marker)
	}()
	call()
}
