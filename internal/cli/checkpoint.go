package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/checkpoint"
)

// CheckpointUsage is the `gsd checkpoint` usage text. Origin is deliberately not
// an option of either subcommand.
const CheckpointUsage = `gsd checkpoint — guarded checkpoint operations

Usage:
  gsd checkpoint create (--state-dump-file <path> | --state-dump-json <json>)
  gsd checkpoint scan [--strict-archive] [--json]
  gsd checkpoint amend (--preview | --apply) --target <archive/checkpoints/path> --status <shipped|abandoned|resolved>
    --actor <id> --reason <text> --assumption <text> [--assumption <text> ...] [--note <text>] [--supersede] [--json]
  gsd checkpoint finalize-merged --role <stage|ship> [--checkpoint <filename> --confirm] [--pr <n>] [--shipment <id>] [--json]
  gsd checkpoint help

create validates the payload (including a specific resume_hint) strictly
pre-write and then performs the official backlogit create call. Exactly one of
--state-dump-file (a workspace-contained regular file) and --state-dump-json must
be supplied. On any validation failure it exits non-zero, writes nothing and
never reaches the delegated call.

scan classifies every record under the checkpoint store (VALID,
LEGACY_NO_SCHEMA_VERSION, QUARANTINED), never rewrites a record, and exits 3 when
the blocking set is non-empty. --strict-archive promotes archived unresolved
records to blocking; configured strictness cannot be downgraded.

amend previews or applies a terminal overlay for an archived checkpoint in the
workspace-owned store. It never rewrites the target or historical amendments.
--apply writes the amendment; --supersede is required to replace a different existing amendment.

finalize-merged inspects active checkpoints for the calling role against terminal
PR merge or shipment closure proof (read-only when --checkpoint is omitted), or
resolves a single explicitly named checkpoint when both --checkpoint <filename>
and --confirm are passed.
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
	case "amend":
		return runCheckpointAmend(args[1:], stdout, stderr)
	case "finalize-merged":
		return runCheckpointFinalizeMerged(args[1:], stdout, stderr)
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

// runCheckpointScan classifies the whole store. --json emits the Report JSON
// (identical to the MCP operation's data); a non-empty blocking set exits 3.
func runCheckpointScan(args []string, stdout, stderr io.Writer) int {
	asJSON, strictArchive := false, false
	for _, a := range args {
		switch a {
		case "--json":
			asJSON = true
		case "--strict-archive":
			strictArchive = true
		case "-h", "--help":
			write(stdout, CheckpointUsage)
			return 0
		default:
			return checkpointUsageError(stderr, "scan: unknown argument %q", a)
		}
	}
	ws, err := os.Getwd()
	if err != nil {
		writeln(stderr, "gsd checkpoint: working directory could not be determined")
		return 1
	}
	rep, err := checkpoint.ScanWithOptions(ws, checkpoint.ScanOptions{StrictArchive: strictArchive})
	if err != nil {
		writef(stderr, "%s: %v\n", checkpoint.OutcomeScanError, err)
		return 1
	}
	if asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "records: %d  valid: %d  legacy (reported, non-blocking): %d  archived_unresolved: %d  blocking: %d  sidecars: %d  amendments: %d  repairs: %d\n",
			rep.Total, rep.Valid.Count, rep.Legacy.Count, rep.ArchivedUnresolved.Count, rep.Blocking.Count,
			len(rep.Sidecars), len(rep.Amendments), len(rep.Repairs))
		for _, f := range rep.Legacy.Files {
			writef(stdout, "  legacy   %s\n", f)
		}
		for _, r := range rep.Records {
			if r.Blocking {
				writef(stdout, "  BLOCKING %s %s: %s\n", r.File, r.Token, r.Reason)
			}
		}
	}
	return rep.ExitCode()
}

func runCheckpointAmend(args []string, stdout, stderr io.Writer) int {
	var (
		req    checkpoint.AmendRequest
		asJSON bool
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasEq := strings.Cut(a, "=")
		switch name {
		case "-h", "--help":
			write(stdout, CheckpointUsage)
			return 0
		case "--preview", "--apply", "--supersede", "--json":
			if hasEq {
				return checkpointUsageError(stderr, "amend: %s takes no value", name)
			}
			switch name {
			case "--preview":
				req.Preview = true
			case "--apply":
				req.Apply = true
			case "--supersede":
				req.Supersede = true
			case "--json":
				asJSON = true
			}
		case "--target", "--status", "--actor", "--reason", "--assumption", "--note":
			if !hasEq {
				if i+1 >= len(args) {
					return checkpointUsageError(stderr, "amend: %s requires a value", name)
				}
				i++
				val = args[i]
			}
			switch name {
			case "--target":
				req.TargetPath = val
			case "--status":
				req.Overlay.Status = val
			case "--actor":
				req.Actor = val
			case "--reason":
				req.Reason = val
			case "--assumption":
				req.Assumptions = append(req.Assumptions, val)
			case "--note":
				req.Note = val
			}
		default:
			return checkpointUsageError(stderr, "amend: unknown argument %q", a)
		}
	}

	ws, err := os.Getwd()
	if err != nil {
		writeln(stderr, "gsd checkpoint: working directory could not be determined")
		return 1
	}
	res := checkpoint.Amend(context.Background(), ws, req)
	if asJSON {
		b, _ := json.MarshalIndent(res, "", "  ")
		writeln(stdout, string(b))
	} else if res.OK {
		writeln(stdout, res.Outcome)
		if path, _ := res.Data["amendment_path"].(string); path != "" {
			writeln(stdout, path)
		}
	}
	if !res.OK {
		writef(stderr, "%s %s: %s\n", res.Outcome, res.Code, res.Message)
		if res.Code == checkpoint.CodeInputAmbiguous || res.Code == checkpoint.CodeInputMissing {
			return 2
		}
		return 1
	}
	return 0
}

func runCheckpointFinalizeMerged(args []string, stdout, stderr io.Writer) int {
	var (
		role           string
		checkpointName string
		confirmed      bool
		prNumber       int
		shipmentID     string
		asJSON         bool
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasEq := strings.Cut(a, "=")
		switch name {
		case "-h", "--help":
			write(stdout, CheckpointUsage)
			return 0
		case "--json":
			if hasEq {
				return checkpointUsageError(stderr, "finalize-merged: --json takes no value")
			}
			asJSON = true
		case "--confirm":
			if hasEq {
				return checkpointUsageError(stderr, "finalize-merged: --confirm takes no value")
			}
			confirmed = true
		case "--role", "--checkpoint", "--pr", "--shipment":
			if !hasEq {
				if i+1 >= len(args) {
					return checkpointUsageError(stderr, "finalize-merged: %s requires a value", name)
				}
				i++
				val = args[i]
			}
			switch name {
			case "--role":
				role = strings.TrimSpace(val)
			case "--checkpoint":
				checkpointName = strings.TrimSpace(val)
			case "--pr":
				n, err := strconv.Atoi(strings.TrimSpace(val))
				if err != nil || n <= 0 {
					return checkpointUsageError(stderr, "finalize-merged: invalid --pr value %q", val)
				}
				prNumber = n
			case "--shipment":
				shipmentID = strings.TrimSpace(val)
			}
		default:
			return checkpointUsageError(stderr, "finalize-merged: unknown argument %q", a)
		}
	}
	if role != "stage" && role != "ship" {
		return checkpointUsageError(stderr, "finalize-merged: --role <stage|ship> is required")
	}
	if confirmed && checkpointName == "" {
		return checkpointUsageError(stderr, "finalize-merged: --confirm requires an explicit --checkpoint <filename>")
	}
	if checkpointName != "" && !confirmed {
		return checkpointUsageError(stderr, "finalize-merged: --checkpoint <filename> requires explicit --confirm")
	}

	ws, err := os.Getwd()
	if err != nil {
		writeln(stderr, "gsd checkpoint: working directory could not be determined")
		return 1
	}

	ctx := context.Background()
	candidates, err := checkpoint.AutoFinalizeEligibleCheckpoints(ctx, ws, role)
	if err != nil {
		writef(stderr, "CHECKPOINT_FINALIZE_ERROR: %v\n", err)
		return 1
	}
	var filtered []checkpoint.TerminalProof
	for _, c := range candidates {
		if prNumber > 0 && c.PRNumber != prNumber {
			continue
		}
		if shipmentID != "" && c.ShipmentID != shipmentID {
			continue
		}
		filtered = append(filtered, c)
	}
	if filtered == nil {
		filtered = []checkpoint.TerminalProof{}
	}

	if checkpointName == "" {
		if asJSON {
			b, _ := json.MarshalIndent(map[string]any{
				"mode":       "inspect",
				"role":       role,
				"candidates": filtered,
			}, "", "  ")
			writeln(stdout, string(b))
		} else {
			writef(stdout, "finalize-merged inspect (role=%s): %d eligible candidate(s)\n", role, len(filtered))
			for _, c := range filtered {
				writef(stdout, "  %s  kind=%s  phase=%s  sha256=%s\n", c.Filename, c.Kind, c.Phase, c.ExpectedSHA256)
			}
		}
		return 0
	}

	var matched *checkpoint.TerminalProof
	for i := range filtered {
		if filtered[i].Filename == checkpointName {
			matched = &filtered[i]
			break
		}
	}
	if matched == nil {
		writef(stderr, "CHECKPOINT_FINALIZE_REFUSED: checkpoint %q is not an eligible terminal checkpoint for role %s\n", checkpointName, role)
		return 1
	}

	res, err := checkpoint.AutoFinalizeCheckpointWithCAS(ctx, ws, role, checkpointName, true, *matched)
	if err != nil {
		writef(stderr, "CHECKPOINT_FINALIZE_REFUSED: %v\n", err)
		return 1
	}
	if asJSON {
		b, _ := json.MarshalIndent(map[string]any{
			"mode":   "resolve",
			"role":   role,
			"result": res,
			"proof":  matched,
		}, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "CHECKPOINT_FINALIZED %s (role=%s, kind=%s)\n", res.Filename, role, matched.Kind)
	}
	return 0
}
