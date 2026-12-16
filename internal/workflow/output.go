package workflow

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/toon"
)

func EmitValue(value any, format string, stdout, stderr io.Writer) int {
	var raw []byte
	var err error
	switch format {
	case "toon":
		raw, _, err = toon.EncodeAdaptive(value)
	case "json":
		raw, err = json.MarshalIndent(value, "", "  ")
	case "text":
		raw, err = json.Marshal(value)
	default:
		err = fmt.Errorf("unsupported format %q", format)
	}
	if err != nil {
		writef(stderr, "encode workflow output: %v\n", err)
		return 2
	}
	writeln(stdout, string(raw))
	return 0
}

func emitCloseBundleOutcome(format string, outcome shipmentclose.CascadeCloseOutcome, stdout, stderr io.Writer) int {
	payload := FormatCascadeCloseJSON("close-bundle", outcome)
	switch format {
	case "json":
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
		return outcome.ExitCode
	case "toon":
		raw, _, err := toon.EncodeAdaptive(payload)
		if err != nil {
			writeln(stderr, err.Error())
			return 2
		}
		writeln(stdout, string(raw))
		return outcome.ExitCode
	case "text":
		stream := stdout
		if outcome.ExitCode != 0 && outcome.ExitCode != 3 && outcome.ExitCode != 9 {
			stream = stderr
		}
		writef(stream, "close-bundle — exit %d: %s\n", outcome.ExitCode, outcome.Message)
		return outcome.ExitCode
	default:
		writef(stderr, "--format must be toon, json, or text (got %q)\n", format)
		return 2
	}
}

func SplitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
		if p != "" {
			out = append(out, p)
		}
	}
	return UniqueStrings(out)
}

func UniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}

func EqualStrings(a, b []string) bool {
	a = UniqueStrings(a)
	b = UniqueStrings(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func stringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

func minWorkflow(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func workflowFailure(stderr io.Writer, phase, message string) int {
	writef(stderr, "%s: %s\n", phase, shipmentclose.Redact(message))
	return 1
}
