package cli

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/softwaresalt/GSD/internal/checkpoint"
)

// CheckpointUsage is the `gsd checkpoint` usage text. Origin is deliberately not
// an option of either subcommand.
const CheckpointUsage = `gsd checkpoint — guarded checkpoint operations

Usage:
  gsd checkpoint create (--state-dump-file <path> | --state-dump-json <json>)
  gsd checkpoint scan [--json]
  gsd checkpoint help

create validates the payload (including a specific resume_hint) strictly
pre-write and then performs the official backlogit create call. Exactly one of
--state-dump-file (a workspace-contained regular file) and --state-dump-json must
be supplied. On any validation failure it exits non-zero, writes nothing and
never reaches the delegated call.

scan classifies every record under the checkpoint store (VALID,
LEGACY_NO_SCHEMA_VERSION, QUARANTINED), never rewrites a record, and exits 3 when
the blocking set is non-empty.
`

func runCheckpoint(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, CheckpointUsage)
		return 0
	}
	switch args[0] {
	case "create":
		return runCheckpointCreate(args[1:], stdout, stderr)
	case "scan":
		return runCheckpointScan(args[1:], stdout, stderr)
	}
	writef(stderr, "gsd checkpoint: unknown subcommand %q\n", args[0])
	write(stderr, CheckpointUsage)
	return 2
}

func checkpointUsageError(stderr io.Writer, format string, a ...any) int {
	writef(stderr, "gsd checkpoint: "+format+"\n", a...)
	write(stderr, CheckpointUsage)
	return 2
}

func runCheckpointCreate(args []string, stdout, stderr io.Writer) int {
	var req checkpoint.CreateRequest
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return checkpointUsageError(stderr, "create takes no positional arguments after --")
			}
			break
		}
		name, val, hasEq := strings.Cut(a, "=")
		switch {
		case a == "-h" || a == "--help":
			write(stdout, CheckpointUsage)
			return 0
		case name == "--state-dump-file" || name == "--state-dump-json":
			if !hasEq {
				// The next element is ALWAYS the value, even when it begins with "-".
				if i+1 >= len(args) {
					return checkpointUsageError(stderr, "%s requires a value", name)
				}
				i++
				val = args[i]
			}
			if name == "--state-dump-file" {
				if req.HaveFile {
					return checkpointUsageError(stderr, "duplicate --state-dump-file")
				}
				req.StateDumpFile, req.HaveFile = val, true
			} else {
				if req.HaveJSON {
					return checkpointUsageError(stderr, "duplicate --state-dump-json")
				}
				req.StateDumpJSON, req.HaveJSON = val, true
			}
		case strings.HasPrefix(a, "-"):
			return checkpointUsageError(stderr, "unknown option %q", name)
		default:
			return checkpointUsageError(stderr, "create takes no positional arguments (got %q)", a)
		}
	}
	ws, err := os.Getwd()
	if err != nil {
		writeln(stderr, "gsd checkpoint: working directory could not be determined")
		return 1
	}
	res := checkpoint.Create(context.Background(), ws, req)
	if !res.OK {
		writef(stderr, "%s %s: %s\n", res.Outcome, res.Code, res.Message)
		if res.Code == checkpoint.CodeInputAmbiguous || res.Code == checkpoint.CodeInputMissing {
			return 2
		}
		return 1
	}
	writeln(stdout, res.Outcome)
	if out, _ := res.Data["delegate_output"].(string); out != "" {
		writeln(stdout, out)
	}
	return 0
}

// runCheckpointScan is a RED-phase structural stub (172.012-T); implemented by 172.013-T.
func runCheckpointScan(args []string, stdout, stderr io.Writer) int {
	panic("not implemented:runCheckpointScan")
}
