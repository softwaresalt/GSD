package cli

import (
	"encoding/json"
	"io"

	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
)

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

	result, err := verifyworkspace.VerifyWorkspace(workspacePath, gsdHome, stagingDir)
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	report := result.Raw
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
		writef(stdout, "Status: %s\nFailed checks: %d\n", result.Status, result.Summary.Failed)
		writef(stdout, "Strict schema blockers: %d\n", len(ssb))
		writef(stdout, "Blockers: %d\n", len(blk))
		writef(stdout, "Warnings: %d\n", len(warns))
		writef(stdout, "Migration proposals: %d\n", len(mp))
		writef(stdout, "New artifacts (uninstalled templates): %d\n", len(na))
		writef(stdout, "Unresolved placeholders: %d\n", len(unres))
		writef(stdout, "Rendered artifacts: %d\n", len(rend))
		writef(stdout, "Skipped artifacts: %d\n", len(skip))
	}
	if result.Status != "PASS" {
		return 1
	}
	return 0
}
