package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/toon"
	"gopkg.in/yaml.v3"
)

// OutputFormat selects the structured projection used by a read surface.
type OutputFormat uint8

const (
	// FormatUnset leaves the existing command output path unchanged.
	FormatUnset OutputFormat = iota
	// FormatJSON selects the command's existing JSON output.
	FormatJSON
	// FormatTOON adaptively projects JSON output as TOON.
	FormatTOON
	// FormatText selects human-readable text output.
	FormatText
	// FormatTable selects tabular human-readable output.
	FormatTable
	// FormatRaw leaves output unprojected.
	FormatRaw
)

// MaxFormatInputBytes bounds each gsd format toon input document.
const MaxFormatInputBytes = 16 << 20

// FormatUsage is the gsd format usage text.
const FormatUsage = `gsd format — structured JSON/JSONL output adapter

Usage:
  gsd format toon [--workspace <path> | -w <path>] [--input <path> | <path>]
  gsd format shape [--workspace <path> | -w <path>] [--input <path> | <path>]
  gsd format help

Reads one JSON document or a JSONL stream from stdin (or "-" when supplied as
the input path), or from a workspace-contained regular file, and emits adaptive
TOON/JSON on stdout.
`

func containsFormatFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--format" || strings.HasPrefix(arg, "--format=") {
			return true
		}
	}
	return false
}

func parseOutputFormat(args []string) (OutputFormat, []string, error) {
	format := FormatUnset
	seenFormat := false
	seenJSON := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--format":
			if seenFormat {
				return FormatUnset, nil, fmt.Errorf("duplicate --format")
			}
			seenFormat = true
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return FormatUnset, nil, fmt.Errorf("--format requires a value")
			}
			i++
			parsed, err := parseOutputFormatValue(args[i])
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		case strings.HasPrefix(arg, "--format="):
			if seenFormat {
				return FormatUnset, nil, fmt.Errorf("duplicate --format")
			}
			seenFormat = true
			parsed, err := parseOutputFormatValue(strings.TrimPrefix(arg, "--format="))
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		default:
			rest = append(rest, arg)
			seenJSON = seenJSON || arg == "--json"
		}
	}
	if format == FormatTOON && seenJSON {
		return FormatUnset, nil, fmt.Errorf("--json conflicts with --format toon")
	}
	return format, rest, nil
}

func parseOutputFormatValue(raw string) (OutputFormat, error) {
	switch raw {
	case "json":
		return FormatJSON, nil
	case "toon":
		return FormatTOON, nil
	default:
		return FormatUnset, fmt.Errorf("unsupported --format value %q (want toon or json)", raw)
	}
}

func parseExtendedOutputFormat(args []string) (OutputFormat, []string, error) {
	format := FormatUnset
	seenFormat := false
	seenJSON := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--format":
			if seenFormat {
				return FormatUnset, nil, fmt.Errorf("duplicate --format")
			}
			seenFormat = true
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return FormatUnset, nil, fmt.Errorf("--format requires a value")
			}
			i++
			parsed, err := parseExtendedOutputFormatValue(args[i])
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		case strings.HasPrefix(arg, "--format="):
			if seenFormat {
				return FormatUnset, nil, fmt.Errorf("duplicate --format")
			}
			seenFormat = true
			parsed, err := parseExtendedOutputFormatValue(strings.TrimPrefix(arg, "--format="))
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		default:
			seenJSON = seenJSON || arg == "--json"
			rest = append(rest, arg)
		}
	}
	if seenJSON && (format == FormatTOON || format == FormatText || format == FormatTable || format == FormatRaw) {
		return FormatUnset, nil, fmt.Errorf("--json conflicts with --format %s", outputFormatName(format))
	}
	return format, rest, nil
}

func parseExtendedOutputFormatValue(raw string) (OutputFormat, error) {
	switch raw {
	case "toon":
		return FormatTOON, nil
	case "json":
		return FormatJSON, nil
	case "text":
		return FormatText, nil
	case "table":
		return FormatTable, nil
	case "raw":
		return FormatRaw, nil
	default:
		return FormatUnset, fmt.Errorf("unsupported --format value %q (want toon, json, text, table, or raw)", raw)
	}
}

func outputFormatName(format OutputFormat) string {
	switch format {
	case FormatTOON:
		return "toon"
	case FormatJSON:
		return "json"
	case FormatText:
		return "text"
	case FormatTable:
		return "table"
	case FormatRaw:
		return "raw"
	default:
		return ""
	}
}

func resolvePreferredStructuredFormat(workspace string, requested OutputFormat, args []string, structuredDefault bool) (OutputFormat, error) {
	if requested != FormatUnset {
		return requested, nil
	}
	for _, arg := range args {
		if arg == "--json" {
			return FormatJSON, nil
		}
	}
	if !structuredDefault {
		return FormatRaw, nil
	}
	root, err := validateFormatWorkspaceRoot(workspace)
	if err != nil {
		return FormatUnset, err
	}
	configPath := filepath.Join(root, ".gsd", "config.yaml")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return FormatJSON, nil
		}
		return FormatUnset, fmt.Errorf("read workflow output format: %w", err)
	}
	var config struct {
		Workflow struct {
			OutputFormatLLM string `yaml:"output_format_llm"`
		} `yaml:"workflow"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return FormatUnset, fmt.Errorf("parse workflow output format: %w", err)
	}
	if config.Workflow.OutputFormatLLM == "toon" {
		return FormatTOON, nil
	}
	return FormatJSON, nil
}

func hasOutputHelpFlag(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}

type formattedRunner func(args []string, stdout, stderr io.Writer) int

func runWithOutputFormat(_ string, args []string, stdout, stderr io.Writer, run formattedRunner) int {
	format, rest, err := parseOutputFormat(args)
	if err != nil {
		writef(stderr, "gsd: %v\n", err)
		return 2
	}
	if format == FormatUnset {
		return run(rest, stdout, stderr)
	}

	haveJSON := false
	for _, arg := range rest {
		if arg == "--json" {
			haveJSON = true
			break
		}
	}
	forward := rest
	if !haveJSON && !hasOutputHelpFlag(rest) {
		forward = append(append([]string(nil), rest...), "--json")
	}
	if format == FormatJSON {
		return run(forward, stdout, stderr)
	}

	var captured bytes.Buffer
	rc := run(forward, &captured, stderr)
	raw := captured.Bytes()
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
		_, _ = stdout.Write(raw)
		return rc
	}
	projected, _, err := toon.EncodeJSONBytesAdaptive(trimmed)
	if err != nil {
		writef(stderr, "gsd: could not project JSON output as TOON: %v\n", err)
		if _, writeErr := stdout.Write(raw); writeErr != nil {
			return 1
		}
		return rc
	}
	projected = append(projected, '\n')
	if _, err := stdout.Write(projected); err != nil {
		return 1
	}
	return rc
}

func runGateWithFormat(args []string, stdout, stderr io.Writer) int {
	return runGateWithFormatInput(args, os.Stdin, stdout, stderr)
}

func runGateWithFormatInput(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return runGate(args, stdout, stderr)
	}
	switch args[0] {
	case "file-budgets":
		return runGateFileBudgets(args[1:], stdin, stdout, stderr)
	case "dag-readiness", "pipeline-topology", "pre-review":
		return runWithOutputFormat("", args[1:], stdout, stderr, func(rest []string, out, errOut io.Writer) int {
			return runGate(append([]string{args[0]}, rest...), out, errOut)
		})
	case "closure-evidence":
		return runClosureEvidenceWithFormat(args[1:], stdout, stderr)
	default:
		return runGate(args, stdout, stderr)
	}
}

func runClosureEvidenceWithFormat(args []string, stdout, stderr io.Writer) int {
	format, rest, err := parseExtendedOutputFormat(args)
	if err != nil {
		writef(stderr, "gsd: %v\n", err)
		return 2
	}
	if format == FormatUnset || format == FormatText || format == FormatTable || format == FormatRaw {
		return runGate(append([]string{"closure-evidence"}, rest...), stdout, stderr)
	}
	forward := append(append([]string(nil), rest...), "--json")
	if format == FormatJSON {
		return runGate(append([]string{"closure-evidence"}, forward...), stdout, stderr)
	}
	var captured bytes.Buffer
	rc := runGate(append([]string{"closure-evidence"}, forward...), &captured, stderr)
	trimmed := bytes.TrimSpace(captured.Bytes())
	projected, _, err := toon.EncodeJSONBytesAdaptive(trimmed)
	if err != nil {
		_, _ = stdout.Write(captured.Bytes())
		return rc
	}
	projected = append(projected, '\n')
	if _, err := stdout.Write(projected); err != nil {
		return 1
	}
	return rc
}

func runTestGraphWithFormat(args []string, stdout, stderr io.Writer) int {
	return runWithOutputFormat("", args, stdout, stderr, runTestGraph)
}

func runHarnessWithFormat(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "resolve" {
		return runHarness(args, stdout, stderr)
	}
	return runWithOutputFormat("", args, stdout, stderr, runHarness)
}

func runRoutingWithFormat(args []string, stdout, stderr io.Writer) int {
	return runWithOutputFormat("", args, stdout, stderr, runRouting)
}

func runCheckpointWithFormat(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "scan" {
		return runCheckpoint(args, stdout, stderr)
	}
	return runWithOutputFormat("", args[1:], stdout, stderr, func(rest []string, out, errOut io.Writer) int {
		return runCheckpoint(append([]string{"scan"}, rest...), out, errOut)
	})
}

func specHasParam(spec ops.OperationSpec, name string) bool {
	for _, param := range spec.Params {
		if param.Name == name {
			return true
		}
	}
	return false
}

func opFormatTarget(args []string, reg *ops.Registry) bool {
	if len(args) == 0 || !containsFormatFlag(args) {
		return false
	}
	switch args[0] {
	case "list", "allowlist":
		return true
	case "run":
		args = args[1:]
	}
	if len(args) < 2 {
		return false
	}
	spec, ok := reg.Get(args[0], args[1])
	return ok && !specHasParam(spec, "format")
}

func runOpWithFormat(args []string, stdout, stderr io.Writer, reg *ops.Registry) int {
	if !opFormatTarget(args, reg) {
		return runOp(args, stdout, stderr, reg)
	}
	return runWithOutputFormat("", args, stdout, stderr, func(rest []string, out, errOut io.Writer) int {
		return runOp(rest, out, errOut, reg)
	})
}

func parseMCPDefaultFormat(args []string) (OutputFormat, []string, error) {
	format := FormatJSON
	rest := make([]string, 0, len(args))
	haveExplicit := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--allow" || arg == "--idle-timeout":
			rest = append(rest, arg)
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
		case arg == "--default-format":
			if haveExplicit {
				return FormatUnset, nil, fmt.Errorf("duplicate --default-format")
			}
			haveExplicit = true
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return FormatUnset, nil, fmt.Errorf("--default-format requires a value")
			}
			i++
			parsed, err := parseOutputFormatValue(args[i])
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		case strings.HasPrefix(arg, "--default-format="):
			if haveExplicit {
				return FormatUnset, nil, fmt.Errorf("duplicate --default-format")
			}
			haveExplicit = true
			parsed, err := parseOutputFormatValue(strings.TrimPrefix(arg, "--default-format="))
			if err != nil {
				return FormatUnset, nil, err
			}
			format = parsed
		default:
			rest = append(rest, arg)
		}
	}
	if !haveExplicit {
		raw := strings.TrimSpace(os.Getenv("GSD_MCP_DEFAULT_FORMAT"))
		if raw != "" {
			parsed, err := parseOutputFormatValue(raw)
			if err != nil {
				return FormatUnset, nil, fmt.Errorf("invalid GSD_MCP_DEFAULT_FORMAT: %w", err)
			}
			format = parsed
		}
	}
	return format, rest, nil
}

type mcpTOONTextWriter struct {
	io.Writer
	marker string
}

func (w *mcpTOONTextWriter) Write(p []byte) (int, error) {
	projected, ok := projectMCPTOONFrame(p)
	if !ok {
		projected = p
	}
	n := 0
	for n < len(projected) {
		written, err := w.Writer.Write(projected[n:])
		n += written
		if err != nil {
			return 0, err
		}
		if written == 0 {
			return 0, io.ErrShortWrite
		}
	}
	return len(p), nil
}

func (w *mcpTOONTextWriter) Close() error {
	if closer, ok := w.Writer.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func projectMCPTOONFrame(p []byte) ([]byte, bool) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(p, &envelope); err != nil {
		return nil, false
	}
	if errRaw, ok := envelope["error"]; ok && string(bytes.TrimSpace(errRaw)) != "null" {
		return nil, false
	}
	resultRaw, ok := envelope["result"]
	if !ok {
		return nil, false
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(resultRaw, &result); err != nil {
		return nil, false
	}
	structured, ok := result["structuredContent"]
	if !ok || string(bytes.TrimSpace(structured)) == "null" {
		return nil, false
	}
	contentRaw, ok := result["content"]
	if !ok {
		return nil, false
	}
	var content []map[string]json.RawMessage
	if err := json.Unmarshal(contentRaw, &content); err != nil || len(content) == 0 {
		return nil, false
	}
	textRaw, ok := content[0]["text"]
	if !ok {
		return nil, false
	}
	var text string
	if err := json.Unmarshal(textRaw, &text); err != nil {
		return nil, false
	}
	projected, _, err := toon.EncodeJSONBytesAdaptive([]byte(text))
	if err != nil {
		return nil, false
	}
	projectedText, err := json.Marshal(string(projected))
	if err != nil {
		return nil, false
	}
	content[0]["text"] = projectedText
	updatedContent, err := json.Marshal(content)
	if err != nil {
		return nil, false
	}
	result["content"] = updatedContent
	updatedResult, err := json.Marshal(result)
	if err != nil {
		return nil, false
	}
	envelope["result"] = updatedResult
	updated, err := json.Marshal(envelope)
	if err != nil {
		return nil, false
	}
	if len(p) > 0 && p[len(p)-1] == '\n' {
		updated = append(updated, '\n')
	}
	return updated, true
}

func wrapMCPOutput(stdout io.Writer, format OutputFormat) io.Writer {
	if format == FormatTOON {
		return &mcpTOONTextWriter{Writer: stdout}
	}
	return stdout
}

func runFormat(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runFormatWithMarker("", args, stdin, stdout, stderr)
}

func runFormatWithMarker(_ string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		write(stderr, FormatUsage)
		return 2
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		write(stdout, FormatUsage)
		return 0
	}
	if args[0] == "shape" {
		return runShape(args[1:], stdin, stdout, stderr)
	}
	if args[0] != "toon" {
		writef(stderr, "gsd format: unknown format %q\n", args[0])
		write(stderr, FormatUsage)
		return 2
	}

	workspace := "."
	inputPath := ""
	haveWorkspace := false
	haveInput := false
	positionalInput := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			write(stdout, FormatUsage)
			return 0
		case arg == "--workspace" || arg == "-w" ||
			strings.HasPrefix(arg, "--workspace=") || strings.HasPrefix(arg, "-w="):
			if haveWorkspace {
				writef(stderr, "gsd format: duplicate --workspace\n")
				write(stderr, FormatUsage)
				return 2
			}
			haveWorkspace = true
			value, err := formatFlagValue(args, &i, arg, "--workspace", "-w")
			if err != nil {
				writef(stderr, "gsd format: %v\n", err)
				write(stderr, FormatUsage)
				return 2
			}
			workspace = value
		case arg == "--input" || strings.HasPrefix(arg, "--input="):
			if haveInput || positionalInput {
				writef(stderr, "gsd format: duplicate --input\n")
				write(stderr, FormatUsage)
				return 2
			}
			haveInput = true
			value, err := formatFlagValue(args, &i, arg, "--input")
			if err != nil {
				writef(stderr, "gsd format: %v\n", err)
				write(stderr, FormatUsage)
				return 2
			}
			inputPath = value
		case strings.HasPrefix(arg, "-") && arg != "-":
			writef(stderr, "gsd format: unknown option %q\n", arg)
			write(stderr, FormatUsage)
			return 2
		default:
			if positionalInput || haveInput {
				writef(stderr, "gsd format: multiple input paths are not allowed\n")
				write(stderr, FormatUsage)
				return 2
			}
			positionalInput = true
			inputPath = arg
		}
	}

	workspaceRoot, err := validateFormatWorkspaceRoot(workspace)
	if err != nil {
		writef(stderr, "gsd format: invalid workspace: %v\n", err)
		return 2
	}

	var raw []byte
	if inputPath == "" || inputPath == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, MaxFormatInputBytes+1))
		if err == nil && len(raw) > MaxFormatInputBytes {
			err = fmt.Errorf("stdin exceeds %d bytes", MaxFormatInputBytes)
		}
	} else {
		raw, _, err = safefs.ReadContainedReviewFile(workspaceRoot, inputPath, MaxFormatInputBytes)
	}
	if err != nil {
		writef(stderr, "gsd format: read input: %v\n", err)
		return 1
	}
	var projected []byte
	if json.Valid(bytes.TrimSpace(raw)) {
		projected, _, err = toon.EncodeJSONBytesAdaptive(raw)
	} else {
		projected, _, err = toon.EncodeJSONStreamAdaptive(raw)
	}
	if err != nil {
		writef(stderr, "gsd format: convert input: %v\n", err)
		return 1
	}
	projected = append(projected, '\n')
	if _, err := stdout.Write(projected); err != nil {
		writef(stderr, "gsd format: write output: %v\n", err)
		return 1
	}
	return 0
}

func formatFlagValue(args []string, index *int, arg string, names ...string) (string, error) {
	for _, name := range names {
		if value, ok := strings.CutPrefix(arg, name+"="); ok {
			if value == "" {
				return "", fmt.Errorf("%s requires a non-empty value", name)
			}
			return value, nil
		}
	}
	if *index+1 >= len(args) || (args[*index+1] != "-" && strings.HasPrefix(args[*index+1], "-")) {
		return "", fmt.Errorf("%s requires a value", names[0])
	}
	*index++
	return args[*index], nil
}

func validateFormatWorkspaceRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("workspace root is empty")
	}
	if strings.ContainsRune(root, 0) {
		return "", fmt.Errorf("workspace root contains NUL")
	}
	if strings.HasPrefix(root, `\\`) || strings.HasPrefix(root, `\`) || strings.HasPrefix(root, "//") {
		return "", fmt.Errorf("workspace root is UNC, device, or rooted without a local drive: %q", root)
	}
	if safefs.ClassifyDriveRelativeCandidate(root) {
		return "", fmt.Errorf("workspace root is drive-relative: %q", root)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("canonicalize workspace root: %w", err)
	}
	abs = filepath.Clean(abs)
	if err := validateFormatWorkspaceIdentity(abs); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("canonicalize resolved workspace root: %w", err)
	}
	resolved = filepath.Clean(resolved)
	if err := validateFormatWorkspaceIdentity(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func validateFormatWorkspaceIdentity(root string) error {
	if strings.ContainsRune(root, 0) || strings.HasPrefix(root, `\\`) || strings.HasPrefix(root, `\`) || strings.HasPrefix(root, "//") {
		return fmt.Errorf("unsafe workspace root %q", root)
	}
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("inspect workspace root: %w", err)
	}
	if !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(root) {
		return fmt.Errorf("workspace root is not a real directory: %s", root)
	}

	volume := filepath.VolumeName(root)
	rest := strings.TrimPrefix(root, volume)
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' })
	current := volume + string(filepath.Separator)
	for _, part := range parts {
		current = filepath.Join(current, part)
		if backlogroot.IsSymlinkOrReparsePoint(current) {
			return fmt.Errorf("workspace root traverses symlink or reparse point: %s", current)
		}
	}
	return nil
}

type shapeCLIOptions struct {
	workspace    string
	inputPath    string
	kind         outputshape.ToolKind
	maxTokens    int
	exactRead    bool
	disableSpill bool
	format       OutputFormat
	stats        bool
}

func runShape(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, raw, err := parseShapeInput(args, stdin)
	if err != nil {
		writef(stderr, "gsd shape: %v\n", err)
		if strings.Contains(err.Error(), "read input") || strings.Contains(err.Error(), "UTF-8") {
			return 1
		}
		return 2
	}
	safe := shipmentclose.Redact(string(raw))
	res := outputshape.Shape(safe, outputshape.Options{
		Kind: opts.kind, MaxTokens: opts.maxTokens, ExactRead: opts.exactRead,
		DisableSpill: opts.disableSpill, WorkspaceRoot: opts.workspace,
	})
	if res.Bypassed && !opts.exactRead && res.TokensAfter > opts.maxTokens {
		res.Shaped = truncateUTF8Bytes(res.Shaped, opts.maxTokens*4)
		res.Truncated = res.Shaped != safe
		res.TokensAfter = outputshape.EstimateTokens(res.Shaped)
		if !opts.disableSpill && len(safe) <= outputshape.MaxSpillBytes {
			if spillPath, spillErr := persistShapeSpill(opts.workspace, safe); spillErr != nil {
				res.SpillErr = spillErr
			} else {
				res.SpillPath = spillPath
				footer := "; full output: " + spillPath
				if len(footer) <= opts.maxTokens*4 {
					res.Shaped = truncateUTF8Bytes(res.Shaped, opts.maxTokens*4-len(footer)) + footer
					res.TokensAfter = outputshape.EstimateTokens(res.Shaped)
				}
			}
		}
	}
	return writeShapeResult(opts, res, stdout, stderr)
}

func parseShapeInput(args []string, stdin io.Reader) (shapeCLIOptions, []byte, error) {
	opts := shapeCLIOptions{workspace: ".", maxTokens: outputshape.DefaultMaxTokens}
	var parseArgs []string
	parsedFormat, rest, err := parseExtendedOutputFormat(args)
	if err != nil {
		return opts, nil, err
	}
	opts.format = parsedFormat
	parseArgs = rest
	haveWorkspace, haveInput, positionalInput, seenMax := false, false, false, false
	for i := 0; i < len(parseArgs); i++ {
		arg := parseArgs[i]
		switch {
		case arg == "-h" || arg == "--help":
			return opts, nil, fmt.Errorf("usage: gsd shape [--workspace <path>] [--input <path>] [--kind search|paths|go-test] [--max-tokens 1..2400] [--exact-read] [--stats] [--json] [--format toon|json|text|table|raw]")
		case arg == "--workspace" || arg == "-w" || strings.HasPrefix(arg, "--workspace=") || strings.HasPrefix(arg, "-w="):
			if haveWorkspace {
				return opts, nil, fmt.Errorf("duplicate --workspace")
			}
			haveWorkspace = true
			value, valueErr := formatFlagValue(parseArgs, &i, arg, "--workspace", "-w")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.workspace = value
		case arg == "--input" || strings.HasPrefix(arg, "--input="):
			if haveInput || positionalInput {
				return opts, nil, fmt.Errorf("duplicate --input")
			}
			haveInput = true
			value, valueErr := formatFlagValue(parseArgs, &i, arg, "--input")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.inputPath = value
		case arg == "--max-tokens" || strings.HasPrefix(arg, "--max-tokens="):
			if seenMax {
				return opts, nil, fmt.Errorf("duplicate --max-tokens")
			}
			seenMax = true
			value, valueErr := formatFlagValue(parseArgs, &i, arg, "--max-tokens")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.maxTokens, err = strconv.Atoi(value)
			if err != nil || opts.maxTokens < 1 || opts.maxTokens > outputshape.HardMaxTokens {
				return opts, nil, fmt.Errorf("--max-tokens must be in [1, %d]", outputshape.HardMaxTokens)
			}
		case arg == "--kind":
			if i+1 >= len(parseArgs) {
				return opts, nil, fmt.Errorf("--kind requires a value")
			}
			i++
			switch parseArgs[i] {
			case "search":
				opts.kind = outputshape.ToolKindSearch
			case "paths":
				opts.kind = outputshape.ToolKindPaths
			case "go-test":
				opts.kind = outputshape.ToolKindGoTest
			default:
				return opts, nil, fmt.Errorf("unsupported --kind %q", parseArgs[i])
			}
		case arg == "--exact-read":
			opts.exactRead = true
		case arg == "--disable-spill":
			opts.disableSpill = true
		case arg == "--stats":
			opts.stats = true
		case arg == "--json":
			if opts.format != FormatUnset && opts.format != FormatJSON {
				return opts, nil, fmt.Errorf("--json conflicts with --format %s", outputFormatName(opts.format))
			}
			opts.format = FormatJSON
		case strings.HasPrefix(arg, "-") && arg != "-":
			return opts, nil, fmt.Errorf("unknown option %q", arg)
		default:
			if positionalInput || haveInput {
				return opts, nil, fmt.Errorf("multiple input paths are not allowed")
			}
			positionalInput = true
			opts.inputPath = arg
		}
	}
	root, err := validateFormatWorkspaceRoot(opts.workspace)
	if err != nil {
		return opts, nil, fmt.Errorf("invalid workspace: %w", err)
	}
	opts.workspace = root
	raw, err := readBoundedFormatInput(root, opts.inputPath, stdin)
	if err != nil {
		return opts, nil, err
	}
	if !utf8.Valid(raw) {
		return opts, nil, fmt.Errorf("read input is not valid UTF-8")
	}
	return opts, raw, nil
}

func readBoundedFormatInput(workspace, inputPath string, stdin io.Reader) ([]byte, error) {
	var raw []byte
	var err error
	if inputPath == "" || inputPath == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, MaxFormatInputBytes+1))
		if err == nil && len(raw) > MaxFormatInputBytes {
			err = fmt.Errorf("stdin exceeds %d bytes", MaxFormatInputBytes)
		}
	} else {
		raw, _, err = safefs.ReadContainedReviewFile(workspace, inputPath, MaxFormatInputBytes)
	}
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	return raw, nil
}

func truncateUTF8Bytes(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(text) <= max {
		return text
	}
	text = text[:max]
	for text != "" && !utf8.ValidString(text) {
		_, size := utf8.DecodeLastRuneInString(text)
		if size == 0 {
			break
		}
		text = text[:len(text)-1]
	}
	return text
}

func persistShapeSpill(workspace, raw string) (string, error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	const logsDir = ".gsd/runtime/logs"
	for _, dir := range []string{".gsd", ".gsd/runtime", logsDir} {
		if err := root.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
			return "", fmt.Errorf("create spill directory %s: %w", dir, err)
		}
	}
	sum := sha256.Sum256([]byte(raw))
	leaf := fmt.Sprintf("%x.log", sum)
	rel := filepath.ToSlash(filepath.Join(logsDir, leaf))
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if os.IsExist(err) {
			existing, readErr := root.OpenFile(rel, os.O_RDONLY, 0)
			if readErr != nil {
				return "", readErr
			}
			data, readErr := io.ReadAll(existing)
			_ = existing.Close()
			if readErr == nil && string(data) == raw {
				return rel, nil
			}
		}
		return "", err
	}
	created := true
	defer func() {
		_ = f.Close()
		if created {
			_ = root.Remove(rel)
		}
	}()
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		return "", err
	}
	if _, err := io.WriteString(f, raw); err != nil {
		return "", err
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	created = false
	return rel, nil
}

func shapePayload(res outputshape.Result) map[string]any {
	payload := map[string]any{
		"shaped": res.Shaped, "bypassed": res.Bypassed, "folded": res.Folded,
		"truncated": res.Truncated, "tokens_before": res.TokensBefore,
		"tokens_after": res.TokensAfter, "spill_path": res.SpillPath,
	}
	if res.SpillErr != nil {
		payload["spill_error"] = res.SpillErr.Error()
	}
	return payload
}

func writeShapeResult(opts shapeCLIOptions, res outputshape.Result, stdout, stderr io.Writer) int {
	format := opts.format
	if format == FormatUnset && !opts.stats {
		_, err := io.WriteString(stdout, res.Shaped)
		if err != nil {
			writef(stderr, "gsd shape: write output: %v\n", err)
			return 1
		}
		return 0
	}
	payload := shapePayload(res)
	if format == FormatUnset {
		format = FormatJSON
	}
	return writeStructuredCLIOutput(format, payload, res.Shaped, stdout, stderr)
}

func writeStructuredCLIOutput(format OutputFormat, payload map[string]any, raw string, stdout, stderr io.Writer) int {
	jsonBytes, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		writef(stderr, "gsd: encode output: %v\n", err)
		return 1
	}
	switch format {
	case FormatJSON:
		jsonBytes = append(jsonBytes, '\n')
		_, err = stdout.Write(jsonBytes)
	case FormatTOON:
		var projected []byte
		projected, _, err = toon.EncodeJSONBytesAdaptive(jsonBytes)
		if err == nil {
			projected = append(projected, '\n')
			_, err = stdout.Write(projected)
		}
	case FormatText:
		_, err = io.WriteString(stdout, raw)
		if err == nil {
			_, err = fmt.Fprintf(stdout, "\ntokens_before=%v\ntokens_after=%v\n", payload["tokens_before"], payload["tokens_after"])
		}
	case FormatTable:
		_, err = fmt.Fprintf(stdout, "field\tvalue\nshaped\t%s\ntokens_before\t%v\ntokens_after\t%v\n", raw, payload["tokens_before"], payload["tokens_after"])
	default:
		_, err = io.WriteString(stdout, raw)
	}
	if err != nil {
		writef(stderr, "gsd: write output: %v\n", err)
		return 1
	}
	return 0
}

func runTokenize(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, raw, err := parseTokenizeInput(args, stdin)
	if err != nil {
		writef(stderr, "gsd tokenize: %v\n", err)
		return tokenizeInputExit(err)
	}
	tokens := outputshape.EstimateTokens(string(raw))
	payload := map[string]any{"tokens": tokens}
	if opts.compareTOON {
		projected, _, err := toon.EncodeJSONBytesAdaptive(raw)
		if err != nil {
			writef(stderr, "gsd tokenize: compare-toon: %v\n", err)
			return 1
		}
		toonTokens := outputshape.EstimateTokens(string(projected))
		payload["toon_tokens"] = toonTokens
		payload["tokens_saved"] = tokens - toonTokens
	}
	format := opts.format
	if format == FormatUnset {
		if opts.budgetSet && tokens > opts.budget {
			_, _ = fmt.Fprintln(stdout, tokens)
			return 1
		}
		_, err = fmt.Fprintln(stdout, tokens)
		return tokenizeWriteExit(err, stderr)
	}
	rc := 0
	if opts.budgetSet && tokens > opts.budget {
		rc = 1
	}
	if format == FormatText || format == FormatTable || format == FormatRaw {
		if format == FormatTable {
			_, err = fmt.Fprintf(stdout, "metric\tvalue\ntokens\t%d\n", tokens)
			if opts.compareTOON {
				_, err = fmt.Fprintf(stdout, "toon_tokens\t%v\ntokens_saved\t%v\n", payload["toon_tokens"], payload["tokens_saved"])
			}
		} else if format == FormatText {
			_, err = fmt.Fprintf(stdout, "tokens=%d\n", tokens)
			if opts.compareTOON {
				_, err = fmt.Fprintf(stdout, "toon_tokens=%v\ntokens_saved=%v\n", payload["toon_tokens"], payload["tokens_saved"])
			}
		} else {
			_, err = fmt.Fprintln(stdout, tokens)
		}
		return rcOrWriteError(rc, err, stderr)
	}
	if writeStructuredCLIOutput(format, payload, strconv.Itoa(tokens), stdout, stderr) != 0 {
		return 1
	}
	return rc
}

type tokenizeCLIOptions struct {
	workspace   string
	inputPath   string
	format      OutputFormat
	compareTOON bool
	budget      int
	budgetSet   bool
}

func parseTokenizeInput(args []string, stdin io.Reader) (tokenizeCLIOptions, []byte, error) {
	opts := tokenizeCLIOptions{workspace: "."}
	parsedFormat, rest, err := parseExtendedOutputFormat(args)
	if err != nil {
		return opts, nil, err
	}
	opts.format = parsedFormat
	haveWorkspace, haveInput, positionalInput := false, false, false
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		switch {
		case arg == "-h" || arg == "--help":
			return opts, nil, fmt.Errorf("usage: gsd tokenize [--workspace <path>] [--input <path>] [--compare-toon] [--budget <tokens>] [--json] [--format toon|json|text|table|raw]")
		case arg == "--workspace" || arg == "-w" || strings.HasPrefix(arg, "--workspace=") || strings.HasPrefix(arg, "-w="):
			if haveWorkspace {
				return opts, nil, fmt.Errorf("duplicate --workspace")
			}
			haveWorkspace = true
			value, valueErr := formatFlagValue(rest, &i, arg, "--workspace", "-w")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.workspace = value
		case arg == "--input" || strings.HasPrefix(arg, "--input="):
			if haveInput || positionalInput {
				return opts, nil, fmt.Errorf("duplicate --input")
			}
			haveInput = true
			value, valueErr := formatFlagValue(rest, &i, arg, "--input")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.inputPath = value
		case arg == "--compare-toon":
			opts.compareTOON = true
		case arg == "--budget" || strings.HasPrefix(arg, "--budget="):
			if opts.budgetSet {
				return opts, nil, fmt.Errorf("duplicate --budget")
			}
			value, valueErr := formatFlagValue(rest, &i, arg, "--budget")
			if valueErr != nil {
				return opts, nil, valueErr
			}
			opts.budget, err = strconv.Atoi(value)
			if err != nil || opts.budget < 0 {
				return opts, nil, fmt.Errorf("--budget must be a non-negative integer")
			}
			opts.budgetSet = true
		case arg == "--json":
			if opts.format != FormatUnset && opts.format != FormatJSON {
				return opts, nil, fmt.Errorf("--json conflicts with --format %s", outputFormatName(opts.format))
			}
			opts.format = FormatJSON
		case strings.HasPrefix(arg, "-") && arg != "-":
			return opts, nil, fmt.Errorf("unknown option %q", arg)
		default:
			if positionalInput || haveInput {
				return opts, nil, fmt.Errorf("multiple input paths are not allowed")
			}
			positionalInput = true
			opts.inputPath = arg
		}
	}
	root, err := validateFormatWorkspaceRoot(opts.workspace)
	if err != nil {
		return opts, nil, fmt.Errorf("invalid workspace: %w", err)
	}
	opts.workspace = root
	raw, err := readBoundedFormatInput(root, opts.inputPath, stdin)
	if err != nil {
		return opts, nil, err
	}
	if !utf8.Valid(raw) {
		return opts, nil, fmt.Errorf("read input is not valid UTF-8")
	}
	return opts, raw, nil
}

func tokenizeInputExit(err error) int {
	if strings.Contains(err.Error(), "read input") || strings.Contains(err.Error(), "UTF-8") {
		return 1
	}
	return 2
}

func tokenizeWriteExit(err error, stderr io.Writer) int {
	if err != nil {
		writef(stderr, "gsd tokenize: write output: %v\n", err)
		return 1
	}
	return 0
}

func rcOrWriteError(rc int, err error, stderr io.Writer) int {
	if err != nil {
		writef(stderr, "gsd tokenize: write output: %v\n", err)
		return 1
	}
	return rc
}
