package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/version"
	"github.com/softwaresalt/GSD/internal/workflow"
)

// Usage is the top-level CLI usage text.
const Usage = `gsd — agent harness framework

Usage:
  gsd home              Print the gsd installation path
  gsd version [--no-update-check] [--release-url <url>]  Print the installed version and check for updates
  gsd install           Bootstrap .bin; register workspace/vscode/copilot-cli/claude/codex; --offline and --skip-pack-binaries
  gsd update            Install/update the two-file runtime in .bin; supports --offline and workspace registration
  gsd verify-workspace  Deterministically verify an installed workspace harness
  gsd render-self       Materialize or check the dogfood harness from this checkout
  gsd test-graph        Build, select, or run shipment-scoped dependency-graph selective tests
  gsd stage verify      Verify Stage readiness, Markdown, plan cadence, and generated files
  gsd ship              Start, verify, or close a shipment with a single lifecycle command
  gsd gate check        Run deterministic validation gates on modified files
  gsd gate file-budgets Admit proposed, live task, or shipment File Budgets (read-only)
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
	case "render-self":
		return runRenderSelf(rest, stdout, stderr)
	case "test-graph":
		return runTestGraphWithFormat(rest, stdout, stderr)
	case "stage":
		return runStage(rest, stdout, stderr)
	case "ship":
		return runShip(rest, stdout, stderr)
	case "gate":
		return runGateWithFormatInput(rest, stdin, stdout, stderr)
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
		return workflow.RunCompactContextCheck(rest, stdout, stderr)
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
