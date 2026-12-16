package cli

import (
	"io"

	"github.com/softwaresalt/GSD/internal/workflow"
)

// WorkflowUsage is the gsd workflow command help text.
const WorkflowUsage = `gsd workflow — task-bound completion and pre-PR composites

Usage:
  gsd workflow task-finish --shipment <id> --task <task> [--head <commit>|HEAD] [--session-id <id>]
    [--baseline <leaf-snapshot> --owned <csv>] [--base <ref>] [--since <ref>] [--runner <command>]
    [--workspace <path>] [--json|--format toon|json|text]
  gsd workflow rubber-duck-receipt --shipment <id> --task <task> --head <40-hex-commit>
    --verdict PASS|FAIL [--p0 <n>] [--p1 <n>] [--session-id <id>] [--workspace <path>]
  gsd workflow pre-pr --shipment <id> [--runner <command>] [--skip-rubber-duck-check --operator-reason <reason>]
    [--linux-ci|--linux-ci-full|--no-linux-ci] [--require-linux-runtime]
    [--timeout <duration>]
    [--session-id <id>] [--workspace <path>] [--json|--format toon|json|text]
`

func runWorkflow(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || hasHelpFlag(args) {
		write(stdout, WorkflowUsage)
		return 0
	}
	sub := args[0]
	switch sub {
	case "task-finish":
		return workflow.RunTaskFinish(args[1:], stdout, stderr)
	case "rubber-duck-receipt":
		return workflow.RunRubberDuckReceipt(args[1:], stdout, stderr)
	case "pre-pr":
		return workflow.RunPrePR(args[1:], stdout, stderr)
	default:
		writef(stderr, "Unknown workflow subcommand: %s\n", sub)
		write(stderr, WorkflowUsage)
		return 2
	}
}
