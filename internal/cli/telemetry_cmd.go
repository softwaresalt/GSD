package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/softwaresalt/GSD/internal/telemetry"
)

// TelemetryUsage is the `gsd telemetry` usage text.
const TelemetryUsage = `gsd telemetry — pre-execution context, epoch recording, and tool events

Usage:
  gsd telemetry begin --task-id <id> [--epoch-id <uuid>] [--workspace <path>] [--json]
  gsd telemetry record [--from-json <path>] [--workspace <path>] [--json] [--context-ref <ref>] [--compose-tool-events]
  gsd telemetry event --context-ref <ref> [--from-json <path>] [--workspace <path>] [--json]
`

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
