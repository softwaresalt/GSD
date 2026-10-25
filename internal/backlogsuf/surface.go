// Package backlogsuf implements the P-012 backlog operation surface contract.
package backlogsuf

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// RequiredHookCLICommands maps hook operations to their required cli_command templates.
var RequiredHookCLICommands = map[string]string{
	"poll_hook_events": "backlogit hooks poll --consumer-id {{consumer_id}}",
	"ack_hook_events":  "backlogit hooks ack --consumer-id {{consumer_id}} --seq {{seq}}",
}

// MCPOnlyOperations lists operations that must not declare a cli_command.
var MCPOnlyOperations = []string{"log_telemetry"}

// UnregisteredOperations lists operations that must not be registered.
var UnregisteredOperations = []string{"dispose_shipment"}

// ToolUnavailableError indicates that no declared surface of an operation works.
type ToolUnavailableError struct {
	Operation string
}

func (e *ToolUnavailableError) Error() string {
	return fmt.Sprintf("TOOL_UNAVAILABLE: %s", e.Operation)
}

// CLICommandPath returns the command path (e.g., "hooks ack") of a cli_command template.
func CLICommandPath(cliCommand, binary string) string {
	if binary == "" {
		binary = "backlogit"
	}
	tokens := strings.Fields(cliCommand)
	if len(tokens) > 0 && tokens[0] == binary {
		tokens = tokens[1:]
	}
	var path []string
	for _, token := range tokens {
		if strings.HasPrefix(token, "-") || strings.HasPrefix(token, "{{") {
			break
		}
		path = append(path, token)
	}
	return strings.Join(path, " ")
}

// RegistryCLISurfaceErrors checks a parsed backlog-registry mapping for P-012 CLI surface compliance.
func RegistryCLISurfaceErrors(registry map[string]any, inventory []string) []string {
	operations, _ := registry["operations"].(map[string]any)
	var errs []string

	for _, name := range []string{"poll_hook_events", "ack_hook_events"} {
		expected := RequiredHookCLICommands[name]
		op, _ := operations[name].(map[string]any)
		declared, hasDeclared := op["cli_command"].(string)
		if !hasDeclared || declared != expected {
			if !hasDeclared || op["cli_command"] == nil {
				errs = append(errs, fmt.Sprintf("%s: cli_command must be `%s` (found None)", name, expected))
			} else {
				errs = append(errs, fmt.Sprintf("%s: cli_command must be `%s` (found '%s')", name, expected, declared))
			}
		}
	}

	for _, name := range MCPOnlyOperations {
		op, _ := operations[name].(map[string]any)
		if cmd, ok := op["cli_command"].(string); ok && cmd != "" {
			errs = append(errs, fmt.Sprintf("%s: is MCP-only and must not declare cli_command", name))
		}
	}

	for _, name := range UnregisteredOperations {
		if _, exists := operations[name]; exists {
			errs = append(errs, fmt.Sprintf("%s: must not be registered (not implemented in backlogit)", name))
		}
	}

	if inventory != nil {
		known := make(map[string]bool, len(inventory))
		for _, item := range inventory {
			known[item] = true
		}
		binary := "backlogit"
		if cliMap, ok := registry["cli"].(map[string]any); ok {
			if b, ok := cliMap["binary"].(string); ok && b != "" {
				binary = b
			}
		}
		for name, rawOp := range operations {
			op, _ := rawOp.(map[string]any)
			if cmd, ok := op["cli_command"].(string); ok && cmd != "" {
				if !known[CLICommandPath(cmd, binary)] {
					errs = append(errs, fmt.Sprintf("%s: cli_command `%s` is not in the pinned command inventory", name, cmd))
				}
			}
		}
	}

	return errs
}

// SelectSurface picks a working declared surface ("mcp" or "cli") and fails closed when none exists.
func SelectSurface(registry map[string]any, operation string, working []string) (string, error) {
	operations, _ := registry["operations"].(map[string]any)
	declared, _ := operations[operation].(map[string]any)
	available := make(map[string]bool, len(working))
	for _, w := range working {
		available[w] = true
	}
	for _, pair := range [][2]string{{"mcp", "mcp_tool"}, {"cli", "cli_command"}} {
		surface, key := pair[0], pair[1]
		if v, ok := declared[key].(string); ok && v != "" && available[surface] {
			return surface, nil
		}
	}
	return "", &ToolUnavailableError{Operation: operation}
}

// ParseHookPoll parses hook poll output into (events, derivedSignals), preserving both.
func ParseHookPoll(output string) ([]map[string]any, []any, error) {
	start := strings.IndexByte(output, '{')
	if start < 0 {
		return nil, nil, errors.New("hook poll output contains no JSON payload")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(output[start:])))
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil {
		return nil, nil, err
	}
	var events []map[string]any
	if rawEvents, ok := data["events"].([]any); ok {
		for _, item := range rawEvents {
			if m, ok := item.(map[string]any); ok {
				events = append(events, m)
			}
		}
	}
	var signals []any
	if rawSignals, ok := data["derived_signals"].([]any); ok {
		signals = rawSignals
	}
	return events, signals, nil
}

// AckSequence returns the highest concrete event sequence, or nil when there is nothing to acknowledge.
func AckSequence(events []map[string]any) *int64 {
	var maxSeq int64
	found := false
	for _, ev := range events {
		raw, exists := ev["seq"]
		if !exists || raw == nil {
			continue
		}
		var seq int64
		var ok bool
		switch v := raw.(type) {
		case int:
			seq, ok = int64(v), true
		case int64:
			seq, ok = v, true
		case json.Number:
			if i, err := v.Int64(); err == nil {
				seq, ok = i, true
			}
		case float64:
			if float64(int64(v)) == v {
				seq, ok = int64(v), true
			}
		}
		if ok {
			if !found || seq > maxSeq {
				maxSeq = seq
				found = true
			}
		}
	}
	if !found {
		return nil
	}
	return &maxSeq
}
