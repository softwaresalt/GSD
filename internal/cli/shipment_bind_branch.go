package cli

import (
	"encoding/json"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
)

// runShipmentBindBranch records a shipment's implementation branch in GSD-owned state.
// Exit codes: 0 bound, 1 refused (see token), 2 usage error.
func runShipmentBindBranch(args []string, stdout, stderr io.Writer) int {
	values := map[string]string{}
	emitJSON := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "help", "--help", "-h":
			write(stdout, ShipmentUsage)
			return 0
		case "--json":
			emitJSON = true
		case "--shipment", "--branch", "--workspace", "-w":
			key := arg
			if arg == "-w" {
				key = "--workspace"
			}
			if _, dup := values[key]; dup {
				return bindBranchUsage(stderr, "duplicate bind-branch argument: "+arg)
			}
			i++
			if i >= len(args) || isBindBranchFlag(args[i]) {
				return bindBranchUsage(stderr, "Missing value for "+arg)
			}
			values[key] = args[i]
		default:
			return bindBranchUsage(stderr, "Unknown shipment bind-branch argument: "+arg)
		}
	}
	for _, required := range []string{"--shipment", "--branch"} {
		if values[required] == "" {
			return bindBranchUsage(stderr, "shipment bind-branch requires "+required)
		}
	}
	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}

	outcome, err := gates.BindShipmentBranch(workspace, values["--shipment"], values["--branch"])
	payload := map[string]any{"shipment": values["--shipment"], "branch": values["--branch"]}
	exit := 0
	if err != nil {
		exit = 1
		payload["status"] = "block"
		payload["token"] = bindBranchToken(err)
		payload["message"] = err.Error()
	} else {
		payload["status"] = "pass"
		payload["outcome"] = string(outcome)
		if outcome != gates.BindBacklogitContract {
			rel, relErr := filepath.Rel(workspace, gates.ShipmentBranchBindingPath(workspace, values["--shipment"]))
			if relErr != nil {
				rel = gates.ShipmentBranchBindingPath(workspace, values["--shipment"])
			}
			payload["record"] = filepath.ToSlash(rel)
		}
	}
	if emitJSON {
		b, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(b))
		return exit
	}
	if err != nil {
		writef(stderr, "shipment bind-branch refused (%v): %s\n", payload["token"], err.Error())
		return exit
	}
	writef(stdout, "shipment bind-branch: %s %s -> %s\n", payload["outcome"], values["--shipment"], values["--branch"])
	return exit
}

// isBindBranchFlag reports whether arg is a bind-branch flag. Other dash-prefixed values are passed
// through so the gate, not the parser, refuses option-like branch names.
func isBindBranchFlag(arg string) bool {
	switch arg {
	case "--json", "--shipment", "--branch", "--workspace", "-w", "--help", "-h":
		return true
	}
	return false
}

func bindBranchUsage(stderr io.Writer, msg string) int {
	writeln(stderr, msg)
	write(stderr, ShipmentUsage)
	return 2
}

// bindBranchToken extracts the leading gate token from a BindShipmentBranch error.
func bindBranchToken(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, ":"); i > 0 && gateTokenRe.MatchString(msg[:i]) {
		return msg[:i]
	}
	return "SHIPMENT_BRANCH_BIND_FAILED"
}

var gateTokenRe = regexp.MustCompile(`^[A-Z][A-Z_]+$`)
