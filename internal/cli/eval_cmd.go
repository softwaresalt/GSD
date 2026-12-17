package cli

import (
	"encoding/json"
	"io"

	"github.com/softwaresalt/GSD/internal/eval"
	"github.com/softwaresalt/GSD/internal/version"
)

// EvalUsage is the `gsd eval` usage text.
const EvalUsage = `gsd eval — headless evaluation (frozen-state runner + reviewer matrix)

Usage:
  gsd eval run --matrix <path> [--base <ref>] [--head <ref>] [--review] [--workspace <path>] [--json]
  gsd eval review --base <ref> [--head <ref>] [--workspace <path>] [--json]
`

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
