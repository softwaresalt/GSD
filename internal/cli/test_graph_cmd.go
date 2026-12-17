package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

// TestGraphUsage is the `gsd test-graph` usage text.
const TestGraphUsage = `gsd test-graph — shipment-scoped dependency graph and selective regression runner

Usage:
  gsd test-graph build [--shipment <id>] [--workspace <path>] [--base <ref>] [--json] [--format toon|json]
  gsd test-graph select [--shipment <id>] [--workspace <path>] [--base <ref>] [--since <ref>] [--files <f1,f2>] [--runner <cmd>] [--no-cumulative] [--json] [--format toon|json]
  gsd test-graph run [--shipment <id>] [--workspace <path>] [--base <ref>] [--since <ref>] [--files <f1,f2>] [--runner <cmd>] [--no-cumulative] [--json] [--format toon|json]
`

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
