package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/workflow"
)

// ShipmentUsage is the `gsd shipment` usage text.
const ShipmentUsage = `gsd shipment — evidence-capturing shipment close (192-F)

Subcommands:
  cascade-close  Classify, and when selected run, a CASCADE close through backlogit,
                 capturing a durable evidence record at
                 docs/closure/evidence/{S}-{F}-close-evidence.json.
  close-bundle   Select and run an approval-gated SAFE_CLOSE or CASCADE bundle.
  bind-branch    Record a shipment's implementation branch in GSD-owned state
                 (.gsd/gates/shipment-branch/{S}.branch) when Backlogit cannot set
                 custom_fields.implementation_branch. Requires --shipment and --branch.
`

func runShipment(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, ShipmentUsage)
		return 0
	}
	switch args[0] {
	case "cascade-close":
		return runShipmentCascadeClose(args[1:], stdout, stderr)
	case "close-bundle":
		return workflow.RunCloseBundle(args[1:], stdout, stderr)
	case "bind-branch":
		return runShipmentBindBranch(args[1:], stdout, stderr)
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

func emitCascadeClose(mode string, outcome shipmentclose.CascadeCloseOutcome, emitJSON bool, stdout, stderr io.Writer) int {
	payload := workflow.FormatCascadeCloseJSON(mode, outcome)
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
			b, _ := json.MarshalIndent(workflow.FormatCascadeCloseJSON(mode, out), "", "  ")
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
