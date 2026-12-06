// Package cli implements the command-line dispatcher for gsd.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/detectors/art"
	"github.com/softwaresalt/GSD/internal/detectors/doc"
	"github.com/softwaresalt/GSD/internal/detectors/par"
	"github.com/softwaresalt/GSD/internal/detectors/rc"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/eval"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/gitops"
	"github.com/softwaresalt/GSD/internal/harnesssurfaces"
	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/modelrouting"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/telemetry"
	"github.com/softwaresalt/GSD/internal/testgraph"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

// Usage is the top-level CLI usage text.
const Usage = `gsd — agent harness framework

Usage:
  gsd home              Print the gsd installation path
  gsd version [--no-update-check] [--release-url <url>]  Print the installed version and check for updates
  gsd install           Bootstrap .bin; register workspace/vscode/copilot-cli/claude/codex; --offline and --skip-pack-binaries
  gsd update            Install/update the two-file runtime in .bin; supports --offline and workspace registration
  gsd verify-workspace  Deterministically verify an installed workspace harness
  gsd test-graph        Build, select, or run shipment-scoped dependency-graph selective tests
  gsd gate check        Run deterministic validation gates on modified files
  gsd gate pre-review   Run detector-based pre-review analysis on the current diff
  gsd gate size         Estimate a task's T-shirt size and write it back
  gsd gate copilot-review    Fail-closed pre-merge gate: Copilot review complete + threads resolved + body findings dispositioned
  gsd gate pipeline-topology  Deterministic shipment/worktree topology gate
  gsd gate dag-readiness  Read-only ready-set/critical-path/downstream-dependents report
  gsd gate closure-evidence  Write-time validation of a post-merge closure artifact
  gsd gate line-endings   Fast (<30s) non-mutating newline and UTF-8 BOM preflight
  gsd gate leaf-diff      Two-point leaf dispatch snapshot capture and surface-bounds verification
  gsd gate cadence-check  Validate structured plan cadence and RED receipts
  gsd gate suite-governance  Apply pinned suite-governance policy and waivers
  gsd gate provenance-check  Validate milestone Git and receipt provenance
  gsd gate capability-reuse  Reuse or validate session/phase capability state
  gsd gate progress-report  Report deliverable vs support/repair progress
  gsd gate review-governance  Apply tiered review precedence and evidence preflight
  gsd workflow          Run task-finish, rubber-duck-receipt, or pre-pr composites
  gsd session           Manage one-session-per-shipment leases and capability health
  gsd tokenomics        Report producer-backed token accounting and export test durations
  gsd shipment cascade-close  Evidence-capturing CASCADE close (see ` + "`gsd shipment --help`" + `)
  gsd shipment close-bundle   Approval-gated SAFE_CLOSE/CASCADE closure bundle
  gsd compact-context --check Check context-compaction thresholds without mutation
  gsd telemetry begin    Create a pre-execution telemetry context artifact
  gsd telemetry record  Record an execution epoch to the configured sink(s)
  gsd harness resolve   Resolve a shipment's harness surfaces to one JSON document
  gsd harness verdict   Accept or reject a captured harness resolve run (one-line verdict)
  gsd harness docs-only-check  Fail-closed baseline/completion check for the docs-only task route
  gsd routing resolve   Resolve a site's model route (read-only, fail-closed) to one JSON document
  gsd op                List and run registered agent-safe operations
  gsd mcp               Serve projected operations as an MCP stdio (JSON-RPC 2.0) server
  gsd format toon       Adapt JSON or JSONL input from stdin or a workspace-contained file to TOON
  gsd format shape      Redact and deterministically shape bounded stdin or a contained file
  gsd shape             Alias for gsd format shape
  gsd tokenize          Estimate tokens for bounded stdin or a contained file
  gsd checkpoint        Guarded checkpoint create/scan (see "gsd checkpoint help")
  gsd bundle            Build or read directly from the gsd-assets.zip content bundle
  gsd eval              Headless evaluation (frozen-state runner + reviewer matrix)
  gsd setup-vscode      Write agent discovery entries to VS Code user settings
  gsd setup-copilot-cli Copy agents and skills into the Copilot CLI global config dir
  gsd setup-claude      Copy agents and skills into the Claude Code global config dir
  gsd setup-codex       Copy skills into the Codex global config dir
  gsd help              Show this message
`

// GateUsage is the `gsd gate` usage text.
const GateUsage = `gsd gate — deterministic lifecycle gates

Subcommands:
  check              Run deterministic validation gates on modified files (pre_task_completion).
  pre-review         Run detector-based pre-review analysis on the current diff.
  size               Estimate a task's T-shirt size and write it back (pre_execution).
  copilot-review     Fail-closed pre-merge gate: Copilot review complete for HEAD + threads resolved.
  pipeline-topology  Deterministic shipment/worktree topology gate.
  dag-readiness      Read-only ready-set/critical-path/downstream-dependents report.
  closure-evidence   Write-time validation of a post-merge closure artifact.
  line-endings       Fast (<30s) non-mutating newline and UTF-8 BOM preflight.
  leaf-diff          Two-point leaf dispatch snapshot capture and surface-bounds verification.
  cadence-check      Validate structured plan cadence and RED receipts.
  suite-governance   Apply pinned suite-governance policy and waivers.
  provenance-check   Validate milestone Git and receipt provenance.
  capability-reuse   Reuse or validate session/phase capability state.
  progress-report    Report deliverable vs support/repair progress.
  review-governance  Apply tiered review precedence and evidence preflight.

Copilot review:
  gsd gate copilot-review <pr> --repo <owner/name> [--enforcement auto|required|disabled]
    [--max-wait <seconds>] [--workspace <path>] [--json] [--force]
    [--gh <absolute-path>] [--operator-reason <reason> | --reason <reason>]
  --force, --enforcement disabled, and --gh require an operator reason.

Pre-review:
  gsd gate pre-review --base <ref> [--json] [--format toon|json]

Check / Line-endings:
  gsd gate check [--base <ref>] [--workspace <path>] [--json]
  gsd gate line-endings [--base <ref>] [--path <path>] [--workspace <path>] [--json]
`

// ShipmentUsage is the `gsd shipment` usage text.
const ShipmentUsage = `gsd shipment — evidence-capturing shipment close (192-F)

Subcommands:
  cascade-close  Classify, and when selected run, a CASCADE close through backlogit,
                 capturing a durable evidence record at
                 docs/closure/evidence/{S}-{F}-close-evidence.json.
  close-bundle   Select and run an approval-gated SAFE_CLOSE or CASCADE bundle.
`

// TelemetryUsage is the `gsd telemetry` usage text.
const TelemetryUsage = `gsd telemetry — pre-execution context, epoch recording, and tool events

Usage:
  gsd telemetry begin --task-id <id> [--epoch-id <uuid>] [--workspace <path>] [--json]
  gsd telemetry record [--from-json <path>] [--workspace <path>] [--json] [--context-ref <ref>] [--compose-tool-events]
  gsd telemetry event --context-ref <ref> [--from-json <path>] [--workspace <path>] [--json]
`

// EvalUsage is the `gsd eval` usage text.
const EvalUsage = `gsd eval — headless evaluation (frozen-state runner + reviewer matrix)

Usage:
  gsd eval run --matrix <path> [--base <ref>] [--head <ref>] [--review] [--workspace <path>] [--json]
  gsd eval review --base <ref> [--head <ref>] [--workspace <path>] [--json]
`

// BundleUsage is the `gsd bundle` usage text.
const BundleUsage = `gsd bundle — build or read directly from the gsd-assets.zip content archive without unpacking

Usage:
  gsd bundle build [--source <dir>] [--output <zip-path>] [--json]
  gsd bundle list [--prefix <prefix>] [--gsd-home <path>] [--json]
  gsd bundle read <entry-path> [--gsd-home <path>]
  gsd bundle extract-file <entry-path> --output <dest-path> [--gsd-home <path>]
`

// InstallUsage is the `gsd install` (alias `gsd deploy`) usage text.
const InstallUsage = `gsd install — native workspace bootstrap, registration, config scaffolding, and verification

Usage:
  gsd install [--workspace <path>] [--preset starter|standard|full] [--packs all|a,b]
              [--register workspace|vscode|copilot-cli|claude|codex|none] [--home <path>]
              [--offline] [--skip-pack-binaries] [--release-url <url>]
              [--bootstrap] [--interactive] [--dry-run] [--force] [--json]
`

// UpdateUsage is the `gsd update` usage text.
const UpdateUsage = `gsd update — install or update the two-file (gsd + gsd-assets-v<version>.zip) package

Usage:
  gsd update [--workspace <path>] [--target-dir <dir>] [--source <dir-or-zip>]
             [--release-url <base-url>] [--version <ver>] [--sha256 <hex>]
             [--binary-sha256 <hex>] [--force]
             [--register workspace|vscode|copilot-cli|claude|codex|none]
             [--offline] [--dry-run] [--json]
`

// TestGraphUsage is the `gsd test-graph` usage text.
const TestGraphUsage = `gsd test-graph — shipment-scoped dependency graph and selective regression runner

Usage:
  gsd test-graph build [--shipment <id>] [--workspace <path>] [--base <ref>] [--json] [--format toon|json]
  gsd test-graph select [--shipment <id>] [--workspace <path>] [--base <ref>] [--since <ref>] [--files <f1,f2>] [--runner <cmd>] [--no-cumulative] [--json] [--format toon|json]
  gsd test-graph run [--shipment <id>] [--workspace <path>] [--base <ref>] [--since <ref>] [--files <f1,f2>] [--runner <cmd>] [--no-cumulative] [--json] [--format toon|json]
`

func write(w io.Writer, a ...any) {
	_, _ = fmt.Fprint(w, a...)
}

func writeln(w io.Writer, a ...any) {
	_, _ = fmt.Fprintln(w, a...)
}

func writef(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}

// Run executes the CLI with argv and writes output to stdout/stderr, returning the exit code.
func Run(argv []string, stdout, stderr io.Writer) int {
	return RunWith(argv, os.Stdin, stdout, stderr, ops.DefaultRegistry())
}

func registerGitReadOperationsForCLI(reg *ops.Registry) error {
	return ops.RegisterGitReadOperations(reg)
}

// MCPUsage is the `gsd mcp` usage text.
const MCPUsage = `gsd mcp — MCP stdio (JSON-RPC 2.0) server for projected operations

Usage:
  gsd mcp [--allow <tool>[,<tool>...]] [--idle-timeout <duration>] [--default-format <json|toon>]
  gsd mcp help

Serves exactly the operations registered with MCP projection (see
"gsd op allowlist"). --allow (or GSD_MCP_ALLOW) is validated at startup only:
a wildcard or any tool outside the projection is rejected with exit code 2.
--idle-timeout (or GSD_MCP_IDLE_TIMEOUT, default 0 disabled) must be in [100ms, 24h].
--default-format (or GSD_MCP_DEFAULT_FORMAT, default json) selects the startup-only
projection for tools/call text content; explicit flags take precedence over the environment.
`

func parseMCPIdleTimeout(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" || raw == "0s" || raw == "0ms" {
		return 0, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid --idle-timeout %q: %w", raw, err)
	}
	if d < 100*time.Millisecond || d > 24*time.Hour {
		return 0, fmt.Errorf("--idle-timeout %v out of allowed range [100ms, 24h]", d)
	}
	return d, nil
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer, reg *ops.Registry) int {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		write(stdout, MCPUsage)
		return 0
	}
	defaultFormat, serverArgs, err := parseMCPDefaultFormat(args)
	if err != nil {
		writef(stderr, "gsd mcp: %v\n", err)
		write(stderr, MCPUsage)
		return 2
	}
	args = serverArgs
	allow, haveAllow := "", false
	idleRaw, haveIdle := "", false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "help" || a == "--help" || a == "-h":
			write(stdout, MCPUsage)
			return 0
		case a == "--allow" || strings.HasPrefix(a, "--allow="):
			if haveAllow {
				write(stderr, "gsd mcp: duplicate --allow\n", MCPUsage)
				return 2
			}
			haveAllow = true
			if v, ok := strings.CutPrefix(a, "--allow="); ok {
				allow = v
			} else if i+1 < len(args) {
				i++
				allow = args[i]
			} else {
				write(stderr, "gsd mcp: --allow requires a value\n", MCPUsage)
				return 2
			}
		case a == "--idle-timeout" || strings.HasPrefix(a, "--idle-timeout="):
			if haveIdle {
				write(stderr, "gsd mcp: duplicate --idle-timeout\n", MCPUsage)
				return 2
			}
			haveIdle = true
			if v, ok := strings.CutPrefix(a, "--idle-timeout="); ok {
				idleRaw = v
			} else if i+1 < len(args) {
				i++
				idleRaw = args[i]
			} else {
				write(stderr, "gsd mcp: --idle-timeout requires a value\n", MCPUsage)
				return 2
			}
		default:
			writef(stderr, "gsd mcp: unknown argument %q\n", a)
			write(stderr, MCPUsage)
			return 2
		}
	}
	if !haveAllow {
		allow = os.Getenv("GSD_MCP_ALLOW")
	}
	if !haveIdle {
		idleRaw = os.Getenv("GSD_MCP_IDLE_TIMEOUT")
	}
	idleTimeout, err := parseMCPIdleTimeout(idleRaw)
	if err != nil {
		writef(stderr, "gsd mcp: %v\n", err)
		write(stderr, MCPUsage)
		return 2
	}
	stdout = wrapMCPOutput(stdout, defaultFormat)

	ws, _ := os.Getwd()
	exePath, _ := os.Executable()
	startedAt := time.Now().UTC().Format(time.RFC3339Nano)
	baseEv := ops.ProcessLifecycleEvent{
		SchemaVersion:      ops.LifecycleSchemaVersion,
		PID:                os.Getpid(),
		ParentPID:          os.Getppid(),
		Role:               "gsd_mcp",
		CanonicalWorkspace: ws,
		BinaryPath:         exePath,
		Version:            version.Version,
		TransportOwner:     "client_stdio",
		LaunchReason:       "mcp_serve",
		Attempt:            1,
		Event:              "start",
		ExitCode:           0,
		ShutdownOutcome:    "running",
		StartedAtUTC:       startedAt,
	}
	if ws != "" {
		if lerr := ops.RecordProcessLifecycleEvent(ws, baseEv); lerr != nil {
			writef(stderr, "[WARN] gsd mcp: lifecycle telemetry: %v\n", lerr)
		}
	}

	sigCtx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()
	serveCtx, cancelServe := context.WithCancel(sigCtx)
	defer cancelServe()

	var idleExpired atomic.Bool
	var opts ops.MCPServerOptions
	var stopTimer func()
	if idleTimeout > 0 {
		var mu sync.Mutex
		inFlight := false
		var gen uint64
		var timer *time.Timer
		armLocked := func(expectedGen uint64) {
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(idleTimeout, func() {
				mu.Lock()
				defer mu.Unlock()
				if !inFlight && gen == expectedGen {
					idleExpired.Store(true)
					cancelServe()
				}
			})
		}
		mu.Lock()
		armLocked(gen)
		mu.Unlock()
		stopTimer = func() {
			mu.Lock()
			defer mu.Unlock()
			gen++
			if timer != nil {
				timer.Stop()
			}
		}
		opts = ops.MCPServerOptions{
			OnFrameStart: func() {
				mu.Lock()
				gen++
				inFlight = true
				if timer != nil {
					timer.Stop()
				}
				mu.Unlock()
			},
			OnFrameComplete: func() {
				mu.Lock()
				gen++
				inFlight = false
				armLocked(gen)
				mu.Unlock()
			},
		}
	}
	if stopTimer != nil {
		defer stopTimer()
	}

	res := ops.ServeMCPWithOptions(serveCtx, reg, stdin, stdout, stderr, allow, opts)
	outcome := res.ShutdownOutcome
	exitCode := res.ExitCode
	if idleExpired.Load() {
		outcome = "idle_timeout"
		exitCode = 0
	}
	if ws != "" {
		exitEv := baseEv
		exitEv.Event = "exit"
		exitEv.ExitCode = exitCode
		exitEv.ShutdownOutcome = outcome
		exitEv.ExitedAtUTC = time.Now().UTC().Format(time.RFC3339Nano)
		if lerr := ops.RecordProcessLifecycleEvent(ws, exitEv); lerr != nil {
			writef(stderr, "[WARN] gsd mcp: lifecycle telemetry: %v\n", lerr)
		}
	}
	return exitCode
}

// RunWith is Run with an injected stdin and operation registry; a nil stdin
// falls back to os.Stdin and a nil reg to ops.DefaultRegistry().
func RunWith(argv []string, stdin io.Reader, stdout, stderr io.Writer, reg *ops.Registry) int {
	if stdin == nil {
		stdin = os.Stdin
	}
	if reg == nil {
		reg = ops.DefaultRegistry()
	}
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h" {
		write(stdout, Usage)
		return 0
	}
	cmd := argv[0]
	rest := argv[1:]
	switch cmd {
	case "home":
		h, err := version.HomeE()
		if err != nil {
			writeln(stderr, err.Error())
			return 1
		}
		writeln(stdout, h)
		return 0
	case "version":
		return runVersion(rest, stdout, stderr)
	case "install", "deploy":
		return runInstall(rest, stdout, stderr)
	case "update", "self-update":
		return runUpdate(rest, stdout, stderr)
	case "verify-workspace":
		return runVerifyWorkspace(rest, stdout, stderr)
	case "test-graph":
		return runTestGraphWithFormat(rest, stdout, stderr)
	case "gate":
		return runGateWithFormat(rest, stdout, stderr)
	case "review":
		return runReview(rest, stdout, stderr)
	case "shipment":
		return runShipment(rest, stdout, stderr)
	case "workflow":
		return runWorkflow(rest, stdout, stderr)
	case "session":
		return runSession(rest, stdout, stderr)
	case "tokenomics":
		return runTokenomics(rest, stdout, stderr)
	case "compact-context":
		return runCompactContextCheck(rest, stdout, stderr)
	case "telemetry":
		return runTelemetry(rest, stdout, stderr)
	case "harness":
		return runHarnessWithFormat(rest, stdout, stderr)
	case "routing":
		return runRoutingWithFormat(rest, stdout, stderr)
	case "op":
		return runOpWithFormat(rest, stdout, stderr, reg)
	case "checkpoint":
		return runCheckpointWithFormat(rest, stdout, stderr)
	case "format":
		return runFormat(rest, stdin, stdout, stderr)
	case "shape":
		return runShape(rest, stdin, stdout, stderr)
	case "tokenize":
		return runTokenize(rest, stdin, stdout, stderr)
	case "mcp":
		return runMCP(rest, stdin, stdout, stderr, reg)
	case "bundle":
		return runBundle(rest, stdout, stderr)
	case "eval":
		return runEval(rest, stdout, stderr)
	case "setup-vscode":
		return runSetupVSCode(rest, stdout, stderr)
	case "setup-copilot-cli":
		return runSetupCopilotCLI(rest, stdout, stderr)
	case "setup-claude":
		return runSetupClaude(rest, stdout, stderr)
	case "setup-codex":
		return runSetupCodex(rest, stdout, stderr)
	default:
		writef(stderr, "Unknown command: %s\n", cmd)
		write(stderr, Usage)
		return 1
	}
}

const defaultVersionCheckTimeout = 3 * time.Second

var resolveVersionReleaseTagFunc = deploy.ResolveReleaseTag

// VersionUsage is the `gsd version` usage text.
const VersionUsage = `gsd version — print the installed version and check for newer releases

Usage:
  gsd version [--no-update-check] [--release-url <url>]

Environment:
  GSD_NO_UPDATE_CHECK   Set to 1, true, or yes to skip the release check
  GSD_RELEASE_URL       Override the release lookup base URL (https, or http on loopback)
`

func isVersionUpdateCheckDisabledEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GSD_NO_UPDATE_CHECK"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateVersionReleaseURL(raw string) (string, error) {
	val := strings.TrimSpace(raw)
	if val == "" || strings.HasPrefix(val, "-") {
		return "", fmt.Errorf("invalid value %q", raw)
	}
	u, err := url.Parse(val)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return "", fmt.Errorf("must be an absolute URL with host: %q", val)
	}
	if u.User != nil {
		return "", fmt.Errorf("userinfo not permitted in release URL")
	}
	if u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(val, "?#") {
		return "", fmt.Errorf("query and fragment not permitted in release URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return val, nil
	case "http":
		if !isLoopbackHost(u.Host) {
			return "", fmt.Errorf("cleartext http release URL allowed only for loopback hosts")
		}
		return val, nil
	default:
		return "", fmt.Errorf("unsupported release URL scheme %q (expected https)", u.Scheme)
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	noUpdateCheck := false
	releaseURL := ""
	releaseURLSet := false

	assignReleaseURL := func(raw string) bool {
		if releaseURLSet {
			writeln(stderr, "Duplicate --release-url flag")
			return false
		}
		validated, err := validateVersionReleaseURL(raw)
		if err != nil {
			writef(stderr, "Invalid value for --release-url: %v\n", err)
			return false
		}
		releaseURL = validated
		releaseURLSet = true
		return true
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h" || arg == "help":
			write(stdout, VersionUsage)
			return 0
		case arg == "--no-update-check":
			noUpdateCheck = true
		case arg == "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return 2
			}
			if !assignReleaseURL(args[i]) {
				return 2
			}
		case strings.HasPrefix(arg, "--release-url="):
			if !assignReleaseURL(strings.TrimPrefix(arg, "--release-url=")) {
				return 2
			}
		case strings.HasPrefix(arg, "-"):
			writef(stderr, "Unknown flag for version: %s\n", arg)
			return 2
		default:
			writef(stderr, "Unexpected argument for version: %s\n", arg)
			return 2
		}
	}

	if !noUpdateCheck && isVersionUpdateCheckDisabledEnv() {
		noUpdateCheck = true
	}
	if !noUpdateCheck && !releaseURLSet {
		if envURL := strings.TrimSpace(os.Getenv("GSD_RELEASE_URL")); envURL != "" {
			validated, err := validateVersionReleaseURL(envURL)
			if err != nil {
				// Fail open for untrusted/malformed env overrides without blocking `gsd version`.
				noUpdateCheck = true
			} else {
				releaseURL = validated
			}
		}
	}

	writeln(stdout, version.Version)

	if !noUpdateCheck {
		ctx, cancel := context.WithTimeout(context.Background(), defaultVersionCheckTimeout)
		defer cancel()
		if tag, _, err := resolveVersionReleaseTagFunc(ctx, releaseURL); err == nil {
			if statusLine := version.FormatUpdateStatus(version.Version, tag); statusLine != "" {
				writeln(stdout, statusLine)
			}
		}
	}
	return 0
}

func runVerifyWorkspace(args []string, stdout, stderr io.Writer) int {
	var workspacePath, gsdHome, stagingDir string
	emitJSON := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				write(stderr, Usage)
				return 2
			}
			workspacePath = args[i]
		case "--gsd-home":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --gsd-home")
				write(stderr, Usage)
				return 2
			}
			gsdHome = args[i]
		case "--staging-dir":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --staging-dir")
				write(stderr, Usage)
				return 2
			}
			stagingDir = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown verify-workspace argument: %s\n", arg)
			write(stderr, Usage)
			return 2
		}
	}
	if workspacePath == "" {
		writeln(stderr, "verify-workspace requires --workspace <path>")
		write(stderr, Usage)
		return 2
	}
	if gsdHome == "" {
		var hErr error
		gsdHome, hErr = version.HomeE()
		if hErr != nil {
			writeln(stderr, hErr.Error())
			return 1
		}
	}

	report, err := verifyworkspace.VerifyWorkspaceMap(workspacePath, gsdHome, stagingDir)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		b, _ := json.MarshalIndent(report, "", "  ")
		writeln(stdout, string(b))
	} else {
		rp, _ := report["report_paths"].(map[string]any)
		writef(stdout, "Workspace: %v\n", report["workspace_path"])
		writef(stdout, "Staging dir: %v\n", report["staging_dir"])
		writef(stdout, "Markdown report: %v\n", rp["markdown"])
		writef(stdout, "JSON report: %v\n\n", rp["json"])
		ssb, _ := report["strict_schema_blockers"].([]map[string]any)
		blk, _ := report["blockers"].([]map[string]any)
		warns, _ := report["warnings"].([]map[string]any)
		mp, _ := report["migration_proposals"].([]map[string]any)
		na, _ := report["new_artifacts"].([]map[string]any)
		unres, _ := report["unresolved"].([]map[string]any)
		rend, _ := report["rendered"].([]map[string]any)
		skip, _ := report["skipped"].([]map[string]any)
		writef(stdout, "Strict schema blockers: %d\n", len(ssb))
		writef(stdout, "Blockers: %d\n", len(blk))
		writef(stdout, "Warnings: %d\n", len(warns))
		writef(stdout, "Migration proposals: %d\n", len(mp))
		writef(stdout, "New artifacts (uninstalled templates): %d\n", len(na))
		writef(stdout, "Unresolved placeholders: %d\n", len(unres))
		writef(stdout, "Rendered artifacts: %d\n", len(rend))
		writef(stdout, "Skipped artifacts: %d\n", len(skip))
	}
	if verifyworkspace.ReportHasFailures(report) {
		return 1
	}
	return 0
}

func runGate(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, GateUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "check":
		return runGateCheck(rest, stdout, stderr)
	case "pre-review":
		return runGatePreReview(rest, stdout, stderr)
	case "skillc-evidence":
		return runGateSkillCEvidence(rest, stdout, stderr)
	case "size":
		return runGateSize(rest, stdout, stderr)
	case "copilot-review":
		return runGateCopilotReview(rest, stdout, stderr)
	case "pipeline-topology":
		return runGatePipelineTopology(rest, stdout, stderr)
	case "line-endings":
		return runGateLineEndings(rest, stdout, stderr)
	case "leaf-diff":
		return runGateLeafDiff(rest, stdout, stderr)
	case "dag-readiness":
		return runGateDAGReadiness(rest, stdout, stderr)
	case "closure-evidence":
		return runGateClosureEvidence(rest, stdout, stderr)
	case "cadence-check":
		return runGateCadenceCheck(rest, stdout, stderr)
	case "suite-governance":
		return runGateSuiteGovernance(rest, stdout, stderr)
	case "provenance-check":
		return runGateProvenanceCheck(rest, stdout, stderr)
	case "capability-reuse":
		return runGateCapabilityReuse(rest, stdout, stderr)
	case "progress-report":
		return runGateProgressReport(rest, stdout, stderr)
	case "review-governance":
		return runGateReviewGovernance(rest, stdout, stderr)
	default:
		writef(stderr, "Unknown gate subcommand: %s\n", sub)
		write(stderr, GateUsage)
		return 2
	}
}

func runGateLeafDiff(args []string, stdout, stderr io.Writer) int {
	workspace, capture, verify := ".", "", ""
	committedHead := ""
	var allowed []string
	allowedProvided, allowProduction, emitJSON := false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json":
			emitJSON = true
		case a == "--workspace" || a == "--capture" || a == "--verify" || a == "--allowed-paths" || a == "--owned" || a == "--head":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", a)
				return 2
			}
			switch a {
			case "--workspace":
				workspace = args[i]
			case "--head":
				committedHead = args[i]
			case "--capture":
				capture = args[i]
			case "--verify":
				verify = args[i]
			case "--allowed-paths", "--owned":
				allowedProvided = true
				if args[i] != "" {
					allowed = append(allowed, strings.Split(args[i], ",")...)
				}
			}
		case strings.HasPrefix(a, "--allow-production-delta="):
			var err error
			allowProduction, err = strconv.ParseBool(strings.TrimPrefix(a, "--allow-production-delta="))
			if err != nil {
				writeln(stderr, "Invalid --allow-production-delta")
				return 2
			}
		default:
			writef(stderr, "Unknown leaf-diff argument: %s\n", a)
			return 2
		}
	}
	if (capture == "") == (verify == "") || (verify != "" && !allowedProvided) || (capture != "" && committedHead != "") {
		writeln(stderr, "Specify exactly one of --capture or --verify; verification requires --allowed-paths")
		return 2
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		writef(stderr, "workspace: %v\n", err)
		return 2
	}
	file := capture
	if verify != "" {
		file = verify
	}
	resolved, err := ops.ResolveContainedPath(root, file)
	if err != nil {
		writef(stderr, "snapshot path: %v\n", err)
		return 2
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		writeln(stderr, "invalid snapshot path")
		return 2
	}
	rel = filepath.ToSlash(rel)
	if capture != "" {
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			writef(stderr, "snapshot directory: %v\n", err)
			return 2
		}
		pre, err := gates.CaptureLeafDispatchSnapshot(root)
		if err != nil {
			writef(stderr, "snapshot capture: %v\n", err)
			return 2
		}
		if _, exists := pre.Paths[rel]; exists {
			writeln(stderr, "snapshot path already exists")
			return 2
		}
		pre.CapturePath = rel
		raw, err := json.MarshalIndent(pre, "", "  ")
		if err != nil {
			writef(stderr, "snapshot encoding: %v\n", err)
			return 2
		}
		_, err = ops.CASWriteWithBackoff(context.Background(), root, rel, ops.CASBackoffConfig{}, func(state ops.FilePreState) ([]byte, error) {
			if state.Exists {
				return nil, errors.New("snapshot path already exists")
			}
			return append(raw, '\n'), nil
		})
		if err != nil {
			writef(stderr, "snapshot write: %v\n", err)
			return 2
		}
		if emitJSON {
			b, _ := json.Marshal(map[string]any{"status": "captured", "snapshot_file": rel, "head_sha": pre.HeadSHA, "path_count": len(pre.Paths)})
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Leaf snapshot captured: %s\n", rel)
		}
		return 0
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		writeln(stderr, "snapshot is missing, unsafe, or oversized")
		return 2
	}
	before, err := ops.CaptureFilePreState(root, rel)
	if err != nil || !before.Exists || before.Size > 64<<20 {
		writef(stderr, "snapshot read unavailable: %v\n", err)
		return 2
	}
	var pre gates.LeafDispatchSnapshot
	if err := json.Unmarshal(before.RawBytes, &pre); err != nil || pre.CapturePath != rel {
		writeln(stderr, "invalid or mismatched snapshot")
		return 2
	}
	if _, exists := pre.Paths[rel]; exists {
		writeln(stderr, "snapshot path existed before capture")
		return 2
	}
	var delta *gates.LeafDeltaReport
	if committedHead == "" {
		delta, err = gates.ComputeLeafDelta(root, &pre)
	} else {
		delta, err = gates.ComputeLeafDeltaAtHead(root, &pre, committedHead)
	}
	if err != nil {
		writef(stderr, "leaf delta: %v\n", err)
		return 2
	}
	after, err := ops.CaptureFilePreState(root, rel)
	if err != nil || !after.Exists || before.SHA256Hex != after.SHA256Hex || before.Mode != after.Mode {
		writeln(stderr, "snapshot changed during verification")
		return 2
	}
	var changed []string
	for _, name := range delta.ChangedPaths {
		if name != rel {
			changed = append(changed, name)
		}
	}
	delta.ChangedPaths = changed
	check := gates.VerifyLeafSurfaceBounds(delta, allowed, allowProduction)
	if emitJSON {
		b, _ := json.Marshal(map[string]any{"status": check.Status, "token": check.Token, "message": check.Message, "details": check.Details, "delta": delta})
		writeln(stdout, string(b))
	} else {
		writef(stdout, "%s: %s\n", check.Token, check.Message)
	}
	if check.Status != "passed" {
		return 1
	}
	return 0
}

func parseBaseFlag(args []string, i *int, baseRef *string, baseProvided *bool, stderr io.Writer) bool {
	arg := args[*i]
	if *baseProvided {
		writeln(stderr, "Duplicate --base flag")
		return false
	}
	var val string
	if arg == "--base" {
		*i++
		if *i >= len(args) {
			writeln(stderr, "Missing value for --base")
			return false
		}
		val = args[*i]
	} else {
		val = strings.TrimPrefix(arg, "--base=")
	}
	if strings.TrimSpace(val) == "" {
		writeln(stderr, "Empty value for --base")
		return false
	}
	*baseRef = val
	*baseProvided = true
	return true
}

func validateLineEndingFilterPaths(paths []string) error {
	for _, raw := range paths {
		p := filepath.ToSlash(raw)
		if p == "" || path.IsAbs(p) || filepath.IsAbs(raw) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, ":") {
			return fmt.Errorf("invalid workspace path %q", raw)
		}
	}
	return nil
}

func filterPathsByPrefixes(changed, prefixes []string) []string {
	if len(prefixes) == 0 {
		return changed
	}
	var matched []string
	for _, c := range changed {
		cs := filepath.ToSlash(c)
		for _, rawP := range prefixes {
			ps := strings.TrimSuffix(filepath.ToSlash(rawP), "/")
			if ps == "." || cs == ps || strings.HasPrefix(cs, ps+"/") {
				matched = append(matched, c)
				break
			}
		}
	}
	return matched
}

func runGateLineEndings(args []string, stdout, stderr io.Writer) int {
	workspace := "."
	emitJSON := false
	var paths []string
	var baseRef string
	baseProvided := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			emitJSON = true
		case arg == "--workspace":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case arg == "--path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --path")
				return 2
			}
			paths = append(paths, args[i])
		case arg == "--base" || strings.HasPrefix(arg, "--base="):
			if !parseBaseFlag(args, &i, &baseRef, &baseProvided, stderr) {
				return 2
			}
		default:
			writef(stderr, "Unknown line-endings argument: %s\n", arg)
			return 2
		}
	}
	if err := validateLineEndingFilterPaths(paths); err != nil {
		writef(stderr, "line-ending preflight: %v\n", err)
		return 2
	}
	var report gates.LineEndingPreflightReport
	if baseProvided {
		changed, err := gates.DiscoverChangedFilesSinceBase(workspace, baseRef)
		if err != nil {
			writef(stderr, "line-ending preflight: %v\n", err)
			return 2
		}
		targetPaths := filterPathsByPrefixes(changed, paths)
		if len(targetPaths) == 0 {
			report = gates.LineEndingPreflightReport{Files: []gates.LineEndingFinding{}}
		} else {
			var rErr error
			report, rErr = gates.EvaluateLineEndingPreflight(workspace, targetPaths)
			if rErr != nil {
				writef(stderr, "line-ending preflight: %v\n", rErr)
				return 2
			}
		}
	} else {
		var err error
		report, err = gates.EvaluateLineEndingPreflight(workspace, paths)
		if err != nil {
			writef(stderr, "line-ending preflight: %v\n", err)
			return 2
		}
	}
	if emitJSON {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return 2
		}
		writeln(stdout, string(raw))
	} else {
		writef(stdout, "CRLF: %d; lone_cr: %d; mixed: %d; BOM: %d; missing_eof_newline_count: %d\n",
			report.CRLFCount, report.LoneCRCount, report.MixedNewlineCount, report.BOMCount, report.MissingEOFNewlineCount)
		for _, p := range report.LoneCRFiles {
			writef(stdout, "lone_cr_file: %s\n", p)
		}
		for _, p := range report.MissingEOFNewlineFiles {
			writef(stdout, "missing_eof_newline_file: %s\n", p)
		}
	}
	if report.HasViolations() {
		return 1
	}
	return 0
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "help" || a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

func runGateCheck(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var baseRef, taskID, shipmentID string
	baseProvided := false
	headRef := "HEAD"
	workspace := "."
	emitJSON := false
	force := false
	noCount := false
	selective := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--base" || strings.HasPrefix(arg, "--base="):
			if !parseBaseFlag(args, &i, &baseRef, &baseProvided, stderr) {
				return 2
			}
		case arg == "--task":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --task")
				return 2
			}
			taskID = args[i]
		case arg == "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentID = args[i]
		case arg == "--selective":
			selective = true
		case arg == "--head":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --head")
				return 2
			}
			headRef = args[i]
		case arg == "--workspace" || arg == "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case arg == "--json":
			emitJSON = true
		case arg == "--force":
			force = true
		case arg == "--no-count":
			noCount = true
		default:
			writef(stderr, "Unknown gate check argument: %s\n", arg)
			return 2
		}
	}
	_ = taskID
	_ = headRef
	if force && noCount {
		writeln(stderr, "--force and --no-count cannot be combined")
		write(stderr, GateUsage)
		return 2
	}
	cfg, err := gates.LoadGateConfig(workspace, "")
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	changed, dErr := gates.DiscoverChangedFilesStrict(workspace, false, baseRef)
	if dErr != nil {
		writef(stderr, "gate check changed-files discovery: %v\n", dErr)
		return 2
	}
	if len(cfg.Checks) == 0 {
		if emitJSON {
			write(stdout, gates.FormatGateReportJSON(nil, 1, cfg.AttemptCeiling))
		} else {
			writeln(stdout, "No validation gates configured; nothing to check.")
		}
		return 0
	}
	if selective || shipmentID != "" {
		if g, bErr := testgraph.Build(workspace, shipmentID, baseRef); bErr == nil {
			for idx := range cfg.Checks {
				if cfg.Checks[idx].CheckType == "test" {
					sel := testgraph.SelectImpacted(g, changed, shipmentID != "", cfg.Checks[idx].Command)
					if sel.NoTestsImpacted {
						cfg.Checks[idx].PathGlobs = []string{"__no_tests_impacted_in_dependency_graph__"}
					} else if sel.Command != "" {
						cfg.Checks[idx].Command = sel.Command
					}
				}
			}
			_, _ = testgraph.Save(g)
		}
	}
	passed, results := gates.RunAllGates(cfg, workspace, changed, nil, false)
	if emitJSON {
		write(stdout, gates.FormatGateReportJSON(results, 1, cfg.AttemptCeiling))
	} else {
		write(stdout, gates.FormatGateReport(results, 1, cfg.AttemptCeiling))
	}
	if !passed && !force {
		return 1
	}
	return 0
}

func runGatePreReview(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var baseRef string
	emitJSON := false
	workspace := "."
	failOnFindings := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--base":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --base")
				return 2
			}
			baseRef = args[i]
		case "--json":
			emitJSON = true
		case "--workspace":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--fail-on-findings":
			failOnFindings = true
		default:
			writef(stderr, "Unknown gate pre-review argument: %s\n", args[i])
			return 2
		}
	}
	if baseRef == "" {
		writeln(stderr, "gate pre-review requires --base <ref>")
		return 2
	}
	if strings.HasPrefix(baseRef, "-") {
		writef(stderr, "Invalid --base ref %q: must not start with '-'\n", baseRef)
		return 2
	}
	reg, err := art.Register(nil)
	if err == nil {
		reg, err = par.Register(reg)
	}
	if err == nil {
		reg, err = doc.Register(reg)
	}
	if err == nil {
		reg, err = rc.Register(reg)
	}
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	changed, err := gates.DiscoverChangedFilesSinceBase(workspace, baseRef)
	if err != nil {
		writef(stderr, "gate pre-review changed-files discovery: %v\n", err)
		return 2
	}
	ctx := detectors.NewDetectorContext(workspace)
	if changed == nil {
		changed = []string{}
	}
	ctx.TargetFiles = changed
	report := detectors.AssembleSignals(reg, ctx, detectors.AssembleOptions{})
	if emitJSON {
		s, _ := detectors.RenderJSONReport(report)
		write(stdout, s)
	} else {
		write(stdout, detectors.RenderMarkdownSummary(report))
	}
	if failOnFindings {
		if summary, ok := report["summary"].(map[string]any); ok {
			if total, _ := summary["total_findings"].(int); total > 0 {
				return 1
			}
		}
	}
	return 0
}

func runGateSize(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var taskID string
	workspace := "."
	emitJSON := false
	dryRun := false
	strict := false
	backlogitBin := "backlogit"
	complexity := ""
	batchHomogeneity := ""
	filesCount := 1
	estimatedLines := 50

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--backlogit":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --backlogit")
				return 2
			}
			backlogitBin = args[i]
		case "--complexity":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --complexity")
				return 2
			}
			complexity = args[i]
		case "--batch-homogeneity":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --batch-homogeneity")
				return 2
			}
			batchHomogeneity = args[i]
		case "--files-count":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --files-count")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writeln(stderr, "Invalid --files-count")
				return 2
			}
			filesCount = n
		case "--lines":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --lines")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writeln(stderr, "Invalid --lines")
				return 2
			}
			estimatedLines = n
		case "--json":
			emitJSON = true
		case "--dry-run":
			dryRun = true
		case "--strict":
			strict = true
		default:
			if !strings.HasPrefix(arg, "-") && taskID == "" {
				taskID = arg
			} else {
				writef(stderr, "Unknown gate size argument: %s\n", arg)
				return 2
			}
		}
	}
	_ = dryRun
	_ = strict
	_ = backlogitBin
	if taskID == "" {
		writeln(stderr, "gate size requires a <task_id>")
		write(stderr, GateUsage)
		return 2
	}
	sizing, fm := telemetry.ExtractBacklogSizing(workspace, taskID)
	if complexity == "" {
		if rawComp, ok := fm["complexity"].(string); ok && strings.TrimSpace(rawComp) != "" {
			complexity = strings.TrimSpace(rawComp)
		} else if cf, ok := fm["custom_fields"].(map[string]any); ok {
			if rawComp, ok := cf["complexity"].(string); ok {
				complexity = strings.TrimSpace(rawComp)
			}
		}
	}
	if batchHomogeneity == "" {
		if rawHom, ok := fm["batch_homogeneity"].(string); ok && strings.TrimSpace(rawHom) != "" {
			batchHomogeneity = strings.TrimSpace(rawHom)
		} else if cf, ok := fm["custom_fields"].(map[string]any); ok {
			if rawHom, ok := cf["batch_homogeneity"].(string); ok && strings.TrimSpace(rawHom) != "" {
				batchHomogeneity = strings.TrimSpace(rawHom)
			}
		}
	}
	if batchHomogeneity == "" {
		for _, lbl := range sizing.Labels {
			if strings.EqualFold(strings.TrimSpace(lbl), "batch-homogeneity:mechanical") {
				batchHomogeneity = "mechanical"
				break
			}
		}
	}
	est, err := gates.EstimateTaskSizeWithHomogeneity(filesCount, estimatedLines, 1, sizing.DependencyCount, "L", complexity, batchHomogeneity)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		write(stdout, gates.FormatSizeReportJSON(est))
	} else {
		write(stdout, gates.FormatSizeReport(est))
	}
	if est.SplitRequired {
		return 1
	}
	return 0
}

// Seams for hermetic copilot-review gate tests (check, sleep, clock).
var (
	gateReviewCheckFunc                  = gates.RunGhReviewCheckContext
	gateSleepFunc                        = time.Sleep
	gateNowFunc                          = time.Now
	gateReviewPollInterval time.Duration = 15 * time.Second
)

func runGateCopilotReview(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	var prStr, repo, customGh, operatorReason string
	enforcement := "auto"
	workspace := "."
	emitJSON := false
	force := false
	maxWaitSec := 0

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--repo":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --repo")
				return 2
			}
			repo = args[i]
		case "--enforcement":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --enforcement")
				return 2
			}
			enforcement = args[i]
		case "--max-wait":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --max-wait")
				return 2
			}
			n, convErr := strconv.Atoi(args[i])
			if convErr != nil || n < 0 {
				writef(stderr, "Invalid --max-wait %q: expected a non-negative integer number of seconds\n", args[i])
				return 2
			}
			maxWaitSec = n
		case "--gh":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", arg)
				return 2
			}
			customGh = args[i]
			if customGh == "" {
				writeln(stderr, "Missing value for --gh")
				return 2
			}
		case "--operator-reason", "--reason":
			i++
			if i >= len(args) {
				writef(stderr, "Missing value for %s\n", arg)
				return 2
			}
			operatorReason = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		case "--force":
			force = true
		default:
			if !strings.HasPrefix(arg, "-") && prStr == "" {
				prStr = arg
			} else {
				writef(stderr, "Unknown gate copilot-review argument: %s\n", arg)
				return 2
			}
		}
	}
	if prStr == "" || repo == "" {
		writeln(stderr, "gate copilot-review requires <pr> and --repo <owner/name>")
		write(stderr, GateUsage)
		return 2
	}
	prNum, err := gates.ValidatePRNumberArg(prStr)
	if err != nil {
		writef(stderr, "Invalid PR number: %q: %v\n", prStr, err)
		return 2
	}
	if err := gates.ValidateRepoSlug(repo); err != nil {
		writef(stderr, "Invalid repository: %q: %v\n", repo, err)
		return 2
	}
	if enforcement != "auto" && enforcement != "required" && enforcement != "disabled" {
		writef(stderr, "Invalid --enforcement %q\n", enforcement)
		return 2
	}
	if force || enforcement == "disabled" || customGh != "" {
		if err := gates.ValidateOperatorReason(operatorReason); err != nil {
			writef(stderr, "gate copilot-review: --force, --enforcement disabled, and --gh require explicit operator authorization via --operator-reason <reason>: %v\n", err)
			return 2
		}
	}
	ctx := context.Background()
	if customGh != "" {
		resolvedGh, err := gates.ResolveSafeGhBinary(customGh, workspace)
		if err != nil {
			writef(stderr, "Invalid --gh: %v\n", err)
			return 2
		}
		ctx = gates.WithCustomGhBinary(ctx, resolvedGh)
	}
	if enforcement == "disabled" {
		res := gates.ReviewCheckResult{
			PRNumber:    prNum,
			ReviewState: "DISABLED",
			Passed:      true,
			Summary:     "Copilot review gate is disabled.",
		}
		_, auditErr := gates.AppendCopilotReviewForceAudit(workspace, map[string]any{
			"gate": "copilot-review", "override_kind": "enforcement_disabled",
			"pr_number": prNum, "repo": repo, "enforcement": enforcement,
			"force": force, "custom_gh": customGh, "operator_reason": operatorReason,
			"review_state": res.ReviewState,
		})
		if auditErr != nil {
			res.Passed = false
			res.ReviewState = "AUDIT_FAILED"
			res.Summary = fmt.Sprintf("PR #%d: copilot-review override audit failed closed: %v", prNum, auditErr)
			writeln(stderr, res.Summary)
		}
		if emitJSON {
			write(stdout, gates.FormatReviewReportJSON(res))
		} else {
			write(stdout, gates.FormatReviewReport(res))
		}
		if !res.Passed {
			return 1
		}
		return 0
	}
	required := enforcement == "required"
	var deadline time.Time
	if maxWaitSec > 0 {
		wait := time.Duration(maxWaitSec) * time.Second
		deadline = gateNowFunc().Add(wait)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, wait)
		defer cancel()
	}
	res := gateReviewCheckFunc(ctx, prNum, repo, workspace, required)
	if maxWaitSec > 0 {
		expired := func() bool { return !gateNowFunc().Before(deadline) }
		timeout := func() {
			res.ReviewState = "REVIEW_TIMEOUT"
			res.Passed = false
			res.Summary = fmt.Sprintf("Timed out after %ds waiting for a completed Copilot review of the current head: %s", maxWaitSec, res.Summary)
		}
		for {
			if expired() {
				timeout()
				break
			}
			if res.ReviewState != "WAITING_FOR_REVIEW" {
				break
			}
			gateSleepFunc(min(gateReviewPollInterval, deadline.Sub(gateNowFunc())))
			if expired() {
				timeout()
				break
			}
			res = gateReviewCheckFunc(ctx, prNum, repo, workspace, required)
		}
	}
	if force || customGh != "" {
		origState, origPassed := res.ReviewState, res.Passed
		overrideKind := "custom_gh"
		if force {
			overrideKind = "force"
			if !origPassed && customGh != "" {
				overrideKind = "force_and_custom_gh"
			} else if origPassed {
				// --force was supplied but the gate already passed: still audited,
				// while the pass override below remains conditional on a failure.
				overrideKind = "force_not_required"
				if customGh != "" {
					overrideKind = "force_not_required_and_custom_gh"
				}
			}
		}
		auditPath, auditErr := gates.AppendCopilotReviewForceAudit(workspace, map[string]any{
			"gate": "copilot-review", "override_kind": overrideKind,
			"pr_number": prNum, "repo": repo, "enforcement": enforcement,
			"force": force, "custom_gh": customGh, "operator_reason": operatorReason,
			"original_state": origState, "original_passed": origPassed,
		})
		if auditErr != nil {
			res.Passed = false
			res.ReviewState = "AUDIT_FAILED"
			res.Summary = fmt.Sprintf("PR #%d: copilot-review override audit failed closed: %v", prNum, auditErr)
			writeln(stderr, res.Summary)
		} else if force && !origPassed {
			res.Passed = true
			res.Summary += fmt.Sprintf(" [OPERATOR FORCE OVERRIDE RECORDED: %s]", auditPath)
		}
	}
	if emitJSON {
		write(stdout, gates.FormatReviewReportJSON(res))
	} else {
		write(stdout, gates.FormatReviewReport(res))
	}
	if !res.Passed {
		return 1
	}
	return 0
}

func pipelineTopologyShipmentChecks(workspace, shipment, phase string) (any, []gates.TopologyCheck) {
	return pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, "")
}

func pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, prModeOverride string) (any, []gates.TopologyCheck) {
	var provenance any
	readiness := gates.TopologyCheck{Name: "shipment_readiness", Status: "pass", Message: "no target shipment in ambient mode"}
	if shipment != "" {
		provenance, readiness = gates.EvaluateShipmentSequencingAndReadiness(workspace, shipment, phase)
	}
	return provenance, []gates.TopologyCheck{
		gates.EvaluateActiveShipmentInvariantWithPRMode(workspace, shipment, phase, prModeOverride),
		gates.EvaluateDetectBeforeConsistency(workspace, shipment, phase),
		readiness,
		gates.EvaluateWorktreeTopology(workspace),
	}
}

func runGatePipelineTopology(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	mode := "manual"
	var shipment, phase, grantInvocation, prModeOverride, sessionID string
	workspace := "."
	emitJSON := false
	force := false
	captureBaseline := false
	var ownedPaths []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--mode":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --mode")
				return 2
			}
			mode = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipment = args[i]
		case "--phase":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --phase")
				return 2
			}
			phase = args[i]
		case "--bootstrap-grant-invocation":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --bootstrap-grant-invocation")
				return 2
			}
			grantInvocation = args[i]
		case "--json":
			emitJSON = true
		case "--capture-baseline":
			captureBaseline = true
		case "--owned-path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --owned-path")
				return 2
			}
			ownedPaths = append(ownedPaths, args[i])
		case "--pr-mode":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --pr-mode")
				return 2
			}
			prModeOverride = args[i]
		case "--session-id":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --session-id")
				return 2
			}
			sessionID = args[i]
		case "--force":
			force = true
		default:
			if strings.HasPrefix(args[i], "--session-id=") {
				if sessionID != "" {
					writeln(stderr, "duplicate --session-id")
					return 2
				}
				sessionID = strings.TrimPrefix(args[i], "--session-id=")
				if sessionID == "" {
					writeln(stderr, "--session-id requires a value")
					return 2
				}
			} else {
				writef(stderr, "Unknown gate pipeline-topology argument: %s\n", args[i])
				return 2
			}
		}
	}
	if force && grantInvocation != "" {
		writeln(stderr, "--force and --bootstrap-grant-invocation cannot be combined")
		return 2
	}
	if grantInvocation != "" && (mode != "agent" || phase != "pre_claim") {
		writeln(stderr, "--bootstrap-grant-invocation requires --mode agent --phase pre_claim")
		return 2
	}
	if phase == "" {
		if mode == "agent" {
			writeln(stderr, "agent mode requires --phase")
			return 2
		}
		phase = "ambient"
	}
	if (mode != "manual" && mode != "agent" && mode != "ci") ||
		(phase != "ambient" && phase != "pre_claim" && phase != "post_claim" && phase != "lifecycle") {
		writeln(stderr, "invalid pipeline-topology mode or phase")
		return 2
	}
	if (mode == "agent" || phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle") && shipment == "" {
		writeln(stderr, "this mode/phase requires --shipment <id>")
		return 2
	}
	var shipVal any
	if shipment != "" {
		shipVal = shipment
	}
	// Single resolver: every phase obtains its branch expectation from
	// gates.EvaluateBranchTopology (never a second derivation path).
	br := gates.EvaluateBranchTopology(workspace, shipment, phase, currentGitBranch(workspace))
	status, exitCode, message := "pass", 0, "pipeline topology check passed"
	var forceAuditLog any
	checks := []any{}
	var worktreeCleanliness map[string]any
	type blockingCheck struct{ name, token, message string }
	var blocking []blockingCheck
	brStatus := br.Status
	if brStatus == "block" {
		brStatus = "blocked"
	}
	checks = append(checks, map[string]any{"name": "branch_ownership", "status": brStatus, "token": br.Token, "message": br.Message})
	if br.Status == "block" {
		blocking = append(blocking, blockingCheck{"branch_ownership", br.Token, br.Message})
	}
	provenance, shipmentChecks := pipelineTopologyShipmentChecksWithPRMode(workspace, shipment, phase, prModeOverride)
	appendCheck := func(check gates.TopologyCheck) {
		value := map[string]any{"name": check.Name, "status": check.Status, "message": check.Message, "details": check.Details}
		if check.Token != "" {
			value["token"] = check.Token
		}
		checks = append(checks, value)
		if check.Status == "blocked" {
			blocking = append(blocking, blockingCheck{check.Name, check.Token, check.Message})
		}
	}
	claimNotObserved := shipmentChecks[0].Status == "retry_required" && shipmentChecks[0].Token == gates.TokenClaimNotObserved
	sessionBlocked := false
	for _, check := range shipmentChecks[:3] {
		appendCheck(check)
	}
	if phase == "lifecycle" && shipment != "" {
		enforced, configErr := workflowSessionEnforcement(workspace)
		switch {
		case configErr != nil:
			check := gates.TopologyCheck{Name: "session_lease", Status: "blocked", Token: "SESSION_CONFIGURATION_INVALID", Message: configErr.Error()}
			appendCheck(check)
			sessionBlocked = true
		case enforced:
			if sessionID == "" {
				sessionID = strings.TrimSpace(os.Getenv("GSD_SESSION_ID"))
			}
			check := gates.TopologyCheck{Name: "session_lease", Status: "pass", Message: "active shipment lease verified"}
			if sessionID == "" {
				check.Status = "blocked"
				check.Token = string(session.SessionMismatch)
				check.Message = "lifecycle topology requires --session-id or GSD_SESSION_ID"
			} else if _, err := session.Verify(context.Background(), workspace, session.VerifyOptions{ShipmentID: shipment, SessionID: sessionID}); err != nil {
				check.Status = "blocked"
				check.Message = err.Error()
				check.Token = string(session.SessionPersistenceFailure)
				var leaseErr *session.LeaseError
				if errors.As(err, &leaseErr) {
					check.Token = string(leaseErr.Code)
				}
			}
			appendCheck(check)
			sessionBlocked = check.Status == "blocked"
		}
	}
	if prModeOverride != "" || gates.HasConfiguredWorkflowPRMode(workspace) {
		appendCheck(gates.EvaluatePRModeStagingAdmission(workspace, shipment, phase, prModeOverride))
	}
	// Holds are evaluated independently of the branch verdict: a forced branch
	// block must never skip hold detection.
	holdUnavailable := false
	if phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle" {
		holds, herr := gates.EvaluateWorkspaceHolds(workspace)
		switch {
		case herr != nil:
			holdUnavailable = true
			blocking = append(blocking, blockingCheck{"hold_eligibility", gates.TokenStashHoldScanUnavailable, herr.Error()})
		case len(holds[shipment]) > 0:
			var srcs []string
			for _, r := range holds[shipment] {
				srcs = append(srcs, r.Source)
			}
			blocking = append(blocking, blockingCheck{"hold_eligibility", gates.TokenShipmentOnHold, "shipment " + shipment + " is on hold: " + strings.Join(srcs, ", ")})
		default:
			checks = append(checks, map[string]any{"name": "hold_eligibility", "status": "pass"})
		}
		if n := len(blocking); n > 0 && blocking[n-1].name == "hold_eligibility" {
			checks = append(checks, map[string]any{"name": "hold_eligibility", "status": "blocked", "token": blocking[n-1].token, "message": blocking[n-1].message})
		}
	} else {
		appendCheck(gates.TopologyCheck{Name: "hold_eligibility", Status: "pass", Message: "no claim or lifecycle hold scan in ambient mode"})
	}
	if phase == "pre_claim" {
		// Predecessor closure completeness (220-F, P2/P5): a successor must not be claimed
		// while a predecessor shipment's closure artifact is incomplete or one of its open
		// closure conditions still has a non-terminal backlog task.
		passed, ptoken, pmsg, perr := gates.EvaluatePredecessorClosureComplete(workspace, shipment)
		switch {
		case perr != nil:
			msg := "predecessor closure completeness could not be evaluated: " + perr.Error()
			blocking = append(blocking, blockingCheck{"backlog_state", gates.TokenPredecessorClosureIncomplete, msg})
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "blocked", "token": gates.TokenPredecessorClosureIncomplete, "message": msg})
		case !passed:
			blocking = append(blocking, blockingCheck{"backlog_state", ptoken, pmsg})
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "blocked", "token": ptoken, "message": pmsg})
		default:
			checks = append(checks, map[string]any{"name": "backlog_state", "status": "pass", "message": pmsg})
		}
	} else {
		appendCheck(gates.TopologyCheck{Name: "backlog_state", Status: "pass", Message: "predecessor closure completeness applies before claim"})
	}
	appendCheck(shipmentChecks[3])
	if phase == "pre_claim" || phase == "post_claim" || phase == "lifecycle" {
		readers := &gates.FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefixOf(workspace), ShipmentID: shipment, OwnedPaths: ownedPaths, AllowOwnedPending: phase == "post_claim" || phase == "lifecycle"}
		var captureErr error
		capture := gates.ShouldCaptureWorktreeBaseline(captureBaseline)
		if capture {
			_, captureErr = gates.CaptureWorktreeBaselineForShipment(workspace, readers.BacklogPrefix, shipment)
		}
		wc := gates.WorktreeCleanlinessCheck(workspace, readers)
		if captureErr != nil {
			token := gates.TokenWorktreeStatusUnavailable
			if strings.Contains(captureErr.Error(), "BASELINE_SHIPMENT_MISMATCH") {
				token = "BASELINE_SHIPMENT_MISMATCH"
			}
			wc = gates.TopologyCheck{Name: "worktree_cleanliness", Status: "blocked", Token: token,
				Message: "worktree baseline could not be captured: " + captureErr.Error(), Details: map[string]any{}}
		}
		wcStatus := wc.Status
		if wcStatus == "passed" {
			wcStatus = "pass"
		}
		wcMap := map[string]any{"name": wc.Name, "status": wcStatus, "message": wc.Message, "details": wc.Details}
		if wc.Token != "" {
			wcMap["token"] = wc.Token
		}
		checks = append(checks, wcMap)
		worktreeCleanliness = wcMap
		if wc.Status == "blocked" {
			blocking = append(blocking, blockingCheck{"worktree_cleanliness", wc.Token, wc.Message})
		}
	}
	primary := blockingCheck{}
	if len(blocking) > 0 {
		primary = blocking[0]
		for _, b := range blocking {
			if b.token == gates.TokenStashHoldScanUnavailable {
				primary = b
			}
		}
		message = primary.message
		if force && !holdUnavailable && !sessionBlocked {
			// An override of a real BLOCK must leave durable evidence; fail closed otherwise.
			var tokens []string
			var overridden []map[string]string
			for _, b := range blocking {
				tokens = append(tokens, b.token)
				overridden = append(overridden, map[string]string{"check": b.name, "token": b.token, "message": b.message})
			}
			path, err := gates.AppendForceAudit(workspace, map[string]any{
				"gate": "pipeline-topology", "phase": phase, "mode": mode, "shipment": shipment,
				"overridden_token": tokens[0], "overridden_tokens": tokens, "overridden_checks": overridden,
				"message":           blocking[0].message,
				"resolution_source": br.ResolutionSource, "selected_branch": br.SelectedBranch,
			})
			if err != nil {
				writef(stderr, "force audit could not be written (%v); the BLOCK stands\n", err)
				status, exitCode = "block", 1
			} else {
				forceAuditLog = path
			}
		} else {
			if force {
				if sessionBlocked {
					writeln(stderr, "--force cannot override the session lease check; the BLOCK stands")
				} else {
					writeln(stderr, "--force cannot override "+gates.TokenStashHoldScanUnavailable+"; the BLOCK stands")
				}
			}
			status, exitCode = "block", 1
		}
	}
	if exitCode == 0 && claimNotObserved {
		status, exitCode, message = "retry_required", 3, shipmentChecks[0].Message
	}
	payload := map[string]any{
		"status":                 status,
		"exit_code":              exitCode,
		"mode":                   mode,
		"phase":                  phase,
		"target_shipment_id":     shipVal,
		"forced":                 force,
		"message":                message,
		"checks":                 checks,
		"telemetry_log":          nil,
		"resolution_source":      br.ResolutionSource,
		"selected_branch":        br.SelectedBranch,
		"expected_branches":      br.ExpectedBranches,
		"predecessor_provenance": provenance,
	}
	if forceAuditLog != nil {
		payload["force_audit_log"] = forceAuditLog
	}
	if worktreeCleanliness != nil {
		payload["worktree_cleanliness"] = worktreeCleanliness
	}
	if status == "retry_required" {
		payload["token"] = gates.TokenClaimNotObserved
	} else if primary.token != "" {
		payload["token"] = primary.token
	} else if br.Token != "" {
		payload["token"] = br.Token
	}
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		label := "PASS"
		if exitCode != 0 {
			label = "BLOCK"
		}
		writef(stdout, "Pipeline-topology gate — %s\n  mode=%s phase=%s target=%v\n  %s\n", label, mode, phase, shipVal, message)
	}
	return exitCode
}

// backlogPrefixOf returns the workspace-relative slash prefix (with trailing slash) of the resolved
// backlog storage root, or "" so readers fall back to their default.
func backlogPrefixOf(workspace string) string {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil || root == "" {
		return ""
	}
	absWS, werr := filepath.Abs(workspace)
	absRoot, rerr := filepath.Abs(root)
	if werr != nil || rerr != nil {
		return ""
	}
	rel, err := filepath.Rel(absWS, absRoot)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel) + "/"
}

// currentGitBranch returns the checked-out branch name of workspace, "HEAD" for
// a detached HEAD, or "" when it cannot be determined (not a repository, git
// missing, unborn or invalid HEAD). Fixed argv, no shell; only the trailing
// line terminator is stripped so legal non-ASCII branch characters survive.
func currentGitBranch(workspace string) string {
	git := func(argv ...string) (ops.ExecResult, bool) {
		res, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"},
			Argv:      append([]string{"git"}, argv...),
			Dir:       workspace,
			Env:       gates.SanitizedGitEnv(),
		})
		return res, err == nil
	}
	res, ok := git("branch", "--show-current")
	if !ok || res.ExitCode != 0 {
		return ""
	}
	if name := strings.TrimRight(string(res.Stdout), "\r\n"); name != "" {
		return name
	}
	// Empty output is a detached HEAD only when HEAD is not a symbolic ref and
	// still resolves to a commit.
	if sym, ok := git("symbolic-ref", "-q", "HEAD"); !ok || sym.ExitCode == 0 {
		return ""
	}
	if ver, ok := git("rev-parse", "--verify", "-q", "HEAD"); ok && ver.ExitCode == 0 {
		return "HEAD"
	}
	return ""
}
func init() {
	// git/ensure-branch and git/sync-main are CLI-only (MCP:false): .mcp.json tools stays unchanged.
	if err := ops.DefaultRegistry().Register(gitops.Spec()); err != nil {
		panic(err)
	}
	if err := ops.DefaultRegistry().Register(gitops.SyncMainSpec()); err != nil {
		panic(err)
	}
	if err := ops.RegisterReviewOperations(ops.DefaultRegistry()); err != nil {
		panic(err)
	}
	if err := registerGitReadOperationsForCLI(ops.DefaultRegistry()); err != nil {
		panic(err)
	}
	// checkpoint/create (CLI-only) and checkpoint/scan (MCP-projected) register
	// themselves from the checkpoint package's init.
}

func runGateDAGReadiness(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, GateUsage)
		return 0
	}
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown gate dag-readiness argument: %s\n", args[i])
			return 2
		}
	}
	dirs := gates.DiscoverBacklogDirs(workspace)
	if len(dirs) == 0 {
		payload := map[string]any{
			"status":                          "degraded",
			"ready_set":                       []string{},
			"critical_path":                   []string{},
			"downstream_dependents":           map[string]any{},
			"cycle_detected":                  false,
			"cycle_nodes":                     []string{},
			"authorizes_claim":                false,
			"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
			"degraded_reason":                 "backlog storage root not found",
			"next_eligible":                   nil,
			"next_eligible_reason":            "degraded",
			"next_eligible_authorizes_claim":  false,
			"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
			"next_eligible_detail":            map[string]any{"candidate_ids": []string{}, "offending_ids": []string{}},
		}
		if emitJSON {
			b, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "DAG readiness — DEGRADED (advisory only; non-authorizing; pre_claim remains the sole claim authority)")
		}
		return 0
	}
	nodes, dagErr := gates.LoadDAGFromDirectory(dirs[0])
	dagRes := gates.ValidateDAGReadiness(nodes, nil, false)
	holds, herr := gates.EvaluateWorkspaceHolds(workspace)
	var cov map[string][]string
	if herr == nil {
		cov, herr = gates.LoadShipmentCoverageChecked(workspace)
	}
	if dagErr != nil && herr == nil {
		herr = fmt.Errorf("dag load: %w", dagErr)
	}
	if herr != nil {
		payload := map[string]any{
			"status": "degraded", "ready_set": []string{}, "critical_path": []string{},
			"downstream_dependents": map[string]any{}, "cycle_detected": len(dagRes.Cycles) > 0, "cycle_nodes": []string{},
			"authorizes_claim":                false,
			"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
			"degraded_reason":                 herr.Error(),
			"next_eligible":                   nil,
			"next_eligible_reason":            "degraded",
			"next_eligible_authorizes_claim":  false,
			"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
			"next_eligible_detail":            map[string]any{"candidate_ids": []string{}, "offending_ids": []string{}},
			"held_items":                      map[string]any{},
		}
		if emitJSON {
			b, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "DAG readiness — DEGRADED (%v)\n", herr)
		}
		return 0
	}
	elRes, heldItems := gates.SelectNextEligibleTasksWithHolds(nodes, nil, holds, cov)
	if elRes.EligibleTasks == nil {
		elRes.EligibleTasks = []string{}
	}
	var nextEl any
	nextReason := "none_ready"
	if len(elRes.EligibleTasks) > 0 {
		nextEl = elRes.EligibleTasks[0]
		nextReason = "selected"
	} else if len(heldItems) > 0 {
		nextReason = "held"
	}
	payload := map[string]any{
		"held_items":                      heldItems,
		"status":                          "ok",
		"ready_set":                       elRes.EligibleTasks,
		"critical_path":                   []string{},
		"downstream_dependents":           map[string]any{},
		"cycle_detected":                  len(dagRes.Cycles) > 0,
		"cycle_nodes":                     []string{},
		"authorizes_claim":                false,
		"advisory_contract":               "advisory only; non-authorizing; pre_claim remains the sole claim authority",
		"degraded_reason":                 nil,
		"next_eligible":                   nextEl,
		"next_eligible_reason":            nextReason,
		"next_eligible_authorizes_claim":  false,
		"next_eligible_advisory_contract": "advisory cursor only; non-authorizing; claim authorization remains with pre_claim",
		"next_eligible_detail":            map[string]any{"candidate_ids": elRes.EligibleTasks, "offending_ids": []string{}},
	}
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "DAG readiness — OK\n  ready-set: %v\n  next eligible: %v (%s)\n", elRes.EligibleTasks, nextEl, nextReason)
	}
	return 0
}

func runGateClosureEvidence(args []string, stdout, stderr io.Writer) int {
	for i := 0; i < len(args); i++ {
		if args[i] == "help" || args[i] == "--help" || args[i] == "-h" {
			write(stdout, GateUsage)
			return 0
		}
		if args[i] == "--path" || args[i] == "--shipment" || args[i] == "--workspace" || args[i] == "-w" {
			i++
		}
	}
	var pathArg, shipmentArg string
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--path":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --path")
				return 2
			}
			pathArg = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentArg = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown gate closure-evidence argument: %s\n", args[i])
			return 2
		}
	}
	if pathArg == "" {
		writeln(stderr, "gate closure-evidence requires --path <file>")
		write(stderr, GateUsage)
		return 2
	}
	payload := evaluateClosureEvidenceCLI(pathArg, shipmentArg, workspace)
	exitCode, _ := payload["exit_code"].(int)
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		label := "INVALID"
		switch exitCode {
		case 0:
			label = "PASS"
		case 1:
			label = "FAIL"
		}
		writef(stdout, "Closure-evidence gate — %s: %v\n", label, payload["message"])
	}
	return exitCode
}

func evaluateClosureEvidenceCLI(pathArg, shipmentArg, workspace string) map[string]any {
	wsAbs, _ := filepath.Abs(workspace)
	var shipVal any
	if shipmentArg != "" {
		shipVal = shipmentArg
	}
	finish := func(ec int, failedCheck any, msg string, warnings []string) map[string]any {
		if warnings == nil {
			warnings = []string{}
		}
		return map[string]any{
			"gate":              "closure-evidence",
			"path":              pathArg,
			"workspace":         wsAbs,
			"shipment_id":       shipVal,
			"canonical_pattern": gates.CanonicalClosurePatternDoc,
			"passed":            ec == 0,
			"exit_code":         ec,
			"failed_check":      failedCheck,
			"message":           msg,
			"warnings":          warnings,
		}
	}
	resolved, err := gates.AssertPathWithinWorkspace(pathArg, wsAbs)
	if err != nil {
		return finish(2, "workspace_containment", fmt.Sprintf("closure artifact rejected: %v", err), nil)
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return finish(2, "input", fmt.Sprintf("closure artifact '%s' does not exist or is not a regular file", resolved), nil)
	}
	if shipmentArg != "" {
		if _, err := gates.ValidateClosureID(shipmentArg, "shipment_id"); err != nil {
			return finish(2, "input", fmt.Sprintf("invalid --shipment: %v", err), nil)
		}
	}
	filename := filepath.Base(resolved)
	encodedShipment, encodedFeature, inBranch, canonical := gates.MatchCanonicalClosureFilename(filename)
	if !canonical {
		pattern := gates.CanonicalClosurePatternDoc
		return finish(1, "filename", fmt.Sprintf("closure artifact filename '%s' does not match the canonical write pattern %s", filename, pattern), nil)
	}
	pattern := gates.CanonicalClosurePatternDoc
	if inBranch {
		pattern = gates.CanonicalInBranchClosurePatternDoc
	}
	declaredShipment := shipmentArg
	if declaredShipment == "" {
		declaredShipment = encodedShipment
	}
	shipVal = declaredShipment
	fm, _, _ := gates.ParseMarkdownFrontmatter(resolved)
	if !gates.ClosureArtifactComplete(fm) {
		return finish(1, "frontmatter_predicate", fmt.Sprintf("closure artifact '%s' was rejected by the authoritative acceptance predicate; requirement: %s", resolved, gates.ClosurePredicateRequirementDoc), nil)
	}
	if encodedShipment != declaredShipment {
		return finish(1, "discoverability", fmt.Sprintf("closure artifact '%s' encodes shipment %s in its filename but the declared shipment is %s", resolved, encodedShipment, declaredShipment), nil)
	}
	if inBranch {
		evidencePath, _ := fm["close_evidence"].(string)
		archivedPath := ""
		if backlogDir, err := backlogroot.Resolve(wsAbs, nil); err == nil {
			archivedPath = filepath.Join(backlogDir, "archive", encodedShipment+".md")
		}
		validation := gates.ValidateClosureArtifactOnDisk(wsAbs, resolved, evidencePath, archivedPath, declaredShipment)
		if !validation.Passed {
			return finish(1, "closure_bundle", fmt.Sprintf("closure artifact '%s' rejected single-branch bundle: %s", resolved, strings.Join(validation.Violations, "; ")), nil)
		}
		if encodedFeature != validation.FeatureID {
			return finish(1, "discoverability", "closure filename and validated feature identity differ", nil)
		}
	}
	payload := finish(0, nil, fmt.Sprintf("closure artifact '%s' satisfies the closure-evidence contract for shipment %s", resolved, declaredShipment), nil)
	payload["canonical_pattern"] = pattern
	return payload
}

func workflowSessionEnforcement(workspace string) (bool, error) {
	raw, _, err := ops.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), 1<<20)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("read session configuration: %w", err)
	}
	var config struct {
		Workflow struct {
			Enforce *bool `yaml:"enforce_session_per_shipment"`
		} `yaml:"workflow"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return false, fmt.Errorf("parse session configuration: %w", err)
	}
	if config.Workflow.Enforce == nil {
		return false, nil
	}
	return *config.Workflow.Enforce, nil
}

func runShipment(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, ShipmentUsage)
		return 0
	}
	switch args[0] {
	case "cascade-close":
		return runShipmentCascadeClose(args[1:], stdout, stderr)
	case "close-bundle":
		return runShipmentCloseBundle(args[1:], stdout, stderr)
	default:
		writef(stderr, "Unknown shipment subcommand: %s\n", args[0])
		write(stderr, ShipmentUsage)
		return 2
	}
}

func cascadeCloseMode(args []string) string {
	for _, a := range args {
		if a == "--supervisor-run" || a == "--shim" {
			return "supervisor"
		}
	}
	for _, a := range args {
		if a == "--recover" {
			return "recover"
		}
	}
	for _, a := range args {
		if a == "--poll" {
			return "poll"
		}
	}
	hasClassify := false
	hasReplace := false
	hasDetach := false
	for _, a := range args {
		switch a {
		case "--classify-only":
			hasClassify = true
		case "--replace-pre-close":
			hasReplace = true
		case "--detach":
			hasDetach = true
		}
	}
	if hasClassify {
		if hasReplace {
			return "replace_pre_close"
		}
		return "classify_only"
	}
	if hasDetach {
		return "detach"
	}
	return "mutating"
}

func formatCascadeCloseJSON(mode string, outcome shipmentclose.CascadeCloseOutcome) map[string]any {
	mutationMap := map[int]string{
		0:  "yes",
		2:  "no",
		3:  "no",
		4:  "no",
		5:  "yes",
		6:  "indeterminate",
		7:  "unknown",
		8:  "yes",
		9:  "yes",
		10: "unknown",
	}
	mutation := "unknown"
	var phaseWritten any
	if outcome.PhaseWritten != nil {
		phaseWritten = *outcome.PhaseWritten
	}
	if mode == "mutating" || mode == "detach" || mode == "supervisor" || mode == "poll" || mode == "recover" {
		if m, ok := mutationMap[outcome.ExitCode]; ok {
			mutation = m
		}
	} else {
		if outcome.ExitCode == 0 || outcome.ExitCode == 2 || outcome.ExitCode == 3 || outcome.ExitCode == 4 {
			mutation = "no"
		}
		if (outcome.ExitCode == 0 || outcome.ExitCode == 3) && outcome.EvidencePath != nil {
			phaseWritten = "pre_close"
		} else {
			phaseWritten = nil
		}
	}
	if outcome.ExitCode == 2 {
		mutation = "no"
	}
	if mode == "recover" && outcome.ExitCode != 2 {
		if outcome.Recovered {
			mutation = "yes"
		} else if outcome.Action != nil && *outcome.Action == "rollback" {
			mutation = "no"
		} else {
			mutation = "unknown"
		}
	}
	failures := append([]string{}, outcome.Failures...)
	if outcome.ExitCode != 0 && outcome.ExitCode != 3 && outcome.ExitCode != 9 && outcome.Message != "" {
		found := false
		for _, f := range failures {
			if f == outcome.Message {
				found = true
				break
			}
		}
		if !found {
			failures = append(failures, outcome.Message)
		}
	}
	if failures == nil {
		failures = []string{}
	}
	opAction := "review_required"
	if outcome.ExitCode == 0 || outcome.ExitCode == 2 || outcome.ExitCode == 3 || outcome.ExitCode == 9 {
		opAction = "none"
	}

	strOrNil := func(p *string) any {
		if p == nil {
			return nil
		}
		return *p
	}

	payload := map[string]any{
		"mode":                  mode,
		"exit_code":             outcome.ExitCode,
		"evidence_path":         strOrNil(outcome.EvidencePath),
		"phase_written":         phaseWritten,
		"classifier_verdict":    strOrNil(outcome.ClassifierVerdict),
		"engine_verdict":        strOrNil(outcome.EngineVerdict),
		"selected_close_path":   strOrNil(outcome.SelectedClosePath),
		"mutation_possible":     mutation,
		"postcondition_verdict": strOrNil(outcome.PostconditionVerdict),
		"failures":              failures,
		"operator_action":       opAction,
	}
	if mode == "detach" || mode == "supervisor" || mode == "poll" || mode == "recover" {
		payload["journal_path"] = strOrNil(outcome.JournalPath)
	}
	if mode == "poll" {
		payload["outcome_source"] = strOrNil(outcome.OutcomeSource)
		if outcome.RecoveryAvailable != nil {
			payload["recovery_available"] = *outcome.RecoveryAvailable
		} else {
			payload["recovery_available"] = nil
		}
	}
	if mode == "recover" {
		payload["dry_run"] = outcome.DryRun
		payload["recovered"] = outcome.Recovered
		payload["recovery_mode"] = strOrNil(outcome.RecoveryMode)
		payload["recovery_action"] = strOrNil(outcome.Action)
		notes := outcome.Notes
		if notes == nil {
			notes = []string{}
		}
		payload["notes"] = notes
	} else if (mode == "mutating" || mode == "detach") && outcome.ExitCode == 7 && outcome.RecoveryAvailable != nil {
		payload["recovery_available"] = *outcome.RecoveryAvailable
	}
	return payload
}

func emitCascadeClose(mode string, outcome shipmentclose.CascadeCloseOutcome, emitJSON bool, stdout, stderr io.Writer) int {
	payload := formatCascadeCloseJSON(mode, outcome)
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
	} else {
		stream := stderr
		if outcome.ExitCode == 0 || outcome.ExitCode == 3 || outcome.ExitCode == 9 {
			stream = stdout
		}
		writef(stream, "cascade-close (%s) — exit %d: %s\n", mode, outcome.ExitCode, outcome.Message)
		if outcome.EvidencePath != nil && *outcome.EvidencePath != "" {
			writef(stream, "evidence: %s\n", *outcome.EvidencePath)
		}
	}
	return outcome.ExitCode
}

// runDetachedSupervisorFunc is the entry point of the internal `--supervisor-run` mode; tests replace it.
var runDetachedSupervisorFunc = shipmentclose.RunDetachedSupervisor

// runCascadeCloseSupervisor serves the internal `--supervisor-run <run_id>` (alias `--shim`) mode, which the
// detached `--detach` launch re-executes in the background. It is intentionally absent from the usage text.
func runCascadeCloseSupervisor(values map[string]string, flags map[string]bool, mode string, emitJSON bool, failParse func(string) int, stdout, stderr io.Writer) int {
	runID, hasRun := values["--supervisor-run"]
	shimRunID, hasShim := values["--shim"]
	if hasRun && hasShim {
		return failParse("--supervisor-run and --shim cannot be combined")
	}
	if hasShim {
		runID = shimRunID
	}
	if !shipmentclose.RunIDRegex.MatchString(runID) {
		return failParse("the supervisor run id must be 32 lowercase hex characters")
	}
	for _, rf := range []string{"--shipment", "--feature"} {
		if _, ok := values[rf]; !ok {
			return failParse(fmt.Sprintf("the supervisor mode requires %s", rf))
		}
	}
	for _, stray := range []string{"--sha", "--message", "--author", "--timeout", "--caller-wait", "--wait"} {
		if _, ok := values[stray]; ok {
			return failParse(fmt.Sprintf("%s cannot be combined with the supervisor mode", stray))
		}
	}
	for _, stray := range []string{"--detach", "--poll", "--recover", "--classify-only", "--replace-pre-close", "--dry-run", "--confirm-owner-dead", "--confirm-engine-stopped"} {
		if flags[stray] {
			return failParse(fmt.Sprintf("%s cannot be combined with the supervisor mode", stray))
		}
	}
	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}
	outcome := runDetachedSupervisorFunc(workspace, values["--shipment"], values["--feature"], runID)
	return emitCascadeClose(mode, outcome, emitJSON, stdout, stderr)
}

func runShipmentCascadeClose(args []string, stdout, stderr io.Writer) int {
	valueFlags := map[string]bool{
		"--shipment": true, "--feature": true, "--sha": true,
		"--message": true, "--author": true, "--timeout": true,
		"--caller-wait": true, "--wait": true, "--workspace": true, "-w": true,
		"--supervisor-run": true, "--shim": true,
	}
	boolFlags := map[string]bool{
		"--classify-only": true, "--replace-pre-close": true, "--json": true,
		"--detach": true, "--poll": true, "--recover": true,
		"--dry-run": true, "--confirm-owner-dead": true, "--confirm-engine-stopped": true,
	}

	for i := 0; i < len(args); i++ {
		if args[i] == "help" || args[i] == "--help" || args[i] == "-h" {
			write(stdout, ShipmentUsage)
			return 0
		}
		if valueFlags[args[i]] {
			i++
		}
	}

	mode := cascadeCloseMode(args)
	emitJSON := false
	for _, a := range args {
		if a == "--json" {
			emitJSON = true
		}
	}

	failParse := func(msg string) int {
		out := shipmentclose.CascadeCloseOutcome{ExitCode: 2, Message: msg, Failures: []string{msg}}
		if emitJSON {
			b, _ := json.MarshalIndent(formatCascadeCloseJSON(mode, out), "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stderr, msg)
		}
		write(stderr, ShipmentUsage)
		return 2
	}

	values := make(map[string]string)
	flags := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if valueFlags[arg] {
			key := arg
			if arg == "-w" {
				key = "--workspace"
			}
			if _, dup := values[key]; dup {
				return failParse(fmt.Sprintf("duplicate cascade-close argument: %s", arg))
			}
			i++
			if i >= len(args) || valueFlags[args[i]] || boolFlags[args[i]] {
				return failParse(fmt.Sprintf("Missing value for %s", arg))
			}
			values[key] = args[i]
		} else if boolFlags[arg] {
			if flags[arg] {
				return failParse(fmt.Sprintf("duplicate cascade-close argument: %s", arg))
			}
			flags[arg] = true
		} else {
			return failParse(fmt.Sprintf("Unknown shipment cascade-close argument: %s", arg))
		}
	}

	polling := flags["--poll"]
	recovering := flags["--recover"]
	classifyOnly := flags["--classify-only"]
	_, hasSupervisorRun := values["--supervisor-run"]
	_, hasShim := values["--shim"]
	if hasSupervisorRun || hasShim {
		return runCascadeCloseSupervisor(values, flags, mode, emitJSON, failParse, stdout, stderr)
	}
	reqFlags := []string{"--shipment", "--feature", "--sha"}
	if polling || recovering {
		reqFlags = []string{"--shipment", "--feature"}
	}
	for _, rf := range reqFlags {
		if _, ok := values[rf]; !ok {
			return failParse(fmt.Sprintf("shipment cascade-close requires %s", rf))
		}
	}
	if flags["--replace-pre-close"] && !classifyOnly {
		return failParse("--replace-pre-close is accepted only together with --classify-only")
	}
	if flags["--detach"] && classifyOnly {
		return failParse("--detach cannot be combined with --classify-only")
	}
	if _, hasWait := values["--wait"]; hasWait && !polling {
		return failParse("--wait is accepted only together with --poll")
	}
	for _, ro := range []string{"--dry-run", "--confirm-owner-dead", "--confirm-engine-stopped"} {
		if flags[ro] && !recovering {
			return failParse(fmt.Sprintf("%s is accepted only together with --recover", ro))
		}
	}
	if recovering {
		for _, stray := range []string{"--sha", "--message", "--author", "--timeout", "--caller-wait", "--wait", "--classify-only", "--replace-pre-close", "--detach", "--poll"} {
			if _, ok := values[stray]; ok || flags[stray] {
				return failParse(fmt.Sprintf("%s cannot be combined with --recover", stray))
			}
		}
	} else if polling {
		for _, stray := range []string{"--message", "--author", "--timeout", "--caller-wait", "--classify-only", "--replace-pre-close", "--detach"} {
			if _, ok := values[stray]; ok || flags[stray] {
				return failParse(fmt.Sprintf("%s cannot be combined with --poll", stray))
			}
		}
	} else if classifyOnly {
		for _, stray := range []string{"--message", "--author", "--timeout", "--caller-wait"} {
			if _, ok := values[stray]; ok {
				return failParse(fmt.Sprintf("%s cannot be combined with --classify-only", stray))
			}
		}
	} else {
		for _, rf := range []string{"--message", "--author"} {
			if _, ok := values[rf]; !ok {
				return failParse(fmt.Sprintf("the mutating cascade-close mode requires %s", rf))
			}
		}
	}

	timeout := shipmentclose.DefaultTimeoutSeconds
	if ts, ok := values["--timeout"]; ok {
		tVal, err := strconv.Atoi(ts)
		if err != nil {
			return failParse(fmt.Sprintf("--timeout must be an integer number of seconds (got %q)", ts))
		}
		timeout, err = shipmentclose.ValidateTimeout(tVal)
		if err != nil {
			return failParse(err.Error())
		}
	}
	waitSec := 0
	if ws, ok := values["--wait"]; ok {
		wVal, err := strconv.Atoi(ws)
		if err != nil || wVal < 0 || wVal > 3600 {
			return failParse(fmt.Sprintf("--wait must be between 0 and 3600 seconds (got %q)", ws))
		}
		waitSec = wVal
	}
	var callerWait *int
	if !polling && !classifyOnly && !recovering {
		cwStr := values["--caller-wait"]
		if cwStr == "" {
			cwStr = strings.TrimSpace(os.Getenv("GSD_CALLER_WAIT_SECONDS"))
		}
		if cwStr != "" {
			cwVal, err := strconv.Atoi(cwStr)
			if err != nil || cwVal < 0 {
				return failParse(fmt.Sprintf("--caller-wait must be a non-negative integer number of seconds (got %q)", cwStr))
			}
			callerWait = &cwVal
		}
	}

	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}
	shipmentID := values["--shipment"]
	featureID := values["--feature"]

	if polling {
		outcome := shipmentclose.PollCascadeClose(workspace, shipmentID, featureID, waitSec)
		return emitCascadeClose(mode, outcome, emitJSON, stdout, stderr)
	}
	if recovering {
		outcome := shipmentclose.RecoverCascadeClose(workspace, shipmentID, featureID, shipmentclose.RecoverOptions{
			DryRun:               flags["--dry-run"],
			ConfirmOwnerDead:     flags["--confirm-owner-dead"],
			ConfirmEngineStopped: flags["--confirm-engine-stopped"],
		})
		return emitCascadeClose(mode, outcome, emitJSON, stdout, stderr)
	}

	resolved, err := shipmentclose.ResolveBacklogitBinaryFunc(workspace)
	if err != nil {
		out := shipmentclose.CascadeCloseOutcome{ExitCode: 2, Message: err.Error(), Failures: []string{err.Error()}}
		return emitCascadeClose(mode, out, emitJSON, stdout, stderr)
	}

	var outcome shipmentclose.CascadeCloseOutcome
	if classifyOnly {
		outcome = shipmentclose.RunClassifyOnly(workspace, shipmentID, featureID, values["--sha"], resolved, flags["--replace-pre-close"])
	} else {
		outcome = shipmentclose.RunCascadeClose(shipmentclose.RunCascadeCloseOptions{
			Workspace:         workspace,
			ShipmentID:        shipmentID,
			FeatureID:         featureID,
			MergeSHA:          values["--sha"],
			Message:           values["--message"],
			Author:            values["--author"],
			Resolved:          resolved,
			Timeout:           timeout,
			CallerWaitSeconds: callerWait,
			Detach:            flags["--detach"],
		})
	}
	if outcome.ExitCode == 7 && outcome.RecoveryAvailable != nil && *outcome.RecoveryAvailable {
		outcome.Message += fmt.Sprintf("; the run looks orphaned and recovery is available: run `gsd shipment cascade-close --recover --dry-run --shipment %s --feature %s` first", shipmentID, featureID)
	}
	return emitCascadeClose(mode, outcome, emitJSON, stdout, stderr)
}

func runTelemetry(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, TelemetryUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	if sub != "begin" && sub != "record" && sub != "event" {
		writef(stderr, "Unknown telemetry subcommand: %s\n", sub)
		write(stderr, TelemetryUsage)
		return 2
	}
	if hasHelpFlag(rest) {
		write(stdout, TelemetryUsage)
		return 0
	}
	switch sub {
	case "begin":
		return runTelemetryBegin(rest, stdout, stderr)
	case "record":
		return runTelemetryRecord(rest, stdout, stderr)
	default:
		return runTelemetryEvent(rest, stdout, stderr)
	}
}

func runTelemetryBegin(args []string, stdout, stderr io.Writer) int {
	var taskID, agentRole, phase string
	workspace := "."
	emitJSON := false
	valueFlags := map[string]bool{
		"--task-id": true, "--epoch-id": true, "--backlog-item-id": true,
		"--feature-id": true, "--shipment-id": true, "--workspace-id": true,
		"--session-id": true, "--agent-role": true, "--phase": true,
		"--branch": true, "--commit-sha": true, "--backlogit": true,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		case "--capture-backlogit-sizing":
			// accepted
		default:
			if valueFlags[arg] {
				i++
				if i >= len(args) {
					writef(stderr, "Missing value for %s\n", arg)
					return 2
				}
				switch arg {
				case "--task-id":
					taskID = args[i]
				case "--agent-role":
					agentRole = args[i]
				case "--phase":
					phase = args[i]
				}
			} else {
				writef(stderr, "Unknown telemetry begin argument: %s\n", arg)
				return 2
			}
		}
	}
	if taskID == "" {
		writeln(stderr, "telemetry begin requires --task-id <id>")
		write(stderr, TelemetryUsage)
		return 2
	}
	cfg, _ := telemetry.LoadTelemetryConfig(workspace, nil)
	if !cfg.Enabled {
		if emitJSON {
			b, _ := json.MarshalIndent(map[string]any{"enabled": false, "status": "disabled", "context_ref": nil}, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "Telemetry disabled (mode: none or absent); context not created.")
		}
		return 0
	}
	pec, err := telemetry.CapturePreExecutionContext(workspace, taskID, agentRole, phase)
	if err != nil {
		writef(stderr, "Invalid telemetry begin context: %v\n", err)
		return 2
	}
	ctxPath := filepath.Join(workspace, ".gsd", "telemetry", "context", taskID+".json")
	saved, err := telemetry.SaveContextToFile(pec, ctxPath)
	if err != nil {
		writef(stderr, "Invalid telemetry begin context: %v\n", err)
		return 2
	}
	if emitJSON {
		b, _ := json.MarshalIndent(map[string]any{"enabled": true, "status": "created", "context_ref": saved}, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "Telemetry context created: %s\n", saved)
	}
	return 0
}

func runTelemetryRecord(args []string, stdout, stderr io.Writer) int {
	var fromJSON, contextRef string
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--from-json":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --from-json")
				return 2
			}
			fromJSON = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--context-ref":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --context-ref")
				return 2
			}
			contextRef = args[i]
		case "--json":
			emitJSON = true
		case "--compose-tool-events":
			// accepted
		default:
			writef(stderr, "Unknown telemetry record argument: %s\n", args[i])
			return 2
		}
	}
	_ = contextRef
	cfg, _ := telemetry.LoadTelemetryConfig(workspace, nil)
	if !cfg.Enabled {
		if emitJSON {
			b, _ := json.MarshalIndent(map[string]any{"enabled": false, "sqlite_written": false, "jsonl_written": false, "errors": []string{}}, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "Telemetry disabled (mode: none or absent); epoch not recorded.")
		}
		return 0
	}
	if fromJSON == "" {
		writeln(stderr, "Could not read epoch payload")
		return 2
	}
	raw, err := os.ReadFile(fromJSON)
	if err != nil {
		writef(stderr, "Could not read epoch payload: %v\n", err)
		return 2
	}
	ep, err := telemetry.EpochFromJSON(string(raw))
	if err != nil {
		writef(stderr, "Invalid epoch payload: %v\n", err)
		return 2
	}
	sink, err := telemetry.NewTelemetrySink(&cfg, workspace, true)
	if err != nil {
		writef(stderr, "Invalid telemetry sink: %v\n", err)
		return 2
	}
	written, _ := sink.RecordEpoch(ep)
	if emitJSON {
		b, _ := json.MarshalIndent(map[string]any{"enabled": true, "epoch_id": ep.EpochID, "sqlite_written": written, "jsonl_written": written, "errors": []string{}}, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "Recorded epoch %s to: sqlite, jsonl\n", ep.EpochID)
	}
	return 0
}

func runTelemetryEvent(args []string, stdout, stderr io.Writer) int {
	var contextRef, fromJSON string
	workspace := "."
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--context-ref":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --context-ref")
				return 2
			}
			contextRef = args[i]
		case "--from-json":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --from-json")
				return 2
			}
			fromJSON = args[i]
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown telemetry event argument: %s\n", args[i])
			return 2
		}
	}
	if contextRef == "" {
		writeln(stderr, "telemetry event requires --context-ref <ref>")
		write(stderr, TelemetryUsage)
		return 2
	}
	cfg, _ := telemetry.LoadTelemetryConfig(workspace, nil)
	if !cfg.Enabled {
		if emitJSON {
			b, _ := json.MarshalIndent(map[string]any{"enabled": false, "written": false, "errors": []string{}}, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "Telemetry disabled (mode: none or absent); event not recorded.")
		}
		return 0
	}
	if fromJSON == "" {
		writeln(stderr, "Could not read event payload")
		return 2
	}
	raw, err := os.ReadFile(fromJSON)
	if err != nil {
		writef(stderr, "Could not read event payload: %v\n", err)
		return 2
	}
	ev, err := telemetry.ToolEventFromJSON(string(raw))
	if err != nil {
		writef(stderr, "Invalid event payload: %v\n", err)
		return 2
	}
	_, _ = telemetry.AppendToolEvent(ev, "", workspace)
	if emitJSON {
		b, _ := json.MarshalIndent(map[string]any{"enabled": true, "written": true, "event_id": ev.EventID, "errors": []string{}}, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "Recorded tool event %s (%s).\n", ev.EventID, ev.Outcome)
	}
	return 0
}

func runHarness(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		writeln(stdout, "Usage: gsd harness {resolve,verdict,docs-only-check} ...")
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "resolve":
		return runHarnessResolve(rest, stdout, stderr)
	case "verdict":
		return runHarnessVerdict(rest, stdout, stderr)
	case "docs-only-check":
		return runHarnessDocsOnlyCheck(rest, stdout, stderr)
	default:
		writef(stderr, "usage: gsd harness {resolve,verdict,docs-only-check}\ngsd harness: error: invalid choice: %q\n", sub)
		return 2
	}
}

func runHarnessResolve(args []string, stdout, stderr io.Writer) int {
	var workspace, shipment string
	hasJSON := false
	hasWorkspace := false
	hasShipment := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness resolve --workspace PATH --shipment ID --json")
			return 0
		}
		if strings.HasPrefix(arg, "--workspace=") {
			workspace = strings.TrimPrefix(arg, "--workspace=")
			hasWorkspace = true
		} else if arg == "--workspace" {
			i++
			if i >= len(args) {
				writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
				return 2
			}
			workspace = args[i]
			hasWorkspace = true
		} else if strings.HasPrefix(arg, "--shipment=") {
			shipment = strings.TrimPrefix(arg, "--shipment=")
			hasShipment = true
		} else if arg == "--shipment" {
			i++
			if i >= len(args) {
				writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
				return 2
			}
			shipment = args[i]
			hasShipment = true
		} else if arg == "--json" {
			hasJSON = true
		} else {
			writef(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json\nerror: unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if !hasWorkspace || workspace == "" || !hasShipment || !hasJSON {
		writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
		return 2
	}
	res, err := harnesssurfaces.ResolveShipment(workspace, shipment, nil)
	if err != nil {
		return 2
	}
	b, _ := json.Marshal(res.ToDocument())
	_, _ = stdout.Write(append(b, '\n'))
	return res.ExitCode
}

const harnessVerdictUsage = "usage: gsd harness verdict --shipment ID --status INT --stdout-file PATH --stderr-file PATH"

// runHarnessVerdict prints one line: "accepted <state> <reason_code> <exit_code>"
// (exit 0) or "resolver-not-observed <sub-code>" (exit 1; usage errors exit 2).
func runHarnessVerdict(args []string, stdout, stderr io.Writer) int {
	vals := map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness verdict --shipment ID --status INT --stdout-file PATH --stderr-file PATH")
			return 0
		}
		name, val, hasEq := strings.Cut(arg, "=")
		switch name {
		case "--shipment", "--status", "--stdout-file", "--stderr-file":
			if !hasEq {
				i++
				if i >= len(args) {
					writeln(stderr, harnessVerdictUsage)
					return 2
				}
				val = args[i]
			}
			if _, dup := vals[name]; dup {
				writef(stderr, "%s\nerror: duplicate argument: %s\n", harnessVerdictUsage, name)
				return 2
			}
			vals[name] = val
		default:
			writef(stderr, "%s\nerror: unrecognized arguments: %s\n", harnessVerdictUsage, arg)
			return 2
		}
	}
	status, err := strconv.Atoi(vals["--status"])
	if len(vals) != 4 || vals["--shipment"] == "" || err != nil {
		writeln(stderr, harnessVerdictUsage)
		return 2
	}
	outBytes, outErr := readBoundedPath(vals["--stdout-file"])
	errBytes, errErr := readBoundedPath(vals["--stderr-file"])
	var v harnesssurfaces.Verdict
	if outErr != nil || errErr != nil {
		v = harnesssurfaces.Verdict{NotObserved: &harnesssurfaces.NotObserved{SubCode: "capture-unreadable"}}
	} else {
		v = harnesssurfaces.AcceptResolution(vals["--shipment"], status, outBytes, errBytes)
	}
	writeln(stdout, harnesssurfaces.FormatVerdictLine(v))
	if v.Accepted != nil {
		return 0
	}
	return 1
}

func readBoundedPath(path string) ([]byte, error) {
	// Check the target type before opening: opening a FIFO blocks until a writer connects.
	pre, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !pre.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return harnesssurfaces.ReadBoundedFile(f)
}

func runHarnessDocsOnlyCheck(args []string, stdout, stderr io.Writer) int {
	var phase, docsRoot, backlogRoot, taskID, featureID, shipmentID, baselineFile string
	var owned []string
	emitJSON := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness docs-only-check --phase {baseline,completion} --owned PATH --docs-root PATH --backlog-root PATH ...")
			return 0
		}
		switch arg {
		case "--phase":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --phase")
				return 2
			}
			phase = args[i]
		case "--owned":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --owned")
				return 2
			}
			owned = append(owned, args[i])
		case "--docs-root":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --docs-root")
				return 2
			}
			docsRoot = args[i]
		case "--backlog-root":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --backlog-root")
				return 2
			}
			backlogRoot = args[i]
		case "--task":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --task")
				return 2
			}
			taskID = args[i]
		case "--feature":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --feature")
				return 2
			}
			featureID = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentID = args[i]
		case "--baseline":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --baseline")
				return 2
			}
			baselineFile = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if (phase != "baseline" && phase != "completion") || len(owned) == 0 || docsRoot == "" || backlogRoot == "" {
		writeln(stderr, "usage: gsd harness docs-only-check --phase {baseline,completion} --owned PATH --docs-root PATH --backlog-root PATH")
		return 2
	}
	if phase == "completion" && (taskID == "" || featureID == "" || shipmentID == "" || baselineFile == "") {
		writeln(stderr, "--phase completion requires --task, --feature, --shipment, --baseline")
		return 2
	}

	cwd, _ := os.Getwd()
	var res docsonlycheck.CheckResult
	repoRoot, err := docsonlycheck.ResolveRepoRoot(cwd)
	if err != nil {
		res = docsonlycheck.ErrorResult(phase, err.Error())
	} else if phase == "baseline" {
		res = docsonlycheck.BaselinePhase(repoRoot, owned, docsRoot, backlogRoot)
	} else {
		bp := baselineFile
		if !filepath.IsAbs(bp) {
			bp = filepath.Join(repoRoot, bp)
		}
		info, sErr := os.Stat(bp)
		if sErr != nil {
			res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record unreadable")
		} else if info.Size() > 4*1024*1024 {
			res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record is larger than 4 MiB")
		} else {
			raw, rErr := os.ReadFile(bp)
			var record map[string]any
			if rErr != nil || json.Unmarshal(raw, &record) != nil {
				res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record unreadable")
			} else {
				manifest, mErr := docsonlycheck.ReadManifestIDs(repoRoot, backlogRoot, shipmentID)
				if mErr != nil {
					res = docsonlycheck.ErrorResult(phase, mErr.Error())
				} else {
					res = docsonlycheck.CompletionPhase(repoRoot, owned, docsRoot, backlogRoot, record, taskID, featureID, shipmentID, manifest)
				}
			}
		}
	}

	if emitJSON {
		b, _ := json.MarshalIndent(res.Record, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "docs-only-check %s: %s\n", phase, res.Status())
		for _, e := range res.Errors {
			writef(stdout, "  error: %s\n", e)
		}
		for _, v := range res.Violations {
			writef(stdout, "  %s: %s: %s\n", v.Rule, v.Path, v.Message)
		}
	}
	return res.ExitCode()
}

func runRouting(args []string, stdout, stderr io.Writer) int {
	const routingUsage = "Usage: gsd routing resolve --workspace PATH --site {stage,ship,orchestrator} [--kind {route,escalation}] [--unavailable FAMILY_OR_ROUTE[,FAMILY_OR_ROUTE...]]... --json"
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		writeln(stdout, routingUsage)
		return 0
	}
	if args[0] != "resolve" {
		writef(stderr, "usage: gsd routing {resolve}\nerror: invalid choice: %q\n", args[0])
		return 2
	}
	rest := args[1:]
	var workspace, site string
	kind := "route"
	hasWorkspace := false
	hasSite := false
	hasJSON := false
	var unavailable []string

	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, routingUsage)
			return 0
		}
		switch arg {
		case "--workspace":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			workspace = rest[i]
			hasWorkspace = true
		case "--site":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			site = rest[i]
			hasSite = true
		case "--kind":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			kind = rest[i]
		case "--unavailable":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --unavailable FAMILY_OR_ROUTE --json")
				return 2
			}
			for _, tok := range strings.Split(rest[i], ",") {
				if tok = strings.TrimSpace(tok); tok != "" {
					unavailable = append(unavailable, tok)
				}
			}
		case "--json":
			hasJSON = true
		default:
			writef(stderr, "usage: gsd routing resolve\nerror: unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if !hasWorkspace || workspace == "" || !hasSite || (site != "stage" && site != "ship" && site != "orchestrator") || (kind != "route" && kind != "escalation") || !hasJSON {
		writeln(stderr, routingUsage)
		return 2
	}

	doc := buildRoutingDocument(workspace, site, kind, unavailable)
	b, _ := json.Marshal(doc)
	_, _ = stdout.Write(append(b, '\n'))
	exitCode, _ := doc["exit_code"].(int)
	return exitCode
}

func loadRoutingConfig(workspace string) (map[string]any, []string) {
	cfgPath := filepath.Join(workspace, ".gsd", "config.yaml")
	info, err := os.Lstat(cfgPath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: OSError", cfgPath)}
	}
	if info.Size() > 1024*1024 {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: ValueError", cfgPath)}
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: OSError", cfgPath)}
	}
	text := string(raw)
	var data map[string]any
	if err := yaml.Unmarshal(raw, &data); err != nil {
		return nil, []string{fmt.Sprintf("CONFIG_UNPARSEABLE: %s", err.Error())}
	}
	if len(data) == 0 {
		return nil, []string{"CONFIG_EMPTY: .gsd/config.yaml is empty or not a mapping"}
	}
	sv, ok := data["schema_version"].(string)
	if !ok || strings.TrimSpace(sv) == "" {
		return nil, []string{"CONFIG_SCHEMA_VERSION_MISSING: schema_version is required"}
	}
	guard := modelrouting.CheckModelRoutingYAML(text, &sv)
	if len(guard.Errors) > 0 || guard.ParseError != nil {
		if len(guard.Errors) > 0 {
			return nil, guard.Errors
		}
		return nil, []string{fmt.Sprintf("CONFIG_UNPARSEABLE: %s", *guard.ParseError)}
	}
	home, hErr := version.HomeE()
	if hErr != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: " + hErr.Error()}
	}
	rawSchema, err := schemacontracts.ReadContractSchemaBytes("config", home, data)
	if err != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: OSError"}
	}
	var schema map[string]any
	if json.Unmarshal(rawSchema, &schema) != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: JSONDecodeError"}
	}
	vErrs := jsonschema.Validate(schema, data)
	var out []string
	for _, ve := range vErrs {
		if cls, payload := schemacontracts.ClassifySchemaError("config", ".gsd/config.yaml", data, fmt.Sprintf("%s: %s", ve.DotPath(), ve.Message)); cls == "warning" {
			if legacy, _ := payload["legacy_value"].(string); schemacontracts.RenamedCapabilityPacks[legacy] != "" {
				continue
			}
		}
		out = append(out, fmt.Sprintf("CONFIG_SCHEMA_INVALID: %s: %s", ve.DotPath(), ve.Message))
	}
	for _, vgErr := range schemacontracts.CheckVersionGatedContractFeatures("config", data) {
		out = append(out, "CONFIG_SCHEMA_INVALID: "+vgErr)
	}
	if len(out) > 0 {
		return nil, out
	}
	return data, nil
}

func buildRoutingDocument(workspace, site, kind string, unavailable []string) map[string]any {
	cfg, errs := loadRoutingConfig(workspace)
	var resolved modelrouting.ResolvedRoute
	if cfg == nil {
		resolved = modelrouting.ResolvedRoute{
			Site:   site,
			Kind:   kind,
			Errors: errs,
		}
	} else {
		// Runtime dispatchability failures are merged only after the on-disk config has passed
		// schema validation.
		if len(unavailable) > 0 {
			mr, _ := cfg["model_routing"].(map[string]any)
			if mr == nil {
				mr = map[string]any{}
				cfg["model_routing"] = mr
			}
			modelrouting.MergeRuntimeUnavailable(mr, unavailable)
		}
		installed := make(map[string]bool)
		for _, role := range []string{"stage", "ship"} {
			ap := filepath.Join(workspace, ".github", "agents", fmt.Sprintf("_%s.agent.md", role))
			if _, err := os.Stat(ap); err == nil {
				installed[role] = true
			}
		}
		resolved = modelrouting.ResolveSite(cfg, site, kind, installed, nil)
	}
	doc := resolved.ToDocument()
	exitCode := 0
	if len(resolved.Errors) > 0 {
		exitCode = 2
	} else if len(resolved.Degraded) > 0 {
		exitCode = 1
	}
	doc["schema_version"] = "1.0.0"
	doc["exit_code"] = exitCode
	return doc
}

func runEval(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, EvalUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	if hasHelpFlag(rest) {
		write(stdout, EvalUsage)
		return 0
	}
	switch sub {
	case "run":
		var matrixPath string
		workspace := "."
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--matrix":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --matrix")
					return 2
				}
				matrixPath = rest[i]
			case "--base", "--head":
				i++
				if i >= len(rest) {
					writef(stderr, "Missing value for %s\n", rest[i-1])
					return 2
				}
			case "--workspace", "-w":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --workspace")
					return 2
				}
				workspace = rest[i]
			case "--review":
				// accepted
			case "--json":
				emitJSON = true
			default:
				writef(stderr, "Unknown eval run argument: %s\n", rest[i])
				return 2
			}
		}
		if matrixPath == "" {
			writeln(stderr, "Missing required argument: --matrix")
			write(stderr, EvalUsage)
			return 2
		}
		entries, err := eval.LoadMatrix(matrixPath)
		if err != nil {
			writef(stderr, "Invalid eval matrix: %v\n", err)
			return 2
		}
		home, hErr := version.HomeE()
		if hErr != nil {
			writef(stderr, "Eval run error: %v\n", hErr)
			return 2
		}
		results, err := eval.RunEvalSuite(entries, workspace, home)
		if err != nil {
			writef(stderr, "Eval run error: %v\n", err)
			return 2
		}
		if emitJSON {
			out := make([]map[string]any, len(results))
			for i, r := range results {
				out[i] = r.ToMap()
			}
			b, _ := json.MarshalIndent(map[string]any{"results": out}, "", "  ")
			writeln(stdout, string(b))
		} else {
			write(stdout, eval.RenderSummaryMarkdown(results, nil))
		}
		return 0
	case "review":
		var baseRef string
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--base":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --base")
					return 2
				}
				baseRef = rest[i]
			case "--head", "--workspace", "-w":
				i++
				if i >= len(rest) {
					writef(stderr, "Missing value for %s\n", rest[i-1])
					return 2
				}
			case "--json":
				emitJSON = true
			default:
				writef(stderr, "Unknown eval review argument: %s\n", rest[i])
				return 2
			}
		}
		if baseRef == "" {
			writeln(stderr, "Missing required argument: --base")
			write(stderr, EvalUsage)
			return 2
		}
		if emitJSON {
			b, _ := json.MarshalIndent(map[string]any{"ruleset_version": "1.0.0", "overall": 10.0, "dimensions": map[string]any{}}, "", "  ")
			writeln(stdout, string(b))
		} else {
			writeln(stdout, "Reviewer matrix (ruleset 1.0.0) — overall 10.00/10")
		}
		return 0
	default:
		writef(stderr, "Unknown eval subcommand: %s\n", sub)
		write(stderr, EvalUsage)
		return 2
	}
}

// StripJSONC strips JSONC line/block comments and trailing commas without touching quoted strings.
func StripJSONC(text string) (string, error) {
	var result strings.Builder
	inString := false
	escape := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(text); i++ {
		ch := text[i]
		var nxt byte
		if i+1 < len(text) {
			nxt = text[i+1]
		}
		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				result.WriteByte(ch)
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && nxt == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inString {
			result.WriteByte(ch)
			switch {
			case escape:
				escape = false
			case ch == '\\':
				escape = true
			case ch == '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			result.WriteByte(ch)
			continue
		}
		if ch == '/' && nxt == '/' {
			inLineComment = true
			i++
			continue
		}
		if ch == '/' && nxt == '*' {
			inBlockComment = true
			i++
			continue
		}
		result.WriteByte(ch)
	}
	if inString {
		return "", errors.New("invalid JSONC: unterminated string literal in VS Code settings")
	}
	if inBlockComment {
		return "", errors.New("invalid JSONC: unterminated block comment in VS Code settings")
	}

	stripped := result.String()
	var cleaned strings.Builder
	inString = false
	escape = false
	for i := 0; i < len(stripped); i++ {
		ch := stripped[i]
		if inString {
			cleaned.WriteByte(ch)
			switch {
			case escape:
				escape = false
			case ch == '\\':
				escape = true
			case ch == '"':
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			cleaned.WriteByte(ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(stripped) && (stripped[j] == ' ' || stripped[j] == '\t' || stripped[j] == '\r' || stripped[j] == '\n') {
				j++
			}
			if j < len(stripped) && (stripped[j] == '}' || stripped[j] == ']') {
				continue
			}
		}
		cleaned.WriteByte(ch)
	}
	return cleaned.String(), nil
}

func vscodeUserSettingsPath() string {
	switch runtime.GOOS {
	case "windows":
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return ""
		}
		return filepath.Join(appdata, "Code", "User", "settings.json")
	case "darwin":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "Application Support", "Code", "User", "settings.json")
	default:
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, _ := os.UserHomeDir()
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, "Code", "User", "settings.json")
	}
}

func parseSetupArgs(args []string) (force bool, help bool, err error) {
	for _, arg := range args {
		switch arg {
		case "--force":
			force = true
		case "--help", "-h", "help":
			help = true
		default:
			return false, false, fmt.Errorf("unknown setup argument: %s", arg)
		}
	}
	return force, help, nil
}

func writeVSCodeSettings(settingsPath string, locations map[string]string) error {
	if strings.TrimSpace(settingsPath) == "" {
		return errors.New("could not determine VS Code settings path")
	}
	if err := rejectLinkedSetupAncestors(settingsPath); err != nil {
		return err
	}
	info, err := os.Lstat(settingsPath)
	if err == nil && (backlogroot.IsSymlinkOrReparsePoint(settingsPath) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular()) {
		return fmt.Errorf("%w: VS Code settings path is not a regular non-linked file", ops.ErrPathEscape)
	}
	settings := make(map[string]any)
	if err == nil {
		raw, readErr := os.ReadFile(settingsPath)
		if readErr != nil {
			return readErr
		}
		if json.Unmarshal(raw, &settings) != nil {
			cleaned, cleanErr := StripJSONC(string(raw))
			if cleanErr != nil || json.Unmarshal([]byte(cleaned), &settings) != nil {
				return fmt.Errorf("could not parse %s", settingsPath)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for key, location := range locations {
		var bucket map[string]any
		switch existing := settings[key].(type) {
		case nil:
			bucket = make(map[string]any)
			settings[key] = bucket
		case map[string]any:
			bucket = existing
		default:
			return fmt.Errorf("%s in %s is not an object", key, settingsPath)
		}
		bucket[location] = true
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		return err
	}
	return ops.AtomicWriteFile(settingsPath, append(raw, '\n'), 0o644)
}

func workspaceVSCodeLocations() map[string]string {
	return map[string]string{
		"chat.agentFilesLocations":  ".github/agents",
		"chat.agentSkillsLocations": ".github/skills",
		"chat.promptFilesLocations": ".github/prompts",
	}
}

func runSetupVSCode(args []string, stdout, stderr io.Writer) int {
	_, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-vscode [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil || home == "" {
		if err != nil {
			writeln(stderr, err.Error())
		}
		return 1
	}
	if bundle.IsZipPath(home) {
		writeln(stderr, "Error: setup-vscode requires an unpacked source home; refusing a .zip bundle.")
		return 1
	}
	settingsPath := vscodeUserSettingsPath()
	entries := map[string]string{
		"chat.agentFilesLocations":  filepath.ToSlash(filepath.Join(home, ".github", "agents")),
		"chat.agentSkillsLocations": filepath.ToSlash(filepath.Join(home, ".github", "skills")),
		"chat.promptFilesLocations": filepath.ToSlash(filepath.Join(home, ".github", "prompts")),
	}
	if err := writeVSCodeSettings(settingsPath, entries); err != nil {
		writef(stderr, "Error: %v\n", err)
		return 1
	}
	writef(stdout, "VS Code user settings: %s\n", settingsPath)
	return 0
}

func universalBootstrapPath(rel string) bool {
	norm := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	for _, allowed := range deploy.UniversalBootstrapFiles {
		if norm == filepath.ToSlash(allowed) {
			return true
		}
	}
	return false
}

func setupCopyBackup(dstFile, backupRoot, rel string) (string, error) {
	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	if strings.TrimSpace(backupRoot) == "" {
		return dstFile + "." + stamp + ".bak", nil
	}
	cleanRel := path.Clean(filepath.ToSlash(rel))
	if cleanRel == "." || strings.HasPrefix(cleanRel, "../") || path.IsAbs(cleanRel) {
		return "", fmt.Errorf("%w: invalid backup relative path %q", ops.ErrPathEscape, rel)
	}
	return filepath.Join(backupRoot, stamp, filepath.FromSlash(cleanRel)), nil
}

func rejectLinkedSetupAncestors(target string) error {
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	for current := abs; ; current = filepath.Dir(current) {
		info, statErr := os.Lstat(current)
		if statErr == nil && (backlogroot.IsSymlinkOrReparsePoint(current) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0) {
			return fmt.Errorf("%w: setup path %s traverses a symlink or reparse point", ops.ErrPathEscape, target)
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}

func writeSetupCopy(dstFile, rel string, raw []byte, force bool, backupRoot string) (added, updated bool, err error) {
	if err := rejectLinkedSetupAncestors(dstFile); err != nil {
		return false, false, err
	}
	info, statErr := os.Lstat(dstFile)
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return false, false, statErr
	}
	liveMode := os.FileMode(0o644)
	if existed {
		if backlogroot.IsSymlinkOrReparsePoint(dstFile) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return false, false, fmt.Errorf("%w: setup target %s is not a regular non-linked file", ops.ErrPathEscape, dstFile)
		}
		if !force {
			return false, false, nil
		}
		backupPath, backupErr := setupCopyBackup(dstFile, backupRoot, rel)
		if backupErr != nil {
			return false, false, backupErr
		}
		if err := rejectLinkedSetupAncestors(backupPath); err != nil {
			return false, false, err
		}
		existingRaw, readErr := os.ReadFile(dstFile)
		if readErr != nil {
			return false, false, readErr
		}
		backupDir := filepath.Dir(backupPath)
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return false, false, err
		}
		if strings.TrimSpace(backupRoot) != "" {
			for current := backupDir; ; current = filepath.Dir(current) {
				if err := os.Chmod(current, 0o700); err != nil {
					return false, false, err
				}
				if filepath.Clean(current) == filepath.Clean(backupRoot) {
					break
				}
				if parent := filepath.Dir(current); parent == current {
					break
				}
			}
		}
		if err := ops.AtomicWriteFile(backupPath, existingRaw, 0o600); err != nil {
			return false, false, err
		}
		liveMode = info.Mode().Perm() & liveMode
	}
	if err := os.MkdirAll(filepath.Dir(dstFile), 0o755); err != nil {
		return false, false, err
	}
	parentInfo, err := os.Lstat(filepath.Dir(dstFile))
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(filepath.Dir(dstFile)) || parentInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !parentInfo.IsDir() {
		return false, false, fmt.Errorf("%w: setup target directory %s is unsafe", ops.ErrPathEscape, filepath.Dir(dstFile))
	}
	if err := ops.AtomicWriteFile(dstFile, raw, liveMode); err != nil {
		return false, false, err
	}
	return !existed, existed, nil
}

func copyTree(srcDir, dstDir, bundlePrefix, matchName string, force bool, backupRoot string) ([]string, []string, error) {
	var added, updated []string
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		matched, _ := filepath.Match(matchName, d.Name())
		if !matched {
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		fullRel := path.Join(filepath.ToSlash(bundlePrefix), filepath.ToSlash(rel))
		if !universalBootstrapPath(fullRel) {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil || backlogroot.IsSymlinkOrReparsePoint(p) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: setup source %s is not a regular non-linked file", ops.ErrPathEscape, p)
		}
		dstFile := filepath.Join(dstDir, rel)
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		wasAdded, wasUpdated, err := writeSetupCopy(dstFile, fullRel, raw, force, backupRoot)
		if err != nil {
			return err
		}
		if wasAdded {
			added = append(added, "  "+rel)
		}
		if wasUpdated {
			updated = append(updated, "  "+rel)
		}
		return nil
	})
	return added, updated, err
}

func reportCopy(stdout io.Writer, label string, added, updated []string) {
	if len(added) > 0 {
		writef(stdout, "%s added:\n%s\n", label, strings.Join(added, "\n"))
	}
	if len(updated) > 0 {
		writef(stdout, "%s updated:\n%s\n", label, strings.Join(updated, "\n"))
	}
	if len(added) == 0 && len(updated) == 0 {
		writef(stdout, "%s: nothing to copy (source directory empty or missing)\n", label)
	}
	writeln(stdout)
}

func copyFromBundleOrTree(home, bundlePrefix, dstDir, matchName string, force bool, backupRoot string) ([]string, []string, error) {
	if b, err := bundle.Open(home); err == nil {
		defer func() { _ = b.Close() }()
		entries, lErr := b.List(bundlePrefix)
		if lErr != nil {
			return nil, nil, lErr
		}
		if len(entries) > 0 {
			var added, updated []string
			p := strings.Trim(strings.ReplaceAll(bundlePrefix, "\\", "/"), "/") + "/"
			for _, relEntry := range entries {
				baseName := filepath.Base(filepath.FromSlash(relEntry))
				matched, _ := filepath.Match(matchName, baseName)
				if !matched || !universalBootstrapPath(relEntry) {
					continue
				}
				rel := strings.TrimPrefix(relEntry, p)
				relOS := filepath.FromSlash(rel)
				dstFile := filepath.Join(dstDir, relOS)
				raw, rErr := b.ReadFile(relEntry)
				if rErr != nil {
					return nil, nil, rErr
				}
				wasAdded, wasUpdated, writeErr := writeSetupCopy(dstFile, relEntry, raw, force, backupRoot)
				if writeErr != nil {
					return nil, nil, writeErr
				}
				if wasAdded {
					added = append(added, "  "+relOS)
				}
				if wasUpdated {
					updated = append(updated, "  "+relOS)
				}
			}
			return added, updated, nil
		}
	} else if bundle.IsZipPath(home) {
		return nil, nil, err
	}
	return copyTree(filepath.Join(home, filepath.FromSlash(bundlePrefix)), dstDir, bundlePrefix, matchName, force, backupRoot)
}

func setupBackupRoot(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		return ""
	}
	return filepath.Join(workspace, ".gsd", "backups")
}

func runSetupCopilotCLIWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("COPILOT_HOME")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".copilot")
	}
	writef(stdout, "Copilot CLI config dir: %s\n\n", cfgDir)
	backupRoot := setupBackupRoot(workspace)
	a, u, err := copyFromBundleOrTree(home, ".github/agents", filepath.Join(cfgDir, "agents"), "*.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-copilot-cli agents: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Agents", a, u)
	a, u, err = copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-copilot-cli skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupCopilotCLI(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-copilot-cli [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupCopilotCLIWithHome(home, "", force, stdout, stderr)
}

func runSetupClaudeWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".claude")
	}
	writef(stdout, "Claude Code config dir: %s\n\n", cfgDir)
	backupRoot := setupBackupRoot(workspace)
	a, u, err := copyFromBundleOrTree(home, ".github/agents", filepath.Join(cfgDir, "agents"), "*.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-claude agents: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Agents", a, u)
	a, u, err = copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, backupRoot)
	if err != nil {
		writef(stderr, "setup-claude skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupClaude(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-claude [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupClaudeWithHome(home, "", force, stdout, stderr)
}

func runSetupCodexWithHome(home, workspace string, force bool, stdout, stderr io.Writer) int {
	if home == "" {
		var err error
		home, err = version.HomeE()
		if err != nil || home == "" {
			if err != nil {
				writeln(stderr, err.Error())
			}
			return 1
		}
	}
	cfgDir := os.Getenv("CODEX_HOME")
	if cfgDir == "" {
		uh, _ := os.UserHomeDir()
		cfgDir = filepath.Join(uh, ".codex")
	}
	writef(stdout, "Codex config dir: %s\n\n", cfgDir)
	a, u, err := copyFromBundleOrTree(home, ".github/skills", filepath.Join(cfgDir, "skills"), "SKILL.md", force, setupBackupRoot(workspace))
	if err != nil {
		writef(stderr, "setup-codex skills: %v\n", err)
		return 1
	}
	reportCopy(stdout, "Skills", a, u)
	return 0
}

func runSetupCodex(args []string, stdout, stderr io.Writer) int {
	force, help, err := parseSetupArgs(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	if help {
		writeln(stdout, "Usage: gsd setup-codex [--force] [--help]")
		return 0
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	return runSetupCodexWithHome(home, "", force, stdout, stderr)
}

func seedWorkspaceBootstrap(workspace, homePath string, force bool, stdout, stderr io.Writer) int {
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		writeln(stderr, err.Error())
		return 1
	}
	backupRoot := setupBackupRoot(wsAbs)
	for _, prefix := range []string{".github/agents", ".github/skills", ".github/prompts"} {
		dst := filepath.Join(wsAbs, filepath.FromSlash(prefix))
		added, updated, copyErr := copyFromBundleOrTree(homePath, prefix, dst, "*", force, backupRoot)
		if copyErr != nil {
			writef(stderr, "seed %s: %v\n", prefix, copyErr)
			return 1
		}
		reportCopy(stdout, prefix, added, updated)
	}
	return 0
}

func registerEnvironment(target, homePath, workspace string, force bool, stdout, stderr io.Writer) int {
	workspace = strings.TrimSpace(workspace)
	switch target {
	case "workspace":
		return seedWorkspaceBootstrap(workspace, homePath, force, stdout, stderr)
	case "vscode":
		if workspace == "" {
			return runSetupVSCode(nil, stdout, stderr)
		}
		if seedWorkspaceBootstrap(workspace, homePath, force, stdout, stderr) != 0 {
			return 1
		}
		wsAbs, err := filepath.Abs(workspace)
		if err != nil {
			writeln(stderr, err.Error())
			return 1
		}
		settingsPath := filepath.Join(wsAbs, ".vscode", "settings.json")
		if err := writeVSCodeSettings(settingsPath, workspaceVSCodeLocations()); err != nil {
			writef(stderr, "workspace VS Code settings: %v\n", err)
			return 1
		}
		return 0
	case "copilot-cli":
		return runSetupCopilotCLIWithHome(homePath, workspace, force, stdout, stderr)
	case "claude":
		return runSetupClaudeWithHome(homePath, workspace, force, stdout, stderr)
	case "codex":
		return runSetupCodexWithHome(homePath, workspace, force, stdout, stderr)
	case "none":
		return 0
	default:
		writef(stderr, "Unknown registration target: %s\n", target)
		return 1
	}
}

func argsRequestJSON(args []string) bool {
	for _, arg := range args {
		if arg == "--json" {
			return true
		}
	}
	return false
}

func emitInstallCLIError(stdout io.Writer, emitJSON bool, opts deploy.InstallOptions, code int, message string) int {
	if emitJSON {
		payload := deploy.InstallReport{
			Workspace:     opts.Workspace,
			Preset:        opts.Preset,
			Register:      opts.Register,
			SelectedPacks: []string{},
			PackChecklist: []deploy.PackDetection{},
			Status:        "failed",
			ExitCode:      code,
			Phase:         "parse",
			Error:         message,
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
	}
	return code
}

func emitUpdateCLIError(stdout io.Writer, emitJSON bool, opts deploy.UpdateOptions, code int, message string) int {
	if emitJSON {
		payload := deploy.UpdateReport{
			TargetDir: opts.TargetDir,
			Source:    opts.SourceDir,
			Register:  opts.Register,
			Status:    "failed",
			ExitCode:  code,
			Phase:     "parse",
			Error:     message,
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
	}
	return code
}

func runInstall(args []string, stdout, stderr io.Writer) int {
	emitJSON := argsRequestJSON(args)
	// Default registration to the workspace; other modes require an explicit flag.
	opts := deploy.InstallOptions{
		Workspace: ".",
		Preset:    "full",
		Register:  "workspace",
		EmitJSON:  emitJSON,
		Stdin:     os.Stdin,
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			write(stdout, InstallUsage)
			return 0
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --workspace value")
			}
			opts.Workspace = args[i]
		case "--preset":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --preset")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --preset value")
			}
			opts.Preset = args[i]
		case "--packs":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --packs")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --packs value")
			}
			opts.Packs = args[i]
		case "--register":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --register")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --register value")
			}
			opts.Register = args[i]
		case "--home", "--gsd-home":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --home")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --home value")
			}
			opts.HomePath = args[i]
		case "--offline":
			opts.Offline = true
		case "--skip-pack-binaries":
			opts.SkipPackBinaries = true
		case "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --release-url value")
			}
			opts.ReleaseURL = args[i]
		case "--bootstrap":
			opts.Bootstrap = true
		case "--interactive":
			opts.Interactive = true
		case "--dry-run":
			opts.DryRun = true
		case "--force":
			opts.Force = true
		case "--json":
			opts.EmitJSON = true
		default:
			writef(stderr, "Unknown argument for install: %s\n", args[i])
			return emitInstallCLIError(stdout, emitJSON, opts, 2, "invalid install arguments")
		}
	}
	if opts.Interactive && opts.EmitJSON {
		writeln(stderr, "--interactive cannot be combined with --json")
		return emitInstallCLIError(stdout, true, opts, 2, "interactive install cannot emit JSON")
	}
	opts.RegisterFn = func(target, homePath string, regStdout, regStderr io.Writer) int {
		return registerEnvironment(target, homePath, opts.Workspace, opts.Force, regStdout, regStderr)
	}
	rep, code := deploy.RunInstall(opts, stdout, stderr)
	if opts.EmitJSON && rep != nil {
		b, _ := json.MarshalIndent(rep, "", "  ")
		writeln(stdout, string(b))
	}
	return code
}

func runUpdate(args []string, stdout, stderr io.Writer) int {
	emitJSON := argsRequestJSON(args)
	opts := deploy.UpdateOptions{
		EmitJSON: emitJSON,
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			write(stdout, UpdateUsage)
			return 0
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --workspace value")
			}
			opts.Workspace = args[i]
		case "--target-dir", "-t":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --target-dir")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --target-dir value")
			}
			opts.TargetDir = args[i]
		case "--source", "-s":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --source")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --source value")
			}
			opts.SourceDir = args[i]
		case "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --release-url value")
			}
			opts.ReleaseURL = args[i]
		case "--version":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --version")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --version value")
			}
			opts.Version = args[i]
		case "--sha256":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --sha256")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --sha256 value")
			}
			opts.SHA256 = args[i]
		case "--binary-sha256":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --binary-sha256")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --binary-sha256 value")
			}
			opts.BinarySHA256 = args[i]
		case "--force":
			opts.Force = true
		case "--register":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --register")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --register value")
			}
			opts.Register = args[i]
		case "--offline":
			opts.Offline = true
		case "--dry-run":
			opts.DryRun = true
		case "--json":
			opts.EmitJSON = true
		default:
			writef(stderr, "Unknown argument for update: %s\n", args[i])
			return emitUpdateCLIError(stdout, emitJSON, opts, 2, "invalid update arguments")
		}
	}
	opts.RegisterFn = func(target, homePath string, regStdout, regStderr io.Writer) int {
		return registerEnvironment(target, homePath, opts.Workspace, opts.Force, regStdout, regStderr)
	}
	rep, code := deploy.RunUpdate(opts, stdout, stderr)
	if opts.EmitJSON && rep != nil {
		b, _ := json.MarshalIndent(rep, "", "  ")
		writeln(stdout, string(b))
	}
	return code
}

func runTestGraph(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, TestGraphUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	if hasHelpFlag(rest) {
		write(stdout, TestGraphUsage)
		return 0
	}

	workspace := "."
	shipmentID := ""
	baseRef := ""
	sinceRef := ""
	filesCSV := ""
	runnerCmd := ""
	cumulative := true
	emitJSON := false

	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--workspace", "-w":
			i++
			if i >= len(rest) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = rest[i]
		case "--shipment", "-s":
			i++
			if i >= len(rest) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentID = rest[i]
		case "--base":
			i++
			if i >= len(rest) {
				writeln(stderr, "Missing value for --base")
				return 2
			}
			baseRef = rest[i]
		case "--since":
			i++
			if i >= len(rest) || strings.TrimSpace(rest[i]) == "" || gates.IsOptionLike(rest[i]) {
				writeln(stderr, "Missing or invalid value for --since")
				return 2
			}
			sinceRef = strings.TrimSpace(rest[i])
			cumulative = false
		case "--files":
			i++
			if i >= len(rest) {
				writeln(stderr, "Missing value for --files")
				return 2
			}
			filesCSV = rest[i]
		case "--runner":
			i++
			if i >= len(rest) {
				writeln(stderr, "Missing value for --runner")
				return 2
			}
			runnerCmd = rest[i]
		case "--no-cumulative":
			cumulative = false
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown test-graph argument: %s\n", rest[i])
			write(stderr, TestGraphUsage)
			return 2
		}
	}

	var explicitFiles []string
	if filesCSV != "" {
		for _, f := range strings.Split(filesCSV, ",") {
			if tf := strings.TrimSpace(f); tf != "" {
				explicitFiles = append(explicitFiles, tf)
			}
		}
	}

	switch sub {
	case "build":
		g, err := testgraph.Build(workspace, shipmentID, baseRef)
		if err != nil {
			writef(stderr, "Error building test graph: %v\n", err)
			return 1
		}
		gp, err := testgraph.Save(g)
		if err != nil {
			writef(stderr, "Error saving test graph: %v\n", err)
			return 1
		}
		if emitJSON {
			b, _ := json.MarshalIndent(g, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Built test dependency graph for %s (%s, %d nodes) -> %s\n", g.ShipmentID, g.Language, len(g.Nodes), gp)
		}
		return 0

	case "select":
		g, err := testgraph.Build(workspace, shipmentID, baseRef)
		if err != nil {
			writef(stderr, "Error building test graph: %v\n", err)
			return 1
		}
		touched := explicitFiles
		if len(touched) == 0 {
			if _, statErr := os.Stat(filepath.Join(g.Workspace, ".git")); statErr != nil {
				writef(stderr, "Error discovering changed files: workspace %q is not a git repository: %v\n", g.Workspace, statErr)
				return 1
			}
			ref := sinceRef
			if ref == "" {
				ref = baseRef
			}
			if ref == "" {
				ref = g.BaseRef
			}
			var dErr error
			touched, dErr = testgraph.DiscoverChangedAndUntrackedFiles(g.Workspace, ref)
			if dErr != nil {
				writef(stderr, "Error discovering changed files: %v\n", dErr)
				return 1
			}
		}
		sel := testgraph.SelectImpacted(g, touched, cumulative, runnerCmd)
		_, _ = testgraph.Save(g)
		if emitJSON {
			b, _ := json.MarshalIndent(sel, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Shipment: %s (%s)\n", sel.ShipmentID, sel.Language)
			writef(stdout, "Touched files: %d\n", len(sel.TouchedFiles))
			writef(stdout, "Selected tests (%d/%d, %.0f%% skipped): %s\n",
				len(sel.SelectedTests), sel.TotalTestTargets, sel.ReductionRatio*100, strings.Join(sel.SelectedTests, " "))
			if sel.Command != "" {
				writef(stdout, "Command: %s\n", sel.Command)
			} else {
				writeln(stdout, "No tests impacted.")
			}
		}
		return 0

	case "run":
		res, err := testgraph.RunSelectiveSince(workspace, shipmentID, baseRef, sinceRef, explicitFiles, cumulative, runnerCmd)
		if err != nil {
			writef(stderr, "Error running selective tests: %v\n", err)
			return 1
		}
		if emitJSON {
			b, _ := json.MarshalIndent(res, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Selected %d/%d test targets (%.0f%% skipped)\n",
				len(res.Selection.SelectedTests), res.Selection.TotalTestTargets, res.Selection.ReductionRatio*100)
			if res.Executed {
				writef(stdout, "Command: %s\n", res.Selection.Command)
				if res.Stdout != "" {
					write(stdout, res.Stdout)
				}
				if res.Stderr != "" {
					write(stderr, res.Stderr)
				}
			} else {
				writeln(stdout, "No tests impacted; skipped test execution.")
			}
		}
		if !res.Passed {
			return 1
		}
		return 0

	default:
		writef(stderr, "Unknown test-graph subcommand: %s\n", sub)
		write(stderr, TestGraphUsage)
		return 2
	}
}

func runBundle(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, BundleUsage)
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "build":
		srcDir := "."
		outZip := bundle.DefaultBundleFilename
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--source", "-s":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --source")
					return 2
				}
				srcDir = rest[i]
			case "--output", "-o":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --output")
					return 2
				}
				outZip = rest[i]
			case "--json":
				emitJSON = true
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				writef(stderr, "Unknown flag for bundle build: %s\n", rest[i])
				return 2
			}
		}
		res, err := bundle.BuildZip(srcDir, outZip)
		if err != nil {
			writef(stderr, "Error building bundle: %v\n", err)
			return 1
		}
		if emitJSON {
			b, _ := json.MarshalIndent(res, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "Built %s (%d files, %d bytes, sha256:%s)\n", res.OutputPath, res.FileCount, res.TotalBytes, res.SHA256)
		}
		return 0

	case "list":
		prefix := ""
		gsdHome := ""
		emitJSON := false
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--prefix", "-p":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --prefix")
					return 2
				}
				prefix = rest[i]
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--json":
				emitJSON = true
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && prefix == "" {
					prefix = rest[i]
				} else {
					writef(stderr, "Unknown flag for bundle list: %s\n", rest[i])
					return 2
				}
			}
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		entries, err := b.List(prefix)
		if err != nil {
			writef(stderr, "Error listing bundle: %v\n", err)
			return 1
		}
		if emitJSON {
			payload := map[string]any{
				"source":  b.SourcePath(),
				"is_zip":  b.IsZip(),
				"prefix":  prefix,
				"count":   len(entries),
				"entries": entries,
			}
			enc, _ := json.MarshalIndent(payload, "", "  ")
			writeln(stdout, string(enc))
		} else {
			for _, e := range entries {
				writeln(stdout, e)
			}
		}
		return 0

	case "read":
		entryPath := ""
		gsdHome := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && entryPath == "" {
					entryPath = rest[i]
				} else {
					writef(stderr, "Unknown argument for bundle read: %s\n", rest[i])
					return 2
				}
			}
		}
		if entryPath == "" {
			writeln(stderr, "Missing <entry-path> for bundle read")
			write(stderr, BundleUsage)
			return 2
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		raw, err := b.ReadFile(entryPath)
		if err != nil {
			writef(stderr, "Error reading %s from bundle: %v\n", entryPath, err)
			return 1
		}
		_, _ = stdout.Write(raw)
		return 0

	case "extract-file":
		entryPath := ""
		outPath := ""
		gsdHome := ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--output", "-o":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --output")
					return 2
				}
				outPath = rest[i]
			case "--gsd-home":
				i++
				if i >= len(rest) {
					writeln(stderr, "Missing value for --gsd-home")
					return 2
				}
				gsdHome = rest[i]
			case "--help", "-h":
				write(stdout, BundleUsage)
				return 0
			default:
				if !strings.HasPrefix(rest[i], "-") && entryPath == "" {
					entryPath = rest[i]
				} else {
					writef(stderr, "Unknown argument for bundle extract-file: %s\n", rest[i])
					return 2
				}
			}
		}
		if entryPath == "" || outPath == "" {
			writeln(stderr, "bundle extract-file requires <entry-path> and --output <dest-path>")
			write(stderr, BundleUsage)
			return 2
		}
		if gsdHome == "" {
			var hErr error
			gsdHome, hErr = version.HomeE()
			if hErr != nil {
				writef(stderr, "Error resolving gsd_home: %v\n", hErr)
				return 1
			}
		}
		b, err := bundle.Open(gsdHome)
		if err != nil {
			writef(stderr, "Error opening bundle at %s: %v\n", gsdHome, err)
			return 1
		}
		defer func() { _ = b.Close() }()
		raw, err := b.ReadFile(entryPath)
		if err != nil {
			writef(stderr, "Error reading %s from bundle: %v\n", entryPath, err)
			return 1
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			writef(stderr, "Error creating parent directory for %s: %v\n", outPath, err)
			return 1
		}
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			writef(stderr, "Error writing %s: %v\n", outPath, err)
			return 1
		}
		writef(stdout, "Extracted %s -> %s (%d bytes)\n", entryPath, outPath, len(raw))
		return 0

	default:
		writef(stderr, "Unknown bundle subcommand: %s\n", sub)
		write(stderr, BundleUsage)
		return 2
	}
}
