package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
)

// OpUsage is the `gsd op` usage text.
const OpUsage = `gsd op — list and run registered agent-safe operations

Usage:
  gsd op list [--json]
  gsd op allowlist [--json]
  gsd op run <namespace> <operation> [--<param> <value> ...] [--json]
  gsd op <namespace> <operation> [--<param> <value> ...] [--json]
  gsd op help

Parameters may be written --<snake_case> or --<kebab-case>, as "--flag value"
or "--flag=value". Exit codes: 0 operation OK, 1 operation refused or failed,
2 usage, unknown operation, or parameter validation error.
`

type opParamJSON struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type opJSON struct {
	Namespace     string        `json:"namespace"`
	Name          string        `json:"name"`
	CanonicalName string        `json:"canonical_name"`
	Description   string        `json:"description"`
	Params        []opParamJSON `json:"params"`
	MCP           bool          `json:"mcp"`
}

func writeJSON(w io.Writer, v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return 1
	}
	writeln(w, string(b))
	return 0
}

func opUsageError(stderr io.Writer, format string, a ...any) int {
	writef(stderr, "gsd op: "+format+"\n", a...)
	write(stderr, OpUsage)
	return 2
}

func runOp(args []string, stdout, stderr io.Writer, reg *ops.Registry) int {
	if len(args) == 0 {
		return opUsageError(stderr, "missing subcommand or operation")
	}
	switch args[0] {
	case "help", "--help", "-h":
		write(stdout, OpUsage)
		return 0
	case "list":
		return opList(args[1:], stdout, stderr, reg)
	case "allowlist":
		return opAllowlist(args[1:], stdout, stderr, reg)
	case "run":
		return opRun(args[1:], stdout, stderr, reg)
	}
	return opRun(args, stdout, stderr, reg)
}

// jsonOnly parses the argument list of the read-only subcommands.
func jsonOnly(args []string, stderr io.Writer) (asJSON bool, rc int) {
	for _, a := range args {
		if a != "--json" || asJSON {
			return false, opUsageError(stderr, "unexpected argument %q", a)
		}
		asJSON = true
	}
	return asJSON, 0
}

func opList(args []string, stdout, stderr io.Writer, reg *ops.Registry) int {
	asJSON, rc := jsonOnly(args, stderr)
	if rc != 0 {
		return rc
	}
	specs := reg.List()
	if asJSON {
		out := make([]opJSON, 0, len(specs))
		for _, s := range specs {
			params := make([]opParamJSON, 0, len(s.Params))
			for _, p := range s.Params {
				params = append(params, opParamJSON{Name: p.Name, Type: string(p.Type), Required: p.Required, Description: p.Description})
			}
			out = append(out, opJSON{Namespace: s.Namespace, Name: s.Name, CanonicalName: s.CanonicalName(), Description: s.Description, Params: params, MCP: s.MCP})
		}
		return writeJSON(stdout, map[string]any{"operations": out})
	}
	for _, s := range specs {
		writef(stdout, "%s\tmcp=%t\t%s\n", s.CanonicalName(), s.MCP, s.Description)
	}
	return 0
}

func opAllowlist(args []string, stdout, stderr io.Writer, reg *ops.Registry) int {
	asJSON, rc := jsonOnly(args, stderr)
	if rc != 0 {
		return rc
	}
	allow := reg.ProjectionAllowlist()
	if asJSON {
		return writeJSON(stdout, map[string]any{"allowlist": allow})
	}
	for _, n := range allow {
		writeln(stdout, n)
	}
	return 0
}

func opRun(args []string, stdout, stderr io.Writer, reg *ops.Registry) int {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			write(stdout, OpUsage)
			return 0
		}
	}
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return opUsageError(stderr, "expected <namespace> <operation>")
	}
	ns, name := args[0], args[1]
	spec, ok := reg.Get(ns, name)
	if !ok {
		return opUsageError(stderr, "unknown operation %s/%s", ns, name)
	}
	params, asJSON, err := parseOpFlags(spec, args[2:])
	if err != nil {
		return opUsageError(stderr, "%v", err)
	}
	res, err := reg.Invoke(context.Background(), ns, name, params)
	if err != nil {
		var pe *ops.ParamError
		if errors.As(err, &pe) || errors.Is(err, ops.ErrUnknownOperation) {
			return opUsageError(stderr, "%v", err)
		}
		res = ops.OperationResult{Outcome: "ERROR", Code: "HANDLER_ERROR", Message: err.Error()}
		if asJSON {
			// Same typed failure result the MCP transport returns (parity).
			if rc := writeJSON(stdout, res); rc != 0 {
				return rc
			}
		}
		writef(stderr, "gsd op: %v\n", err)
		return 1
	}
	if asJSON {
		if rc := writeJSON(stdout, res); rc != 0 {
			return rc
		}
	} else {
		writef(stdout, "%s: %s\n", res.Outcome, res.Message)
	}
	if res.OK {
		return 0
	}
	return 1
}

// parseOpFlags maps --<snake>/--<kebab> flags onto the operation's declared
// parameters, converting each value to its declared Go type.
func parseOpFlags(spec ops.OperationSpec, args []string) (map[string]any, bool, error) {
	byName := make(map[string]ops.ParamSpec, len(spec.Params))
	for _, p := range spec.Params {
		byName[p.Name] = p
	}
	params := map[string]any{}
	asJSON := false
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if !strings.HasPrefix(tok, "--") || tok == "--" {
			return nil, false, fmt.Errorf("unexpected argument %q", tok)
		}
		flag, val, hasVal := strings.Cut(tok[2:], "=")
		if flag == "json" && !hasVal {
			if asJSON {
				return nil, false, errors.New("duplicate flag --json")
			}
			asJSON = true
			continue
		}
		pname := strings.ReplaceAll(flag, "-", "_")
		p, ok := byName[pname]
		if !ok {
			return nil, false, fmt.Errorf("unknown flag --%s", flag)
		}
		if _, dup := params[pname]; dup {
			return nil, false, fmt.Errorf("duplicate flag --%s", flag)
		}
		if !hasVal {
			if p.Type == ops.ParamBool && (i+1 >= len(args) || strings.HasPrefix(args[i+1], "--")) {
				val = "true"
			} else {
				// A "--x" token is never a space-separated value; use --flag=value for that.
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
					return nil, false, fmt.Errorf("flag --%s requires a value", flag)
				}
				i++
				val = args[i]
			}
		}
		switch p.Type {
		case ops.ParamInt:
			n, err := strconv.Atoi(val)
			if err != nil {
				return nil, false, fmt.Errorf("flag --%s: %q is not an integer", flag, val)
			}
			params[pname] = n
		case ops.ParamBool:
			b, err := strconv.ParseBool(val)
			if err != nil {
				return nil, false, fmt.Errorf("flag --%s: %q is not a boolean", flag, val)
			}
			params[pname] = b
		default:
			params[pname] = val
		}
	}
	return params, asJSON, nil
}
